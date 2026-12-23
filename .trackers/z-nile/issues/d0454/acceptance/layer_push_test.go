package d0454_acceptance_test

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

func goModuleRoot(t *testing.T) string {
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

func buildZn(t *testing.T, goRoot, outDir string) string {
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

type fx struct {
	tmp     string
	origin  string
	mainDir string
	other   string
	znBin   string
	stubs   string
	reject  string
}

func cleanEnv(tmp, znBin, stubs string, extra map[string]string) []string {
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
		"ZN_STAGE_DIR": true,
		"ZN_GO_BIN":    true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true, "ZN_TOP": true, "ZN_CWD": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"PICKMAN_PUBLISH": true, "PICKMAN_FENCE_SPECS": true, "PICKMAN_TEST_FENCE": true,
		"PICKMAN_DONE_GATE": true, "PICKMAN_PREFLIGHT": true, "PICKMAN_WATCH_NET": true,
		"AC_LIST": true, "ZN_RESTACK_KILL": true, "ZN_APPROVE_IN": true,
	}
	var pathVal string
	out := make([]string, 0, len(os.Environ())+16)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") || strings.HasPrefix(k, "GIT_CONFIG_") || strings.HasPrefix(k, "PICKMAN_FENCE_") || strings.HasPrefix(k, "ANTIGRAVITY_") || k == "ZN_CLI" {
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
		"ZN_APPROVE_NO_DONE=1",
	)
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func resolveExec(name string, env []string) string {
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

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, resolveExec(name, env), args...)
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

func mustCmd(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	out, errOut, code := runCmd(t, dir, env, name, args...)
	if code != 0 {
		t.Fatalf("%s %v exited %d:\nstdout:\n%s\nstderr:\n%s", name, args, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func newFixture(t *testing.T) *fx {
	t.Helper()
	goRoot := goModuleRoot(t)
	tmp := t.TempDir()
	znBin := buildZn(t, goRoot, tmp)
	origin := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	other := filepath.Join(tmp, "other")
	stubs := filepath.Join(tmp, "stubs")
	reject := filepath.Join(tmp, "reject-layers")

	for _, name := range []string{"open", "xdg-open"} {
		writeFile(t, filepath.Join(stubs, name), "#!/bin/sh\nexit 0\n", 0o755)
	}

	env := cleanEnv(tmp, znBin, stubs, nil)
	mustCmd(t, tmp, env, "git", "init", "--bare", "-b", "main", origin)
	mustCmd(t, tmp, env, "git", "clone", "-q", origin, mainDir)
	mustCmd(t, mainDir, env, "git", "config", "user.name", "d0454-test")
	mustCmd(t, mainDir, env, "git", "config", "user.email", "d0454-test@example.invalid")

	writeFile(t, filepath.Join(mainDir, "z-nile/projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile/settings.toml"),
		"[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n", 0o644)
	writeFile(t, filepath.Join(mainDir, ".trackers/next"),
		"issue 100 quiet-copper-falcon\nraft 100 quiet-copper-falcon\n", 0o644)
	writeFile(t, filepath.Join(mainDir, ".gitignore"),
		".cache/\n.worktree/\n.trackers/**/prompt.md\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"),
		"#!/usr/bin/env bash\npickman_guarded() { echo \"unguarded\"; }\n", 0o755)
	writeFile(t, filepath.Join(mainDir, "z-nile/check.sh"),
		"#!/usr/bin/env bash\nexit 0\n", 0o755)
	writeFile(t, filepath.Join(mainDir, "z-nile/lib/ac.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\nZN_ROOT=\"$(git rev-parse --show-toplevel)\"\ncd \"$ZN_ROOT/z-nile\"\n_ac_fail=0\ncheck() {\n  local label=\"$1\"; shift\n  if [[ -n ${AC_LIST:-} ]]; then echo \"LIST  $label\"; return 0; fi\n  if \"$@\"; then echo \"PASS  $label\"; else echo \"FAIL  $label\"; _ac_fail=1; fi\n}\nfinish() { exit $_ac_fail; }\n", 0o755)
	writeFile(t, filepath.Join(mainDir, "z-nile/templates/prompt.md"), "# Prompt {{RAFT_ID}}\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile/templates/raft/doc.md"), "---\nid: {{ID}}\n---\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile/templates/raft/check.sh"), "#!/usr/bin/env bash\n", 0o755)
	writeFile(t, filepath.Join(mainDir, "z-nile/templates/issue/doc.md"), "---\nid: {{ID}}\n---\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile/templates/issue/check.sh"), "#!/usr/bin/env bash\n", 0o755)
	writeFile(t, filepath.Join(mainDir, "zn"),
		"#!/usr/bin/env bash\nset -euo pipefail\ntop=\"$(cd \"$(dirname \"$0\")\" && pwd -P)\"\nZN_LAUNCHER_TOP=\"$top\" exec \"$ZN_GO_BIN\" \"$@\"\n", 0o755)
	writeFile(t, filepath.Join(mainDir, "z-nile/shared.txt"), "base\n", 0o644)

	mustCmd(t, mainDir, env, "git", "add", "-A")
	mustCmd(t, mainDir, env, "git", "commit", "-q", "-m", "seed fixture")
	mustCmd(t, mainDir, env, "git", "push", "-q", "-u", "origin", "main")

	hook := fmt.Sprintf("#!/bin/sh\ncase \"$1\" in refs/heads/R*/*/*)\n  if [ -f %q ]; then echo 'rejected on purpose' >&2; exit 1; fi ;;\nesac\nexit 0\n", reject)
	writeFile(t, filepath.Join(origin, "hooks/update"), hook, 0o755)

	mustCmd(t, tmp, env, "git", "clone", "-q", origin, other)
	mustCmd(t, other, env, "git", "config", "user.name", "other-clone")
	mustCmd(t, other, env, "git", "config", "user.email", "other@example.invalid")

	return &fx{tmp: tmp, origin: origin, mainDir: mainDir, other: other, znBin: znBin, stubs: stubs, reject: reject}
}

func (f *fx) env(extra map[string]string) []string {
	return cleanEnv(f.tmp, f.znBin, f.stubs, extra)
}

func (f *fx) pushedRef(t *testing.T, dir, layer string) string {
	t.Helper()
	out, _, code := runCmd(t, dir, f.env(nil), "git", "rev-parse", "--verify", "refs/zn/pushed/"+layer)
	if code != 0 {
		return ""
	}
	return strings.TrimSpace(out)
}

func (f *fx) setReject(t *testing.T, on bool) {
	t.Helper()
	if on {
		writeFile(t, f.reject, "1\n", 0o644)
	} else {
		_ = os.Remove(f.reject)
	}
}

func (f *fx) elsewhereMain(t *testing.T, path, content, msg string) {
	t.Helper()
	env := f.env(nil)
	mustCmd(t, f.other, env, "git", "fetch", "-q", "origin")
	mustCmd(t, f.other, env, "git", "checkout", "-q", "-B", "main", "origin/main")
	writeFile(t, filepath.Join(f.other, path), content, 0o644)
	mustCmd(t, f.other, env, "git", "add", path)
	mustCmd(t, f.other, env, "git", "commit", "-q", "-m", msg)
	mustCmd(t, f.other, env, "git", "push", "-q", "origin", "main")
}

func (f *fx) seedRaft(t *testing.T, raftID string, issueIDs []string, designState string) {
	t.Helper()
	env := f.env(nil)
	root := ".trackers/z-nile"
	checkOK := "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\nfinish\n"
	for _, id := range issueIDs {
		doc := fmt.Sprintf(`---
id: %s
type: chore
title: Task %s
slug: task-%s
raft: %s
depends_on: []
emergent: false
design: %s
risk: easy
created: 2026-12-21
status: prepared-quiet-copper-falcon
---

# %s: Task %s

## Problem
- Need %s.

## Solution
- Do %s.

## Design
### Short note
- Problem: Need %s.
- Change: Write %s.txt.
- Files: `+"`z-nile/%s.txt`"+`
- Test: `+"`check.sh`"+`
- Risk: Low.

## Regression guard
Overrides: none

## Test plan
- check.sh :: AC1 -> AC1

## Acceptance criteria
### Checked
- AC1: %s passes
`, id, id, id, raftID, designState, id, id, id, id, id, id, id, id)
		writeFile(t, filepath.Join(f.mainDir, root, "issues", id, id+".md"), doc, 0o644)
		writeFile(t, filepath.Join(f.mainDir, root, "issues", id, "check.sh"), checkOK, 0o755)
		writeFile(t, filepath.Join(f.mainDir, root, "issues", id, "acceptance/.gitkeep"), "", 0o644)
		writeFile(t, filepath.Join(f.mainDir, "z-nile", id+".txt"), "seed\n", 0o644)
	}
	raftDoc := fmt.Sprintf(`---
id: %s
type: chore
title: Raft %s
slug: raft-%s
issues: [%s]
design: %s
risk: easy
created: 2026-12-21
status: prepared-quiet-copper-falcon
---

# %s: Raft %s

## Theme
Layer push test.

## Order & dependencies
%s
`, raftID, raftID, raftID, strings.Join(issueIDs, ", "), designState, raftID, raftID, strings.Join(issueIDs, "\n"))
	writeFile(t, filepath.Join(f.mainDir, root, "rafts", raftID, raftID+".md"), raftDoc, 0o644)
	writeFile(t, filepath.Join(f.mainDir, root, "rafts", raftID, "check.sh"), checkOK, 0o755)
	mustCmd(t, f.mainDir, env, "git", "add", "-A")
	mustCmd(t, f.mainDir, env, "git", "commit", "-q", "-m", "tracker: new "+strings.Join(issueIDs, " ")+" "+raftID)
	mustCmd(t, f.mainDir, env, "git", "push", "-q", "origin", "main")
}

func (f *fx) readyAndStart(t *testing.T, raftID, issueID string) (wt, layer string) {
	t.Helper()
	env := f.env(nil)
	mustCmd(t, f.mainDir, env, "./zn", "ready", raftID)
	wt = mustCmd(t, f.mainDir, env, "./zn", "worktree", raftID)
	mustCmd(t, wt, env, "./zn", "start", raftID)
	layer = mustCmd(t, wt, env, "git", "branch", "--show-current")
	writeFile(t, filepath.Join(wt, "z-nile", issueID+".txt"), "work "+issueID+"\n", 0o644)
	mustCmd(t, wt, env, "git", "add", "z-nile/"+issueID+".txt")
	mustCmd(t, wt, env, "git", "commit", "-q", "-m", "work "+issueID)
	mustCmd(t, wt, env, "./zn", "finish", issueID)
	return wt, layer
}

func (f *fx) approveTTY(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = "'" + strings.ReplaceAll(a, "'", "'\\''") + "'"
	}
	scriptLine := fmt.Sprintf("yes y | script -q /dev/null sh -c '%s approve %s; echo \"zn-exit=$?\"'", f.znBin, strings.Join(quoted, " "))
	out, errOut, _ := runCmd(t, dir, f.env(nil), "sh", "-c", scriptLine)
	combined := out + errOut
	idx := strings.LastIndex(combined, "zn-exit=")
	if idx < 0 {
		t.Fatalf("missing zn-exit in approve output:\n%s", combined)
	}
	codeStr := strings.TrimSpace(strings.SplitN(combined[idx+len("zn-exit="):], "\n", 2)[0])
	code := -1
	_, _ = fmt.Sscanf(codeStr, "%d", &code)
	return combined, code
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (f *fx) writeExplainer(t *testing.T, dir, id string) string {
	t.Helper()
	out, errOut, _ := runCmd(t, dir, f.env(nil), "./zn", "explain", id)
	var rel, hash string
	for _, line := range strings.Split(out+"\n"+errOut, "\n") {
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
		`<section id="changes"><ul><li><code>z-nile/` + id + `.txt</code></li></ul></section>` +
		`<section id="after"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="60" height="20"/></svg></section>` +
		`<section id="choices"><div class="choice"><h3>One</h3><ul class="pros"><li>Good.</li></ul><ul class="cons"><li>Cost.</li></ul></div></section>` +
		`</body></html>` + "\n"
	writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), html, 0o644)
	return rel
}

