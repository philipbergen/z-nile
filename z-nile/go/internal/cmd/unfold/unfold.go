// Package unfold implements the tracker CLI `unfold` command (removing members from a backlog or dead raft).
package unfold

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/statebus"
	"znile/internal/store"
)

// Run executes `zn unfold <R-id> <issue>...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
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
	// from the main checkout a raft that is not in the backlog on origin/main (retired, or gone) has no stage to
	// open: its members' raft: lines are cleared on origin/main itself, with no claim, as the worktree form commits
	// them (R0340 final-review-001 F2)
	if stateutil.InMain(ctx, e) {
		dead, err := deadOnOrigin(ctx, e, raftID)
		if err != nil {
			return err
		}
		if dead != "" {
			return unfoldDead(ctx, e, raftID, dead, pos[1:])
		}
	}
	// f0618: from the main checkout the command works on the raft's stage, never the checkout
	space, err := stateutil.OpenRaftSpace(ctx, e, "unfold", raftID, pos[1:]...)
	if err != nil {
		return err
	}
	defer space.Close()
	tracker := space.Tracker

	foundRaft, err := tracker.Find(raftID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if foundRaft == nil {
		dead := "missing"
		for _, root := range tracker.Roots() {
			if guardutil.IsDir(filepath.Join(space.Dir, filepath.FromSlash(stateutil.RetiredDir(root, raftID)))) {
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
				return stateutil.CLIFailf("%s is in active/: use zn stop %s (it gives the issue back to the backlog)", issue.ID, issue.ID)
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
			if aerr := space.Add(ctx, e, item.Doc); aerr != nil {
				return aerr
			}
		}
		msg := fmt.Sprintf("tracker: unfold %s from %s (%s: no claim)", strings.Join(gone, " "), raftID, dead)
		if cerr := space.Commit(ctx, e, msg); cerr != nil {
			return cerr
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
	if expanded, eerr := stateutil.ExpandBound(tracker, ids); eerr == nil {
		for _, eid := range expanded[len(ids):] {
			if it, gerr := tracker.Get(eid); gerr == nil {
				if fm, ferr := tracker.ReadFront(it.Doc); ferr == nil {
					if r, _ := fm.Get("raft"); r == raftID {
						ids = append(ids, eid)
					}
				}
			}
		}
	}

	mine := stateutil.RememberedClaim(e.RepoRoot, raftID)
	claim, err := stateutil.FreshStamp(ctx, e.RepoRoot, e.Environ, "preparing")
	if err != nil {
		return err
	}
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}
	listed, _, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	_, blobs, _, err := stateutil.OriginTreeWithBlobs(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	rp := stateutil.DocPath(listed, raftID)
	if rp == "" {
		return stateutil.CLIFailf("unfold: %s is not on origin/main", raftID)
	}
	rt, _, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rp)
	if gerr != nil || code != 0 {
		return stateutil.CLIFailf("unfold: %s is not on origin/main", raftID)
	}
	rf := cli.LenientFront(rt)
	resumed := false
	bus := stateutil.NewBus(e)
	_, berr := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		resumed = false
		st, curStamp, _ := stateutil.EffectiveStatusOverlayFor(rf, string(stateutil.StateOfPath(rp)), blobs[rp], cur, raftID)
		if st == "preparing" && mine != "" && curStamp == mine {
			resumed = true
			return cur, fmt.Sprintf("tracker: unfold from %s (claim)", raftID), nil
		}
		if st != "prepared" {
			return nil, "", fmt.Errorf("%s is %s on origin/main: unfold takes a prepared raft (or one this checkout claimed)", raftID, st)
		}
		next := make(map[string]statebus.StatusRecord, len(cur)+1)
		for k, v := range cur {
			next[k] = v
		}
		next[raftID] = statebus.StatusRecord{
			Version:     1,
			ID:          raftID,
			State:       "preparing",
			Stamp:       claim,
			BaseDocBlob: blobs[rp],
			UpdatedAt:   float64(time.Now().UnixMilli()) / 1000.0,
			Actor:       "unfold",
			Via:         "unfold",
			Unblocked:   cur[raftID].Unblocked,
		}
		return next, fmt.Sprintf("tracker: unfold from %s (claim)", raftID), nil
	})
	if berr != nil {
		return stateutil.CLIFailf("unfold: %s", berr.Error())
	}
	if !resumed {
		if rerr := stateutil.RememberClaim(e.RepoRoot, e.Environ, raftID, claim); rerr != nil {
			return rerr
		}
		stateutil.LivePoke(ctx, e, fmt.Sprintf("tracker: %s preparing", raftID), "")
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
		if aerr := space.Add(ctx, e, item.Doc); aerr != nil {
			return aerr
		}
	}
	if serr := tracker.SetFront(raft.Doc, "issues", frontmatter.FormatIDList(left)); serr != nil {
		return stateutil.EngineErr(serr)
	}
	if rerr := stateutil.RecordGrouped(ctx, e.RepoRoot, e.Environ, tracker, raft.Doc, ids, true); rerr != nil {
		return rerr
	}
	if aerr := space.Add(ctx, e, raft.Doc); aerr != nil {
		return aerr
	}
	if cerr := space.Commit(ctx, e, fmt.Sprintf("tracker: unfold %s from %s", strings.Join(ids, " "), raftID)); cerr != nil {
		return cerr
	}
	fmt.Fprintf(e.Stdout, "unfolded %s from %s\n", strings.Join(ids, ", "), raftID)
	return nil
}

