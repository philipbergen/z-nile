package guardutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/store"
)

func TestCompleteReasonReadsRiskFromMainAndRulingFromTip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t, "ZN_LIVE=off")
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeRel := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeRel("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeRel(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Stack\nslug: stack\nlayers: reviewed\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# R0010\n")
	writeRel(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Risky one\nslug: risky-one\nraft: R0010\ndepends_on: []\nrisk: risky\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# c0010: Risky one\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	// Branch lowers risk: risky -> normal without a review: must STILL fail CompleteReason (F5).
	gittest.Run(t, repo, env, "checkout", "-q", "-b", "R0010/1/c0010")
	writeRel("z-nile/src.txt", "v1\n")
	writeRel(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Risky one\nslug: risky-one\nraft: R0010\ndepends_on: []\nrisk: normal\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# c0010: Risky one\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "c0010: Risky one")
	finishSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))
	patchID, _ := PatchID(ctx, repo, env, finishSHA)

	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	raftItem, _ := tracker.Get("R0010")
	issueItem, _ := tracker.Get("c0010")
	layers := LayersOf(ctx, repo, env, "R0010")
	mainSHA, _ := MainTip(ctx, repo, env)

	if why := CompleteReason(ctx, repo, env, tracker, *raftItem, *issueItem, layers[0], mainSHA, finishSHA); !strings.Contains(why, "review-NNN.md") {
		t.Fatalf("expected lowered risk on branch to still require review, got: %q", why)
	}

	// Adding a human ruling under ## Open to the human on the branch settles a refuted finding (F5).
	writeRel(".trackers/z-nile/issues/active/c0010/review-001.md", "Commit: "+finishSHA+"\nPatch: "+patchID+"\n# Review 001\n\n### F1 [medium] question\n\nVerdict: changes\n")
	writeRel(".trackers/z-nile/issues/active/c0010/refute-001.md", "- F1: refuted: intentional\n")
	writeRel(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Risky one\nslug: risky-one\nraft: R0010\ndepends_on: []\nrisk: normal\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# c0010: Risky one\n\n## Open to the human\n- F1: question. Answer: refuted. Decision: keep? Ruled (user, 2026-12-19): keep\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "c0010: review and ruling")
	tipSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))
	if why := CompleteReason(ctx, repo, env, tracker, *raftItem, *issueItem, layers[0], mainSHA, tipSHA); why != "" {
		t.Fatalf("expected branch ruling to settle refuted finding, got: %q", why)
	}
}