func (f *fx) addBuildGuess(t *testing.T, wt, id string) {
	t.Helper()
	env := f.env(nil)
	mustCmd(t, wt, env, "./zn", "guess", id, "--step", "build", "--open", "which format", "--chose", "value-"+id, "--why", "test guess "+sha256Hex(id)[:6])
	explRel := f.writeExplainer(t, wt, id)
	mustCmd(t, wt, env, "git", "add", ".trackers/z-nile/issues/active/"+id+"/guesses.md", explRel)
	mustCmd(t, wt, env, "git", "commit", "-q", "-m", "guess "+id)
	mustCmd(t, wt, env, "git", "push", "-q", "origin", mustCmd(t, wt, env, "git", "branch", "--show-current"))
}

// AC1: ./zn commit on a layer branch writes refs/zn/pushed/<layer> after exit 0 and leaves it alone on push failure.
func TestD0454AC1_CommitRecordsPushedTip(t *testing.T) {
	f := newFixture(t)
	env := f.env(nil)
	f.seedRaft(t, "R0010", []string{"c0010"}, "ready")
	wt, layer := f.readyAndStart(t, "R0010", "c0010")
	before := f.pushedRef(t, wt, layer)
	if before == "" {
		t.Fatalf("expected finish to record refs/zn/pushed/%s", layer)
	}

	writeFile(t, filepath.Join(wt, "z-nile/c0010.txt"), "commit-ok\n", 0o644)
	mustCmd(t, wt, env, "./zn", "commit", "-m", "commit update")
	head := mustCmd(t, wt, env, "git", "rev-parse", "HEAD")
	if got := f.pushedRef(t, wt, layer); got != head {
		t.Fatalf("after successful ./zn commit: refs/zn/pushed/%s = %q, want %q (before=%q)", layer, got, head, before)
	}

	f.setReject(t, true)
	writeFile(t, filepath.Join(wt, "z-nile/c0010.txt"), "commit-fail\n", 0o644)
	_, _, code := runCmd(t, wt, env, "./zn", "commit", "-m", "commit rejected")
	f.setReject(t, false)
	if code == 0 {
		t.Fatalf("expected ./zn commit to fail when origin rejects layer push")
	}
	if got := f.pushedRef(t, wt, layer); got != head {
		t.Fatalf("after failed ./zn commit: refs/zn/pushed/%s changed to %q, want unchanged %q", layer, got, head)
	}
}

