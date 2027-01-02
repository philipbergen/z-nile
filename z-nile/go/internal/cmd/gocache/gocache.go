// Package gocache implements the `./zn gocache` command.
package gocache

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	core "znile/internal/gocache"
)

const usageText = "usage: zn gocache prune [--dir <path>] [--min-bytes <n>] [--dry-run] [--json]\n" +
	"       zn gocache test-plan [--repo-root <path>] [--flags <str>] [--] <pkg-patterns...>\n" +
	"       zn gocache test-record\n"

// Options supplies caller context for Run.
type Options struct {
	Cwd    string
	Env    []string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Run executes `zn gocache <prune|test-plan|test-record> ...`.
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
	case "test-plan":
		return runTestPlan(ctx, args[1:], opt)
	case "test-record":
		return runTestRecord(args[1:], opt)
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

func runTestPlan(ctx context.Context, args []string, opt Options) int {
	stdout := opt.Stdout
	stderr := opt.Stderr
	var (
		repoRoot string
		flags    string
		patterns []string
		afterDD  bool
	)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if afterDD {
			patterns = append(patterns, arg)
			continue
		}
		switch {
		case arg == "--help" || arg == "-h":
			_, _ = io.WriteString(stdout, usageText)
			return 0
		case arg == "--":
			afterDD = true
		case arg == "--repo-root":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "gocache: --repo-root requires a path\n%s", usageText)
				return 2
			}
			i++
			repoRoot = args[i]
		case strings.HasPrefix(arg, "--repo-root="):
			repoRoot = strings.TrimPrefix(arg, "--repo-root=")
		case arg == "--flags":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "gocache: --flags requires a string\n%s", usageText)
				return 2
			}
			i++
			flags = args[i]
		case strings.HasPrefix(arg, "--flags="):
			flags = strings.TrimPrefix(arg, "--flags=")
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "gocache: unknown flag %s\n%s", arg, usageText)
			return 2
		default:
			patterns = append(patterns, arg)
		}
	}
	if len(patterns) == 0 {
		fmt.Fprintf(stderr, "gocache: test-plan requires at least one package pattern\n%s", usageText)
		return 2
	}
	modDir := opt.Cwd
	if modDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "gocache: getwd: %v\n", err)
			return 1
		}
		modDir = wd
	}
	plans, err := core.PlanPackages(ctx, modDir, repoRoot, flags, patterns, opt.Env)
	if err != nil {
		fmt.Fprintf(stderr, "gocache: %v\n", err)
		return 1
	}
	for _, p := range plans {
		status := "MISS"
		if p.Hit {
			status = "HIT"
		}
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", status, p.Pattern, p.ImportPath, p.Key)
	}
	return 0
}

func runTestRecord(args []string, opt Options) int {
	stdout := opt.Stdout
	stderr := opt.Stderr
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			_, _ = io.WriteString(stdout, usageText)
			return 0
		}
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(stderr, "gocache: unknown flag %s\n%s", arg, usageText)
			return 2
		}
		fmt.Fprintf(stderr, "gocache: unexpected argument %q\n%s", arg, usageText)
		return 2
	}

	stdin := opt.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	type rec struct {
		pkg string
		key string
	}
	var recs []rec
	sc := bufio.NewScanner(stdin)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || !core.IsValidTestKey(parts[1]) {
			fmt.Fprintf(stderr, "gocache: malformed test-record line %q (expected <import-path>\\t<64-hex-key>)\n", line)
			return 2
		}
		recs = append(recs, rec{pkg: parts[0], key: parts[1]})
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintf(stderr, "gocache: read stdin: %v\n", err)
		return 1
	}

	cacheDir, enabled := core.ResolveTestCacheDir(opt.Env)
	if !enabled {
		return 0
	}
	var stops []string
	for _, kv := range opt.Env {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok && filepath.IsAbs(strings.TrimSpace(v)) {
			stops = append(stops, filepath.Clean(strings.TrimSpace(v)))
		}
		if v, ok := strings.CutPrefix(kv, "XDG_CACHE_HOME="); ok && filepath.IsAbs(strings.TrimSpace(v)) {
			stops = append(stops, filepath.Clean(strings.TrimSpace(v)))
		}
	}
	if err := core.CheckSafeCacheDir(cacheDir, stops); err != nil {
		fmt.Fprintf(stderr, "gocache: %v\n", err)
		return 1
	}
	for _, r := range recs {
		if err := core.WriteTestReceipt(cacheDir, r.key, r.pkg); err != nil {
			fmt.Fprintf(stderr, "gocache: %v\n", err)
			return 1
		}
	}
	return 0
}
