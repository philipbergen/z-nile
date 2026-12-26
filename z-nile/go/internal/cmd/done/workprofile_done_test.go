package done

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestDoneZeroReviewRoundsStillGuardsFinishAndStacking(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	env := gittest.Env(t, "ZN_LIVE=off", "ZN_WORK_PROFILE=zero")
	gittest.Run(t, root, env, "init", "-b", "main")
	gittest.Run(t, root, env, "config", "user.name", "test")
	gittest.Run(t, root, env, "config", "user.email", gittest.Email)
	writeF := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	const profiles = `[profiles.zero]
review_rounds = 0
raft_required = false
merge = { who = "agent", when = "green" }
gate = { finish = "static", done = "static", land = "static" }
unapproved_guesses = true
`
	writeF("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeF("z-nile/work-profiles.toml", profiles)
	writeF(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Zero\nslug: zero\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\nlayers: reviewed\n---\n# R0010\n")
	writeF(".trackers/z-nile/rafts/active/R0010/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	writeF(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Zero issue\nslug: zero-issue\nraft: R0010\nrisk: risky\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\n---\n# c0010\n")
	writeF(".trackers/z-nile/issues/active/c0010/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	gittest.Run(t, root, env, "add", "-A")
	gittest.Run(t, root, env, "commit", "-q", "-m", "tracker: ready R0010 c0010")
	base := strings.TrimSpace(gittest.Run(t, root, env, "rev-parse", "HEAD"))

	gittest.Run(t, root, env, "checkout", "-q", "-b", "R0010/1/c0010")
	writeF("work.txt", "unfinished\n")
	gittest.Run(t, root, env, "add", "work.txt")
	gittest.Run(t, root, env, "commit", "-q", "-m", "wip without finish stamp")
	tip := strings.TrimSpace(gittest.Run(t, root, env, "rev-parse", "HEAD"))

	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	raft, err := tr.Get("R0010")
	if err != nil {
		t.Fatal(err)
	}
	iss, err := tr.Get("c0010")
	if err != nil {
		t.Fatal(err)
	}
	layer := guardutil.Layer{Raft: "R0010", Position: 1, Issue: "c0010", Name: "R0010/1/c0010"}
	if why := guardutil.CompleteReasonWithWaiver(context.Background(), root, env, tr, *raft, *iss, layer, base, tip, true); !strings.Contains(why, "is not finished") {
		t.Fatalf("expected CompleteReasonWithWaiver(skipPerLayerReview=true) to still refuse unfinished layer, got %q", why)
	}

	// Now give c0010 a finish commit (with no per-layer review): skipPerLayerReview=true must accept it while false refuses it.
	writeF("work.txt", "finished\n")
	gittest.Run(t, root, env, "reset", "-q", "--soft", base)
	gittest.Run(t, root, env, "add", "work.txt")
	gittest.Run(t, root, env, "commit", "-q", "-m", "c0010: Zero issue\n\nIssue: c0010 +1/-0 0.0m")
	finTip := strings.TrimSpace(gittest.Run(t, root, env, "rev-parse", "HEAD"))
	if why := guardutil.CompleteReasonWithWaiver(context.Background(), root, env, tr, *raft, *iss, layer, base, finTip, true); why != "" {
		t.Fatalf("expected CompleteReasonWithWaiver(skipPerLayerReview=true) to waive review after finish stamp, got %q", why)
	}
	if why := guardutil.CompleteReasonWithWaiver(context.Background(), root, env, tr, *raft, *iss, layer, base, finTip, false); why == "" {
		t.Fatal("expected CompleteReasonWithWaiver(skipPerLayerReview=false) to require per-layer review on risky marked layer")
	}
}
