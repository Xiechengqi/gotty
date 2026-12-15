package server

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func browserServer(t *testing.T) (*Server, *Client, string) {
	t.Helper()
	s, _, c, dir := mediaServer(t, 1)
	s.options.FileBrowser = true
	s.options.FileBrowserRoot = dir
	if err := s.initFileRoot(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.fileRoot.Close() })
	return s, c, dir
}

func browserRequest(t *testing.T, s *Server, c *Client, op, path string, offset int64) browserResult {
	t.Helper()
	b, _ := json.Marshal(mediaControlMessage{V: 1, Op: op, Path: path, ID: "test", Offset: offset})
	s.handleClientInput(c, append([]byte{'6'}, b...))
	select {
	case data := <-c.send:
		var result browserResult
		if len(data) < 2 || data[0] != 'f' || json.Unmarshal(data[1:], &result) != nil || result.Op != "file" || result.ID != "test" {
			t.Fatalf("bad response %q", data)
		}
		return result
	case <-time.After(3 * time.Second):
		t.Fatal("file response timed out")
		return browserResult{}
	}
}

func TestBrowserPermissions(t *testing.T) {
	s, c, dir := browserServer(t)
	if got := s.hubPrefsForTest(c); got != "socket" {
		t.Fatalf("hub capability %v", got)
	}
	for _, flag := range []*bool{&c.noBrowse, &c.readOnly, &s.options.PermitWrite, &s.options.FileBrowser} {
		*flag = !*flag
		if s.canBrowse(c) || s.hubPrefsForTest(c) != nil {
			t.Fatal("forbidden file browser capability")
		}
		mediaControl(s, c, mediaControlMessage{Op: "cwd", ID: "blocked"})
		if c.fileBusy != 0 || len(c.send) > 0 {
			t.Fatal("unauthorized job")
		}
		*flag = !*flag
	}
	outside := writeMediaFile(t, t.TempDir(), "outside", 16)
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(dir, "pipe"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{outside, "../outside", "link", "pipe", "."} {
		if r := browserRequest(t, s, c, "read", path, 0); r.Error == "" || r.Data != "" {
			t.Errorf("unexpected access to %q", path)
		}
	}
}
func (s *Server) hubPrefsForTest(c *Client) any {
	h := &hubManager{server: s}
	return h.terminalPreferences(c)["file-browser"]
}

func TestBrowserDirectoryAndRead(t *testing.T) {
	s, c, dir := browserServer(t)
	if err := os.Mkdir(filepath.Join(dir, "album"), 0700); err != nil {
		t.Fatal(err)
	}
	s.sessionManager.slave.(*mediaSlave).dir = filepath.Join(dir, "album")
	if r := browserRequest(t, s, c, "cwd", "", 0); r.Path != "album" || r.Root != dir {
		t.Fatalf("cwd %+v", r)
	}
	if r := browserRequest(t, s, c, "list", ".", 0); len(r.Entries) != 1 || !r.Entries[0].Dir {
		t.Fatalf("list %+v", r)
	}
	path := writeMediaFile(t, dir, "test.bin", mediaChunkSize+10)
	r := browserRequest(t, s, c, "read", "test.bin", mediaChunkSize)
	data, _ := base64.StdEncoding.DecodeString(r.Data)
	expected, _ := os.ReadFile(path)
	if !bytes.Equal(data, expected[mediaChunkSize:]) {
		t.Fatal("incorrect read")
	}
	for _, offset := range []int64{-1, int64(len(expected) + 1)} {
		if r := browserRequest(t, s, c, "read", "test.bin", offset); r.Error == "" {
			t.Fatal("invalid offset")
		}
	}
}
func TestBrowserRangeAndTicketLifetime(t *testing.T) {
	s, c, dir := browserServer(t)
	file := writeMediaFile(t, dir, "data.bin", 1024)
	serve := func(key string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/-/file?key="+key, nil)
		req.Header.Set("Range", "bytes=1-3")
		s.serveBrowserFile(w, req)
		return w
	}
	r := browserRequest(t, s, c, "stat", "data.bin", 0)
	if r.Ticket == "" || serve("invalid").Code != 404 {
		t.Fatal("ticket validation")
	}
	w := serve(r.Ticket)
	if w.Code != 206 || !bytes.Equal(w.Body.Bytes(), []byte{7, 14, 21}) || w.Header().Get("Content-Disposition") == "" {
		t.Fatalf("bad range %+v", w)
	}
	next := browserRequest(t, s, c, "stat", "data.bin", 0)
	if serve(r.Ticket).Code != 404 {
		t.Fatal("old ticket still valid")
	}
	if err := os.Rename(file, file+".old"); err != nil {
		t.Fatal(err)
	}
	writeMediaFile(t, dir, "data.bin", 1024)
	if serve(next.Ticket).Code != 404 {
		t.Fatal("replaced file accessible")
	}
	next = browserRequest(t, s, c, "stat", "data.bin", 0)
	s.sessionManager.mu.Lock()
	s.sessionManager.removeClientLocked(c, time.Now())
	s.sessionManager.mu.Unlock()
	if serve(next.Ticket).Code != 404 {
		t.Fatal("disconnected client ticket still valid")
	}
}
func TestBrowserPreviews(t *testing.T) {
	s, c, dir := browserServer(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1024, 512))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test.png"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	r := browserRequest(t, s, c, "thumbnail", "test.png", 0)
	data, _ := base64.StdEncoding.DecodeString(r.Data)
	cfg, typ, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || typ != "jpeg" || cfg.Width > 512 {
		t.Fatalf("thumbnail %v %s %+v", err, typ, cfg)
	}
	for _, name := range []string{"files.zip", "files.tar"} {
		buf.Reset()
		if name == "files.zip" {
			z := zip.NewWriter(&buf)
			if _, err := z.Create("readme"); err != nil {
				t.Fatal(err)
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
		} else {
			a := tar.NewWriter(&buf)
			if err := a.WriteHeader(&tar.Header{Name: "readme"}); err != nil {
				t.Fatal(err)
			}
			if err := a.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		r = browserRequest(t, s, c, "archive", name, 0)
		if len(r.Entries) != 1 || r.Entries[0].Name != "readme" {
			t.Fatalf("archive %+v", r)
		}
	}
}

func TestBrowserHelperSharesRoot(t *testing.T) {
	s, c, dir := browserServer(t)
	outside := writeMediaFile(t, t.TempDir(), "outside", 32)
	inside := writeMediaFile(t, dir, "inside", 32)
	for _, path := range []string{outside, inside} {
		mediaControl(s, c, mediaControlMessage{V: 1, ID: "test", Op: "open", Token: s.mediaToken, Path: path})
		ev := readMediaEvent(t, c, time.Second)
		if (ev.Op == "offer") != (path == inside) {
			t.Fatalf("unexpected offer %+v", ev)
		}
	}
	mediaControl(s, c, mediaControlMessage{V: 1, ID: "test", Op: "cancel"})
}

func TestBrowserLargeFileRange(t *testing.T) {
	s, c, dir := browserServer(t)
	f, err := os.Create(filepath.Join(dir, "large.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	const offset = 2 << 30
	if _, err = f.WriteAt([]byte("tail"), offset); err != nil {
		t.Fatal(err)
	}
	f.Close()
	r := browserRequest(t, s, c, "stat", "large.mp4", 0)
	if r.Size != offset+4 || r.Mime != "video/mp4" {
		t.Fatalf("stat %+v", r)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/-/file?key="+r.Ticket, nil)
	req.Header.Set("Range", "bytes=-4")
	s.serveBrowserFile(w, req)
	if w.Code != 206 || w.Body.String() != "tail" || w.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("range %d %v", w.Code, w.Header())
	}
}

func TestBrowserActionCapabilities(t *testing.T) {
	s, c, _ := browserServer(t)
	for _, write := range []bool{true, false} {
		for _, remove := range []bool{true, false} {
			s.options.FileBrowserWrite = write
			s.options.FileBrowserDelete = remove
			r := browserRequest(t, s, c, "cwd", ".", 0)
			if r.Error != "" || r.Write != write || r.Move != (write && canMoveBrowserFiles) || r.Delete != (write && remove) {
				t.Fatalf("write=%v delete=%v: %+v", write, remove, r)
			}
		}
	}
}

func TestBrowserActions(t *testing.T) {
	s, c, dir := browserServer(t)
	run := func(op, name, dest, key, data string, n int64, ok bool) browserResult {
		t.Helper()
		r, err := c.actions.run(s, mediaControlMessage{Op: op, Path: name, Dest: dest, Token: key, Data: data, Offset: n})
		if ok != (err == nil) {
			t.Fatalf("%s %q got %v", op, name, err)
		}
		return r
	}
	run("mkdir", "test", "", "", "", 0, false)
	s.options.FileBrowserWrite = true
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../bad", "/abs", "escape/bad", "."} {
		run("mkdir", p, "", "", "", 0, false)
		run("begin", p, "", "", "", 0, false)
	}
	run("mkdir", "test", "", "", "", 0, true)
	upload := func(ok bool) {
		key := run("begin", "test/a", "", "", "", 0, true).Ticket
		run("append", "", "", "wrong", "YWJj", 0, false)
		run("append", "", "", key, "YWJj", 0, true)
		run("finish", "", "", key, "", 3, ok)
	}
	upload(true)
	upload(false)
	if b, err := os.ReadFile(filepath.Join(dir, "test/a")); err != nil || string(b) != "abc" {
		t.Fatal(string(b), err)
	}
	run("move", "test/a", "escape/a", "", "", 0, false)
	run("move", "test/a", "test", "", "", 0, false)
	run("remove", "test/a", "", "", "", 0, false)
	s.options.FileBrowserDelete = true
	run("remove", "test", "", "", "", 0, false)
	run("remove", "test/a", "", "", "", 0, true)
	run("remove", "test", "", "", "", 0, true)
	run("begin", "pending", "", "", "", 0, true)
	c.actions.disconnect()
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}

func TestBrowserRangeBoundToSelection(t *testing.T) {
	s, c, dir := browserServer(t)
	writeMediaFile(t, dir, "first", 128)
	writeMediaFile(t, dir, "second", 128)
	stat := browserRequest(t, s, c, "stat", "first", 0)
	if !stat.Range || stat.Ticket == "" {
		t.Fatal(stat)
	}
	read := func(ok bool) {
		s.handleBrowserRequest(c, mediaControlMessage{Op: "range", Token: stat.Ticket, ID: "internal", Path: "second", Offset: 125})
		select {
		case msg := <-c.send:
			var r browserResult
			if json.Unmarshal(msg[1:], &r) != nil || ok != (r.Error == "") || ok && len(r.Data) != 4 {
				t.Fatal(string(msg))
			}
		case <-time.After(time.Second):
			t.Fatal("timeout")
		}
	}
	read(true)
	browserRequest(t, s, c, "stat", "second", 0)
	read(false)
}
