// Package recombine implements the tracker CLI `recombine` command (moving members between backlog rafts and retiring empty rafts).
package recombine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/statebus"
	"znile/internal/store"
)

// Run executes `zn recombine <keeper> <other> [<issue>...]` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, nil)
	if err := run(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "recombine", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) < 2 || !store.IsRaftID(pos[0]) || !store.IsRaftID(pos[1]) {
		return stateutil.CLIFail("usage: recombine <keeper R-id> <other R-id> [<issue>...]")
	}
	keeperID, otherID := pos[0], pos[1]
	actor, via, err := stateutil.Who(ctx, e.RepoRoot, e.Environ, opts)
	if err != nil {
		return err
	}
	if keeperID == otherID {
		return stateutil.CLIFail("recombine needs two different rafts")
	}
	// f0618: from the main checkout the command works on the raft's stage, never the checkout
	space, err := stateutil.OpenRaftSpace(ctx, e, "recombine", keeperID, append([]string{otherID}, pos[2:]...)...)
	if err != nil {
		return err
	}
	defer space.Close()
	tracker := space.Tracker
	keeper, err := tracker.Get(keeperID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	other, err := tracker.Get(otherID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	for _, r := range []*store.Item{keeper, other} {
		if r.Kind != store.KindRaft || r.State != store.StateBacklog {
			return stateutil.CLIFailf("%s is in %s: recombine takes backlog rafts only", r.ID, r.Dir)
		}
		raw, rerr := os.ReadFile(filepath.Join(space.Dir, filepath.FromSlash(r.Doc)))
		if rerr != nil {
			return stateutil.EngineErr(rerr)
		}
		st := cli.EffectiveStatus(cli.LenientFront(string(raw)), string(r.State))
		if st != "prepared" && st != "new" {
			return stateutil.CLIFailf("%s is %s: recombine takes a prepared or new raft, never one being prepared, active or done", r.ID, st)
		}
	}
	if keeper.Root != other.Root {
		return stateutil.CLIFailf("rafts never cross projects: %s is in %s, %s in %s", keeperID, keeper.Root, otherID, other.Root)
	}
	keeperType, err := tracker.TypeOf(*keeper)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	otherType, err := tracker.TypeOf(*other)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	otherMembers, err := tracker.Members(otherID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	boundAcross := false
	if km, kerr := tracker.Members(keeperID); kerr == nil {
		kSet := make(map[string]bool, len(km))
		for _, m := range km {
			kSet[m.ID] = true
		}
		oSet := make(map[string]bool, len(otherMembers))
		for _, m := range otherMembers {
			oSet[m.ID] = true
		}
		for _, m := range otherMembers {
			if fm, ferr := tracker.ReadFront(m.Doc); ferr == nil {
				if w, _ := fm.Get("with"); w != "" && kSet[w] {
					boundAcross = true
					break
				}
			}
		}
		if !boundAcross {
			for _, m := range km {
				if fm, ferr := tracker.ReadFront(m.Doc); ferr == nil {
					if w, _ := fm.Get("with"); w != "" && oSet[w] {
						boundAcross = true
						break
					}
				}
			}
		}
	}
	if !boundAcross && !store.CanRaftContain(keeperType, otherType) {
		if keeperType == "chore" {
			return stateutil.CLIFailf("%s is a %s raft; a chore raft cannot contain it", otherID, otherType)
		}
		return stateutil.CLIFailf("%s is a %s raft; a %s raft cannot contain it (only supporting chores may join a %s raft)", otherID, otherType, keeperType, keeperType)
	}
	inOther := make(map[string]bool, len(otherMembers))
	otherIDs := make([]string, 0, len(otherMembers))
	for _, m := range otherMembers {
		inOther[m.ID] = true
		otherIDs = append(otherIDs, m.ID)
	}
	moving := make([]string, 0)
	if len(pos) > 2 {
		for _, arg := range pos[2:] {
			if !inOther[arg] {
				return stateutil.CLIFailf("%s is not a member of %s", arg, otherID)
			}
			if slices.Contains(moving, arg) {
				return stateutil.CLIFailf("%s is named twice: name each member once", arg)
			}
			moving = append(moving, arg)
		}
		if expanded, eerr := stateutil.ExpandBound(tracker, moving); eerr == nil {
			for _, eid := range expanded[len(moving):] {
				if inOther[eid] {
					moving = append(moving, eid)
				}
			}
		}
	} else {
		moving = append(moving, otherIDs...)
	}

	keeperMembers, err := tracker.Members(keeperID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	all := make([]store.Item, 0, len(keeperMembers)+len(moving))
	all = append(all, keeperMembers...)
	for _, id := range moving {
		item, gerr := tracker.Get(id)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		all = append(all, *item)
	}
	for _, m := range all {
		if cerr := stateutil.CheckRecord(space.Dir, m.Dir); cerr != nil {
			return cerr
		}
		if uerr := stateutil.RefuseUnraftable(space.Dir, tracker, m, *keeper); uerr != nil {
			return uerr
		}
		if rerr := stateutil.PreparedReadRefusal(ctx, e.RepoRoot, e.Environ, m.ID, m.Dir); rerr != nil {
			return rerr
		}
		fm, ferr := tracker.ReadFront(m.Doc)
		if ferr != nil {
			return stateutil.EngineErr(ferr)
		}
		if s, _ := fm.Get("solo"); s == "true" && len(all) > 1 {
			return stateutil.CLIFailf("%s is solo: true (a recorded user decision): it is rafted alone", m.ID)
		}
	}

	retire := true
	for _, id := range otherIDs {
		if !slices.Contains(moving, id) {
			retire = false
			break
		}
	}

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
	raftDocs := make(map[string]map[string]string, 2)
	raftPaths := make(map[string]string, 2)
	for _, rid := range []string{keeperID, otherID} {
		rp := stateutil.DocPath(listed, rid)
		if rp == "" {
			return stateutil.CLIFailf("recombine: %s is not on origin/main", rid)
		}
		rt, _, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rp)
		if gerr != nil || code != 0 {
			return stateutil.CLIFailf("recombine: %s is not on origin/main", rid)
		}
		raftDocs[rid] = cli.LenientFront(rt)
		raftPaths[rid] = rp
	}
	for _, id := range moving {
		p := stateutil.DocPath(listed, id)
		if p == "" {
			return stateutil.CLIFailf("recombine: %s is not on origin/main", id)
		}
		text, _, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
		if gerr != nil || code != 0 {
			return stateutil.CLIFailf("recombine: %s is not on origin/main", id)
		}
		fm := cli.LenientFront(text)
		owner, hasOwner := fm["raft"]
		if owner != otherID {
			label := owner
			if !hasOwner {
				label = "no raft"
			}
			return stateutil.CLIFailf("recombine: %s belongs to %s on origin/main, not %s", id, label, otherID)
		}
	}
	bus := stateutil.NewBus(e)
	_, berr := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		next := make(map[string]statebus.StatusRecord, len(cur)+2)
		for k, v := range cur {
			next[k] = v
		}
		nowSec := float64(time.Now().UnixMilli()) / 1000.0
		for _, rid := range []string{keeperID, otherID} {
			rp := raftPaths[rid]
			where := stateutil.StateOfPath(rp)
			st, _, _ := stateutil.EffectiveStatusOverlayFor(raftDocs[rid], string(where), blobs[rp], cur, rid)
			if where != store.StateBacklog || (st != "prepared" && st != "new") {
				return nil, "", fmt.Errorf("%s is %s on origin/main: recombine takes a prepared or new backlog raft", rid, st)
			}
			next[rid] = statebus.StatusRecord{
				Version:     1,
				ID:          rid,
				State:       "preparing",
				Stamp:       claim,
				BaseDocBlob: blobs[rp],
				UpdatedAt:   nowSec,
				Actor:       actor,
				Via:         "recombine",
				Unblocked:   cur[rid].Unblocked,
			}
		}
		return next, fmt.Sprintf("tracker: recombine %s into %s (claim)", otherID, keeperID), nil
	})
	if berr != nil {
		return stateutil.CLIFailf("recombine: %s", berr.Error())
	}
	if rerr := stateutil.RememberClaim(e.RepoRoot, e.Environ, keeperID, claim); rerr != nil {
		return rerr
	}
	if rerr := stateutil.RememberClaim(e.RepoRoot, e.Environ, otherID, claim); rerr != nil {
		return rerr
	}
	stateutil.LivePoke(ctx, e, fmt.Sprintf("tracker: %s preparing", keeperID), "")

	keeper, err = tracker.Get(keeperID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	other, err = tracker.Get(otherID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	kfm, err := tracker.ReadFront(keeper.Doc)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	kIssues, _ := kfm.Get("issues")
	list := frontmatter.IDList(kIssues)
	for _, id := range moving {
		item, gerr := tracker.Get(id)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		if serr := tracker.SetFront(item.Doc, "raft", keeperID); serr != nil {
			return stateutil.EngineErr(serr)
		}
		if aerr := space.Add(ctx, e, item.Doc); aerr != nil {
			return aerr
		}
		if aerr := space.Record(ctx, e, item.Dir, id, "rafted", actor, stateutil.RaftDetail(keeperID, via)); aerr != nil {
			return aerr
		}
		if !slices.Contains(list, id) {
			list = append(list, id)
		}
	}
	if serr := tracker.SetFront(keeper.Doc, "issues", frontmatter.FormatIDList(list)); serr != nil {
		return stateutil.EngineErr(serr)
	}
	if rerr := stateutil.RecordGrouped(ctx, e.RepoRoot, e.Environ, tracker, keeper.Doc, moving, false); rerr != nil {
		return rerr
	}
	if aerr := space.Add(ctx, e, keeper.Doc); aerr != nil {
		return aerr
	}

	var keptInOther []string
	if retire {
		dest := stateutil.RetiredDir(other.Root, otherID)
		if serr := tracker.SetFront(other.Doc, "retired", keeperID); serr != nil {
			return stateutil.EngineErr(serr)
		}
		if aerr := space.Add(ctx, e, other.Doc); aerr != nil {
			return aerr
		}
		if merr := space.Move(ctx, e, other.Dir, dest); merr != nil {
			return merr
		}
	} else {
		ofm, oerr := tracker.ReadFront(other.Doc)
		if oerr != nil {
			return stateutil.EngineErr(oerr)
		}
		oIssues, _ := ofm.Get("issues")
		keptInOther = make([]string, 0)
		for _, id := range frontmatter.IDList(oIssues) {
			if !slices.Contains(moving, id) {
				keptInOther = append(keptInOther, id)
			}
		}
		if serr := tracker.SetFront(other.Doc, "issues", frontmatter.FormatIDList(keptInOther)); serr != nil {
			return stateutil.EngineErr(serr)
		}
		if rerr := stateutil.RecordGrouped(ctx, e.RepoRoot, e.Environ, tracker, other.Doc, moving, true); rerr != nil {
			return rerr
		}
		if aerr := space.Add(ctx, e, other.Doc); aerr != nil {
			return aerr
		}
	}

	commitList := "no members"
	printList := "no members"
	if len(moving) > 0 {
		commitList = strings.Join(moving, " ")
		printList = strings.Join(moving, ", ")
	}
	if cerr := space.Commit(ctx, e, fmt.Sprintf("tracker: recombine %s into %s (%s)", otherID, keeperID, commitList)); cerr != nil {
		return cerr
	}
	fmt.Fprintf(e.Stdout, "recombined %s into %s: %s\n", otherID, keeperID, printList)
	if retire {
		fmt.Fprintf(e.Stdout, "retired %s: its folder moves to %s in this branch\n", otherID, stateutil.RetiredDir(other.Root, otherID))
	} else {
		fmt.Fprintf(e.Stdout, "%s keeps %s\n", otherID, strings.Join(keptInOther, ", "))
	}
	return nil
}
