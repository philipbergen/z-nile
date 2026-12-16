//go:build darwin

package testpool

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	sysClonefileat = 462
	darwinATFDCWD  = -2
)

// CloneDir clones directory src to non-existent dst using macOS APFS clonefileat(2), falling back to copy only on EXDEV or ENOTSUP.
func CloneDir(src, dst string) (string, error) {
	if err := validateCloneArgs(src, dst); err != nil {
		return "", err
	}
	srcPtr, err := syscall.BytePtrFromString(src)
	if err != nil {
		return "", err
	}
	dstPtr, err := syscall.BytePtrFromString(dst)
	if err != nil {
		return "", err
	}
	fdCwd := darwinATFDCWD
	_, _, errno := syscall.Syscall6(
		sysClonefileat,
		uintptr(fdCwd),
		uintptr(unsafe.Pointer(srcPtr)),
		uintptr(fdCwd),
		uintptr(unsafe.Pointer(dstPtr)),
		0,
		0,
	)
	if errno == 0 {
		return "clone", nil
	}
	if errno == syscall.EXDEV || errno == syscall.ENOTSUP {
		if err := copyDirRecursive(src, dst); err != nil {
			return "", err
		}
		return "copy", nil
	}
	return "", fmt.Errorf("testpool: clonefileat %s -> %s: %w", src, dst, errno)
}

func validateCloneArgs(src, dst string) error {
	if src == "" || dst == "" {
		return errors.New("testpool: CloneDir requires non-empty src and dst")
	}
	st, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("testpool: CloneDir lstat src %s: %w", src, err)
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return fmt.Errorf("testpool: CloneDir refuses non-directory or symlink source %s", src)
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("testpool: CloneDir destination %s already exists: %w", dst, syscall.EEXIST)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("testpool: CloneDir lstat dst %s: %w", dst, err)
	}
	return nil
}

func copyDirRecursive(src, dst string) error {
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return fmt.Errorf("testpool: refusing to copy non-directory or symlink %s", src)
	}
	if err := os.Mkdir(dst, st.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	for _, entry := range entries {
		sPath := filepath.Join(src, entry.Name())
		dPath := filepath.Join(dst, entry.Name())
		info, err := os.Lstat(sPath)
		if err != nil {
			_ = os.RemoveAll(dst)
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			_ = os.RemoveAll(dst)
			return fmt.Errorf("testpool: refusing symlink inside template %s", sPath)
		}
		if info.IsDir() {
			if err := copyDirRecursive(sPath, dPath); err != nil {
				_ = os.RemoveAll(dst)
				return err
			}
			continue
		}
		if err := copyRegularFile(sPath, dPath, info.Mode().Perm()); err != nil {
			_ = os.RemoveAll(dst)
			return err
		}
	}
	return nil
}

func copyRegularFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, cerr := io.Copy(out, in)
	if err := errors.Join(cerr, out.Close()); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}
