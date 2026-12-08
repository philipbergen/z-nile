package query

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"znile/internal/cmd/cli"
	"znile/internal/store"
)

// RunRaftPlan prints the no-default-raft skip lines for every prepared raftless backlog issue (f0464).
func RunRaftPlan(ctx context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	opts = opts.normalized()
	if len(pos) > 0 {
		return cliFail("usage: raft-plan [--apply]")
	}
	if len(flagOpts["--apply"]) > 0 {
		if err := cli.RefuseInMainCheckout(ctx, opts.Dir, opts.Env, "raft-plan --apply", "", ""); err != nil {
			return cliFail(err.Error())
		}
	}
	tracker, err := store.OpenTracker(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	issues, err := tracker.All(store.KindIssue)
	if err != nil {
		return engineErr(err)
	}
	ids := make([]string, 0)
	for _, it := range issues {
		raw, err := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(it.Doc)))
		if err != nil {
			return engineErr(err)
		}
		fm := cli.LenientFront(string(raw))
		st := cli.EffectiveStatus(fm, string(it.State))
		if it.State == store.StateBacklog && st == "prepared" && fm["design"] == "ready" && fm["raft"] == "" {
			ids = append(ids, it.ID)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		fmt.Fprintf(opts.Stdout, "skip %s: no default raft (f0464): ./zn ready %s readies it alone; a raft of several is made only from members a person names (z-raft <ids>)\n", id, id)
	}
	if len(ids) == 0 {
		fmt.Fprintln(opts.Stdout, "raft-plan: nothing to raft (no prepared issue without a raft)")
	}
	return nil
}
