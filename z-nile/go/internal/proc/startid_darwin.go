//go:build darwin

package proc

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"unsafe"
)

// StartID returns the kernel start time "<sec>.<usec>" for pid via sysctl kern.proc.pid,
// matching fence.STARTED byte-for-byte without spawning perl or setuid ps.
func StartID(pid int) (string, error) {
	if pid <= 0 {
		return "", ErrNoSuchProcess
	}
	const (
		ctlKern     = 1
		kernProc    = 14
		kernProcPID = 1
	)
	mib := [4]int32{ctlKern, kernProc, kernProcPID, int32(pid)}
	buf := make([]byte, 4096)
	n := uintptr(len(buf))
	_, _, e := syscall.Syscall6(
		syscall.SYS___SYSCTL,
		uintptr(unsafe.Pointer(&mib[0])),
		4,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&n)),
		0,
		0,
	)
	if e != 0 {
		if e == syscall.ESRCH {
			return "", ErrNoSuchProcess
		}
		return "", fmt.Errorf("startid: sysctl kern.proc.pid.%d: %w", pid, e)
	}
	// On macOS sysctl returns success with n == 0 when the PID does not exist.
	if n == 0 {
		return "", ErrNoSuchProcess
	}
	if n < 12 {
		return "", fmt.Errorf("startid: short kinfo_proc (%d bytes) for pid %d", n, pid)
	}
	sec := int64(binary.LittleEndian.Uint64(buf[0:8]))
	usec := int32(binary.LittleEndian.Uint32(buf[8:12]))
	if sec <= 0 {
		return "", fmt.Errorf("startid: non-positive start time %d for pid %d", sec, pid)
	}
	return fmt.Sprintf("%d.%d", sec, usec), nil
}