// AC2: ./zn approve on every layer push path (single active, single worktree layer, batch active, batch worktree layer, batch origin layer) records refs/zn/pushed/<layer> only after exit 0.
func TestD0454AC2_ApproveRecordsPushedTip(t *testing.T) {
	f := newFixture(t)
	env := f.env(nil)

	// 1. Single active raft worktree push (countActive -> w.push)
	f.seedRaft(t, "R0010", []string{"c0010"}, "ready")
	wt1, layer1 := f.readyAndStart(t, "R0010", "c0010")
	f.addBuildGuess(t, wt1, "c0010")
	mustCmd(t, wt1, env, "./zn", "finish", "c0010")
	if out, code := f.approveTTY(t, f.mainDir, "c0010"); code != 0 {
		t.Fatalf("single active approve failed (%d):\n%s", code, out)
	}
	tip1 := mustCmd(t, f.origin, env, "git", "rev-parse", "refs/heads/"+layer1)
	if got := f.pushedRef(t, f.mainDir, layer1); got != tip1 {
		t.Errorf("single active approve: refs/zn/pushed/%s = %q, want %q", layer1, got, tip1)
	}

	// 2. Single worktree layer-branch push (pushBranch -> w.push) + push failure leaves ref alone
	f.seedRaft(t, "R0011", []string{"c0011"}, "draft")
	wt2 := filepath.Join(f.tmp, "wt-r0011")
	layer2 := "R0011/1/c0011"
	mustCmd(t, f.mainDir, env, "git", "worktree", "add", "-q", "-b", layer2, wt2, "origin/main")
	doc11Path := filepath.Join(wt2, ".trackers/z-nile/issues/c0011/c0011.md")
	doc11, err := os.ReadFile(doc11Path)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, doc11Path, strings.Replace(string(doc11), "design: draft", "design: ready", 1), 0o644)
	f.writeExplainer(t, wt2, "c0011")
	mustCmd(t, wt2, env, "git", "add", "-A")
	mustCmd(t, wt2, env, "git", "commit", "-q", "-m", "c0011 ready on layer")
	mustCmd(t, wt2, env, "git", "push", "-q", "-u", "origin", layer2)
	seed2 := mustCmd(t, wt2, env, "git", "rev-parse", "HEAD")
	mustCmd(t, wt2, env, "git", "update-ref", "refs/zn/pushed/"+layer2, seed2)
	if out, code := f.approveTTY(t, wt2, "c0011"); code != 0 {
		t.Fatalf("single worktree layer approve failed (%d):\n%s", code, out)
	}
	tip2 := mustCmd(t, f.origin, env, "git", "rev-parse", "refs/heads/"+layer2)
	if got := f.pushedRef(t, wt2, layer2); got != tip2 || tip2 == seed2 {
		t.Errorf("single worktree layer approve: refs/zn/pushed/%s = %q, origin = %q (seed=%q)", layer2, got, tip2, seed2)
	}

	// Push failure on worktree layer branch leaves refs/zn/pushed unchanged
	beforeFail2 := f.pushedRef(t, wt2, layer2)
	mustCmd(t, wt2, env, "./zn", "guess", "c0011", "--step", "design", "--open", "q", "--chose", "a", "--why", "b")
	f.writeExplainer(t, wt2, "c0011")
	f.setReject(t, true)
	_, codeFail := f.approveTTY(t, wt2, "c0011")
	f.setReject(t, false)
	if codeFail == 0 {
		t.Errorf("expected worktree layer approve to fail when origin rejects push")
	}
	if got := f.pushedRef(t, wt2, layer2); got != beforeFail2 {
		t.Errorf("failed worktree layer approve changed refs/zn/pushed/%s to %q, want %q", layer2, got, beforeFail2)
	}

	// 3. Batch active raft worktree push (pushActiveLayersBatch)
	f.seedRaft(t, "R0012", []string{"c0012", "c0013"}, "ready")
	wt3, _ := f.readyAndStart(t, "R0012", "c0012")
	f.addBuildGuess(t, wt3, "c0012")
	mustCmd(t, wt3, env, "./zn", "finish", "c0012")
	mustCmd(t, wt3, env, "./zn", "start", "R0012")
	layer3 := mustCmd(t, wt3, env, "git", "branch", "--show-current")
	writeFile(t, filepath.Join(wt3, "z-nile/c0013.txt"), "work c0013\n", 0o644)
	mustCmd(t, wt3, env, "git", "add", "z-nile/c0013.txt")
	mustCmd(t, wt3, env, "git", "commit", "-q", "-m", "work c0013")
	f.addBuildGuess(t, wt3, "c0013")
	mustCmd(t, wt3, env, "./zn", "finish", "c0013")
	if out, code := f.approveTTY(t, f.mainDir, "c0012", "c0013"); code != 0 {
		t.Fatalf("batch active approve failed (%d):\n%s", code, out)
	}
	tip3 := mustCmd(t, f.origin, env, "git", "rev-parse", "refs/heads/"+layer3)
	if got := f.pushedRef(t, f.mainDir, layer3); got != tip3 {
		t.Errorf("batch active approve: refs/zn/pushed/%s = %q, want %q", layer3, got, tip3)
	}

	// 4. Batch worktree layer-branch push (pushWorktreeBranchesBatch)
	f.seedRaft(t, "R0013", []string{"c0014", "c0015"}, "draft")
	wt4 := filepath.Join(f.tmp, "wt-r0013")
	layer4 := "R0013/2/c0015"
	mustCmd(t, f.mainDir, env, "git", "worktree", "add", "-q", "-b", layer4, wt4, "origin/main")
	for _, id := range []string{"c0014", "c0015"} {
		p := filepath.Join(wt4, ".trackers/z-nile/issues", id, id+".md")
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			t.Fatal(rerr)
		}
		writeFile(t, p, strings.Replace(string(raw), "design: draft", "design: ready", 1), 0o644)
		f.writeExplainer(t, wt4, id)
	}
	mustCmd(t, wt4, env, "git", "add", "-A")
	mustCmd(t, wt4, env, "git", "commit", "-q", "-m", "c0014 c0015 ready on layer")
	mustCmd(t, wt4, env, "git", "push", "-q", "-u", "origin", layer4)
	seed4 := mustCmd(t, wt4, env, "git", "rev-parse", "HEAD")
	mustCmd(t, wt4, env, "git", "update-ref", "refs/zn/pushed/"+layer4, seed4)
	if out, code := f.approveTTY(t, wt4, "c0014", "c0015"); code != 0 {
		t.Fatalf("batch worktree layer approve failed (%d):\n%s", code, out)
	}
	tip4 := mustCmd(t, f.origin, env, "git", "rev-parse", "refs/heads/"+layer4)
	if got := f.pushedRef(t, wt4, layer4); got != tip4 || tip4 == seed4 {
		t.Errorf("batch worktree layer approve: refs/zn/pushed/%s = %q, origin = %q (seed=%q)", layer4, got, tip4, seed4)
	}

	// 5. Batch origin-layer plumbing push (approveOriginLayerBatch)
	f.seedRaft(t, "R0014", []string{"c0016", "c0017"}, "ready")
	wt5, _ := f.readyAndStart(t, "R0014", "c0016")
	f.addBuildGuess(t, wt5, "c0016")
	mustCmd(t, wt5, env, "./zn", "finish", "c0016")
	mustCmd(t, wt5, env, "./zn", "start", "R0014")
	layer5 := mustCmd(t, wt5, env, "git", "branch", "--show-current")
	writeFile(t, filepath.Join(wt5, "z-nile/c0017.txt"), "work c0017\n", 0o644)
	mustCmd(t, wt5, env, "git", "add", "z-nile/c0017.txt")
	mustCmd(t, wt5, env, "git", "commit", "-q", "-m", "work c0017")
	f.addBuildGuess(t, wt5, "c0017")
	mustCmd(t, wt5, env, "./zn", "finish", "c0017")
	mustCmd(t, f.mainDir, env, "git", "worktree", "remove", "--force", wt5)
	if out, code := f.approveTTY(t, f.mainDir, "c0016", "c0017"); code != 0 {
		t.Fatalf("batch origin-layer approve failed (%d):\n%s", code, out)
	}
	tip5 := mustCmd(t, f.origin, env, "git", "rev-parse", "refs/heads/"+layer5)
	if got := f.pushedRef(t, f.mainDir, layer5); got != tip5 {
		t.Errorf("batch origin-layer approve: refs/zn/pushed/%s = %q, want %q", layer5, got, tip5)
	}
}

