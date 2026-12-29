package main

import (
	"context"
	"fmt"
	"os"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	cmdmetrics "znile/internal/cmd/metrics"
	cmdoutcome "znile/internal/cmd/outcome"
	cmdprovenance "znile/internal/cmd/provenance"
	cmdrecord "znile/internal/cmd/record"
	cmdspend "znile/internal/cmd/spend"
	cmdstats "znile/internal/cmd/stats"
	cmdwho "znile/internal/cmd/who"
)

func isWaveB2Cmd(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "provenance", "who", "record", "spend", "stats", "metrics", "outcome":
		return true
	}
	return false
}

func runWaveB2Cmd(ctx context.Context, name string, args []string, env guardutil.Env) int {
	switch name {
	case "provenance":
		return cmdprovenance.Run(ctx, env, args)
	case "who":
		return cmdwho.Run(ctx, env, args)
	case "record":
		return cmdrecord.Run(ctx, env, args)
	case "spend":
		return cmdspend.Run(ctx, env, args)
	case "metrics":
		return cmdmetrics.Run(ctx, env, args)
	case "stats":
		return cmdstats.Run(ctx, env, args)
	case "outcome":
		return cmdoutcome.Run(ctx, env, args)
	}
	return 1
}

func dispatchWaveB2(args []string, d deps) (int, bool) {
	if !isWaveB2Cmd(args) {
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
	env := appendRokitBin(d.env, d.env)
	var dir, rel string
	if cwd := callerCwd(d); cwd != "" {
		dir = cwd
		if top, r, ok := d.repoTop(cwd, env); ok {
			dir = top
			rel = r
			env = withEnv(env, map[string]string{"ZN_TOP": top, "ZN_CWD": rel})
		} else {
			env = withEnv(env, map[string]string{"ZN_TOP": dir, "ZN_CWD": ""})
		}
	}
	ctx := d.context()
	if name != "metrics" && name != "stats" {
		if err := cli.GuardRepoRoot(ctx, dir, env); err != nil {
			fmt.Fprintln(stderr, err.Error())
			return 1, true
		}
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
	return runWaveB2Cmd(ctx, name, rest, gEnv), true
}
