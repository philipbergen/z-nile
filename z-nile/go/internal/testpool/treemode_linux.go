//go:build linux && !go1.25 && (amd64 || arm64)

package testpool

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// oPath is Linux O_PATH (010000000) on amd64 and arm64. Go's syscall package does not export it.
// This file is not built for other architectures, where that constant is a different flag.
const oPath = 0o10000000

// beforePinnedChmod, when a test sets it, runs after the directory inode is known and before its mode changes.
// The test uses that instant to swap the name for a symlink. Production leaves it nil.
var beforePinnedChmod func(parentFd int, name string)

// makeTreeWritable makes every folder of the tree at path writable, readable and searchable by its owner.
// Go 1.24 has no os.Root.Chmod, and opening a folder left at 0000 fails on Linux before its mode can change.
// Each name is looked up from its parent's descriptor with O_PATH|O_NOFOLLOW, which does not need the target's
// own mode and does not follow a symlink. The mode change uses that same descriptor, so a name swapped for a
// symlink in between cannot be followed.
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
	defer syscall.Close(fd)
	var st syscall.Stat_t
	if err = syscall.Fstat(fd, &st); err != nil || st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return
	}
	if beforePinnedChmod != nil {
		beforePinnedChmod(parentFd, name)
	}
	// fchmod on an O_PATH descriptor returns EBADF. chmod of /proc/self/fd/<fd> changes this inode and
	// does not look the name up again, so a symlink now sitting at that name is not followed.
	if err = syscall.Chmod(fmt.Sprintf("/proc/self/fd/%d", fd), 0o700); err != nil {
		return
	}
	dirfd, err := syscall.Openat(parentFd, name, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return
	}
	var st2 syscall.Stat_t
	if err = syscall.Fstat(dirfd, &st2); err != nil || st2.Dev != st.Dev || st2.Ino != st.Ino {
		_ = syscall.Close(dirfd)
		return
	}
	f := os.NewFile(uintptr(dirfd), name)
	names, _ := f.Readdirnames(-1)
	for _, n := range names {
		chmodChildAt(int(f.Fd()), n, depth+1)
	}
	_ = f.Close()
}
