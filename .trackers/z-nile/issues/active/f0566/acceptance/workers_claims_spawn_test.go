package f0566_acceptance_test

import (
	"bufio"
	"bytes"
	"context"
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

func fxEnvAC2(tmp, znBin, znliveBin, stateDir, repoDir string) []string {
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
	so, se, code := runCmdAC2(t, dir, env, "git", args...)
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

func getJSONAC2(t *testing.T, addr, route, etag string) (int, string, map[string]any, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", "http://"+addr+route, nil)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", route, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var parsed map[string]any
	_ = json.Unmarshal(body, &parsed)
	return resp.StatusCode, resp.Header.Get("ETag"), parsed, string(body)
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

func issueDocAC2(id, slug, title, design, status, raft string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: %s
slug: %s
raft: %s
depends_on: []
tributary: worker
emergent: false
design: %s
risk: normal
size: 80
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
none
`, id, title, slug, raft, design, status, id, title, id, id, id, id, id)
}

func raftDocAC2(id, slug, title, issues, status string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: %s
slug: %s
single: false
issues: [%s]
tributary: worker
design: ready
risk: normal
created: 2026-12-08
status: %s
---

# %s: %s

## Theme
Fixture raft %s.

## Order & dependencies
1. %s
`, id, title, slug, issues, status, id, title, id, issues)
}

func TestAC2_QueueAPI_Trail_Pause_ClaimReleaseAndWorkerSpawn(t *testing.T) {
	goRoot := goRootAC2(t)
	repoTop := filepath.Dir(filepath.Dir(goRoot))

	tmp := t.TempDir()
	if real, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = real
	}
	binDir := filepath.Join(tmp, "b")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	znBin := buildBinAC2(t, goRoot, binDir, "zn", "./cmd/zn")
	znliveBin := buildBinAC2(t, goRoot, binDir, "znlive", "./cmd/znlive")

	bareDir := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	stateDir := filepath.Join(tmp, "d")
	sockDir := filepath.Join(tmp, "s")
	for _, d := range []string{bareDir, mainDir, stateDir, sockDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := fxEnvAC2(tmp, znBin, znliveBin, stateDir, mainDir)
	mustGitAC2(t, bareDir, env, "init", "--bare", "-q", "-b", "main")
	mustGitAC2(t, mainDir, env, "init", "-q", "-b", "main")
	mustGitAC2(t, mainDir, env, "config", "user.name", "Owner Test")
	mustGitAC2(t, mainDir, env, "config", "user.email", "f0566@example.invalid")
	mustGitAC2(t, mainDir, env, "remote", "add", "origin", bareDir)

	writeFileAC2(t, filepath.Join(mainDir, "zn"), "#!/usr/bin/env bash\nexec \""+znBin+"\" \"$@\"\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile", "projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile", "app", "index.html"), "<!doctype html><title>z-nile app</title>", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile", "app", "live.js"), "// live", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile", "skills", "z-work", "SKILL.md"), "---\nname: z-work\n---\n# Work\n", 0o644)
	for _, rel := range []string{
		"z-nile/templates/issue/doc.md",
		"z-nile/templates/issue/check.sh",
		"z-nile/templates/raft/doc.md",
		"z-nile/templates/raft/check.sh",
		"z-nile/vendor/marked.umd.js",
		"z-nile/lib/fence.sh",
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

	writeFileAC2(t, filepath.Join(mainDir, ".trackers", "next"), "issue 30 alpha-beta-gamma\nraft 30 delta-epsilon-zeta\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers", "z-nile", "tributaries.toml"),
		"[[tributary]]\nname = \"worker\"\npurpose = \"Workers\"\n", 0o644)

	checkBody := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	// c0001: new workable issue (should appear in next_picks)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/c0001.md"),
		issueDocAC2("c0001", "workable-one", "Workable one", "draft", "new-red-fox-oak", ""), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/check.sh"), checkBody, 0o755)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/idea-review-001.md"), "# Idea review\n\nVerdict: pass\n", 0o644)

	// c0002: orphaned preparing issue (no live worker, no carrier -> expired -> releasable via POST /api/claims/release)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/c0002.md"),
		issueDocAC2("c0002", "orphan-prep", "Orphan preparing", "draft", "preparing-blue-fox-oak", ""), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/check.sh"), checkBody, 0o755)

	// c0003: preparing issue actively held by live working worker (must refuse 409)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0003/c0003.md"),
		issueDocAC2("c0003", "live-held", "Live held", "draft", "preparing-green-fox-oak", ""), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0003/check.sh"), checkBody, 0o755)

	// c0004: done issue (must refuse 409)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/done/c0004/c0004.md"),
		issueDocAC2("c0004", "already-done", "Already done", "ready", "done-gray-fox-oak", ""), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/done/c0004/check.sh"), checkBody, 0o755)

	// R0001 + c0005: active raft with prompt.md (stopping via POST /api/claims/release moves back to backlog)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/rafts/active/R0001/R0001.md"),
		raftDocAC2("R0001", "active-raft", "Active raft", "c0005", "active-teal-fox-oak"), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/rafts/active/R0001/check.sh"), checkBody, 0o755)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/active/c0005/c0005.md"),
		issueDocAC2("c0005", "active-member", "Active member", "ready", "active-teal-fox-oak", "R0001"), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/active/c0005/check.sh"), checkBody, 0o755)

	// R0002: orphaned preparing backlog raft
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/rafts/R0002/R0002.md"),
		raftDocAC2("R0002", "orphan-raft", "Orphan raft", "", "preparing-gold-fox-oak"), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/rafts/R0002/check.sh"), checkBody, 0o755)

	// Ignore .cache/ and prompt.md so the main checkout stays clean, matching the real repository's .gitignore
	writeFileAC2(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.trackers/**/prompt.md\n", 0o644)
	mustGitAC2(t, mainDir, env, "add", "-A")
	mustGitAC2(t, mainDir, env, "commit", "-qm", "seed f0566 fixture")
	mustGitAC2(t, mainDir, env, "push", "-qu", "origin", "main")
	// Add ignored prompt.md beside active R0001
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/rafts/active/R0001/prompt.md"), "# prompt\n", 0o644)

	// Start znlive serve with short lost-after=0.25s and tick-every=0.1s so we can test live silent workers deterministically
	ctx, cancel := context.WithCancel(context.Background())
	daemon := exec.CommandContext(ctx, znliveBin, "serve", "--dir", stateDir, "--sock-dir", sockDir, "--repo-root", mainDir, "--lost-after", "0.25", "--tick-every", "0.1")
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
	sockPath := ""
	ready := false
	for i := 0; i < 150; i++ {
		if b, err := os.ReadFile(filepath.Join(stateDir, "socket")); err == nil {
			cand := strings.TrimSpace(string(b))
			if cand != "" {
				if c, err := net.DialTimeout("unix", cand, 100*time.Millisecond); err == nil {
					_ = c.Close()
					sockPath = cand
					ready = true
					break
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("daemon socket not ready; stderr:\n%s", dErr.String())
	}

	// Mint owner token
	rep := dialReqAC2(t, sockPath, map[string]any{
		"op": "app", "proto": 1, "dir": stateDir,
		"page":  filepath.Join(mainDir, "z-nile", "app", "index.html"),
		"owner": true, "explicit_page": false,
		"owner_home": os.Getenv("HOME"), "owner_path": os.Getenv("PATH"),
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

	// 1. Before board refresh: GET /api/queue returns state:"absent" with no filesystem path leaked
	code, _, qAbsent, qAbsentRaw := getJSONAC2(t, addr, "/api/queue", "")
	if code != http.StatusOK || qAbsent["state"] != "absent" || strings.Contains(qAbsentRaw, stateDir) {
		t.Fatalf("absent /api/queue = %d (%s), want 200 absent without path", code, qAbsentRaw)
	}

	// Register a worker that goes silent (lost) holding c0001, plus an active live worker holding c0003
	pid := os.Getpid()
	if r := dialReqAC2(t, sockPath, map[string]any{
		"op": "register", "proto": 1, "dir": stateDir, "worker": "silent-w1", "cli": "claude", "pid": pid, "mode": "session", "can": []string{"design/normal"},
	}); r["ok"] != true {
		t.Fatalf("register silent-w1 failed: %v", r)
	}
	if r := dialReqAC2(t, sockPath, map[string]any{
		"op": "claim", "proto": 1, "dir": stateDir, "worker": "silent-w1", "unit": "c0001", "activity": "design",
	}); r["ok"] != true {
		t.Fatalf("claim silent-w1 failed: %v", r)
	}
	// Wait until silent-w1 transitions to lost (> 0.25s + tick 0.1s)
	silentOK := false
	for i := 0; i < 40; i++ {
		_, _, stObj, stRaw := getJSONAC2(t, addr, "/api/state", "")
		if strings.Contains(stRaw, `"silent":true`) && strings.Contains(stRaw, `"lost_since"`) {
			for _, banned := range []string{`"host":`, `"pid":`, `"session":`} {
				if strings.Contains(stRaw, banned) {
					t.Fatalf("/api/state leaked %s: %s", banned, stRaw)
				}
			}
			_ = stObj
			silentOK = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !silentOK {
		t.Fatalf("expected silent-w1 claim to surface silent:true and lost_since in GET /api/state")
	}

	// Register active worker holding c0003 (kept fresh by beat before check)
	if r := dialReqAC2(t, sockPath, map[string]any{
		"op": "register", "proto": 1, "dir": stateDir, "worker": "active-w2", "cli": "claude", "pid": pid, "mode": "session", "can": []string{"design/normal"},
	}); r["ok"] != true {
		t.Fatalf("register active-w2 failed: %v", r)
	}
	if r := dialReqAC2(t, sockPath, map[string]any{
		"op": "claim", "proto": 1, "dir": stateDir, "worker": "active-w2", "unit": "c0003", "activity": "design",
	}); r["ok"] != true {
		t.Fatalf("claim active-w2 failed: %v", r)
	}

	// 2. Refresh board -> writes queue.json; verify GET /api/queue ok, ETag 304, silent & expired claims
	if so, se, rc := runCmdAC2(t, mainDir, env, znBin, "board", "-O"); rc != 0 {
		t.Fatalf("zn board -O failed (%d):\n%s\n%s", rc, so, se)
	}
	code, etag, qOK, qRaw := getJSONAC2(t, addr, "/api/queue", "")
	if code != http.StatusOK || qOK["state"] != "ok" || etag == "" {
		t.Fatalf("GET /api/queue = %d etag=%q body=%s", code, etag, qRaw)
	}
	if code304, _, _, _ := getJSONAC2(t, addr, "/api/queue", etag); code304 != http.StatusNotModified {
		t.Fatalf("GET /api/queue with ETag = %d, want 304", code304)
	}
	if !strings.Contains(qRaw, `"c0002"`) || !strings.Contains(qRaw, `"expired"`) || !strings.Contains(qRaw, `"silent"`) || !strings.Contains(qRaw, `"R0001"`) {
		t.Fatalf("GET /api/queue missing expected silent/expired/active claims: %s", qRaw)
	}

	// 3. HTTP security matrix for POST /api/claims/release, POST /api/workers/spawn, and POST /api/run/control
	client := &http.Client{Timeout: 10 * time.Second}
	for _, route := range []string{"/api/claims/release", "/api/workers/spawn", "/api/run/control"} {
		for _, m := range []string{"GET", "PUT", "DELETE"} {
			req, _ := http.NewRequest(m, "http://"+addr+route, nil)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("%s %s: %v", m, route, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 405", m, route, resp.StatusCode)
			}
		}
		// Bad Origin -> 403
		{
			req, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{}`))
			req.Header.Set("Origin", "http://evil.example")
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Header.Set("X-Zn-Token", tok)
			resp, _ := client.Do(req)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("bad origin POST %s = %d, want 403", route, resp.StatusCode)
			}
		}
		// Missing token -> 401 naming ./zn app --owner, Cache-Control: no-store, no CORS
		{
			req, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{}`))
			req.Header.Set("Origin", "http://"+addr)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			resp, _ := client.Do(req)
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(b), "zn app --owner") {
				t.Fatalf("no-token POST %s = %d (%s), want 401 naming zn app --owner", route, resp.StatusCode, string(b))
			}
			if resp.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("POST %s Cache-Control = %q", route, resp.Header.Get("Cache-Control"))
			}
		}
		// Unknown JSON field -> 400 (also proves /api/workers/spawn rejects custom flags/raft)
		{
			code, _, body := postJSONAC2(t, addr, route, tok, map[string]any{"flags": "--evil", "raft": "R0001"})
			if code != http.StatusBadRequest {
				t.Fatalf("unknown field POST %s = %d (%s), want 400", route, code, body)
			}
		}
	}

	// 4. POST /api/claims/release behaviour
	// 4a. Active healthy live worker holds c0003 -> beat to keep working, then refuse 409!
	_ = dialReqAC2(t, sockPath, map[string]any{"op": "beat", "proto": 1, "dir": stateDir, "worker": "active-w2"})
	if code, _, body := postJSONAC2(t, addr, "/api/claims/release", tok, map[string]any{"id": "c0003", "kind": "preparing"}); code != http.StatusConflict || !strings.Contains(body, "active-w2") {
		t.Fatalf("releasing active live worker's c0003 = %d (%s), want 409 naming active-w2", code, body)
	}
	// 4b. Done issue c0004 -> 409
	if code, _, body := postJSONAC2(t, addr, "/api/claims/release", tok, map[string]any{"id": "c0004"}); code != http.StatusConflict {
		t.Fatalf("releasing done c0004 = %d (%s), want 409", code, body)
	}
	// 4c. Silent live claim on c0001 (kind:"live") -> 200 live-release, frees silent-w1 claim in live.Core
	if code, obj, body := postJSONAC2(t, addr, "/api/claims/release", tok, map[string]any{"id": "c0001", "kind": "live", "worker": "silent-w1"}); code != http.StatusOK || obj["ok"] != true || obj["live_released"] != true {
		t.Fatalf("silent live release = %d (%s), want 200 ok + live_released", code, body)
	}
	// 4d. Orphaned preparing issue c0002 -> 200 status-new, refs/zn/state/status becomes new + provenance unblocked, main checkout clean
	if code, obj, body := postJSONAC2(t, addr, "/api/claims/release", tok, map[string]any{"id": "c0002", "kind": "preparing"}); code != http.StatusOK || obj["ok"] != true || obj["action"] != "status-new" {
		t.Fatalf("orphan preparing c0002 release = %d (%s), want 200 status-new", code, body)
	}
	if so, se, rc := runCmdAC2(t, mainDir, env, znBin, "status", "c0002"); rc != 0 || !strings.Contains(so, "new") {
		t.Fatalf("c0002 not reset to new via zn status (%d): stdout=%q stderr=%q", rc, so, se)
	}
	c2Prov := mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/c0002/provenance.md")
	if !strings.Contains(c2Prov, "| unblocked |") {
		t.Fatalf("c0002 provenance.md missing unblocked row:\n%s", c2Prov)
	}
	// 4e. Orphaned preparing backlog raft R0002 -> 200 release-raft
	if code, obj, body := postJSONAC2(t, addr, "/api/claims/release", tok, map[string]any{"id": "R0002", "kind": "preparing"}); code != http.StatusOK || obj["ok"] != true || obj["action"] != "release-raft" {
		t.Fatalf("orphan preparing R0002 release = %d (%s), want 200 release-raft", code, body)
	}
	if so, se, rc := runCmdAC2(t, mainDir, env, znBin, "status", "R0002"); rc != 0 || !strings.Contains(so, "prepared") {
		t.Fatalf("R0002 not reset to prepared via zn status (%d): stdout=%q stderr=%q", rc, so, se)
	}
	// 4f. Active raft R0001 -> 200 stop-raft, moved back to backlog prepared, prompt.md removed, main checkout clean
	if code, obj, body := postJSONAC2(t, addr, "/api/claims/release", tok, map[string]any{"id": "R0001", "kind": "active"}); code != http.StatusOK || obj["ok"] != true || obj["action"] != "stop-raft" {
		t.Fatalf("active raft R0001 stop = %d (%s), want 200 stop-raft", code, body)
	}
	if so, se, rc := runCmdAC2(t, mainDir, env, znBin, "status", "R0001"); rc != 0 || !strings.Contains(so, "prepared") {
		t.Fatalf("R0001 not moved to backlog prepared via zn status (%d): stdout=%q stderr=%q", rc, so, se)
	}
	if _, err := os.Stat(filepath.Join(mainDir, ".trackers/z-nile/rafts/active/R0001/prompt.md")); err == nil {
		t.Fatalf("R0001 prompt.md must be removed on stop")
	}
	if st := strings.TrimSpace(mustGitAC2(t, mainDir, env, "status", "--porcelain")); st != "" {
		t.Fatalf("main checkout dirty after claim release / stop: %q", st)
	}

	// Verify GET /api/queue refreshed automatically and now lists c0001/R0001 in next_picks matching ./zn work next
	_, _, qAfter, qAfterRaw := getJSONAC2(t, addr, "/api/queue", "")
	if qAfter["state"] != "ok" {
		t.Fatalf("GET /api/queue after release = %s", qAfterRaw)
	}
	factsAfter, _ := qAfter["facts"].(map[string]any)
	picks, _ := factsAfter["next_picks"].([]any)
	if len(picks) == 0 {
		t.Fatalf("expected non-empty next_picks after releasing claims, got: %s", qAfterRaw)
	}
	firstPick, _ := picks[0].(map[string]any)
	firstUnit, _ := firstPick["unit"].(string)
	wnOut, wnErr, wnCode := runCmdAC2(t, mainDir, env, znBin, "work", "next")
	if wnCode != 0 || !strings.Contains(wnOut, firstUnit) {
		t.Fatalf("rank-1 next_pick %q disagrees with ./zn work next (%d): stdout=%q stderr=%q", firstUnit, wnCode, wnOut, wnErr)
	}

	// 5. GET /api/trail/<id> (absent, ok with bounded tail & no path leaks, ETag 304, bad id rejected)
	if code, _, trAbsent, trRaw := getJSONAC2(t, addr, "/api/trail/c0009", ""); code != http.StatusOK || trAbsent["state"] != "absent" {
		t.Fatalf("GET /api/trail/c0009 = %d (%s), want 200 state=absent", code, trRaw)
	}
	if code, _, _, _ := getJSONAC2(t, addr, "/api/trail/../etc/passwd", ""); code != http.StatusBadRequest && code != http.StatusNotFound {
		t.Fatalf("traversal GET /api/trail/../etc/passwd = %d, want 400 or 404", code)
	}
	trailDir := filepath.Join(mainDir, ".cache", "dispatch", "c0002")
	writeFileAC2(t, filepath.Join(trailDir, "state.json"), `{"dir":"x","history":{},"id":"c0002","merged":{},"mode":"step","outcome":"running","pending":{},"pushed":{}}`, 0o644)
	writeFileAC2(t, filepath.Join(trailDir, "trail.log"), "step 1\nstep 2 ok\n", 0o644)
	code, trEtag, trOK, trRaw := getJSONAC2(t, addr, "/api/trail/c0002", "")
	if code != http.StatusOK || trOK["state"] != "ok" || trOK["running"] != true || trEtag == "" {
		t.Fatalf("GET /api/trail/c0002 = %d etag=%q body=%s", code, trEtag, trRaw)
	}
	if strings.Contains(trRaw, mainDir) || strings.Contains(trRaw, stateDir) {
		t.Fatalf("GET /api/trail/c0002 leaked filesystem path: %s", trRaw)
	}
	if code304, _, _, _ := getJSONAC2(t, addr, "/api/trail/c0002", trEtag); code304 != http.StatusNotModified {
		t.Fatalf("GET /api/trail/c0002 with ETag = %d, want 304", code304)
	}

	// 6. POST /api/run/control global and per-unit pause/resume reflected in GET /api/state
	if code, obj, body := postJSONAC2(t, addr, "/api/run/control", tok, map[string]any{"action": "pause"}); code != http.StatusOK || obj["ok"] != true {
		t.Fatalf("POST /api/run/control pause = %d (%s), want 200 ok", code, body)
	}
	if code, _, stObj, stRaw := getJSONAC2(t, addr, "/api/state", ""); code != http.StatusOK || stObj["paused"] != true {
		t.Fatalf("GET /api/state after global pause = %d (%s), want paused=true", code, stRaw)
	}
	if code, obj, body := postJSONAC2(t, addr, "/api/run/control", tok, map[string]any{"action": "pause", "id": "c0002"}); code != http.StatusOK || obj["ok"] != true {
		t.Fatalf("POST /api/run/control unit pause = %d (%s), want 200 ok", code, body)
	}
	if code, obj, body := postJSONAC2(t, addr, "/api/run/control", tok, map[string]any{"action": "resume", "id": "c0002"}); code != http.StatusOK || obj["ok"] != true {
		t.Fatalf("POST /api/run/control unit resume = %d (%s), want 200 ok", code, body)
	}
	if code, obj, body := postJSONAC2(t, addr, "/api/run/control", tok, map[string]any{"action": "resume"}); code != http.StatusOK || obj["ok"] != true {
		t.Fatalf("POST /api/run/control resume = %d (%s), want 200 ok", code, body)
	}
	if code, _, stObj, stRaw := getJSONAC2(t, addr, "/api/state", ""); code != http.StatusOK || stObj["paused"] == true {
		t.Fatalf("GET /api/state after global resume = %d (%s), want paused=false", code, stRaw)
	}

	// 7. PreToolUse guard-bash refuses `zn release --owner-release` while allowing plain `zn release R0002 --force`
	runGuard := func(command string) (int, string) {
		c := exec.Command(znBin, "guard-bash")
		c.Stdin = strings.NewReader(fmt.Sprintf(`{"tool_name":"Bash","tool_input":{"command":%q}}`, command))
		c.Env = env
		var se bytes.Buffer
		c.Stderr = &se
		err := c.Run()
		if err == nil {
			return 0, se.String()
		}
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), se.String()
		}
		t.Fatalf("guard-bash error: %v", err)
		return 1, se.String()
	}
	if rc, se := runGuard("./zn release c0002 --owner-release"); rc != 2 || !strings.Contains(se, "(approve)") {
		t.Fatalf("guard-bash must refuse --owner-release with exit 2 (approve), got %d %q", rc, se)
	}
	if rc, se := runGuard("./zn release R0002 --force"); rc != 0 {
		t.Fatalf("guard-bash must allow plain release --force, got %d %q", rc, se)
	}

	// 6. POST /api/workers/spawn launches detached ./zn work, logs to 0600 worker-spawn.log, omits pid/paths
	code, spObj, spRaw := postJSONAC2(t, addr, "/api/workers/spawn", tok, map[string]any{})
	if code != http.StatusOK || spObj["ok"] != true || spObj["launched"] != true || spObj["command"] != "./zn work" {
		t.Fatalf("POST /api/workers/spawn = %d (%s), want 200 ok/launched", code, spRaw)
	}
	for _, banned := range []string{`"pid"`, stateDir, mainDir} {
		if strings.Contains(spRaw, banned) {
			t.Fatalf("POST /api/workers/spawn leaked %q in %s", banned, spRaw)
		}
	}
	logPath := filepath.Join(stateDir, "worker-spawn.log")
	logged := false
	for i := 0; i < 60; i++ {
		if st, err := os.Stat(logPath); err == nil && st.Size() > 0 {
			if st.Mode().Perm()&0o077 != 0 {
				t.Fatalf("worker-spawn.log permissions %o must be private (0600)", st.Mode().Perm())
			}
			b, _ := os.ReadFile(logPath)
			if strings.Contains(string(b), "# Work") {
				logged = true
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !logged {
		b, _ := os.ReadFile(logPath)
		t.Fatalf("detached ./zn work did not write expected SKILL output to worker-spawn.log; got: %q", string(b))
	}
}
