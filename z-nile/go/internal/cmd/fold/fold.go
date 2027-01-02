// Package fold implements the tracker CLI `fold` command (folding prepared issues into a backlog raft).
package fold

import (
	"context"
	"fmt"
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

// Run executes `zn fold <R-id> <issue>...` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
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
	// f0618: from the main checkout the command works on the raft's stage, never the checkout
	space, err := stateutil.OpenRaftSpace(ctx, e, "fold", raftID, pos[1:]...)
	if err != nil {
		return err
	}
	defer space.Close()
	tracker := space.Tracker
	raft, err := tracker.Get(raftID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if raft.Kind != store.KindRaft || raft.State != store.StateBacklog {
		return stateutil.CLIFailf("%s is in %s: fold takes a backlog raft", raftID, raft.Dir)
	}
	ids, err := stateutil.ExpandBound(tracker, pos[1:])
	if err != nil {
		return stateutil.EngineErr(err)
	}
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
		if cerr := stateutil.CheckRecord(space.Dir, issue.Dir); cerr != nil {
			return cerr
		}
		fm, ferr := tracker.ReadFront(issue.Doc)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		if owner, _ := fm.Get("raft"); owner != "" {
			return stateutil.CLIFailf("%s already belongs to %s", id, owner)
		}
		if uerr := stateutil.RefuseUnraftable(space.Dir, tracker, *issue, *raft); uerr != nil {
			return uerr
		}
		if rerr := stateutil.PreparedReadRefusal(ctx, e.RepoRoot, e.Environ, id, issue.Dir); rerr != nil {
			return rerr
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
		return stateutil.CLIFailf("fold: %s is not on origin/main", raftID)
	}
	rt, _, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rp)
	if gerr != nil || code != 0 {
		return stateutil.CLIFailf("fold: %s is not on origin/main", raftID)
	}
	rf := cli.LenientFront(rt)
	// Refuse issues listed in any blocked raft on origin/main.
	blockedMembers := make(map[string]string)
	for _, p := range listed {
		rid, rel, _, ok := publish.ItemPath(p)
		if !ok || !store.IsRaftID(rid) || rel != rid+".md" {
			continue
		}
		if rtxt, _, rcode, rgerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p); rgerr == nil && rcode == 0 {
			rfm := cli.LenientFront(rtxt)
			if base, ok := cli.ParseStatus(rfm["status"]); ok && base == "blocked" {
				for _, mid := range frontmatter.IDList(rfm["issues"]) {
					blockedMembers[mid] = rid
				}
			}
		}
	}
	for _, id := range ids {
		if br := blockedMembers[id]; br != "" {
			return stateutil.CLIFailf("fold: %s is listed in blocked raft %s on origin/main", id, br)
		}
		p := stateutil.DocPath(listed, id)
		if p == "" {
			return stateutil.CLIFailf("fold: %s is not on origin/main", id)
		}
		text, _, tcode, tgerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
		if tgerr != nil || tcode != 0 {
			return stateutil.CLIFailf("fold: %s is not on origin/main", id)
		}
		if owner := cli.LenientFront(text)["raft"]; owner != "" {
			return stateutil.CLIFailf("fold: %s already belongs to %s on origin/main", id, owner)
		}
	}
	resumed := false
	bus := stateutil.NewBus(e)
	_, berr := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		resumed = false
		st, curStamp, _ := stateutil.EffectiveStatusOverlayFor(rf, string(stateutil.StateOfPath(rp)), blobs[rp], cur, raftID)
		if st == "preparing" && mine != "" && curStamp == mine {
			resumed = true
			return cur, fmt.Sprintf("tracker: fold into %s (claim)", raftID), nil
		}
		if st != "prepared" {
			return nil, "", fmt.Errorf("%s is %s on origin/main: fold takes a prepared raft (or one this checkout claimed)", raftID, st)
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
			Actor:       actor,
			Via:         "fold",
			Unblocked:   cur[raftID].Unblocked,
		}
		return next, fmt.Sprintf("tracker: fold into %s (claim)", raftID), nil
	})
	if berr != nil {
		return stateutil.CLIFailf("fold: %s", berr.Error())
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
	list := frontmatter.IDList(issuesVal)
	for _, id := range ids {
		item, gerr := tracker.Get(id)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		if serr := tracker.SetFront(item.Doc, "raft", raftID); serr != nil {
			return stateutil.EngineErr(serr)
		}
		if aerr := space.Add(ctx, e, item.Doc); aerr != nil {
			return aerr
		}
		if aerr := space.Record(ctx, e, item.Dir, id, "rafted", actor, stateutil.RaftDetail(raftID, via)); aerr != nil {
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
	if aerr := space.Add(ctx, e, raft.Doc); aerr != nil {
		return aerr
	}
	if cerr := space.Commit(ctx, e, fmt.Sprintf("tracker: fold %s into %s", strings.Join(ids, " "), raftID)); cerr != nil {
		return cerr
	}
	fmt.Fprintf(e.Stdout, "folded %s into %s\n", strings.Join(ids, ", "), raftID)
	return nil
}
