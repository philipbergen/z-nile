package f0482_acceptance_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func goRootAC3(t *testing.T) string {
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

func buildBinAC3(t *testing.T, goRoot, outDir, name, pkg string) string {
	t.Helper()
	bin := filepath.Join(outDir, name)
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, pkg)
	cmd.Dir = goRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build %s failed (%v):\n%s\n%s", pkg, err, stdout.String(), stderr.String())
	}
	return bin
}

func fxEnvAC3(tmp, znBin, znliveBin, stateDir, repoDir string) []string {
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_APPROVE_SESSION": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true, "ZN_WORKER": true, "ZN_PUBLISH_BROKER": true,
		"ZN_PUBLISH_TOKEN": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"PICKMAN_PUBLISH": true, "PICKMAN_FENCE_SPECS": true, "PICKMAN_TEST_FENCE": true,
	}
	out := make([]string, 0, len(os.Environ())+12)
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") || strings.HasPrefix(k, "GIT_CONFIG_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+tmp,
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_GO_BIN="+znBin,
		"ZN_PREBUILT_ZN="+znBin,
		"ZN_LIVE=",
		"ZN_LIVE_DIR="+stateDir,
		"ZN_LIVE_ROOT="+repoDir,
		"ZN_LIVE_BIN="+znliveBin,
	)
}

func runCmdAC3(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(name, args...)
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

func mustGitAC3(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	so, se, code := runCmdAC3(t, dir, env, "git", args...)
	if code != 0 {
		t.Fatalf("git %v in %s failed (%d):\nstdout:%s\nstderr:%s", args, dir, code, so, se)
	}
	return so
}

func writeFileAC3(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func dialReqAC3(t *testing.T, sockPath string, req map[string]any) map[string]any {
	t.Helper()
	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	raw, _ := json.Marshal(req)
	_, _ = conn.Write(append(raw, '\n'))
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read socket reply: %v", err)
	}
	var rep map[string]any
	if err := json.Unmarshal(line, &rep); err != nil {
		t.Fatalf("decode reply %q: %v", string(line), err)
	}
	return rep
}

func postJSONAC3(t *testing.T, addr, route, tok string, payload any) (int, map[string]any, string) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", "http://"+addr+route, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+addr)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("X-Zn-Token", tok)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", route, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var parsed map[string]any
	_ = json.Unmarshal(body, &parsed)
	return resp.StatusCode, parsed, string(body)
}

func getApprovalsAC3(t *testing.T, addr string) map[string]any {
	t.Helper()
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Get("http://" + addr + "/api/approvals")
	if err != nil {
		t.Fatalf("GET /api/approvals: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode /api/approvals %q: %v", string(body), err)
	}
	return out
}

func findTicketHashAC3(ap map[string]any, id string) string {
	facts, _ := ap["facts"].(map[string]any)
	themes, _ := facts["themes"].([]any)
	for _, rawT := range themes {
		tm, _ := rawT.(map[string]any)
		rafts, _ := tm["rafts"].([]any)
		for _, rawR := range rafts {
			rm, _ := rawR.(map[string]any)
			tks, _ := rm["tickets"].([]any)
			for _, rawTk := range tks {
				tk, _ := rawTk.(map[string]any)
				if tk["id"] == id {
					h, _ := tk["hash"].(string)
					return h
				}
			}
		}
	}
	return ""
}

