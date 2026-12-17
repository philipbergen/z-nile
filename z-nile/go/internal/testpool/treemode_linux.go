//go:build linux && !go1.25

package testpool

import (
	"os"
	"path/filepath"
	"syscall"
)

// oPath is Linux O_PATH (010000000). Go's syscall package does not export it on amd64.
const oPath = 0o10000000

// makeTreeWritable makes every folder of the tree at path writable, readable and searchable by its owner.
// Go 1.24 has no os.Root.Chmod, and opening a folder left at 0000 fails on Linux before its mode can change.
// Each name is looked up from its parent's descriptor with O_PATH (that does not need the target's own mode and
// does not follow a symlink). A directory is then chmodded from the parent and only then opened.
func makeTreeWritable(path string) {
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return
	}
	defer parent.Close()
	chmodChildAt(int(parent.Fd()), filepath.Base(path), 0)
}

func chmodChildAt(parentFd int, name string, depth int) {
	if depth > 256 || name == "" || name == "." || name == ".." {
		return
	}
	fd, err := syscall.Openat(parentFd, name, oPath|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return
	}
	var st syscall.Stat_t
	err = syscall.Fstat(fd, &st)
	_ = syscall.Close(fd)
	if err != nil || st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return
	}
	if err := syscall.Fchmodat(parentFd, name, 0o700, 0); err != nil {
		return
	}
	dirfd, err := syscall.Openat(parentFd, name, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return
	}
	f := os.NewFile(uintptr(dirfd), name)
	names, _ := f.Readdirnames(-1)
	for _, n := range names {
		chmodChildAt(int(f.Fd()), n, depth+1)
	}
	_ = f.Close()
}
