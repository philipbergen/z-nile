package finish

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func gitRun(t *testing.T, dir string, args ...string) string {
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

func setupFinishFixture(t *testing.T, checkBody string) (string, []string) {
	t.Helper()
	root := t.TempDir()
	gitRun(t, root, "init", "-b", "main")
	gitRun(t, root, "config", "user.name", "test")
	gitRun(t, root, "config", "user.email", gittest.Email)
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
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte("---\nid: c0001\nslug: sample\nstatus: active\nraft: R0001\ntitle: sample layer\n---\n# c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "check.sh"), []byte(checkBody), 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-m", "tracker: ready R0001")
	gitRun(t, root, "checkout", "-b", "R0001/1/c0001")
	if err := os.WriteFile(filepath.Join(root, "work.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", "work.txt")
	gitRun(t, root, "commit", "-m", "wip 1")
	if err := os.WriteFile(filepath.Join(root, "work.txt"), []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", "work.txt")
	gitRun(t, root, "commit", "-m", "wip 2")

	env := gittest.Env(t, "ZN_LIVE=off", "ZN_DISPATCH=1", "PICKMAN_FENCE_SPECS=1")
	return root, env
}

func TestFinishSquashesLayerAndWritesResults(t *testing.T) {
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	ctx := context.Background()

	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"c0001"})
	if code != 0 {
		t.Fatalf("finish failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "finished R0001/1/c0001: c0001: sample layer") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
	count := gitRun(t, root, "rev-list", "--count", "main..HEAD")
	if count != "1" {
		t.Fatalf("expected squashed single commit above main, got %s", count)
	}
}

func TestFinishPreservesExit75FromCheck(t *testing.T) {
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 75\n")
	ctx := context.Background()

	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"c0001"})
	if code != 75 {
		t.Fatalf("expected exit 75, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	// F1 (final-review-001): the not-started line sh.exitIfNotStarted prints, once.
	if got := errBuf.String(); !strings.HasSuffix(got, deliveryutil.NotStartedMessage+"\n") || strings.Count(got, "the gate did not start") != 1 {
		t.Fatalf("exit 75 must say the gate did not start, once: %q", got)
	}
}
