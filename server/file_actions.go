package server

import (
	"crypto/rand"
	"encoding/base64"
	"io/fs"
	"os"
	"path"
	"sync"
)

func sameBrowserFile(i os.FileInfo, t *browserTicket) bool {
	return t.info != nil && os.SameFile(i, t.info) && i.Size() == t.info.Size() && i.ModTime().Equal(t.info.ModTime())
}

// One uncommitted upload per connection. Keep disk operations off the session lock.
type browserActions struct {
	mu             sync.Mutex
	closed         bool
	dir            *os.Root
	file           *os.File
	tmp, dest, key string
	offset         int64
}

func (a *browserActions) cleanup() {
	if a.dir != nil {
		a.file.Close()
		a.dir.Remove(a.tmp)
		a.dir.Close()
		a.dir = nil
		a.key = ""
	}
}
func (a *browserActions) disconnect() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.cleanup()
}

func (a *browserActions) run(s *Server, m mediaControlMessage) (r browserResult, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || !s.options.FileBrowserWrite {
		return r, fs.ErrPermission
	}
	root := s.fileRoot
	switch m.Op {
	case "append", "finish", "abort":
		if a.dir == nil || a.key != m.Token {
			return r, fs.ErrInvalid
		}
		defer func() {
			if m.Op != "append" || err != nil {
				a.cleanup()
			}
		}()
		if m.Op == "abort" {
			return r, nil
		}
		if m.Offset != a.offset {
			return r, fs.ErrInvalid
		}
		if m.Op == "finish" {
			if err = a.file.Sync(); err != nil {
				return r, err
			}
			// Link publishes the complete file atomically and fails if the name exists.
			return r, a.dir.Link(a.tmp, a.dest)
		}
		b, e := base64.StdEncoding.DecodeString(m.Data)
		if e != nil || len(b) == 0 || a.offset+int64(len(b)) > 512<<20 {
			return r, fs.ErrInvalid
		}
		n, e := a.file.Write(b)
		a.offset += int64(n)
		r.Offset = a.offset
		return r, e
	}
	if !fs.ValidPath(m.Path) || m.Path == "." {
		return r, fs.ErrInvalid
	}
	switch m.Op {
	case "begin":
		a.cleanup()
		dir, e := root.OpenRoot(path.Dir(m.Path))
		if e != nil {
			return r, e
		}
		tmp := ".gotty-" + rand.Text()
		f, e := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			dir.Close()
			return r, e
		}
		a.dir, a.file, a.tmp, a.dest, a.key, a.offset = dir, f, tmp, path.Base(m.Path), rand.Text(), 0
		r.Ticket = a.key
		return r, nil
	case "mkdir":
		return r, root.Mkdir(m.Path, 0700)
	case "move", "remove":
		info, e := root.Lstat(m.Path)
		if e != nil || !(info.IsDir() || info.Mode().IsRegular()) {
			return r, fs.ErrInvalid
		}
		if m.Op == "remove" {
			if !s.options.FileBrowserDelete {
				return r, fs.ErrPermission
			}
			return r, root.Remove(m.Path)
		}
		if !fs.ValidPath(m.Dest) || m.Dest == "." {
			return r, fs.ErrInvalid
		}
		return r, moveBrowserFile(root, m.Path, m.Dest)
	}
	return r, fs.ErrInvalid
}