// AC3: start, finish, and restack each write refs/zn/pushed/<layer> only after exit 0 and leave it unchanged on push failure.
func TestD0454AC3_StartFinishRestackRecordPushedTip(t *testing.T) {
	f := newFixture(t)
	env := f.env(nil)
	f.seedRaft(t, "R0020", []string{"c0020"}, "ready")
	mustCmd(t, f.mainDir, env, "./zn", "ready", "R0020")
	wt := mustCmd(t, f.mainDir, env, "./zn", "worktree", "R0020")
	mustCmd(t, wt, env, "./zn", "start", "R0020")
	layer := mustCmd(t, wt, env, "git", "branch", "--show-current")
	startTip := mustCmd(t, wt, env, "git", "rev-parse", "HEAD")
	if got := f.pushedRef(t, wt, layer); got != startTip {
		t.Fatalf("start: refs/zn/pushed/%s = %q, want %q", layer, got, startTip)
	}

	writeFile(t, filepath.Join(wt, "z-nile/c0020.txt"), "work c0020\n", 0o644)
	mustCmd(t, wt, env, "git", "add", "z-nile/c0020.txt")
	mustCmd(t, wt, env, "git", "commit", "-q", "-m", "work c0020")
	f.setReject(t, true)
	_, _, fcode := runCmd(t, wt, env, "./zn", "finish", "c0020")
	f.setReject(t, false)
	if fcode == 0 {
		t.Fatalf("expected finish to fail when origin rejects push")
	}
	if got := f.pushedRef(t, wt, layer); got != startTip {
		t.Fatalf("failed finish changed refs/zn/pushed/%s to %q, want %q", layer, got, startTip)
	}
	mustCmd(t, wt, env, "./zn", "finish", "c0020")
	finTip := mustCmd(t, wt, env, "git", "rev-parse", "HEAD")
	if got := f.pushedRef(t, wt, layer); got != finTip {
		t.Fatalf("finish: refs/zn/pushed/%s = %q, want %q", layer, got, finTip)
	}

	f.elsewhereMain(t, "z-nile/other.txt", "moved\n", "main moved")
	f.setReject(t, true)
	_, _, rcode := runCmd(t, wt, env, "./zn", "restack", "R0020")
	f.setReject(t, false)
	if rcode == 0 {
		t.Fatalf("expected restack to fail when origin rejects push")
	}
	if got := f.pushedRef(t, wt, layer); got != finTip {
		t.Fatalf("failed restack changed refs/zn/pushed/%s to %q, want %q", layer, got, finTip)
	}
	mustCmd(t, wt, env, "./zn", "restack", "R0020", "--abort")
	mustCmd(t, wt, env, "./zn", "restack", "R0020")
	reTip := mustCmd(t, wt, env, "git", "rev-parse", "HEAD")
	if got := f.pushedRef(t, wt, layer); got != reTip {
		t.Fatalf("restack: refs/zn/pushed/%s = %q, want %q", layer, got, reTip)
	}
}

