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
}
