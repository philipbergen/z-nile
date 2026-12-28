package stateutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func setupInFrontRaft(t *testing.T, withRaise bool) (root string, env []string, topTip, lowerTip string) {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	root = filepath.Join(tmp, "repo")
	env = gittest.Env(t, "ZN_LIVE=off")
	gittest.Run(t, tmp, env, "init", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "init", "-b", "main", root)
	gittest.Run(t, root, env, "remote", "add", "origin", origin)
	gittest.Run(t, root, env, "config", "user.name", "Test")
	gittest.Run(t, root, env, "config", "user.email", "test@example.invalid")

	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"z-nile/lib/fence.sh", "z-nile/lib/gitpath.sh"} {
		// affected: local (copies repo fence helpers into a throwaway fixture repo)
		src, rerr := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", f))
		if rerr != nil {
			t.Fatal(rerr)
		}
		write(f, string(src))
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: In-front test\nslug: in-front-test\nissues: [c0010, c0100]\nstatus: active-a-b-c\ndesign: ready\ncreated: 2026-12-26\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n")
	write(".trackers/z-nile/rafts/active/R0010/check.sh", "#!/usr/bin/env bash\n")
	write(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Back\nslug: back\nraft: R0010\nrisk: normal\ndesign: ready\nstatus: active-a-b-c\ncreated: 2026-12-26\n---\n\n# c0010\n")
	write(".trackers/z-nile/issues/active/c0100/c0100.md", "---\nid: c0100\ntype: chore\ntitle: Front\nslug: front\nraft: R0010\nwaits: approval\nbefore: c0010\nfound: rev\nrisk: normal\ndesign: ready\nstatus: active-a-b-c\ncreated: 2026-12-26\n---\n\n# c0100\n")
	write(".trackers/z-nile/issues/active/c0100/approval.md", "# approval\n")
	if withRaise {
		write(".trackers/z-nile/rafts/active/R0010/final-review-001.md", "# Review 001: R0010 (final mode)\n\nLevel: c0010 risky\nVerdict: approve\n")
	}
	gittest.Run(t, root, env, "add", "-A")
	gittest.Run(t, root, env, "commit", "-qm", "seed")
	gittest.Run(t, root, env, "push", "-qu", "origin", "main")

	// R0010/2/c0100 sits BELOW R0010/1/c0010 in execution order [c0100, c0010].
	gittest.Run(t, root, env, "checkout", "-qb", "R0010/2/c0100")
	write("c0100.txt", "front\n")
	gittest.Run(t, root, env, "add", "c0100.txt")
	gittest.Run(t, root, env, "commit", "-qm", "c0100: Front")
	lowerTip = strings.TrimSpace(gittest.Run(t, root, env, "rev-parse", "HEAD"))

	gittest.Run(t, root, env, "checkout", "-qb", "R0010/1/c0010")
	write("c0010.txt", "back\n")
	gittest.Run(t, root, env, "add", "c0010.txt")
	gittest.Run(t, root, env, "commit", "-qm", "c0010: Back")
	topTip = strings.TrimSpace(gittest.Run(t, root, env, "rev-parse", "HEAD"))
	gittest.Run(t, root, env, "push", "-qu", "origin", "R0010/2/c0100", "R0010/1/c0010")
	gittest.Run(t, root, env, "checkout", "-q", "main")
	return root, env, topTip, lowerTip
}

func TestRaftAllLayersFinished_InFrontHigherPosition(t *testing.T) {
	t.Parallel()
	root, env, _, _ := setupInFrontRaft(t, false)
	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	e := guardutil.Env{RepoRoot: root, Environ: env}.Normalized()
	if !raftAllLayersFinished(context.Background(), e, tr, "R0010", 2) {
		t.Fatal("expected raftAllLayersFinished=true when R0010/2/c0100 is finished below R0010/1/c0010")
	}
}

func TestStopActiveRaft_RecordsOrderedTopLayerStoppedTip(t *testing.T) {
	t.Parallel()
	root, env, topTip, lowerTip := setupInFrontRaft(t, true)
	e := guardutil.Env{RepoRoot: root, Environ: env}.Normalized()
	if err := StopActiveRaft(context.Background(), e, "R0010"); err != nil {
		t.Fatalf("StopActiveRaft: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".trackers/z-nile/rafts/R0010/R0010.md"))
	if err != nil {
		t.Fatalf("read stopped raft: %v", err)
	}
	fm := cli.LenientFront(string(raw))
	if fm["stops"] != "1" {
		t.Fatalf("stops = %q, want 1", fm["stops"])
	}
	if fm["stopped_tip"] != topTip {
		t.Fatalf("stopped_tip = %q, want top layer R0010/1/c0010 (%q), not lower R0010/2/c0100 (%q)", fm["stopped_tip"], topTip, lowerTip)
	}
}
