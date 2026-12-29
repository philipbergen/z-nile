package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"znile/internal/cmd/conflicts"
)

// conflictOkUnconditional lists commands that only read, print, check gates, or clean up leaked processes.
var conflictOkUnconditional = map[string]bool{
	"affected":       true,
	"audit":          true,
	"backtest":       true,
	"board":          true,
	"budget":         true,
	"busy":           true,
	"capture":        true,
	"check-design":   true,
	"design-record":  true,
	"doctor":         true,
	"explain":        true,
	"find":           true,
	"go-status":      true,
	"guard-bash":     true,
	"guesses":        true,
	"lessons":        true,
	"list":           true,
	"local-limit":    true,
	"members":        true,
	"merge-ready":    true,
	"metrics":        true,
	"model":          true,
	"preflight":      true,
	"promote-check":  true,
	"prompt":         true,
	"proof-cache":    true,
	"questions":      true,
	"reach-check":    true,
	"reap":           true,
	"roots":          true,
	"rounds":         true,
	"settings":       true,
	"specs":          true,
	"stamp":          true,
	"static-cache":   true,
	"talk":           true,
	"taste":          true,
	"trace":          true,
	"vacuous-exempt": true,
	"watch-check":    true,
	"who":            true,
	"workstreams":    true,
}

// conflictOk reports whether command name with args may run when the repository has conflicts.
func conflictOk(name string, args []string) bool {
	if conflictOkUnconditional[name] {
		return true
	}
	switch name {
	case "stats":
		return !slices.ContainsFunc(args, func(a string) bool {
			return a == "--refresh" || a == "--save" || strings.HasPrefix(a, "--save=") ||
				a == "--delete-view" || strings.HasPrefix(a, "--delete-view=")
		})
	case "status":
		return statusReadOnlyArgs(args)
	case "raft-plan":
		return !slices.Contains(args, "--apply")
	case "skills", "hooks":
		return len(args) == 1 && args[0] == "--check"
	case "decision", "plan":
		return len(args) > 0 && (args[0] == "show" || args[0] == "check")
	case "outcome":
		return len(args) > 0 && args[0] == "list"
	case "pdi":
		return len(args) > 0 && (args[0] == "list" || args[0] == "show" || args[0] == "check")
	case "restack":
		return slices.Contains(args, "--abort") && !slices.Contains(args, "--continue") && !slices.Contains(args, "--cascade")
	case "work":
		return slices.Equal(args, []string{"--ui"})
	}
	return false
}

// checkConflicts returns 0 when name with args may proceed, or prints the refusal to stderr and returns 1.
func checkConflicts(ctx context.Context, name string, args []string, top string, env []string, stderr io.Writer) int {
	if conflictOk(name, args) {
		return 0
	}
	if msg := conflicts.Refusal(ctx, top, env, "zn "+name); msg != "" {
		fmt.Fprintln(stderr, msg)
		return 1
	}
	return 0
}

// statusReadOnlyArgs reports whether args represent a read-only `zn status` call with at most one positional argument.
func statusReadOnlyArgs(args []string) bool {
	pos := 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--fresh" || a == "--help" || a == "-h" || a == "--no-color":
		case a == "--project" || a == "--color":
			if i+1 >= len(args) {
				return false
			}
			i++
		case strings.HasPrefix(a, "--color="):
		case strings.HasPrefix(a, "-"):
			return false
		default:
			pos++
			if pos > 1 {
				return false
			}
		}
	}
	return true
}
