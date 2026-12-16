package watchmap

import (
	"fmt"
	"math"
	"strconv"
	"syscall"
)

// SpecDefaultCPU is the CPU seconds a normal gate gives each spec, and so the least a net may run under.
const SpecDefaultCPU = 1200

// HardCPULimitOK reports whether a hard CPU limit gives at least floor seconds; no limit does.
func HardCPULimitOK(hard uint64, hasLimit bool, floor uint64) bool { return !hasLimit || hard >= floor }

// CPULimitStringOK is HardCPULimitOK for the text `ulimit -Ht` prints; a text that is no limit is refused.
func CPULimitStringOK(raw string, floor uint64) bool {
	if raw == "unlimited" {
		return true
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	return err == nil && HardCPULimitOK(n, true, floor)
}

// CPULimitRefusal is the line the kick prints when it does not start a net.
func CPULimitRefusal(hardText string, floor uint64) string {
	return fmt.Sprintf("watch-net: not started: this command runs under a CPU limit of %s s per process, the net needs %d s: run ./zn watch-kick from a shell without a short ./zn run around it", hardText, floor)
}

// ReadHardCPULimit is this process's hard CPU limit and its text as `ulimit -Ht` prints it. A limit that cannot be read
// counts as none left: the net is not started on it.
func ReadHardCPULimit() (hard uint64, hasLimit bool, text string) {
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &lim); err != nil {
		return 0, true, "?"
	}
	if uint64(lim.Max) >= math.MaxInt64 { // RLIM_INFINITY is the largest signed value on Darwin, the largest unsigned on Linux
		return 0, false, "unlimited"
	}
	return uint64(lim.Max), true, strconv.FormatUint(uint64(lim.Max), 10)
}
