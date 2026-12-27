package c0314_acceptance_test

// Black-box acceptance tests for c0314:
// - AC1: `./zn approve` applies the same open-list rule as `./zn ready` and `./zn status <id> prepared`
//   across the prep worktree, origin/main plumbing, origin/<layer> plumbing, and batch paths.
// - AC2: refute answer lines carrying a heading severity tag (e.g. `- F1 [high]: fixed: ...`) are read
//   as the answer to their finding across rounds, status prepared, and approve, while severity checks
//   still come from the review heading and malformed/colliding lines remain unmatched.
// Runs only the compiled Go `zn` binary against throwaway temp repositories with bare local origins.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	builtDir  string
	builtZn   string
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		_ = os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repo root from %s", wd)
		}
		dir = parent
	}
}

func znBin(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		builtDir, buildErr = os.MkdirTemp("", "c0314-zn-*")
		if buildErr != nil {
			return
		}
		builtZn = filepath.Join(builtDir, "zn")
		cmd := exec.Command("go", "build", "-o", builtZn, "./cmd/zn")
		cmd.Dir = filepath.Join(repoRoot(t), "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w: %s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatalf("%v", buildErr)
	}
	return builtZn
}

func cleanPath(p string) string {
	parts := filepath.SplitList(p)
	out := make([]string, 0, len(parts))
	for _, d := range parts {
		norm := filepath.ToSlash(filepath.Clean(d))
		if norm == "z-nile/bin" || strings.HasSuffix(norm, "/z-nile/bin") {
			continue
		}
		out = append(out, d)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func realGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, d := range filepath.SplitList(cleanPath(os.Getenv("PATH"))) {
		cand := filepath.Join(d, "git")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("git not found on cleaned PATH")
	return ""
}

func fixtureEnv(extra ...string) []string {
	drop := map[string]bool{
		"ZN_TOP":                      true,
		"ZN_CWD":                      true,
		"ZN_LAUNCHER_TOP":             true,
		"ZN_GO_BIN":                   true,
		"ZN_PREBUILT_ZN":              true,
		"ZN_LIVE":                     true,
		"ZN_LIVE_DIR":                 true,
		"ZN_LIVE_ROOT":                true,
		"ZN_LIVE_BIN":                 true,
		"ZN_REAL_GIT":                 true,
		"ZN_REAL_GH":                  true,
		"ZN_STAGE_DIR":                true,
		"ZN_STAGE_ROOT":               true,
		"ZN_DISPATCH":                 true,
		"ZN_DISPATCH_DIR":             true,
		"ZN_DISPATCH_HOME":            true,
		"ZN_DISPATCH_CLI":             true,
		"ZN_PUBLISH_BROKER":           true,
		"ZN_PUBLISH_TOKEN":            true,
		"ZN_AGENT_GH_TOKEN":           true,
		"ZN_APPROVE_SESSION":          true,
		"ZN_APPROVE_RUN":              true,
		"ZN_HEADLESS":                 true,
		"ZN_CLI":                      true,
		"PICKMAN_PUBLISH":             true,
		"CLAUDECODE":                  true,
		"AI_AGENT":                    true,
		"CLAUDE_CODE_SESSION_ID":      true,
		"CURSOR_AGENT":                true,
		"GROK_SESSION_ID":             true,
		"KIMI_SESSION_ID":             true,
		"KIMI_CODE_SESSION_ID":        true,
		"ANTIGRAVITY_AGENT":           true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"ANTIGRAVITY_SOURCE_METADATA": true,
		"GIT_CONFIG_GLOBAL":           true,
		"GIT_CONFIG_NOSYSTEM":         true,
		"GIT_CONFIG_COUNT":            true,
		"GIT_DIR":                     true,
		"GIT_WORK_TREE":               true,
		"GIT_INDEX_FILE":              true,
		"GIT_COMMON_DIR":              true,
		"GIT_CEILING_DIRECTORIES":     true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+8)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || drop[k] || strings.HasPrefix(k, "GIT_CONFIG_KEY_") || strings.HasPrefix(k, "GIT_CONFIG_VALUE_") {
			continue
		}
		if k == "PATH" {
			out = append(out, "PATH="+cleanPath(v))
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"GOTELEMETRY=off",
		"ZN_LIVE=off",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Owner",
		"GIT_AUTHOR_EMAIL=owner@example.invalid",
		"GIT_COMMITTER_NAME=Owner",
		"GIT_COMMITTER_EMAIL=owner@example.invalid",
	)
	return append(out, extra...)
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGit(t), args...)
	cmd.Dir = dir
	cmd.Env = fixtureEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v: %s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

type fixture struct {
	base   string
	origin string
	main   string
	zn     string
	git    string
}

func newFixture(t *testing.T, seed map[string]string) fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("evalsymlinks: %v", err)
	}
	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	f := fixture{base: base, origin: origin, main: mainDir, zn: znBin(t), git: realGit(t)}
	writeFile(t, mainDir, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\nlessons_harvest = \"suspended\"\n")
	writeFile(t, mainDir, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, mainDir, ".trackers/next", "issue 100 alpha-beta-gamma\nraft 100 delta-epsilon-zeta\n")
	writeFile(t, mainDir, "z-nile/lib/ac.sh", "#!/usr/bin/env bash\ncheck() { :; }\nfinish() { :; }\n")
	fenceRaw, err := os.ReadFile(filepath.Join(repoRoot(t), "z-nile", "lib", "fence.sh"))
	if err != nil {
		t.Fatalf("read z-nile/lib/fence.sh: %v", err)
	}
	writeFile(t, mainDir, "z-nile/lib/fence.sh", string(fenceRaw))
	for rel, content := range seed {
		writeFile(t, mainDir, rel, content)
	}
	runGit(t, mainDir, "init", "-q", "-b", "main")
	runGit(t, mainDir, "config", "user.name", "Owner")
	runGit(t, mainDir, "config", "user.email", "owner@example.invalid")
	runGit(t, mainDir, "add", "-A")
	runGit(t, mainDir, "commit", "-qm", "seed")
	runGit(t, base, "clone", "--bare", "-q", mainDir, origin)
	runGit(t, mainDir, "remote", "add", "origin", origin)
	runGit(t, mainDir, "fetch", "-q", "origin", "main")
	return f
}

