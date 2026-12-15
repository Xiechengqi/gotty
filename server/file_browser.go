package server

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// File browser operations share the media wire, but never accept OSC tokens.
// All names are relative to the pinned root, even when the shell changes cwd.
type browserTicket struct {
	key, path, mime string
	info            os.FileInfo
	expires         time.Time
}
type browserEntry struct {
	Size     int64  `json:"size"`
	Modified int64  `json:"modified,omitempty"`
	Name     string `json:"name"`
	Dir      bool   `json:"dir,omitempty"`
}
type browserResult struct {
	Move     bool           `json:"move,omitempty"`
	Home     string         `json:"home,omitempty"`
	Write    bool           `json:"write,omitempty"`
	Delete   bool           `json:"delete,omitempty"`
	Range    bool           `json:"range,omitempty"`
	Op       string         `json:"op"`
	ID       string         `json:"id"`
	Error    string         `json:"error,omitempty"`
	Root     string         `json:"root,omitempty"`
	Host     string         `json:"host,omitempty"`
	Path     string         `json:"path,omitempty"`
	Entries  []browserEntry `json:"entries,omitempty"`
	More     bool           `json:"more,omitempty"`
	Offset   int64          `json:"offset,omitempty"`
	Mime     string         `json:"mime,omitempty"`
	Size     int64          `json:"size"`
	Modified int64          `json:"modified,omitempty"`
	Data     string         `json:"data,omitempty"`
	Ticket   string         `json:"ticket,omitempty"`
}

