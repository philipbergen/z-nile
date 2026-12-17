package main

import (
	"context"

	cmddispatch "znile/internal/cmd/dispatch"
	"znile/internal/cmd/guardutil"
	cmdlocallimit "znile/internal/cmd/locallimit"
	"znile/internal/cmd/watchtrace"
)

// waveD2 is the dispatcher and the two script commands no earlier design covered (c0594).
var waveD2 = map[string]waveCommand{
	"dispatch": {run: func(ctx context.Context, env guardutil.Env, args []string) int {
		return cmddispatch.Run(ctx, env, args, cmddispatch.Deps{})
	}, beat: true},
	"local-limit": {run: cmdlocallimit.Run, readOnly: true},
	"watch-trace": {run: watchtrace.Run, readOnly: true, lune: true},
}

func isWaveD2Cmd(name string) bool { _, ok := waveD2[name]; return ok }

func dispatchWaveD2(args []string, d deps) (int, bool) {
	if len(args) == 0 || !isWaveD2Cmd(args[0]) {
		return 0, false
	}
	return runWave(args[0], args[1:], waveD2[args[0]], d), true
}
