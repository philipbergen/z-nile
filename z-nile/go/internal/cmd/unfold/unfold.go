// Package unfold implements the tracker CLI `unfold` command (removing members from a backlog or dead raft).
package unfold

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/publish"
	"znile/internal/store"
)

// Run executes `zn unfold <R-id> <issue>...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	pos, _ := cli.ParseFlags(args, nil)
	if err := run(ctx, e, pos); err != nil {
		return stateutil.WriteErr(e.Stderr, "unfold", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string) error {
	if len(pos) < 2 || !store.IsRaftID(pos[0]) {
		return stateutil.CLIFail("usage: unfold <R-id> <issue>...")
	}
	raftID := pos[0]
	if err := stateutil.RaftingStart(ctx, e, "unfold"); err != nil {
		return err
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}

	foundRaft, err := tracker.Find(raftID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if foundRaft == nil {
		dead := "missing"
		for _, root := range tracker.Roots() {
			if guardutil.IsDir(filepath.Join(e.RepoRoot, filepath.FromSlash(stateutil.RetiredDir(root, raftID)))) {
				dead = "retired"
			}
		}
		gone := make([]string, 0, len(pos)-1)
		for _, arg := range pos[1:] {
			issue, gerr := tracker.Get(arg)
			if gerr != nil {
				return stateutil.EngineErr(gerr)
			}
			fm, ferr := tracker.ReadFront(issue.Doc)
			if ferr != nil {
				return stateutil.EngineErr(ferr)
			}
			if r, _ := fm.Get("raft"); r != raftID {
				return stateutil.CLIFailf("%s is not a member of %s", issue.ID, raftID)
			}
			if issue.State == store.StateDone {
				return stateutil.CLIFailf("%s is done: its raft: is history", issue.ID)
			}
			if issue.State == store.StateActive {
				return stateutil.CLIFailf("%s is in active/: use ./zn stop %s (it gives the issue back to the backlog)", issue.ID, issue.ID)
			}
			gone = append(gone, issue.ID)
		}
		for _, id := range gone {
			item, gerr := tracker.Get(id)
			if gerr != nil {
				return stateutil.EngineErr(gerr)
			}
			if serr := tracker.SetFront(item.Doc, "raft", ""); serr != nil {
				return stateutil.EngineErr(serr)
			}
			if _, stderr, code, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", item.Doc); aerr != nil || code != 0 {
				return stateutil.EngineErr(fmt.Errorf("git add %s: %s", item.Doc, strings.TrimSpace(stderr)))
			}
		}
		msg := fmt.Sprintf("tracker: unfold %s from %s (%s: no claim)", strings.Join(gone, " "), raftID, dead)
		if _, stderr, code, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "-m", msg); cerr != nil || code != 0 {
			return stateutil.EngineErr(fmt.Errorf("git commit: %s", strings.TrimSpace(stderr)))
		}
		fmt.Fprintf(e.Stdout, "unfolded %s from %s (%s: nothing to claim)\n", strings.Join(gone, ", "), raftID, dead)
		return nil
	}

	raft := foundRaft
	if raft.Kind != store.KindRaft || raft.State != store.StateBacklog {
		return stateutil.CLIFailf("%s is in %s: unfold takes a backlog raft", raftID, raft.Dir)
	}
	ids := make([]string, 0, len(pos)-1)
	for _, arg := range pos[1:] {
		issue, gerr := tracker.Get(arg)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		fm, ferr := tracker.ReadFront(issue.Doc)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		if r, _ := fm.Get("raft"); r != raftID {
			return stateutil.CLIFailf("%s is not a member of %s", issue.ID, raftID)
		}
		ids = append(ids, issue.ID)
	}

	mine := stateutil.RememberedClaim(e.RepoRoot, raftID)
	claim, err := stateutil.FreshStamp(ctx, e.RepoRoot, e.Environ, "preparing")
	if err != nil {
		return err
	}
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}
	resumed := false
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		resumed = false
		rp := stateutil.DocPath(snap.Paths, raftID)
		if rp == "" {
			return nil, fmt.Errorf("%s is not on origin/main", raftID)
		}
		rt, ok, rerr := snap.Read(rp)
		if rerr != nil || !ok {
			return nil, fmt.Errorf("%s is not on origin/main", raftID)
		}
		rf := cli.LenientFront(rt)
		st := cli.EffectiveStatus(rf, string(stateutil.StateOfPath(rp)))
		if st == "preparing" && mine != "" && rf["status"] == mine {
			resumed = true
			return nil, nil
		}
		if st != "prepared" {
			return nil, fmt.Errorf("%s is %s on origin/main: unfold takes a prepared raft (or one this checkout claimed)", raftID, st)
		}
		updated, werr := stateutil.WithFront(rt, "status", claim)
		if werr != nil {
			return nil, werr
		}
		return []publish.Change{{Path: rp, Content: updated}}, nil
	}
	_, perr := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: unfold from %s (claim)", raftID)
	}, publish.Options{
		Guard: stateutil.GuardOptions(nil),
		Env:   e.Environ,
	})
	if perr != nil {
		return stateutil.CLIFailf("unfold: %s", perr.Error())
	}
	if !resumed {
		if rerr := stateutil.RememberClaim(e.RepoRoot, e.Environ, raftID, claim); rerr != nil {
			return rerr
		}
		if merr := stateutil.MergeOrigin(ctx, e.RepoRoot, e.Environ); merr != nil {
			return merr
		}
	}

	raft, err = tracker.Get(raftID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	rfm, err := tracker.ReadFront(raft.Doc)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	issuesVal, _ := rfm.Get("issues")
	left := make([]string, 0)
	for _, id := range frontmatter.IDList(issuesVal) {
		if !slices.Contains(ids, id) {
			left = append(left, id)
		}
	}
	for _, id := range ids {
		item, gerr := tracker.Get(id)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		if serr := tracker.SetFront(item.Doc, "raft", ""); serr != nil {
			return stateutil.EngineErr(serr)
		}
		if _, stderr, code, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", item.Doc); aerr != nil || code != 0 {
			return stateutil.EngineErr(fmt.Errorf("git add %s: %s", item.Doc, strings.TrimSpace(stderr)))
		}
	}
	if serr := tracker.SetFront(raft.Doc, "issues", frontmatter.FormatIDList(left)); serr != nil {
		return stateutil.EngineErr(serr)
	}
	if rerr := stateutil.RecordGrouped(ctx, e.RepoRoot, e.Environ, tracker, raft.Doc, ids, true); rerr != nil {
		return rerr
	}
	if _, stderr, code, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", raft.Doc); aerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git add %s: %s", raft.Doc, strings.TrimSpace(stderr)))
	}
	if _, stderr, code, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "-m", fmt.Sprintf("tracker: unfold %s from %s", strings.Join(ids, " "), raftID)); cerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git commit: %s", strings.TrimSpace(stderr)))
	}
	fmt.Fprintf(e.Stdout, "unfolded %s from %s\n", strings.Join(ids, ", "), raftID)
	return nil
}
