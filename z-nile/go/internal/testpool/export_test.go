package testpool

import "io"

// Test hooks: the internal entries the external tests drive with fakes.

// RunWorkerEntryForTest runs the worker's start with a fake parent, probe and sweep: no real signal is sent.
func RunWorkerEntryForTest(args []string, stdin io.Reader, stdout, stderr io.Writer, getppid func() int, probe func(int) error, sweep func(int, int) (int, error)) int {
	return runWorkerEntry(args, stdin, stdout, stderr, workerOS{getppid: getppid, probe: probe, sweep: sweep})
}

// SanitizeSignalEnvForTest is sanitizeSignalEnv.
func SanitizeSignalEnvForTest(callerEnv []string, workerID string) []string {
	return sanitizeSignalEnv(callerEnv, workerID)
}

// StrippedSpecVarsForTest is the set SanitizeSpecEnv strips by name.
func StrippedSpecVarsForTest() map[string]bool { return strippedSpecVars }

// ConfinedSweepForTest is confinedSweep.
func ConfinedSweepForTest(confined bool) func(parentPID, selfPID int) (int, error) {
	return confinedSweep(confined)
}

// SocketRoomForTest is socketRoom.
func SocketRoomForTest(pooled, direct string) error { return socketRoom(pooled, direct) }

// RemoveTreeWritableForTest is removeTreeWritable.
func RemoveTreeWritableForTest(path string) error { return removeTreeWritable(path) }
