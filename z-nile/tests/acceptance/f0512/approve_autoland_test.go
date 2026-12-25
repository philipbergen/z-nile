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
	"regexp"
	"strings"
	"testing"
	"time"
)

func normalizeContractAC3(s string) string {
	n := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

func canonCheckShAC3(s string) string {
	n := normalizeContractAC3(s)
	n = strings.ReplaceAll(n, "/issues/active/", "/issues/")
	n = strings.ReplaceAll(n, "/issues/done/", "/issues/")
	n = strings.ReplaceAll(n, "/rafts/active/", "/rafts/")
	n = strings.ReplaceAll(n, "/rafts/done/", "/rafts/")
	return n
}

func sectionBodyAC3(text, heading string) string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	target := "## " + heading
	start := -1
	for i, line := range lines {
		if line == target {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	acc := make([]string, 0)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		acc = append(acc, lines[i])
	}
	return strings.Join(acc, "\n")
}

var (
	contractDeclReAC3 = regexp.MustCompile(`(?m)\bcontractHeads\s*=\s*\[\]string\{([^}]*)\}`)
	contractHeadReAC3 = regexp.MustCompile(`"([^"]+)"`)
)

func contractHeadsAC3(t *testing.T) []string {
	t.Helper()
	p := filepath.Join(goModuleRootAC3(t), "internal", "trackerfmt", "contract.go")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	m := contractDeclReAC3.FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatalf("contractHeads declaration missing in %s", p)
	}
	matches := contractHeadReAC3.FindAllStringSubmatch(m[1], -1)
	heads := make([]string, 0, len(matches))
	for _, hm := range matches {
		heads = append(heads, hm[1])
	}
	if len(heads) == 0 {
		t.Fatalf("contractHeads declaration empty in %s", p)
	}
	return heads
}

