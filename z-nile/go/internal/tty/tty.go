//go:build darwin || linux || freebsd || netbsd || openbsd

// Package tty reports whether a file descriptor refers to an interactive terminal using standard-library ioctl calls.
package tty

import (
	"syscall"
	"unsafe"
)

// IsTerminal reports whether fd refers to an interactive terminal.
func IsTerminal(fd uintptr) bool {
	var t syscall.Termios
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(ioctlGetTermios), uintptr(unsafe.Pointer(&t)))
	return e == 0
}
