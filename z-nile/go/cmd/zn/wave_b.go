package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"znile/internal/cmd/cli"
	cmdclose "znile/internal/cmd/closecmd"
	cmdfold "znile/internal/cmd/fold"
	"znile/internal/cmd/guardutil"
	cmdguess "znile/internal/cmd/guess"
	cmdnew "znile/internal/cmd/newcmd"
	cmdrecombine "znile/internal/cmd/recombine"
	cmdrelease "znile/internal/cmd/release"
	cmdrework "znile/internal/cmd/rework"
	cmdstatus "znile/internal/cmd/status"
	cmdunfold "znile/internal/cmd/unfold"
	"znile/internal/host"
)

func isWaveBCmd(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "new", "status", "close", "fold", "unfold", "recombine", "release", "guess", "rework":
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
	case "fold":
		return cmdfold.Run(ctx, env, args)
	case "unfold":
		return cmdunfold.Run(ctx, env, args)
	case "recombine":
		return cmdrecombine.Run(ctx, env, args)
	case "release":
		return cmdrelease.Run(ctx, env, args)
	case "guess":
		return cmdguess.Run(ctx, env, args)
	case "rework":
		return cmdrework.Run(ctx, env, args)
	}
	return 1
}

func dispatchWaveB(args []string, d deps, tracker *host.Tracker, payloadDir string) (int, bool) {
	if !isWaveBCmd(args) {
		return 0, false
	}
	if tracker != nil {
		return runNativeWaveBInTracker(args, d, tracker, payloadDir), true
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
	if d.cwd != nil {
		if cwd, err := d.cwd(); err == nil {
			dir = cwd
			if top, r, ok := gitRepoTop(cwd, env); ok {
				dir = top
				rel = r
				env = withEnv(env, map[string]string{"ZN_TOP": top, "ZN_CWD": rel})
			}
		}
	} else if cwd, err := os.Getwd(); err == nil {
		dir = cwd
		if top, r, ok := gitRepoTop(cwd, env); ok {
			dir = top
			rel = r
			env = withEnv(env, map[string]string{"ZN_TOP": top, "ZN_CWD": rel})
		}
	}
	ctx := context.Background()
	if err := cli.GuardRepoRoot(ctx, dir, env); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1, true
	}
	gEnv := guardutil.Env{
		RepoRoot:   dir,
		RelCwd:     rel,
		Environ:    env,
		Stdin:      stdin,
		Stdout:     stdout,
		Stderr:     stderr,
		AbsPaths:   cli.EnvLookup(env, "ZN_ABSOLUTE_PATHS") == "1",
		StdinIsTTY: d.stdinIsTTY,
	}
	guardutil.BeatWorkerLive(ctx, gEnv)
	return runWaveBCmd(ctx, name, rest, gEnv), true
}

func runNativeWaveBInTracker(args []string, d deps, tracker *host.Tracker, payloadDir string) int {
	lock, err := host.LockTracker(tracker.Dir, 30*time.Second)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	defer lock.Release()
	env, err := enterTrackerNative(d, tracker, payloadDir, d.env)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	if d.onHostNative != nil {
		d.onHostNative(tracker.Work, env)
	}
	out, errOut := newTerminalFilter(d.stdout), newTerminalFilter(d.stderr)
	ctx := context.Background()
	name := args[0]
	var code int
	if terr := cli.RecordSpecTrace(cli.EnvLookup(env, "ZN_SPEC_TRACE"), name); terr != nil {
		fmt.Fprintln(errOut, terr.Error())
		code = 2
	} else if gerr := cli.GuardRepoRoot(ctx, tracker.Work, env); gerr != nil {
		fmt.Fprintln(errOut, gerr.Error())
		code = 1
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
		}
		code = runWaveBCmd(ctx, name, args[1:], gEnv)
	}
	out.Flush()
	errOut.Flush()
	steps, err := tracker.Refresh(payloadDir)
	for _, s := range steps {
		fmt.Fprintln(d.stderr, "zn: "+s)
	}
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: the command ran, but the tracker's worktree stays where it was: %v\n", err)
	}
	return code
}
