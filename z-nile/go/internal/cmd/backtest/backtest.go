// Package backtest implements zn backtest: running check commands against defect pre-fix commits and main.
package backtest

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/agentenv"
	"znile/internal/backtest"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/proc"
	"znile/internal/projects"
	"znile/internal/tmp"
)

const (
	defaultTimeoutSec = 30
	maxTimeoutSec     = 600
	usageText         = `usage: zn backtest --check "<cmd>" [--check "<cmd>"]... [--project <name>] [--limit <n>] [--timeout <sec>] [--json]

Run candidate check commands against the pre-fix commits of done/d* defects and current main.

Flags:
  --check "<cmd>"   shell command to run via sh -c (required, repeatable, no duplicates)
  --project <name>  restrict defect discovery to one registered project
  --limit <n>       evaluate only the newest n resolved defects (default 0 = all)
  --timeout <sec>   timeout per check execution in seconds, 1..600 (default 30)
  --json            emit JSON report instead of plain text
  --help, -h        print this usage and exit 0
`
)

// Options holds the validated CLI flags for zn backtest.
type Options struct {
	Checks     []string
	Project    string
	Limit      int
	TimeoutSec int
	JSON       bool
	Help       bool
}

// ParseArgs strictly parses and validates zn backtest flags.
func ParseArgs(args []string) (Options, error) {
	opts := Options{TimeoutSec: defaultTimeoutSec}
	seenProject := false
	seenLimit := false
	seenTimeout := false
	seenChecks := make(map[string]bool)

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" {
			opts.Help = true
			return opts, nil
		}
		if arg == "--json" {
			opts.JSON = true
			continue
		}

		flagName, val, hasEq := strings.Cut(arg, "=")
		nextVal := func(name string) (string, error) {
			if hasEq {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", name)
			}
			i++
			return args[i], nil
		}

		switch flagName {
		case "--check":
			v, err := nextVal("--check")
			if err != nil {
				return Options{}, err
			}
			if strings.TrimSpace(v) == "" {
				return Options{}, fmt.Errorf("--check must not be empty or whitespace-only")
			}
			if seenChecks[v] {
				return Options{}, fmt.Errorf("duplicate --check value %q", v)
			}
			seenChecks[v] = true
			opts.Checks = append(opts.Checks, v)
		case "--project":
			if seenProject {
				return Options{}, fmt.Errorf("--project may only be specified once")
			}
			v, err := nextVal("--project")
			if err != nil {
				return Options{}, err
			}
			if strings.TrimSpace(v) == "" {
				return Options{}, fmt.Errorf("--project must not be empty")
			}
			seenProject = true
			opts.Project = v
		case "--limit":
			if seenLimit {
				return Options{}, fmt.Errorf("--limit may only be specified once")
			}
			v, err := nextVal("--limit")
			if err != nil {
				return Options{}, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return Options{}, fmt.Errorf("--limit must be a non-negative integer, got %q", v)
			}
			seenLimit = true
			opts.Limit = n
		case "--timeout":
			if seenTimeout {
				return Options{}, fmt.Errorf("--timeout may only be specified once")
			}
			v, err := nextVal("--timeout")
			if err != nil {
				return Options{}, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > maxTimeoutSec {
				return Options{}, fmt.Errorf("--timeout must be an integer between 1 and %d, got %q", maxTimeoutSec, v)
			}
			seenTimeout = true
			opts.TimeoutSec = n
		default:
			if strings.HasPrefix(arg, "-") {
				return Options{}, fmt.Errorf("unknown flag %s", arg)
			}
			return Options{}, fmt.Errorf("unexpected positional argument %q", arg)
		}
	}

	if len(opts.Checks) == 0 {
		return Options{}, fmt.Errorf("at least one --check command is required")
	}
	return opts, nil
}

