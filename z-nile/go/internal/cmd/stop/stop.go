// Package stop implements the native Go handler for `./zn stop <R-id|issue-id>`.
package stop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"znile/internal/cmd/audit"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/store"
)

// Run executes `./zn stop <R-id|issue-id>` and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, _ := cli.ParseFlags(args, nil)
	if err := runStop(ctx, e, pos); err != nil {
		return stateutil.WriteErr(e.Stderr, "stop", err)
	}
	return 0
}

func runStop(ctx context.Context, e guardutil.Env, pos []string) error {
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: stop <R-id> | stop <issue>")
	}
	target := pos[0]
	if !store.IsRaftID(target) {
		return stopIssue(ctx, e, target)
	}
	return stopRaft(ctx, e, target)
}

func stopIssue(ctx context.Context, e guardutil.Env, id string) error {
	if !store.IsIssueID(id) {
		return stateutil.CLIFailf("%s is neither a raft nor an issue", id)
	}
	if err := deliveryutil.MainCheckoutGuards(ctx, e, "stop"); err != nil {
		return err
	}
	pulled, err := deliveryutil.PullMain(ctx, e)
	if err != nil {
		return err
	}
	if pulled != "" {
		return stateutil.CLIFailf("stop: cannot fast-forward the main checkout: %s", pulled)
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	issue, err := tracker.Get(id)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if issue.State != store.StateActive {
		return stateutil.CLIFailf("%s is in %s on origin/main: stop <issue> gives back an active issue only", id, issue.Dir)
	}
	raw, err := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Doc)))
	if err != nil {
		return stateutil.EngineErr(err)
	}
	fm := cli.LenientFront(string(raw))
	raftID := fm["raft"]
	var raft *store.Item
	if store.IsRaftID(raftID) {
		raft, _ = tracker.Find(raftID)
	}
	raftDir := ""
	raftStatus := ""
	if raft != nil {
		raftDir = raft.Dir
		if rRaw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(raft.Doc))); rerr == nil {
			raftStatus = cli.LenientFront(string(rRaw))["status"]
		}
	}
	if audit.RaftHolds(fm, raftDir, raftStatus) {
		return stateutil.CLIFailf("%s is held by its raft %s: use ./zn stop %s", id, raftID, raftID)
	}
	stillActive := func(item, now string) string {
		if now == "active" {
			return ""
		}
		return fmt.Sprintf("%s is %s on origin/main, not active: nothing to stop", item, now)
	}
	why := "no raft"
	if raftID != "" {
		why = fmt.Sprintf("raft %s doesn't hold it", raftID)
	}
	stamp, err := deliveryutil.FreshStamp(ctx, e, "prepared")
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if _, err := deliveryutil.MoveOnOrigin(ctx, e, []string{id}, store.StateBacklog, stamp, fmt.Sprintf("tracker: stop %s (%s)", id, why), stillActive, nil, nil, stateutil.GuardOptions(nil)); err != nil {
		return stateutil.CLIFailf("stop: %s", err.Error())
	}
	failed, err := deliveryutil.PullMain(ctx, e)
	if err != nil {
		return err
	}
	if failed != "" {
		return stateutil.CLIFailf("stopped on origin/main, but pulling the main checkout failed: %s", failed)
	}
	deliveryutil.DefaultEmitter().ReleaseUnit(ctx, e, id, "back")
	fmt.Fprintf(e.Stdout, "gave back %s (%s): it is in the backlog, prepared\n", id, why)
	return nil
}

// stopRaft is stateutil.StopActiveRaft: the one stop <R-id> protocol (plain give-back, raise-stop and the backlog
// restamp) that Wave B's rework and this command share (G2, zz-arch Rule 5).
func stopRaft(ctx context.Context, e guardutil.Env, raftID string) error {
	return stateutil.StopActiveRaft(ctx, e, raftID)
}
