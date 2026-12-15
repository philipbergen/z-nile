package migrate

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

// Rafts are converted as issues are, an existing slug is kept, and a file where an item's folder would be is no item.
func TestMigrate(t *testing.T) {
	t.Parallel()
	const root = ".trackers/z-nile/"
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":               "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		root + "rafts/R0005/R0005-a-raft.md": "---\nid: R0005\ntitle: Raft\n---\n",
		root + "issues/c0010/c0010-one.md":   "---\nid: c0010\ntitle: One\nslug: keep-me\n---\n",
		root + "issues/c0011":                "a file\n",
	})
	var out, said bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: c.Env, Stdout: &out, Stderr: &said}, nil, Deps{})
	if code != 0 || !strings.Contains(out.String(), "R0005-a-raft.md -> "+root+"rafts/R0005/R0005.md") || !strings.Contains(out.String(), "c0010/c0010.md") {
		t.Errorf("exit %d, %q, %q", code, out.String(), said.String())
	}
	raw, err := os.ReadFile(filepath.Join(c.Work, root+"issues/c0010/c0010.md"))
	if err != nil || !strings.Contains(string(raw), "slug: keep-me\n") {
		t.Errorf("existing slug was not kept: %q, %v", raw, err)
	}
}

// What it cannot convert it names and leaves, and it runs in a worktree alone.
func TestLeavesWhatItCannotJudge(t *testing.T) {
	t.Parallel()
	const root = ".trackers/z-nile/issues/"
	front := func(id string) string { return "---\nid: " + id + "\ntitle: One\n---\n" }
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":     "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		root + "c0010/c0010-a.md":  front("c0010"),
		root + "c0010/c0010.md":    front("c0010"),
		root + "c0011/c0011-a.md":  front("c0011"),
		root + "c0011/c0011-b.md":  front("c0011"),
		root + "c0012/c0099-a.md":  front("c0099"), // another item's document, so c0012 has none to convert
		root + "notes/notes-a.md":  front("c0013"),
		root + "c0014x/c0014-a.md": front("c0014"),
	})
	run := func(dir string) (int, string) {
		var out bytes.Buffer
		code := Run(context.Background(), guardutil.Env{RepoRoot: dir, Environ: c.Env, Stdout: &out, Stderr: &out}, nil, Deps{})
		return code, out.String()
	}
	want := root + "c0010: ambiguous documents: c0010-a.md\n" + root + "c0011: ambiguous documents: c0011-a.md, c0011-b.md\n"
	if code, said := run(c.Work); code != 1 || said != want || c.Git(c.Work, "status", "--porcelain") != "" {
		t.Errorf("exit %d, %q, want %q", code, said, want)
	}
	if code, said := run(c.Main); code != 1 || !strings.Contains(said, "migrate must run inside a worktree") {
		t.Errorf("in the main checkout: exit %d, %q", code, said)
	}
}
