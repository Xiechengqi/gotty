//go:build !linux && !darwin

package server

import (
	"io/fs"
	"os"
)

const canMoveBrowserFiles = false

// Never fall back to a replacing rename on platforms without RENAME_NOREPLACE.
func moveBrowserFile(root *os.Root, src, dst string) error {
	return fs.ErrInvalid
}
