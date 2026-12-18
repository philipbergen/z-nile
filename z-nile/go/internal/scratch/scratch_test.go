package scratch_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"znile/internal/scratch"
)

func TestStampNoIndex(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	dir := filepath.Join(base, "worktree")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Stamps a fresh directory with .metadata_never_index and macOS backup xattr.
	if err := scratch.StampNoIndex(dir); err != nil {
		t.Fatalf("StampNoIndex fresh dir failed: %v", err)
	}
	marker := filepath.Join(dir, ".metadata_never_index")
	info, err := os.Lstat(marker)
	if err != nil {
		t.Fatalf("missing marker: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("marker mode = %v, want regular file", info.Mode())
	}
	if runtime.GOOS == "darwin" {
		out, xerr := exec.Command("xattr", "-s", "-px", scratch.BackupExcludeAttr, dir).CombinedOutput()
		if xerr != nil {
			t.Fatalf("missing backup xattr: %v (%s)", xerr, string(out))
		}
		hex := strings.ToLower(strings.Join(strings.Fields(string(out)), ""))
		if hex != scratch.BackupExcludeHex {
			t.Fatalf("backup xattr hex = %q, want %q", hex, scratch.BackupExcludeHex)
		}
	}

	// Second call is idempotent and leaves marker mtime untouched.
	mtimeBefore := info.ModTime()
	if err := scratch.StampNoIndex(dir); err != nil {
		t.Fatalf("StampNoIndex idempotent failed: %v", err)
	}
	infoAfter, err := os.Lstat(marker)
	if err != nil {
		t.Fatal(err)
	}
	if !infoAfter.ModTime().Equal(mtimeBefore) {
		t.Fatalf("idempotent stamp modified marker mtime: %v -> %v", mtimeBefore, infoAfter.ModTime())
	}

	// Replaces a symlink at .metadata_never_index without writing through to its target.
	dirSym := filepath.Join(base, "with-symlink-marker")
	if err := os.MkdirAll(dirSym, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(base, "victim.txt")
	if err := os.WriteFile(victim, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	symMarker := filepath.Join(dirSym, ".metadata_never_index")
	if err := os.Symlink(victim, symMarker); err != nil {
		t.Fatal(err)
	}
	if err := scratch.StampNoIndex(dirSym); err != nil {
		t.Fatalf("StampNoIndex over symlink marker failed: %v", err)
	}
	mi, err := os.Lstat(symMarker)
	if err != nil || !mi.Mode().IsRegular() {
		t.Fatalf("symlink marker was not replaced with regular file: %v %v", mi, err)
	}
	gotVictim, err := os.ReadFile(victim)
	if err != nil || string(gotVictim) != "untouched" {
		t.Fatalf("victim changed: %q %v", string(gotVictim), err)
	}

	// Refuses a symlinked directory target without stamping the target.
	realTarget := filepath.Join(base, "real-target")
	if err := os.MkdirAll(realTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(base, "link-dir")
	if err := os.Symlink(realTarget, linkDir); err != nil {
		t.Fatal(err)
	}
	if err := scratch.StampNoIndex(linkDir); err == nil {
		t.Fatal("expected refusal for symlinked directory")
	}
	if _, err := os.Lstat(filepath.Join(realTarget, ".metadata_never_index")); !os.IsNotExist(err) {
		t.Fatalf("stamped through symlinked directory: %v", err)
	}

	// Refuses a regular file target and missing target.
	if err := scratch.StampNoIndex(victim); err == nil {
		t.Fatal("expected refusal for regular file target")
	}
	if err := scratch.StampNoIndex(filepath.Join(base, "does-not-exist")); err == nil {
		t.Fatal("expected refusal for missing target")
	}

	// Refuses a real directory at .metadata_never_index.
	dirBadMarker := filepath.Join(base, "bad-marker-dir")
	if err := os.MkdirAll(filepath.Join(dirBadMarker, ".metadata_never_index"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := scratch.StampNoIndex(dirBadMarker); err == nil {
		t.Fatal("expected refusal when .metadata_never_index is a directory")
	}
}