// AC4: After a ./zn commit push on a layer, restack does not refuse it as "someone else's work" on any of the five routes.
func TestD0454AC4_CommitThenRestackRoutes(t *testing.T) {
	// Route (a): conflict then --continue (conflict still requires resolution)
	t.Run("conflict-continue", func(t *testing.T) {
		f := newFixture(t)
		env := f.env(nil)
		f.seedRaft(t, "R0030", []string{"c0030"}, "ready")
		wt, layer := f.readyAndStart(t, "R0030", "c0030")
		writeFile(t, filepath.Join(wt, "z-nile/shared.txt"), "layer-change\n", 0o644)
		mustCmd(t, wt, env, "./zn", "commit", "-m", "touch shared")
		f.elsewhereMain(t, "z-nile/shared.txt", "main-change\n", "main shared")
		_, errOut, code := runCmd(t, wt, env, "./zn", "restack", "R0030")
		if code != 3 {
			t.Fatalf("expected conflict exit 3, got %d: %s", code, errOut)
		}
		if strings.Contains(errOut, "someone else's work") {
			t.Fatalf("restack falsely refused as someone else's work: %s", errOut)
		}
		writeFile(t, filepath.Join(wt, "z-nile/shared.txt"), "resolved\n", 0o644)
		mustCmd(t, wt, env, "git", "add", "z-nile/shared.txt")
		out, errCont, contCode := runCmd(t, wt, env, "./zn", "restack", "R0030", "--continue")
		if contCode != 0 {
			t.Fatalf("continue failed (%d):\n%s\n%s", contCode, out, errCont)
		}
		if got := f.pushedRef(t, wt, layer); got != mustCmd(t, f.origin, env, "git", "rev-parse", "refs/heads/"+layer) {
			t.Fatalf("refs/zn/pushed/%s out of sync after continue", layer)
		}
	})

	// Route (b): red check then plain restack (stops red until fixed)
	t.Run("red-check-rerun", func(t *testing.T) {
		f := newFixture(t)
		env := f.env(nil)
		f.seedRaft(t, "R0031", []string{"c0031"}, "ready")
		wt, _ := f.readyAndStart(t, "R0031", "c0031")
		chk := filepath.Join(wt, ".trackers/z-nile/issues/active/c0031/check.sh")
		writeFile(t, chk, "#!/usr/bin/env bash\ntest -f \"$(git rev-parse --show-toplevel)/z-nile/pass.flag\"\n", 0o755)
		mustCmd(t, wt, env, "./zn", "commit", "-m", "conditional check")
		f.elsewhereMain(t, "z-nile/other.txt", "moved\n", "main moved")
		_, errOut, code := runCmd(t, wt, env, "./zn", "restack", "R0031")
		if code == 0 || strings.Contains(errOut, "someone else's work") {
			t.Fatalf("expected red check stop (not foreign), code=%d err=%s", code, errOut)
		}
		writeFile(t, filepath.Join(wt, "z-nile/pass.flag"), "ok\n", 0o644)
		mustCmd(t, wt, env, "git", "add", "z-nile/pass.flag")
		mustCmd(t, wt, env, "git", "commit", "-q", "-m", "fix check")
		out2, err2, code2 := runCmd(t, wt, env, "./zn", "restack", "R0031")
		if code2 != 0 {
			t.Fatalf("rerun restack failed (%d):\n%s\n%s", code2, out2, err2)
		}
	})

	// Route (c): check exit 75 then rerun (Go currently stops non-zero as red; rerun succeeds without foreign refusal)
	t.Run("exit-75-rerun", func(t *testing.T) {
		f := newFixture(t)
		env := f.env(nil)
		f.seedRaft(t, "R0032", []string{"c0032"}, "ready")
		wt, _ := f.readyAndStart(t, "R0032", "c0032")
		chk := filepath.Join(wt, ".trackers/z-nile/issues/active/c0032/check.sh")
		writeFile(t, chk, "#!/usr/bin/env bash\nif [ ! -f \"$(git rev-parse --show-toplevel)/z-nile/go.flag\" ]; then exit 75; fi\nexit 0\n", 0o755)
		mustCmd(t, wt, env, "./zn", "commit", "-m", "exit 75 check")
		f.elsewhereMain(t, "z-nile/other.txt", "moved\n", "main moved")
		_, errOut, code := runCmd(t, wt, env, "./zn", "restack", "R0032")
		if code == 0 || strings.Contains(errOut, "someone else's work") {
			t.Fatalf("expected non-zero stop on exit 75 (not foreign), code=%d err=%s", code, errOut)
		}
		writeFile(t, filepath.Join(wt, "z-nile/go.flag"), "ok\n", 0o644)
		mustCmd(t, wt, env, "git", "add", "z-nile/go.flag")
		mustCmd(t, wt, env, "git", "commit", "-q", "-m", "unblock check")
		out2, err2, code2 := runCmd(t, wt, env, "./zn", "restack", "R0032")
		if code2 != 0 {
			t.Fatalf("rerun restack after exit 75 failed (%d):\n%s\n%s", code2, out2, err2)
		}
	})

	// Route (d): run killed after rebase and before push (ZN_RESTACK_KILL=before-push)
	t.Run("killed-before-push", func(t *testing.T) {
		f := newFixture(t)
		env := f.env(nil)
		f.seedRaft(t, "R0033", []string{"c0033"}, "ready")
		wt, _ := f.readyAndStart(t, "R0033", "c0033")
		writeFile(t, filepath.Join(wt, "z-nile/c0033.txt"), "committed\n", 0o644)
		mustCmd(t, wt, env, "./zn", "commit", "-m", "commit before kill")
		f.elsewhereMain(t, "z-nile/other.txt", "moved\n", "main moved")
		_, errKill, killCode := runCmd(t, wt, f.env(map[string]string{"ZN_RESTACK_KILL": "before-push"}), "./zn", "restack", "R0033")
		if killCode != 137 {
			t.Fatalf("expected kill exit 137, got %d: %s", killCode, errKill)
		}
		out2, err2, code2 := runCmd(t, wt, env, "./zn", "restack", "R0033")
		if code2 != 0 {
			t.Fatalf("rerun restack after kill failed (%d):\n%s\n%s", code2, out2, err2)
		}
	})

	// Route (e): hand amend after ./zn commit push
	t.Run("hand-amend", func(t *testing.T) {
		f := newFixture(t)
		env := f.env(nil)
		f.seedRaft(t, "R0034", []string{"c0034"}, "ready")
		wt, _ := f.readyAndStart(t, "R0034", "c0034")
		writeFile(t, filepath.Join(wt, "z-nile/c0034.txt"), "committed\n", 0o644)
		mustCmd(t, wt, env, "./zn", "commit", "-m", "commit before amend")
		writeFile(t, filepath.Join(wt, "z-nile/c0034.txt"), "amended\n", 0o644)
		mustCmd(t, wt, env, "git", "add", "z-nile/c0034.txt")
		mustCmd(t, wt, env, "git", "commit", "-q", "--amend", "--no-edit")
		out2, err2, code2 := runCmd(t, wt, env, "./zn", "restack", "R0034")
		if code2 != 0 {
			t.Fatalf("restack after hand amend failed (%d):\n%s\n%s", code2, out2, err2)
		}
	})
}

