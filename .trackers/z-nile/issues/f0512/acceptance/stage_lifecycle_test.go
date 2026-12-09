package f0512_acceptance_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func goModuleRootAC2(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func buildZnAC2(t *testing.T, goRoot, outDir string) string {
	t.Helper()
	bin := filepath.Join(outDir, "zn-bin")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
	cmd.Dir = goRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build ./cmd/zn failed (%v):\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	return bin
}

type stageFixtureAC2 struct {
	tmp     string
	origin  string
	mainDir string
	znBin   string
	stubs   string
	gateLog string
}

func cleanEnvAC2(tmp, znBin, stubs string, extra map[string]string) []string {
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_APPROVE_SESSION": true, "ZN_APPROVE_RUN": true,
		"ZN_APPROVE_NO_DONE": true, "ZN_HEADLESS": true, "ZN_WORKER": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true,
		"ZN_REAL_GIT": true, "ZN_REAL_GH": true, "ZN_AGENT_TOKEN_FILE": true,
		"GH_TOKEN": true, "GITHUB_TOKEN": true, "GH_CONFIG_DIR": true,
		"ZN_LIVE": true, "ZN_LIVE_DIR": true, "ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true,
		"ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true, "ZN_TOP": true, "ZN_CWD": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"PICKMAN_PUBLISH": true, "PICKMAN_FENCE_SPECS": true, "PICKMAN_TEST_FENCE": true,
		"PICKMAN_DONE_GATE": true, "PICKMAN_PREFLIGHT": true, "PICKMAN_WATCH_NET": true,
		"GATE_LOG": true, "AC_LIST": true,
	}
	var pathVal string
	out := make([]string, 0, len(os.Environ())+16)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") || strings.HasPrefix(k, "GIT_CONFIG_") || strings.HasPrefix(k, "PICKMAN_FENCE_") {
			continue
		}
		if k == "PATH" {
			var kept []string
			for _, p := range filepath.SplitList(v) {
				clean := filepath.ToSlash(filepath.Clean(p))
				if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
					continue
				}
				kept = append(kept, p)
			}
			pathVal = strings.Join(kept, string(os.PathListSeparator))
			continue
		}
		out = append(out, kv)
	}
	if stubs != "" {
		pathVal = stubs + ":" + pathVal
	}
	out = append(out,
		"PATH="+pathVal,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+tmp,
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_GO_BIN="+znBin,
		"ZN_PREBUILT_ZN="+znBin,
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_FENCE_SPECS=1",
	)
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func resolveInEnvPathAC2(name string, env []string) string {
	if strings.Contains(name, "/") {
		return name
	}
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			for _, dir := range filepath.SplitList(v) {
				if dir == "" {
					continue
				}
				cand := filepath.Join(dir, name)
				if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
					return cand
				}
			}
			break
		}
	}
	return name
}

