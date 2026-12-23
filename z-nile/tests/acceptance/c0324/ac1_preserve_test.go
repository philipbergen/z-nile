// c0324 AC1: black-box check that `zn idea` preserves Decided lines, Scope decision lines, and carried-from
// notes from the starting issue's ## Problem section word for word, ignores lines inside code fences, passes
// them in the author prompt, and fails without writing files if any is missing from the new ## Problem (even
// when present in ## Solution or dropped during a revision round).
// SEQUESTERED: check.sh runs it as a command-line test from z-nile/go with C0324_TOP set.
package c0324_ac1_test

import (
	"encoding/json"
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

func c0324JSONResult(t *testing.T, result string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"type":    "result",
		"subtype": "success",
		"result":  result,
		"usage":   map[string]int{"input_tokens": 5, "output_tokens": 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

func c0324Write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func c0324ProblemBody(doc string) string {
	_, rest, ok := strings.Cut(doc, "\n## Problem\n")
	if !ok {
		return ""
	}
	if at := strings.Index(rest, "\n## "); at >= 0 {
		rest = rest[:at]
	}
	return rest
}

const (
	c0324DecidedLine = `Decided with the user (2026-11-08): "Commands refuse".`
	c0324ScopeLine   = `Scope decision (user, 2026-11-10): "Keep the CLI name"`
	c0324CarriedLine = `Carried from c0261 (Model tiers), retired on 2026-11-12.`
	c0324FencedLine  = `Decided with the user (2020-01-01): "Ignore fenced example".`
)

const c0324Models = `[dispatch]
stall_seconds = 60
tool_seconds = 60
[rounds]
idea = 2
[clis.claude]
light = { model = "claude-light", effort = "low" }
[activities.idea]
max_tokens = 1000
all = "light"
[activities.idea-challenge]
max_tokens = 1000
all = "light"
[activities.design]
max_tokens = 1000
all = "light"
[activities.design-review]
max_tokens = 1000
all = "light"
[activities.raft]
max_tokens = 1000
all = "light"
[activities.raft-review]
max_tokens = 1000
all = "light"
[activities.code]
max_tokens = 1000
all = "light"
[activities.final-review]
max_tokens = 1000
all = "light"
[activities.approve]
max_tokens = 1000
all = "light"
`

const c0324FakeClaude = `#!/bin/sh
if [ "$1" = "models" ]; then
  echo "claude-light"
  exit 0
fi
printf '%s\n---\n' "$*" >> "$FAKE_DIR/prompts.txt"
case "$*" in
*"Challenge this idea"*)
  cat "$FAKE_DIR/challenge.json"
  ;;
*"Revise the idea"*)
  cat "$FAKE_DIR/revise.json"
  ;;
*)
  cat "$FAKE_DIR/draft.json"
  ;;
esac
`

func c0324SetupIdeaFixture(t *testing.T) (wt, fakeDir, docPath string, env []string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		realGit = g
	} else if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wt = filepath.Join(base, "capture-c0001")
	fakeDir = filepath.Join(base, "fake")
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(fakeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	baseEnv := []string{
		"PATH=" + filepath.Dir(realGit) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"ZN_DISPATCH=",
		"ZN_PUBLISH_BROKER=",
		"ZN_CLI=claude",
		"FAKE_DIR=" + fakeDir,
	}
	if code, out := c0324Run(t, base, baseEnv, realGit, "init", "-q", "--bare", "-b", "main", origin); code != 0 {
		t.Fatalf("git init bare: %s", out)
	}
	if code, out := c0324Run(t, base, baseEnv, realGit, "init", "-q", "-b", "main", mainDir); code != 0 {
		t.Fatalf("git init main: %s", out)
	}
	if code, out := c0324Run(t, mainDir, baseEnv, realGit, "remote", "add", "origin", origin); code != 0 {
		t.Fatalf("git remote add: %s", out)
	}
	doc := strings.Join([]string{
		"---",
		"id: c0001",
		"type: chore",
		"title: Sample chore",
		"slug: sample-chore",
		"raft: ",
		"depends_on: []",
		"design: draft",
		"idea: unchallenged",
		"status: new-a-b-c",
		"---",
		"",
		"# c0001: Sample chore",
		"",
		"## Problem",
		"- Existing problem bullet.",
		c0324DecidedLine,
		c0324ScopeLine,
		c0324CarriedLine,
		"```md",
		c0324FencedLine,
		"```",
		"",
		"## Solution",
		"- Old solution.",
		"",
		"## Non-goals",
		"none",
		"",
		"## Open to the human",
		"none",
		"",
	}, "\n")
	c0324Write(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"tool\"\nroot = \".trackers/tool\"\n", 0o644)
	c0324Write(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"), "pickman_checking() { echo checking; }\n", 0o644)
	c0324Write(t, filepath.Join(mainDir, ".models.toml"), c0324Models, 0o644)
	c0324Write(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n", 0o644)
	c0324Write(t, filepath.Join(mainDir, ".trackers/tool/issues/c0001/c0001.md"), doc, 0o644)
	if code, out := c0324Run(t, mainDir, baseEnv, realGit, "add", "-A"); code != 0 {
		t.Fatalf("git add: %s", out)
	}
	if code, out := c0324Run(t, mainDir, baseEnv, realGit, "commit", "-qm", "seed"); code != 0 {
		t.Fatalf("git commit: %s", out)
	}
	if code, out := c0324Run(t, mainDir, baseEnv, realGit, "push", "-q", "-u", "origin", "main"); code != 0 {
		t.Fatalf("git push: %s", out)
	}
	if code, out := c0324Run(t, mainDir, baseEnv, realGit, "worktree", "add", "-q", "-b", "capture-c0001", wt, "origin/main"); code != 0 {
		t.Fatalf("git worktree add: %s", out)
	}
	c0324Write(t, filepath.Join(wt, ".cache/bin/claude"), c0324FakeClaude, 0o755)
	docPath = filepath.Join(wt, ".trackers/tool/issues/c0001/c0001.md")
	env = make([]string, len(baseEnv))
	copy(env, baseEnv)
	env[0] = "PATH=" + filepath.Join(wt, ".cache/bin") + string(os.PathListSeparator) + filepath.Dir(realGit) + string(os.PathListSeparator) + os.Getenv("PATH")
	env = append(env, "ZN_LAUNCHER_TOP="+wt, "ZN_CALLER_CWD="+wt)
	return wt, fakeDir, docPath, env
}

func TestC0324AC1_IdeaPreservesProblemLines(t *testing.T) {
	zn := c0324BuildZn(t)

	t.Run("keeps_lines_word_for_word", func(t *testing.T) {
		wt, fakeDir, docPath, env := c0324SetupIdeaFixture(t)
		draft := strings.Join([]string{
			"## Problem",
			"- Rewritten problem sentence.",
			c0324DecidedLine,
			c0324ScopeLine,
			c0324CarriedLine,
			"",
			"## Solution",
			"- Keep the preserved lines.",
			"",
			"## Non-goals",
			"- Leave other commands alone.",
		}, "\n")
		c0324Write(t, filepath.Join(fakeDir, "draft.json"), c0324JSONResult(t, draft), 0o644)
		c0324Write(t, filepath.Join(fakeDir, "challenge.json"), c0324JSONResult(t, "## Findings\nnone\n\n## Verdict\napprove\n"), 0o644)

		code, out := c0324Run(t, wt, env, zn, "idea", "c0001", "--text", "shorter rough note")
		if code != 0 {
			t.Fatalf("zn idea exited %d:\n%s", code, out)
		}
		prompts, err := os.ReadFile(filepath.Join(fakeDir, "prompts.txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{c0324DecidedLine, c0324ScopeLine, c0324CarriedLine} {
			if !strings.Contains(string(prompts), want) {
				t.Errorf("author prompt missing preserved line %q:\n%s", want, prompts)
			}
		}
		if strings.Contains(string(prompts), c0324FencedLine) {
			t.Errorf("author prompt should ignore fenced example %q:\n%s", c0324FencedLine, prompts)
		}
		raw, err := os.ReadFile(docPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "\nidea: challenged\n") {
			t.Fatalf("expected idea: challenged:\n%s", raw)
		}
		prob := c0324ProblemBody(string(raw))
		for _, want := range []string{c0324DecidedLine, c0324ScopeLine, c0324CarriedLine} {
			if !strings.Contains("\n"+prob, "\n"+want+"\n") {
				t.Errorf("## Problem missing verbatim line %q:\n%s", want, prob)
			}
		}
		if strings.Contains(prob, c0324FencedLine) {
			t.Errorf("## Problem unexpectedly kept fenced line %q:\n%s", c0324FencedLine, prob)
		}
	})

	t.Run("fails_when_moved_to_solution", func(t *testing.T) {
		wt, fakeDir, docPath, env := c0324SetupIdeaFixture(t)
		before, err := os.ReadFile(docPath)
		if err != nil {
			t.Fatal(err)
		}
		draft := strings.Join([]string{
			"## Problem",
			"- Rewritten problem sentence.",
			c0324ScopeLine,
			c0324CarriedLine,
			"",
			"## Solution",
			"- Keep the preserved lines.",
			c0324DecidedLine,
			"",
			"## Non-goals",
			"- Leave other commands alone.",
		}, "\n")
		c0324Write(t, filepath.Join(fakeDir, "draft.json"), c0324JSONResult(t, draft), 0o644)
		c0324Write(t, filepath.Join(fakeDir, "challenge.json"), c0324JSONResult(t, "## Findings\nnone\n\n## Verdict\napprove\n"), 0o644)

		code, out := c0324Run(t, wt, env, zn, "idea", "c0001")
		if code == 0 {
			t.Fatalf("expected zn idea to fail when Decided line moved to ## Solution; got exit 0:\n%s", out)
		}
		if !strings.Contains(out, c0324DecidedLine) || !strings.Contains(out, "Problem") {
			t.Errorf("expected refusal naming missing line and ## Problem, got:\n%s", out)
		}
		after, err := os.ReadFile(docPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != string(before) {
			t.Errorf("ticket document changed on failed run:\n%s", after)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(docPath), "idea-review-001.md")); !os.IsNotExist(err) {
			t.Errorf("idea-review-001.md should not exist after failed run")
		}
	})

	t.Run("fails_when_dropped_in_revision", func(t *testing.T) {
		wt, fakeDir, docPath, env := c0324SetupIdeaFixture(t)
		before, err := os.ReadFile(docPath)
		if err != nil {
			t.Fatal(err)
		}
		goodDraft := strings.Join([]string{
			"## Problem",
			"- Rewritten problem sentence.",
			c0324DecidedLine,
			c0324ScopeLine,
			c0324CarriedLine,
			"",
			"## Solution",
			"- Keep the preserved lines.",
			"",
			"## Non-goals",
			"- Leave other commands alone.",
		}, "\n")
		badRevise := strings.Join([]string{
			"## Problem",
			"- Revised problem sentence.",
			c0324DecidedLine,
			c0324ScopeLine,
			"",
			"## Solution",
			"- Keep the preserved lines.",
			"",
			"## Non-goals",
			"- Leave other commands alone.",
			"",
			"## Answers",
			"- F1: revised",
		}, "\n")
		c0324Write(t, filepath.Join(fakeDir, "draft.json"), c0324JSONResult(t, goodDraft), 0o644)
		c0324Write(t, filepath.Join(fakeDir, "challenge.json"), c0324JSONResult(t, "## Findings\n- F1: Clarify outcome.\n\n## Verdict\nrevise\n"), 0o644)
		c0324Write(t, filepath.Join(fakeDir, "revise.json"), c0324JSONResult(t, badRevise), 0o644)

		code, out := c0324Run(t, wt, env, zn, "idea", "c0001")
		if code == 0 {
			t.Fatalf("expected zn idea to fail when revision dropped carried-from line; got exit 0:\n%s", out)
		}
		if !strings.Contains(out, c0324CarriedLine) || !strings.Contains(out, "Problem") {
			t.Errorf("expected refusal naming missing line and ## Problem, got:\n%s", out)
		}
		after, err := os.ReadFile(docPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != string(before) {
			t.Errorf("ticket document changed on failed revision:\n%s", after)
		}
		for _, name := range []string{"idea-review-001.md", "idea-refute-001.md"} {
			if _, err := os.Stat(filepath.Join(filepath.Dir(docPath), name)); !os.IsNotExist(err) {
				t.Errorf("%s should not exist after failed revision", name)
			}
		}
	})
}
