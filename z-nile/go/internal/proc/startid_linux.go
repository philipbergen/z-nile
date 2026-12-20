//go:build linux

package proc

import (
	"errors"
	"fmt"
	"os"
)

// StartID returns "<boot_id>:<ticks>" for pid from /proc, matching fence.STARTED byte-for-byte.
func StartID(pid int) (string, error) {
	if pid <= 0 {
		return "", ErrNoSuchProcess
	}
	statBytes, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrNoSuchProcess
		}
		return "", fmt.Errorf("startid: read stat for %d: %w", pid, err)
	}
	bootBytes, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", fmt.Errorf("startid: read boot_id: %w", err)
	}
	return ParseLinuxStartID(string(bootBytes), string(statBytes))
}
