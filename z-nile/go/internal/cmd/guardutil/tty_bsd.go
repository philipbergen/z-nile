//go:build darwin || freebsd || netbsd || openbsd

package guardutil

import (
	"syscall"
	"unsafe"
)

func isTerminalFD(fd int) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TIOCGETA, uintptr(unsafe.Pointer(&t)))
	return errno == 0
}
