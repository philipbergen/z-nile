// Package fsx provides symlink-safe atomic file replacement and SHA-256 hashing helpers.
package fsx

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	defaultPerm = os.FileMode(0o644)
	maxTmpTries = 16
)

// ReplaceFile atomically replaces dest with content without following symlinks at dest.
func ReplaceFile(dest string, content []byte, perm os.FileMode) error {
	return ReplaceFileFromReader(dest, bytes.NewReader(content), perm)
}

// ReplaceFileFromReader atomically replaces dest with data from r without following symlinks at dest.
func ReplaceFileFromReader(dest string, r io.Reader, perm os.FileMode) error {
	if dest == "" {
		return errors.New("replace-file: destination path is empty")
	}
	if strings.HasSuffix(dest, "/") || strings.HasSuffix(dest, string(filepath.Separator)) {
		return fmt.Errorf("replace-file: %s ends with a path separator; refusing", dest)
	}
	base := filepath.Base(dest)
	if base == "" || base == "." || base == ".." {
		return fmt.Errorf("replace-file: %s has invalid filename %q; refusing", dest, base)
	}
	info, err := os.Lstat(dest)
	if err == nil {
		if info.IsDir() {
			return fmt.Errorf("replace-file: %s is a directory; refusing", dest)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace-file: lstat %s: %w", dest, err)
	}

	mode := perm
	if mode == 0 {
		mode = defaultPerm
	}
	dir := filepath.Dir(dest)
	var (
		f       *os.File
		tmpPath string
	)
	for i := 0; i < maxTmpTries; i++ {
		var rnd [8]byte
		if _, err := rand.Read(rnd[:]); err != nil {
			return fmt.Errorf("replace-file: %s: random suffix: %w", dest, err)
		}
		candidate := filepath.Join(dir, fmt.Sprintf(".%s.zn-tmp.%d.%s", base, os.Getpid(), hex.EncodeToString(rnd[:])))
		file, oerr := os.OpenFile(candidate, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode)
		if oerr == nil {
			f = file
			tmpPath = candidate
			break
		}
		if !errors.Is(oerr, os.ErrExist) {
			return fmt.Errorf("replace-file: %s: create temp file: %w", dest, oerr)
		}
	}
	if f == nil {
		return fmt.Errorf("replace-file: %s: no free temporary name after %d attempts", dest, maxTmpTries)
	}

	cleanup := func() {
		_ = os.Remove(tmpPath)
	}
	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		cleanup()
		return fmt.Errorf("replace-file: %s: chmod: %w", dest, err)
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		cleanup()
		return fmt.Errorf("replace-file: %s: write: %w", dest, err)
	}
	if err := f.Close(); err != nil {
		cleanup()
		return fmt.Errorf("replace-file: %s: close: %w", dest, err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		cleanup()
		return fmt.Errorf("replace-file: %s: rename: %w", dest, err)
	}
	return nil
}

// SHA256Bytes returns the lowercase 64-character hexadecimal SHA-256 digest of data.
func SHA256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SHA256Reader returns the lowercase 64-character hexadecimal SHA-256 digest of r.
func SHA256Reader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// SHA256File returns the lowercase 64-character hexadecimal SHA-256 digest of the file at path.
func SHA256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return SHA256Reader(f)
}
