package main

import (
	"context"
	"slices"

	"znile/internal/cmd/approve"
	"znile/internal/cmd/explain"
	"znile/internal/cmd/gostatus"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/land"
	"znile/internal/cmd/mergeready"
	cmdquestions "znile/internal/cmd/questions"
	"znile/internal/cmd/sync"
	cmdtaste "znile/internal/cmd/taste"
)

func runApprove(ctx context.Context, env guardutil.Env, args []string) int {
	return approve.RunWithOptions(ctx, env, args, approve.Options{
		RunSync: func(c context.Context, e guardutil.Env) int {
			return sync.Run(c, e, []string{"--sync-board"})
		},
	})
}

// waveB3 is the publishing commands and the port's own report (c0553).
var waveB3 = map[string]waveCommand{
	"approve":     {run: runApprove, beat: true},
	"explain":     {run: explain.Run, readOnly: true},
	"go-status":   {run: gostatus.Run, readOnly: true},
	"land":        {run: land.RunAlias, beat: true},
	"merge-ready": {run: mergeready.Run, readOnly: true},
	"publish":     {run: land.Run, beat: true},
	"questions":   {run: cmdquestions.Run, readOnly: true},
	"sync":        {run: sync.Run, beat: true},
	"taste":       {run: cmdtaste.Run, readOnly: true},
}

func isWaveB3Cmd(name string) bool { _, ok := waveB3[name]; return ok }

func dispatchWaveB3(args []string, d deps) (int, bool) {
	if len(args) == 0 || !isWaveB3Cmd(args[0]) {
		return 0, false
	}
	cmd := waveB3[args[0]]
	boardOnly := args[0] == "sync" && slices.Contains(args[1:], "--board-only")
	if boardOnly {
		cmd.beat = false
	}
	code := runWave(args[0], args[1:], cmd, d)
	if args[0] == "sync" && code == 0 && !boardOnly {
		code = refreshAfterExit0(d, waveEnv(d).RepoRoot, "sync") // the binary follows the source it was built from
	}
	return code, true
}
