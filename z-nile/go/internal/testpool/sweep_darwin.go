//go:build darwin

package testpool

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"znile/internal/proc"
)

const (
	darwinCTLKern     = 1
	darwinKernProc    = 14
	darwinKernProcUID = 5
	darwinKinfoSize   = 648
	darwinPIDOffset   = 40
	darwinPPIDOffset  = 560
)

func listUIDPPIDs() (map[int]int, error) {
	mib := [4]int32{darwinCTLKern, darwinKernProc, darwinKernProcUID, int32(os.Geteuid())}
	var buf []byte
	var got uintptr
	ok := false
	for attempt := 0; attempt < 3; attempt++ {
		var need uintptr
		_, _, e1 := syscall.Syscall6(
			syscall.SYS___SYSCTL,
			uintptr(unsafe.Pointer(&mib[0])), 4,
			0, uintptr(unsafe.Pointer(&need)), 0, 0,
		)
		if e1 != 0 {
			return nil, fmt.Errorf("sysctl KERN_PROC_UID size: %w", e1)
		}
		if need == 0 {
			return map[int]int{}, nil
		}
		alloc := need + 128*darwinKinfoSize
		buf = make([]byte, alloc)
		n := alloc
		_, _, e2 := syscall.Syscall6(
			syscall.SYS___SYSCTL,
			uintptr(unsafe.Pointer(&mib[0])), 4,
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 0,
		)
		if e2 == 0 {
			got = n
			ok = true
			break
		}
		if e2 != syscall.ENOMEM {
			return nil, fmt.Errorf("sysctl KERN_PROC_UID read: %w", e2)
		}
	}
	if !ok {
		return nil, errors.New("sysctl KERN_PROC_UID exceeded ENOMEM retries")
	}
	nProcs := int(got) / darwinKinfoSize
	ppids := make(map[int]int, nProcs)
	for i := 0; i < nProcs; i++ {
		off := i * darwinKinfoSize
		pid := int(int32(binary.LittleEndian.Uint32(buf[off+darwinPIDOffset : off+darwinPIDOffset+4])))
		ppid := int(int32(binary.LittleEndian.Uint32(buf[off+darwinPPIDOffset : off+darwinPPIDOffset+4])))
		if pid > 0 {
			ppids[pid] = ppid
		}
	}
	return ppids, nil
}

func listUIDPIDs() ([]int, error) {
	ppids, err := listUIDPPIDs()
	if err != nil {
		return nil, err
	}
	pids := make([]int, 0, len(ppids))
	for pid := range ppids {
		pids = append(pids, pid)
	}
	return pids, nil
}

// ClientOuterConfined empirically reports on macOS whether this process is already inside a signal-confining outer sandbox.
func ClientOuterConfined() bool {
	self := os.Getpid()
	if self <= 1 || proc.ProbePID(self) != nil {
		return false
	}
	ppids, err := listUIDPPIDs()
	if err != nil {
		return false
	}
	cur := self
	for step := 0; step < 64 && cur > 1; step++ {
		p, exists := ppids[cur]
		if !exists || p <= 1 || p == cur {
			break
		}
		if _, sameUID := ppids[p]; sameUID && errors.Is(proc.ProbePID(p), syscall.EPERM) {
			return true
		}
		cur = p
	}
	return false
}

// ProbeSandboxExec probes once whether /usr/bin/sandbox-exec can apply the signal profile on macOS.
func ProbeSandboxExec() bool {
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/sandbox-exec", "-p", BuildSignalProfile(), "/usr/bin/true")
	return cmd.Run() == nil
}

func reapChildren() {
	for {
		var ws syscall.WaitStatus
		wpid, err := syscall.Wait4(-1, &ws, syscall.WNOHANG, nil)
		if err != nil || wpid <= 0 {
			return
		}
	}
}
