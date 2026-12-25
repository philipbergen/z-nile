// Package gocache implements the `./zn gocache` command.
package gocache

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	core "znile/internal/gocache"
)

const usageText = "usage: zn gocache prune [--dir <path>] [--min-bytes <n>] [--dry-run] [--json]\n"

// Options supplies caller context for Run.
type Options struct {
	Env    []string
	Stdout io.Writer
	Stderr io.Writer
}

// Run executes `zn gocache prune [--dir <path>] [--min-bytes <n>] [--dry-run] [--json]`.
func Run(ctx context.Context, args []string, opt Options) int {
	stdout := opt.Stdout
	stderr := opt.Stderr
	if len(args) == 0 {
		fmt.Fprintf(stderr, "gocache: missing subcommand\n%s", usageText)
		return 2
	}
	switch args[0] {
	case "--help", "-h", "help":
		_, _ = io.WriteString(stdout, usageText)
		return 0
	case "prune":
		return runPrune(ctx, args[1:], opt)
	default:
		fmt.Fprintf(stderr, "gocache: unknown subcommand %q\n%s", args[0], usageText)
		return 2
	}
}

func runPrune(ctx context.Context, args []string, opt Options) int {
	stdout := opt.Stdout
	stderr := opt.Stderr
	var (
		dir      string
		dirSet   bool
		minBytes int64
		dryRun   bool
		asJSON   bool
	)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			_, _ = io.WriteString(stdout, usageText)
			return 0
		case arg == "--dry-run":
			dryRun = true
		case arg == "--json":
			asJSON = true
		case arg == "--dir":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "gocache: --dir requires a path\n%s", usageText)
				return 2
			}
			i++
			dir = args[i]
			dirSet = true
			if strings.TrimSpace(dir) == "" {
				fmt.Fprintf(stderr, "gocache: --dir requires a path\n%s", usageText)
				return 2
			}
		case strings.HasPrefix(arg, "--dir="):
			dir = strings.TrimPrefix(arg, "--dir=")
			dirSet = true
			if strings.TrimSpace(dir) == "" {
				fmt.Fprintf(stderr, "gocache: --dir requires a path\n%s", usageText)
				return 2
			}
		case arg == "--min-bytes":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "gocache: --min-bytes requires an integer >= 0\n%s", usageText)
				return 2
			}
			i++
			n, err := strconv.ParseInt(args[i], 10, 64)
			if err != nil || n < 0 {
				fmt.Fprintf(stderr, "gocache: invalid --min-bytes value %q (expected integer >= 0)\n%s", args[i], usageText)
				return 2
			}
			minBytes = n
		case strings.HasPrefix(arg, "--min-bytes="):
			raw := strings.TrimPrefix(arg, "--min-bytes=")
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 0 {
				fmt.Fprintf(stderr, "gocache: invalid --min-bytes value %q (expected integer >= 0)\n%s", raw, usageText)
				return 2
			}
			minBytes = n
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "gocache: unknown flag %s\n%s", arg, usageText)
			return 2
		default:
			fmt.Fprintf(stderr, "gocache: unexpected argument %q\n%s", arg, usageText)
			return 2
		}
	}

	if !dirSet {
		resolved, err := core.ResolveCacheDir(opt.Env)
		if err != nil {
			fmt.Fprintf(stderr, "gocache: %v\n", err)
			return 1
		}
		dir = resolved
	}

	res, err := core.Prune(ctx, core.PruneOptions{
		Dir:      dir,
		MinBytes: minBytes,
		DryRun:   dryRun,
	})
	if err != nil {
		fmt.Fprintf(stderr, "gocache: %v\n", err)
		return 1
	}

	if asJSON {
		enc := json.NewEncoder(stdout)
		if err := enc.Encode(res); err != nil {
			fmt.Fprintf(stderr, "gocache: encode json: %v\n", err)
			return 1
		}
		return 0
	}
	if res.DryRun {
		fmt.Fprintf(stdout, "gocache prune (dry-run): matched %d testlog files (%d bytes) across %d shards in %s (skipped %d symlinks)\n",
			res.MatchedFiles, res.MatchedBytes, res.ShardsScanned, res.Dir, res.SkippedSymlinks)
		return 0
	}
	fmt.Fprintf(stdout, "gocache prune: removed %d testlog files (%d bytes) across %d shards in %s (skipped %d symlinks)\n",
		res.RemovedFiles, res.RemovedBytes, res.ShardsScanned, res.Dir, res.SkippedSymlinks)
	return 0
}
