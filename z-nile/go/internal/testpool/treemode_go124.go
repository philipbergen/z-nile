//go:build !go1.25 && !(linux && (amd64 || arm64))

package testpool

import "os"

// makeTreeWritable, before Go 1.25 (no os.Root.Chmod): each folder is opened inside the tree and its mode changed
// through its own handle, which needs the folder's read bit, so a folder left at 0300 or 0000 stays.
func makeTreeWritable(path string) {
	if r, err := os.OpenRoot(path); err == nil {
		chmodTreeIn(r, 0)
		_ = r.Close()
	}
}

// chmodTreeIn makes every folder under r writable by its owner, opening each one inside r (a symlink that leaves the
// tree is refused) and changing its mode through that handle.
func chmodTreeIn(r *os.Root, depth int) {
	if depth > 256 {
		return
	}
	f, err := r.Open(".")
	if err != nil {
		return
	}
	_ = f.Chmod(0o700)
	entries, _ := f.ReadDir(-1)
	_ = f.Close()
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub, err := r.OpenRoot(e.Name())
		if err != nil {
			continue
		}
		chmodTreeIn(sub, depth+1)
		_ = sub.Close()
	}
}
