//go:build darwin || freebsd || netbsd || openbsd

package livecmd

import "syscall"

const ioctlGetTermios = syscall.TIOCGETA
