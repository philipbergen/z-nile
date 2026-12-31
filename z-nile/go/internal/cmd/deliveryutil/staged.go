package deliveryutil

import (
	"context"
	"strings"

	"znile/internal/added"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/completion"
	"znile/internal/stageproof"
	"znile/internal/store"
	"znile/internal/workprofile"
)

// LandingScope resolves a raft's ordered unlanded landing prefix (stopping before any waiting member)
// and reports whether a waiting member blocks the very front of the raft.
func LandingScope(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raft store.Item) ([]store.Item, []store.Item, bool, error) {
	allIssues, facts, oerr := OrderedMembersWithFacts(ctx, env, tracker, raft)
	if oerr != nil || len(allIssues) == 0 {
		return allIssues, allIssues, false, oerr
	}
	orderedIDs := make([]string, len(allIssues))
	issueByID := make(map[string]store.Item, len(allIssues))
	landed := make(map[string]bool, len(allIssues))
	e := env.Normalized()
	for i, iss := range allIssues {
		orderedIDs[i] = iss.ID
		issueByID[iss.ID] = iss
		if guardutil.Landed(ctx, e.RepoRoot, e.Environ, tracker, iss.ID) {
			landed[iss.ID] = true
		}
	}
	through := ""
	frontBlocked := false
	if waitID, waitBelow := added.Blocker(orderedIDs, facts); waitID != "" {
		if waitBelow == "" {
			frontBlocked = true
		} else {
			through = waitBelow
		}
	}
	if !frontBlocked {
		if bindIDs, bErr := completion.BindMembers(orderedIDs, landed, through); bErr == nil && len(bindIDs) > 0 {
			bind := make([]store.Item, 0, len(bindIDs))
			for _, id := range bindIDs {
				bind = append(bind, issueByID[id])
			}
			return allIssues, bind, false, nil
		}
	}
	return allIssues, allIssues, frontBlocked, nil
}

// LandingTopLayer selects the layer matching the landing prefix's top member
// (matching what `done --stage` writes `staged.md` to), falling back to guardutil.OrderedTopLayer
// and finally layers[len(layers)-1] when no prefix layer applies.
func LandingTopLayer(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raftID string, issues []store.Item, frontBlocked bool, layers []guardutil.Layer) (guardutil.Layer, bool) {
	if len(layers) == 0 {
		return guardutil.Layer{}, false
	}
	byIssue := guardutil.LayersByIssue(layers)
	bindLayers := make([]guardutil.Layer, 0, len(issues))
	for _, iss := range issues {
		if l, ok := byIssue[iss.ID]; ok {
			bindLayers = append(bindLayers, l)
		}
	}
	if len(bindLayers) > 0 && !frontBlocked {
		return bindLayers[len(bindLayers)-1], true
	}
	e := env.Normalized()
	if top, ok := guardutil.OrderedTopLayer(ctx, e.RepoRoot, e.Environ, tracker, raftID, layers); ok {
		return top, true
	}
	return layers[len(layers)-1], true
}

