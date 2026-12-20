// Package check implements the native Go handlers for `./zn check` and `./zn promote-check`.
package check

import (
	"context"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/store"
)

// Run executes `./zn check <id>` and returns its exit code (0 or 1). A staged item's check runs on its stage (f0618).
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, _ := cli.ParseFlags(args, nil)
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.WriteErr(e.Stderr, "check", stateutil.CLIFail("usage: check <id>"))
	}
	if st, item, found, err := stagedItem(ctx, e, pos[0]); err != nil {
		return stateutil.WriteErr(e.Stderr, "check", err)
	} else if found {
		ok, err := runStaged(ctx, e, st, item)
		if err != nil {
			return stateutil.WriteErr(e.Stderr, "check", err)
		}
		if !ok {
			return 1
		}
		return 0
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
	ok, runErr := deliveryutil.RunCheck(ctx, e, *item, members)
	if runErr != nil {
		return stateutil.WriteErr(e.Stderr, "check", runErr)
	}
	if !ok {
		return 1
	}
	return 0
}
