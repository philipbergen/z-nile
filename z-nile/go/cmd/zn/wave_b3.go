package main

import (
	"znile/internal/cmd/approve"
	"znile/internal/cmd/gostatus"
	"znile/internal/cmd/land"
	"znile/internal/cmd/sync"
)

// waveB3 is the publishing commands and the port's own report (c0553).
var waveB3 = map[string]waveCommand{
	"approve":   {run: approve.Run, beat: true},
	"go-status": {run: gostatus.Run, readOnly: true},
	"land":      {run: land.Run, beat: true, lune: true}, // its gate starts Lune
	"sync":      {run: sync.Run, beat: true},
}

func isWaveB3Cmd(name string) bool { _, ok := waveB3[name]; return ok }

func dispatchWaveB3(args []string, d deps) (int, bool) {
	if len(args) == 0 || !isWaveB3Cmd(args[0]) {
		return 0, false
	}
	code := runWave(args[0], args[1:], waveB3[args[0]], d)
	if args[0] == "sync" && code == 0 {
		code = refreshAfterExit0(d, waveEnv(d).RepoRoot, "sync") // the binary follows the source it was built from
	}
	return code, true
}
