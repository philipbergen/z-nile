// c0324 AC2: black-box check that worktree `zn land` accepts a challenged idea's files (`idea: unchallenged` ->
// `challenged`, `risk:`, `idea-review-001.md`, `idea-refute-001.md`, `guesses.md`) and records capture spend on
// `refs/zn/state/spend` (zero `spend.d/` files on main), while continuing to refuse a spend-only change with no
// issue document in the diff.
// SEQUESTERED: check.sh runs it as a command-line test from z-nile/go with C0324_TOP set.
package c0324_ac2_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func c0324BuildZn(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0324_TOP")
	if top == "" {
		t.Fatal("C0324_TOP is not set")
	}
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./cmd/zn failed: %v\n%s", err, out)
	}
	return bin
}

func c0324Run(t *testing.T, dir string, env []string, name string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), string(out)
		}
		t.Fatalf("%s %v failed to start: %v\n%s", name, args, err, out)
	}
	return 0, string(out)
}

func c0324Write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestC0324AC2_LandAcceptsChallengedIdeaAndSpend(t *testing.T) {
	zn := c0324BuildZn(t)
	realGit, err := exec.LookPath("git")
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		realGit = g
	} else if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wt := filepath.Join(base, "capture-idea-c0001")
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + filepath.Dir(realGit) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_LAND_GATE=true",
		"ZN_DISPATCH=",
		"ZN_PUBLISH_BROKER=",
		"ZN_LAUNCHER_TOP=" + wt,
		"ZN_CALLER_CWD=" + wt,
	}
	if code, out := c0324Run(t, base, env, realGit, "init", "-q", "--bare", "-b", "main", origin); code != 0 {
		t.Fatalf("git init bare: %s", out)
	}
	if code, out := c0324Run(t, base, env, realGit, "init", "-q", "-b", "main", mainDir); code != 0 {
		t.Fatalf("git init main: %s", out)
	}
	if code, out := c0324Run(t, mainDir, env, realGit, "remote", "add", "origin", origin); code != 0 {
		t.Fatalf("git remote add: %s", out)
	}
	const itemRel = ".trackers/z-nile/issues/c0001"
	stub := "---\nid: c0001\ntype: chore\ntitle: Stub\nslug: stub\nraft: \ndepends_on: []\ndesign: draft\nidea: unchallenged\nstatus: new-a-b-c\n---\n\n# c0001: Stub\n\n## Problem\nrough\n"
	c0324Write(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	c0324Write(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"), "pickman_guarded() { echo unguarded; }\n")
	c0324Write(t, filepath.Join(mainDir, ".models.toml"), "[rounds]\nidea = 2\n")
	c0324Write(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n")
	c0324Write(t, filepath.Join(mainDir, itemRel, "c0001.md"), stub)
	if code, out := c0324Run(t, mainDir, env, realGit, "add", "-A"); code != 0 {
		t.Fatalf("git add: %s", out)
	}
	if code, out := c0324Run(t, mainDir, env, realGit, "commit", "-qm", "seed"); code != 0 {
		t.Fatalf("git commit: %s", out)
	}
	if code, out := c0324Run(t, mainDir, env, realGit, "push", "-q", "-u", "origin", "main"); code != 0 {
		t.Fatalf("git push: %s", out)
	}
	if code, out := c0324Run(t, mainDir, env, realGit, "worktree", "add", "-q", "-b", "capture-idea-c0001", wt, "origin/main"); code != 0 {
		t.Fatalf("git worktree add: %s", out)
	}

	challenged := "---\nid: c0001\ntype: chore\ntitle: Stub\nslug: stub\nraft: \ndepends_on: []\ndesign: draft\nrisk: normal\nidea: challenged\nstatus: new-a-b-c\n---\n\n# c0001: Stub\n\n## Problem\n- Something is missing.\n\n## Solution\n- Add it.\n\n## Steelman\nPremise: none found\n\n## Non-goals\nnone\n"
	c0324Write(t, filepath.Join(wt, itemRel, "c0001.md"), challenged)
	c0324Write(t, filepath.Join(wt, itemRel, "idea-review-001.md"), "# Idea review 001\n\n## Findings\n- F1: Clarify.\n\n## Verdict\nrevise\n")
	c0324Write(t, filepath.Join(wt, itemRel, "idea-refute-001.md"), "# Idea refute 001\n\n- F1: revised\n")
	c0324Write(t, filepath.Join(wt, itemRel, "guesses.md"), "# guesses\n- G1 (design, 2026-12-21): risk of c0001 Chose: normal Why: small chore\n")
	if code, out := c0324Run(t, wt, env, realGit, "add", "-A"); code != 0 {
		t.Fatalf("git add capture: %s", out)
	}
	if code, out := c0324Run(t, wt, env, realGit, "commit", "-qm", "tracker: new c0001 Stub"); code != 0 {
		t.Fatalf("git commit capture: %s", out)
	}

	code, out := c0324Run(t, wt, env, zn, "land")
	if code != 0 {
		t.Fatalf("zn land rejected challenged idea (exit %d):\n%s", code, out)
	}
	for _, want := range []string{"c0001.md", "idea-review-001.md", "idea-refute-001.md", "guesses.md"} {
		if c, shown := c0324Run(t, origin, env, realGit, "show", "main:"+itemRel+"/"+want); c != 0 {
			t.Errorf("origin/main missing %s: %s", want, shown)
		}
	}
	if _, files := c0324Run(t, origin, env, realGit, "ls-tree", "-r", "--name-only", "main", itemRel+"/spend.d"); strings.TrimSpace(files) != "" {
		t.Errorf("unexpected spend.d files on origin/main: %s", files)
	}

	// Spend-only follow-up without c0001.md remains refused.
	c0324Write(t, filepath.Join(wt, itemRel, "spend.d/host.tsv"), "row\n")
	if code, out := c0324Run(t, wt, env, realGit, "add", "-A"); code != 0 {
		t.Fatalf("git add spend-only: %s", out)
	}
	if code, out := c0324Run(t, wt, env, realGit, "commit", "-qm", "tracker: spend only"); code != 0 {
		t.Fatalf("git commit spend-only: %s", out)
	}
	code, out = c0324Run(t, wt, env, zn, "land")
	if code == 0 || !strings.Contains(out, "belongs to an issue document this land changes") {
		t.Fatalf("expected spend-only zn land refusal, got exit %d:\n%s", code, out)
	}
}