func (s *Server) initFileRoot() error {
	path, err := filepath.Abs(s.options.FileBrowserRoot)
	if err != nil {
		return err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	s.fileJobs = make(chan struct{}, 8)
	s.fileRoot, err = os.OpenRoot(path)
	return err
}
func (s *Server) canBrowse(c *Client) bool {
	return c != nil && !c.readOnly && !c.noBrowse && s.fileRoot != nil && s.options.PermitWrite && s.options.FileBrowser
}
func (s *Server) handleBrowserRequest(c *Client, m mediaControlMessage) {
	if !s.canBrowse(c) {
		return
	}
	sm := s.sessionManager
	sm.mu.Lock()
	if !sm.clients[c] {
		sm.mu.Unlock()
		return
	}
	if m.Op == "release" {
		if c.fileTicket != nil && c.fileTicket.key == m.Token {
			c.fileTicket = nil
		}
		sm.mu.Unlock()
		return
	}
	// Reserve the ticket before dispatch so a slow, superseded stat cannot
	// replace the selection made by a later click.
	var ticket *browserTicket
	if m.Op == "stat" {
		ticket = &browserTicket{}
		c.fileTicket = ticket
	}
	if m.Op == "range" && c.fileTicket != nil && m.Token != "" && m.Token == c.fileTicket.key && time.Now().Before(c.fileTicket.expires) {
		ticket = c.fileTicket
		m.Path = ticket.path
	}
	slave := sm.slave
	busy := true
	if c.fileBusy < 3 {
		select {
		case s.fileJobs <- struct{}{}:
			c.fileBusy++
			busy = false
		default:
		}
	}
	sm.mu.Unlock()
	reply := func(r browserResult) {
		r.ID = m.ID
		r.Op = "file"
		b, _ := json.Marshal(r)
		enqueueClientReliable(c, append([]byte{'f'}, b...), 5*time.Second)
	}
	if busy {
		// Do not block the Hub input loop when a slow client fills its queue.
		b, _ := json.Marshal(browserResult{ID: m.ID, Op: "file", Error: "File browser busy. Try again."})
		enqueueClientReliable(c, append([]byte{'f'}, b...), 10*time.Millisecond)
		return
	}
	go func() {
		defer func() { <-s.fileJobs; sm.mu.Lock(); c.fileBusy--; sm.mu.Unlock() }()
		var r browserResult
		var err error
		switch m.Op {
		case "mkdir", "move", "remove", "begin", "append", "finish", "abort":
			r, err = c.actions.run(s, m)
			if err != nil {
				reply(browserResult{Error: "Action failed. Check permissions, name and destination."})
				return
			}
		default:
			r, err = s.browserOperation(m, slave, ticket)
		}
		if err != nil {
			r = browserResult{Error: "Cannot read this file or directory."}
		}
		reply(r)
	}()
}

// Check before opening devices, and use nonblocking mode in case a regular
// file is replaced by a FIFO between Stat and OpenFile. Callers recheck the
// resulting handle before reading.
func openBrowserPath(root *os.Root, path string, directory bool) (*os.File, error) {
	info, err := root.Stat(path)
	if err != nil || !(directory && info.IsDir() || !directory && info.Mode().IsRegular()) {
		return nil, fs.ErrInvalid
	}
	return root.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
}

func (s *Server) browserOperation(m mediaControlMessage, slave Slave, ticket *browserTicket) (r browserResult, err error) {
	root := s.fileRoot
	if m.Op == "cwd" {
		r.Root = root.Name()
		r.Write = s.options.FileBrowserWrite
		r.Move = r.Write && canMoveBrowserFiles
		r.Delete = r.Write && s.options.FileBrowserDelete
		if home, e := os.UserHomeDir(); e == nil {
			if rel, e := filepath.Rel(root.Name(), home); e == nil && fs.ValidPath(rel) {
				r.Home = rel
			}
		}
		r.Host, _ = os.Hostname()
		r.Path = "."
		if cwd, e := slave.GetWorkingDir(); e == nil {
			if rel, e := filepath.Rel(root.Name(), cwd); e == nil && fs.ValidPath(rel) {
				r.Path = rel
			}
		}
		return r, nil
	}
	if m.Op == "range" && ticket == nil {
		return r, fs.ErrInvalid
	}
	if !fs.ValidPath(m.Path) || m.Offset < 0 {
		return r, fs.ErrInvalid
	}
	f, err := openBrowserPath(root, m.Path, m.Op == "list")
	if err != nil {
		return r, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return r, err
	}
	if m.Op == "list" && info.IsDir() {
		// Directory offsets count raw entries, including those we omit.
		if m.Offset > 1_000_000 {
			return r, fs.ErrInvalid
		}
		for n := m.Offset; n > 0; {
			entries, e := f.ReadDir(int(min(n, 1024)))
			if e == io.EOF {
				return r, nil
			}
			if e != nil {
				return r, e
			}
			n -= int64(len(entries))
		}
		entries, e := f.ReadDir(256)
		if e != nil && e != io.EOF {
			return r, e
		}
		for _, d := range entries {
			if utf8.ValidString(d.Name()) && (d.IsDir() || d.Type().IsRegular()) {
				if i, e := d.Info(); e == nil && (i.IsDir() || i.Mode().IsRegular()) {
					r.Entries = append(r.Entries, browserEntry{Name: d.Name(), Dir: i.IsDir(), Size: i.Size(), Modified: i.ModTime().UnixMilli()})
				}
			}
		}
		r.More = len(entries) == 256
		r.Offset = m.Offset + int64(len(entries))
		return r, nil
	}
	if !info.Mode().IsRegular() {
		return r, fs.ErrInvalid
	}
	r.Size = info.Size()
	switch m.Op {
	case "stat":
		r.Modified = info.ModTime().UnixMilli()
		r.Mime = sniffMediaMime(f, m.Path)
		if ticket != nil {
			r.Range = true
			r.Ticket = rand.Text()
			s.sessionManager.mu.Lock()
			*ticket = browserTicket{r.Ticket, m.Path, r.Mime, info, time.Now().Add(time.Hour)}
			s.sessionManager.mu.Unlock()
		}
	case "read", "range":
		if m.Op == "range" && (ticket == nil || !sameBrowserFile(info, ticket)) {
			return r, fs.ErrInvalid
		}
		if m.Offset > r.Size {
			return r, fs.ErrInvalid
		}
		b := make([]byte, min(r.Size-m.Offset, mediaChunkSize))
		if _, err = f.ReadAt(b, m.Offset); err != nil {
			return r, err
		}
		r.Data = base64.StdEncoding.EncodeToString(b)
	case "thumbnail":
		r.Data, err = browserThumbnail(f)
	case "archive":
		r.Entries, r.More, err = archiveEntries(f, r.Size, m.Path)
	default:
		err = fs.ErrInvalid
	}
	return r, err
}

// A direct browser receives a single random capability tied to its live
// connection and current selection. No user-provided path is accepted here.
func (s *Server) serveBrowserFile(w http.ResponseWriter, req *http.Request) {
	key := req.URL.Query().Get("key")
	if key == "" || (req.Method != "GET" && req.Method != "HEAD") {
		http.NotFound(w, req)
		return
	}
	sm := s.sessionManager
	var ticket browserTicket
	sm.mu.Lock()
	for c := range sm.clients {
		if t := c.fileTicket; s.canBrowse(c) && t != nil && key == t.key && time.Now().Before(t.expires) {
			ticket = *t
			break
		}
	}
	sm.mu.Unlock()
	if ticket.info == nil {
		http.NotFound(w, req)
		return
	}
	f, err := openBrowserPath(s.fileRoot, ticket.path, false)
	if err != nil {
		http.NotFound(w, req)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !sameBrowserFile(info, &ticket) {
		http.NotFound(w, req)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Encoding", "identity")
	typ := ticket.mime
	if req.URL.Query().Has("download") || !(strings.HasPrefix(typ, "video/") || strings.HasPrefix(typ, "audio/") || strings.HasPrefix(typ, "image/")) {
		typ = "application/octet-stream"
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(ticket.path)}))
	}
	h.Set("Content-Type", typ)
	http.ServeContent(w, req, "", info.ModTime(), io.NewSectionReader(f, 0, info.Size()))
}

