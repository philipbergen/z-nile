package f0563_acceptance_test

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

func goRootAC2(t *testing.T) string {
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

func buildBinAC2(t *testing.T, goRoot, outDir, name, pkg string) string {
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

func cleanPathAC2() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return "/usr/bin:/bin"
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func realGitAC2(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, seg := range filepath.SplitList(cleanPathAC2()) {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func fxEnvAC2(tmp, znBin, znliveBin, stateDir, repoDir string, extra ...string) []string {
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_APPROVE_SESSION": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true, "ZN_WORKER": true, "ZN_PUBLISH_BROKER": true,
		"ZN_PUBLISH_TOKEN": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true,
		"ZN_CLI": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true, "PATH": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"PICKMAN_PUBLISH": true, "PICKMAN_FENCE_SPECS": true, "PICKMAN_TEST_FENCE": true,
		"PICKMAN_WATCH_NET": true, "HOME": true, "XDG_CONFIG_HOME": true,
		"XDG_STATE_HOME": true, "GH_CONFIG_DIR": true,
	}
	out := make([]string, 0, len(os.Environ())+19+len(extra))
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") || strings.HasPrefix(k, "GIT_CONFIG_") {
			continue
		}
		out = append(out, kv)
	}
	base := append(out,
		"PATH="+cleanPathAC2(),
		"HOME="+filepath.Join(tmp, "home"),
		"XDG_CONFIG_HOME="+filepath.Join(tmp, "xdg"),
		"XDG_STATE_HOME="+filepath.Join(tmp, "state"),
		"GH_CONFIG_DIR="+filepath.Join(tmp, "gh"),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+tmp,
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_TERMINAL_PROMPT=0",
		"PICKMAN_FENCE_SPECS=1",
		"PICKMAN_WATCH_NET=off",
		"ZN_GO_BIN="+znBin,
		"ZN_PREBUILT_ZN="+znBin,
		"ZN_LIVE=",
		"ZN_LIVE_DIR="+stateDir,
		"ZN_LIVE_ROOT="+repoDir,
		"ZN_LIVE_BIN="+znliveBin,
	)
	return append(base, extra...)
}

func runCmdAC2(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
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

func mustGitAC2(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	so, se, code := runCmdAC2(t, dir, env, realGitAC2(t), args...)
	if code != 0 {
		t.Fatalf("git %v in %s failed (%d):\nstdout:%s\nstderr:%s", args, dir, code, so, se)
	}
	return so
}

func writeFileAC2(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

func sha256HexAC2(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func dialReqAC2(t *testing.T, sockPath string, req map[string]any) map[string]any {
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

func postJSONAC2(t *testing.T, addr, route, tok string, payload any) (int, map[string]any, string) {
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

func getIdeasListAC2(t *testing.T, addr, ifNoneMatch string) (int, map[string]any, string, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", "http://"+addr+"/api/ideas/list", nil)
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("GET /api/ideas/list: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(body, &out)
	return resp.StatusCode, out, resp.Header.Get("ETag"), string(body)
}

func findIdeaInList(resp map[string]any, id string) map[string]any {
	facts, _ := resp["facts"].(map[string]any)
	ideas, _ := facts["ideas"].([]any)
	for _, raw := range ideas {
		m, _ := raw.(map[string]any)
		if m["id"] == id {
			return m
		}
	}
	return nil
}

func makeSeedDocAC2(id, typ, slug, title, trib, design, ideaState, status string) string {
	return fmt.Sprintf(`---
id: %s
type: %s
title: %s
slug: %s
raft: 
depends_on: []
tributary: %s
emergent: false
design: %s
risk: normal
created: 2026-12-08
idea: %s
status: %s
---

# %s: %s

## Problem
- Original problem for %s.

## Non-goals
- Out of scope for %s.

## Solution
- Original solution for %s.

## Design
Fixture design placeholder.

## Acceptance criteria

### Checked
- AC1: Passes.

## Open to the human
none
`, id, typ, title, slug, trib, design, ideaState, status, id, title, id, id, id)
}

const stubModelsToml = `[dispatch]
stall_seconds = 30
tool_seconds = 60

[rounds]
idea = 1

[clis.claude]
xlight = { model = "claude-sonnet-4-5", effort = "low" }
light = { model = "claude-opus-4-5", effort = "medium" }
heavy = { model = "claude-opus-4-5", effort = "high" }

[activities.idea]
max_tokens = 300000
all = "xlight"

[activities.idea-challenge]
max_tokens = 300000
all = "light"

[activities.design]
max_tokens = 300000
all = "heavy"

[activities.design-review]
max_tokens = 300000
all = "heavy"

[activities.raft]
max_tokens = 300000
all = "heavy"

[activities.raft-review]
max_tokens = 300000
all = "heavy"

[activities.code]
max_tokens = 300000
all = "heavy"

[activities.final-review]
max_tokens = 300000
all = "heavy"

[activities.approve]
max_tokens = 300000
all = "heavy"
`

const stubClaudeBin = `#!/usr/bin/env bash
args="$*"
if [[ "$args" == *opus* ]]; then
  cat <<'EOF'
## Findings
- F1: Clarify who sees the queued state.
- F2: Specify whether background workers pause on disputed answers.

## Verdict
revise
EOF
  echo '{"type":"result","subtype":"success","usage":{"input_tokens":10,"cache_creation_input_tokens":0,"output_tokens":5}}'
  exit 0
fi
if [[ "$args" == *"answer each finding"* ]]; then
  if [[ "${STUB_LEAVE_UNANSWERED:-0}" == "1" ]]; then
    cat <<'EOF'
## Problem
- Background maturation leaves unanswered findings open for the owner.

## Solution
- Background workers pause for the owner whenever a challenge finding lacks a revised or disputed answer.

## Non-goals
- Guessing owner rulings is out of scope.

## Answers
- F1: revised
EOF
  elif [[ "${STUB_ECHO_SCOPE:-0}" == "1" ]]; then
    cat <<'EOF'
## Problem
- Updated problem text after owner scope edit.
Scope decision (user, 2026-12-09): "Quote without period"

## Solution
- Background workers claim queued ideas, run idea-challenge, and preserve owner scope decisions.

## Non-goals
- File uploads are out of scope.

## Answers
- F1: revised
- F2: disputed: Background maturation only pauses when a finding has neither a revised nor a disputed answer.
EOF
  else
    cat <<'EOF'
## Problem
- Owner web ideas remain unchallenged until manually run in a terminal.

## Solution
- Background workers claim queued ideas, run idea-challenge, and land challenged ideas onto origin/main.

## Non-goals
- File uploads are out of scope.

## Answers
- F1: revised
- F2: disputed: Background maturation only pauses when a finding has neither a revised nor a disputed answer.
EOF
  fi
  echo '{"type":"result","subtype":"success","usage":{"input_tokens":12,"cache_creation_input_tokens":0,"output_tokens":6}}'
  exit 0
fi
if [[ "${STUB_ECHO_SCOPE:-0}" == "1" ]]; then
  cat <<'EOF'
## Problem
- Updated problem text after owner scope edit.
Scope decision (user, 2026-12-09): "Quote without period"

## Solution
- Background workers claim queued ideas, run idea-challenge, and preserve owner scope decisions.

## Non-goals
- File uploads are out of scope.
EOF
else
  cat <<'EOF'
## Problem
- Owner web ideas remain unchallenged until manually run in a terminal.

## Solution
- Background workers claim queued ideas, run idea-challenge, and land challenged ideas onto origin/main.

## Non-goals
- File uploads are out of scope.
EOF
fi
echo '{"type":"result","subtype":"success","usage":{"input_tokens":8,"cache_creation_input_tokens":0,"output_tokens":4}}'
exit 0
`

func TestAC2_IdeasMaturationAndOwnerRoutes(t *testing.T) {
	goRoot := goRootAC2(t)
	znileDir := filepath.Dir(goRoot)
	repoTop := filepath.Dir(znileDir)

	rawTmp := t.TempDir()
	tmp, err := filepath.EvalSymlinks(rawTmp)
	if err != nil {
		tmp = rawTmp
	}
	binDir := filepath.Join(tmp, "b")
	fxRoot := filepath.Join(tmp, ".cache", "fx")
	bareDir := filepath.Join(fxRoot, "origin.git")
	mainDir := filepath.Join(fxRoot, "main")
	stateDir := filepath.Join(fxRoot, "d")
	// A short sock dir of its own: the daemon binds <sockDir>/zl-<uid>-<12 hex>.sock (where.SocketPathIn), or a /tmp
	// path when that is over 100 bytes, and names the path it chose in <stateDir>/socket.
	sockDir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	if realSock, rerr := filepath.EvalSymlinks(sockDir); rerr == nil {
		sockDir = realSock
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	homeDir := filepath.Join(tmp, "home")
	for _, d := range []string{
		binDir, bareDir, mainDir, stateDir,
		homeDir, filepath.Join(tmp, "xdg"), filepath.Join(tmp, "state"), filepath.Join(tmp, "gh"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	znBin := buildBinAC2(t, goRoot, binDir, "zn", "./cmd/zn")
	znliveBin := buildBinAC2(t, goRoot, binDir, "znlive", "./cmd/znlive")
	env := fxEnvAC2(tmp, znBin, znliveBin, stateDir, mainDir)
	mustGitAC2(t, bareDir, env, "init", "--bare", "-q", "-b", "main")
	mustGitAC2(t, mainDir, env, "init", "-q", "-b", "main")
	mustGitAC2(t, mainDir, env, "config", "user.name", "Owner Test")
	mustGitAC2(t, mainDir, env, "config", "user.email", "f0563@example.invalid")
	mustGitAC2(t, mainDir, env, "remote", "add", "origin", bareDir)

	writeFileAC2(t, filepath.Join(mainDir, "zn"), "#!/usr/bin/env bash\nexec \""+znBin+"\" \"$@\"\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, ".models.toml"), stubModelsToml, 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile", "projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile", "app", "index.html"), "<!doctype html><title>z-nile app</title>", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile", "app", "live.js"), "// live", 0o644)
	for _, rel := range []string{
		"z-nile/lib/fence.sh",
		"z-nile/templates/issue/doc.md",
		"z-nile/templates/issue/check.sh",
		"z-nile/templates/raft/doc.md",
		"z-nile/templates/raft/check.sh",
		"z-nile/vendor/marked.umd.js",
	} {
		if raw, err := os.ReadFile(filepath.Join(repoTop, filepath.FromSlash(rel))); err == nil {
			writeFileAC2(t, filepath.Join(mainDir, filepath.FromSlash(rel)), string(raw), 0o644)
		}
	}
	for _, cand := range []string{"z-nile/templates/board.html", "z-nile/engine/board.html"} {
		if raw, err := os.ReadFile(filepath.Join(repoTop, filepath.FromSlash(cand))); err == nil {
			writeFileAC2(t, filepath.Join(mainDir, filepath.FromSlash(cand)), string(raw), 0o644)
		}
	}

	writeFileAC2(t, filepath.Join(mainDir, ".trackers", "next"), "issue 20 alpha-beta-gamma\nraft 10 delta-epsilon-zeta\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers", "z-nile", "tributaries.toml"),
		"[[tributary]]\nname = \"alpha\"\ntitle = \"Alpha\"\npurpose = \"Primary\"\n\n[[tributary]]\nname = \"beta\"\ntitle = \"Beta\"\npurpose = \"Secondary\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers", "pickman", "tributaries.toml"),
		"[[tributary]]\nname = \"alpha\"\ntitle = \"Alpha\"\npurpose = \"Gameplay\"\n", 0o644)

	checkBody := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	// f0001: captured/challenged draft backlog ticket (for POST /api/ideas/edit and POST /api/ideas/challenge)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/f0001/f0001.md"),
		makeSeedDocAC2("f0001", "feature", "captured-idea", "Captured idea", "alpha", "draft", "challenged", "new-red-fox-oak"), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/f0001/check.sh"), checkBody, 0o755)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/f0001/idea-review-001.md"),
		"# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n", 0o644)

	// c0002: prepared (design: ready) backlog ticket -> edit & challenge must refuse 409 (Non-goal 2)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/c0002.md"),
		makeSeedDocAC2("c0002", "chore", "already-designed", "Already designed", "alpha", "ready", "challenged", "prepared-blue-fox-oak"), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/check.sh"), checkBody, 0o755)

	// c0003: closed ticket -> edit & challenge must refuse 409
	closedDoc := strings.Replace(
		makeSeedDocAC2("c0003", "chore", "closed-idea", "Closed idea", "alpha", "draft", "challenged", "closed-gray-fox-oak"),
		"status: closed-gray-fox-oak",
		"status: closed-gray-fox-oak\nwont_do: superseded",
		1,
	)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0003/c0003.md"), closedDoc, 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0003/check.sh"), checkBody, 0o755)

	// f0004: plain CLI unchallenged stub -> work next must still refuse it
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/pickman/issues/f0004/f0004.md"),
		makeSeedDocAC2("f0004", "feature", "cli-unchallenged", "CLI unchallenged", "alpha", "draft", "unchallenged", "new-mint-fox-oak"), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/pickman/issues/f0004/check.sh"), checkBody, 0o755)

	// f0005: pre-idea: captured backlog ticket (no idea: frontmatter line) -> must still require scopeDecision on scope edit
	legacyDoc := strings.Replace(
		makeSeedDocAC2("f0005", "feature", "legacy-captured", "Legacy captured", "alpha", "draft", "challenged", "new-gold-fox-oak"),
		"idea: challenged\n",
		"",
		1,
	)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/f0005/f0005.md"), legacyDoc, 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/f0005/check.sh"), checkBody, 0o755)

	// The repository's own ignore rules: capture worktrees live under .worktree/ and the commands keep their state
	// (board.html, idea-run/, measure.tsv) under .cache/, so neither dirties the main checkout nor rides a `git add -A`.
	writeFileAC2(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	mustGitAC2(t, mainDir, env, "add", "-A")
	mustGitAC2(t, mainDir, env, "commit", "-qm", "tracker: new f0001 c0002 c0003 f0004 f0005 seed fixture")
	mustGitAC2(t, mainDir, env, "push", "-qu", "origin", "main")

	// Place stub claude CLI inside fixture .cache so check-run .cache confinement accepts it under PICKMAN_FENCE_SPECS=1
	stubBinDir := filepath.Join(fxRoot, "stub-bin")
	writeFileAC2(t, filepath.Join(stubBinDir, "claude"), stubClaudeBin, 0o755)

	// Start znlive serve daemon and mint owner token
	ctx, cancel := context.WithCancel(context.Background())
	daemon := exec.CommandContext(ctx, znliveBin, "serve", "--dir", stateDir, "--sock-dir", sockDir, "--repo", mainDir)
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

	rep := dialReqAC2(t, sockPath, map[string]any{
		"op":            "app",
		"proto":         1,
		"dir":           stateDir,
		"page":          filepath.Join(mainDir, "z-nile", "app", "index.html"),
		"owner":         true,
		"explicit_page": false,
		"owner_home":    homeDir,
		"owner_path":    cleanPathAC2(),
		"owner_env": []string{
			"HOME=" + homeDir,
			"XDG_CONFIG_HOME=" + filepath.Join(tmp, "xdg"),
			"XDG_STATE_HOME=" + filepath.Join(tmp, "state"),
			"GH_CONFIG_DIR=" + filepath.Join(tmp, "gh"),
			"PICKMAN_FENCE_SPECS=1",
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

	// ---- A. HTTP guards on /api/ideas, /api/ideas/list, /api/ideas/edit, /api/ideas/challenge + PreToolUse hook ----
	client := &http.Client{Timeout: 5 * time.Second}

	// GET /api/ideas MUST remain 405 (preserving f0482/acceptance/owner_token_test.go)
	{
		req, _ := http.NewRequest("GET", "http://"+addr+"/api/ideas", nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("GET /api/ideas = %d, want 405", resp.StatusCode)
		}
	}

	// /api/ideas/list is GET-only + same-origin
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		req, _ := http.NewRequest(m, "http://"+addr+"/api/ideas/list", nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s /api/ideas/list = %d, want 405", m, resp.StatusCode)
		}
	}
	{
		req, _ := http.NewRequest("GET", "http://"+addr+"/api/ideas/list", nil)
		req.Header.Set("Origin", "http://evil.example")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("cross-origin GET /api/ideas/list = %d, want 403", resp.StatusCode)
		}
	}

	// /api/ideas/edit and /api/ideas/challenge enforce full POST guards
	for _, route := range []string{"/api/ideas/edit", "/api/ideas/challenge"} {
		for _, m := range []string{"GET", "PUT", "PATCH", "DELETE"} {
			req, _ := http.NewRequest(m, "http://"+addr+route, nil)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 405", m, route, resp.StatusCode)
			}
		}
		// Bad Host -> 403
		reqH, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{}`))
		reqH.Host = "evil.example:80"
		reqH.Header.Set("Origin", "http://"+addr)
		reqH.Header.Set("Sec-Fetch-Site", "same-origin")
		reqH.Header.Set("X-Zn-Token", tok)
		respH, err := client.Do(reqH)
		if err != nil {
			t.Fatal(err)
		}
		_ = respH.Body.Close()
		if respH.StatusCode != http.StatusForbidden {
			t.Fatalf("bad host POST %s = %d, want 403", route, respH.StatusCode)
		}
		// Cross-site Sec-Fetch-Site -> 403
		reqS, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{}`))
		reqS.Header.Set("Origin", "http://"+addr)
		reqS.Header.Set("Sec-Fetch-Site", "cross-site")
		reqS.Header.Set("X-Zn-Token", tok)
		respS, err := client.Do(reqS)
		if err != nil {
			t.Fatal(err)
		}
		_ = respS.Body.Close()
		if respS.StatusCode != http.StatusForbidden {
			t.Fatalf("cross-site POST %s = %d, want 403", route, respS.StatusCode)
		}
		// Bad token -> 401 naming ./zn app --owner, Cache-Control: no-store, no Access-Control-*
		reqT, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{}`))
		reqT.Header.Set("Origin", "http://"+addr)
		reqT.Header.Set("Sec-Fetch-Site", "same-origin")
		reqT.Header.Set("X-Zn-Token", strings.Repeat("0", 64))
		respT, err := client.Do(reqT)
		if err != nil {
			t.Fatal(err)
		}
		tb, _ := io.ReadAll(respT.Body)
		_ = respT.Body.Close()
		if respT.StatusCode != http.StatusUnauthorized || !strings.Contains(string(tb), "./zn app --owner") {
			t.Fatalf("bad token POST %s = %d (%s), want 401 naming ./zn app --owner", route, respT.StatusCode, string(tb))
		}
		if respT.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("POST %s Cache-Control = %q, want no-store", route, respT.Header.Get("Cache-Control"))
		}
		for hk := range respT.Header {
			if strings.HasPrefix(strings.ToLower(hk), "access-control-") {
				t.Fatalf("POST %s must not emit %s", route, hk)
			}
		}
		// Unknown field -> 400
		reqU, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{"bogus":1}`))
		reqU.Header.Set("Origin", "http://"+addr)
		reqU.Header.Set("Sec-Fetch-Site", "same-origin")
		reqU.Header.Set("X-Zn-Token", tok)
		respU, err := client.Do(reqU)
		if err != nil {
			t.Fatal(err)
		}
		_ = respU.Body.Close()
		if respU.StatusCode != http.StatusBadRequest {
			t.Fatalf("unknown field POST %s = %d, want 400", route, respU.StatusCode)
		}
		// > 64 KiB body -> 413
		reqB, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{"problem":"`+strings.Repeat("x", 70*1024)+`"}`))
		reqB.Header.Set("Origin", "http://"+addr)
		reqB.Header.Set("Sec-Fetch-Site", "same-origin")
		reqB.Header.Set("X-Zn-Token", tok)
		respB, err := client.Do(reqB)
		if err != nil {
			t.Fatal(err)
		}
		_ = respB.Body.Close()
		if respB.StatusCode != http.StatusRequestEntityTooLarge {
			t.Fatalf("oversize POST %s = %d, want 413", route, respB.StatusCode)
		}
	}

	// PreToolUse hook refuses --owner-edit and --owner-challenge, allows plain idea and --mature
	runGuard := func(command string) (int, string) {
		payload := fmt.Sprintf(`{"tool_name":"Bash","tool_input":{"command":%q}}`, command)
		c := exec.Command(znBin, "guard-bash")
		c.Stdin = strings.NewReader(payload)
		c.Env = env
		var se bytes.Buffer
		c.Stderr = &se
		err := c.Run()
		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				t.Fatalf("guard-bash %q: %v", command, err)
			}
		}
		return code, se.String()
	}
	for _, deny := range []string{
		"./zn idea --owner-edit f0001 --hash " + strings.Repeat("a", 64),
		"./zn idea --owner-challenge f0001 --hash " + strings.Repeat("a", 64),
		"script -q /dev/null zn idea --owner-edit f0001 --hash " + strings.Repeat("a", 64),
		"./zn run --time 10 -- ./zn idea --owner-challenge f0001 --hash " + strings.Repeat("a", 64),
	} {
		code, se := runGuard(deny)
		if code != 2 || !strings.Contains(se, "(approve)") {
			t.Fatalf("guard-bash should deny %q with exit 2 (approve), got code=%d stderr=%q", deny, code, se)
		}
	}
	for _, allow := range []string{"./zn idea f0001", "./zn idea f0001 --mature"} {
		code, se := runGuard(allow)
		if code != 0 {
			t.Fatalf("guard-bash should allow %q, got code=%d stderr=%q", allow, code, se)
		}
	}

	// ---- B. POST /api/ideas creates `idea: queued`, work next claims it, --mature + land matures it ----
	// Plain CLI unchallenged f0004 is still refused by work next
	wnUnch, _, _ := runCmdAC2(t, mainDir, env, znBin, "work", "next", "f0004")
	if !strings.Contains(wnUnch, "no idea-review-001.md") && !strings.Contains(wnUnch, "./zn idea f0004") {
		t.Fatalf("expected plain CLI unchallenged f0004 to remain refused by work next, got: %s", wnUnch)
	}

	// B1. Create queued idea via POST /api/ideas
	code, respObj, body := postJSONAC2(t, addr, "/api/ideas", tok, map[string]any{
		"kind":      "feature",
		"project":   "pickman",
		"tributary": "alpha",
		"title":     "Background idea one",
		"desc":      "Rough idea text from web owner",
	})
	if code != http.StatusOK || respObj["ok"] != true || respObj["idea"] != "queued" {
		t.Fatalf("POST /api/ideas = %d (%s), want 200 ok idea=queued", code, body)
	}
	qID1, _ := respObj["id"].(string)
	qPath1, _ := respObj["path"].(string)
	qDoc1 := mustGitAC2(t, mainDir, env, "show", "origin/main:"+qPath1)
	if !strings.Contains(qDoc1, "idea: queued") || !strings.Contains(qDoc1, "tributary: alpha") {
		t.Fatalf("new web idea doc missing idea: queued or tributary: alpha:\n%s", qDoc1)
	}
	if st := strings.TrimSpace(mustGitAC2(t, mainDir, env, "status", "--porcelain")); st != "" {
		t.Fatalf("main checkout dirty after POST /api/ideas: %q", st)
	}

	// Verify GET /api/ideas/list surfaces qID1 as queued + ETag 304 works
	lCode, lObj, etag, lBody := getIdeasListAC2(t, addr, "")
	if lCode != http.StatusOK || lObj["state"] != "ok" {
		t.Fatalf("GET /api/ideas/list = %d (%s), want 200 ok", lCode, lBody)
	}
	if item := findIdeaInList(lObj, qID1); item == nil || item["ideaState"] != "queued" || item["project"] != "pickman" {
		t.Fatalf("expected %s queued in /api/ideas/list, got %#v", qID1, item)
	}
	if etag == "" {
		t.Fatalf("GET /api/ideas/list must emit ETag")
	}
	if c304, _, _, _ := getIdeasListAC2(t, addr, etag); c304 != http.StatusNotModified {
		t.Fatalf("GET /api/ideas/list with If-None-Match = %d, want 304", c304)
	}

	// Verify work next picks qID1 automatically as action `idea`
	wnQ1, _, wnCode := runCmdAC2(t, mainDir, env, znBin, "work", "next", qID1)
	if wnCode != 0 || !strings.Contains(wnQ1, qID1+": idea -") || !strings.Contains(wnQ1, "--mature") {
		t.Fatalf("work next %s = (%d) %q, want action idea naming --mature", qID1, wnCode, wnQ1)
	}

	// Run maturation in capture-<qID1> worktree: F1=revised, F2=disputed: <reason> -> lands cleanly, does NOT pause!
	capWt1 := filepath.Join(mainDir, ".worktree", "capture-"+qID1)
	mustGitAC2(t, mainDir, env, "worktree", "add", "-q", "-b", "capture-"+qID1, capWt1, "origin/main")
	stubPath := stubBinDir + string(os.PathListSeparator) + cleanPathAC2()
	matureEnv1 := fxEnvAC2(tmp, znBin, znliveBin, stateDir, mainDir, "PATH="+stubPath, "ZN_CLI=claude", "PICKMAN_LAND_GATE=true")
	so, se, rc := runCmdAC2(t, capWt1, matureEnv1, znBin, "idea", qID1, "--mature")
	if rc != 0 {
		t.Fatalf("zn idea %s --mature failed (%d):\nstdout:%s\nstderr:%s", qID1, rc, so, se)
	}
	mDoc1Bytes, err := os.ReadFile(filepath.Join(capWt1, filepath.FromSlash(qPath1)))
	if err != nil {
		t.Fatal(err)
	}
	mDoc1 := string(mDoc1Bytes)
	if !strings.Contains(mDoc1, "idea: challenged") || strings.Contains(mDoc1, "idea-review-001 F2") {
		t.Fatalf("mature doc with revised+disputed answers should be challenged with no open F2:\n%s", mDoc1)
	}
	refute1, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Join(capWt1, filepath.FromSlash(qPath1))), "idea-refute-001.md"))
	if err != nil || !strings.Contains(string(refute1), "F2: disputed:") {
		t.Fatalf("idea-refute-001.md must preserve F2 disputed answer: %v %s", err, string(refute1))
	}
	mustGitAC2(t, capWt1, matureEnv1, "add", "-A")
	mustGitAC2(t, capWt1, matureEnv1, "commit", "-qm", "tracker: new "+qID1+" Background idea one")
	if lso, lse, lrc := runCmdAC2(t, capWt1, matureEnv1, znBin, "land", "-m", "tracker: new "+qID1+" Background idea one"); lrc != 0 {
		t.Fatalf("zn land queued idea %s failed (%d):\nstdout:%s\nstderr:%s", qID1, lrc, lso, lse)
	}
	// Sync main and confirm work next does NOT pause for owner (ready to draft)
	runCmdAC2(t, mainDir, env, znBin, "sync")
	wnAfter1, _, _ := runCmdAC2(t, mainDir, env, znBin, "work", "next", qID1)
	if !strings.Contains(wnAfter1, qID1+": draft -") {
		t.Fatalf("after mature+land with all findings revised/disputed, work next %s should advance to draft, got: %s", qID1, wnAfter1)
	}

	// B2. Second queued idea where F2 has NO answer -> pauses for owner (needs-ruling)
	code, respObj, body = postJSONAC2(t, addr, "/api/ideas", tok, map[string]any{
		"kind":    "feature",
		"project": "pickman",
		"title":   "Background idea unanswered",
		"desc":    "Idea with an unanswered finding",
	})
	if code != http.StatusOK || respObj["ok"] != true {
		t.Fatalf("second POST /api/ideas = %d (%s)", code, body)
	}
	qID2, _ := respObj["id"].(string)
	qPath2, _ := respObj["path"].(string)
	capWt2 := filepath.Join(mainDir, ".worktree", "capture-"+qID2)
	mustGitAC2(t, mainDir, env, "worktree", "add", "-q", "-b", "capture-"+qID2, capWt2, "origin/main")
	matureEnv2 := fxEnvAC2(tmp, znBin, znliveBin, stateDir, mainDir, "PATH="+stubPath, "ZN_CLI=claude", "PICKMAN_LAND_GATE=true", "STUB_LEAVE_UNANSWERED=1")
	if so, se, rc := runCmdAC2(t, capWt2, matureEnv2, znBin, "idea", qID2, "--mature"); rc != 0 {
		t.Fatalf("zn idea %s --mature (unanswered) failed (%d):\n%s\n%s", qID2, rc, so, se)
	}
	mustGitAC2(t, capWt2, matureEnv2, "add", "-A")
	mustGitAC2(t, capWt2, matureEnv2, "commit", "-qm", "tracker: new "+qID2+" Background idea unanswered")
	if lso, lse, lrc := runCmdAC2(t, capWt2, matureEnv2, znBin, "land", "-m", "tracker: new "+qID2+" Background idea unanswered"); lrc != 0 {
		t.Fatalf("zn land %s failed (%d):\n%s\n%s", qID2, lrc, lso, lse)
	}
	runCmdAC2(t, mainDir, env, znBin, "sync")
	qDoc2 := mustGitAC2(t, mainDir, env, "show", "origin/main:"+qPath2)
	if !strings.Contains(qDoc2, "- idea-review-001 F2:") {
		t.Fatalf("expected unanswered F2 under Open to the human:\n%s", qDoc2)
	}
	wnAfter2, _, _ := runCmdAC2(t, mainDir, env, znBin, "work", "next", qID2)
	if !strings.Contains(wnAfter2, "open to the human") || !strings.Contains(wnAfter2, "wait") {
		t.Fatalf("expected work next %s to pause for owner on unanswered finding, got: %s", qID2, wnAfter2)
	}
	_, lObj2, _, _ := getIdeasListAC2(t, addr, "")
	if item2 := findIdeaInList(lObj2, qID2); item2 == nil || item2["ideaState"] != "needs-ruling" {
		t.Fatalf("expected %s to show ideaState=needs-ruling in /api/ideas/list, got %#v", qID2, item2)
	}

	// ---- C. POST /api/ideas/edit and POST /api/ideas/challenge ----
	f1Raw := mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/f0001/f0001.md")
	f1Hash := sha256HexAC2(f1Raw)

	// C1. Wrong hash -> 409
	code, _, body = postJSONAC2(t, addr, "/api/ideas/edit", tok, map[string]any{
		"id": "f0001", "hash": strings.Repeat("f", 64), "problem": "- Edited", "scopeDecision": "Expand",
	})
	if code != http.StatusConflict {
		t.Fatalf("wrong hash edit = %d (%s), want 409", code, body)
	}

	// C2. Non-draft (design: ready) and closed tickets -> 409 (Non-goal 2)
	c2Hash := sha256HexAC2(mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/c0002/c0002.md"))
	code, _, body = postJSONAC2(t, addr, "/api/ideas/edit", tok, map[string]any{
		"id": "c0002", "hash": c2Hash, "problem": "- Should fail", "scopeDecision": "Nope",
	})
	if code != http.StatusConflict {
		t.Fatalf("design:ready edit = %d (%s), want 409", code, body)
	}
	c3Hash := sha256HexAC2(mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/c0003/c0003.md"))
	code, _, body = postJSONAC2(t, addr, "/api/ideas/challenge", tok, map[string]any{"id": "c0003", "hash": c3Hash})
	if code != http.StatusConflict {
		t.Fatalf("closed challenge = %d (%s), want 409", code, body)
	}

	// C3. Captured idea scope change WITHOUT scopeDecision -> 400 naming scope decision (both explicit challenged and legacy empty ideaKey)
	code, _, body = postJSONAC2(t, addr, "/api/ideas/edit", tok, map[string]any{
		"id": "f0001", "hash": f1Hash, "problem": "- Changed problem scope.",
	})
	if code != http.StatusBadRequest || !strings.Contains(strings.ToLower(body), "scope decision") {
		t.Fatalf("captured edit without scopeDecision = %d (%s), want 400 naming scope decision", code, body)
	}
	// Empty/no-op edit -> 400
	code, _, body = postJSONAC2(t, addr, "/api/ideas/edit", tok, map[string]any{
		"id": "f0001", "hash": f1Hash,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("empty edit payload = %d (%s), want 400", code, body)
	}
	// Pre-idea: ticket (f0005, no idea: frontmatter line) must still be treated as captured and require scopeDecision
	f5Raw := mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/f0005/f0005.md")
	f5Hash := sha256HexAC2(f5Raw)
	code, _, body = postJSONAC2(t, addr, "/api/ideas/edit", tok, map[string]any{
		"id": "f0005", "hash": f5Hash, "problem": "- Changed legacy captured problem.",
	})
	if code != http.StatusBadRequest || !strings.Contains(strings.ToLower(body), "scope decision") {
		t.Fatalf("pre-idea: captured edit without scopeDecision = %d (%s), want 400 naming scope decision", code, body)
	}

	// C4. Valid captured idea edit WITH owner scopeDecision + heading injection -> 200, Scope decision recorded, main clean
	code, respObj, body = postJSONAC2(t, addr, "/api/ideas/edit", tok, map[string]any{
		"id":            "f0001",
		"hash":          f1Hash,
		"title":         "Updated captured idea",
		"tributary":     "beta",
		"problem":       "- Updated problem text.\n## Injected\n---",
		"solution":      "- Updated solution text.",
		"scopeDecision": "Widen filter to include beta tributary",
	})
	if code != http.StatusOK || respObj["ok"] != true || respObj["scopeChanged"] != true {
		t.Fatalf("valid edit = %d (%s), want 200 ok scopeChanged=true", code, body)
	}
	f1After := mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/f0001/f0001.md")
	if !strings.Contains(f1After, "\n\nScope decision (user, ") || !strings.Contains(f1After, `"Widen filter to include beta tributary"`) {
		t.Fatalf("edited captured idea missing blank-line-separated Scope decision line:\n%s", f1After)
	}
	if !strings.Contains(f1After, "tributary: beta") || strings.Contains(f1After, "\n## Injected\n") {
		t.Fatalf("edited idea tributary or markdown sanitization wrong:\n%s", f1After)
	}
	if st := strings.TrimSpace(mustGitAC2(t, mainDir, env, "status", "--porcelain")); st != "" {
		t.Fatalf("main checkout dirty after POST /api/ideas/edit: %q", st)
	}

	// C5. POST /api/ideas/challenge re-queues f0001 -> idea: queued on origin/main and work next picks action idea
	f1NewHash := sha256HexAC2(f1After)
	code, respObj, body = postJSONAC2(t, addr, "/api/ideas/challenge", tok, map[string]any{
		"id": "f0001", "hash": f1NewHash,
	})
	if code != http.StatusOK || respObj["ok"] != true || respObj["idea"] != "queued" {
		t.Fatalf("POST /api/ideas/challenge = %d (%s), want 200 ok idea=queued", code, body)
	}
	f1Queued := mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/f0001/f0001.md")
	if !strings.Contains(f1Queued, "idea: queued") {
		t.Fatalf("expected f0001 to be re-queued as idea: queued:\n%s", f1Queued)
	}
	wnRech, _, wnRechCode := runCmdAC2(t, mainDir, env, znBin, "work", "next", "f0001")
	if wnRechCode != 0 || !strings.Contains(wnRech, "f0001: idea -") {
		t.Fatalf("after POST /api/ideas/challenge, work next f0001 = (%d) %q, want action idea", wnRechCode, wnRech)
	}

	// C6. Negative land guard: flipping idea: queued -> challenged WITHOUT a fresh Basis:-matched idea-review-001.md MUST be refused
	// (even though origin/main still holds f0001's earlier cycle idea-review-001.md).
	capWtStale := filepath.Join(mainDir, ".worktree", "capture-f0001-stale")
	mustGitAC2(t, mainDir, env, "worktree", "add", "-q", "-b", "capture-f0001-stale", capWtStale, "origin/main")
	staleDoc := strings.Replace(f1Queued, "idea: queued", "idea: challenged", 1)
	writeFileAC2(t, filepath.Join(capWtStale, ".trackers/z-nile/issues/f0001/f0001.md"), staleDoc, 0o644)
	mustGitAC2(t, capWtStale, matureEnv1, "add", "-A")
	mustGitAC2(t, capWtStale, matureEnv1, "commit", "-qm", "tracker: new f0001 bypass challenge")
	if lso, lse, lrc := runCmdAC2(t, capWtStale, matureEnv1, znBin, "land", "-m", "tracker: new f0001 bypass challenge"); lrc == 0 || (!strings.Contains(lse, "idea-review-001.md") && !strings.Contains(strings.ToLower(lse), "basis")) {
		t.Fatalf("expected zn land to refuse stale earlier-cycle idea-review-001.md naming idea-review-001.md or Basis, got (%d):\nstdout:%s\nstderr:%s", lrc, lso, lse)
	}

	// C7. Re-maturing an owner-edited idea with echoed Scope decision line passes ParseDraft, writes Basis:, preserves Scope decision,
	// refuses non-`tracker: new f0001` land subject, and lands cleanly with `tracker: new f0001 ...`.
	capWtF1 := filepath.Join(mainDir, ".worktree", "capture-f0001")
	mustGitAC2(t, mainDir, env, "worktree", "add", "-q", "-b", "capture-f0001", capWtF1, "origin/main")
	matureEchoEnv := fxEnvAC2(tmp, znBin, znliveBin, stateDir, mainDir, "PATH="+stubPath, "ZN_CLI=claude", "PICKMAN_LAND_GATE=true", "STUB_ECHO_SCOPE=1")
	if so, se, rc := runCmdAC2(t, capWtF1, matureEchoEnv, znBin, "idea", "f0001", "--mature"); rc != 0 {
		t.Fatalf("zn idea f0001 --mature (with echoed Scope decision) failed (%d):\n%s\n%s", rc, so, se)
	}
	f1Rematured, err := os.ReadFile(filepath.Join(capWtF1, ".trackers/z-nile/issues/f0001/f0001.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(f1Rematured), `"Widen filter to include beta tributary"`) {
		t.Fatalf("re-maturing f0001 dropped prior Scope decision line:\n%s", string(f1Rematured))
	}
	f1Rev1, err := os.ReadFile(filepath.Join(capWtF1, ".trackers/z-nile/issues/f0001/idea-review-001.md"))
	if err != nil || !strings.Contains(string(f1Rev1), "Basis: ") {
		t.Fatalf("expected --mature idea-review-001.md to carry Basis: header, got (%v):\n%s", err, string(f1Rev1))
	}
	mustGitAC2(t, capWtF1, matureEchoEnv, "add", "-A")
	mustGitAC2(t, capWtF1, matureEchoEnv, "commit", "-qm", "chore: wrong subject")
	if lso, lse, lrc := runCmdAC2(t, capWtF1, matureEchoEnv, znBin, "land", "-m", "chore: wrong subject"); lrc == 0 || !strings.Contains(lse, "tracker: new f0001") {
		t.Fatalf("expected zn land to refuse non-`tracker: new f0001` subject naming `tracker: new f0001`, got (%d):\nstdout:%s\nstderr:%s", lrc, lso, lse)
	}
	if lso, lse, lrc := runCmdAC2(t, capWtF1, matureEchoEnv, znBin, "land", "-m", "tracker: new f0001 Updated captured idea"); lrc != 0 {
		t.Fatalf("expected zn land with `tracker: new f0001` subject to pass (%d):\n%s\n%s", lrc, lso, lse)
	}

	// ---- D. Direct publish.ValidateChanges + ideawork.ValidatePublishIdeaDoc negative guard suite (go test -overlay, zero repo writes) ----
	overlayDir := filepath.Join(tmp, "overlay")
	if err := os.MkdirAll(overlayDir, 0o755); err != nil {
		t.Fatal(err)
	}
	guardTestSrc := `package publish

import (
	"strings"
	"testing"

	"znile/internal/ideawork"
)

func TestF0563_ValidatePublishIdeaDocRefusals(t *testing.T) {
	base := ` + "`" + `---
id: f0001
type: feature
title: Base idea
slug: base-idea
raft: 
depends_on: []
tributary: alpha
emergent: false
design: draft
risk: normal
created: 2026-12-08
idea: challenged
status: new-red-fox-oak
---

# f0001: Base idea

## Problem
- Original problem.

Scope decision (user, 2026-12-08): "Keep existing scope"

## Non-goals
- None.

## Solution
- Original solution.

## Design
Draft design text.

## Unknowns & experiments
none

## Regression guard
Overrides: none

## Test plan
none

## Acceptance criteria

### Checked
- AC1: ok

### Judged
none

### Observed
none

## Implementation steps
1. Step one.

## Verification log
none

## Open to the human
none
` + "`" + `
	docPath := ".trackers/z-nile/issues/f0001/f0001.md"
	roots := []string{".trackers/z-nile"}
	opts := GuardOptions{
		ValidateIdeaDoc: func(_, _, existing, content string) error {
			return ideawork.ValidatePublishIdeaDoc(existing, content)
		},
	}
	runCheck := func(existing, next string) error {
		onOrigin := map[string]string{docPath: "blob"}
		read := func(p string) (string, bool, error) {
			if p == docPath {
				return existing, true, nil
			}
			return "", false, nil
		}
		return ValidateChanges([]Change{{Path: docPath, Content: next, Mode: "100644"}}, onOrigin, read, roots, CounterFile, opts)
	}

	// Valid idea edit passes
	validNext := strings.Replace(base, "- Original problem.", "- Updated problem.", 1)
	if err := runCheck(base, validNext); err != nil {
		t.Fatalf("expected valid idea edit to pass ValidateChanges, got: %v", err)
	}

	// Negative refusals
	cases := []struct {
		name     string
		existing string
		next     string
	}{
		{"mutates Design section", base, strings.Replace(base, "Draft design text.", "Hacked design text.", 1)},
		{"mutates Open to the human", base, strings.Replace(base, "## Open to the human\nnone", "## Open to the human\n- Fake ruling", 1)},
		{"mutates risk frontmatter", base, strings.Replace(base, "risk: normal", "risk: easy", 1)},
		{"mutates status frontmatter", base, strings.Replace(base, "status: new-red-fox-oak", "status: prepared-red-fox-oak", 1)},
		{"deletes prior Scope decision line", base, strings.Replace(base, "Scope decision (user, 2026-12-08): \"Keep existing scope\"\n", "", 1)},
		{"edits design: ready doc", strings.Replace(base, "design: draft", "design: ready", 1), strings.Replace(strings.Replace(base, "design: draft", "design: ready", 1), "- Original problem.", "- Hack", 1)},
		{"edits closed doc", strings.Replace(base, "status: new-red-fox-oak", "status: closed-red-fox-oak\nwont_do: done", 1), strings.Replace(strings.Replace(base, "status: new-red-fox-oak", "status: closed-red-fox-oak\nwont_do: done", 1), "- Original problem.", "- Hack", 1)},
	}
	for _, tc := range cases {
		if err := runCheck(tc.existing, tc.next); err == nil {
			t.Errorf("ValidateChanges + ValidatePublishIdeaDoc accepted forbidden mutation %q", tc.name)
		}
	}
}
`
	overlaySrcPath := filepath.Join(overlayDir, "f0563_guard_test.go")
	writeFileAC2(t, overlaySrcPath, guardTestSrc, 0o644)
	absTarget := filepath.Join(goRoot, "internal", "publish", "f0563_guard_acceptance_test.go")
	overlayJSON, err := json.Marshal(map[string]any{
		"Replace": map[string]string{absTarget: overlaySrcPath},
	})
	if err != nil {
		t.Fatal(err)
	}
	overlayCfg := filepath.Join(overlayDir, "overlay.json")
	writeFileAC2(t, overlayCfg, string(overlayJSON), 0o644)
	if so, se, rc := runCmdAC2(t, goRoot, env, "go", "test", "-v", "-count=1", "-overlay="+overlayCfg, "-run", "^TestF0563_ValidatePublishIdeaDocRefusals$", "./internal/publish"); rc != 0 {
		t.Fatalf("publish ValidatePublishIdeaDoc refusal suite failed (%d):\nstdout:%s\nstderr:%s", rc, so, se)
	}
}
