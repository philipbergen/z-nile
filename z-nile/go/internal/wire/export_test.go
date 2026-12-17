package wire

import "time"

// SetPause replaces the wait between dial attempts and returns a function that puts the real one back. A test
// that uses it must not run in parallel with another that dials.
func SetPause(f func()) (restore func()) {
	old := pause
	pause = f
	return func() { pause = old }
}

// SetIOTimeout shortens the read and write limit of a request and returns a function that puts the real one back.
func SetIOTimeout(d time.Duration) (restore func()) {
	old := ioTimeout
	ioTimeout = d
	return func() { ioTimeout = old }
}
