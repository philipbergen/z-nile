package idutil_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/idutil"
	"znile/internal/gittest"
)

func TestRule17_CompactLeavesEvalsUnchanged(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command(gittest.RealGit(t), args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=F", "GIT_AUTHOR_EMAIL=f@example.invalid",
			"GIT_COMMITTER_NAME=F", "GIT_COMMITTER_EMAIL=f@example.invalid",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	put := func(rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	text := "capture: f9101\nsee tests/" + "acceptance/f9101/x.spec.luau and d9102\n"
	run("init", "-q", "-b", "main")
	put("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	put(".trackers/z-nile/issues/f9101/f9101.md", "---\nid: f9101\n---\n")
	put("z-nile/evals/demo/cases/c1/input.md", text)
	put("z-nile/evals/demo/cases/c1/notes.md", text)
	put("z-nile/other.md", text)
	run("add", "-A")
	run("commit", "-q", "-m", "fixture")

	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "PATH=") {
			env = append(env, kv)
		}
	}
	env = append(env, "PATH="+gittest.CleanPath())
	if err := idutil.Apply(context.Background(), root, env, map[string]string{"f9101": "f9001", "d9102": "d9002"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"z-nile/evals/demo/cases/c1/input.md", "z-nile/evals/demo/cases/c1/notes.md"} {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != text {
			t.Fatalf("compaction rewrote %s: %q", rel, got)
		}
	}
	other, err := os.ReadFile(filepath.Join(root, "z-nile", "other.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(other) == text {
		t.Fatalf("expected non-eval file to be rewritten: %q", other)
	}
}
