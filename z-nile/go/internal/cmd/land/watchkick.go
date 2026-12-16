package land

import (
	"context"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/watchcmd"
	"znile/internal/watchmap"
)

const (
	// NoPassLimitSeconds is how far main may be ahead of the last pass commit before the pass is stale (watchcmd.NoPassLimitSeconds).
	NoPassLimitSeconds = watchcmd.NoPassLimitSeconds
	// CPUSpecDefault is the CPU seconds a net needs at least (watchmap.SpecDefaultCPU).
	CPUSpecDefault = watchmap.SpecDefaultCPU
)

// KickOptions are the limits of a kick in seconds (watchcmd.KickOptions).
type KickOptions = watchcmd.KickOptions

// Kick starts the watch net after a landing (watchcmd.Kick).
func Kick(ctx context.Context, env guardutil.Env, opts KickOptions) bool {
	return watchcmd.Kick(ctx, env, opts)
}

// StepKickRefusal is why a command in env may not start the net, "" when it may: a dispatched step cannot push the net's records
// (watchmap.StepKick).
func StepKickRefusal(env []string) string {
	vars := make(map[string]string)
	for _, name := range []string{"ZN_DISPATCH", "ZN_PUBLISH_BROKER"} {
		vars[name] = cli.EnvLookup(env, name)
	}
	return watchmap.StepKick(vars)
}

// CPULimitOK reports whether a net may run under the hard CPU limit (watchmap.HardCPULimitOK).
func CPULimitOK(hard uint64, hasLimit bool, floor uint64) bool {
	return watchmap.HardCPULimitOK(hard, hasLimit, floor)
}

// NoPassLine says since when no net has passed, "" while the last pass is fresh (watchmap.NoPassLine).
func NoPassLine(passed, newest, limit int64) string {
	return watchmap.NoPassLine(passed, newest, limit)
}
