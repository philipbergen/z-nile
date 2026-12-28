package stateutil

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/optstack"
	"znile/internal/projects"
	"znile/internal/statebus"
	"znile/internal/store"
)

// StackActor returns the actor label recorded in stack-hold records.
func StackActor(ctx context.Context, e guardutil.Env) string {
	if a := strings.TrimSpace(cli.EnvLookup(e.Environ, "ZN_ACTOR")); a != "" {
		return a
	}
	if out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "config", "user.name"); err == nil && code == 0 {
		if name := strings.TrimSpace(out); name != "" {
			return "human:" + name
		}
	}
	return "human:local"
}

func stackGraphRef(ctx context.Context, e guardutil.Env, fetch bool) string {
	if fetch && Publishing(ctx, e.RepoRoot, e.Environ, nil) {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin", "main")
	}
	if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main"); ok {
		return "origin/main"
	}
	if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "main"); ok {
		return "main"
	}
	return ""
}

func raftAllLayersFinished(ctx context.Context, e guardutil.Env, tracker *store.Tracker, raftID string, memberCount int) bool {
	if memberCount == 0 {
		return false
	}
	layers := guardutil.OrderedLayers(ctx, e.RepoRoot, e.Environ, tracker, raftID, guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raftID))
	if len(layers) < memberCount {
		return false
	}
	firstTip, ok := guardutil.LocalOrOriginTip(ctx, e.RepoRoot, e.Environ, layers[0])
	if !ok || firstTip == "" {
		return false
	}
	base, _, err := guardutil.LayerOneBase(ctx, e.RepoRoot, e.Environ, tracker, raftID, firstTip, "")
	if err != nil || base == "" {
		return false
	}
	for _, layer := range layers {
		if !guardutil.LayerFinished(ctx, e.RepoRoot, e.Environ, tracker, layer, base) {
			return false
		}
		tip, tok := guardutil.LocalOrOriginTip(ctx, e.RepoRoot, e.Environ, layer)
		if !tok || tip == "" {
			return false
		}
		base = tip
	}
	return true
}

