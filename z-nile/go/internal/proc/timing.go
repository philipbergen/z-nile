// Package proc provides bounded process-group execution, timing formatting, and exclusive flock queue locking.
package proc

import (
	"fmt"
	"os"
	"time"
)

// Timing records elapsed wall-clock and child CPU durations for a bounded command.
type Timing struct {
	Wall time.Duration
	CPU  time.Duration
}

// Format renders Timing as "wall=<sec> cpu=<sec>" with three decimal places and negative values clamped to zero.
func (t Timing) Format() string {
	wall := t.Wall
	if wall < 0 {
		wall = 0
	}
	cpu := t.CPU
	if cpu < 0 {
		cpu = 0
	}
	return fmt.Sprintf("wall=%.3f cpu=%.3f", wall.Seconds(), cpu.Seconds())
}

// WriteTiming writes Timing.Format() followed by a newline to path.
func WriteTiming(path string, t Timing) error {
	return os.WriteFile(path, []byte(t.Format()+"\n"), 0o644)
}