// AC5: After a ./zn approve push on a layer, restack does not refuse that layer as "someone else's work" on amend or conflict+--continue.
func TestD0454AC5_ApproveThenRestack(t *testing.T) {
	f := newFixture(t)
	env := f.env(nil)
	f.seedRaft(t, "R0040", []string{"c0040", "c0041"}, "ready")
	wt, _ := f.readyAndStart(t, "R0040", "c0040")
	writeFile(t, filepath.Join(wt, "z-nile/shared.txt"), "layer-shared\n", 0o644)
	mustCmd(t, wt, env, "git", "add", "z-nile/shared.txt")
	mustCmd(t, wt, env, "git", "commit", "-q", "-m", "touch shared")
	f.addBuildGuess(t, wt, "c0040")
	mustCmd(t, wt, env, "./zn", "finish", "c0040")
	mustCmd(t, wt, env, "./zn", "start", "R0040")
	writeFile(t, filepath.Join(wt, "z-nile/c0041.txt"), "work c0041\n", 0o644)
	mustCmd(t, wt, env, "git", "add", "z-nile/c0041.txt")
	mustCmd(t, wt, env, "git", "commit", "-q", "-m", "work c0041")
	f.addBuildGuess(t, wt, "c0041")
	mustCmd(t, wt, env, "./zn", "finish", "c0041")

	// Batch active approve pushes origin/R0040/2/c0041.
	if out, code := f.approveTTY(t, f.mainDir, "c0040", "c0041"); code != 0 {
		t.Fatalf("approve failed (%d):\n%s", code, out)
	}
	// Hand amend after approve push must be trusted by restack.
	writeFile(t, filepath.Join(wt, "z-nile/c0041.txt"), "amended c0041\n", 0o644)
	mustCmd(t, wt, env, "git", "add", "z-nile/c0041.txt")
	mustCmd(t, wt, env, "git", "commit", "-q", "--amend", "--no-edit")
	if out, errOut, code := runCmd(t, wt, env, "./zn", "restack", "R0040"); code != 0 {
		t.Fatalf("restack after approve + amend failed (%d):\n%s\n%s", code, out, errOut)
	}

	// Conflict after approve push still requires resolution and is not refused as foreign.
	f.elsewhereMain(t, "z-nile/shared.txt", "main-conflict\n", "main shared")
	_, errOut, code := runCmd(t, wt, env, "./zn", "restack", "R0040")
	if code != 3 || strings.Contains(errOut, "someone else's work") {
		t.Fatalf("expected conflict exit 3 (not foreign), code=%d err=%s", code, errOut)
	}
	writeFile(t, filepath.Join(wt, "z-nile/shared.txt"), "resolved-after-approve\n", 0o644)
	mustCmd(t, wt, env, "git", "add", "z-nile/shared.txt")
	if out, errOut, code := runCmd(t, wt, env, "./zn", "restack", "R0040", "--continue"); code != 0 {
		t.Fatalf("continue after approve conflict failed (%d):\n%s\n%s", code, out, errOut)
	}
}