func (f fixture) runZn(t *testing.T, cwd string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(f.zn, args...)
	cmd.Dir = cwd
	cmd.Env = fixtureEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec zn %v: %v", args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func (f fixture) writeExplainer(t *testing.T, cwd, id string) {
	t.Helper()
	_, out, errOut := f.runZn(t, cwd, "explain", id)
	var rel, hash string
	for _, line := range strings.Split(out+errOut, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "explainer "); ok {
			rel = strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "contract "); ok {
			hash = strings.TrimSpace(v)
		}
	}
	if rel == "" || hash == "" {
		t.Fatalf("explain %s did not report explainer path and contract hash:\nstdout=%s\nstderr=%s", id, out, errOut)
	}
	html := `<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="` + hash + `"><title>` + id + `</title></head><body>` +
		`<section id="idea"><p>Plain words.</p></section>` +
		`<section id="before"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="20" height="20"/></svg></section>` +
		`<section id="changes"><ul><li><code>z-nile/go/internal/trackerfmt/rounds.go</code></li></ul></section>` +
		`<section id="after"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="60" height="20"/></svg></section>` +
		`<section id="choices"><div class="choice"><h3>One</h3><ul class="pros"><li>Good.</li></ul><ul class="cons"><li>Cost.</li></ul></div></section>` +
		`</body></html>` + "\n"
	writeFile(t, cwd, rel, html)
}

