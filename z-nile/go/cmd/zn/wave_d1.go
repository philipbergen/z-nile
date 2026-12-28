package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	cmdaffected "znile/internal/cmd/affected"
	cmdbacktest "znile/internal/cmd/backtest"
	"znile/internal/cmd/cli"
	cmddream "znile/internal/cmd/dream"
	cmdeval "znile/internal/cmd/eval"
	"znile/internal/cmd/guardbash"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/idea"
	cmdpdi "znile/internal/cmd/pdi"
	cmdplan "znile/internal/cmd/plan"
	"znile/internal/cmd/preflight"
	"znile/internal/cmd/reachcheck"
	"znile/internal/cmd/rebalance"
	cmdroots "znile/internal/cmd/roots"
	"znile/internal/cmd/specs"
	cmdtributarydesc "znile/internal/cmd/tributarydesc"
	cmdvacuousexempt "znile/internal/cmd/vacuousexempt"
	cmdwatchcheck "znile/internal/cmd/watchcheck"
	"znile/internal/cmd/watchcmd"
	"znile/internal/cmd/work"
)

// waveCommand is a ported command and what its front door does before it runs.
type waveCommand struct {
	run       func(context.Context, guardutil.Env, []string) int
	readOnly  bool // exempt from the repository guard, as the gate's and the hook's commands are
	beat      bool // tells the live view that the worker it runs under is alive
	ownLimits bool // runs under limits its caller set, so the engine's CPU limit is not applied
}

// waveD1 is the gate's, the hook's and the worker's commands (c0555).
var waveD1 = map[string]waveCommand{
	"affected":       {run: cmdaffected.Run, readOnly: true},
	"backtest":       {run: cmdbacktest.Run, readOnly: true},
	"roots":          {run: cmdroots.Run, readOnly: true},
	"guard-bash":     {run: guardbash.Run, readOnly: true, ownLimits: true},
	"preflight":      {run: preflight.Run, readOnly: true},
	"specs":          {run: specs.Run, readOnly: true},
	"reach-check":    {run: reachcheck.Run, readOnly: true},
	"watch-check":    {run: cmdwatchcheck.Run, readOnly: true},
	"vacuous-exempt": {run: cmdvacuousexempt.Run, readOnly: true},

	"dream": {run: func(ctx context.Context, env guardutil.Env, args []string) int {
		return cmddream.Run(ctx, env, args, nativeGoCommands)
	}, readOnly: true},
	"tributary-describe":    {run: cmdtributarydesc.Run, readOnly: true},
	"eval":                  {run: cmdeval.Run, beat: true},
	"idea":                  {run: idea.Run, beat: true},
	"pdi":                   {run: cmdpdi.Run, beat: true},
	"plan":                  {run: cmdplan.Run},
	"rebalance-tributaries": {run: rebalance.Run},
	"work":                  {run: work.Run}, // it registers the worker itself, so it needs no beat

	"watch-bootstrap": {run: watchcmd.RunBootstrap, beat: true},
	"watch-kick":      {run: watchcmd.RunKick, beat: true},
	"watch-net":       {run: watchcmd.RunNet, beat: true},
}

func isWaveD1Cmd(name string) bool { _, ok := waveD1[name]; return ok }

func waveD1ReadOnly(name string) bool { return waveD1[name].readOnly }

func dispatchWaveD1(args []string, d deps) (int, bool) {
	if len(args) == 0 || !isWaveD1Cmd(args[0]) {
		return 0, false
	}
	if args[0] == "work" {
		d = openWorkUI(args[1:], d)
	}
	return runWave(args[0], args[1:], waveD1[args[0]], d), true
}

// isPortedCmd is every command the waves b3, b4, d1, d2 and d4 run in Go.
func isPortedCmd(name string) bool {
	return isWaveB3Cmd(name) || isWaveB4Cmd(name) || isWaveD1Cmd(name) || isWaveD2Cmd(name) || isWaveD4Cmd(name)
}

func refuseInHost(what string, d deps) int {
	fmt.Fprintf(d.stderr, "zn: %s: not yet available in a host repository. Here zn runs new issue, list, audit, status, guesses and find (and help, version and init): use one of those, or run %s in a z-nile repository of its own\n", what, what)
	return exitRefused
}

// outsideZNile reports whether the command is asked of a repository with no z-nile in it. `work --ui` is answered there too: it opens the app
// this binary carries.
func outsideZNile(name string, args []string, d deps) bool {
	if name == "work" {
		if _, wantUI, _ := workUIAppArgs(args, d); wantUI {
			return false
		}
	}
	cwd := callerCwd(d)
	if cwd == "" {
		return false
	}
	top, _, ok := d.repoTop(cwd, d.env)
	return ok && !guardutil.IsDir(filepath.Join(top, "z-nile"))
}

// dispatchPorted runs args in the wave that has its command.
func dispatchPorted(args []string, d deps) (int, bool) {
	for _, dispatch := range []func([]string, deps) (int, bool){dispatchWaveB3, dispatchWaveB4, dispatchWaveD1, dispatchWaveD2} {
		if code, handled := dispatch(args, d); handled {
			return code, true
		}
	}
	return dispatchWaveD4(args, d)
}

// runWave is the front door every ported command goes through: the spec trace, the refusal in a repository with no z-nile, the
// CPU limit, the repository guard, the worker's beat, then the command.
func runWave(name string, args []string, c waveCommand, d deps) int {
	env := waveEnv(d)
	if err := cli.RecordSpecTrace(cli.EnvLookup(d.env, "ZN_SPEC_TRACE"), name); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return 2
	}
	if outsideZNile(name, args, d) {
		return refuseInHost(name, d)
	}
	if !c.ownLimits {
		lowerEngineCPU(d)
	}
	ctx := d.context()
	if !c.readOnly {
		if err := cli.GuardRepoRoot(ctx, env.RepoRoot, env.Environ); err != nil {
			fmt.Fprintln(env.Stderr, err)
			return 1
		}
	}
	if rc := checkConflicts(ctx, name, args, env.RepoRoot, env.Environ, env.Stderr); rc != 0 {
		return rc
	}
	if c.beat {
		guardutil.BeatWorkerLive(ctx, env)
	}
	return c.run(ctx, env, args)
}

// waveEnv is what a command may know of its caller. Outside a git repository RepoRoot is the folder it was started in.
func waveEnv(d deps) guardutil.Env {
	env := guardutil.Env{Stdin: d.stdin, Stdout: d.stdout, Stderr: d.stderr, StdinIsTTY: d.stdinIsTTY}
	if env.Stdin == nil {
		env.Stdin = os.Stdin
	}
	if env.Stdout == nil {
		env.Stdout = os.Stdout
	}
	if env.Stderr == nil {
		env.Stderr = os.Stderr
	}
	environ := d.env
	if cwd := callerCwd(d); cwd != "" {
		env.CallerDir = cwd
		if phys, perr := cli.PhysicalDir(cwd); perr == nil {
			env.CallerDir = phys
		}
		env.RepoRoot = cwd
		if top, rel, ok := d.repoTop(cwd, d.env); ok {
			env.RepoRoot, env.RelCwd = top, rel
			environ = withEnv(environ, map[string]string{"ZN_TOP": top, "ZN_CWD": rel})
		}
	}
	env.Environ = appendRokitBin(environ, d.env)
	env.AbsPaths = cli.EnvLookup(env.Environ, "ZN_ABSOLUTE_PATHS") == "1"
	return env
}