// AC6: Restack keeps refusing a diverged layer whose origin tip != refs/zn/pushed/<layer>, and keeps taking origin's tip when local holds no extra commits.
func TestD0454AC6_RestackForeignAndOriginOnlyGuards(t *testing.T) {
	f := newFixture(t)
	env := f.env(nil)
	f.seedRaft(t, "R0050", []string{"c0050"}, "ready")
	wt, layer := f.readyAndStart(t, "R0050", "c0050")
	baseTip := mustCmd(t, wt, env, "git", "rev-parse", "HEAD")

	// Another clone pushes a new commit to origin/<layer>; refs/zn/pushed/<layer> stays at baseTip.
	mustCmd(t, f.other, env, "git", "fetch", "-q", "origin")
	mustCmd(t, f.other, env, "git", "checkout", "-q", "-B", layer, "origin/"+layer)
	writeFile(t, filepath.Join(f.other, "z-nile/c0050.txt"), "from-other-clone\n", 0o644)
	mustCmd(t, f.other, env, "git", "add", "z-nile/c0050.txt")
	mustCmd(t, f.other, env, "git", "commit", "-q", "-m", "other commit")
	mustCmd(t, f.other, env, "git", "push", "-q", "origin", layer)
	otherTip := mustCmd(t, f.other, env, "git", "rev-parse", "HEAD")

	// Case 1: local has an extra commit -> diverged and foreign -> refused as "someone else's work"
	writeFile(t, filepath.Join(wt, "z-nile/c0050.txt"), "local-diverge\n", 0o644)
	mustCmd(t, wt, env, "git", "add", "z-nile/c0050.txt")
	mustCmd(t, wt, env, "git", "commit", "-q", "-m", "local diverge")
	_, errOut, code := runCmd(t, wt, env, "./zn", "restack", "R0050")
	if code == 0 || !strings.Contains(errOut, "someone else's work") {
		t.Fatalf("expected foreign refusal, code=%d err=%s", code, errOut)
	}

	// Case 2: local holds no commit origin lacks -> restack takes origin's tip whoever pushed it
	mustCmd(t, wt, env, "git", "reset", "-q", "--hard", baseTip)
	f.elsewhereMain(t, "z-nile/other.txt", "moved\n", "main moved")
	out, errOut, code := runCmd(t, wt, env, "./zn", "restack", "R0050")
	if code != 0 {
		t.Fatalf("restack with no local extra commits failed (%d):\n%s\n%s", code, out, errOut)
	}
	content := mustCmd(t, f.origin, env, "git", "show", "refs/heads/"+layer+":z-nile/c0050.txt")
	if content != "from-other-clone" {
		t.Fatalf("expected restack to take origin's tip (%s), got content %q", otherTip, content)
	}
}