func (f fixture) runApproveTTY(t *testing.T, cwd string, args ...string) (int, string) {
	t.Helper()
	stubs := filepath.Join(f.base, "stubs")
	for _, name := range []string{"open", "xdg-open"} {
		p := filepath.Join(stubs, name)
		if _, err := os.Stat(p); err != nil {
			writeFile(t, stubs, name, "#!/bin/sh\nexit 0\n")
			_ = os.Chmod(p, 0o755)
		}
	}
	quoted := make([]string, 0, len(args)+2)
	quoted = append(quoted, shellQuote(f.zn), "approve")
	for _, a := range args {
		quoted = append(quoted, shellQuote(a))
	}
	script := strings.Join(quoted, " ") + `; printf '\nzn-exit=%d\n' $?`
	cmd := exec.Command("sh", "-c", "yes y | script -q /dev/null sh -c "+shellQuote(script))
	cmd.Dir = cwd
	env := fixtureEnv()
	for i, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			env[i] = "PATH=" + stubs + string(os.PathListSeparator) + v
			break
		}
	}
	cmd.Env = env
	out, _ := cmd.CombinedOutput()
	text := string(out)
	idx := strings.LastIndex(text, "zn-exit=")
	if idx < 0 {
		t.Fatalf("missing zn-exit marker in approve output:\n%s", text)
	}
	tail := strings.TrimSpace(text[idx+len("zn-exit="):])
	code := 1
	fmt.Sscanf(tail, "%d", &code)
	return code, text
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func issueDoc(id, slug, raft, design, extraFront, openBody string) string {
	open := ""
	if openBody != "" {
		open = "\n## Open to the human\n" + openBody + "\n"
	}
	return fmt.Sprintf(`---
id: %s
type: chore
title: Test %s
slug: %s
raft: %s
depends_on: []
emergent: false
risk: normal
design: %s
created: 2026-12-01
%s---

# %s: Test %s

## Problem
Test problem.

## Non-goals
- None.

## Solution
Test solution.

## Steelman
Simpler: do the minimal fix.

## Design
Rule: keep open-list checks consistent.

### Scalability
O(1) per review file.

### Maintainability
Uses trackerfmt directly.

### Usability
Refuses with exact rule.

### Touched modules
- `+"`z-nile/go/internal/trackerfmt/rounds.go`"+`

### Affected specs
- none

## Unknowns & experiments
- None.

## Regression guard
Overrides: none

## Test plan
- openlist_test.go :: test -> AC1
Mutants: mutants.md

## Acceptance criteria
### Checked
- AC1: ok

## Implementation steps
- Step 1: update parser.
%s`, id, id, slug, raft, design, extraFront, id, id, open)
}

func trivialCheck() string {
	return "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
}

func (f fixture) originHasFile(t *testing.T, ref, path string) bool {
	t.Helper()
	cmd := exec.Command(f.git, "cat-file", "-e", ref+":"+path)
	cmd.Dir = f.origin
	cmd.Env = fixtureEnv()
	return cmd.Run() == nil
}

