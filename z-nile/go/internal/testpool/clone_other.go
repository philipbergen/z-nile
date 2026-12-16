//go:build !darwin

package testpool

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// CloneDir copies directory src to non-existent dst on non-macOS platforms, refusing symlink sources and existing targets.
func CloneDir(src, dst string) (string, error) {
	if src == "" || dst == "" {
		return "", errors.New("testpool: CloneDir requires non-empty src and dst")
	}
	st, err := os.Lstat(src)
	if err != nil {
		return "", fmt.Errorf("testpool: CloneDir lstat src %s: %w", src, err)
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return "", fmt.Errorf("testpool: CloneDir refuses non-directory or symlink source %s", src)
	}
	if _, err := os.Lstat(dst); err == nil {
		return "", fmt.Errorf("testpool: CloneDir destination %s already exists: %w", dst, syscall.EEXIST)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("testpool: CloneDir lstat dst %s: %w", dst, err)
	}
	if err := copyDirRecursiveOther(src, dst); err != nil {
		return "", err
	}
	return "copy", nil
}

func copyDirRecursiveOther(src, dst string) error {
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
			if err := copyDirRecursiveOther(sPath, dPath); err != nil {
				_ = os.RemoveAll(dst)
				return err
			}
			continue
		}
		in, err := os.Open(sPath)
		if err != nil {
			_ = os.RemoveAll(dst)
			return err
		}
		out, err := os.OpenFile(dPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			in.Close()
			_ = os.RemoveAll(dst)
			return err
		}
		_, cerr := io.Copy(out, in)
		in.Close()
		if err := errors.Join(cerr, out.Close()); err != nil {
			_ = os.RemoveAll(dst)
			return err
		}
	}
	return nil
}
