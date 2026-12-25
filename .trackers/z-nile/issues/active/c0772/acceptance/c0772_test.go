// Black-box acceptance tests for c0772: check-design and status prepared
// must reject check.sh scripts that verify `go test -v` output with
// `^--- PASS: ${<var>#^}` without stripping a trailing `$` when the script
// passes a `$`-anchored Go test pattern (`^Test...$`).
//
// Optional environment overrides (used for the prep stub-fixture check):
//
//	C0772_TOP  repository root holding z-nile/go (defaults to git rev-parse)
//	C0772_ZN   path to a prebuilt or stub `zn` binary (defaults to building ./cmd/zn)
package c0772_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	buildDir  string
	builtZN   string
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func repoTop(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("C0772_TOP")); top != "" {
		return top
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo top: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func znBinary(t *testing.T) string {
	t.Helper()
	if override := strings.TrimSpace(os.Getenv("C0772_ZN")); override != "" {
		return override
	}
	buildOnce.Do(func() {
		top := repoTop(t)
		goDir := filepath.Join(top, "z-nile", "go")
		dir, err := os.MkdirTemp("", "c0772-zn-*")
		if err != nil {
			buildErr = err
			return
		}
		buildDir = dir
		bin := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
		cmd.Dir = goDir
		cmd.Env = withEnv(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local", "GOFLAGS=-buildvcs=false")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = &cmdErr{msg: "go build ./cmd/zn failed: " + err.Error() + "\n" + string(out)}
			return
		}
		builtZN = bin
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtZN
}

type cmdErr struct{ msg string }

func (e *cmdErr) Error() string { return e.msg }

func withEnv(base []string, overrides ...string) []string {
	keys := make(map[string]struct{}, len(overrides))
	for _, kv := range overrides {
		if k, _, ok := strings.Cut(kv, "="); ok {
			keys[k] = struct{}{}
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok {
			if _, drop := keys[k]; drop {
				continue
			}
		}
		out = append(out, kv)
	}
	return append(out, overrides...)
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run %s %v: %v", name, args, err)
		}
	}
	return code, buf.String()
}

func mustWriteFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func realGit(t *testing.T) string {
	t.Helper()
	if z := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); z != "" {
		if st, err := os.Stat(z); err == nil && !st.IsDir() {
			return z
		}
	}
	return "git"
}

func cleanPath(orig string) string {
	var parts []string
	for _, p := range filepath.SplitList(orig) {
		norm := filepath.ToSlash(filepath.Clean(p))
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

func baseFixtureEnv(t *testing.T, root string) []string {
	t.Helper()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	pathVal := cleanPath(os.Getenv("PATH"))
	if g := realGit(t); g != "git" {
		pathVal = filepath.Dir(g) + string(os.PathListSeparator) + pathVal
	}
	return withEnv(os.Environ(),
		"HOME="+home,
		"PATH="+pathVal,
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_LIVE=off",
		"ZN_DISPATCH=",
		"ZN_STAGE_DIR=",
		"ZN_PUBLISH_BROKER=",
		"ZN_REAL_GIT=",
		"ZN_CLI=",
		"ZN_WORKER=",
		"ZN_WORKER_PID=",
		"ANTIGRAVITY_CONVERSATION_ID=",
		"ANTIGRAVITY_AGENT=",
		"CLAUDECODE=",
		"CLAUDE_CODE_SESSION_ID=",
		"AI_AGENT=",
		"CURSOR_AGENT=",
		"GROK_SESSION_ID=",
		"KIMI_SESSION_ID=",
		"KIMI_CODE_SESSION_ID=",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
	)
}

func minimalIssueDoc(status string) string {
	return `---
id: c0010
type: chore
title: Demo pass line check
slug: demo-pass-line-check
raft:
depends_on: []
risk: normal
design: ready
status: ` + status + `
---

# c0010: Demo pass line check

## Problem
Demo problem.

## Solution
Demo solution.

## Steelman
Simpler: single static check.

## Design
Demo design.

## Regression guard
Overrides: none

## Test plan
- demo :: ok -> AC1
Mutants: mutants.md

## Acceptance criteria

### Checked
- **AC1**: demo test passes

## Open to the human
none
`
}

type fixture struct {
	repo string
	env  []string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	bare := filepath.Join(root, "origin.git")
	repo := filepath.Join(root, "repo")
	env := baseFixtureEnv(t, root)
	git := realGit(t)

	if code, out := runCmd(t, root, env, git, "init", "--bare", "-b", "main", bare); code != 0 {
		t.Fatalf("git init bare failed: %s", out)
	}
	if code, out := runCmd(t, root, env, git, "init", "-b", "main", repo); code != 0 {
		t.Fatalf("git init repo failed: %s", out)
	}
	if code, out := runCmd(t, repo, env, git, "remote", "add", "origin", bare); code != 0 {
		t.Fatalf("git remote add failed: %s", out)
	}
	mustWriteFile(t, filepath.Join(repo, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	mustWriteFile(t, filepath.Join(repo, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n", 0o644)
	mustWriteFile(t, filepath.Join(repo, ".trackers", "next"), "issue 20 alpha-beta-gamma\nraft 1 delta-epsilon-zeta\n", 0o644)
	mustWriteFile(t, filepath.Join(repo, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	mustWriteFile(t, filepath.Join(repo, "z-nile", "lib", "ac.sh"), "#!/usr/bin/env bash\ncheck() { :; }\nfinish() { :; }\n", 0o644)
	if fenceBytes, err := os.ReadFile(filepath.Join(repoTop(t), "z-nile", "lib", "fence.sh")); err == nil {
		mustWriteFile(t, filepath.Join(repo, "z-nile", "lib", "fence.sh"), string(fenceBytes), 0o755)
	}
	mustWriteFile(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "c0010.md"), minimalIssueDoc("new-alpha-beta-gamma"), 0o644)
	mustWriteFile(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: demo\" true\nfinish\n", 0o755)
	if code, out := runCmd(t, repo, env, git, "add", "-A"); code != 0 {
		t.Fatalf("git add failed: %s", out)
	}
	if code, out := runCmd(t, repo, env, git, "commit", "-m", "fixture base"); code != 0 {
		t.Fatalf("git commit failed: %s", out)
	}
	if code, out := runCmd(t, repo, env, git, "push", "-u", "origin", "main"); code != 0 {
		t.Fatalf("git push failed: %s", out)
	}
	if code, out := runCmd(t, repo, env, git, "fetch", "origin", "main"); code != 0 {
		t.Fatalf("git fetch failed: %s", out)
	}
	return fixture{repo: repo, env: env}
}

func TestC0772AC1_RejectsUnstrippedPassAnchor(t *testing.T) {
	t.Parallel()
	zn := znBinary(t)
	fx := newFixture(t)

	cases := []struct {
		name    string
		checkSh string
		wantVar string
	}{
		{
			name: "plain_strip_caret_with_anchored_test",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  if ! grep -qE -- "^--- PASS: ${want#^}" "$log"; then
    return 1
  fi
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
			wantVar: "want",
		},
		{
			name: "strip_caret_with_duration_alt_still_unstripped",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local pat=$1 log=$2
  grep -qE -- "^--- PASS: ${pat#^}( |\$)" "$log"
}
check "AC1: demo" gotest "^TestDemoAC1_Works$" "$LOG"
finish
`,
			wantVar: "pat",
		},
		{
			name: "earlier_helper_strip_does_not_mask_later_function",
			checkSh: `#!/usr/bin/env bash
good() {
  local want=$1 log=$2
  want="${want%\$}"
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
bad() {
  local want=$1 log=$2
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" bad '^TestDemoAC1_Works$' "$LOG"
finish
`,
			wantVar: "want",
		},
	}

	for _, tc := range cases {
		mustWriteFile(t, filepath.Join(fx.repo, ".trackers", "z-nile", "issues", "c0010", "check.sh"), tc.checkSh, 0o755)
		code, out := runCmd(t, fx.repo, fx.env, zn, "check-design", "c0010")
		if code == 0 {
			t.Fatalf("case %s: expected non-zero exit from zn check-design c0010, got 0\n%s", tc.name, out)
		}
		low := strings.ToLower(out)
		for _, anchor := range []string{"^--- pass:", "${" + tc.wantVar + "#^}", "duration", `%$`, "( |$)"} {
			want := strings.ToLower(anchor)
			if anchor == `%$` {
				if !strings.Contains(out, `%\$}`) && !strings.Contains(out, `%$}`) {
					t.Errorf("case %s: output missing trailing-$ strip guidance (%%\\$} or %%$}):\n%s", tc.name, out)
				}
				continue
			}
			if !strings.Contains(low, want) {
				t.Errorf("case %s: output missing anchor %q:\n%s", tc.name, anchor, out)
			}
		}
	}
}

func TestC0772AC2_AcceptsValidPrefixAndStrippedScripts(t *testing.T) {
	t.Parallel()
	zn := znBinary(t)
	fx := newFixture(t)

	cases := []struct {
		name    string
		checkSh string
	}{
		{
			name: "prefix_pattern_without_trailing_dollar",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  if ! grep -qE -- "^--- PASS: ${want#^}" "$log"; then
    return 1
  fi
}
check "AC1: demo" gotest '^TestDemoAC1_' "$LOG"
finish
`,
		},
		{
			name: "two_step_strip_caret_and_escaped_dollar",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  local name="${want#^}"
  name="${name%\$}"
  if ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log"; then
    return 1
  fi
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
		},
		{
			name: "in_place_escaped_dollar_strip",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  want="${want%\$}"
  if ! grep -qE -- "^--- PASS: ${want#^}" "$log"; then
    return 1
  fi
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
		},
		{
			name: "in_place_unescaped_dollar_strip",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  want="${want%$}"
  if ! grep -qE -- "^--- PASS: ${want#^}" "$log"; then
    return 1
  fi
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
		},
		{
			name: "commented_out_grep_line",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  # grep -qE -- "^--- PASS: ${want#^}" "$log"
  grep -q -- "--- PASS: TestDemoAC1_Works " "$log"
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
		},
	}

	for _, tc := range cases {
		mustWriteFile(t, filepath.Join(fx.repo, ".trackers", "z-nile", "issues", "c0010", "check.sh"), tc.checkSh, 0o755)
		code, out := runCmd(t, fx.repo, fx.env, zn, "check-design", "c0010")
		if code != 0 {
			t.Fatalf("case %s: expected exit 0 from zn check-design c0010, got %d\n%s", tc.name, code, out)
		}
	}
}

func TestC0772AC3_StatusPreparedEnforcesGuard(t *testing.T) {
	t.Parallel()
	zn := znBinary(t)
	fx := newFixture(t)

	wt := filepath.Join(fx.repo, ".worktree", "prep-demo")
	if code, out := runCmd(t, fx.repo, fx.env, realGit(t), "worktree", "add", "-b", "prep-demo", wt); code != 0 {
		t.Fatalf("git worktree add failed: %s", out)
	}
	if code, out := runCmd(t, wt, fx.env, zn, "status", "c0010", "preparing"); code != 0 {
		t.Fatalf("zn status c0010 preparing failed: %s", out)
	}

	badCheckSh := `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  if ! grep -qE -- "^--- PASS: ${want#^}" "$log"; then
    return 1
  fi
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`
	mustWriteFile(t, filepath.Join(wt, ".trackers", "z-nile", "issues", "c0010", "check.sh"), badCheckSh, 0o755)
	code, out := runCmd(t, wt, fx.env, zn, "status", "c0010", "prepared")
	if code == 0 {
		t.Fatalf("expected zn status c0010 prepared to reject unstripped pass-line anchor, got exit 0\n%s", out)
	}
	if !strings.Contains(strings.ToLower(out), "^--- pass:") || (!strings.Contains(out, `%\$}`) && !strings.Contains(out, `%$}`)) {
		t.Fatalf("expected pass-line anchor refusal from status prepared, got:\n%s", out)
	}

	goodCheckSh := `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  local name="${want#^}"
  name="${name%\$}"
  if ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log"; then
    return 1
  fi
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`
	mustWriteFile(t, filepath.Join(wt, ".trackers", "z-nile", "issues", "c0010", "check.sh"), goodCheckSh, 0o755)
	code, out = runCmd(t, wt, fx.env, zn, "status", "c0010", "prepared")
	if code != 0 {
		t.Fatalf("expected zn status c0010 prepared to accept fixed check.sh, got exit %d\n%s", code, out)
	}
}