// TestC0314AC1_ApproveAppliesOpenProblem pins AC1 across prep worktree, origin/main plumbing,
// origin/<layer> plumbing, and batch approval paths.
func TestC0314AC1_ApproveAppliesOpenProblem(t *testing.T) {
	t.Parallel()

	t.Run("prep worktree", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, map[string]string{
			".trackers/z-nile/issues/c0010/c0010.md": issueDoc("c0010", "alpha", "", "draft", "", ""),
			".trackers/z-nile/issues/c0010/check.sh": trivialCheck(),
		})
		wt := filepath.Join(f.main, ".worktree", "prep-alpha")
		runGit(t, f.main, "worktree", "add", "-q", "-b", "prep-alpha", wt, "origin/main")
		writeFile(t, wt, ".trackers/z-nile/issues/c0010/c0010.md", issueDoc("c0010", "alpha", "", "ready", "", ""))
		writeFile(t, wt, ".trackers/z-nile/issues/c0010/design-review-001.md",
			"# Design review 001\n\n### F1 [high] Bad\n### F2 [medium] Med\n\nVerdict: revise\n")
		writeFile(t, wt, ".trackers/z-nile/issues/c0010/design-refute-001.md",
			"- F1: fixed abc; consequences: none\n- F2: refuted: ok\n")
		runGit(t, wt, "add", "-A")
		runGit(t, wt, "commit", "-qm", "prep with unruled refuted finding")

		code, out := f.runApproveTTY(t, f.main, "c0010")
		want := "c0010: open to the human (F2): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):"
		if code == 0 || !strings.Contains(out, want) {
			t.Fatalf("prep worktree approve should refuse with %q, got exit=%d:\n%s", want, code, out)
		}
		if _, err := os.Stat(filepath.Join(wt, ".trackers/z-nile/issues/c0010/approval.md")); err == nil {
			t.Fatal("approval.md must not be written when open-list check refuses")
		}

		// Positive control: ruling F2 lets approve succeed.
		writeFile(t, wt, ".trackers/z-nile/issues/c0010/c0010.md",
			issueDoc("c0010", "alpha", "", "ready", "", "- F2: Med. Ruled (user, 2026-12-01): accepted"))
		f.writeExplainer(t, wt, "c0010")
		runGit(t, wt, "add", "-A")
		runGit(t, wt, "commit", "-qm", "rule F2")
		code, out = f.runApproveTTY(t, f.main, "c0010")
		if code != 0 {
			t.Fatalf("prep worktree approve should succeed after ruling F2, got exit=%d:\n%s", code, out)
		}
		if _, err := os.Stat(filepath.Join(wt, ".trackers/z-nile/issues/c0010/approval.md")); err != nil {
			t.Fatalf("expected approval.md after ruling F2: %v", err)
		}
	})

	t.Run("origin main plumbing", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, map[string]string{
			".trackers/z-nile/issues/c0011/c0011.md":             issueDoc("c0011", "beta", "", "ready", "", ""),
			".trackers/z-nile/issues/c0011/check.sh":             trivialCheck(),
			".trackers/z-nile/issues/c0011/design-review-001.md": "# Design review 001\n\n### F1 [high] Bad\n\nVerdict: revise\n",
		})
		code, out := f.runApproveTTY(t, f.main, "c0011")
		want := "c0011: open to the human (F1): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):"
		if code == 0 || !strings.Contains(out, want) {
			t.Fatalf("origin/main approve should refuse with %q, got exit=%d:\n%s", want, code, out)
		}
		if f.originHasFile(t, "main", ".trackers/z-nile/issues/c0011/approval.md") {
			t.Fatal("origin/main must not receive approval.md when open-list check refuses")
		}

		// Positive control: ruling F1 on origin/main lets approve succeed.
		writeFile(t, f.main, ".trackers/z-nile/issues/c0011/c0011.md",
			issueDoc("c0011", "beta", "", "ready", "", "- F1: Bad. Ruled (user, 2026-12-01): accepted"))
		f.writeExplainer(t, f.main, "c0011")
		runGit(t, f.main, "add", "-A")
		runGit(t, f.main, "commit", "-qm", "rule F1 on main")
		runGit(t, f.main, "push", "-q", "origin", "main")
		runGit(t, f.main, "fetch", "-q", "origin", "main")
		code, out = f.runApproveTTY(t, f.main, "c0011")
		if code != 0 {
			t.Fatalf("origin/main approve should succeed after ruling F1, got exit=%d:\n%s", code, out)
		}
		if !f.originHasFile(t, "main", ".trackers/z-nile/issues/c0011/approval.md") {
			t.Fatal("expected approval.md on origin/main after ruling F1")
		}
	})

	t.Run("origin layer plumbing", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, map[string]string{
			".trackers/z-nile/rafts/active/R0010/R0010.md":              "---\nid: R0010\ntype: chore\ntitle: Raft\nslug: raft\nissues: [c0012]\ndesign: ready\nstatus: active-quiet-copper-falcon\n---\n",
			".trackers/z-nile/issues/active/c0012/c0012.md":             issueDoc("c0012", "gamma", "R0010", "ready", "status: active-quiet-copper-falcon\n", ""),
			".trackers/z-nile/issues/active/c0012/check.sh":             trivialCheck(),
			".trackers/z-nile/issues/active/c0012/design-review-001.md": "# Design review 001\n\n### F1 [high] Bad\n\nVerdict: revise\n",
		})
		runGit(t, f.main, "push", "-q", "origin", "main:refs/heads/R0010/1/c0012")
		runGit(t, f.main, "fetch", "-q", "origin", "refs/heads/R0010/1/c0012:refs/remotes/origin/R0010/1/c0012")

		code, out := f.runApproveTTY(t, f.main, "c0012")
		want := "c0012: open to the human (F1): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):"
		if code == 0 || !strings.Contains(out, want) {
			t.Fatalf("origin/<layer> approve should refuse with %q, got exit=%d:\n%s", want, code, out)
		}
		if f.originHasFile(t, "refs/heads/R0010/1/c0012", ".trackers/z-nile/issues/active/c0012/approval.md") {
			t.Fatal("origin layer must not receive approval.md when open-list check refuses")
		}
	})

	t.Run("batch approval", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, map[string]string{
			".trackers/z-nile/issues/c0013/c0013.md":             issueDoc("c0013", "delta", "", "ready", "", ""),
			".trackers/z-nile/issues/c0013/check.sh":             trivialCheck(),
			".trackers/z-nile/issues/c0014/c0014.md":             issueDoc("c0014", "epsilon", "", "ready", "", ""),
			".trackers/z-nile/issues/c0014/check.sh":             trivialCheck(),
			".trackers/z-nile/issues/c0014/design-review-001.md": "# Design review 001\n\n### F1 [high] Bad\n\nVerdict: revise\n",
		})
		code, out := f.runApproveTTY(t, f.main, "c0013", "c0014")
		want := "c0014: open to the human (F1): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):"
		if code == 0 || !strings.Contains(out, want) {
			t.Fatalf("batch approve should refuse c0014 with %q, got exit=%d:\n%s", want, code, out)
		}
		if f.originHasFile(t, "main", ".trackers/z-nile/issues/c0014/approval.md") {
			t.Fatal("origin/main must not receive approval.md for c0014 when open-list check refuses")
		}
	})
}