// deadOnOrigin says why raft id has no backlog folder on origin/main: "retired", "missing", or "" when it has one (or
// lies in active/ or done/, which the stage refuses as before).
func deadOnOrigin(ctx context.Context, e guardutil.Env, id string) (string, error) {
	paths, _, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return "", err
	}
	switch p := stateutil.DocPath(paths, id); {
	case p == "":
		return "missing", nil
	case strings.Contains(p, "/rafts/retired/"):
		return "retired", nil
	}
	return "", nil
}

// unfoldDead clears the raft: line of each issue named from raft id, which is dead on origin/main, in one commit
// published to origin/main, and brings a clean main checkout up to it. Each issue must name the raft and lie in the
// backlog, as the worktree form requires.
func unfoldDead(ctx context.Context, e guardutil.Env, id, dead string, ids []string) error {
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		changes := make([]publish.Change, 0, len(ids))
		for _, issue := range ids {
			p := stateutil.DocPath(snap.Paths, issue)
			if p == "" {
				return nil, fmt.Errorf("%s is not on origin/main", issue)
			}
			text, ok, err := snap.Read(p)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("%s is not on origin/main", issue)
			}
			doc, err := frontmatter.Parse(text)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p, err)
			}
			if r, _ := doc.Get("raft"); r != id {
				return nil, fmt.Errorf("%s is not a member of %s", issue, id)
			}
			switch stateutil.StateOfPath(p) {
			case store.StateDone:
				return nil, fmt.Errorf("%s is done: its raft: is history", issue)
			case store.StateActive:
				return nil, fmt.Errorf("%s is in active/: use zn stop %s (it gives the issue back to the backlog)", issue, issue)
			}
			if err := doc.Set("raft", ""); err != nil {
				return nil, fmt.Errorf("%s: %w", p, err)
			}
			changes = append(changes, publish.Change{Path: p, Content: string(doc.Bytes())})
		}
		return changes, nil
	}
	res, err := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: unfold %s from %s (%s: no claim)", strings.Join(ids, " "), id, dead)
	}, publish.Options{Guard: deadGuard(id), Env: e.Environ})
	if err != nil {
		return stateutil.CLIFailf("unfold: %s", err.Error())
	}
	_, _ = stateutil.PullMain(ctx, e)
	fmt.Fprintf(e.Stdout, "unfolded %s from %s on origin/main (%s): %s: nothing to claim\n", strings.Join(ids, ", "), id, res.SHA, dead)
	return nil
}

// deadGuard is the publish guard of an unfold from dead raft id: an existing document may change only by its raft: line
// going from id to empty, and every other edit meets the usual rules.
func deadGuard(id string) publish.GuardOptions {
	opts := stateutil.GuardOptions(nil)
	opts.ValidateDocEdit = func(_ string, _ string, existing, content string) (bool, error) {
		return true, ClearsRaft(id, existing, content)
	}
	return opts
}

// ClearsRaft refuses an edit of an existing document that does more than clear its raft: line from raft id.
func ClearsRaft(id, existing, content string) error {
	was, err := frontmatter.Parse(existing)
	if err != nil {
		return errors.New("the document has no valid frontmatter")
	}
	if r, _ := was.Get("raft"); r != id {
		return fmt.Errorf("an unfold from %s publishes only a member of %s", id, id)
	}
	if err := was.Set("raft", ""); err != nil {
		return err
	}
	if string(was.Bytes()) != content {
		return fmt.Errorf("an unfold from %s changes only the raft: line, to empty", id)
	}
	return nil
}
