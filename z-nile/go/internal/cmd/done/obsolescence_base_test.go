package done

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/obsolescence"
)

func TestResolveLandedBaseUsesReplayedFirstParent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	env := gittest.Env(t, "ZN_LIVE=off")
	git := func(args ...string) string {
		t.Helper()
		return strings.TrimSpace(gittest.Run(t, dir, env, args...))
	}
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	git("init", "-b", "main")
	write("old_other.go", "package old\n")
	write("keep.go", "package keep\n")
	git("add", ".")
	git("commit", "-m", "M0")
	m0 := git("rev-parse", "HEAD")

	// Simulate our raft branch cut from M0.
	git("checkout", "-b", "raft")
	write("new_ours.go", "package ours\n")
	git("add", "new_ours.go")
	git("commit", "-m", "raft commit")
	raftTip := git("rev-parse", "HEAD")

	// Advance main to M1 by deleting an unrelated file from an earlier train landing.
	git("checkout", "main")
	git("rm", "old_other.go")
	git("commit", "-m", "M1 earlier train landing")
	m1 := git("rev-parse", "HEAD")

	// Replay our raft cleanly onto M1 (parents: [M1, raftTip]), as mergetrain.Replay does.
	git("merge", "--no-ff", "--no-edit", raftTip)
	spec := git("rev-parse", "HEAD")

	e := guardutil.Env{RepoRoot: dir, Environ: env}
	gotBase := resolveLandedBase(ctx, e, spec, m0)
	if gotBase != m1 {
		t.Fatalf("resolveLandedBase returned %s, want M1 %s (stale M0 was %s)", gotBase, m1, m0)
	}

	rawDiff := git("diff-tree", "-r", "--name-status", "-M", "--no-commit-id", gotBase, spec)
	changes := obsolescence.ParseDiffTree(rawDiff)
	var foundOther, foundOurs bool
	for _, ch := range changes {
		if ch.Path == "old_other.go" {
			foundOther = true
		}
		if ch.Path == "new_ours.go" {
			foundOurs = true
		}
	}
	if foundOther {
		t.Fatalf("diff %s..%s unexpectedly included earlier landing's deletion old_other.go: %q", gotBase, spec, rawDiff)
	}
	if !foundOurs {
		t.Fatalf("diff %s..%s missing raft's own file new_ours.go: %q", gotBase, spec, rawDiff)
	}

	// Fallback when spec has no ^1 parent (e.g. root commit M0).
	if fb := resolveLandedBase(ctx, e, m0, "fallback-sha"); fb != "fallback-sha" {
		t.Fatalf("resolveLandedBase fallback = %q, want %q", fb, "fallback-sha")
	}
}
