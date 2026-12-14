// Package check implements the native Go handlers for `./zn check` and `./zn promote-check`.
package check

import (
	"context"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/store"
)

// Run executes `./zn check <id>` and returns its exit code (preserving 75 on lock-held).
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	pos, _ := cli.ParseFlags(args, nil)
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.WriteErr(e.Stderr, "check", stateutil.CLIFail("usage: check <id>"))
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "check", stateutil.EngineErr(err))
	}
	item, err := tracker.Get(pos[0])
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "check", stateutil.EngineErr(err))
	}
	var members []store.Item
	if item.Kind == store.KindRaft {
		members, err = tracker.Members(item.ID)
		if err != nil {
			return stateutil.WriteErr(e.Stderr, "check", stateutil.EngineErr(err))
		}
	}
	ok, code, runErr := deliveryutil.RunCheck(ctx, e, *item, members)
	if runErr != nil {
		return stateutil.WriteErr(e.Stderr, "check", runErr)
	}
	if !ok {
		if code == deliveryutil.ExitNotStarted {
			return deliveryutil.ExitGateNotStarted(e.Stderr)
		}
		return 1
	}
	return 0
}