// TestC0314AC2_TaggedRefuteLinesParsed pins AC2 across rounds, status prepared, and approve.
func TestC0314AC2_TaggedRefuteLinesParsed(t *testing.T) {
	t.Parallel()

	t.Run("tagged fixed accepted across rounds, status prepared, and approve", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, map[string]string{
			".trackers/z-nile/issues/c0020/c0020.md": issueDoc("c0020", "tagged", "", "draft", "", ""),
			".trackers/z-nile/issues/c0020/check.sh": trivialCheck(),
		})
		if code, out, errOut := f.runZn(t, f.main, "status", "c0020", "preparing"); code != 0 {
			t.Fatalf("status preparing failed: exit=%d out=%q err=%q", code, out, errOut)
		}
		wt := filepath.Join(f.main, ".worktree", "prep-tagged")
		runGit(t, f.main, "worktree", "add", "-q", "-b", "prep-tagged", wt, "origin/main")
		writeFile(t, wt, ".trackers/z-nile/issues/c0020/c0020.md", issueDoc("c0020", "tagged", "", "ready", "", ""))
		writeFile(t, wt, ".trackers/z-nile/issues/c0020/design-review-001.md",
			"# Design review 001\n\n### F1 [high] Bad\n### F2 [medium] Med\n### F3 [low] Low\n\nVerdict: revise\n")
		writeFile(t, wt, ".trackers/z-nile/issues/c0020/design-refute-001.md",
			"- F1 [high]: fixed: a; consequences: none\n- F2 [medium]: fixed: b; consequences: none\n- F3 [low]: fixed: c; consequences: none\n")
		runGit(t, wt, "add", "-A")
		runGit(t, wt, "commit", "-qm", "tagged fixed answers")

		code, out, errOut := f.runZn(t, wt, "rounds", "c0020", "--kind", "design")
		if code != 0 || !strings.Contains(out, "round 1 answered") || strings.Contains(out, "answer design-review-001.md") {
			t.Fatalf("rounds should treat tagged fixed answers as answered, got exit=%d out=%q err=%q", code, out, errOut)
		}
		rc, recOut, recErr := f.runZn(t, wt, "design-record", "c0020")
		if rc != 0 {
			t.Fatalf("design-record failed: exit=%d out=%q err=%q", rc, recOut, recErr)
		}
		writeFile(t, wt, ".trackers/z-nile/issues/c0020/design-review-002.md",
			"# Design review 002\n\nVerdict: approve\nDesign record: "+strings.TrimSpace(recOut)+"\n")
		if code, out, errOut = f.runZn(t, wt, "status", "c0020", "prepared"); code != 0 || strings.Contains(out+errOut, "open to the human") {
			t.Fatalf("status prepared should accept tagged fixed answers, got exit=%d out=%q err=%q", code, out, errOut)
		}
		f.writeExplainer(t, wt, "c0020")
		runGit(t, wt, "add", "-A")
		runGit(t, wt, "commit", "-qm", "prepared")
		acode, aout := f.runApproveTTY(t, f.main, "c0020")
		if acode != 0 || strings.Contains(aout, "open to the human") {
			t.Fatalf("approve should accept tagged fixed answers, got exit=%d:\n%s", acode, aout)
		}
	})

	t.Run("severity comes from review heading, not refute tag", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, map[string]string{
			".trackers/z-nile/issues/c0099/c0099.md":             issueDoc("c0099", "target", "", "ready", "", ""),
			".trackers/z-nile/issues/c0021/c0021.md":             issueDoc("c0021", "downgrade-tag", "", "ready", "", ""),
			".trackers/z-nile/issues/c0021/check.sh":             trivialCheck(),
			".trackers/z-nile/issues/c0021/design-review-001.md": "# Design review 001\n\n### F1 [high] Bad\n\nVerdict: revise\n",
			".trackers/z-nile/issues/c0021/design-refute-001.md": "- F1 [low]: deferred c0099: later\n",
		})
		code, out := f.runApproveTTY(t, f.main, "c0021")
		want := "c0021: open to the human (F1): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):"
		if code == 0 || !strings.Contains(out, want) {
			t.Fatalf("approve must still enforce review [high] severity despite [low] refute tag, got exit=%d:\n%s", code, out)
		}
	})

	t.Run("tagged refuted high still requires ruling", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, map[string]string{
			".trackers/z-nile/issues/c0022/c0022.md":             issueDoc("c0022", "refuted-tag", "", "ready", "", ""),
			".trackers/z-nile/issues/c0022/check.sh":             trivialCheck(),
			".trackers/z-nile/issues/c0022/design-review-001.md": "# Design review 001\n\n### F1 [high] Bad\n\nVerdict: revise\n",
			".trackers/z-nile/issues/c0022/design-refute-001.md": "- F1 [high]: refuted: reason\n",
		})
		code, out := f.runApproveTTY(t, f.main, "c0022")
		want := "c0022: open to the human (F1): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):"
		if code == 0 || !strings.Contains(out, want) {
			t.Fatalf("approve must refuse unruled tagged refutation with %q, got exit=%d:\n%s", want, code, out)
		}
	})

	t.Run("tagged fixed without consequences stays unresponded", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, map[string]string{
			".trackers/z-nile/issues/c0023/c0023.md":             issueDoc("c0023", "no-conseq", "", "ready", "", ""),
			".trackers/z-nile/issues/c0023/check.sh":             trivialCheck(),
			".trackers/z-nile/issues/c0023/design-review-001.md": "# Design review 001\n\n### F1 [high] Bad\n\nVerdict: revise\n",
			".trackers/z-nile/issues/c0023/design-refute-001.md": "- F1 [high]: fixed: missing consequences\n",
		})
		code, out, errOut := f.runZn(t, f.main, "rounds", "c0023", "--kind", "design")
		if code != 0 || !strings.Contains(out, "answer design-review-001.md") || strings.Contains(out, "round 1 answered") {
			t.Fatalf("rounds must reject tagged fixed lacking consequences, got exit=%d out=%q err=%q", code, out, errOut)
		}
	})

	t.Run("extra word after tag and prefix collision stay unmatched", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, map[string]string{
			".trackers/z-nile/issues/c0024/c0024.md":             issueDoc("c0024", "nonmatch", "", "ready", "", ""),
			".trackers/z-nile/issues/c0024/check.sh":             trivialCheck(),
			".trackers/z-nile/issues/c0024/design-review-001.md": "# Design review 001\n\n### F1 [high] Bad\n\nVerdict: revise\n",
			".trackers/z-nile/issues/c0024/design-refute-001.md": "- F1 [high] extra: fixed: a; consequences: none\n- F10 [high]: fixed: b; consequences: none\n",
		})
		code, out := f.runApproveTTY(t, f.main, "c0024")
		want := "c0024: open to the human (F1): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):"
		if code == 0 || !strings.Contains(out, want) {
			t.Fatalf("approve must leave extra-word/prefix-collision lines unmatched with %q, got exit=%d:\n%s", want, code, out)
		}
	})
}