// Bound decoded pixels and concurrent decoders independently of file length.
var thumbnailSlots = make(chan struct{}, 2)

func browserThumbnail(f *os.File) (string, error) {
	select {
	case thumbnailSlots <- struct{}{}:
		defer func() { <-thumbnailSlots }()
	default:
		return "", fs.ErrInvalid
	}
	const limit = 32 << 20
	cfg, _, err := image.DecodeConfig(io.NewSectionReader(f, 0, limit))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 16000000/cfg.Height {
		return "", fs.ErrInvalid
	}
	src, _, err := image.Decode(io.NewSectionReader(f, 0, limit))
	if err != nil {
		return "", err
	}
	b := src.Bounds()
	scale := max(1, (max(b.Dx(), b.Dy())+511)/512)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, b.Dx()/scale), max(1, b.Dy()/scale)))
	for y := 0; y < dst.Rect.Dy(); y++ {
		for x := 0; x < dst.Rect.Dx(); x++ {
			dst.Set(x, y, src.At(b.Min.X+x*scale, b.Min.Y+y*scale))
		}
	}
	var buf bytes.Buffer
	if err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 72}); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func archiveEntries(f *os.File, size int64, path string) (entries []browserEntry, more bool, err error) {
	// Only inspect metadata. Never extract files or follow archive links.
	add := func(name string, dir bool) bool {
		if len(entries) >= 256 || len(name) > 512 {
			return false
		}
		entries = append(entries, browserEntry{Name: name, Dir: dir})
		return true
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".zip":
		if size > 32<<20 {
			return nil, false, fs.ErrInvalid
		}
		z, e := zip.NewReader(f, size)
		if e != nil {
			return nil, false, e
		}
		for _, h := range z.File {
			if !add(h.Name, h.FileInfo().IsDir()) {
				return entries, true, nil
			}
		}
	case ".tar":
		tr := tar.NewReader(io.NewSectionReader(f, 0, size))
		for {
			h, e := tr.Next()
			if errors.Is(e, io.EOF) {
				break
			}
			if e != nil {
				return nil, false, e
			}
			if !add(h.Name, h.FileInfo().IsDir()) {
				return entries, true, nil
			}
		}
	default:
		return nil, false, fs.ErrInvalid
	}
	return entries, false, nil
}
