package deliveryutil

import (
	"context"
	"fmt"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/store"
)

// RefuseListMode returns a CLI refusal when AC_LIST is set and non-empty.
func RefuseListMode(env []string) error {
	if v := cli.EnvLookup(env, "AC_LIST"); v != "" {
		return stateutil.CLIFail("AC_LIST is set: checks would only be listed, not run; unset it")
	}
	return nil
}

// RunCheck validates list mode, lints check.sh paths/sequestration, and streams bash <item.Dir>/check.sh preserving exit 75.
func RunCheck(ctx context.Context, env guardutil.Env, item store.Item, members []store.Item) (bool, int, error) {
	e := env.Normalized()
	if err := RefuseListMode(e.Environ); err != nil {
		return false, 1, err
	}
	var lintMembers []CheckLintTarget
	if item.Kind == store.KindRaft {
		lintMembers = make([]CheckLintTarget, 0, len(members))
		for _, m := range members {
			lintMembers = append(lintMembers, CheckLintTarget{Dir: m.Dir, ID: m.ID, Kind: m.Kind, State: m.State})
		}
	}
	problems, err := LintCheckItem(e.RepoRoot, CheckLintTarget{Dir: item.Dir, ID: item.ID, Kind: item.Kind, State: item.State}, lintMembers)
	if err != nil {
		return false, 1, err
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintf(e.Stderr, "check.sh lint: %s\n", p)
		}
		return false, 1, nil
	}
	fmt.Fprintf(e.Stdout, "\n=== %s check.sh\n", item.ID)
	ok, code := StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "bash", item.Dir+"/check.sh")
	if ok {
		return true, 0, nil
	}
	if code == ExitNotStarted {
		return false, ExitNotStarted, nil
	}
	return false, 1, nil
}
