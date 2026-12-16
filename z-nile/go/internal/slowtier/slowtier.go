// Package slowtier reads the measured slow tier, z-nile/tests/slow.tsv: the specs the gate's affected and full runs
// leave out (`--exclude-slow`) and `--slow` runs alone. The one Go reader of the file, for the spec orchestrator
// (cmd/specs) and for finish's gate receipt (R0310 final-review-002 F2), mirroring z-nile/tests/lib/slow.luau.
package slowtier

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var durationLineRe = regexp.MustCompile(`^([0-9.]+)\t(\S+)$`)

// Load is the slow tier under root: `<seconds>\t<path>` lines of which only the paths (relative to z-nile's home)
// matter. A missing file is an empty tier; a malformed one is refused whole.
func Load(root string) (map[string]bool, error) {
	file := filepath.Join(root, "z-nile", "tests", "slow.tsv")
	raw, err := os.ReadFile(file)
	if err != nil {
		return map[string]bool{}, nil
	}
	out := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		m := durationLineRe.FindStringSubmatch(line)
		if m == nil || out[m[2]] {
			return nil, fmt.Errorf("invalid slow-tier manifest: %s", file)
		}
		if _, err := strconv.ParseFloat(m[1], 64); err != nil {
			return nil, fmt.Errorf("invalid slow-tier manifest: %s", file)
		}
		out[m[2]] = true
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("invalid slow-tier manifest: %s", file)
	}
	return out, nil
}
