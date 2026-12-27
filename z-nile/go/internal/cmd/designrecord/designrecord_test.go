package designrecord

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

var hex12Re = regexp.MustCompile(`^[0-9a-f]{12}$`)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeF(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunDesignRecordRefusalsAndHash(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	runGit(t, tmp, "init", "-q", "-b", "main")
	writeF(t, tmp, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeF(t, tmp, ".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\nslug: demo-one\nstatus: new-a\nraft: \ndesign: draft\n---\n\n## Design\nOne.\n")
	writeF(t, tmp, ".trackers/z-nile/issues/c0010/check.sh", "#!/usr/bin/env bash\n")
	runGit(t, tmp, "add", "-A")
	runGit(t, tmp, "commit", "-q", "-m", "seed")

	var out, errBuf bytes.Buffer
	opts := query.Options{Dir: tmp, Stdout: &out, Stderr: &errBuf}
	// Refuses non-issue IDs and extra args.
	if code := Run(context.Background(), []string{"R0010"}, nil, opts); code == 0 {
		t.Fatalf("expected non-zero for raft ID")
	}
	if code := Run(context.Background(), []string{"c0010", "extra"}, nil, opts); code == 0 {
		t.Fatalf("expected non-zero for extra arg")
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"c0010"}, nil, opts); code != 0 {
		t.Fatalf("Run failed: exit=%d stderr=%s", code, errBuf.String())
	}
	h := strings.TrimSpace(out.String())
	if !hex12Re.MatchString(h) {
		t.Fatalf("got %q, want 12 lowercase hex", h)
	}
}