func explainerHTMLAC3(t *testing.T, id, doc, checkSh, guessesText string) string {
	t.Helper()
	normDoc := normalizeContractAC3(doc)
	heads := contractHeadsAC3(t)
	secParts := make([]string, 0, len(heads))
	for _, h := range heads {
		secParts = append(secParts, "## "+h+"\n"+sectionBodyAC3(normDoc, h))
	}
	design := normalizeContractAC3(strings.Join(secParts, "\n"))
	ck := canonCheckShAC3(checkSh)
	chunks := []string{
		fmt.Sprintf("design\n%d\n%s", len(design), design),
		fmt.Sprintf("check.sh\n%d\n%s", len(ck), ck),
	}
	if g := normalizeContractAC3(guessesText); g != "" {
		chunks = append(chunks, fmt.Sprintf("guesses\n%d\n%s", len(g), g))
	}
	chunks = append(chunks, "risk\n4\neasy")
	sum := sha256.Sum256([]byte(strings.Join(chunks, "\n")))
	hash := hex.EncodeToString(sum[:])
	return fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="%s"><title>%s</title></head><body>
<section id="idea"><p>Test fixture approval page.</p></section>
<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>
<section id="changes"><p>No touched modules listed in fixture doc.</p></section>
<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>
<section id="choices"><div class="choice"><ul class="pros"><li>simple</li></ul><ul class="cons"><li>fixture only</li></ul></div></section>
</body></html>
`, hash, id)
}

func goModuleRootAC3(t *testing.T) string {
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

func buildZnAC3(t *testing.T, goRoot, outDir string) string {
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

type landFixtureAC3 struct {
	tmp     string
	origin  string
	mainDir string
	znBin   string
	stubs   string
	gateLog string
}

func cleanEnvAC3(tmp, znBin, stubs string, extra map[string]string) []string {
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

func resolveInEnvPathAC3(name string, env []string) string {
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

func runExecAC3(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, resolveInEnvPathAC3(name, env), args...)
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

func mustExecAC3(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	out, errOut, code := runExecAC3(t, dir, env, name, args...)
	if code != 0 {
		t.Fatalf("%s %v exited %d:\nstdout:\n%s\nstderr:\n%s", name, args, code, out, errOut)
	}
	return out
}

func writeFileAC3(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func newLandFixtureAC3(t *testing.T, znBin string) *landFixtureAC3 {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	stubs := filepath.Join(tmp, "stubs")
	gateLog := filepath.Join(tmp, "gate.log")

	for _, name := range []string{"open", "xdg-open"} {
		writeFileAC3(t, filepath.Join(stubs, name), "#!/bin/sh\nexit 0\n", 0o755)
	}

	env := cleanEnvAC3(tmp, znBin, stubs, nil)
	mustExecAC3(t, tmp, env, "git", "init", "--bare", "-b", "main", origin)
	mustExecAC3(t, tmp, env, "git", "clone", origin, mainDir)
	mustExecAC3(t, mainDir, env, "git", "config", "user.name", "f0512-test")
	mustExecAC3(t, mainDir, env, "git", "config", "user.email", "f0512-test@example.invalid")

	writeFileAC3(t, filepath.Join(mainDir, "z-nile/projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/next"),
		"issue 200 quiet-copper-falcon\nraft 200 quiet-copper-falcon\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"),
		"#!/usr/bin/env bash\npickman_guarded() { echo \"unguarded\"; }\n", 0o755)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile/lib/ac.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\nZN_ROOT=\"$(git rev-parse --show-toplevel)\"\ncd \"$ZN_ROOT/z-nile\"\n_ac_fail=0\ncheck() {\n  local label=\"$1\"; shift\n  if [[ -n ${AC_LIST:-} ]]; then echo \"LIST  $label\"; return 0; fi\n  if \"$@\"; then echo \"PASS  $label\"; else echo \"FAIL  $label\"; _ac_fail=1; fi\n}\nfinish() { exit $_ac_fail; }\n", 0o755)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile/check.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\nTOP=\"$(git rev-parse --show-toplevel)\"\nif [[ -n ${GATE_LOG:-} ]]; then echo \"gate: $*\" >> \"$GATE_LOG\"; fi\nval=\"$(tr -d '[:space:]' < \"$TOP/flag.txt\")\"\n[[ $val == green ]]\n", 0o755)
	writeFileAC3(t, filepath.Join(mainDir, "zn"),
		"#!/usr/bin/env bash\nset -euo pipefail\ntop=\"$(cd \"$(dirname \"$0\")\" && pwd -P)\"\nZN_LAUNCHER_TOP=\"$top\" exec \"$ZN_GO_BIN\" \"$@\"\n", 0o755)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile/templates/prompt.md"), "# Prompt {{RAFT_ID}}\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile/templates/raft/doc.md"), "---\nid: {{ID}}\n---\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile/templates/raft/check.sh"), "#!/usr/bin/env bash\n", 0o755)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile/templates/issue/doc.md"), "---\nid: {{ID}}\n---\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile/templates/issue/check.sh"), "#!/usr/bin/env bash\n", 0o755)
	writeFileAC3(t, filepath.Join(mainDir, "flag.txt"), "green\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile/shared.txt"), "base\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".gitignore"), "/.trackers/*/rafts/active/*/prompt.md\n", 0o644)

	mustExecAC3(t, mainDir, env, "git", "add", "-A")
	mustExecAC3(t, mainDir, env, "git", "commit", "-q", "-m", "seed fixture")
	mustExecAC3(t, mainDir, env, "git", "push", "-q", "-u", "origin", "main")

	return &landFixtureAC3{
		tmp:     tmp,
		origin:  origin,
		mainDir: mainDir,
		znBin:   znBin,
		stubs:   stubs,
		gateLog: gateLog,
	}
}

func (f *landFixtureAC3) gateCount(t *testing.T) int {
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

func (f *landFixtureAC3) humanApprove(t *testing.T, dir string, env []string, args ...string) (string, int) {
	t.Helper()
	quoted := make([]string, 0, len(args)+1)
	quoted = append(quoted, "./zn", "approve")
	for _, a := range args {
		quoted = append(quoted, "'"+strings.ReplaceAll(a, "'", `'\''`)+"'")
	}
	cmdStr := fmt.Sprintf(`(printf 'y\ny\ny\ny\ny\ny\n'; sleep 2) | script -q /dev/null sh -c '%s; echo "zn-exit=$?"'`, strings.Join(quoted, " "))
	out, errOut, _ := runExecAC3(t, dir, env, "sh", "-c", cmdStr)
	combined := out + errOut
	re := regexp.MustCompile(`zn-exit=(\d+)`)
	m := re.FindStringSubmatch(combined)
	if m == nil {
		t.Fatalf("missing zn-exit in humanApprove output:\n%s", combined)
	}
	var code int
	fmt.Sscanf(m[1], "%d", &code)
	return combined, code
}

func (f *landFixtureAC3) originHas(t *testing.T, path string) bool {
	t.Helper()
	env := cleanEnvAC3(f.tmp, f.znBin, f.stubs, nil)
	mustExecAC3(t, f.mainDir, env, "git", "fetch", "-q", "origin", "main")
	_, _, code := runExecAC3(t, f.mainDir, env, "git", "cat-file", "-e", "origin/main:"+path)
	return code == 0
}

func (f *landFixtureAC3) seedReviewedRaft(t *testing.T, raftID string, issueIDs []string, srcFile string) string {
	t.Helper()
	env := cleanEnvAC3(f.tmp, f.znBin, f.stubs, nil)
	mustExecAC3(t, f.mainDir, env, "git", "pull", "--ff-only", "-q", "origin", "main")
	root := ".trackers/z-nile"
	checkOK := "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\nfinish\n"

	for _, id := range issueIDs {
		doc := fmt.Sprintf(`---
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
- Change: Update %s.
- Files: `+"`%s`"+`
- Test: `+"`check.sh`"+`
- Risk: Low.

## Regression guard
Overrides: none

## Test plan
- check.sh :: AC1 -> AC1

## Acceptance criteria
### Checked
- AC1: Demo check passes
`, id, id, id, raftID, id, id, id, id, srcFile, srcFile)
		writeFileAC3(t, filepath.Join(f.mainDir, root, "issues", id, id+".md"), doc, 0o644)
		writeFileAC3(t, filepath.Join(f.mainDir, root, "issues", id, "check.sh"), checkOK, 0o755)
		writeFileAC3(t, filepath.Join(f.mainDir, root, "issues", id, "acceptance", ".gitkeep"), "", 0o644)
	}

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
`, raftID, raftID, raftID, strings.Join(issueIDs, ", "), raftID, raftID)
	writeFileAC3(t, filepath.Join(f.mainDir, root, "rafts", raftID, raftID+".md"), raftDoc, 0o644)
	writeFileAC3(t, filepath.Join(f.mainDir, root, "rafts", raftID, "check.sh"), checkOK, 0o755)
	if _, err := os.Stat(filepath.Join(f.mainDir, srcFile)); os.IsNotExist(err) {
		writeFileAC3(t, filepath.Join(f.mainDir, srcFile), "base\n", 0o644)
	}

	mustExecAC3(t, f.mainDir, env, "git", "add", "-A")
	mustExecAC3(t, f.mainDir, env, "git", "commit", "-q", "-m", fmt.Sprintf("tracker: new %s %s", strings.Join(issueIDs, " "), raftID))
	mustExecAC3(t, f.mainDir, env, "git", "push", "-q", "origin", "main")

	mustExecAC3(t, f.mainDir, env, "./zn", "ready", raftID)
	wt := strings.TrimSpace(mustExecAC3(t, f.mainDir, env, "./zn", "worktree", raftID))

	for i, id := range issueIDs {
		mustExecAC3(t, wt, env, "./zn", "start", raftID)
		writeFileAC3(t, filepath.Join(wt, srcFile), fmt.Sprintf("line %d by %s\n", i+1, id), 0o644)
		mustExecAC3(t, wt, env, "./zn", "guess", id, "--step", "build", "--open", "value", "--chose", id, "--why", "test")
		activeIssueDir := filepath.Join(wt, root, "issues/active", id)
		iDoc, _ := os.ReadFile(filepath.Join(activeIssueDir, id+".md"))
		iCk, _ := os.ReadFile(filepath.Join(activeIssueDir, "check.sh"))
		iGuesses, _ := os.ReadFile(filepath.Join(activeIssueDir, "guesses.md"))
		writeFileAC3(t, filepath.Join(activeIssueDir, "explainer.html"), explainerHTMLAC3(t, id, string(iDoc), string(iCk), string(iGuesses)), 0o644)
		mustExecAC3(t, wt, env, "git", "add", "-A")
		mustExecAC3(t, wt, env, "git", "commit", "-q", "-m", "work on "+id)
		mustExecAC3(t, wt, env, "./zn", "finish", id)
	}

	finishSHA := strings.TrimSpace(mustExecAC3(t, wt, env, "git", "rev-parse", "HEAD"))
	activeRaft := filepath.Join(root, "rafts/active", raftID)
	var claimRows, allClaims []string
	for _, id := range issueIDs {
		activeIssue := filepath.Join(root, "issues/active", id)
		claimRows = append(claimRows,
			fmt.Sprintf("| %s:P1: Demo problem for %s. | %s/%s.md:19 | %s/check.sh:4 | %s:1 |", id, id, activeIssue, id, activeIssue, srcFile),
			fmt.Sprintf("| %s:S1: Demo solution for %s. | %s/%s.md:22 | %s/check.sh:4 | %s:1 |", id, id, activeIssue, id, activeIssue, srcFile),
			fmt.Sprintf("| %s:AC1: Demo check passes | %s/%s.md:27 | %s/check.sh:4 | %s:1 |", id, activeIssue, id, activeIssue, srcFile),
		)
		allClaims = append(allClaims, id+":P1", id+":S1", id+":AC1")
	}
	traceText := fmt.Sprintf("# Trace: %s\n\nCommit: %s\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n%s\n\n## Source files\n\n| file | claims |\n|---|---|\n| %s | %s |\n",
		raftID, finishSHA, strings.Join(claimRows, "\n"), srcFile, strings.Join(allClaims, ", "))
	reviewText := fmt.Sprintf("# Review 001: %s (final mode)\n\nNo findings.\n\nVerdict: approve\n", raftID)
	writeFileAC3(t, filepath.Join(wt, activeRaft, "trace.md"), traceText, 0o644)
	writeFileAC3(t, filepath.Join(wt, activeRaft, "final-review-001.md"), reviewText, 0o644)
	mustExecAC3(t, wt, env, "./zn", "commit", "-m", raftID+": trace and final review", "--phase", "code-review")
	mustExecAC3(t, wt, env, "./zn", "trace", raftID, "--check")
	return wt
}

