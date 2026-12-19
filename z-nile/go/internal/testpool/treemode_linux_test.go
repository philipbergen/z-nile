//go:build linux && !go1.25 && (amd64 || arm64)

package testpool

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPinnedChmodIgnoresASwappedSymlink: after the walk has the directory's inode, replacing the name with a
// symlink must not chmod the symlink's target. The original inode is still made writable.
// serial: mutates package-level beforePinnedChmod hook
func TestPinnedChmodIgnoresASwappedSymlink(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	outside := filepath.Join(root, "outside")
	if err := os.Mkdir(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(tree, 0o750); err != nil {
		t.Fatal(err)
	}
	beforePinnedChmod = func(_ int, name string) {
		if name != "tree" {
			return
		}
		if err := os.Rename(tree, tree+".real"); err != nil {
			t.Errorf("rename: %v", err)
		}
		if err := os.Symlink(outside, tree); err != nil {
			t.Errorf("symlink: %v", err)
		}
	}
	t.Cleanup(func() { beforePinnedChmod = nil })
	makeTreeWritable(tree)
	st, err := os.Stat(outside)
	if err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("symlink target mode = %v %v, want 755", st.Mode().Perm(), err)
	}
	st, err = os.Stat(tree + ".real")
	if err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("pinned inode mode = %v %v, want 700", st.Mode().Perm(), err)
	}
}