// ReadStackGraphWithOpts reads all rafts (active, backlog, and done) and open-rework state from origin/main (or main).
// When includeFinished is false, LayerOneBase/LayerFinished checks are skipped (leaving Node.AllFinished false).
func ReadStackGraphWithOpts(ctx context.Context, env guardutil.Env, tracker *store.Tracker, fetchMain, includeFinished bool) ([]optstack.Node, error) {
	e := env.Normalized()
	ref := stackGraphRef(ctx, e, fetchMain)
	if ref == "" {
		return nil, nil
	}
	reg, err := projects.AtEnv(ctx, e.RepoRoot, e.Environ, ref)
	if err != nil {
		if tracker == nil {
			return nil, err
		}
	}
	roots := []string{}
	if err == nil {
		roots = reg.AllRoots()
	} else if tracker != nil {
		roots = tracker.Roots()
	}
	lsArgs := make([]string, 0, len(roots)+5)
	lsArgs = append(lsArgs, "ls-tree", "-r", "--name-only", ref)
	if len(roots) > 0 {
		lsArgs = append(lsArgs, "--")
		for _, r := range roots {
			lsArgs = append(lsArgs, r+"/")
		}
	}
	lsOut, _, lsCode, lsErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, lsArgs...)
	if lsErr != nil || lsCode != 0 {
		return nil, fmt.Errorf("read stack graph: ls-tree %s failed", ref)
	}
	paths := make([]string, 0)
	pathSet := map[string]bool{}
	for _, line := range strings.Split(lsOut, "\n") {
		p := strings.TrimSpace(line)
		if p != "" {
			paths = append(paths, p)
			pathSet[p] = true
		}
	}
	type itemLoc struct {
		id    string
		root  string
		dir   string
		doc   string
		where store.State
		kind  store.Kind
	}
	raftLocs := []itemLoc{}
	issueLocs := map[string]itemLoc{}
	wantDocs := []string{}
	for _, r := range roots {
		for _, p := range paths {
			if !strings.HasPrefix(p, r+"/") {
				continue
			}
			rest := p[len(r)+1:]
			var kind store.Kind
			var tail string
			switch {
			case strings.HasPrefix(rest, "rafts/"):
				kind = store.KindRaft
				tail = strings.TrimPrefix(rest, "rafts/")
			case strings.HasPrefix(rest, "issues/"):
				kind = store.KindIssue
				tail = strings.TrimPrefix(rest, "issues/")
			default:
				continue
			}
			parts := strings.Split(tail, "/")
			var st store.State
			var id, rel string
			if len(parts) == 2 {
				st, id, rel = store.StateBacklog, parts[0], parts[1]
			} else if len(parts) == 3 && (parts[0] == "active" || parts[0] == "done") {
				st, id, rel = store.State(parts[0]), parts[1], parts[2]
			} else {
				continue
			}
			if kind == store.KindRaft && !store.IsRaftID(id) {
				continue
			}
			if kind == store.KindIssue && !store.IsIssueID(id) {
				continue
			}
			if rel != id+".md" {
				continue
			}
			dir := p[:len(p)-len(rel)-1]
			loc := itemLoc{id: id, root: r, dir: dir, doc: p, where: st, kind: kind}
			if kind == store.KindRaft {
				raftLocs = append(raftLocs, loc)
				if st != store.StateDone {
					wantDocs = append(wantDocs, p)
				}
			} else {
				issueLocs[id] = loc
				if st != store.StateDone && pathSet[dir+"/"+ReworkFile] {
					wantDocs = append(wantDocs, p, dir+"/"+ReworkFile)
					if pathSet[dir+"/"+query.ApprovalFile] {
						wantDocs = append(wantDocs, dir+"/"+query.ApprovalFile)
					}
				}
			}
		}
	}

	var blobs map[string][]byte
	if len(wantDocs) > 0 {
		blobs, err = gitx.BatchReadEnv(ctx, e.RepoRoot, e.Environ, ref, wantDocs)
		if err != nil {
			return nil, fmt.Errorf("read stack graph blobs: %w", err)
		}
	}
	readBlob := func(p string) (string, bool, error) {
		if b, ok := blobs[p]; ok {
			return string(b), true, nil
		}
		if !pathSet[p] {
			return "", false, nil
		}
		m, berr := gitx.BatchReadEnv(ctx, e.RepoRoot, e.Environ, ref, []string{p})
		if berr != nil {
			return "", false, berr
		}
		b, ok := m[p]
		return string(b), ok, nil
	}

	// Build a tracker handle if caller omitted one (needed for LayerOneBase / LayerFinished).
	tr := tracker
	if includeFinished && tr == nil {
		tr, _ = store.OpenTracker(e.RepoRoot)
	}

	readyRecs := guardutil.ReadyRecordsAll(ctx, e.RepoRoot, e.Environ)
	reworkOpenByIssue := map[string]bool{}
	issueRaft := map[string]string{}
	for id, loc := range issueLocs {
		if loc.where == store.StateDone || !pathSet[loc.dir+"/"+ReworkFile] {
			continue
		}
		rwRaw := string(blobs[loc.dir+"/"+ReworkFile])
		entries, perr := ParseRework(rwRaw)
		if perr != nil || len(entries) == 0 {
			continue
		}
		docText := string(blobs[loc.doc])
		front := cli.LenientFront(docText)
		if rid := front["raft"]; rid != "" {
			issueRaft[id] = rid
		}
		designReady := front["design"] == "ready"
		needContractHash := false
		needDesignHash := false
		for _, ent := range entries {
			if ent.Stage == "idea" {
				needContractHash = true
			} else if ent.Stage == "design" {
				needDesignHash = true
			}
		}
		contractHash := ""
		hasHash := false
		if needContractHash {
			if parts, herr := TreeParts(ctx, e.RepoRoot, e.Environ, id, loc.dir, paths, readBlob); herr == nil && parts != nil {
				contractHash = query.HashContract(parts)
				hasHash = true
			}
		}
		designHash := ""
		hasDesignHash := false
		if needDesignHash {
			if dParts, derr := TreeDesignReworkParts(ctx, e.RepoRoot, e.Environ, id, loc.dir, paths, readBlob); derr == nil && dParts != nil {
				designHash = query.HashContract(dParts)
				hasDesignHash = true
			}
		}
		layerState := "backlog"
		finishPID := ""
		if loc.where == store.StateActive && front["raft"] != "" {
			if st, pid, _, lerr := guardutil.LayerReworkState(ctx, e.RepoRoot, e.Environ, front["raft"], id, nil); lerr == nil {
				layerState = st
				finishPID = pid
			}
		}
		appWhen := ""
		if ab, ok := blobs[loc.dir+"/"+query.ApprovalFile]; ok {
			appWhen = LastApprovalWhen(string(ab))
		}
		if EvalReworkState(entries, designReady, contractHash, hasHash, designHash, hasDesignHash, layerState, finishPID, appWhen).Open {
			reworkOpenByIssue[id] = true
		}
	}

	nodes := make([]optstack.Node, 0, len(raftLocs))
	for _, rl := range raftLocs {
		node := optstack.Node{
			ID:    rl.id,
			Where: string(rl.where),
		}
		if rl.where == store.StateDone {
			nodes = append(nodes, node)
			continue
		}
		front := cli.LenientFront(string(blobs[rl.doc]))
		node.Tributary = strings.TrimSpace(front["tributary"])
		node.Issues = frontmatter.IDList(front["issues"])
		if rec, ok := readyRecs[rl.id]; ok {
			node.On = rec.On
			node.Optimistic = rec.Optimistic
		}
		for _, iss := range node.Issues {
			if reworkOpenByIssue[iss] {
				node.HasOpenRework = true
				break
			}
		}
		if !node.HasOpenRework {
			for iss, rid := range issueRaft {
				if rid == rl.id && reworkOpenByIssue[iss] {
					node.HasOpenRework = true
					break
				}
			}
		}
		if includeFinished && rl.where == store.StateActive && tr != nil {
			node.AllFinished = raftAllLayersFinished(ctx, e, tr, rl.id, len(node.Issues))
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

// ReadStackGraph reads all rafts (active, backlog, and done), open-rework state, and layer finished state from origin/main (or main).
func ReadStackGraph(ctx context.Context, env guardutil.Env, tracker *store.Tracker, fetch bool) ([]optstack.Node, error) {
	return ReadStackGraphWithOpts(ctx, env, tracker, fetch, true)
}

// ReadEffectiveHoldsWithOpts returns the stack graph and fail-closed effective holds with explicit fetch and finished flags.
func ReadEffectiveHoldsWithOpts(ctx context.Context, env guardutil.Env, tracker *store.Tracker, fetchMain, fetchStackHold, includeFinished bool) ([]optstack.Node, map[string]optstack.Hold, error) {
	e := env.Normalized()
	nodes, err := ReadStackGraphWithOpts(ctx, e, tracker, fetchMain, includeFinished)
	if err != nil {
		return nil, nil, err
	}
	bus := NewBus(e)
	if fetchStackHold {
		if ferr := bus.FetchRemoteChannels(ctx, statebus.ChannelStackHold); ferr != nil {
			return nil, nil, fmt.Errorf("fetch stack holds: %w", ferr)
		}
	}
	persisted, _, err := bus.ReadStackHoldsAll(ctx)
	if err != nil {
		return nil, nil, err
	}
	return nodes, optstack.EffectiveHolds(nodes, persisted), nil
}

// ReadEffectiveHolds returns the stack graph and fail-closed effective holds combining statebus and live checks.
func ReadEffectiveHolds(ctx context.Context, env guardutil.Env, tracker *store.Tracker, fetch bool) ([]optstack.Node, map[string]optstack.Hold, error) {
	return ReadEffectiveHoldsWithOpts(ctx, env, tracker, fetch, fetch, true)
}

// PropagateStackHold persists hold records for every active raft transitively stacked On: rootID.
func PropagateStackHold(ctx context.Context, env guardutil.Env, tracker *store.Tracker, rootID, cause, detail string) ([]string, error) {
	e := env.Normalized()
	nodes, err := ReadStackGraphWithOpts(ctx, e, tracker, false, false)
	if err != nil {
		return nil, err
	}
	deps := optstack.TransitiveDependents(nodes, rootID)
	if len(deps) == 0 {
		return nil, nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	actor := StackActor(ctx, e)
	bus := NewBus(e)
	_, err = bus.MutateStackHoldsCAS(ctx, true, func(cur map[string]statebus.StackHoldRecord) (map[string]statebus.StackHoldRecord, string, error) {
		next := make(map[string]statebus.StackHoldRecord, len(cur)+len(deps))
		for k, v := range cur {
			next[k] = v
		}
		for _, rid := range deps {
			createdAt := now
			if prev, exists := next[rid]; exists && prev.CreatedAt != "" {
				createdAt = prev.CreatedAt
			}
			next[rid] = statebus.StackHoldRecord{
				Version:   1,
				Raft:      rid,
				RootRaft:  rootID,
				Cause:     cause,
				Detail:    detail,
				CreatedAt: createdAt,
				UpdatedAt: now,
				Actor:     actor,
			}
		}
		return next, fmt.Sprintf("statebus: hold %s (%s on %s)", strings.Join(deps, ","), cause, rootID), nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(deps)
	return deps, nil
}
