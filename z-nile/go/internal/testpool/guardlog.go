package testpool

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// ReadGuardLog safely inspects <reqDir>/guard/opened.log without following symlinks or blocking on FIFOs.
func ReadGuardLog(reqDir string) (violated bool, log string, err error) {
	rst, err := os.Lstat(reqDir)
	if err != nil || rst.Mode()&os.ModeSymlink != 0 || !rst.IsDir() {
		return true, "browser-guard request directory missing or tampered", nil
	}
	guardDir := filepath.Join(reqDir, "guard")
	gst, err := os.Lstat(guardDir)
	if err != nil || gst.Mode()&os.ModeSymlink != 0 || !gst.IsDir() {
		return true, "browser-guard directory missing or tampered", nil
	}
	logPath := filepath.Join(guardDir, "opened.log")
	lst, err := os.Lstat(logPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, "", nil
		}
		return true, "browser-guard log unreadable", err
	}
	if lst.Mode()&os.ModeSymlink != 0 || !lst.Mode().IsRegular() {
		return true, "browser-guard log tampered (symlink or non-regular file)", nil
	}
	fd, err := syscall.Open(logPath, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, syscall.ENOENT) {
			return false, "", nil
		}
		return true, "browser-guard log open refused (symlink or non-regular file)", nil
	}
	f := os.NewFile(uintptr(fd), logPath)
	defer f.Close()
	fst, err := f.Stat()
	if err != nil || !fst.Mode().IsRegular() {
		return true, "browser-guard log tampered (non-regular descriptor)", nil
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxGuardLogBytes))
	if err != nil {
		return true, "browser-guard log read error", err
	}
	if len(data) == 0 {
		return false, "", nil
	}
	return true, string(data), nil
}
