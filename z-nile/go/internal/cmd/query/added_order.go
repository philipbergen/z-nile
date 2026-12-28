package query

import (
	"context"
	"os"
	"path/filepath"
	"sort"

	"znile/internal/added"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// OrderedRaftMembers returns raft's members ordered with added issues placed by before:/last, plus each member's added.Fact.
// For active rafts when origin/main (or main) exists, it reads issues:, waits:, before:, and approval.md from that ref
// so a clean layer worktree sees added issues published via --raft --wait.
func OrderedRaftMembers(ctx context.Context, dir string, env []string, tracker *store.Tracker, raft store.Item) ([]store.Item, []added.Fact, error) {
	ref := ""
	if raft.State == store.StateActive {
		ref = guardutil.MainRef(ctx, dir, env)
	}
	reader := gitx.ReaderFor(ctx, gitx.ReaderOptions{Dir: dir, Env: env})
	readAt := func(rel string) (string, bool) {
		if ref != "" {
			if obj, ok, err := reader.Read(ref + ":" + rel); err == nil && ok {
				return string(obj.Data), true
			}
		}
		if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
			return string(b), true
		}
		return "", false
	}
	existsAt := func(rel string) bool {
		if ref != "" {
			if _, _, _, ok, err := reader.Info(ref + ":" + rel); err == nil && ok {
				return true
			}
			return false
		}
		return isFile(filepath.Join(dir, filepath.FromSlash(rel)))
	}

	raftDoc, haveRaftDoc := readAt(raft.Doc)
	raftFM := cli.LenientFront(raftDoc)
	originIssues := make(map[string]bool)
	for _, id := range frontmatter.IDList(raftFM["issues"]) {
		originIssues[id] = true
	}
	diskMembers, err := tracker.Members(raft.ID)
	if err != nil {
		return nil, nil, engineErr(err)
	}
	byID := make(map[string]store.Item, len(diskMembers))
	idSet := make(map[string]bool, len(diskMembers))
	for _, m := range diskMembers {
		byID[m.ID] = m
		idSet[m.ID] = true
	}
	for id := range originIssues {
		if !idSet[id] {
			idSet[id] = true
		}
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	facts := make([]added.Fact, 0, len(ids))
	baseSpecs := make([]OrderMember, 0, len(ids))

	for _, id := range ids {
		item, haveItem := byID[id]
		doc := ""
		haveDoc := false
		fromRef := false
		docDir := item.Dir
		if ref != "" {
			for _, st := range []store.State{store.StateDone, store.StateActive, store.StateBacklog} {
				root := raft.Root
				if haveItem {
					root = item.Root
				}
				candDir := store.DirFor(store.KindIssue, st, id, root)
				candDoc := candDir + "/" + id + ".md"
				if obj, ok, rerr := reader.Read(ref + ":" + candDoc); rerr == nil && ok {
					if !haveItem {
						item = store.Item{ID: id, Kind: store.KindIssue, State: st, Dir: candDir, Doc: candDoc, Root: root}
						byID[id] = item
						haveItem = true
					}
					doc = string(obj.Data)
					haveDoc = true
					fromRef = true
					docDir = candDir
					break
				}
			}
		}
		if !haveDoc && haveItem {
			if b, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); rerr == nil {
				doc = string(b)
				haveDoc = true
				docDir = item.Dir
			}
		}
		if !haveItem {
			continue
		}
		fm := cli.LenientFront(doc)
		// A waiting added issue is always published to origin/main; if it is absent from origin/main
		// and from origin/main's issues: list, it was rejected after this worktree branched — skip it
		// while preserving branch-only must-fix emergent issues (which carry no waits: key).
		if ref != "" && haveRaftDoc && !fromRef && !originIssues[id] && fm["waits"] != "" {
			delete(byID, id)
			continue
		}
		landed := item.State == store.StateDone
		if !landed && ref != "" {
			landed = guardutil.Landed(ctx, dir, env, tracker, id)
		}
		waits := fm["waits"]
		approved := false
		if waits != "" {
			approved = existsAt(docDir + "/" + ApprovalFile)
		}
		facts = append(facts, added.Fact{
			ID:       id,
			Landed:   landed,
			Waits:    waits,
			Before:   fm["before"],
			Approved: approved,
		})
		if waits == "" {
			baseSpecs = append(baseSpecs, OrderMember{
				ID:        id,
				DependsOn: frontmatter.IDList(fm["depends_on"]),
			})
		}
	}

	for _, f := range facts {
		if prob := added.Problem(f, facts); prob != "" {
			return nil, nil, cliFail(prob)
		}
	}

	baseIDs, err := OrderMembers(raft.ID, trackerfmt.OrderSection(raftDoc), baseSpecs)
	if err != nil {
		return nil, nil, cliFail(err.Error())
	}
	orderedIDs := added.Place(baseIDs, facts)
	out := make([]store.Item, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		if m, ok := byID[id]; ok {
			out = append(out, m)
		}
	}
	return out, facts, nil
}
