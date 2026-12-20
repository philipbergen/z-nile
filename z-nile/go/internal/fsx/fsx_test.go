package fsx_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/fsx"
)

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}

func TestReplaceFileBasicAndPermissions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dest := filepath.Join(dir, "file.txt")
	if err := fsx.ReplaceFile(dest, []byte("hello\n"), 0); err != nil {
		t.Fatalf("ReplaceFile default perm: %v", err)
	}
	st, err := os.Lstat(dest)
	if err != nil || st.Mode().Perm() != 0o644 {
		t.Fatalf("default perm = %v, err = %v", st.Mode(), err)
	}
	if err := fsx.ReplaceFile(dest, []byte("updated\n"), 0o600); err != nil {
		t.Fatalf("ReplaceFile overwrite: %v", err)
	}
	b, err := os.ReadFile(dest)
	if err != nil || string(b) != "updated\n" {
		t.Fatalf("content = %q, err = %v", string(b), err)
	}
	st, err = os.Lstat(dest)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("perm = %v, err = %v", st.Mode(), err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("leftover files: %d", len(entries))
	}
}

func TestReplaceFileSymlinksAndRefusals(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Symlink to regular file
	victim := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileLink := filepath.Join(dir, "file-link")
	if err := os.Symlink(victim, fileLink); err != nil {
		t.Fatal(err)
	}
	if err := fsx.ReplaceFile(fileLink, []byte("new\n"), 0o644); err != nil {
		t.Fatalf("ReplaceFile file symlink: %v", err)
	}
	if info, err := os.Lstat(fileLink); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("fileLink is still a symlink")
	}
	if b, err := os.ReadFile(victim); err != nil || string(b) != "keep\n" {
		t.Fatalf("victim mutated: %q, %v", string(b), err)
	}

	// Symlink to directory
	realDir := filepath.Join(dir, "real-dir")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(dir, "dir-link")
	if err := os.Symlink(realDir, dirLink); err != nil {
		t.Fatal(err)
	}
	if err := fsx.ReplaceFile(dirLink, []byte("replaced\n"), 0o644); err != nil {
		t.Fatalf("ReplaceFile dir symlink: %v", err)
	}
	if info, err := os.Lstat(dirLink); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("dirLink is still a symlink")
	}
	if fi, err := os.Stat(realDir); err != nil || !fi.IsDir() {
		t.Fatal("realDir damaged")
	}

	// Dangling symlink
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "missing"), dangling); err != nil {
		t.Fatal(err)
	}
	if err := fsx.ReplaceFile(dangling, []byte("solid\n"), 0o644); err != nil {
		t.Fatalf("ReplaceFile dangling symlink: %v", err)
	}
	if info, err := os.Lstat(dangling); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("dangling is still a symlink")
	}

	// Refusals: empty, trailing slash, ".", "..", real directory
	for _, bad := range []string{"", ".", "..", filepath.Join(dir, "sub") + "/", realDir, dirLink + "/"} {
		if err := fsx.ReplaceFile(bad, []byte("x"), 0o644); err == nil {
			t.Errorf("ReplaceFile(%q) succeeded, want error", bad)
		}
	}

	// Reader failure cleans up temp file
	cleanDir := t.TempDir()
	if err := fsx.ReplaceFileFromReader(filepath.Join(cleanDir, "out.txt"), failingReader{}, 0o644); err == nil {
		t.Fatal("ReplaceFileFromReader succeeded on failing reader")
	}
	if entries, err := os.ReadDir(cleanDir); err != nil || len(entries) != 0 {
		t.Fatalf("leftover temp files after error: %d", len(entries))
	}
}

// serial: a subprocess helper that other tests start
func TestSHA256Helpers(t *testing.T) {
	const emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	const abcHash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

	if got := fsx.SHA256Bytes(nil); got != emptyHash {
		t.Fatalf("SHA256Bytes(nil) = %q", got)
	}
	if got := fsx.SHA256Bytes([]byte("abc")); got != abcHash {
		t.Fatalf("SHA256Bytes(abc) = %q", got)
	}
	if got, err := fsx.SHA256Reader(strings.NewReader("abc")); err != nil || got != abcHash {
		t.Fatalf("SHA256Reader = %q, %v", got, err)
	}
	if _, err := fsx.SHA256Reader(failingReader{}); err == nil {
		t.Fatal("SHA256Reader succeeded on failing reader")
	}
	p := filepath.Join(t.TempDir(), "abc.txt")
	if err := fsx.ReplaceFileFromReader(p, bytes.NewReader([]byte("abc")), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := fsx.SHA256File(p); err != nil || got != abcHash {
		t.Fatalf("SHA256File = %q, %v", got, err)
	}
	if _, err := fsx.SHA256File(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("SHA256File succeeded on missing file")
	}
}