func runExecAC2(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, resolveInEnvPathAC2(name, env), args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("%s %v failed: %v", name, args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func mustExecAC2(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	out, errOut, code := runExecAC2(t, dir, env, name, args...)
	if code != 0 {
		t.Fatalf("%s %v exited %d:\nstdout:\n%s\nstderr:\n%s", name, args, code, out, errOut)
	}
	return out
}

func writeFileAC2(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func newStageFixtureAC2(t *testing.T, znBin string) *stageFixtureAC2 {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	stubs := filepath.Join(tmp, "stubs")
	gateLog := filepath.Join(tmp, "gate.log")

	for _, name := range []string{"open", "xdg-open"} {
		writeFileAC2(t, filepath.Join(stubs, name), "#!/bin/sh\nexit 0\n", 0o755)
	}

	env := cleanEnvAC2(tmp, znBin, stubs, nil)
	mustExecAC2(t, tmp, env, "git", "init", "--bare", "-b", "main", origin)
	mustExecAC2(t, tmp, env, "git", "clone", origin, mainDir)
	mustExecAC2(t, mainDir, env, "git", "config", "user.name", "f0512-test")
	mustExecAC2(t, mainDir, env, "git", "config", "user.email", "f0512-test@example.invalid")

	writeFileAC2(t, filepath.Join(mainDir, "z-nile/projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/next"),
		"issue 100 quiet-copper-falcon\nraft 100 quiet-copper-falcon\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"),
		"#!/usr/bin/env bash\npickman_guarded() { echo \"unguarded\"; }\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/lib/ac.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\nZN_ROOT=\"$(git rev-parse --show-toplevel)\"\ncd \"$ZN_ROOT/z-nile\"\n_ac_fail=0\ncheck() {\n  local label=\"$1\"; shift\n  if [[ -n ${AC_LIST:-} ]]; then echo \"LIST  $label\"; return 0; fi\n  if \"$@\"; then echo \"PASS  $label\"; else echo \"FAIL  $label\"; _ac_fail=1; fi\n}\nfinish() { exit $_ac_fail; }\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/check.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\nTOP=\"$(git rev-parse --show-toplevel)\"\nif [[ -n ${GATE_LOG:-} ]]; then echo \"gate: $*\" >> \"$GATE_LOG\"; fi\nval=\"$(tr -d '[:space:]' < \"$TOP/flag.txt\")\"\n[[ $val == green ]]\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "zn"),
		"#!/usr/bin/env bash\nset -euo pipefail\ntop=\"$(cd \"$(dirname \"$0\")\" && pwd -P)\"\nZN_LAUNCHER_TOP=\"$top\" exec \"$ZN_GO_BIN\" \"$@\"\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/templates/prompt.md"), "# Prompt {{RAFT_ID}}\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/templates/raft/doc.md"), "---\nid: {{ID}}\n---\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/templates/raft/check.sh"), "#!/usr/bin/env bash\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/templates/issue/doc.md"), "---\nid: {{ID}}\n---\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/templates/issue/check.sh"), "#!/usr/bin/env bash\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "flag.txt"), "green\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/demo.txt"), "base\n", 0o644)

	mustExecAC2(t, mainDir, env, "git", "add", "-A")
	mustExecAC2(t, mainDir, env, "git", "commit", "-q", "-m", "seed fixture")
	mustExecAC2(t, mainDir, env, "git", "push", "-q", "-u", "origin", "main")

	return &stageFixtureAC2{
		tmp:     tmp,
		origin:  origin,
		mainDir: mainDir,
		znBin:   znBin,
		stubs:   stubs,
		gateLog: gateLog,
	}
}

