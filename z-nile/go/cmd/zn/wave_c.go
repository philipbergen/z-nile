package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	cmdcheck "znile/internal/cmd/check"
	"znile/internal/cmd/cli"
	cmdcommit "znile/internal/cmd/commit"
	cmddone "znile/internal/cmd/done"
	cmdfinish "znile/internal/cmd/finish"
	cmdfocus "znile/internal/cmd/focus"
	"znile/internal/cmd/guardutil"
	cmdready "znile/internal/cmd/ready"
	cmdrestack "znile/internal/cmd/restack"
	cmdsalvage "znile/internal/cmd/salvage"
	cmdstart "znile/internal/cmd/start"
	cmdstop "znile/internal/cmd/stop"
	cmdworktree "znile/internal/cmd/worktree"
	"znile/internal/payload"
)

func isWaveCCmd(name string) bool {
	switch name {
	case "worktree", "worktree-prune", "focus", "check", "promote-check",
		"ready", "stop", "start", "commit", "finish", "restack", "salvage", "done":
		return true
	}
	return false
}

func needsEmbeddedLune(name string) bool {
	switch name {
	case "check", "promote-check", "finish", "restack", "salvage", "done":
		return true
	}
	return false
}

func waveCExemptRepoRoot(name string) bool {
	return name == "promote-check"
}

func runWaveCCmd(ctx context.Context, name string, args []string, env guardutil.Env) int {
	switch name {
	case "worktree":
		return cmdworktree.Run(ctx, env, args)
	case "worktree-prune":
		return cmdworktree.RunPrune(ctx, env, args)
	case "focus":
		return cmdfocus.Run(ctx, env, args)
	case "check":
		return cmdcheck.Run(ctx, env, args)
	case "promote-check":
		return cmdcheck.RunPromoteCheck(ctx, env, args)
	case "ready":
		return cmdready.Run(ctx, env, args)
	case "stop":
		return cmdstop.Run(ctx, env, args)
	case "start":
		return cmdstart.Run(ctx, env, args)
	case "commit":
		return cmdcommit.Run(ctx, env, args)
	case "finish":
		return cmdfinish.Run(ctx, env, args)
	case "restack":
		return cmdrestack.Run(ctx, env, args)
	case "salvage":
		return cmdsalvage.Run(ctx, env, args)
	case "done":
		return cmddone.Run(ctx, env, args)
	}
	return 1
}

func dispatchWaveC(args []string, d deps, p payload.Payload, hasPayload bool) (int, bool) {
	if len(args) == 0 || !isWaveCCmd(args[0]) {
		return 0, false
	}
	name := args[0]
	rest := args[1:]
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
	env := d.env
	var dir, rel, top string
	if d.cwd != nil {
		if cwd, err := d.cwd(); err == nil {
			dir = cwd
			if t, r, ok := gitRepoTop(cwd, env); ok {
				top = t
				dir = t
				rel = r
				env = withEnv(env, map[string]string{"ZN_TOP": t, "ZN_CWD": r})
			}
		}
	} else if cwd, err := os.Getwd(); err == nil {
		dir = cwd
		if t, r, ok := gitRepoTop(cwd, env); ok {
			top = t
			dir = t
			rel = r
			env = withEnv(env, map[string]string{"ZN_TOP": t, "ZN_CWD": r})
		}
	}
	ctx := context.Background()
	if !waveCExemptRepoRoot(name) {
		if err := cli.GuardRepoRoot(ctx, dir, env); err != nil {
			fmt.Fprintln(stderr, err.Error())
			return 1, true
		}
	}
	if needsEmbeddedLune(name) && hasPayload {
		cache, err := payload.CacheFolder(d.env)
		if err != nil {
			fmt.Fprintf(stderr, "zn: %v\n", err)
			return exitRefused, true
		}
		payloadDir, _, err := payload.ExtractNotify(cache, p, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "zn: %v\n", err)
			return exitRefused, true
		}
		env = withLuneFirst(env, filepath.Join(payloadDir, "bin"))
	}
	env = appendRokitBin(env, d.env)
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
	code := runWaveCCmd(ctx, name, rest, gEnv)
	if name == "done" && code == 0 && top != "" {
		if rc := refreshAfterExit0(d, top, "done"); rc != 0 {
			return rc, true
		}
	}
	return code, true
}
