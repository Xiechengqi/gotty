package server

import (
	"golang.org/x/sys/unix"
	"os"
	"runtime"
)

func renameExclusive(from *os.File, src string, to *os.File, dst string) error {
	defer runtime.KeepAlive(from)
	defer runtime.KeepAlive(to)
	return unix.Renameat2(int(from.Fd()), src, int(to.Fd()), dst, unix.RENAME_NOREPLACE)
}