// SanitizeEnv builds a minimal, isolated environment for executing untrusted check commands.
func SanitizeEnv(environ []string, tmpDir string) []string {
	drop := make(map[string]bool)
	for _, name := range agentenv.All() {
		drop[name] = true
	}
	drop["SSH_AUTH_SOCK"] = true

	kept := make([]string, 0, len(environ)+12)
	for _, kv := range environ {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if drop[k] || strings.HasPrefix(k, "GIT_") || strings.HasPrefix(k, "ZN_") || strings.HasPrefix(k, "GH_") {
			continue
		}
		if k == "PATH" {
			var parts []string
			for _, seg := range filepath.SplitList(kv[len("PATH="):]) {
				clean := filepath.ToSlash(filepath.Clean(seg))
				if seg != "" && clean != "z-nile/bin" && !strings.HasSuffix(clean, "/z-nile/bin") {
					parts = append(parts, seg)
				}
			}
			kept = append(kept, "PATH="+strings.Join(parts, string(os.PathListSeparator)))
			continue
		}
		if k == "HOME" || k == "USER" || k == "LOGNAME" || k == "LANG" ||
			k == "TERM" || k == "TZ" || strings.HasPrefix(k, "LC_") || strings.HasPrefix(k, "XDG_") {
			kept = append(kept, kv)
		}
	}

	kept = append(kept,
		"TMPDIR="+tmpDir,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=4",
		"GIT_CONFIG_KEY_0=core.hooksPath",
		"GIT_CONFIG_VALUE_0=/dev/null",
		"GIT_CONFIG_KEY_1=core.fsmonitor",
		"GIT_CONFIG_VALUE_1=false",
		"GIT_CONFIG_KEY_2=gc.auto",
		"GIT_CONFIG_VALUE_2=0",
		"GIT_CONFIG_KEY_3=maintenance.auto",
		"GIT_CONFIG_VALUE_3=false",
	)
	return kept
}

// Run executes zn backtest with the provided environment and arguments.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	opts, err := ParseArgs(args)
	if err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: %v\n", err)
		return 2
	}
	if opts.Help {
		fmt.Fprint(e.Stdout, usageText)
		return 0
	}

	repoRoot := e.RepoRoot
	gitEnv := SanitizeEnv(e.Environ, "")
	refName, mainSHA, err := resolveMainRef(ctx, repoRoot, gitEnv)
	if err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: %v\n", err)
		return 1
	}

	reg, err := projects.AtEnv(ctx, repoRoot, gitEnv, refName)
	if err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: %v\n", err)
		return 1
	}

	treeOut, treeErr, err := gitx.RunEnv(ctx, repoRoot, gitEnv, nil, "ls-tree", "-r", "--name-only", refName)
	if err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: git ls-tree failed: %s\n", errDetail(err, treeErr))
		return 1
	}
	treePaths := strings.Split(strings.ReplaceAll(treeOut, "\r\n", "\n"), "\n")

	defects, err := backtest.ParseDefects(treePaths, reg, opts.Project)
	if err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: %v\n", err)
		return 2
	}

	logOut, logErr, err := gitx.RunEnv(ctx, repoRoot, gitEnv, nil, "log", "--first-parent", "--format=%H%x00%P%x00%s", refName)
	if err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: git log failed: %s\n", errDetail(err, logErr))
		return 1
	}
	commits := backtest.ParseCommitLog(logOut)
	resolved, skipped := backtest.ResolveDefects(defects, commits)
	limited := backtest.ApplyLimit(resolved, opts.Limit)
	groups := backtest.GroupByCommit(limited)

	tmpRootDir := filepath.Join(repoRoot, filepath.FromSlash(tmp.Rel))
	cacheDir := filepath.Dir(tmpRootDir)
	_, cacheErr := os.Stat(cacheDir)
	hadCache := cacheErr == nil
	_, tmpDirErr := os.Stat(tmpRootDir)
	hadTmp := tmpDirErr == nil

	tmpRoot, err := tmp.Root(repoRoot)
	if err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: tmp root: %v\n", err)
		return 1
	}
	tree, err := tmp.New(tmpRoot, "backtest", strconv.Itoa(os.Getpid()), tmp.RealProbes())
	if err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: tmp new: %v\n", err)
		return 1
	}
	defer func() {
		_ = tmp.RemoveTree(tree)
		if !hadTmp {
			removeTmpRootIfOnlySentinels(tmpRoot)
		}
		if !hadCache {
			_ = os.Remove(filepath.Dir(tmpRoot))
		}
	}()

	scratchRepo := filepath.Join(tree, "repo")
	scratchTmp := filepath.Join(tree, "tmp")
	if err := os.MkdirAll(scratchTmp, 0o755); err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: mkdir scratch tmp: %v\n", err)
		return 1
	}

	checkEnv := SanitizeEnv(e.Environ, scratchTmp)
	timeout := time.Duration(opts.TimeoutSec) * time.Second

	if _, stderr, err := gitx.RunEnv(ctx, repoRoot, checkEnv, nil, "clone", "--shared", "--no-checkout", repoRoot, scratchRepo); err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: scratch clone failed: %s\n", errDetail(err, stderr))
		return 1
	}
	if _, stderr, err := gitx.RunEnv(ctx, scratchRepo, checkEnv, nil, "remote", "remove", "origin"); err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: remove scratch origin failed: %s\n", errDetail(err, stderr))
		return 1
	}

	if err := checkoutCommit(ctx, scratchRepo, checkEnv, mainSHA); err != nil {
		fmt.Fprintf(e.Stderr, "zn backtest: checkout main %s failed: %v\n", mainSHA, err)
		return 1
	}
	mainRuns := make(map[string]backtest.CheckRun, len(opts.Checks))
	for _, cmd := range opts.Checks {
		cr, err := runCheck(ctx, scratchRepo, checkEnv, cmd, timeout)
		if err != nil {
			fmt.Fprintf(e.Stderr, "zn backtest: check %q failed to run: %v\n", cmd, err)
			return 1
		}
		mainRuns[cmd] = cr
	}

	commitRuns := make(map[string]map[string]backtest.CheckRun, len(groups))
	for _, g := range groups {
		if err := checkoutCommit(ctx, scratchRepo, checkEnv, g.SHA); err != nil {
			fmt.Fprintf(e.Stderr, "zn backtest: checkout %s failed: %v\n", g.SHA, err)
			return 1
		}
		perCmd := make(map[string]backtest.CheckRun, len(opts.Checks))
		for _, cmd := range opts.Checks {
			cr, err := runCheck(ctx, scratchRepo, checkEnv, cmd, timeout)
			if err != nil {
				fmt.Fprintf(e.Stderr, "zn backtest: check %q failed to run: %v\n", cmd, err)
				return 1
			}
			perCmd[cmd] = cr
		}
		commitRuns[g.SHA] = perCmd
	}

	report := backtest.Aggregate(refName, mainSHA, len(defects), groups, skipped, mainRuns, commitRuns, slices.Clone(opts.Checks))
	if opts.JSON {
		raw, err := backtest.FormatJSON(report)
		if err != nil {
			fmt.Fprintf(e.Stderr, "zn backtest: encode json: %v\n", err)
			return 1
		}
		_, _ = e.Stdout.Write(raw)
		return 0
	}
	_, _ = io.WriteString(e.Stdout, backtest.FormatText(report))
	return 0
}

