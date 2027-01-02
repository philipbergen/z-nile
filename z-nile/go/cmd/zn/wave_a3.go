package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	cmdaudit "znile/internal/cmd/audit"
	cmdbusy "znile/internal/cmd/busy"
	cmdcapture "znile/internal/cmd/capture"
	cmdcheckdesign "znile/internal/cmd/checkdesign"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	cmddesignrecord "znile/internal/cmd/designrecord"
	cmddoctor "znile/internal/cmd/doctor"
	"znile/internal/cmd/guardutil"
	cmdlessons "znile/internal/cmd/lessons"
	cmdmodel "znile/internal/cmd/model"
	cmdquery "znile/internal/cmd/query"
	cmdskills "znile/internal/cmd/skills"
	cmdtrace "znile/internal/cmd/trace"
	"znile/internal/host"
	"znile/internal/termstyle"
)

func isWaveA3Cmd(name string) bool {
	switch name {
	case "audit", "skills", "doctor", "model", "capture", "design-record", "busy", "check-design", "lessons", "trace":
		return true
	}
	return false
}

func waveA3NeedsRepoRootGuard(name string) bool {
	switch name {
	case "skills", "model", "capture", "design-record", "busy", "check-design", "lessons":
		return true
	}
	return false
}

func dispatchWaveA3(ctx context.Context, name string, args []string, opts cmdquery.Options) int {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Dir == "" {
		opts.Dir = "."
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if err := cli.RecordSpecTrace(cli.EnvLookup(opts.Env, "ZN_SPEC_TRACE"), name); err != nil {
		fmt.Fprintln(opts.Stderr, err.Error())
		return 2
	}
	if waveA3NeedsRepoRootGuard(name) {
		if err := cli.GuardRepoRoot(ctx, opts.Dir, opts.Env); err != nil {
			fmt.Fprintln(opts.Stderr, err.Error())
			return 1
		}
	}
	if rc := checkConflicts(ctx, name, args, opts.Dir, opts.Env, opts.Stderr); rc != 0 {
		return rc
	}
	var valued map[string]bool
	if name == "model" {
		valued = map[string]bool{"--can": false}
	} else if name == "lessons" {
		valued = map[string]bool{"--diff": false, "--stale": false, "--stats": false, "--approval": false, "--limit": true}
	}
	pos, flagOpts := cli.ParseFlags(args, valued)
	if name == "model" && len(flagOpts["--consent"]) > 0 {
		if err := guardutil.RefuseAgentFor(guardutil.Env{
			RepoRoot:   opts.Dir,
			Environ:    opts.Env,
			Stdin:      opts.Stdin,
			StdinIsTTY: opts.StdinIsTTY,
		}, "model --consent", "", "zn model --consent <cli>"); err != nil {
			fmt.Fprintln(opts.Stderr, err.Error())
			return 1
		}
	}
	if name != "doctor" {
		guardutil.BeatWorkerLive(ctx, guardutil.Env{
			RepoRoot: opts.Dir,
			Environ:  opts.Env,
		})
	}
	switch name {
	case "audit":
		return cmdaudit.Run(ctx, pos, flagOpts, opts)
	case "skills":
		return cmdskills.Run(ctx, pos, flagOpts, opts)
	case "doctor":
		return cmddoctor.Run(ctx, pos, flagOpts, opts)
	case "model":
		return cmdmodel.Run(ctx, pos, flagOpts, opts)
	case "capture":
		return cmdcapture.Run(ctx, pos, flagOpts, opts)
	case "design-record":
		return cmddesignrecord.Run(ctx, pos, flagOpts, opts)
	case "busy":
		return cmdbusy.Run(ctx, pos, flagOpts, opts)
	case "check-design":
		rc := cmdcheckdesign.Run(ctx, pos, flagOpts, opts)
		cpRC := checkDesignCheckPaths(ctx, pos, opts)
		if rc != 0 {
			return rc
		}
		return cpRC
	case "lessons":
		return cmdlessons.Run(ctx, pos, flagOpts, opts)
	case "trace":
		return cmdtrace.Run(ctx, pos, flagOpts, opts)
	}
	return 1
}

func checkDesignCheckPaths(ctx context.Context, pos []string, opts cmdquery.Options) int {
	id := ""
	if len(pos) > 0 {
		id = pos[0]
	}
	probs, err := deliveryutil.CheckDesignLint(ctx, opts.Dir, opts.Env, id)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "tracker check-design: %s\n", err.Error())
		return 1
	}
	if len(probs) > 0 {
		fmt.Fprintln(opts.Stdout, strings.Join(probs, "\n"))
		return 1
	}
	return 0
}

// runNativeAuditInTracker runs host-allowed `audit` natively in Go under the tracker lock,
// terminal output filter, sanitized environment, and post-run refresh.
func runNativeAuditInTracker(args []string, d deps, tracker *host.Tracker) int {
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
	code := dispatchWaveA3(d.context(), args[0], args[1:], cmdquery.Options{
		Dir:       tracker.Work,
		Env:       env,
		Stdout:    out,
		Stderr:    errOut,
		ColorMode: string(termstyle.ColorNever),
	})
	out.Flush()
	errOut.Flush()
	refreshTracker(d, tracker)
	return code
}
