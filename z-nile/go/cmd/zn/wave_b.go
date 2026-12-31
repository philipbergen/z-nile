package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"znile/internal/cmd/approve"
	"znile/internal/cmd/cli"
	cmdclose "znile/internal/cmd/closecmd"
	cmddecision "znile/internal/cmd/decision"
	cmdfold "znile/internal/cmd/fold"
	"znile/internal/cmd/guardutil"
	cmdguess "znile/internal/cmd/guess"
	cmdnew "znile/internal/cmd/newcmd"
	cmdrecombine "znile/internal/cmd/recombine"
	cmdreject "znile/internal/cmd/reject"
	cmdrelease "znile/internal/cmd/release"
	cmdrework "znile/internal/cmd/rework"
	cmdrule "znile/internal/cmd/rule"
	cmdstack "znile/internal/cmd/stack"
	cmdstage "znile/internal/cmd/stage"
	cmdstatus "znile/internal/cmd/status"
	cmdunfold "znile/internal/cmd/unfold"
	"znile/internal/host"
	"znile/internal/termstyle"
)

func isWaveBCmd(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "new", "status", "close", "decision", "fold", "unfold", "recombine", "reject", "release", "guess", "rework", "rule", "stack", "stage":
		return true
	}
	return false
}

func runWaveBCmd(ctx context.Context, name string, args []string, env guardutil.Env) int {
	switch name {
	case "new":
		return cmdnew.Run(ctx, env, args)
	case "status":
		return cmdstatus.Run(ctx, env, args)
	case "close":
		return cmdclose.Run(ctx, env, args)
	case "decision":
		return cmddecision.Run(ctx, env, args)
	case "fold":
		return cmdfold.Run(ctx, env, args)
	case "unfold":
		return cmdunfold.Run(ctx, env, args)
	case "recombine":
		return cmdrecombine.Run(ctx, env, args)
	case "reject":
		return cmdreject.Run(ctx, env, args)
	case "release":
		return cmdrelease.Run(ctx, env, args)
	case "guess":
		return cmdguess.Run(ctx, env, args)
	case "rework":
		return cmdrework.RunWithOptions(ctx, env, args, cmdrework.Options{RefreshApprovals: approve.RefreshAll})
	case "rule":
		return cmdrule.Run(ctx, env, args)
	case "stack":
		return cmdstack.Run(ctx, env, args)
	case "stage":
		return cmdstage.Run(ctx, env, args)
	}
	return 1
}

func dispatchWaveB(args []string, d deps) (int, bool) {
	if !isWaveBCmd(args) {
		return 0, false
	}
	name := args[0]
	rest := args[1:]
	if name == "rework" && reworkNeedsTerminal(rest) {
		if code := checkReworkEnv(rest, d); code != 0 {
			return code, true
		}
	}
	stdout := d.stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := d.stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	stdin := d.stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	if err := cli.RecordSpecTrace(cli.EnvLookup(d.env, "ZN_SPEC_TRACE"), name); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2, true
	}
	lowerEngineCPU(d)
	env := appendRokitBin(d.env, d.env)
	var dir, rel string
	if cwd := callerCwd(d); cwd != "" {
		dir = cwd
		if top, r, ok := d.repoTop(cwd, env); ok {
			dir = top
			rel = r
			env = withEnv(env, map[string]string{"ZN_TOP": top, "ZN_CWD": rel})
		}
	}
	ctx := d.context()
	if err := cli.GuardRepoRoot(ctx, dir, env); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1, true
	}
	if rc := checkConflicts(ctx, name, rest, dir, env, stderr); rc != 0 {
		return rc, true
	}
	gEnv := guardutil.Env{
		RepoRoot:    dir,
		RelCwd:      rel,
		Environ:     env,
		Stdin:       stdin,
		Stdout:      stdout,
		Stderr:      stderr,
		AbsPaths:    cli.EnvLookup(env, "ZN_ABSOLUTE_PATHS") == "1",
		StdinIsTTY:  d.stdinIsTTY,
		StdoutIsTTY: d.stdoutIsTTY,
		ColorMode:   d.colorMode,
	}
	guardutil.BeatWorkerLive(ctx, gEnv)
	return runWaveBCmd(ctx, name, rest, gEnv), true
}

// runNativeWaveBInTracker runs host-allowed `status` and `new issue` natively in Go under the tracker lock, terminal
// output filter, sanitized environment, and post-run refresh.
func runNativeWaveBInTracker(args []string, d deps, tracker *host.Tracker) int {
	lock, err := host.LockTracker(tracker.Dir, 30*time.Second)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	defer lock.Release()
	env, err := enterTrackerNative(d, tracker, d.env)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	if d.onHostNative != nil {
		d.onHostNative(tracker.Work, env)
	}
	out, errOut := newTerminalFilter(d.stdout), newTerminalFilter(d.stderr)
	ctx := d.context()
	name := args[0]
	var code int
	if terr := cli.RecordSpecTrace(cli.EnvLookup(env, "ZN_SPEC_TRACE"), name); terr != nil {
		fmt.Fprintln(errOut, terr.Error())
		code = 2
	} else if gerr := cli.GuardRepoRoot(ctx, tracker.Work, env); gerr != nil {
		fmt.Fprintln(errOut, gerr.Error())
		code = 1
	} else if rc := checkConflicts(ctx, name, args[1:], tracker.Work, env, errOut); rc != 0 {
		code = rc
	} else {
		stdin := d.stdin
		if stdin == nil {
			stdin = os.Stdin
		}
		gEnv := guardutil.Env{
			RepoRoot:   tracker.Work,
			RelCwd:     cli.EnvLookup(env, "ZN_CWD"),
			Environ:    env,
			Stdin:      stdin,
			Stdout:     out,
			Stderr:     errOut,
			AbsPaths:   true,
			SkipBeat:   true,
			StdinIsTTY: d.stdinIsTTY,
			ColorMode:  string(termstyle.ColorNever),
		}
		code = runWaveBCmd(ctx, name, args[1:], gEnv)
	}
	out.Flush()
	errOut.Flush()
	refreshTracker(d, tracker)
	return code
}