func (f *stageFixtureAC2) gateCount(t *testing.T) int {
	t.Helper()
	raw, err := os.ReadFile(f.gateLog)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatalf("read gateLog: %v", err)
	}
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func (f *stageFixtureAC2) seedReviewedRaft(t *testing.T, raftID, issueID, flagVal string, raftCheckOK bool) string {
	t.Helper()
	env := cleanEnvAC2(f.tmp, f.znBin, f.stubs, nil)
	issueDoc := fmt.Sprintf(`---
id: %s
type: chore
title: Demo %s
slug: demo-%s
raft: %s
depends_on: []
emergent: false
design: ready
risk: easy
created: 2026-12-06
idea: challenged
status: prepared-quiet-copper-falcon
---

# %s: Demo %s

## Problem
- Demo problem for %s.

## Solution
- Demo solution for %s.

## Design
### Short note
- Problem: Demo problem.
- Change: Update demo.txt.
- Files: `+"`z-nile/demo.txt`"+`
- Test: `+"`check.sh`"+`
- Risk: Low.

## Regression guard
Overrides: none

## Test plan
- check.sh :: AC1 -> AC1

## Acceptance criteria
### Checked
- AC1: Demo check passes
`, issueID, issueID, issueID, raftID, issueID, issueID, issueID, issueID)

	raftDoc := fmt.Sprintf(`---
id: %s
type: chore
title: Demo %s
slug: demo-%s
issues: [%s]
design: ready
risk: easy
created: 2026-12-06
status: prepared-quiet-copper-falcon
---

# %s: Demo %s

## Theme
Demo theme.
`, raftID, raftID, raftID, issueID, raftID, raftID)

	checkOK := "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\nfinish\n"
	raftCheck := checkOK
	if !raftCheckOK {
		raftCheck = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"RC1: fails\" false\nfinish\n"
	}

	root := ".trackers/z-nile"
	writeFileAC2(t, filepath.Join(f.mainDir, root, "issues", issueID, issueID+".md"), issueDoc, 0o644)
	writeFileAC2(t, filepath.Join(f.mainDir, root, "issues", issueID, "check.sh"), checkOK, 0o755)
	writeFileAC2(t, filepath.Join(f.mainDir, root, "issues", issueID, "acceptance", ".gitkeep"), "", 0o644)
	writeFileAC2(t, filepath.Join(f.mainDir, root, "rafts", raftID, raftID+".md"), raftDoc, 0o644)
	writeFileAC2(t, filepath.Join(f.mainDir, root, "rafts", raftID, "check.sh"), raftCheck, 0o755)
	writeFileAC2(t, filepath.Join(f.mainDir, "flag.txt"), flagVal+"\n", 0o644)

	mustExecAC2(t, f.mainDir, env, "git", "add", "-A")
	mustExecAC2(t, f.mainDir, env, "git", "commit", "-q", "-m", fmt.Sprintf("tracker: new %s %s", issueID, raftID))
	mustExecAC2(t, f.mainDir, env, "git", "push", "-q", "origin", "main")

	mustExecAC2(t, f.mainDir, env, "./zn", "ready", raftID)
	wt := strings.TrimSpace(mustExecAC2(t, f.mainDir, env, "./zn", "worktree", raftID))
	mustExecAC2(t, wt, env, "./zn", "start", raftID)

	// Make a source change + build guess (so the raft waits for approval under Lands: approved), finish, and write trace + final review.
	writeFileAC2(t, filepath.Join(wt, "z-nile/demo.txt"), fmt.Sprintf("updated by %s\n", issueID), 0o644)
	mustExecAC2(t, wt, env, "./zn", "guess", issueID, "--step", "build", "--open", "value", "--chose", issueID, "--why", "test")
	mustExecAC2(t, wt, env, "git", "add", "-A")
	mustExecAC2(t, wt, env, "git", "commit", "-q", "-m", "work on "+issueID)
	mustExecAC2(t, wt, env, "./zn", "finish", issueID)

	finishSHA := strings.TrimSpace(mustExecAC2(t, wt, env, "git", "rev-parse", "HEAD"))
	activeIssue := filepath.Join(root, "issues/active", issueID)
	activeRaft := filepath.Join(root, "rafts/active", raftID)
	traceText := fmt.Sprintf(`# Trace: %s

Commit: %s

## Claims

| claim | design | test | code |
|---|---|---|---|
| %s:P1: Demo problem for %s. | %s/%s.md:19 | %s/check.sh:4 | z-nile/demo.txt:1 |
| %s:S1: Demo solution for %s. | %s/%s.md:22 | %s/check.sh:4 | z-nile/demo.txt:1 |
| %s:AC1: Demo check passes | %s/%s.md:27 | %s/check.sh:4 | z-nile/demo.txt:1 |

## Source files

| file | claims |
|---|---|
| z-nile/demo.txt | %s:P1, %s:S1, %s:AC1 |
`, raftID, finishSHA,
		issueID, issueID, activeIssue, issueID, activeIssue,
		issueID, issueID, activeIssue, issueID, activeIssue,
		issueID, activeIssue, issueID, activeIssue,
		issueID, issueID, issueID)
	reviewText := fmt.Sprintf("# Review 001: %s (final mode)\n\nNo findings.\n\nVerdict: approve\n", raftID)
	writeFileAC2(t, filepath.Join(wt, activeRaft, "trace.md"), traceText, 0o644)
	writeFileAC2(t, filepath.Join(wt, activeRaft, "final-review-001.md"), reviewText, 0o644)
	mustExecAC2(t, wt, env, "./zn", "commit", "-m", raftID+": trace and final review", "--phase", "code-review")
	mustExecAC2(t, wt, env, "./zn", "trace", raftID, "--check")
	return wt
}

