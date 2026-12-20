package proc

import (
	"errors"
	"strings"
)

// ErrNoSuchProcess is returned by StartID only when the OS definitively reports the PID does not exist.
// Any other error means "cannot tell" and callers must fail closed (treat the process as alive).
var ErrNoSuchProcess = errors.New("no such process")

// ParseLinuxStartID formats "<boot>:<ticks>" from /proc/sys/kernel/random/boot_id and /proc/<pid>/stat.
func ParseLinuxStartID(bootID, statText string) (string, error) {
	boot := strings.TrimSpace(bootID)
	if boot == "" {
		return "", errors.New("startid: empty boot_id")
	}
	idx := strings.LastIndex(statText, ") ")
	if idx < 0 {
		return "", errors.New("startid: malformed proc stat")
	}
	fields := strings.Fields(statText[idx+2:])
	if len(fields) <= 19 {
		return "", errors.New("startid: proc stat missing start ticks")
	}
	ticks := fields[19]
	if ticks == "" {
		return "", errors.New("startid: empty start ticks")
	}
	for i := 0; i < len(ticks); i++ {
		if ticks[i] < '0' || ticks[i] > '9' {
			return "", errors.New("startid: non-numeric start ticks")
		}
	}
	return boot + ":" + ticks, nil
}
