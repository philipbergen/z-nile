package proc

import (
	"strconv"
	"strings"
)

// ProcInfo reports process-group, controlling-terminal foreground group, and stopped state for one PID.
type ProcInfo struct {
	PGID    int
	TPGID   int
	Stopped bool
}

// Inspect reads ProcInfo for pid without spawning setuid ps on Darwin or Linux; returns (zero, false) when pid is absent or unreadable.
func Inspect(pid int) (ProcInfo, bool) {
	if pid <= 0 {
		return ProcInfo{}, false
	}
	return inspectOS(pid)
}

// IsStopped reports whether pid exists and is currently in the stopped (T / SSTOP) state.
func IsStopped(pid int) bool {
	info, ok := Inspect(pid)
	return ok && info.Stopped
}

// ParseLinuxProcStat parses the text of Linux /proc/<pid>/stat (handling comm names containing spaces and ')') into ProcInfo.
func ParseLinuxProcStat(data string) (ProcInfo, bool) {
	idx := strings.LastIndexByte(data, ')')
	if idx < 0 || idx+1 >= len(data) {
		return ProcInfo{}, false
	}
	fields := strings.Fields(data[idx+1:])
	if len(fields) < 6 {
		return ProcInfo{}, false
	}
	state := fields[0]
	pgid, err := strconv.Atoi(fields[2])
	if err != nil {
		return ProcInfo{}, false
	}
	tpgid, err := strconv.Atoi(fields[5])
	if err != nil {
		return ProcInfo{}, false
	}
	return ProcInfo{
		PGID:    pgid,
		TPGID:   tpgid,
		Stopped: state == "T" || state == "t",
	}, true
}
