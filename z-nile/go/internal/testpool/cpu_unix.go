package testpool

import "syscall"

// ownCPULimit is this process's soft RLIMIT_CPU in seconds, 0 when unlimited or unreadable.
func ownCPULimit() uint64 {
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &rl); err != nil || rl.Cur == syscall.RLIM_INFINITY {
		return 0
	}
	return rl.Cur
}

// CallerCPU is what a client sends as ExecRequest.CallerCPU: its own soft RLIMIT_CPU in seconds, CallerUnlimited when
// it has none.
func CallerCPU() int64 {
	if l := ownCPULimit(); l > 0 {
		return int64(l)
	}
	return CallerUnlimited
}

// OwnHardCPULimit is the calling process's hard RLIMIT_CPU in seconds, 0 when unlimited: a daemon started from this
// process could never run anything above it.
func OwnHardCPULimit() uint64 {
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &rl); err != nil || rl.Max == syscall.RLIM_INFINITY {
		return 0
	}
	return rl.Max
}
