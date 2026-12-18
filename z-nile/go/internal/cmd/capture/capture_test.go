package capture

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

func TestCaptureReadsOriginalDoc(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	docPath := filepath.Join(dir, ".trackers/z-nile/issues/c0010/c0010.md")
	if err := os.MkdirAll(filepath.Dir(docPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755); err != nil {
		t.Fatalf("mkdir z-nile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile/projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatalf("projects: %v", err)
	}
	orig := "---\nid: c0010\nslug: cap-test\nstatus: new\n---\n# Original capture\n"
	if err := os.WriteFile(docPath, []byte(orig), 0o644); err != nil {
		t.Fatalf("write: %v", err)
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
	runGit("init", "-b", "main")
	runGit("add", "-A")
	runGit("commit", "-m", "tracker: new c0010")
	// Modify doc in second commit.
	if err := os.WriteFile(docPath, []byte(orig+"edited\n"), 0o644); err != nil {
		t.Fatalf("write edit: %v", err)
	}
	runGit("add", "-A")
	runGit("commit", "-m", "edit c0010")

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"c0010"}, nil, query.Options{
		Dir:    dir,
		Env:    os.Environ(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("capture failed: code=%d stderr=%q", code, errBuf.String())
	}
	got := out.String()
	if !strings.HasPrefix(got, "capture ") || !strings.Contains(got, "tracker: new c0010\n"+orig) {
		t.Fatalf("unexpected capture output:\n%s", got)
	}
	if strings.Contains(got, "edited") {
		t.Fatalf("capture should show original capture commit, not edited:\n%s", got)
	}
}

func TestCaptureUsageError(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"bad"}, nil, query.Options{
		Dir:    t.TempDir(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 || !strings.Contains(errBuf.String(), "usage: capture <id>") {
		t.Fatalf("expected usage error, got code=%d stderr=%q", code, errBuf.String())
	}
}
