//go:build linux

package livecmd

import "syscall"

const ioctlGetTermios = syscall.TCGETS
