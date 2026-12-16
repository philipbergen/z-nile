package watchmap

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"unsafe"
)

// StartOf is a process's start id, the kernel's own record of when it started; false when no process has the pid. It asks
// sysctl kern.proc.pid, so a jail that refuses /bin/ps does not stop it.
func StartOf(pid int) (string, bool) {
	if pid <= 0 {
		return "", false
	}
	mib := [4]int32{1, 14, 1, int32(pid)} // CTL_KERN, KERN_PROC, KERN_PROC_PID
	var buf [4096]byte
	size := uintptr(len(buf))
	_, _, errno := syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(&mib[0])), uintptr(len(mib)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, 0)
	if errno != 0 || size < 12 {
		return "", false
	}
	// a kinfo_proc starts with the start time: a timeval of a 64-bit second and a 32-bit microsecond
	sec := int64(binary.LittleEndian.Uint64(buf[:8]))
	usec := int32(binary.LittleEndian.Uint32(buf[8:12]))
	if sec <= 0 {
		return "", false
	}
	return fmt.Sprintf("%d.%d", sec, usec), true
}
