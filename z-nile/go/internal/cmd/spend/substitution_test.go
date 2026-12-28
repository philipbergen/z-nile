package spend

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestSubstitutionNoteForCodeReviewVsRefute(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	tomlText := `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }
[clis.grok]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
all = "light"
[activities.design-review]
max_tokens = 3000000
all = "light"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "light"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "light"
`
	consent := "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n" +
		"2026-12-27T09:00:00Z\tTester\tgrok\twriting\theavy\tgrok-4.7-high\tyes\n" +
		"2026-12-27T09:00:00Z\tTester\tgrok\treview\theavy\tgrok-4.7-high\tyes\n"
	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/next", "issue 20 a-b-c\nraft 2 d-e-f\n")
	writeFile(".models.toml", tomlText)
	writeFile(guardutil.ConsentFile, consent)
	writeFile(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: Demo\nslug: demo\nissues: [f0010]\nrisk: risky\n---\n# R0010\n")
	writeFile(".trackers/z-nile/issues/active/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Demo\nslug: demo\nraft: R0010\nrisk: risky\n---\n# f0010\n")

	realGit := gittest.RealGit(t)
	run := func(args ...string) {
		t.Helper()
		c := exec.Command(realGit, args...)
		c.Dir = repo
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	run("add", "-A")
	run("commit", "-q", "-m", "seed")
	run("update-ref", "refs/remotes/origin/main", "HEAD")

	tr, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	raftItem, err := tr.Get("R0010")
	if err != nil {
		t.Fatal(err)
	}
	env := guardutil.Env{RepoRoot: repo, Environ: []string{"ZN_CLI=grok", "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"}}
	envMap := map[string]string{"ZN_CLI": "grok"}

	revNote, err := substitutionNoteFor(context.Background(), env, tr, "R0010", "code-review", "final-review-001", "", envMap, raftItem, nil)
	if err != nil || revNote != "" {
		t.Fatalf("final-review-001 must not be marked substituted, got note=%q err=%v", revNote, err)
	}
	refNote, err := substitutionNoteFor(context.Background(), env, tr, "R0010", "code-review", "final-refute-001", "", envMap, raftItem, nil)
	if err != nil || !strings.Contains(refNote, "(substituted: grok-4.7-high for heavy via light)") {
		t.Fatalf("final-refute-001 expected substitution note, got note=%q err=%v", refNote, err)
	}
}