func makeIssueDoc(id, slug, title, design, status, raft, openHuman string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: %s
slug: %s
raft: %s
depends_on: []
tributary: alpha
emergent: false
design: %s
risk: normal
size: 100
created: 2026-12-08
idea: challenged
status: %s
---

# %s: %s

## Problem
- Fixture problem for %s.

## Non-goals
- None.

## Solution
- Fixture solution for %s.

## Design
Concrete fixture design for %s.

### Touched modules
- `+"`z-nile/go/cmd/zn/main.go`"+`

### Affected specs
- none

## Unknowns & experiments
- none

## Regression guard
Overrides: none

## Test plan
- unit :: case -> AC1
Mutants: mutants.md

## Acceptance criteria

### Checked
- AC1: %s passes.

### Judged
none

### Observed
none

## Implementation steps
1. Implement %s.

## Verification log

## Open to the human
%s
`, id, title, slug, raft, design, status, id, title, id, id, id, id, id, openHuman)
}

func TestAC3_PostActions(t *testing.T) {
	goRoot := goRootAC3(t)
	znileDir := filepath.Dir(goRoot)
	repoTop := filepath.Dir(znileDir)

	// 1. Run Go unit tests across all Go command packages f0482 extends
	runGoPackages := exec.Command("go", "test", "-count=1",
		"./internal/cmd/approve",
		"./internal/cmd/rework",
		"./internal/cmd/newcmd",
		"./internal/cmd/livefacts",
		"./internal/cmd/board",
		"./internal/cmd/work",
		"./internal/cmd/deliveryutil",
	)
	runGoPackages.Dir = goRoot
	var pkgOut, pkgErr bytes.Buffer
	runGoPackages.Stdout = &pkgOut
	runGoPackages.Stderr = &pkgErr
	if err := runGoPackages.Run(); err != nil {
		t.Fatalf("go test command packages failed (%v):\n%s\n%s", err, pkgOut.String(), pkgErr.String())
	}

	// 2. Build fresh zn and znlive binaries
	tmp := t.TempDir()
	if realTmp, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = realTmp
	}
	binDir := filepath.Join(tmp, "b")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	znBin := buildBinAC3(t, goRoot, binDir, "zn", "./cmd/zn")
	znliveBin := buildBinAC3(t, goRoot, binDir, "znlive", "./cmd/znlive")

	// 3. Build an isolated bare origin + main checkout fixture under t.TempDir()
	bareDir := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	stateDir := filepath.Join(tmp, "d")
	// A short sock dir of its own: the daemon binds <sockDir>/zl-<uid>-<12 hex>.sock (where.SocketPathIn), or a /tmp
	// path when that is over 100 bytes, and names the path it chose in <stateDir>/socket. Its cleanup is registered
	// before the daemon's, so it runs after the daemon stops.
	sockDir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	if realSock, rerr := filepath.EvalSymlinks(sockDir); rerr == nil {
		sockDir = realSock
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	for _, d := range []string{bareDir, mainDir, stateDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := fxEnvAC3(tmp, znBin, znliveBin, stateDir, mainDir)
	mustGitAC3(t, bareDir, env, "init", "--bare", "-q", "-b", "main")
	mustGitAC3(t, mainDir, env, "init", "-q", "-b", "main")
	mustGitAC3(t, mainDir, env, "config", "user.name", "Owner Test")
	mustGitAC3(t, mainDir, env, "config", "user.email", "f0482@example.invalid")
	mustGitAC3(t, mainDir, env, "remote", "add", "origin", bareDir)

	// Minimal Go-only zn shim pointing at our freshly built znBin
	writeFileAC3(t, filepath.Join(mainDir, "zn"), "#!/usr/bin/env bash\nexec \""+znBin+"\" \"$@\"\n", 0o755)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile", "projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile", "app", "index.html"), "<!doctype html><title>z-nile app</title>", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, "z-nile", "app", "live.js"), "// live", 0o644)
	// Copy real templates and vendor/marked.umd.js + board.html for board/newcmd
	for _, rel := range []string{
		"z-nile/templates/issue/doc.md",
		"z-nile/templates/issue/check.sh",
		"z-nile/templates/raft/doc.md",
		"z-nile/templates/raft/check.sh",
		"z-nile/vendor/marked.umd.js",
		"z-nile/lib/fence.sh",
	} {
		if raw, err := os.ReadFile(filepath.Join(repoTop, filepath.FromSlash(rel))); err == nil {
			writeFileAC3(t, filepath.Join(mainDir, filepath.FromSlash(rel)), string(raw), 0o644)
		}
	}
	for _, cand := range []string{"z-nile/templates/board.html", "z-nile/engine/board.html"} {
		if raw, err := os.ReadFile(filepath.Join(repoTop, filepath.FromSlash(cand))); err == nil {
			writeFileAC3(t, filepath.Join(mainDir, filepath.FromSlash(cand)), string(raw), 0o644)
		}
	}

	writeFileAC3(t, filepath.Join(mainDir, ".trackers", "next"), "issue 20 alpha-beta-gamma\nraft 10 delta-epsilon-zeta\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers", "z-nile", "tributaries.toml"),
		"[[tributary]]\nname = \"alpha\"\ntitle = \"Alpha\"\npurpose = \"Test tributary\"\n", 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers", "pickman", "tributaries.toml"),
		"[[tributary]]\nname = \"alpha\"\ntitle = \"Alpha\"\npurpose = \"Test tributary\"\n", 0o644)

	checkBody := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	guessBody := "# guesses\n- G1 (design, 2026-12-08): Pick approach Chose: Option A Why: simpler\n"

	// c0001: prepared backlog ticket on origin/main (ready for POST /api/approve)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/c0001.md"),
		makeIssueDoc("c0001", "backlog-approve", "Backlog approve", "ready", "prepared-red-fox-oak", "", "none"), 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/check.sh"), checkBody, 0o755)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/guesses.md"), guessBody, 0o644)

	// c0002: prepared backlog ticket on origin/main (ready for POST /api/rework)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/c0002.md"),
		makeIssueDoc("c0002", "backlog-rework", "Backlog rework", "ready", "prepared-blue-fox-oak", "", "none"), 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/check.sh"), checkBody, 0o755)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/guesses.md"), guessBody, 0o644)

	// c0003: draft ticket (ineligible -> 409 naming draft)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0003/c0003.md"),
		makeIssueDoc("c0003", "draft-ticket", "Draft ticket", "draft", "new-green-fox-oak", "", "none"), 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0003/check.sh"), checkBody, 0o755)

	// c0004: ticket with unruled Open to the human (ineligible -> 409 naming Open to the human)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0004/c0004.md"),
		makeIssueDoc("c0004", "open-human", "Open human", "ready", "prepared-gold-fox-oak", "",
			"- F1: Unruled question. Answer: refuted. Decision: pick A or B"), 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0004/check.sh"), checkBody, 0o755)

	// c0005: prepared backlog ticket with tracker questions.md (blocks ready/work until answered!)
	trackerQ := "## Q1: Choose port strategy\n- **Option A** (cost: low): Dynamic loopback\n- **Option B** (cost: high): Fixed port\n"
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0005/c0005.md"),
		makeIssueDoc("c0005", "tracker-question", "Tracker question", "ready", "prepared-mint-fox-oak", "", "none"), 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0005/check.sh"), checkBody, 0o755)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0005/questions.md"), trackerQ, 0o644)

	// c0006: done ticket (rework/approve -> 409)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/done/c0006/c0006.md"),
		makeIssueDoc("c0006", "already-done", "Already done", "ready", "done-gray-fox-oak", "", "none"), 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/done/c0006/check.sh"), checkBody, 0o755)

	// c0007: preparing ticket whose design lives in a prep-<slug> worktree
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0007/c0007.md"),
		makeIssueDoc("c0007", "prep-approve", "Prep approve", "draft", "preparing-plum-fox-oak", "", "none"), 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0007/check.sh"), checkBody, 0o755)

	// R0001 + c0008: active raft whose top-layer branch lives in .worktree/R0001
	raftDoc := `---
id: R0001
type: chore
title: Active raft approve
slug: active-raft-approve
single: true
issues: [c0008]
tributary: alpha
design: ready
risk: normal
created: 2026-12-08
status: active-teal-fox-oak
---

# R0001: Active raft approve

## Theme
Fixture active raft.

## Order & dependencies
1. c0008
`
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/rafts/active/R0001/R0001.md"), raftDoc, 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/rafts/active/R0001/check.sh"), checkBody, 0o755)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/active/c0008/c0008.md"),
		makeIssueDoc("c0008", "active-approve", "Active approve", "ready", "active-teal-fox-oak", "R0001", "none"), 0o644)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/active/c0008/check.sh"), checkBody, 0o755)
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/active/c0008/guesses.md"), guessBody, 0o644)

	// The repository's own ignore rules: the prep and raft worktrees live under .worktree/ and the dispatcher's and the
	// commands' state (.cache/dispatch/, board.html, measure.tsv) under .cache/, so neither dirties the main checkout.
	writeFileAC3(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	mustGitAC3(t, mainDir, env, "add", "-A")
	mustGitAC3(t, mainDir, env, "commit", "-qm", "seed fixture")
	mustGitAC3(t, mainDir, env, "push", "-qu", "origin", "main")

	// Create prep-prep-approve worktree with ready contract for c0007
	prepWt := filepath.Join(mainDir, ".worktree", "prep-prep-approve")
	mustGitAC3(t, mainDir, env, "worktree", "add", "-q", "-b", "prep-prep-approve", prepWt, "origin/main")
	writeFileAC3(t, filepath.Join(prepWt, ".trackers/z-nile/issues/c0007/c0007.md"),
		makeIssueDoc("c0007", "prep-approve", "Prep approve", "ready", "prepared-plum-fox-oak", "", "none"), 0o644)
	writeFileAC3(t, filepath.Join(prepWt, ".trackers/z-nile/issues/c0007/guesses.md"), guessBody, 0o644)
	mustGitAC3(t, prepWt, env, "add", "-A")
	mustGitAC3(t, prepWt, env, "commit", "-qm", "tracker: prep c0007")
	mustGitAC3(t, prepWt, env, "push", "-qu", "origin", "prep-prep-approve")

	// Create .worktree/R0001 on top-layer branch R0001/1/c0008
	raftWt := filepath.Join(mainDir, ".worktree", "R0001")
	mustGitAC3(t, mainDir, env, "worktree", "add", "-q", "-b", "R0001/1/c0008", raftWt, "origin/main")
	mustGitAC3(t, raftWt, env, "commit", "--allow-empty", "-qm", "c0008: active approve")
	mustGitAC3(t, raftWt, env, "push", "-qu", "origin", "R0001/1/c0008")

	// Seed dispatch top-level and nested questions.md in mainDir/.cache/dispatch
	dispQ := "## Q1: Confirm scope\n- **Keep both** (cost: small): Keep both modes\n- **Go only** (cost: medium): Drop old mode\n"
	dispQPath := filepath.Join(mainDir, ".cache", "dispatch", "c0003", "questions.md")
	writeFileAC3(t, dispQPath, dispQ, 0o644)
	nestedQ := "## Q1: Nested step question\n- **Yes** (cost: low): Proceed\n"
	nestedQDir := filepath.Join(mainDir, ".cache", "dispatch", "c0004", "z-design-design-c0004-1")
	writeFileAC3(t, filepath.Join(nestedQDir, "state.json"), `{"step":"z-design"}`, 0o644)
	writeFileAC3(t, filepath.Join(nestedQDir, "questions.md"), nestedQ, 0o644)

	// Start znlive serve daemon and mint owner token
	ctx, cancel := context.WithCancel(context.Background())
	daemon := exec.CommandContext(ctx, znliveBin, "serve", "--dir", stateDir, "--sock-dir", sockDir, "--repo-root", mainDir)
	daemon.Env = env
	var dErr bytes.Buffer
	daemon.Stderr = &dErr
	if err := daemon.Start(); err != nil {
		cancel()
		t.Fatalf("start znlive serve: %v", err)
	}
	t.Cleanup(func() {
		_ = daemon.Process.Signal(syscall.SIGTERM)
		done := make(chan error, 1)
		go func() { done <- daemon.Wait() }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			cancel()
			<-done
		}
		cancel()
	})
	// Readiness: the daemon writes the socket pointer only once its listener is up, so read it and dial the path it names.
	ptrPath := filepath.Join(stateDir, "socket")
	sockPath := ""
	for i := 0; i < 300 && sockPath == ""; i++ {
		if raw, rerr := os.ReadFile(ptrPath); rerr == nil {
			if p := strings.TrimSpace(string(raw)); p != "" {
				if c, derr := net.DialTimeout("unix", p, 100*time.Millisecond); derr == nil {
					_ = c.Close()
					sockPath = p
					break
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if sockPath == "" {
		t.Fatalf("daemon socket not ready: no dialable path named by %s; stderr:\n%s", ptrPath, dErr.String())
	}

	// Mint owner token with OwnerEnv carrying ZN_GO_BIN + git fence env
	rep := dialReqAC3(t, sockPath, map[string]any{
		"op":            "app",
		"proto":         1,
		"dir":           stateDir,
		"page":          filepath.Join(mainDir, "z-nile", "app", "index.html"),
		"owner":         true,
		"explicit_page": false,
		"owner_home":    os.Getenv("HOME"),
		"owner_path":    os.Getenv("PATH"),
		"owner_env": []string{
			"ZN_GO_BIN=" + znBin,
			"ZN_PREBUILT_ZN=" + znBin,
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CEILING_DIRECTORIES=" + tmp,
			"GIT_ALLOW_PROTOCOL=file",
			"GIT_TERMINAL_PROMPT=0",
		},
	})
	if ok, _ := rep["ok"].(bool); !ok {
		t.Fatalf("owner app mint failed: %v", rep)
	}
	addr, _ := rep["addr"].(string)
	tok, _ := rep["token"].(string)

	// Refresh approvals.json via zn board -O
	if so, se, code := runCmdAC3(t, mainDir, env, znBin, "board", "-O"); code != 0 {
		t.Fatalf("zn board -O failed (%d):\n%s\n%s", code, so, se)
	}
	ap := getApprovalsAC3(t, addr)
	h1 := findTicketHashAC3(ap, "c0001")
	h2 := findTicketHashAC3(ap, "c0002")
	h7 := findTicketHashAC3(ap, "c0007")
	h8 := findTicketHashAC3(ap, "c0008")
	if len(h1) != 64 || len(h2) != 64 || len(h7) != 64 || len(h8) != 64 {
		t.Fatalf("expected 64-hex hashes for c0001/c0002/c0007/c0008, got h1=%q h2=%q h7=%q h8=%q", h1, h2, h7, h8)
	}

	// Seed valid hash-matching explainer.html pages required by f0339 (not part of the contract hash).
	explainerHTMLAC3 := func(id, hash string) string {
		return `<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="` + hash + `"><title>` + id + `</title></head><body>` +
			`<section id="idea"><p>Plain words.</p></section>` +
			`<section id="before"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="20" height="20"/></svg></section>` +
			`<section id="changes"><ul><li><code>z-nile/go/cmd/zn/main.go</code></li></ul></section>` +
			`<section id="after"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="60" height="20"/></svg></section>` +
			`<section id="choices"><div class="choice"><h3>One</h3><ul class="pros"><li>Good.</li></ul><ul class="cons"><li>Cost.</li></ul></div></section>` +
			`</body></html>` + "\n"
	}
	writeFileAC3(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/explainer.html"), explainerHTMLAC3("c0001", h1), 0o644)
	mustGitAC3(t, mainDir, env, "add", ".trackers/z-nile/issues/c0001/explainer.html")
	mustGitAC3(t, mainDir, env, "commit", "-qm", "tracker: explainer for c0001")
	mustGitAC3(t, mainDir, env, "push", "-q", "origin", "main")
	writeFileAC3(t, filepath.Join(prepWt, ".trackers/z-nile/issues/c0007/explainer.html"), explainerHTMLAC3("c0007", h7), 0o644)
	mustGitAC3(t, prepWt, env, "add", ".trackers/z-nile/issues/c0007/explainer.html")
	mustGitAC3(t, prepWt, env, "commit", "-qm", "tracker: explainer for c0007")
	mustGitAC3(t, prepWt, env, "push", "-q", "origin", "prep-prep-approve")
	writeFileAC3(t, filepath.Join(raftWt, ".trackers/z-nile/issues/active/c0008/explainer.html"), explainerHTMLAC3("c0008", h8), 0o644)
	mustGitAC3(t, raftWt, env, "add", ".trackers/z-nile/issues/active/c0008/explainer.html")
	mustGitAC3(t, raftWt, env, "commit", "-qm", "tracker: explainer for c0008")
	mustGitAC3(t, raftWt, env, "push", "-q", "origin", "R0001/1/c0008")

	// Verify questions[] surfaced top-level dispatch, nested dispatch, and tracker questions.md
	facts, _ := ap["facts"].(map[string]any)
	qs, _ := facts["questions"].([]any)
	if len(qs) < 3 {
		t.Fatalf("expected >= 3 questions in /api/approvals (dispatch top-level, nested, tracker), got %d: %v", len(qs), qs)
	}

	// ---- A. POST /api/approve ----
	// A1. Wrong hash -> 409, no approval.md written
	code, _, body := postJSONAC3(t, addr, "/api/approve", tok, map[string]any{"id": "c0001", "hash": strings.Repeat("f", 64)})
	if code != http.StatusConflict {
		t.Fatalf("wrong hash approve = %d, want 409 (body=%s)", code, body)
	}
	if _, err := os.Stat(filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/approval.md")); err == nil {
		t.Fatalf("wrong hash approve must not write approval.md")
	}

	// A2. Draft ticket -> 409 naming draft
	code, _, body = postJSONAC3(t, addr, "/api/approve", tok, map[string]any{"id": "c0003", "hash": strings.Repeat("2", 64)})
	if code != http.StatusConflict || !strings.Contains(strings.ToLower(body), "draft") {
		t.Fatalf("draft approve = %d (%s), want 409 naming draft", code, body)
	}

	// A3. Unruled Open to the human -> 409 naming Open to the human / ruling
	code, _, body = postJSONAC3(t, addr, "/api/approve", tok, map[string]any{"id": "c0004", "hash": strings.Repeat("2", 64)})
	if code != http.StatusConflict || (!strings.Contains(body, "Open to the human") && !strings.Contains(strings.ToLower(body), "ruling")) {
		t.Fatalf("open-human approve = %d (%s), want 409 naming Open to the human/ruling", code, body)
	}

	// A4. Valid backlog approve on origin/main -> 200, records approval.md + provenance.md on origin/main
	code, respObj, body := postJSONAC3(t, addr, "/api/approve", tok, map[string]any{"id": "c0001", "hash": h1})
	if code != http.StatusOK || respObj["ok"] != true || respObj["applied"] != true {
		t.Fatalf("valid backlog approve = %d (%s), want 200 ok/applied", code, body)
	}
	if so, se, rc := runCmdAC3(t, mainDir, env, znBin, "approve", "c0001", "--check"); rc != 0 {
		t.Fatalf("zn approve c0001 --check failed after POST /api/approve (%d): %s %s", rc, so, se)
	}
	provRaw := mustGitAC3(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/c0001/provenance.md")
	if !strings.Contains(provRaw, "| approved |") || !strings.Contains(provRaw, "design="+h1[:12]) {
		t.Fatalf("provenance.md missing approved row: %s", provRaw)
	}

	// A5. Dirty prep-<slug> contract file -> 409, then clean prep-<slug> approve -> 200 committed & pushed
	c7DocPath := filepath.Join(prepWt, ".trackers/z-nile/issues/c0007/c0007.md")
	c7Orig, _ := os.ReadFile(c7DocPath)
	writeFileAC3(t, c7DocPath, string(c7Orig)+"\n<!-- dirty -->\n", 0o644)
	code, _, body = postJSONAC3(t, addr, "/api/approve", tok, map[string]any{"id": "c0007", "hash": h7})
	if code != http.StatusConflict {
		t.Fatalf("dirty prep-<slug> approve = %d (%s), want 409", code, body)
	}
	writeFileAC3(t, c7DocPath, string(c7Orig), 0o644)
	code, respObj, body = postJSONAC3(t, addr, "/api/approve", tok, map[string]any{"id": "c0007", "hash": h7})
	if code != http.StatusOK || respObj["ok"] != true {
		t.Fatalf("valid prep-<slug> approve = %d (%s), want 200", code, body)
	}
	prepApp := mustGitAC3(t, mainDir, env, "show", "origin/prep-prep-approve:.trackers/z-nile/issues/c0007/approval.md")
	if !strings.Contains(prepApp, h7) {
		t.Fatalf("origin/prep-prep-approve approval.md missing hash %s: %s", h7, prepApp)
	}

	// A6. Active raft top-layer worktree (.worktree/R0001) approve -> 200 committed & pushed to origin/R0001/1/c0008
	code, respObj, body = postJSONAC3(t, addr, "/api/approve", tok, map[string]any{"id": "c0008", "hash": h8})
	if code != http.StatusOK || respObj["ok"] != true {
		t.Fatalf("valid active raft approve = %d (%s), want 200", code, body)
	}
	raftApp := mustGitAC3(t, mainDir, env, "show", "origin/R0001/1/c0008:.trackers/z-nile/issues/active/c0008/approval.md")
	if !strings.Contains(raftApp, h8) {
		t.Fatalf("origin/R0001/1/c0008 approval.md missing hash %s: %s", h8, raftApp)
	}

	// ---- B. POST /api/rework ----
	// B1. Invalid stage -> 400
	code, _, body = postJSONAC3(t, addr, "/api/rework", tok, map[string]any{"id": "c0002", "stage": "bogus", "reason": "x", "hash": h2})
	if code != http.StatusBadRequest {
		t.Fatalf("bad stage rework = %d (%s), want 400", code, body)
	}
	// B2. Wrong hash -> 409
	code, _, body = postJSONAC3(t, addr, "/api/rework", tok, map[string]any{"id": "c0002", "stage": "design", "reason": "need change", "hash": strings.Repeat("e", 64)})
	if code != http.StatusConflict {
		t.Fatalf("wrong hash rework = %d (%s), want 409", code, body)
	}
	// B3. Done ticket -> 409
	code, _, body = postJSONAC3(t, addr, "/api/rework", tok, map[string]any{"id": "c0006", "stage": "design", "reason": "too late", "hash": strings.Repeat("e", 64)})
	if code != http.StatusConflict {
		t.Fatalf("done rework = %d (%s), want 409", code, body)
	}
	// B4. Valid backlog rework -> 200, publishes rework.md W1 and resets design: draft on origin/main
	code, respObj, body = postJSONAC3(t, addr, "/api/rework", tok, map[string]any{
		"id": "c0002", "stage": "design", "reason": "Use Option B instead", "guess": "G1", "hash": h2,
	})
	if code != http.StatusOK || respObj["ok"] != true || respObj["stage"] != "design" {
		t.Fatalf("valid rework = %d (%s), want 200", code, body)
	}
	rwRaw := mustGitAC3(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/c0002/rework.md")
	if !strings.Contains(rwRaw, "Use Option B instead") || !strings.Contains(rwRaw, "G1") {
		t.Fatalf("origin/main rework.md missing expected entry: %s", rwRaw)
	}
	c2Doc := mustGitAC3(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/c0002/c0002.md")
	if !strings.Contains(c2Doc, "design: draft") {
		t.Fatalf("c0002.md not reset to design: draft after rework: %s", c2Doc)
	}

	// ---- C. POST /api/answer ----
	// C1. Wrong hash on dispatch questions.md -> 409, file unchanged
	code, _, body = postJSONAC3(t, addr, "/api/answer", tok, map[string]any{
		"id": "c0003", "hash": strings.Repeat("9", 64), "source": "dispatch",
		"answers": []map[string]any{{"key": "Q1", "choice": "Keep both"}},
	})
	if code != http.StatusConflict {
		t.Fatalf("wrong hash answer = %d (%s), want 409", code, body)
	}
	// C2. Valid answer on dispatch questions.md -> 200, preserves heading/options and writes **Answer:**
	code, respObj, body = postJSONAC3(t, addr, "/api/answer", tok, map[string]any{
		"id": "c0003", "hash": sha256Hex(dispQ), "source": "dispatch",
		"answers": []map[string]any{{"key": "Q1", "choice": "Keep both", "note": "confirmed"}},
	})
	if code != http.StatusOK || respObj["ok"] != true || respObj["source"] != "dispatch" {
		t.Fatalf("valid dispatch answer = %d (%s), want 200", code, body)
	}
	dispAfter, _ := os.ReadFile(dispQPath)
	if !strings.Contains(string(dispAfter), "## Q1: Confirm scope") || !strings.Contains(string(dispAfter), "**Answer:** Keep both — confirmed") {
		t.Fatalf("dispatch questions.md content wrong: %s", string(dispAfter))
	}
	// C2b. Valid answer on nested dispatch questions.md (<id>/<step>-<mode>-<id>-<n>/questions.md) -> 200
	code, respObj, body = postJSONAC3(t, addr, "/api/answer", tok, map[string]any{
		"id": "c0004", "hash": sha256Hex(nestedQ), "source": "dispatch",
		"answers": []map[string]any{{"key": "Q1", "choice": "Yes"}},
	})
	if code != http.StatusOK || respObj["ok"] != true || respObj["source"] != "dispatch" {
		t.Fatalf("valid nested dispatch answer = %d (%s), want 200", code, body)
	}
	nestedAfter, _ := os.ReadFile(filepath.Join(nestedQDir, "questions.md"))
	if !strings.Contains(string(nestedAfter), "**Answer:** Yes") {
		t.Fatalf("nested dispatch questions.md missing answer: %s", string(nestedAfter))
	}
	// C3. Tracker questions.md blocks work next before answer, and unblocks after POST /api/answer
	wnBefore, _, _ := runCmdAC3(t, mainDir, env, znBin, "work", "next", "c0005")
	if !strings.Contains(wnBefore, "questions.md") {
		t.Fatalf("expected unanswered c0005 questions.md to block work next, got: %s", wnBefore)
	}
	code, respObj, body = postJSONAC3(t, addr, "/api/answer", tok, map[string]any{
		"id": "c0005", "hash": sha256Hex(trackerQ), "source": "tracker",
		"answers": []map[string]any{{"key": "Q1", "choice": "Option A"}},
	})
	if code != http.StatusOK || respObj["ok"] != true || respObj["source"] != "tracker" {
		t.Fatalf("valid tracker answer = %d (%s), want 200", code, body)
	}
	qAfter := mustGitAC3(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/c0005/questions.md")
	if !strings.Contains(qAfter, "## Q1: Choose port strategy") || !strings.Contains(qAfter, "**Answer:** Option A") {
		t.Fatalf("origin/main c0005 questions.md missing answer: %s", qAfter)
	}
	if st := strings.TrimSpace(mustGitAC3(t, mainDir, env, "status", "--porcelain")); st != "" {
		t.Fatalf("main checkout dirty after tracker answer publish: %q", st)
	}
	wnAfter, _, _ := runCmdAC3(t, mainDir, env, znBin, "work", "next", "c0005")
	if strings.Contains(wnAfter, "needs a human (questions.md)") {
		t.Fatalf("expected answered c0005 questions.md to unblock work next, got: %s", wnAfter)
	}

	// ---- D. POST /api/ideas ----
	// D1. Missing project on multi-project repo -> 400 (or 422), missing desc -> 400
	code, _, body = postJSONAC3(t, addr, "/api/ideas", tok, map[string]any{"kind": "feature", "desc": ""})
	if code != http.StatusBadRequest {
		t.Fatalf("empty desc idea = %d (%s), want 400", code, body)
	}
	// D2. Valid POST /api/ideas with markdown heading/fence injection -> 200, published cleanly with sanitized desc
	code, respObj, body = postJSONAC3(t, addr, "/api/ideas", tok, map[string]any{
		"kind":    "feature",
		"project": "pickman",
		"title":   "Quick idea capture",
		"desc":    "Capture from UI\n## Injected Heading\n---\nMore detail",
	})
	if code != http.StatusOK || respObj["ok"] != true {
		t.Fatalf("valid POST /api/ideas = %d (%s), want 200", code, body)
	}
	newID, _ := respObj["id"].(string)
	newPath, _ := respObj["path"].(string)
	if !strings.HasPrefix(newID, "f") || !strings.Contains(newPath, ".trackers/pickman/issues/"+newID) {
		t.Fatalf("unexpected new idea response: id=%q path=%q", newID, newPath)
	}
	newDoc := mustGitAC3(t, mainDir, env, "show", "origin/main:"+newPath)
	if strings.Contains(newDoc, "\n## Injected Heading\n") {
		t.Fatalf("POST /api/ideas failed to demote injected ## heading:\n%s", newDoc)
	}
	if !strings.Contains(newDoc, "Capture from UI") {
		t.Fatalf("POST /api/ideas missing desc text:\n%s", newDoc)
	}
}
