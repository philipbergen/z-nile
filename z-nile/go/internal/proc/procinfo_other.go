//go:build !darwin && !linux

package proc

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func inspectOS(pid int) (ProcInfo, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/ps", "-o", "stat=,pgid=,tpgid=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ProcInfo{}, false
	}
	fields := strings.Fields(string(out))
	if len(fields) < 3 {
		return ProcInfo{}, false
	}
	pgid, err := strconv.Atoi(fields[1])
	if err != nil {
		return ProcInfo{}, false
	}
	tpgid, err := strconv.Atoi(fields[2])
	if err != nil {
		return ProcInfo{}, false
	}
	return ProcInfo{
		PGID:    pgid,
		TPGID:   tpgid,
		Stopped: strings.HasPrefix(fields[0], "T"),
	}, true
}