func TestAC3_ApproveAutoLandAndFallbacks(t *testing.T) {
	goRoot := goModuleRootAC3(t)
	znBin := buildZnAC3(t, goRoot, t.TempDir())
	fx := newLandFixtureAC3(t, znBin)

	baseEnv := cleanEnvAC3(fx.tmp, fx.znBin, fx.stubs, nil)
	gateEnv := cleanEnvAC3(fx.tmp, fx.znBin, fx.stubs, map[string]string{
		"PICKMAN_DONE_GATE": "1",
		"GATE_LOG":          fx.gateLog,
	})

	// 1. CLI approve on staged active raft immediately invokes done and skips re-running affected gate (R7)
	wt1 := fx.seedReviewedRaft(t, "R0010", []string{"c0010"}, "z-nile/a1.txt")
	mustExecAC3(t, wt1, gateEnv, "./zn", "done", "R0010", "--stage")
	beforeApp1 := fx.gateCount(t)
	appOut1, code1 := fx.humanApprove(t, fx.mainDir, gateEnv, "c0010")
	if code1 != 0 {
		t.Fatalf("approve c0010 exited %d:\n%s", code1, appOut1)
	}
	if !strings.Contains(appOut1, "All approvals hold for R0010; running ./zn done R0010") {
		t.Fatalf("expected auto-land banner in stdout:\n%s", appOut1)
	}
	if !strings.Contains(appOut1, "staged proof matches") {
		t.Fatalf("expected staged proof skip message in stdout:\n%s", appOut1)
	}
	if got := fx.gateCount(t); got != beforeApp1 {
		t.Fatalf("expected 0 gate runs on staged approve, ran %d", got-beforeApp1)
	}
	if !fx.originHas(t, ".trackers/z-nile/rafts/done/R0010/R0010.md") {
		t.Fatalf("expected R0010 moved to done/ on origin/main")
	}
	if !fx.originHas(t, ".trackers/z-nile/issues/done/c0010/approval.md") {
		t.Fatalf("expected c0010/approval.md in done/ on origin/main")
	}

	// 2. Non-approval post-trace change (<raft-dir>/R0020.md) invalidates staged.md in both work next and done (R8 / R0252 F1)
	wt2 := fx.seedReviewedRaft(t, "R0020", []string{"c0020"}, "z-nile/a2.txt")
	mustExecAC3(t, wt2, gateEnv, "./zn", "done", "R0020", "--stage")
	raftDocPath := filepath.Join(wt2, ".trackers/z-nile/rafts/active/R0020/R0020.md")
	origDoc, err := os.ReadFile(raftDocPath)
	if err != nil {
		t.Fatalf("read R0020.md: %v", err)
	}
	writeFileAC3(t, raftDocPath, string(origDoc)+"\nPost-stage note.\n", 0o644)
	mustExecAC3(t, wt2, baseEnv, "./zn", "commit", "-m", "R0020: note after stage", "--phase", "code-review")
	wnInvalid := mustExecAC3(t, wt2, gateEnv, "./zn", "work", "next", "R0020", "--one")
	if !strings.Contains(wnInvalid, "stage") {
		t.Fatalf("expected non-approval post-trace edit to revert work next to stage, got:\n%s", wnInvalid)
	}
	beforeInvalid := fx.gateCount(t)
	appOut2, code2 := fx.humanApprove(t, fx.mainDir, gateEnv, "c0020")
	if code2 != 0 {
		t.Fatalf("approve c0020 after non-approval edit exited %d:\n%s", code2, appOut2)
	}
	if strings.Contains(appOut2, "staged proof matches") {
		t.Fatalf("stale-tree proof must NOT skip gate:\n%s", appOut2)
	}
	if got := fx.gateCount(t); got != beforeInvalid+1 {
		t.Fatalf("expected 1 fallback gate run on stale-tree approve, ran %d", got-beforeInvalid)
	}

	// 3. Stale origin/main fallback runs full gate (R8), and restack --continue works on a conflicting staged raft (R8 / DR1 F3)
	wt3 := fx.seedReviewedRaft(t, "R0030", []string{"c0030"}, "z-nile/a3.txt")
	mustExecAC3(t, wt3, gateEnv, "./zn", "done", "R0030", "--stage")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "pull", "--ff-only", "-q", "origin", "main")
	writeFileAC3(t, filepath.Join(fx.mainDir, "z-nile/unrelated.txt"), "advance main\n", 0o644)
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "add", "z-nile/unrelated.txt")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "commit", "-q", "-m", "advance main non-conflicting")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "push", "-q", "origin", "main")
	beforeStaleMain := fx.gateCount(t)
	appOut3, code3 := fx.humanApprove(t, fx.mainDir, gateEnv, "c0030")
	if code3 != 0 {
		t.Fatalf("approve c0030 after origin/main advance exited %d:\n%s", code3, appOut3)
	}
	if got := fx.gateCount(t); got != beforeStaleMain+1 {
		t.Fatalf("expected 1 fallback gate run after origin/main advance, ran %d", got-beforeStaleMain)
	}

	// Conflicting origin/main advance on staged raft -> restack stops (exit 3), resolve, restack --continue succeeds
	wt4 := fx.seedReviewedRaft(t, "R0040", []string{"c0040"}, "z-nile/shared.txt")
	mustExecAC3(t, wt4, gateEnv, "./zn", "done", "R0040", "--stage")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "pull", "--ff-only", "-q", "origin", "main")
	writeFileAC3(t, filepath.Join(fx.mainDir, "z-nile/shared.txt"), "conflict on main\n", 0o644)
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "add", "z-nile/shared.txt")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "commit", "-q", "-m", "conflicting main edit")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "push", "-q", "origin", "main")
	_, _, rsCode := runExecAC3(t, wt4, baseEnv, "./zn", "restack", "R0040")
	if rsCode != 3 {
		t.Fatalf("expected restack R0040 to stop with exit 3 on conflict, got %d", rsCode)
	}
	writeFileAC3(t, filepath.Join(wt4, "z-nile/shared.txt"), "resolved both intents\n", 0o644)
	mustExecAC3(t, wt4, baseEnv, "git", "add", "z-nile/shared.txt")
	mustExecAC3(t, wt4, baseEnv, "./zn", "restack", "R0040", "--continue")

	// 4. Multi-member active raft: first approval preserves final stdout line & does NOT merge; second immediately lands (R7)
	wt5 := fx.seedReviewedRaft(t, "R0050", []string{"c0051", "c0052"}, "z-nile/a5.txt")
	mustExecAC3(t, wt5, gateEnv, "./zn", "done", "R0050", "--stage")
	app51, code51 := fx.humanApprove(t, fx.mainDir, gateEnv, "c0051")
	if code51 != 0 {
		t.Fatalf("approve c0051 exited %d:\n%s", code51, app51)
	}
	if !strings.Contains(app51, "It lands with R0050: pushed to R0050/2/c0052, nothing to publish.") {
		t.Fatalf("partial multi-member approve must preserve exact count() final line:\n%s", app51)
	}
	if fx.originHas(t, ".trackers/z-nile/rafts/done/R0050/R0050.md") {
		t.Fatalf("partial multi-member approval must NOT auto-merge R0050")
	}
	before52 := fx.gateCount(t)
	app52, code52 := fx.humanApprove(t, fx.mainDir, gateEnv, "c0052")
	if code52 != 0 {
		t.Fatalf("approve c0052 exited %d:\n%s", code52, app52)
	}
	if got := fx.gateCount(t); got != before52 {
		t.Fatalf("final member approve on staged multi-member raft should skip gate, ran %d", got-before52)
	}
	if !fx.originHas(t, ".trackers/z-nile/rafts/done/R0050/R0050.md") {
		t.Fatalf("final member approve must land R0050 onto origin/main")
	}

	// 5. Batch ./zn approve --apply <run> from main lands a staged active raft in one pass skipping gate (R9)
	wt6 := fx.seedReviewedRaft(t, "R0060", []string{"c0060"}, "z-nile/a6.txt")
	mustExecAC3(t, wt6, gateEnv, "./zn", "done", "R0060", "--stage")
	qOut := mustExecAC3(t, wt6, baseEnv, "./zn", "approve", "R0060", "--queue")
	runRe := regexp.MustCompile(`\.cache/approve/([A-Za-z0-9_-]+)/brief\.md`)
	rm := runRe.FindStringSubmatch(qOut)
	if rm == nil {
		t.Fatalf("could not parse run id from approve --queue output:\n%s", qOut)
	}
	runID := rm[1]
	mustExecAC3(t, fx.mainDir, baseEnv, "./zn", "approve", "--ruling", runID, "c0060", "approve")
	beforeApply := fx.gateCount(t)
	applyOut, applyCode := fx.humanApprove(t, fx.mainDir, gateEnv, "--apply", runID)
	if applyCode != 0 {
		t.Fatalf("approve --apply %s exited %d:\n%s", runID, applyCode, applyOut)
	}
	if got := fx.gateCount(t); got != beforeApply {
		t.Fatalf("approve --apply on staged active raft should skip gate, ran %d", got-beforeApply)
	}
	if !fx.originHas(t, ".trackers/z-nile/rafts/done/R0060/R0060.md") {
		t.Fatalf("approve --apply must land R0060 onto origin/main")
	}

	// 6. Backlog prepared issue approval publishes to origin/main and NEVER invokes done (R7 / Non-goal 3)
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "pull", "--ff-only", "-q", "origin", "main")
	backlogDoc := "---\nid: c0070\ntype: chore\ntitle: Backlog only\nslug: backlog-only\nraft: \ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\ncreated: 2026-12-06\nidea: challenged\nstatus: prepared-quiet-copper-falcon\n---\n\n# c0070\n\n## Problem\n- Backlog.\n\n## Solution\n- Backlog.\n\n## Design\n- Backlog.\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- ok\n"
	checkOK := "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\nfinish\n"
	writeFileAC3(t, filepath.Join(fx.mainDir, ".trackers/z-nile/issues/c0070/c0070.md"), backlogDoc, 0o644)
	writeFileAC3(t, filepath.Join(fx.mainDir, ".trackers/z-nile/issues/c0070/check.sh"), checkOK, 0o755)
	writeFileAC3(t, filepath.Join(fx.mainDir, ".trackers/z-nile/issues/c0070/explainer.html"), explainerHTMLAC3(t, "c0070", backlogDoc, checkOK, ""), 0o644)
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "add", "-A")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "commit", "-q", "-m", "tracker: new c0070")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "push", "-q", "origin", "main")
	appBacklog, codeBacklog := fx.humanApprove(t, fx.mainDir, gateEnv, "c0070")
	if codeBacklog != 0 {
		t.Fatalf("backlog approve c0070 exited %d:\n%s", codeBacklog, appBacklog)
	}
	if strings.Contains(appBacklog, "running ./zn done") {
		t.Fatalf("backlog approval must never invoke done:\n%s", appBacklog)
	}
	if !fx.originHas(t, ".trackers/z-nile/issues/c0070/approval.md") {
		t.Fatalf("backlog approval must publish approval.md to origin/main")
	}

	// 7. Synthetic active issue with missing raft document (c0369/approve-raft regression: store.Find must not crash) (R7)
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "pull", "--ff-only", "-q", "origin", "main")
	synthDoc := "---\nid: c0080\ntype: chore\ntitle: Synthetic active\nslug: synthetic-active\nraft: R0080\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\ncreated: 2026-12-06\nidea: challenged\nstatus: active-quiet-copper-falcon\n---\n\n# c0080\n\n## Problem\n- Synth.\n\n## Solution\n- Synth.\n\n## Design\n- Synth.\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- ok\n"
	writeFileAC3(t, filepath.Join(fx.mainDir, ".trackers/z-nile/issues/active/c0080/c0080.md"), synthDoc, 0o644)
	writeFileAC3(t, filepath.Join(fx.mainDir, ".trackers/z-nile/issues/active/c0080/check.sh"), checkOK, 0o755)
	writeFileAC3(t, filepath.Join(fx.mainDir, ".trackers/z-nile/issues/active/c0080/explainer.html"), explainerHTMLAC3(t, "c0080", synthDoc, checkOK, ""), 0o644)
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "add", "-A")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "commit", "-q", "-m", "seed synthetic active c0080 without raft doc")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "push", "-q", "origin", "main")
	wt80 := filepath.Join(fx.mainDir, ".worktree/R0080")
	mustExecAC3(t, fx.mainDir, baseEnv, "git", "worktree", "add", "-q", "-b", "R0080/1/c0080", wt80, "origin/main")
	mustExecAC3(t, wt80, baseEnv, "git", "push", "-q", "-u", "origin", "R0080/1/c0080")
	appSynth, codeSynth := fx.humanApprove(t, fx.mainDir, gateEnv, "c0080")
	if codeSynth != 0 {
		t.Fatalf("synthetic active issue without raft doc must not crash approve (code=%d):\n%s", codeSynth, appSynth)
	}
	if strings.Contains(appSynth, "running ./zn done") {
		t.Fatalf("synthetic active issue without raft doc must not invoke done:\n%s", appSynth)
	}
}