func sha256HexAC2(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestAC2_StageLifecycleAndEdgeGuards(t *testing.T) {
	goRoot := goModuleRootAC2(t)
	znBin := buildZnAC2(t, goRoot, t.TempDir())
	fx := newStageFixtureAC2(t, znBin)

	gateEnv := cleanEnvAC2(fx.tmp, fx.znBin, fx.stubs, map[string]string{
		"PICKMAN_DONE_GATE": "1",
		"GATE_LOG":          fx.gateLog,
	})
	dispatchGateEnv := cleanEnvAC2(fx.tmp, fx.znBin, fx.stubs, map[string]string{
		"PICKMAN_DONE_GATE": "1",
		"GATE_LOG":          fx.gateLog,
		"ZN_DISPATCH":       "1",
	})

	// 1. Failing raft check.sh refuses done --stage before running affected gate or writing staged.md (R3 / R0252 F2)
	wtBadCheck := fx.seedReviewedRaft(t, "R0009", "c0009", "green", false)
	beforeBad := fx.gateCount(t)
	outBad, errBad, codeBad := runExecAC2(t, wtBadCheck, gateEnv, "./zn", "done", "R0009", "--stage")
	if codeBad == 0 {
		t.Fatalf("expected done R0009 --stage to fail on failing raft check.sh, stdout:\n%s", outBad)
	}
	if !strings.Contains(outBad+errBad, "check.sh") {
		t.Fatalf("expected check.sh failure message, got:\n%s\n%s", outBad, errBad)
	}
	if got := fx.gateCount(t); got != beforeBad {
		t.Fatalf("affected gate should not run when raft check.sh fails: before=%d after=%d", beforeBad, got)
	}
	if _, err := os.Stat(filepath.Join(wtBadCheck, ".trackers/z-nile/rafts/active/R0009/staged.md")); !os.IsNotExist(err) {
		t.Fatalf("staged.md must not be written when raft check.sh fails")
	}

	// 2. work next offers stage before wait; failing affected gate rolls back cleanly without staged.md
	wt := fx.seedReviewedRaft(t, "R0010", "c0010", "red", true)
	wnBefore := mustExecAC2(t, wt, gateEnv, "./zn", "work", "next", "R0010", "--one")
	if !strings.Contains(wnBefore, "stage") || strings.Contains(wnBefore, "\nwait\n") {
		t.Fatalf("expected work next before staging to offer stage, got:\n%s", wnBefore)
	}
	beforeFail := fx.gateCount(t)
	_, _, failCode := runExecAC2(t, wt, gateEnv, "./zn", "done", "R0010", "--stage")
	if failCode == 0 {
		t.Fatalf("expected done R0010 --stage to fail when flag.txt is red")
	}
	if got := fx.gateCount(t); got != beforeFail+1 {
		t.Fatalf("expected exactly 1 gate run on failing stage, got delta %d", got-beforeFail)
	}
	if br := strings.TrimSpace(mustExecAC2(t, wt, gateEnv, "git", "symbolic-ref", "--short", "HEAD")); br != "R0010/1/c0010" {
		t.Fatalf("expected rollback to branch R0010/1/c0010, got %q", br)
	}
	if st := strings.TrimSpace(mustExecAC2(t, wt, gateEnv, "git", "status", "--porcelain")); st != "" {
		t.Fatalf("expected clean tree after failed stage rollback, got:\n%s", st)
	}
	if _, err := os.Stat(filepath.Join(wt, ".trackers/z-nile/rafts/done/R0010")); !os.IsNotExist(err) {
		t.Fatalf("done/R0010 must not exist after failed stage rollback")
	}
	if _, err := os.Stat(filepath.Join(wt, "z-nile/tests/acceptance/c0010")); !os.IsNotExist(err) {
		t.Fatalf("promoted acceptance dir must not remain after failed stage rollback")
	}
	if _, err := os.Stat(filepath.Join(wt, ".trackers/z-nile/rafts/active/R0010/staged.md")); !os.IsNotExist(err) {
		t.Fatalf("staged.md must not exist after failed stage")
	}

	// 3. Detached HEAD refusal on --stage (R3 / R0252 F6)
	baseEnv := cleanEnvAC2(fx.tmp, fx.znBin, fx.stubs, nil)
	writeFileAC2(t, filepath.Join(fx.mainDir, "flag.txt"), "green\n", 0o644)
	mustExecAC2(t, fx.mainDir, baseEnv, "git", "add", "flag.txt")
	mustExecAC2(t, fx.mainDir, baseEnv, "git", "commit", "-q", "-m", "flip flag green")
	mustExecAC2(t, fx.mainDir, baseEnv, "git", "push", "-q", "origin", "main")

	mustExecAC2(t, wt, baseEnv, "git", "checkout", "--detach", "-q", "HEAD")
	detOut, detErr, detCode := runExecAC2(t, wt, gateEnv, "./zn", "done", "R0010", "--stage")
	if detCode == 0 || !strings.Contains(detOut+detErr, "git switch R0010/1/c0010") {
		t.Fatalf("expected detached HEAD refusal naming git switch R0010/1/c0010, code=%d out=%s err=%s", detCode, detOut, detErr)
	}
	mustExecAC2(t, wt, baseEnv, "git", "switch", "-q", "R0010/1/c0010")

	// 4. Push failure during --stage reverts local stage commit and removes staged.md (R3 / R0252 F6)
	preRecv := filepath.Join(fx.origin, "hooks/pre-receive")
	writeFileAC2(t, preRecv, "#!/bin/sh\necho 'rejected for test' >&2\nexit 1\n", 0o755)
	headBeforePushFail := strings.TrimSpace(mustExecAC2(t, wt, baseEnv, "git", "rev-parse", "HEAD"))
	pfOut, pfErr, pfCode := runExecAC2(t, wt, gateEnv, "./zn", "done", "R0010", "--stage")
	_ = os.Remove(preRecv)
	if pfCode == 0 || !strings.Contains(pfOut+pfErr, "./zn done R0010 --stage") {
		t.Fatalf("expected push-failure refusal naming retry command, code=%d out=%s err=%s", pfCode, pfOut, pfErr)
	}
	if headAfter := strings.TrimSpace(mustExecAC2(t, wt, baseEnv, "git", "rev-parse", "HEAD")); headAfter != headBeforePushFail {
		t.Fatalf("push failure must revert local stage commit: before=%s after=%s", headBeforePushFail, headAfter)
	}
	if _, err := os.Stat(filepath.Join(wt, ".trackers/z-nile/rafts/active/R0010/staged.md")); !os.IsNotExist(err) {
		t.Fatalf("staged.md must be removed after push-failure revert")
	}

	// 5. Passing done --stage rolls back, commits & pushes staged.md, keeps trace --check green, updates refs/zn/pushed, idempotent retry, flips work next -> wait
	beforePass := fx.gateCount(t)
	stageOut := mustExecAC2(t, wt, gateEnv, "./zn", "done", "R0010", "--stage")
	if !strings.Contains(stageOut, "staged R0010") {
		t.Fatalf("expected 'staged R0010' output, got:\n%s", stageOut)
	}
	if got := fx.gateCount(t); got != beforePass+1 {
		t.Fatalf("expected exactly 1 gate run on passing stage, got delta %d", got-beforePass)
	}
	stagedPath := filepath.Join(wt, ".trackers/z-nile/rafts/active/R0010/staged.md")
	stagedRaw, err := os.ReadFile(stagedPath)
	if err != nil {
		t.Fatalf("expected staged.md at %s: %v", stagedPath, err)
	}
	for _, key := range []string{"raft: R0010\n", "main: ", "tree: ", "gate: affected\n", "when: "} {
		if !strings.Contains(string(stagedRaw), key) {
			t.Fatalf("staged.md missing %q:\n%s", key, string(stagedRaw))
		}
	}
	stageHead := strings.TrimSpace(mustExecAC2(t, wt, baseEnv, "git", "rev-parse", "HEAD"))
	pushedRef := strings.TrimSpace(mustExecAC2(t, wt, baseEnv, "git", "rev-parse", "refs/zn/pushed/R0010/1/c0010"))
	if pushedRef != stageHead {
		t.Fatalf("refs/zn/pushed/R0010/1/c0010 (%s) != stage HEAD (%s)", pushedRef, stageHead)
	}
	mustExecAC2(t, wt, baseEnv, "./zn", "trace", "R0010", "--check")

	// Idempotent second run
	beforeRetry := fx.gateCount(t)
	retryOut := mustExecAC2(t, wt, gateEnv, "./zn", "done", "R0010", "--stage")
	if !strings.Contains(retryOut, "already staged R0010") {
		t.Fatalf("expected idempotent 'already staged R0010', got:\n%s", retryOut)
	}
	if got := fx.gateCount(t); got != beforeRetry {
		t.Fatalf("idempotent stage retry must run 0 gates, ran %d", got-beforeRetry)
	}
	if headNow := strings.TrimSpace(mustExecAC2(t, wt, baseEnv, "git", "rev-parse", "HEAD")); headNow != stageHead {
		t.Fatalf("idempotent stage retry must not add commit: %s != %s", headNow, stageHead)
	}

	// work next flips to wait (interactive and under ZN_DISPATCH=1)
	wnAfter := mustExecAC2(t, wt, gateEnv, "./zn", "work", "next", "R0010", "--one")
	if !strings.Contains(wnAfter, "wait") {
		t.Fatalf("expected work next after staging to return wait, got:\n%s", wnAfter)
	}
	wnDisp := mustExecAC2(t, wt, dispatchGateEnv, "./zn", "work", "next", "R0010", "--one")
	if !strings.Contains(wnDisp, "wait") {
		t.Fatalf("expected dispatched work next after staging to return wait, got:\n%s", wnDisp)
	}

	// 6. Member provenance.md exclusion AND emergent branch-only member hash parity (R1, R4 / R0252 F3 & c0283)
	writeFileAC2(t, filepath.Join(wt, ".trackers/z-nile/issues/active/c0010/provenance.md"),
		"# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-06 12:00 | approved | human:f0512-test | design=0123456789ab |\n", 0o644)
	mustExecAC2(t, wt, baseEnv, "git", "add", ".trackers/z-nile/issues/active/c0010/provenance.md")
	mustExecAC2(t, wt, baseEnv, "git", "commit", "-q", "-m", "tracker: approve provenance check")
	mustExecAC2(t, wt, baseEnv, "git", "push", "-q", "origin", "HEAD:refs/heads/R0010/1/c0010")
	wnProv := mustExecAC2(t, wt, gateEnv, "./zn", "work", "next", "R0010", "--one")
	if !strings.Contains(wnProv, "wait") {
		t.Fatalf("member provenance.md must be excluded from staged proof tree hash; work next returned:\n%s", wnProv)
	}

	// Emergent branch-only member (absent from origin/main) carrying approval.md + provenance.md on a staged raft:
	// done --stage and work next must derive memberDirs identically from the commit tree (no infinite stage loop).
	emergRaftID, emergBaseID, emergID := "R0012", "c0012", "d0098"
	root := ".trackers/z-nile"
	checkOK := "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\nfinish\n"
	c12Doc := fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Demo %s\nslug: demo-%s\nraft: %s\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\ncreated: 2026-12-06\nidea: challenged\nstatus: prepared-quiet-copper-falcon\n---\n\n# %s\n\n## Problem\n- Base problem.\n\n## Solution\n- Base solution.\n\n## Design\n### Short note\n- Problem: Base.\n- Change: Update demo.\n- Files: `z-nile/e12.txt`\n- Test: `check.sh`\n- Risk: Low.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- check.sh :: AC1 -> AC1\n\n## Acceptance criteria\n### Checked\n- AC1: Base check passes\n", emergBaseID, emergBaseID, emergBaseID, emergRaftID, emergBaseID)
	r12Doc := fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Demo %s\nslug: demo-%s\nissues: [%s]\ndesign: ready\nrisk: easy\ncreated: 2026-12-06\nstatus: prepared-quiet-copper-falcon\n---\n\n# %s\n\n## Theme\nEmergent test.\n", emergRaftID, emergRaftID, emergRaftID, emergBaseID, emergRaftID)
	writeFileAC2(t, filepath.Join(fx.mainDir, root, "issues", emergBaseID, emergBaseID+".md"), c12Doc, 0o644)
	writeFileAC2(t, filepath.Join(fx.mainDir, root, "issues", emergBaseID, "check.sh"), checkOK, 0o755)
	writeFileAC2(t, filepath.Join(fx.mainDir, root, "rafts", emergRaftID, emergRaftID+".md"), r12Doc, 0o644)
	writeFileAC2(t, filepath.Join(fx.mainDir, root, "rafts", emergRaftID, "check.sh"), checkOK, 0o755)
	writeFileAC2(t, filepath.Join(fx.mainDir, "z-nile/e12.txt"), "base\n", 0o644)
	mustExecAC2(t, fx.mainDir, baseEnv, "git", "add", "-A")
	mustExecAC2(t, fx.mainDir, baseEnv, "git", "commit", "-q", "-m", "tracker: new c0012 R0012")
	mustExecAC2(t, fx.mainDir, baseEnv, "git", "push", "-q", "origin", "main")
	mustExecAC2(t, fx.mainDir, baseEnv, "./zn", "ready", emergRaftID)
	wt12 := strings.TrimSpace(mustExecAC2(t, fx.mainDir, baseEnv, "./zn", "worktree", emergRaftID))
	mustExecAC2(t, wt12, baseEnv, "./zn", "start", emergRaftID)

	// Add branch-only emergent member d0098 (never on origin/main) before finishing layer 1
	emerg12 := filepath.Join(wt12, root, "issues/active", emergID)
	d98Doc := fmt.Sprintf("---\nid: %s\ntype: defect\ntitle: Emergent 12\nslug: emergent-12\nraft: %s\ndepends_on: []\nemergent: true\ndesign: ready\nrisk: easy\ncreated: 2026-12-06\nidea: challenged\nstatus: active-quiet-copper-falcon\n---\n\n# %s\n\n## Problem\n- Emergent problem.\n\n## Solution\n- Emergent solution.\n\n## Design\n### Short note\n- Problem: Emergent.\n- Change: Add e98.txt.\n- Files: `z-nile/e98.txt`\n- Test: `check.sh`\n- Risk: Low.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- check.sh :: AC1 -> AC1\n\n## Acceptance criteria\n### Checked\n- AC1: Emergent check passes\n", emergID, emergRaftID, emergID)
	writeFileAC2(t, filepath.Join(emerg12, emergID+".md"), d98Doc, 0o644)
	writeFileAC2(t, filepath.Join(emerg12, "check.sh"), checkOK, 0o755)
	r12ActivePath := filepath.Join(wt12, root, "rafts/active", emergRaftID, emergRaftID+".md")
	r12Raw, err := os.ReadFile(r12ActivePath)
	if err != nil {
		t.Fatalf("read R0012.md: %v", err)
	}
	writeFileAC2(t, r12ActivePath, strings.Replace(string(r12Raw), "issues: [c0012]", "issues: [c0012, d0098]", 1), 0o644)
	writeFileAC2(t, filepath.Join(wt12, "z-nile/e12.txt"), "layer 1\n", 0o644)
	mustExecAC2(t, wt12, baseEnv, "./zn", "guess", emergBaseID, "--step", "build", "--open", "v", "--chose", "1", "--why", "t")
	mustExecAC2(t, wt12, baseEnv, "git", "add", "-A")
	mustExecAC2(t, wt12, baseEnv, "git", "commit", "-q", "-m", "c0012 + emergent d0098")
	mustExecAC2(t, wt12, baseEnv, "./zn", "finish", emergBaseID)

	mustExecAC2(t, wt12, baseEnv, "./zn", "start", emergRaftID)
	writeFileAC2(t, filepath.Join(wt12, "z-nile/e98.txt"), "layer 2\n", 0o644)
	mustExecAC2(t, wt12, baseEnv, "git", "add", "-A")
	mustExecAC2(t, wt12, baseEnv, "git", "commit", "-q", "-m", "d0098 work")
	mustExecAC2(t, wt12, baseEnv, "./zn", "finish", emergID)

	fin12 := strings.TrimSpace(mustExecAC2(t, wt12, baseEnv, "git", "rev-parse", "HEAD"))
	trace12 := fmt.Sprintf(`# Trace: R0012

Commit: %s

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0012:P1: Base problem. | .trackers/z-nile/issues/active/c0012/c0012.md:19 | .trackers/z-nile/issues/active/c0012/check.sh:4 | z-nile/e12.txt:1 |
| c0012:S1: Base solution. | .trackers/z-nile/issues/active/c0012/c0012.md:22 | .trackers/z-nile/issues/active/c0012/check.sh:4 | z-nile/e12.txt:1 |
| c0012:AC1: Base check passes | .trackers/z-nile/issues/active/c0012/c0012.md:27 | .trackers/z-nile/issues/active/c0012/check.sh:4 | z-nile/e12.txt:1 |
| d0098:P1: Emergent problem. | .trackers/z-nile/issues/active/d0098/d0098.md:19 | .trackers/z-nile/issues/active/d0098/check.sh:4 | z-nile/e98.txt:1 |
| d0098:S1: Emergent solution. | .trackers/z-nile/issues/active/d0098/d0098.md:22 | .trackers/z-nile/issues/active/d0098/check.sh:4 | z-nile/e98.txt:1 |
| d0098:AC1: Emergent check passes | .trackers/z-nile/issues/active/d0098/d0098.md:27 | .trackers/z-nile/issues/active/d0098/check.sh:4 | z-nile/e98.txt:1 |

## Source files

| file | claims |
|---|---|
| z-nile/e12.txt | c0012:P1, c0012:S1, c0012:AC1 |
| z-nile/e98.txt | d0098:P1, d0098:S1, d0098:AC1 |
`, fin12)
	writeFileAC2(t, filepath.Join(wt12, root, "rafts/active/R0012/trace.md"), trace12, 0o644)
	writeFileAC2(t, filepath.Join(wt12, root, "rafts/active/R0012/final-review-001.md"), "# Review 001: R0012 (final mode)\n\nNo findings.\n\nVerdict: approve\n", 0o644)
	mustExecAC2(t, wt12, baseEnv, "./zn", "commit", "-m", "R0012: trace and final review", "--phase", "code-review")
	mustExecAC2(t, wt12, gateEnv, "./zn", "done", "R0012", "--stage")
	writeFileAC2(t, filepath.Join(emerg12, "approval.md"),
		fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-12-06T12:00:00Z\tf0512-test\t%s\tdesign=%s\n", sha256HexAC2("d"), sha256HexAC2("d")), 0o644)
	writeFileAC2(t, filepath.Join(emerg12, "provenance.md"),
		"# Provenance: d0098\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-06 12:00 | approved | human:f0512-test | design=0123456789ab |\n", 0o644)
	mustExecAC2(t, wt12, baseEnv, "git", "add", ".trackers/z-nile/issues/active/d0098/approval.md", ".trackers/z-nile/issues/active/d0098/provenance.md")
	mustExecAC2(t, wt12, baseEnv, "git", "commit", "-q", "-m", "tracker: approve d0098")
	mustExecAC2(t, wt12, baseEnv, "git", "push", "-q", "origin", "HEAD:refs/heads/R0012/2/d0098")
	retryEmerg := mustExecAC2(t, wt12, gateEnv, "./zn", "done", "R0012", "--stage")
	if !strings.Contains(retryEmerg, "already staged R0012") {
		t.Fatalf("expected idempotent 'already staged R0012' after emergent approval, got:\n%s", retryEmerg)
	}
	wnEmerg := mustExecAC2(t, wt12, gateEnv, "./zn", "work", "next", "R0012", "--one")
	if !strings.Contains(wnEmerg, "wait") {
		t.Fatalf("emergent branch-only member approval.md + provenance.md must match staged proof in work next; got:\n%s", wnEmerg)
	}
}
