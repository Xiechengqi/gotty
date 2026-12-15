package server

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Browser media playback (gotty-play): out-of-band, acknowledged chunked
// transfer of a local file to the requesting browser only. Media bytes are
// never written to the PTY, the journal, or the replay history. The design
// mirrors client_upload.go: per-client state, validation under SessionManager
// mutex, results sent only to the originating stream.
//
// Wire format:
//
//	input  '6' + JSON {v, op: open|accept|ack|cancel, id, ...}
//	output 'f' + JSON {v, op: offer|error|chunk|end, id, ...}
const (
	mediaChunkSize       = 256 * 1024 // raw bytes per chunk; base64 fits hub 1MiB frames
	mediaWindow          = 4          // chunks in flight, cumulative acks
	mediaOfferTTL        = 60 * time.Second
	mediaAckTimeout      = 30 * time.Second
	mediaSendTimeout     = 30 * time.Second
	mediaMaxIDLen        = 64
	mediaProbeRateCount  = 4               // at most 4 probes ...
	mediaProbeRateWindow = 4 * time.Second // ... within this window (avg 1/sec)
)

type mediaControlMessage struct {
	V      int    `json:"v"`
	Op     string `json:"op"`
	ID     string `json:"id"`
	Path   string `json:"path,omitempty"`
	Token  string `json:"token,omitempty"`
	Offset int64  `json:"offset,omitempty"`
	Dest   string `json:"dest,omitempty"`
	Data   string `json:"data,omitempty"`
	Chunk  int    `json:"chunk"`
}

type mediaEvent struct {
	V     int    `json:"v"`
	Op    string `json:"op"`
	ID    string `json:"id"`
	Path  string `json:"path,omitempty"`
	Size  int64  `json:"size,omitempty"`
	Mime  string `json:"mime,omitempty"`
	Chunk int    `json:"chunk"`
	Data  string `json:"data,omitempty"`
	Final bool   `json:"final,omitempty"`
	Error string `json:"error,omitempty"`
}

type clientMediaTransfer struct {
	id        string
	state     string // "offered" or "streaming"
	file      *os.File
	path      string
	size      int64
	mime      string
	total     int
	next      int // next chunk index to send
	ackedUpTo int // highest cumulatively acknowledged chunk index, -1 initially
	created   time.Time
	expiry    *time.Timer
	wake      chan struct{}
	cancelCh  chan struct{}
	cancelled bool
}

// mediaTokenEnv is injected into the slave command environment so the
// gotty-play helper can prove it runs on the same host as the server.
const mediaTokenEnv = "GOTTY_MEDIA_TOKEN"

