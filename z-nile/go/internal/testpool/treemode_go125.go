//go:build go1.25

package testpool

import (
	"os"
	"path/filepath"
)

// makeTreeWritable makes every folder of the tree at path writable, readable and searchable by its owner. Each folder's
// mode is changed from its parent's handle (os.Root.Chmod, which refuses a symlink that leaves the root) before the
// folder is opened, so a folder left at 0300 or 0000 is opened too. A folder swapped for a symlink between the walk and
// the change cannot be timed in a test; os.Root is what keeps it inside the tree.
func makeTreeWritable(path string) {
	parent, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return
	}
	defer parent.Close()
	chmodChildIn(parent, filepath.Base(path), 0)
}

func chmodChildIn(parent *os.Root, name string, depth int) {
	if depth > 256 {
		return
	}
	if st, err := parent.Lstat(name); err != nil || !st.IsDir() {
		return
	}
	_ = parent.Chmod(name, 0o700)
	r, err := parent.OpenRoot(name)
	if err != nil {
		return
	}
	defer r.Close()
	f, err := r.Open(".")
	if err != nil {
		return
	}
	entries, _ := f.ReadDir(-1)
	_ = f.Close()
	for _, e := range entries {
		if e.IsDir() {
			chmodChildIn(r, e.Name(), depth+1)
		}
	}
}
