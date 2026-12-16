package watchmap

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// StartOf is a process's start id, the kernel's own record of when it started; false when no process has the pid. It is
// the boot's id and the start in clock ticks after that boot.
func StartOf(pid int) (string, bool) {
	if pid <= 0 {
		return "", false
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", false
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", false
	}
	text := string(stat)
	fields := strings.Fields(text[strings.LastIndexByte(text, ')')+1:]) // the command's name may hold spaces
	id := strings.TrimSpace(string(boot))
	if id == "" || len(fields) < 20 {
		return "", false
	}
	if _, err := strconv.ParseUint(fields[19], 10, 64); err != nil {
		return "", false
	}
	return id + ":" + fields[19], true
}
