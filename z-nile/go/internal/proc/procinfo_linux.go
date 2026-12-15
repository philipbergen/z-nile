//go:build linux

package proc

import (
	"fmt"
	"os"
)

func inspectOS(pid int) (ProcInfo, bool) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ProcInfo{}, false
	}
	return ParseLinuxProcStat(string(b))
}
