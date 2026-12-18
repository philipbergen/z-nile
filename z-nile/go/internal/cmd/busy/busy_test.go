package busy

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func TestBusyCleanAndActiveRaft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\nslug: x\n---\n")
	runGit("init", "-b", "main")
	runGit("add", "-A")
	runGit("commit", "-m", "init")
	runGit("update-ref", "refs/remotes/origin/main", "HEAD")

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, nil, query.Options{
		Dir:    dir,
		Env:    os.Environ(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 || out.String() != "" {
		t.Fatalf("expected clean busy, got code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	// Add active raft on origin/main.
	write(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\nslug: active-one\nissues: [c0010]\n---\n")
	runGit("add", "-A")
	runGit("commit", "-m", "active raft")
	runGit("update-ref", "refs/remotes/origin/main", "HEAD")

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), nil, nil, query.Options{
		Dir:    dir,
		Env:    os.Environ(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 || !strings.Contains(out.String(), "raft R0010 is active") {
		t.Fatalf("expected active raft reported, got code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}
