//go:build linux || darwin

package server

import (
	"golang.org/x/sys/unix"
	"os"
	"path"
)

const canMoveBrowserFiles = true

func moveBrowserFile(root *os.Root, src, dst string) error {
	from, err := root.OpenFile(path.Dir(src), unix.O_DIRECTORY|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := root.OpenFile(path.Dir(dst), unix.O_DIRECTORY|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer to.Close()
	return renameExclusive(from, path.Base(src), to, path.Base(dst))
}
