package stack

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"znile/internal/cmd/query"
)

func TestStackOrderAndRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", p, err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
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
	write(".trackers/z-nile/rafts/active/R0010/R0010.md", `---
id: R0010
slug: demo-raft
type: chore
status: active-a-b-c
issues: [c0010, c0020]
---
## Order & dependencies
1. c0010
2. c0020
`)
	write(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\nslug: one\ntitle: First\nraft: R0010\n---\n")
	write(".trackers/z-nile/issues/active/c0020/c0020.md", "---\nid: c0020\nslug: two\ntitle: Second\nraft: R0010\ndepends_on: [c0010]\n---\n")
	runGit("init", "-b", "main")
	runGit("add", "-A")
	runGit("commit", "-m", "init")

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"R0010"}, nil, query.Options{
		Dir:    dir,
		Env:    os.Environ(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("stack failed: code=%d stderr=%q", code, errBuf.String())
	}
	want := "R0010\n1 R0010/1/c0010 c0010 missing -\n2 R0010/2/c0020 c0020 missing -\n"
	if out.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}