func resolveMainRef(ctx context.Context, repoRoot string, env []string) (refName, sha string, err error) {
	if out, _, e := gitx.RunEnv(ctx, repoRoot, env, nil, "rev-parse", "--verify", "origin/main"); e == nil {
		if s := strings.TrimSpace(out); s != "" {
			return "origin/main", s, nil
		}
	}
	out, stderr, e := gitx.RunEnv(ctx, repoRoot, env, nil, "rev-parse", "--verify", "HEAD")
	if e != nil {
		return "", "", fmt.Errorf("cannot resolve origin/main or HEAD: %s", errDetail(e, stderr))
	}
	s := strings.TrimSpace(out)
	if s == "" {
		return "", "", fmt.Errorf("HEAD resolved to empty SHA")
	}
	return "HEAD", s, nil
}

func checkoutCommit(ctx context.Context, scratchRepo string, env []string, sha string) error {
	if _, stderr, err := gitx.RunEnv(ctx, scratchRepo, env, nil, "checkout", "--detach", "--force", sha); err != nil {
		return fmt.Errorf("%s", errDetail(err, stderr))
	}
	if _, stderr, err := gitx.RunEnv(ctx, scratchRepo, env, nil, "clean", "-fdx"); err != nil {
		return fmt.Errorf("clean: %s", errDetail(err, stderr))
	}
	return nil
}

func runCheck(ctx context.Context, dir string, env []string, cmd string, timeout time.Duration) (backtest.CheckRun, error) {
	start := time.Now()
	res, err := proc.RunBounded(ctx, "sh", []string{"-c", cmd}, proc.RunOptions{
		Dir:     dir,
		Env:     env,
		Stdout:  io.Discard,
		Stderr:  io.Discard,
		Timeout: timeout,
	})
	elapsedMS := time.Since(start).Milliseconds()
	if err != nil {
		return backtest.CheckRun{}, err
	}
	if res.StarterGone {
		return backtest.CheckRun{}, fmt.Errorf("bounded runner exited early (starter gone)")
	}
	return backtest.CheckRun{
		Command:   cmd,
		ExitCode:  res.ExitCode,
		TimedOut:  res.TimedOut,
		RuntimeMS: elapsedMS,
	}, nil
}

func removeTmpRootIfOnlySentinels(tmpRoot string) {
	entries, err := os.ReadDir(tmpRoot)
	if err != nil {
		return
	}
	for _, e := range entries {
		switch e.Name() {
		case ".git", ".luaurc", ".metadata_never_index", "CACHEDIR.TAG":
		default:
			return
		}
	}
	_ = os.RemoveAll(tmpRoot)
}

func errDetail(err error, stderr string) string {
	s := strings.TrimSpace(stderr)
	if s != "" {
		return s
	}
	return err.Error()
}
