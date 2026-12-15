package main

import (
	"context"

	"znile/internal/cmd/approve"
	"znile/internal/cmd/board"
	"znile/internal/cmd/compact"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/migrate"
	"znile/internal/cmd/remap"
	"znile/internal/cmd/renumber"
)

// boardDeps is what the board asks of the packages that import it.
func boardDeps() board.Deps { return board.Deps{RefreshApprovals: approve.Refresh} }

// waveB4 is the board and the commands that change ids and layouts (c0554).
var waveB4 = map[string]waveCommand{
	"board": {run: func(ctx context.Context, env guardutil.Env, args []string) int {
		return board.Run(ctx, env, args, boardDeps())
	}, readOnly: true, beat: true},
	"renumber": {run: func(ctx context.Context, env guardutil.Env, args []string) int {
		return renumber.Run(ctx, env, args, renumber.Deps{})
	}, beat: true},
	"compact": {run: func(ctx context.Context, env guardutil.Env, args []string) int {
		return compact.Run(ctx, env, args, compact.Deps{})
	}, beat: true},
	"remap": {run: func(ctx context.Context, env guardutil.Env, args []string) int {
		return remap.Run(ctx, env, args, remap.Deps{})
	}, beat: true},
	"migrate": {run: func(ctx context.Context, env guardutil.Env, args []string) int {
		return migrate.Run(ctx, env, args, migrate.Deps{})
	}, beat: true},
}

func isWaveB4Cmd(name string) bool { _, ok := waveB4[name]; return ok }

func dispatchWaveB4(args []string, d deps) (int, bool) {
	if len(args) == 0 || !isWaveB4Cmd(args[0]) {
		return 0, false
	}
	return runWave(args[0], args[1:], waveB4[args[0]], d), true
}