// ensureMediaToken returns the process media token, generating and exporting
// it on first use. Slaves inherit it through os.Environ at spawn time; ssh
// remote shells do not, which makes cross-host trigger confusion fail closed.
func ensureMediaToken() string {
	if tok := os.Getenv(mediaTokenEnv); tok != "" {
		return tok
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	tok := hex.EncodeToString(buf)
	os.Setenv(mediaTokenEnv, tok)
	return tok
}

// mediaExtensionTypes augments content sniffing for common media containers
// that http.DetectContentType reports only as application/octet-stream.
var mediaExtensionTypes = map[string]string{
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac",
	".flac": "audio/flac", ".ogg": "audio/ogg", ".opus": "audio/opus",
	".wav": "audio/wav", ".avif": "image/avif",
}

func sniffMediaMime(file *os.File, path string) string {
	buf := make([]byte, 512)
	n, _ := file.ReadAt(buf, 0)
	mime := http.DetectContentType(buf[:n])
	if mime == "audio/wave" {
		return "audio/wav"
	}
	if mime == "application/ogg" {
		return "audio/ogg"
	}
	if mime == "video/mp4" && strings.EqualFold(filepath.Ext(path), ".m4a") {
		return "audio/mp4"
	}
	if mime == "application/octet-stream" {
		if byExt, ok := mediaExtensionTypes[strings.ToLower(filepath.Ext(path))]; ok {
			return byExt
		}
	}
	return mime
}

func enqueueClientReliable(client *Client, message []byte, timeout time.Duration) (ok bool) {
	if client == nil || client.send == nil {
		return false
	}
	client.sendMu.RLock()
	defer client.sendMu.RUnlock()
	if client.sendClosed {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-client.sendDone:
		return false
	case client.send <- message:
		return true
	case <-timer.C:
		return false
	}
}

// sendMediaEvent delivers control events reliably: unlike broadcast output,
// media frames must not be dropped on a full queue. The timeout is bounded so
// a dead client cannot stall the caller; it must never be invoked with sm.mu
// held.
func sendMediaEvent(client *Client, ev mediaEvent) {
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	enqueueClientReliable(client, append([]byte{'f'}, data...), 5*time.Second)
}

// cleanupMediaLocked cancels any active transfer; the pump (if running) owns
// closing the file. Safe to call with sm.mu held.
func (client *Client) cleanupMediaLocked() {
	t := client.media
	if t == nil {
		return
	}
	if t.expiry != nil {
		t.expiry.Stop()
	}
	if !t.cancelled {
		t.cancelled = true
		close(t.cancelCh)
	}
	if t.state == "offered" {
		// No pump running for offers; close the file here.
		t.file.Close()
	}
	client.media = nil
}

func (server *Server) handleClientMedia(client *Client, payload []byte) {
	if len(payload) > 8192 {
		return
	}
	var msg mediaControlMessage
	if json.Unmarshal(payload, &msg) != nil || msg.ID == "" || len(msg.ID) > mediaMaxIDLen {
		return
	}
	sm := server.sessionManager
	switch msg.Op {
	case "cwd", "list", "stat", "read", "thumbnail", "archive", "release", "range", "mkdir", "move", "remove", "begin", "append", "finish", "abort":
		server.handleBrowserRequest(client, msg)
	case "open":
		server.handleMediaOpen(client, &msg)
	case "accept":
		sm.mu.Lock()
		expired := server.handleMediaAcceptLocked(client, msg.ID)
		sm.mu.Unlock()
		if expired {
			sendMediaEvent(client, mediaEvent{V: 1, Op: "error", ID: msg.ID, Error: "Media offer expired"})
		}
	case "ack":
		sm.mu.Lock()
		if t := clientMedia(client); t != nil && t.id == msg.ID && t.state == "streaming" {
			if msg.Chunk > t.ackedUpTo && msg.Chunk < t.next {
				t.ackedUpTo = msg.Chunk
				select {
				case t.wake <- struct{}{}:
				default:
				}
			}
		}
		sm.mu.Unlock()
	case "cancel":
		sm.mu.Lock()
		if t := clientMedia(client); t != nil && t.id == msg.ID {
			client.cleanupMediaLocked()
		}
		sm.mu.Unlock()
	}
}

func clientMedia(client *Client) *clientMediaTransfer {
	if client == nil {
		return nil
	}
	return client.media
}

func (server *Server) handleMediaOpen(client *Client, msg *mediaControlMessage) {
	if client == nil {
		return
	}
	sm := server.sessionManager
	fail := func(reason string) {
		sendMediaEvent(client, mediaEvent{V: 1, Op: "error", ID: msg.ID, Error: reason})
		log.Printf("media open rejected for client %s: %s (%s)", client.id, reason, msg.Path)
	}

	if !server.options.MediaEnabled {
		fail("Media playback is disabled on this server")
		return
	}
	if client.readOnly || client.noBrowse || !server.options.PermitWrite {
		fail("Media permission denied")
		return
	}
	if msg.Token == "" || msg.Token != server.mediaToken {
		fail("Media token mismatch (file on a remote host?)")
		return
	}
	if !filepath.IsAbs(msg.Path) {
		fail("Media path must be absolute")
		return
	}

	sm.mu.Lock()
	if !sm.clients[client] {
		sm.mu.Unlock()
		return
	}
	// Probe rate limit: at most mediaProbeRateCount probes per window.
	now := time.Now()
	pruned := client.mediaProbeLog[:0]
	for _, ts := range client.mediaProbeLog {
		if now.Sub(ts) < mediaProbeRateWindow {
			pruned = append(pruned, ts)
		}
	}
	client.mediaProbeLog = pruned
	if len(client.mediaProbeLog) >= mediaProbeRateCount {
		sm.mu.Unlock()
		fail("Media request rate limit exceeded")
		return
	}
	client.mediaProbeLog = append(client.mediaProbeLog, now)
	// A new open supersedes any active transfer.
	client.cleanupMediaLocked()
	sm.mu.Unlock()

	canonical, err := filepath.EvalSymlinks(msg.Path)
	if err != nil {
		fail("Cannot resolve media path")
		return
	}
	var file *os.File
	if root := server.fileRoot; root != nil {
		rel, e := filepath.Rel(root.Name(), canonical)
		if e != nil || !filepath.IsLocal(rel) {
			fail("File outside the configured browser root")
			return
		}
		file, err = openBrowserPath(root, rel, false)
	} else {
		if info, e := os.Stat(canonical); e != nil || !info.Mode().IsRegular() {
			fail("Media path is not a regular file")
			return
		}
		file, err = os.OpenFile(canonical, os.O_RDONLY|unix.O_NONBLOCK, 0)
	}
	if err != nil {
		fail("Cannot open media file")
		return
	}
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		file.Close()
		fail("Media path is not a regular file")
		return
	}
	size := stat.Size()
	maxBytes := int64(server.options.MediaMaxSize) * 1024 * 1024
	if size <= 0 || size > maxBytes {
		file.Close()
		fail("Media file size out of range")
		return
	}
	mime := sniffMediaMime(file, canonical)
	total := int((size + mediaChunkSize - 1) / mediaChunkSize)
	transfer := &clientMediaTransfer{
		id:        msg.ID,
		state:     "offered",
		file:      file,
		path:      canonical,
		size:      size,
		mime:      mime,
		total:     total,
		ackedUpTo: -1,
		created:   now,
		wake:      make(chan struct{}, 1),
		cancelCh:  make(chan struct{}),
	}
	sm.mu.Lock()
	if !sm.clients[client] || client.media != nil {
		sm.mu.Unlock()
		file.Close()
		return
	}
	client.media = transfer
	transfer.expiry = time.AfterFunc(mediaOfferTTL, func() {
		sm.mu.Lock()
		expired := client.media == transfer && transfer.state == "offered"
		if expired {
			client.cleanupMediaLocked()
		}
		sm.mu.Unlock()
		if expired {
			sendMediaEvent(client, mediaEvent{V: 1, Op: "error", ID: transfer.id, Error: "Media offer expired"})
		}
	})
	sm.mu.Unlock()

	log.Printf("media open client=%s path=%s size=%d mime=%s", client.id, canonical, size, mime)
	sendMediaEvent(client, mediaEvent{V: 1, Op: "offer", ID: msg.ID, Path: canonical, Size: size, Mime: mime})
}

