package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type mediaSlave struct {
	recordingSlave
	dir string
}

func (s *mediaSlave) GetWorkingDir() (string, error) { return s.dir, nil }

func mediaServer(t *testing.T, maxSizeMiB int) (*Server, *SessionManager, *Client, string) {
	t.Helper()
	dir := t.TempDir()
	opts := &Options{MediaEnabled: true, MediaMaxSize: maxSizeMiB, PermitWrite: true}
	sm := NewSessionManager(context.Background(), &mediaSlave{dir: dir}, opts)
	t.Cleanup(func() { sm.stream.Close() })
	server := &Server{sessionManager: sm, options: opts, mediaToken: "test-token"}
	c := addResizeClient(sm, "media-client", "", false)
	return server, sm, c, dir
}

func mediaControl(server *Server, c *Client, msg mediaControlMessage) {
	data, _ := json.Marshal(msg)
	server.handleClientMedia(c, data)
}

func readMediaEvent(t *testing.T, c *Client, timeout time.Duration) mediaEvent {
	t.Helper()
	select {
	case data := <-c.send:
		var ev mediaEvent
		if len(data) < 2 || data[0] != 'f' || json.Unmarshal(data[1:], &ev) != nil {
			t.Fatalf("invalid media event: %q", data)
		}
		return ev
	case <-time.After(timeout):
		t.Fatal("timed out waiting for media event")
		return mediaEvent{}
	}
}

func writeMediaFile(t *testing.T, dir, name string, size int) string {
	t.Helper()
	path := filepath.Join(dir, name)
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i * 7)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMediaOpenValidation(t *testing.T) {
	server, _, c, dir := mediaServer(t, 1)
	path := writeMediaFile(t, dir, "ok.bin", 100)

	cases := []struct {
		name    string
		msg     mediaControlMessage
		wantErr string
	}{
		{"wrong token", mediaControlMessage{V: 1, Op: "open", ID: "a", Path: path, Token: "bad"}, "token mismatch"},
		{"empty token", mediaControlMessage{V: 1, Op: "open", ID: "a", Path: path}, "token mismatch"},
		{"relative path", mediaControlMessage{V: 1, Op: "open", ID: "a", Path: "rel.bin", Token: "test-token"}, "absolute"},
		{"missing file", mediaControlMessage{V: 1, Op: "open", ID: "a", Path: filepath.Join(dir, "nope"), Token: "test-token"}, "Cannot open"},
		{"directory", mediaControlMessage{V: 1, Op: "open", ID: "a", Path: dir, Token: "test-token"}, "not a regular file"},
	}
	for _, tc := range cases {
		mediaControl(server, c, tc.msg)
		ev := readMediaEvent(t, c, time.Second)
		if ev.Op != "error" || ev.Error == "" {
			t.Fatalf("%s: expected error, got %+v", tc.name, ev)
		}
	}
	// Valid open produces an offer with canonical path, size and mime.
	mediaControl(server, c, mediaControlMessage{V: 1, Op: "open", ID: "good", Path: path, Token: "test-token"})
	ev := readMediaEvent(t, c, time.Second)
	if ev.Op != "offer" || ev.Size != 100 || ev.Path != path || ev.Mime == "" {
		t.Fatalf("bad offer: %+v", ev)
	}
}

func TestMediaTransferWindowedIntegrity(t *testing.T) {
	server, _, c, dir := mediaServer(t, 2)
	size := mediaChunkSize*5 + 123 // 6 chunks, exercises the window boundary
	path := writeMediaFile(t, dir, "big.bin", size)

	mediaControl(server, c, mediaControlMessage{V: 1, Op: "open", ID: "x", Path: path, Token: "test-token"})
	if ev := readMediaEvent(t, c, time.Second); ev.Op != "offer" {
		t.Fatal(ev)
	}
	mediaControl(server, c, mediaControlMessage{V: 1, Op: "accept", ID: "x"})

	assembled := make([]byte, 0, size)
	seen := map[int]bool{}
	deadline := time.Now().Add(10 * time.Second)
	gotEnd := false
	for !gotEnd && time.Now().Before(deadline) {
		ev := readMediaEvent(t, c, 5*time.Second)
		switch ev.Op {
		case "chunk":
			if seen[ev.Chunk] {
				t.Fatalf("duplicate chunk %d", ev.Chunk)
			}
			seen[ev.Chunk] = true
			raw, err := base64.StdEncoding.DecodeString(ev.Data)
			if err != nil {
				t.Fatal(err)
			}
			// Chunks must arrive in order (single in-order pump).
			if ev.Chunk != len(seen)-1 {
				t.Fatalf("out-of-order chunk %d after %d", ev.Chunk, len(seen)-1)
			}
			assembled = append(assembled, raw...)
			mediaControl(server, c, mediaControlMessage{V: 1, Op: "ack", ID: "x", Chunk: ev.Chunk})
		case "end":
			gotEnd = true
		case "error":
			t.Fatalf("transfer error: %s", ev.Error)
		}
	}
	if !gotEnd {
		t.Fatal("no end event")
	}
	orig, _ := os.ReadFile(path)
	if len(assembled) != len(orig) {
		t.Fatalf("size mismatch %d != %d", len(assembled), len(orig))
	}
	for i := range orig {
		if assembled[i] != orig[i] {
			t.Fatalf("byte mismatch at %d", i)
		}
	}
}

