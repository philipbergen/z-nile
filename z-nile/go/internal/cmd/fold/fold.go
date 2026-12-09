// Package fold implements the tracker CLI `fold` command (folding prepared issues into a backlog raft).
package fold

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/publish"
	"znile/internal/store"
)

// Run executes `zn fold <R-id> <issue>...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, nil)
	if err := run(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "fold", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) < 2 || !store.IsRaftID(pos[0]) {
		return stateutil.CLIFail("usage: fold <R-id> <issue>...")
	}
	raftID := pos[0]
	actor, via, err := stateutil.Who(ctx, e.RepoRoot, e.Environ, opts)
	if err != nil {
		return err
	}
	if err := stateutil.RaftingStart(ctx, e, "fold"); err != nil {
		return err
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raft, err := tracker.Get(raftID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if raft.Kind != store.KindRaft || raft.State != store.StateBacklog {
		return stateutil.CLIFailf("%s is in %s: fold takes a backlog raft", raftID, raft.Dir)
	}
	ids := pos[1:]
	members, err := tracker.Members(raftID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	solo := ""
	for _, m := range members {
		fm, ferr := tracker.ReadFront(m.Doc)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		if s, _ := fm.Get("solo"); s == "true" {
			solo = m.ID
		}
	}
	for _, id := range ids {
		issue, gerr := tracker.Get(id)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		if cerr := stateutil.CheckRecord(e.RepoRoot, issue.Dir); cerr != nil {
			return cerr
		}
		fm, ferr := tracker.ReadFront(issue.Doc)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		if owner, _ := fm.Get("raft"); owner != "" {
			return stateutil.CLIFailf("%s already belongs to %s", id, owner)
		}
		if uerr := stateutil.RefuseUnraftable(e.RepoRoot, tracker, *issue, *raft); uerr != nil {
			return uerr
		}
		if s, _ := fm.Get("solo"); s == "true" && len(members)+len(ids) > 1 {
			solo = id
		}
	}
	if solo != "" {
		return stateutil.CLIFailf("%s is solo: true (a recorded user decision): it is rafted alone", solo)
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
		} else if st != "prepared" {
			return nil, fmt.Errorf("%s is %s on origin/main: fold takes a prepared raft (or one this checkout claimed)", raftID, st)
		}
		for _, id := range ids {
			p := stateutil.DocPath(snap.Paths, id)
			if p == "" {
				return nil, fmt.Errorf("%s is not on origin/main", id)
			}
			text, exists, trerr := snap.Read(p)
			if trerr != nil || !exists {
				return nil, fmt.Errorf("%s is not on origin/main", id)
			}
			if owner := cli.LenientFront(text)["raft"]; owner != "" {
				return nil, fmt.Errorf("%s already belongs to %s on origin/main", id, owner)
			}
		}
		if resumed {
			return nil, nil
		}
		updated, werr := stateutil.WithFront(rt, "status", claim)
		if werr != nil {
			return nil, werr
		}
		return []publish.Change{{Path: rp, Content: updated}}, nil
	}
	_, perr := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: fold into %s (claim)", raftID)
	}, publish.Options{
		Guard: stateutil.GuardOptions(nil),
		Env:   e.Environ,
	})
	if perr != nil {
		return stateutil.CLIFailf("fold: %s", perr.Error())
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
	list := frontmatter.IDList(issuesVal)
	for _, id := range ids {
		item, gerr := tracker.Get(id)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		if serr := tracker.SetFront(item.Doc, "raft", raftID); serr != nil {
			return stateutil.EngineErr(serr)
		}
		if _, stderr, code, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", item.Doc); aerr != nil || code != 0 {
			return stateutil.EngineErr(fmt.Errorf("git add %s: %s", item.Doc, strings.TrimSpace(stderr)))
		}
		if aerr := stateutil.AppendAndStage(ctx, e.RepoRoot, e.Environ, item.Dir, id, "rafted", actor, stateutil.RaftDetail(raftID, via)); aerr != nil {
			return aerr
		}
		if !slices.Contains(list, id) {
			list = append(list, id)
		}
	}
	if serr := tracker.SetFront(raft.Doc, "issues", frontmatter.FormatIDList(list)); serr != nil {
		return stateutil.EngineErr(serr)
	}
	foldLines := make([]string, 0, len(list))
	for _, id := range list {
		item, gerr := tracker.Get(id)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		fm, ferr := tracker.ReadFront(item.Doc)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		trib, _ := fm.Get("tributary")
		foldLines = append(foldLines, trib)
	}
	if serr := tracker.SetFront(raft.Doc, "tributary", stateutil.TributaryCommon(foldLines)); serr != nil {
		return stateutil.EngineErr(serr)
	}
	if rerr := stateutil.RecordGrouped(ctx, e.RepoRoot, e.Environ, tracker, raft.Doc, ids, false); rerr != nil {
		return rerr
	}
	if _, stderr, code, aerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "add", raft.Doc); aerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git add %s: %s", raft.Doc, strings.TrimSpace(stderr)))
	}
	if _, stderr, code, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "-m", fmt.Sprintf("tracker: fold %s into %s", strings.Join(ids, " "), raftID)); cerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git commit: %s", strings.TrimSpace(stderr)))
	}
	fmt.Fprintf(e.Stdout, "folded %s into %s\n", strings.Join(ids, ", "), raftID)
	return nil
}
