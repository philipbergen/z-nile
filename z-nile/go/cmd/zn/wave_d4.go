package main

import (
	cmdbudget "znile/internal/cmd/budget"
	cmdproofcache "znile/internal/cmd/proofcache"
	"znile/internal/cmd/settings"
	cmdstaticcache "znile/internal/cmd/staticcache"
)

// waveD4 is the gate's own commands the cutover moved out of standalone Luau scripts (c0524): its settings switch, its
// proof receipts and its static checks' receipts. Like the gate's other commands they are exempt from the repository
// guard and tell the live view nothing.
var waveD4 = map[string]waveCommand{
	"budget":       {run: cmdbudget.Run, readOnly: true},
	"settings":     {run: settings.Run, readOnly: true},
	"proof-cache":  {run: cmdproofcache.Run, readOnly: true},
	"static-cache": {run: cmdstaticcache.Run, readOnly: true},
}

func isWaveD4Cmd(name string) bool { _, ok := waveD4[name]; return ok }

func dispatchWaveD4(args []string, d deps) (int, bool) {
	if len(args) == 0 || !isWaveD4Cmd(args[0]) {
		return 0, false
	}
	return runWave(args[0], args[1:], waveD4[args[0]], d), true
}
