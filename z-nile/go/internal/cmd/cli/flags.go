// Package cli provides shared CLI flag, path, repository guard, spec-trace, and status helpers for zn commands.
package cli

import "strings"

var defaultBoolFlags = map[string]bool{
	"--single":         true,
	"--path":           true,
	"--include-active": true,
	"--open":           true,
	"--fetch":          true,
	"--sync-board":     true,
	"--board-only":     true,
	"--force":          true,
	"-O":               true,
	"--full":           true,
	"--check":          true,
	"--tags":           true,
	"--graduate":       true,
	"--uncovered":      true,
	"--escapes":        true,
	"--unattributed":   true,
	"--apply":          true,
	"--dry-run":        true,
	"--quiet":          true,
	"--auto":           true,
	"--session-end":    true,
	"--begin":          true,
	"--sessions":       true,
	"--carry":          true,
	"--one":            true,
	"--queue":          true,
	"--rules":          true,
	"--continue":       true,
	"--abort":          true,
	"--cascade":        true,
	"--optimistic":     true,
	"--parity":         true,
	"--models":         true,
	"--ui":             true,
	"--lessons":        true,
	"--all-merged":     true,
	"-h":               true,
	"--help":           true,
}

// ParseFlags splits args into positional arguments and option slices matching main.luau:flags.
func ParseFlags(args []string, valued map[string]bool) (pos []string, opts map[string][]string) {
	pos = make([]string, 0)
	opts = make(map[string][]string)
	for i := 0; i < len(args); i++ {
		a := args[i]
		v, hasOverride := valued[a]
		takesValue := hasOverride && v
		isBoolOverride := hasOverride && !v
		if !takesValue && (isBoolOverride || defaultBoolFlags[a]) {
			opts[a] = []string{"true"}
		} else if strings.HasPrefix(a, "-") {
			next := ""
			if i+1 < len(args) {
				next = args[i+1]
			}
			opts[a] = append(opts[a], next)
			i++
		} else {
			pos = append(pos, a)
		}
	}
	return pos, opts
}
