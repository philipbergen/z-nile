package deliveryutil

import (
	"context"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/stageproof"
	"znile/internal/store"
	"znile/internal/workprofile"
)

// ReadStagedStatus evaluates an active raft's staged.md merge-rehearsal state at its top-layer ref.
func ReadStagedStatus(ctx context.Context, env guardutil.Env, wtDir, raftID string, nonApprovalReady bool, notReadyWhy string) stageproof.StagedStatus {
	if raftID == "" {
		return stageproof.StagedStatus{State: "unstaged", Ready: false, Why: "missing raft id"}
	}
	e := env.Normalized()
	gitDir := e.RepoRoot
	if wtDir != "" {
		gitDir = wtDir
	}
	layers := guardutil.LayersOf(ctx, gitDir, e.Environ, raftID)
	topRef := ""
	if len(layers) > 0 {
		top := layers[len(layers)-1]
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

	tracker, err := store.OpenTracker(gitDir)
	if err != nil {
		return stageproof.StagedStatus{State: "unstaged", Ready: false, Why: "cannot open tracker: " + err.Error()}
	}
	raft, err := tracker.Find(raftID)
	if err != nil || raft == nil || raft.Kind != store.KindRaft {
		return stageproof.StagedStatus{State: "unstaged", Ready: false, Why: "not an active raft"}
	}
	raftDir := store.DirFor(store.KindRaft, store.StateActive, raftID, raft.Root)
	stagedPath := raftDir + "/" + stageproof.File
	raw, _, sCode, sErr := cli.GitRun(ctx, gitDir, e.Environ, "show", topRef+":"+stagedPath)
	hasFile := sErr == nil && sCode == 0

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