// handleMediaAcceptLocked reports whether the offer expired; the caller sends
// the error event after releasing sm.mu.
func (server *Server) handleMediaAcceptLocked(client *Client, id string) (expired bool) {
	t := clientMedia(client)
	if t == nil || t.id != id {
		return false
	}
	if t.state != "offered" {
		return false
	}
	if time.Since(t.created) > mediaOfferTTL {
		client.cleanupMediaLocked()
		return true
	}
	t.expiry.Stop()
	t.state = "streaming"
	go server.pumpMedia(client, t)
	return false
}

// pumpMedia streams chunks within the sliding ack window. It owns closing the
// transfer file. Chunk ordering is guaranteed because only the pump enqueues
// chunk/end events for this transfer.
func (server *Server) pumpMedia(client *Client, t *clientMediaTransfer) {
	sm := server.sessionManager
	fail := func(reason string) {
		sendMediaEvent(client, mediaEvent{V: 1, Op: "error", ID: t.id, Error: reason})
	}
	defer func() {
		t.file.Close()
		sm.mu.Lock()
		if client.media == t {
			client.media = nil
		}
		sm.mu.Unlock()
	}()

	for {
		sm.mu.Lock()
		if t.cancelled || !sm.clients[client] {
			sm.mu.Unlock()
			return
		}
		if t.next >= t.total {
			sm.mu.Unlock()
			sendMediaEvent(client, mediaEvent{V: 1, Op: "end", ID: t.id})
			log.Printf("media sent client=%s path=%s size=%d", client.id, t.path, t.size)
			return
		}
		if t.next <= t.ackedUpTo+mediaWindow {
			idx := t.next
			t.next++
			sm.mu.Unlock()

			offset := int64(idx) * mediaChunkSize
			buf := make([]byte, min(int64(mediaChunkSize), t.size-offset))
			n, err := t.file.ReadAt(buf, offset)
			if n != len(buf) || err != nil {
				fail("Media file read error")
				return
			}
			ev := mediaEvent{
				V: 1, Op: "chunk", ID: t.id, Chunk: idx,
				Data:  base64.StdEncoding.EncodeToString(buf[:n]),
				Final: idx == t.total-1,
			}
			data, _ := json.Marshal(ev)
			if !enqueueClientReliable(client, append([]byte{'f'}, data...), mediaSendTimeout) {
				fail("Media send timed out")
				return
			}
			continue
		}
		sm.mu.Unlock()

		// Window full: wait for an ack, cancellation, or timeout.
		timer := time.NewTimer(mediaAckTimeout)
		select {
		case <-t.wake:
		case <-t.cancelCh:
			timer.Stop()
			return
		case <-timer.C:
			fail("Media acknowledgement timed out")
			return
		}
		timer.Stop()
	}
}
