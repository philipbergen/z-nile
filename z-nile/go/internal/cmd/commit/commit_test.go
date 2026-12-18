package commit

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

func gitMust(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gittest.RealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = gittest.Env(t)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v failed: %v\nstdout=%s\nstderr=%s", args, err, string(out), stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func setupCommitFixture(t *testing.T) (string, []string) {
	t.Helper()
	root := t.TempDir()
	gitMust(t, root, "init", "-b", "main")
	gitMust(t, root, "config", "user.name", "test")
	gitMust(t, root, "config", "user.email", gittest.Email)
	if err := os.MkdirAll(filepath.Join(root, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raftDir := filepath.Join(root, ".trackers", "pickman", "rafts", "active", "R0001")
	issueDir := filepath.Join(root, ".trackers", "pickman", "issues", "active", "c0001")
	if err := os.MkdirAll(raftDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raftDir, "R0001.md"), []byte("---\nid: R0001\nslug: sample-raft\nstatus: active\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte("---\nid: c0001\nslug: sample\nstatus: active\nraft: R0001\ntitle: sample\n---\n# c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitMust(t, root, "add", "-A")
	gitMust(t, root, "commit", "-m", "init")
	gitMust(t, root, "checkout", "-b", "R0001/1/c0001")
	env := gittest.Env(t, "ZN_LIVE=off", "ZN_DISPATCH=1")
	return root, env
}

func TestCommitUsageAndPhaseValidation(t *testing.T) {
	t.Parallel()
	root, env := setupCommitFixture(t)
	ctx := context.Background()

	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, nil)
	if code != 1 || !strings.Contains(errBuf.String(), "usage: commit -m") {
		t.Fatalf("expected usage error, got code=%d err=%q", code, errBuf.String())
	}

	errBuf.Reset()
	code = Run(ctx, guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"-m", "hi", "--phase", "prep"})
	if code != 1 || !strings.Contains(errBuf.String(), "prep is recorded with ./zn spend") {
		t.Fatalf("expected prep refusal, got code=%d err=%q", code, errBuf.String())
	}

	errBuf.Reset()
	code = Run(ctx, guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"-m", "hi", "--phase", "bogus"})
	if code != 1 || !strings.Contains(errBuf.String(), "commit --phase is build, code-review or deliver") {
		t.Fatalf("expected phase refusal, got code=%d err=%q", code, errBuf.String())
	}
}

func TestCommitRecordsSpendAndIgnoresLegacyFlags(t *testing.T) {
	t.Parallel()
	root, env := setupCommitFixture(t)
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(root, "app.txt"), []byte("v1\nv2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{
		"-m", "c0001: add line", "--time", "5", "--tokens", "100",
	})
	if code != 0 {
		t.Fatalf("commit failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "--time and --tokens are ignored") {
		t.Fatalf("expected ignored flags warning, got %q", errBuf.String())
	}
	if !strings.Contains(out.String(), "committed: c0001: add line") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
	msg := gitMust(t, root, "log", "-1", "--format=%B")
	if !strings.Contains(msg, "Issue: c0001") {
		t.Fatalf("expected Issue trailer in commit message, got %q", msg)
	}
}

// final-review-002 F2: a status git cannot give stops commit at that read, with its own name, as legacy sh.git does
// (it is never read as a tree with no review file in it).
func TestCommitStopsWhenGitStatusFails(t *testing.T) {
	t.Parallel()
	root, env := setupCommitFixture(t)
	if err := os.WriteFile(filepath.Join(root, ".git", "index"), []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"-m", "x"})
	if code != 1 || !strings.HasPrefix(errBuf.String(), "tracker commit: git status --porcelain --untracked-files=all failed (128):\n") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}
