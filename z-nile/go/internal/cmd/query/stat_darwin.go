//go:build darwin

package query

import (
	"io/fs"
	"syscall"
)

func fileKey(info fs.FileInfo) (ino, size uint64, mtimeNs, ctimeNs int64, ok bool) {
	sys, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, 0, 0, false
	}
	return sys.Ino, uint64(sys.Size), sys.Mtimespec.Nano(), sys.Ctimespec.Nano(), true
}
