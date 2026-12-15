//go:build darwin

package proc

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

func inspectOS(pid int) (ProcInfo, bool) {
	const (
		ctlKern     = 1
		kernProc    = 14
		kernProcPID = 1
		sstop       = 4
		statOff     = 36
		pgidOff     = 564
		tpgidOff    = 576
	)
	mib := [4]int32{ctlKern, kernProc, kernProcPID, int32(pid)}
	buf := make([]byte, 1024)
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
	if e != 0 || n < tpgidOff+4 {
		return ProcInfo{}, false
	}
	pgid := int(int32(binary.LittleEndian.Uint32(buf[pgidOff : pgidOff+4])))
	tpgid := int(int32(binary.LittleEndian.Uint32(buf[tpgidOff : tpgidOff+4])))
	return ProcInfo{
		PGID:    pgid,
		TPGID:   tpgid,
		Stopped: buf[statOff] == sstop,
	}, true
}
