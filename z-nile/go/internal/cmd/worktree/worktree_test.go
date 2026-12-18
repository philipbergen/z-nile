package worktree

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(gittest.RealGit(t), args...)
		cmd.Dir = dir
		cmd.Env = gittest.Env(t)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init", "-b", "main")
	if err := os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".trackers", "z-nile", "rafts", "active", "R0001"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".trackers", "z-nile", "rafts", "active", "R0001", "R0001.md"), []byte("---\nid: R0001\nslug: demo\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".trackers", "z-nile", "rafts", "done", "R0002"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".trackers", "z-nile", "rafts", "done", "R0002", "R0002.md"), []byte("---\nid: R0002\nslug: finished\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "-A")
	runGit("commit", "-m", "init")
	return dir
}

func TestWorktreeNamedAndRaftAndRejections(t *testing.T) {
	t.Parallel()
	dir := initTestRepo(t)
	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: dir, Environ: gittest.Env(t), Stdout: &out, Stderr: &errBuf}

	// Refuses issue ID.
	if code := Run(context.Background(), env, []string{"c0001"}); code == 0 {
		t.Fatal("expected refusal for issue ID")
	}
	// Refuses done raft.
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"R0002"}); code == 0 {
		t.Fatal("expected refusal for done raft")
	}
	// Refuses --from on raft.
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"R0001", "--from", "main"}); code == 0 {
		t.Fatal("expected refusal for --from on raft")
	}
	// Creates detached worktree for R0001.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"R0001"}); code != 0 {
		t.Fatalf("worktree R0001 failed: %s", errBuf.String())
	}
	gotPath := strings.TrimSpace(out.String())
	if !strings.HasSuffix(gotPath, "/.worktree/R0001") {
		t.Fatalf("unexpected worktree path: %q", gotPath)
	}
	// Reuses existing worktree.
	out.Reset()
	if code := Run(context.Background(), env, []string{"R0001"}); code != 0 {
		t.Fatalf("reuse worktree R0001 failed: %s", errBuf.String())
	}
	if strings.TrimSpace(out.String()) != gotPath {
		t.Fatalf("reuse mismatch: %q vs %q", strings.TrimSpace(out.String()), gotPath)
	}
	// Creates named worktree and worktree-prune keeps it.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"my-scratch"}); code != 0 {
		t.Fatalf("worktree my-scratch failed: %s", errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := RunPrune(context.Background(), env, nil); code != 0 {
		t.Fatalf("worktree-prune failed: %s", errBuf.String())
	}
	if !strings.Contains(out.String(), "kept ") || !strings.Contains(out.String(), "my-scratch") {
		t.Fatalf("expected named worktree kept, got %q", out.String())
	}
	// .worktree directory is stamped with .metadata_never_index.
	if info, err := os.Lstat(filepath.Join(dir, ".worktree", ".metadata_never_index")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("expected .worktree/.metadata_never_index regular file, got %v %v", info, err)
	}
}