func TestMediaWindowGatesOnAck(t *testing.T) {
	server, _, c, dir := mediaServer(t, 4)
	size := mediaChunkSize * 8 // 8 chunks > window of 4
	path := writeMediaFile(t, dir, "gate.bin", size)
	mediaControl(server, c, mediaControlMessage{V: 1, Op: "open", ID: "g", Path: path, Token: "test-token"})
	readMediaEvent(t, c, time.Second) // offer
	mediaControl(server, c, mediaControlMessage{V: 1, Op: "accept", ID: "g"})

	// Without acks only the first window (4+1 boundary: indices 0..3 plus the
	// in-flight send) may arrive; assert we never see chunk >= 5 before acking.
	received := 0
	for received < 4 {
		ev := readMediaEvent(t, c, 2*time.Second)
		if ev.Op == "chunk" {
			received++
		}
	}
	select {
	case data := <-c.send:
		var ev mediaEvent
		json.Unmarshal(data[1:], &ev)
		if ev.Op == "chunk" && ev.Chunk >= mediaWindow+1 {
			t.Fatalf("window violated: chunk %d without acks", ev.Chunk)
		}
	case <-time.After(300 * time.Millisecond):
		// Window correctly closed: pump is waiting for acks.
	}
}

func TestMediaCancelCleansUp(t *testing.T) {
	server, sm, c, dir := mediaServer(t, 4)
	path := writeMediaFile(t, dir, "cancel.bin", mediaChunkSize*8)
	mediaControl(server, c, mediaControlMessage{V: 1, Op: "open", ID: "c1", Path: path, Token: "test-token"})
	readMediaEvent(t, c, time.Second)
	mediaControl(server, c, mediaControlMessage{V: 1, Op: "accept", ID: "c1"})
	readMediaEvent(t, c, 2*time.Second) // first chunk
	mediaControl(server, c, mediaControlMessage{V: 1, Op: "cancel", ID: "c1"})
	// Drain any in-flight chunks; pump must stop and clear state.
	time.Sleep(200 * time.Millisecond)
	sm.mu.Lock()
	if c.media != nil {
		sm.mu.Unlock()
		t.Fatal("transfer state not cleared after cancel")
	}
	sm.mu.Unlock()
}

func TestMediaProbeRateLimit(t *testing.T) {
	server, _, c, dir := mediaServer(t, 1)
	path := writeMediaFile(t, dir, "rl.bin", 10)
	errors := 0
	offers := 0
	for i := 0; i < mediaProbeRateCount+2; i++ {
		mediaControl(server, c, mediaControlMessage{V: 1, Op: "open", ID: "r", Path: path, Token: "test-token"})
		ev := readMediaEvent(t, c, time.Second)
		if ev.Op == "error" {
			errors++
		} else {
			offers++
		}
	}
	if errors == 0 {
		t.Fatal("rate limit never triggered")
	}
	if offers > mediaProbeRateCount {
		t.Fatalf("too many offers: %d", offers)
	}
}

func TestMediaDisabledAndReadOnly(t *testing.T) {
	// Disabled server
	server, _, c, dir := mediaServer(t, 1)
	server.options.MediaEnabled = false
	path := writeMediaFile(t, dir, "d.bin", 10)
	mediaControl(server, c, mediaControlMessage{V: 1, Op: "open", ID: "d", Path: path, Token: "test-token"})
	if ev := readMediaEvent(t, c, time.Second); ev.Op != "error" {
		t.Fatal("disabled server must reject")
	}

	// Read-only client
	server2, sm2, _, dir2 := mediaServer(t, 1)
	ro := addResizeClient(sm2, "ro-client", "", true)
	path2 := writeMediaFile(t, dir2, "ro.bin", 10)
	mediaControl(server2, ro, mediaControlMessage{V: 1, Op: "open", ID: "ro", Path: path2, Token: "test-token"})
	if ev := readMediaEvent(t, ro, time.Second); ev.Op != "error" || ev.Error == "" {
		t.Fatalf("read-only client must be rejected, got %+v", ev)
	}
}