// ReadStagedStatus evaluates an active raft's staged.md merge-rehearsal state at its landing-prefix top-layer ref.
func ReadStagedStatus(ctx context.Context, env guardutil.Env, wtDir, raftID string, nonApprovalReady bool, notReadyWhy string) stageproof.StagedStatus {
	if raftID == "" {
		return stageproof.StagedStatus{State: "unstaged", Ready: false, Why: "missing raft id"}
	}
	e := env.Normalized()
	gitDir := e.RepoRoot
	if wtDir != "" {
		gitDir = wtDir
	}
	tracker, err := store.OpenTracker(gitDir)
	if err != nil {
		return stageproof.StagedStatus{State: "unstaged", Ready: false, Why: "cannot open tracker: " + err.Error()}
	}
	if wtDir == "" {
		if snap := store.SnapshotFrom(ctx); snap != nil {
			tracker = tracker.WithSnapshot(snap)
		}
	}
	raft, err := tracker.Find(raftID)
	if err != nil || raft == nil || raft.Kind != store.KindRaft {
		return stageproof.StagedStatus{State: "unstaged", Ready: false, Why: "not an active raft"}
	}
	gitEnv := guardutil.Env{RepoRoot: gitDir, Environ: e.Environ}.Normalized()
	layers := guardutil.LayersOf(ctx, gitDir, e.Environ, raftID)
	topRef := ""
	if len(layers) > 0 {
		_, issues, frontBlocked, _ := LandingScope(ctx, gitEnv, tracker, *raft)
		top, _ := LandingTopLayer(ctx, gitEnv, tracker, raftID, issues, frontBlocked, layers)
		if wtDir != "" {
			if headOut, _, code, err := cli.GitRun(ctx, wtDir, e.Environ, "rev-parse", "--verify", "HEAD"); err == nil && code == 0 {
				if brOut, _, bCode, bErr := cli.GitRun(ctx, wtDir, e.Environ, "branch", "--show-current"); bErr == nil && bCode == 0 && strings.TrimSpace(brOut) == top.Name {
					topRef = strings.TrimSpace(headOut)
				}
			}
		}
		if topRef == "" {
			if tip, ok := guardutil.LayerTip(ctx, gitDir, e.Environ, top); ok && tip != "" {
				topRef = tip
			} else if refOut, _, rCode, rErr := cli.GitRun(ctx, gitDir, e.Environ, "rev-parse", "--verify", "refs/remotes/origin/"+top.Name+"^{commit}"); rErr == nil && rCode == 0 {
				topRef = strings.TrimSpace(refOut)
			}
		}
	}
	if topRef == "" && wtDir != "" {
		if headOut, _, code, err := cli.GitRun(ctx, wtDir, e.Environ, "rev-parse", "--verify", "HEAD"); err == nil && code == 0 {
			topRef = strings.TrimSpace(headOut)
		}
	}
	if topRef == "" {
		return stageproof.StagedStatus{State: "unstaged", Ready: false, Why: "no top layer ref found for " + raftID}
	}

	raftDir := store.DirFor(store.KindRaft, store.StateActive, raftID, raft.Root)
	stagedPath := raftDir + "/" + stageproof.File
	raw, _, sCode, sErr := cli.GitRun(ctx, gitDir, e.Environ, "show", topRef+":"+stagedPath)
	hasFile := sErr == nil && sCode == 0
	if !hasFile {
		return stageproof.EvaluateStatus(raw, false, raftID, "", "", "", nonApprovalReady, notReadyWhy)
	}

	mainSHA := ""
	for _, ref := range []string{"refs/remotes/origin/main", "refs/heads/main"} {
		if out, _, code, gErr := cli.GitRun(ctx, gitDir, e.Environ, "rev-parse", "--verify", ref+"^{commit}"); gErr == nil && code == 0 {
			mainSHA = strings.TrimSpace(out)
			break
		}
	}

	curTree := ""
	if lsTreeText, _, lsCode, lsErr := cli.GitRun(ctx, gitDir, e.Environ, "ls-tree", "-r", "-z", "--full-tree", topRef); lsErr == nil && lsCode == 0 {
		if memberDirs, mErr := guardutil.StagedMemberDirs(ctx, gitDir, e.Environ, topRef, lsTreeText, raft.Root, raftID); mErr == nil {
			if h, hErr := stageproof.NonApprovalTreeHash(lsTreeText, raftDir, memberDirs); hErr == nil {
				curTree = h
			}
		}
	}

	var prof *workprofile.Profile
	if p, pErr := workprofile.FromEnv(ctx, gitDir, e.Environ); pErr == nil {
		prof = p
	}
	requiredGate := EffectiveDoneGate(e.Environ, prof)
	return stageproof.EvaluateStatus(raw, hasFile, raftID, curTree, mainSHA, requiredGate, nonApprovalReady, notReadyWhy)
}