func TestDecideNamedAndPruneFlags(t *testing.T) {
	t.Parallel()
	now := int64(1_800_000_000)
	old := now - 700_000
	fresh := now - 60

	cases := []struct {
		label string
		ctx   NamedContext
		want  Decision
	}{
		{
			label: "current directory skipped",
			ctx:   NamedContext{Name: "old-scratch", Branch: "old-scratch", Head: "abc", IsCurrent: true, Clean: true, IsAncestorOfBase: true, LastActivity: &old, Now: now},
			want:  Decision{Action: "skip", Reason: "it is the current directory"},
		},
		{
			label: "standing worktree kept",
			ctx:   NamedContext{Name: "watch-net", Branch: "watch-net", Head: "abc", Clean: true, IsAncestorOfBase: true, LastActivity: &old, Now: now},
			want:  Decision{Action: "keep", Reason: "standing worktree"},
		},
		{
			label: "standing approve prefix kept",
			ctx:   NamedContext{Name: ".approve-c0010", Branch: "", Head: "abc", Clean: true, IsAncestorOfBase: true, LastActivity: &old, Now: now},
			want:  Decision{Action: "keep", Reason: "standing worktree"},
		},
		{
			label: "dirty working tree kept",
			ctx:   NamedContext{Name: "prep-merged", Branch: "prep-merged", Head: "abc", Clean: false, OriginIsGitHub: true, GhOpenOk: true, PrState: "MERGED", PrHeadOid: "abc", LastActivity: &old, Now: now},
			want:  Decision{Action: "keep", Reason: "dirty working tree"},
		},
		{
			label: "gh failure fails closed before R9",
			ctx:   NamedContext{Name: "old-scratch", Branch: "old-scratch", Head: "abc", Clean: true, IsAncestorOfBase: true, OriginIsGitHub: true, GhOpenOk: false, LastActivity: &old, Now: now},
			want:  Decision{Action: "keep", Reason: "could not verify PR state"},
		},
		{
			label: "open PR kept even if old",
			ctx:   NamedContext{Name: "prep-open", Branch: "prep-open", Head: "abc", Clean: true, IsAncestorOfBase: true, OriginIsGitHub: true, GhOpenOk: true, HasOpenPR: true, LastActivity: &old, Now: now},
			want:  Decision{Action: "keep", Reason: "open PR"},
		},
		{
			label: "unpushed commits kept",
			ctx:   NamedContext{Name: "prep-unpushed", Branch: "prep-unpushed", Head: "sha2", Clean: true, OriginIsGitHub: true, GhOpenOk: true, PrState: "MERGED", PrHeadOid: "sha1", LastActivity: &old, Now: now},
			want:  Decision{Action: "keep", Reason: "unpushed commits"},
		},
		{
			label: "merged PR removed",
			ctx:   NamedContext{Name: "prep-merged", Branch: "prep-merged", Head: "sha1", Clean: true, OriginIsGitHub: true, GhOpenOk: true, PrState: "MERGED", PrHeadOid: "sha1", LastActivity: &fresh, Now: now},
			want:  Decision{Action: "remove", Reason: "merged"},
		},
		{
			label: "closed PR removed",
			ctx:   NamedContext{Name: "raft-closed", Branch: "raft-closed", Head: "sha1", Clean: true, OriginIsGitHub: true, GhOpenOk: true, PrState: "CLOSED", PrHeadOid: "sha1", LastActivity: &fresh, Now: now},
			want:  Decision{Action: "remove", Reason: "closed PR"},
		},
		{
			label: "landed capture removed",
			ctx:   NamedContext{Name: "capture-landed", Branch: "capture-landed", Head: "sha1", Clean: true, IsAncestorOfBase: true, LandedOnBranch: true, LastActivity: &fresh, Now: now},
			want:  Decision{Action: "remove", Reason: "merged"},
		},
		{
			label: "stale scratch removed",
			ctx:   NamedContext{Name: "old-scratch", Branch: "old-scratch", Head: "sha1", Clean: true, IsAncestorOfBase: true, LastActivity: &old, Now: now},
			want:  Decision{Action: "remove", Reason: "stale scratch >7d"},
		},
		{
			label: "fresh untouched workflow kept",
			ctx:   NamedContext{Name: "prep-fresh", Branch: "prep-fresh", Head: "sha1", Clean: true, IsAncestorOfBase: true, LastActivity: &fresh, Now: now},
			want:  Decision{Action: "keep", Reason: "active worktree"},
		},
		{
			label: "missing lastActivity fails closed",
			ctx:   NamedContext{Name: "old-scratch", Branch: "old-scratch", Head: "sha1", Clean: true, IsAncestorOfBase: true, LastActivity: nil, Now: now},
			want:  Decision{Action: "keep", Reason: "active worktree"},
		},
	}

	for _, tc := range cases {
		got := DecideNamed(tc.ctx)
		if got != tc.want {
			t.Errorf("%s: DecideNamed = %+v, want %+v", tc.label, got, tc.want)
		}
	}

	// Reject bad flags and positional args after boolean --all-merged.
	dir := initTestRepo(t)
	for _, bad := range [][]string{{"--bogus"}, {"extra"}, {"--all-merged", "extra"}} {
		var out, errBuf bytes.Buffer
		env := guardutil.Env{RepoRoot: dir, Environ: gittest.Env(t), Stdout: &out, Stderr: &errBuf}
		if code := RunPrune(context.Background(), env, bad); code != 1 {
			t.Fatalf("RunPrune(%v) code = %d, want 1", bad, code)
		}
		if !strings.Contains(errBuf.String(), "usage: worktree-prune [--all-merged]") {
			t.Fatalf("RunPrune(%v) stderr = %q, want usage", bad, errBuf.String())
		}
	}
}
