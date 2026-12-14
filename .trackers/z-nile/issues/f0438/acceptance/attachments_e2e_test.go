package f0438_acceptance_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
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

const stubModelsTomlAC2 = `[dispatch]
auto_merge = []
stall_seconds = 60
tool_seconds = 60

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[activities.idea]
max_tokens = 300000
all = "xlight"

[activities.idea-challenge]
max_tokens = 300000
all = "light"

[activities.design]
max_tokens = 300000
easy = "xlight"
normal = "heavy"
risky = "heavy"

[activities.design-review]
max_tokens = 300000
easy = "light"
normal = "heavy"
risky = "ultra"

[activities.raft]
max_tokens = 300000
easy = "xlight"
normal = "light"
risky = "heavy"

[activities.raft-review]
max_tokens = 300000
easy = "light"
normal = "heavy"
risky = "ultra"

[activities.code]
max_tokens = 300000
easy = "xlight"
normal = "light"
risky = "heavy"

[activities.final-review]
max_tokens = 300000
easy = "light"
normal = "heavy"
risky = "ultra"

[activities.approve]
max_tokens = 300000
all = "heavy"
`

const stubClaudeBinAC2 = `#!/usr/bin/env bash
args="$*"
if [[ -n "${STUB_PROMPT_LOG:-}" ]]; then
  printf '%s\n---\n' "$args" >> "$STUB_PROMPT_LOG"
fi
if [[ "$args" == *sonnet* || "$args" == *opus* ]]; then
  cat <<'EOF'
## Findings
none

## Verdict
approve
EOF
  echo '{"type":"result","subtype":"success","usage":{"input_tokens":10,"cache_creation_input_tokens":0,"output_tokens":5}}'
  exit 0
fi
cat <<'EOF'
## Problem
- Capture-time idea needs attached diagram context.

## Solution
- Store the attached diagram under attachments and name it in prompts.

## Non-goals
- Removing attached files is out of scope.
EOF
echo '{"type":"result","subtype":"success","usage":{"input_tokens":8,"cache_creation_input_tokens":0,"output_tokens":4}}'
exit 0
`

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

func realGitAC2() string {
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
	// Strip session/dispatch/override vars while PRESERVING ac.sh's GIT_CONFIG_KEY_*/VALUE_*/COUNT,
	// PICKMAN_FENCE_*, and inherited GIT_CEILING_DIRECTORIES (appending tmp instead of clobbering).
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_APPROVE_SESSION": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true, "ZN_WORKER": true, "ZN_WORKER_PID": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true,
		"ZN_LAUNCHER_TOP": true, "ZN_CLI": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true,
		"ZN_HEADLESS": true, "ZN_TOP": true, "ZN_CWD": true, "ZN_ACTOR": true, "PATH": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_SYSTEM": true, "GIT_CONFIG_PARAMETERS": true,
		"GIT_CEILING_DIRECTORIES": true, "GIT_ALLOW_PROTOCOL": true, "GIT_TERMINAL_PROMPT": true,
		"PICKMAN_PUBLISH": true, "PICKMAN_FENCE_SPECS": true, "PICKMAN_WATCH_NET": true,
		"HOME": true, "XDG_CONFIG_HOME": true, "XDG_STATE_HOME": true, "GH_CONFIG_DIR": true,
	}
	origHome := os.Getenv("HOME")
	origRokit := os.Getenv("ROKIT_ROOT")
	origCeiling := os.Getenv("GIT_CEILING_DIRECTORIES")
	ceiling := tmp
	if origCeiling != "" {
		ceiling = origCeiling + string(os.PathListSeparator) + tmp
	}
	out := make([]string, 0, len(os.Environ())+22+len(extra))
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") || strings.HasPrefix(k, "ZN_MEASURE_") {
			continue
		}
		out = append(out, kv)
	}
	if origRokit == "" && origHome != "" {
		cand := filepath.Join(origHome, ".rokit")
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			out = append(out, "ROKIT_ROOT="+cand)
		}
	}
	base := append(out,
		"PATH="+cleanPathAC2(),
		"HOME="+filepath.Join(tmp, "home"),
		"XDG_CONFIG_HOME="+filepath.Join(tmp, "xdg"),
		"XDG_STATE_HOME="+filepath.Join(tmp, "state"),
		"GH_CONFIG_DIR="+filepath.Join(tmp, "gh"),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+ceiling,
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

func runCmdAC2(t *testing.T, dir string, env []string, stdin io.Reader, name string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = stdin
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
	out, errOut, code := runCmdAC2(t, dir, env, nil, realGitAC2(), args...)
	if code != 0 {
		t.Fatalf("git %v failed (%d):\nstdout:\n%s\nstderr:\n%s", args, code, out, errOut)
	}
	return out
}

func writeFileAC2(t *testing.T, p string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, data, mode); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func copyFileAC2(t *testing.T, src, dst string, mode os.FileMode) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	writeFileAC2(t, dst, b, mode)
}

func unixRPCAC2(t *testing.T, sock string, req map[string]any) map[string]any {
	t.Helper()
	conn, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", sock, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal rpc: %v", err)
	}
	if _, err := conn.Write(append(raw, '\n')); err != nil {
		t.Fatalf("write rpc: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read rpc: %v", err)
	}
	var resp map[string]any
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatalf("unmarshal rpc %q: %v", string(line), err)
	}
	return resp
}

func startDaemonAC2(t *testing.T, znliveBin, repoDir, stateDir string, env []string) (sockPath, baseURL, host, token string) {
	t.Helper()
	rawSockDir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatalf("mkdirtemp sock: %v", err)
	}
	sockDir, err := filepath.EvalSymlinks(rawSockDir)
	if err != nil {
		sockDir = rawSockDir
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, znliveBin, "serve", "--dir", stateDir, "--sock-dir", sockDir, "--repo", repoDir)
	cmd.Dir = repoDir
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start znlive serve: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		}
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			if cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			<-done
		}
		cancel()
	})

	ptrFile := filepath.Join(stateDir, "socket")
	deadline := time.Now().Add(9 * time.Second)
	for time.Now().Before(deadline) {
		if b, rerr := os.ReadFile(ptrFile); rerr == nil {
			cand := strings.TrimSpace(string(b))
			if cand != "" {
				if c, derr := net.DialTimeout("unix", cand, 200*time.Millisecond); derr == nil {
					_ = c.Close()
					sockPath = cand
					break
				}
			}
		}
		time.Sleep(40 * time.Millisecond)
	}
	if sockPath == "" {
		t.Fatalf("daemon socket never became ready via %s; stderr:\n%s", ptrFile, stderr.String())
	}

	rep := unixRPCAC2(t, sockPath, map[string]any{
		"op":            "app",
		"proto":         1,
		"dir":           stateDir,
		"page":          filepath.Join(repoDir, "z-nile", "app", "index.html"),
		"owner":         true,
		"owner_home":    filepath.Join(filepath.Dir(stateDir), "home"),
		"owner_path":    cleanPathAC2(),
		"owner_env":     env,
		"explicit_page": false,
	})
	if ok, _ := rep["ok"].(bool); !ok {
		t.Fatalf("mint owner token failed: %v (stderr: %s)", rep, stderr.String())
	}
	token, _ = rep["token"].(string)
	urlStr, _ := rep["url"].(string)
	if len(token) != 64 || !strings.HasPrefix(urlStr, "http://127.0.0.1:") {
		t.Fatalf("unexpected app --owner reply: url=%q tokenLen=%d", urlStr, len(token))
	}
	httpBytes, err := os.ReadFile(filepath.Join(stateDir, "http"))
	if err != nil {
		t.Fatalf("read http addr: %v", err)
	}
	host = strings.TrimSpace(string(httpBytes))
	baseURL = "http://" + host
	return sockPath, baseURL, host, token
}

func doHTTPAC2(t *testing.T, method, urlStr, host, origin, secFetch, token, contentType string, body []byte) (int, http.Header, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, urlStr, rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if host != "" {
		req.Host = host
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if secFetch != "" {
		req.Header.Set("Sec-Fetch-Site", secFetch)
	}
	if token != "" {
		req.Header.Set("X-Zn-Token", token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, urlStr, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp.StatusCode, resp.Header, data
}

func TestAC2_AttachmentsCLIBriefsBoardWalkAndDaemonRoutes(t *testing.T) {
	goRoot := goRootAC2(t)
	realRepo := filepath.Dir(filepath.Dir(goRoot))

	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("eval temp: %v", err)
	}
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	znBin := buildBinAC2(t, goRoot, binDir, "zn", "./cmd/zn")
	znliveBin := buildBinAC2(t, goRoot, binDir, "znlive", "./cmd/znlive")

	// Build isolated fixture repo + bare origin
	originDir := filepath.Join(tmp, "origin.git")
	repoDir := filepath.Join(tmp, "repo")
	stateDir := filepath.Join(tmp, "live")
	for _, d := range []string{originDir, repoDir, stateDir, filepath.Join(tmp, "home"), filepath.Join(tmp, "xdg"), filepath.Join(tmp, "state"), filepath.Join(tmp, "gh")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	env := fxEnvAC2(tmp, znBin, znliveBin, stateDir, repoDir)
	mustGitAC2(t, originDir, env, "init", "--bare", "-b", "main")
	mustGitAC2(t, repoDir, env, "init", "-b", "main")
	mustGitAC2(t, repoDir, env, "config", "user.name", "Fixture User")
	mustGitAC2(t, repoDir, env, "config", "user.email", "fixture@example.invalid")
	mustGitAC2(t, repoDir, env, "remote", "add", "origin", originDir)

	// Seed minimal repo files needed by zn, board, ready, approve, work, idea, audit, and live daemon
	writeFileAC2(t, filepath.Join(repoDir, ".gitignore"), []byte(".cache/\n.worktree/\n.trackers/*/rafts/active/*/prompt.md\n"), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"in-repo\"\n"), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers", "next"), []byte("issue 20 alpha-beta-gamma\nraft 20 delta-echo-foxtrot\n"), 0o644)
	// Exact ParseTributaries schema: name and purpose only (no id/title)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers", "z-nile", "tributaries.toml"), []byte("[[tributary]]\nname = \"pipeline\"\npurpose = \"Pipeline\"\n"), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".models.toml"), []byte(stubModelsTomlAC2), 0o644)
	copyFileAC2(t, filepath.Join(realRepo, "zn"), filepath.Join(repoDir, "zn"), 0o755)
	copyFileAC2(t, filepath.Join(realRepo, "z-nile", "lib", "fence.sh"), filepath.Join(repoDir, "z-nile", "lib", "fence.sh"), 0o644)
	copyFileAC2(t, filepath.Join(realRepo, "z-nile", "app", "index.html"), filepath.Join(repoDir, "z-nile", "app", "index.html"), 0o644)
	copyFileAC2(t, filepath.Join(realRepo, "z-nile", "app", "live.js"), filepath.Join(repoDir, "z-nile", "app", "live.js"), 0o644)
	copyFileAC2(t, filepath.Join(realRepo, "z-nile", "vendor", "marked.umd.js"), filepath.Join(repoDir, "z-nile", "vendor", "marked.umd.js"), 0o644)
	boardTplSrc := filepath.Join(realRepo, "z-nile", "templates", "board.html")
	if _, serr := os.Stat(boardTplSrc); serr != nil {
		boardTplSrc = filepath.Join(realRepo, "z-nile", "engine", "board.html")
	}
	copyFileAC2(t, boardTplSrc, filepath.Join(repoDir, "z-nile", "templates", "board.html"), 0o644)
	copyFileAC2(t, filepath.Join(realRepo, "z-nile", "templates", "prompt.md"), filepath.Join(repoDir, "z-nile", "templates", "prompt.md"), 0o644)
	copyFileAC2(t, filepath.Join(realRepo, "z-nile", "templates", "raft", "doc.md"), filepath.Join(repoDir, "z-nile", "templates", "raft", "doc.md"), 0o644)
	copyFileAC2(t, filepath.Join(realRepo, "z-nile", "templates", "raft", "check.sh"), filepath.Join(repoDir, "z-nile", "templates", "raft", "check.sh"), 0o755)

	// Seed:
	// - f0001: open backlog draft ticket (CLI --attach, land, board, work next, renumber)
	// - f0002: open backlog design: ready, risk: easy with 1 guess (waits in approve --queue AND readyable interactively)
	// - f0003: closed backlog ticket (refused by attach)
	// - f0004: open backlog unchallenged ticket (capture-time --text --attach with fake CLI)
	// - f0005: open backlog draft ticket (MaxPerTicket = 20 cap test)
	docF0001 := `---
id: f0001
type: feature
title: Picture test idea
slug: picture-test-idea
raft: 
depends_on: []
tributary: pipeline
emergent: false
design: draft
risk: normal
created: 2026-12-14
idea: challenged
status: new-calm-pine-fox
---

# f0001: Picture test idea

## Problem
- Needs attached mockup and diagram.

## Non-goals
- None.

## Solution
- Attach picture, Markdown, and HTML mockup.

## Design

## Acceptance criteria

### Checked
- AC1: works

## Test plan
Mutants: mutants.md

## Open to the human
none
`
	docF0002 := `---
id: f0002
type: feature
title: Ready ticket with pictures
slug: ready-ticket-with-pictures
raft: 
depends_on: []
tributary: pipeline
emergent: false
design: ready
risk: easy
created: 2026-12-14
idea: challenged
status: prepared-calm-oak-owl
---

# f0002: Ready ticket with pictures

## Problem
- Needs attached files carried into active and briefs.

## Non-goals
- None.

## Solution
- Carry attached files across lifecycle.

## Design

### Short note
Problem: carry attachments.
Change: none.
Files: ` + "`z-nile/go/internal/attachments/attachments.go`" + `
Test: ` + "`tests/unit/dummy.spec.luau`" + `
Risk: low.

## Regression guard
Overrides: none

## Acceptance criteria
- AC1: ` + "`tests/unit/dummy.spec.luau`" + `

## Test plan
Mutants: mutants.md

## Open to the human
none
`
	guessesF0002 := "# guesses\n- G1 (design, 2026-12-14): Keep easy short note Chose: easy Why: Fixture guess so f0002 waits in approve --queue while staying easy for ready\n"
	docF0003 := strings.ReplaceAll(docF0001, "f0001", "f0003")
	docF0003 = strings.Replace(docF0003, "status: new-calm-pine-fox", "status: closed-calm-pine-fox\nwont_do: closed for test", 1)
	docF0004 := strings.ReplaceAll(docF0001, "f0001", "f0004")
	docF0004 = strings.Replace(docF0004, "idea: challenged", "idea: unchallenged", 1)
	docF0005 := strings.ReplaceAll(docF0001, "f0001", "f0005")

	chkStub := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	chkF0002 := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true tests/unit/dummy.spec.luau\nfinish\n"
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0001/f0001.md"), []byte(docF0001), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0001/idea-review-001.md"), []byte("# Idea review 001\n\n## Findings\n- F1: none\n\n## Verdict\napprove\n"), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0001/check.sh"), []byte(chkStub), 0o755)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0002/f0002.md"), []byte(docF0002), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0002/guesses.md"), []byte(guessesF0002), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0002/check.sh"), []byte(chkF0002), 0o755)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0003/f0003.md"), []byte(docF0003), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0003/check.sh"), []byte(chkStub), 0o755)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0004/f0004.md"), []byte(docF0004), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0004/check.sh"), []byte(chkStub), 0o755)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0005/f0005.md"), []byte(docF0005), 0o644)
	writeFileAC2(t, filepath.Join(repoDir, ".trackers/z-nile/issues/f0005/check.sh"), []byte(chkStub), 0o755)

	mustGitAC2(t, repoDir, env, "add", "-A")
	mustGitAC2(t, repoDir, env, "commit", "-q", "-m", "tracker: new f0001 f0002 f0003 f0004 f0005 seed")
	mustGitAC2(t, repoDir, env, "push", "-q", "-u", "origin", "main")

	// Prepare sample valid and invalid files in scratch dir
	samples := filepath.Join(tmp, "samples")
	pngBytes, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+ip1sAAAAASUVORK5CYII=")
	if !bytes.Contains(pngBytes, []byte{'\r'}) {
		t.Fatalf("expected PNG header to contain CR byte")
	}
	jpgBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0xff, 0xd9}
	gifBytes := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	webpBytes := []byte("RIFF\x1a\x00\x00\x00WEBPVP8 \x0e\x00\x00\x00\x30\x01\x00\x9d\x01\x2a\x01\x00\x01\x00")
	// Include literal f0001 and tests/acceptance/f0001 in attached .md and .html to prove idutil skips attachments/ on renumber
	mdBytes := []byte("# Notes for f0001\n\nKeep tests/" + "acceptance/f0001 verbatim.\n")
	htmlBytes := []byte("<!doctype html><html><body><h1>Mockup f0001</h1><script>window.pwned=1</script></body></html>\n")
	pdfBytes := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n")
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	svgDoctypeBytes := []byte("<!DOCTYPE svg PUBLIC \"-//W3C//DTD SVG 1.1//EN\" \"http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd\">\n<svg></svg>")
	svgCommentBytes := []byte("<!-- Generator: Figma -->\n  <svg xmlns=\"http://www.w3.org/2000/svg\"></svg>")
	docxBytes := []byte("PK\x03\x04\x14\x00\x00\x00office-binary")
	heicBytes := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'h', 'e', 'i', 'c', 0x00, 0x00, 0x00, 0x00}
	tiffBytes := []byte{'I', 'I', '*', 0x00, 0x08, 0x00, 0x00, 0x00}
	bmpBytes := []byte{'B', 'M', 0x1e, 0x00, 0x00, 0x00, 0x00, 0x00}
	avifBytes := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'a', 'v', 'i', 'f', 0x00, 0x00, 0x00, 0x00}
	bigPNG := append(append([]byte(nil), pngBytes...), bytes.Repeat([]byte{0x00}, (2<<20)+10)...)
	longShotName := "Screen Shot 2026-12-14 at 06.40.27 very long macOS screenshot filename example for truncation test.png"

	writeFileAC2(t, filepath.Join(samples, "Sketch One.PNG"), pngBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, longShotName), pngBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "photo.jpg"), jpgBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "anim.gif"), gifBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "hero.webp"), webpBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "notes.md"), mdBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "mockup.html"), htmlBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "bad.pdf"), pdfBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "bad.svg"), svgBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "bad.heic"), heicBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "bad.tiff"), tiffBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "bad.bmp"), bmpBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "bad.avif"), avifBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "bad.docx"), docxBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "fake.png"), pdfBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "svg-as.html"), svgBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "svg-doctype.html"), svgDoctypeBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "svg-comment.html"), svgCommentBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "a..png"), pngBytes, 0o644)
	writeFileAC2(t, filepath.Join(samples, "empty.md"), []byte{}, 0o644)
	writeFileAC2(t, filepath.Join(samples, "huge.png"), bigPNG, 0o644)

	// --- Block A: CLI `./zn idea <id> --attach` (all-or-nothing, relative cwd, capture-time --text --attach, land guards) ---
	capWT := filepath.Join(repoDir, ".worktree", "capture-f0001")
	mustGitAC2(t, repoDir, env, "worktree", "add", "-q", "-b", "capture-f0001", capWT, "origin/main")

	// 1. Unsupported types & disguised files refused with canonical message naming accepted types + zn import, adding NOTHING
	for _, bad := range []string{"bad.pdf", "bad.svg", "bad.heic", "bad.tiff", "bad.bmp", "bad.avif", "bad.docx", "fake.png", "svg-as.html", "svg-doctype.html", "svg-comment.html"} {
		_, errOut, code := runCmdAC2(t, capWT, env, nil, znBin, "idea", "f0001", "--attach", filepath.Join(samples, "notes.md"), "--attach", filepath.Join(samples, bad))
		if code == 0 {
			t.Fatalf("expected refusal for %s, got exit 0", bad)
		}
		if !strings.Contains(errOut, "PNG") || !strings.Contains(errOut, "zn import") {
			t.Fatalf("refusal for %s must name accepted types and zn import, got: %s", bad, errOut)
		}
		if _, serr := os.Stat(filepath.Join(capWT, ".trackers/z-nile/issues/f0001/attachments")); serr == nil {
			t.Fatalf("all-or-nothing violated: attachments dir created after refusing %s", bad)
		}
	}
	for _, bad := range []string{"empty.md", "huge.png"} {
		_, _, code := runCmdAC2(t, capWT, env, nil, znBin, "idea", "f0001", "--attach", filepath.Join(samples, bad))
		if code == 0 {
			t.Fatalf("expected refusal for %s, got exit 0", bad)
		}
	}

	// 2. Attach all 6 accepted formats standalone + long macOS screenshot name (truncates stem to <=80 bytes) + relative path from subdir
	out, errOut, code := runCmdAC2(t, capWT, env, nil, znBin, "idea", "f0001",
		"--attach", filepath.Join(samples, "Sketch One.PNG"),
		"--attach", filepath.Join(samples, longShotName),
		"--attach", filepath.Join(samples, "anim.gif"),
		"--attach", filepath.Join(samples, "hero.webp"),
		"--attach", filepath.Join(samples, "notes.md"),
		"--attach", filepath.Join(samples, "mockup.html"),
	)
	if code != 0 {
		t.Fatalf("standalone --attach failed (%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	if !strings.Contains(out, ".trackers/z-nile/issues/f0001/attachments/sketch-one.png") {
		t.Fatalf("expected sanitized attachment path in stdout, got: %s", out)
	}
	// Verify long screenshot name was sanitized to <= 80 bytes ending in .png
	ents, _ := os.ReadDir(filepath.Join(capWT, ".trackers/z-nile/issues/f0001/attachments"))
	foundTrunc := false
	for _, de := range ents {
		if strings.HasPrefix(de.Name(), "screen-shot-") && strings.HasSuffix(de.Name(), ".png") && len(de.Name()) <= 80 {
			foundTrunc = true
		}
	}
	if !foundTrunc {
		t.Fatalf("expected truncated <=80-byte screen-shot-*.png in f0001/attachments")
	}

	// Relative --attach from nested subdirectory resolves against callerCwd (cmd/zn/main.go)
	subDir := filepath.Join(capWT, "z-nile")
	relToPhoto, err := filepath.Rel(subDir, filepath.Join(samples, "photo.jpg"))
	if err != nil {
		t.Fatalf("rel photo: %v", err)
	}
	rOut, rErr, rCode := runCmdAC2(t, subDir, env, nil, znBin, "idea", "f0001", "--attach", relToPhoto)
	if rCode != 0 || !strings.Contains(rOut, ".trackers/z-nile/issues/f0001/attachments/photo.jpg") {
		t.Fatalf("relative --attach from subdir failed (%d): stdout=%q stderr=%q", rCode, rOut, rErr)
	}

	// 3. Duplicate / case-colliding filename refused (Non-goal 2)
	_, _, code = runCmdAC2(t, capWT, env, nil, znBin, "idea", "f0001", "--attach", filepath.Join(samples, "Sketch One.PNG"))
	if code == 0 {
		t.Fatalf("expected refusal on duplicate attachment filename")
	}

	// 4. `./zn land` accepts added-only attachments on f0001 with ZERO `<id>.md` edits (G4), and `./zn audit` passes on valid attachments
	mustGitAC2(t, capWT, env, "add", "-A")
	mustGitAC2(t, capWT, env, "commit", "-q", "-m", "tracker: attach files to f0001")
	landEnv := append(append([]string(nil), env...), "PICKMAN_LAND_GATE=true")
	lOut, lErr, lCode := runCmdAC2(t, capWT, landEnv, nil, znBin, "land")
	if lCode != 0 {
		t.Fatalf("zn land of added-only attachments failed (%d):\nstdout:\n%s\nstderr:\n%s", lCode, lOut, lErr)
	}
	mustGitAC2(t, repoDir, env, "pull", "--ff-only", "-q", "origin", "main")
	if aOut, aErr, aCode := runCmdAC2(t, repoDir, env, nil, znBin, "audit"); aCode != 0 {
		t.Fatalf("zn audit must pass on repoDir with valid landed attachments (%d):\nstdout:\n%s\nstderr:\n%s", aCode, aOut, aErr)
	}

	// 5. Capture-time `./zn idea f0004 --text "..." --attach ...` in its own capture worktree (without calling zn land on unchallenged f0004)
	cap4WT := filepath.Join(repoDir, ".worktree", "capture-f0004")
	mustGitAC2(t, repoDir, env, "worktree", "add", "-q", "-b", "capture-f0004", cap4WT, "origin/main")
	stubDir := filepath.Join(cap4WT, ".cache", "stub-bin")
	writeFileAC2(t, filepath.Join(stubDir, "claude"), []byte(stubClaudeBinAC2), 0o755)
	promptLog := filepath.Join(tmp, "stub-prompts.log")
	ideaEnv := append(append([]string(nil), env...),
		"PATH="+stubDir+string(os.PathListSeparator)+cleanPathAC2(),
		"STUB_PROMPT_LOG="+promptLog,
	)
	// Upfront all-or-nothing refusal before invoking the model CLI
	if _, _, badCode := runCmdAC2(t, cap4WT, ideaEnv, nil, znBin, "idea", "f0004", "--text", "Bad attach", "--attach", filepath.Join(samples, "bad.pdf"), "--cli", "claude"); badCode == 0 {
		t.Fatalf("capture-time zn idea --text --attach bad.pdf must be refused")
	}
	if _, serr := os.Stat(promptLog); serr == nil {
		t.Fatalf("invalid --attach must fail before invoking the model CLI")
	}
	if _, serr := os.Stat(filepath.Join(cap4WT, ".trackers/z-nile/issues/f0004/attachments")); serr == nil {
		t.Fatalf("invalid capture-time --attach must not create attachments/")
	}
	iOut, iErr, iCode := runCmdAC2(t, cap4WT, ideaEnv, nil, znBin, "idea", "f0004", "--text", "Capture with diagram", "--attach", filepath.Join(samples, "Sketch One.PNG"), "--cli", "claude")
	if iCode != 0 {
		t.Fatalf("capture-time zn idea --text --attach failed (%d):\nstdout:\n%s\nstderr:\n%s", iCode, iOut, iErr)
	}
	plog, _ := os.ReadFile(promptLog)
	if strings.Count(string(plog), ".trackers/z-nile/issues/f0004/attachments/sketch-one.png") < 2 {
		t.Fatalf("capture-time idea author and challenge prompts must both name attached file, log:\n%s", string(plog))
	}
	if _, serr := os.Stat(filepath.Join(cap4WT, ".trackers/z-nile/issues/f0004/attachments/sketch-one.png")); serr != nil {
		t.Fatalf("capture-time --attach did not write attachment file: %v", serr)
	}
	if f4Doc, err := os.ReadFile(filepath.Join(cap4WT, ".trackers/z-nile/issues/f0004/f0004.md")); err != nil || !strings.Contains(string(f4Doc), "idea: challenged") {
		t.Fatalf("capture-time --text --attach must mark f0004.md idea: challenged (err=%v)", err)
	}
	if _, serr := os.Stat(filepath.Join(cap4WT, ".trackers/z-nile/issues/f0004/idea-review-001.md")); serr != nil {
		t.Fatalf("capture-time --text --attach must write idea-review-001.md: %v", serr)
	}

	// 6. `./zn land` refuses M (modified), D (deleted), 100755 (executable), and invalid (.pdf / PDF-as-PNG) under attachments/
	badCases := []struct {
		name  string
		setup func(wt string)
	}{
		{"modify", func(wt string) {
			writeFileAC2(t, filepath.Join(wt, ".trackers/z-nile/issues/f0001/attachments/notes.md"), []byte("# Modified\n"), 0o644)
		}},
		{"delete", func(wt string) {
			_ = os.Remove(filepath.Join(wt, ".trackers/z-nile/issues/f0001/attachments/notes.md"))
		}},
		{"exec-mode", func(wt string) {
			writeFileAC2(t, filepath.Join(wt, ".trackers/z-nile/issues/f0001/attachments/exec.md"), []byte("# Exec\n"), 0o755)
		}},
		{"bad-pdf", func(wt string) {
			writeFileAC2(t, filepath.Join(wt, ".trackers/z-nile/issues/f0001/attachments/bad.pdf"), pdfBytes, 0o644)
		}},
		{"disguised-png", func(wt string) {
			writeFileAC2(t, filepath.Join(wt, ".trackers/z-nile/issues/f0001/attachments/fake.png"), pdfBytes, 0o644)
		}},
	}
	for _, bc := range badCases {
		badWT := filepath.Join(repoDir, ".worktree", "capture-bad-"+bc.name)
		mustGitAC2(t, repoDir, env, "worktree", "add", "-q", "-b", "capture-bad-"+bc.name, badWT, "origin/main")
		bc.setup(badWT)
		mustGitAC2(t, badWT, env, "add", "-A")
		mustGitAC2(t, badWT, env, "commit", "-q", "-m", "bad attachment "+bc.name)
		_, _, lc := runCmdAC2(t, badWT, landEnv, nil, znBin, "land")
		if lc == 0 {
			t.Fatalf("zn land must refuse %s under attachments/", bc.name)
		}
		if bc.name == "bad-pdf" {
			// Also prove `./zn audit` catches invalid attachments committed directly on a branch (prep/layer bypass guard)
			aOut, aErr, aCode := runCmdAC2(t, badWT, env, nil, znBin, "audit")
			if aCode != 1 || !strings.Contains(aOut, "attachments") || !strings.Contains(aOut, "bad.pdf") {
				t.Fatalf("zn audit must fail (exit 1) naming attachments and bad.pdf on stdout, got code=%d stdout=%q stderr=%q", aCode, aOut, aErr)
			}
		}
	}

	// 7. MaxPerTicket = 20 cap via CLI on f0005 (20 succeed, 21st refused)
	cap5WT := filepath.Join(repoDir, ".worktree", "capture-f0005")
	mustGitAC2(t, repoDir, env, "worktree", "add", "-q", "-b", "capture-f0005", cap5WT, "origin/main")
	batchArgs := []string{"idea", "f0005"}
	for i := 1; i <= 20; i++ {
		p := filepath.Join(samples, fmt.Sprintf("cap-%02d.png", i))
		writeFileAC2(t, p, pngBytes, 0o644)
		batchArgs = append(batchArgs, "--attach", p)
	}
	if cOut, cErr, cCode := runCmdAC2(t, cap5WT, env, nil, znBin, batchArgs...); cCode != 0 {
		t.Fatalf("attaching 20 files failed (%d): %s %s", cCode, cOut, cErr)
	}
	p21 := filepath.Join(samples, "cap-21.png")
	writeFileAC2(t, p21, pngBytes, 0o644)
	if _, _, cCode := runCmdAC2(t, cap5WT, env, nil, znBin, "idea", "f0005", "--attach", p21); cCode == 0 {
		t.Fatalf("21st CLI attachment must be refused (MaxPerTicket = 20)")
	}
	mustGitAC2(t, cap5WT, env, "add", "-A")
	mustGitAC2(t, cap5WT, env, "commit", "-q", "-m", "tracker: attach 20 files to f0005")
	if lOut, lErr, lCode := runCmdAC2(t, cap5WT, landEnv, nil, znBin, "land"); lCode != 0 {
		t.Fatalf("land 20 attachments on f0005 failed (%d): %s %s", lCode, lOut, lErr)
	}
	mustGitAC2(t, repoDir, env, "pull", "--ff-only", "-q", "origin", "main")

	// 8. `zn renumber f0001 f0009` moves attachments/ intact without rewriting IDs inside attached .md/.html
	renWT := filepath.Join(repoDir, ".worktree", "renumber-check")
	mustGitAC2(t, repoDir, env, "worktree", "add", "-q", "-b", "renumber-check", renWT, "origin/main")
	if rnOut, rnErr, rnCode := runCmdAC2(t, renWT, env, nil, znBin, "renumber", "f0001", "f0009"); rnCode != 0 {
		t.Fatalf("zn renumber f0001 f0009 failed (%d): %s %s", rnCode, rnOut, rnErr)
	}
	gotRenMD, err := os.ReadFile(filepath.Join(renWT, ".trackers/z-nile/issues/f0009/attachments/notes.md"))
	if err != nil || !bytes.Equal(gotRenMD, mdBytes) {
		t.Fatalf("renumber must preserve attached notes.md verbatim (zero ID rewrite): err=%v got=%q", err, string(gotRenMD))
	}
	gotRenHTML, err := os.ReadFile(filepath.Join(renWT, ".trackers/z-nile/issues/f0009/attachments/mockup.html"))
	if err != nil || !bytes.Equal(gotRenHTML, htmlBytes) {
		t.Fatalf("renumber must preserve attached mockup.html verbatim: err=%v got=%q", err, string(gotRenHTML))
	}

	// --- Block B: ContractHash baseline (Non-goal 1), PreToolUse hook, static board (with space/# out dir), design brief ---
	q0Out, q0Err, q0Code := runCmdAC2(t, repoDir, env, nil, znBin, "approve", "--queue")
	if q0Code != 0 {
		t.Fatalf("baseline zn approve --queue failed (%d):\nstdout:\n%s\nstderr:\n%s", q0Code, q0Out, q0Err)
	}
	queueHashOf := func(id string) string {
		t.Helper()
		matches, _ := filepath.Glob(filepath.Join(repoDir, ".cache", "approve", "*", "queue.tsv"))
		if len(matches) == 0 {
			t.Fatalf("no queue.tsv found")
		}
		raw, rerr := os.ReadFile(matches[len(matches)-1])
		if rerr != nil {
			t.Fatalf("read queue.tsv: %v", rerr)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			cols := strings.Split(line, "\t")
			if len(cols) >= 3 && cols[0] == id {
				return cols[2]
			}
		}
		t.Fatalf("ticket %s not found in queue.tsv:\n%s", id, string(raw))
		return ""
	}
	hashBeforeAttach := queueHashOf("f0002")
	if len(hashBeforeAttach) != 64 {
		t.Fatalf("expected 64-hex baseline contract hash for f0002, got %q", hashBeforeAttach)
	}

	// PreToolUse hook refuses `--owner-attach` while allowing plain `--attach`
	hookDenyIn := `{"tool_name":"Bash","tool_input":{"command":"./zn idea --owner-attach f0001 --name a.png"}}`
	_, hErr, hCode := runCmdAC2(t, repoDir, env, strings.NewReader(hookDenyIn), znBin, "guard-bash")
	if hCode != 2 || !strings.Contains(hErr, "approve") {
		t.Fatalf("guard-bash must refuse --owner-attach with exit 2 and rule approve, got code=%d stderr=%q", hCode, hErr)
	}
	hookAllowIn := `{"tool_name":"Bash","tool_input":{"command":"./zn idea f0001 --attach a.png"}}`
	_, hErr, hCode = runCmdAC2(t, repoDir, env, strings.NewReader(hookAllowIn), znBin, "guard-bash")
	if hCode != 0 {
		t.Fatalf("guard-bash must allow plain --attach, got code=%d stderr=%q", hCode, hErr)
	}

	// Static HTML board into a space + '#' output dir renders PNG inline as data URI and percent-encodes relative .md & .html links
	boardOutDir := filepath.Join(tmp, "my #1 board")
	if err := os.MkdirAll(boardOutDir, 0o755); err != nil {
		t.Fatalf("mkdir boardOutDir: %v", err)
	}
	boardOut := filepath.Join(boardOutDir, "board.html")
	bOut, bErr, bCode := runCmdAC2(t, repoDir, env, nil, znBin, "board", "-O", "--out", boardOut)
	if bCode != 0 {
		t.Fatalf("zn board -O failed (%d):\nstdout:\n%s\nstderr:\n%s", bCode, bOut, bErr)
	}
	boardHTML, err := os.ReadFile(boardOut)
	if err != nil {
		t.Fatalf("read board html: %v", err)
	}
	boardStr := string(boardHTML)
	if !strings.Contains(boardStr, "data:image/png;base64,") || !strings.Contains(boardStr, "sketch-one.png") {
		t.Fatalf("static board must inline attached PNG as data URI")
	}
	if !strings.Contains(boardStr, "notes.md") || !strings.Contains(boardStr, "mockup.html") || !strings.Contains(boardStr, "../repo/.trackers/z-nile/issues/f0001/attachments/notes.md") {
		t.Fatalf("static board must compute OutPath-relative links to attached .md and .html files")
	}

	// Design brief via `./zn work next f0001 --one` names attached files
	workEnv := append(append([]string(nil), env...), "ZN_CLI=claude")
	wOut, wErr, wCode := runCmdAC2(t, repoDir, workEnv, nil, znBin, "work", "next", "f0001", "--one")
	if wCode != 0 {
		t.Fatalf("zn work next f0001 --one failed (%d):\nstdout:\n%s\nstderr:\n%s", wCode, wOut, wErr)
	}
	if !strings.Contains(wOut, ".trackers/z-nile/issues/f0001/attachments/sketch-one.png") {
		t.Fatalf("design brief (work next) must name f0001's attached files, got:\n%s", wOut)
	}

	// --- Block C: Live Daemon HTTP routes (GET / CSP, POST /api/ideas/attach, GET /api/{ideas/list,units,approvals}, GET /api/attachment/) ---
	_, baseURL, host, token := startDaemonAC2(t, znliveBin, repoDir, stateDir, env)
	origin := "http://" + host

	// 0. Main app page GET / CSP carries frame-src 'self' while keeping default-src 'none' and frame-ancestors 'none'
	if code, hdr, _ := doHTTPAC2(t, "GET", baseURL+"/", host, "", "", "", "", nil); code != 200 {
		t.Fatalf("GET / = %d, want 200", code)
	} else {
		mainCSP := hdr.Get("Content-Security-Policy")
		for _, must := range []string{"default-src 'none'", "frame-src 'self'", "frame-ancestors 'none'"} {
			if !strings.Contains(mainCSP, must) {
				t.Fatalf("GET / CSP missing %q: %q", must, mainCSP)
			}
		}
	}

	// 1. POST /api/ideas/attach security guards: 405, 403 Host, 403 Origin, 403 Sec-Fetch-Site, 401 bad token
	if code, _, _ := doHTTPAC2(t, "GET", baseURL+"/api/ideas/attach", host, origin, "same-origin", token, "", nil); code != 405 {
		t.Fatalf("GET /api/ideas/attach = %d, want 405", code)
	}
	if code, _, _ := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", "evil.example:80", origin, "same-origin", token, "application/json", []byte(`{}`)); code != 403 {
		t.Fatalf("bad Host POST /api/ideas/attach = %d, want 403", code)
	}
	if code, _, _ := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, "http://evil.example", "same-origin", token, "application/json", []byte(`{}`)); code != 403 {
		t.Fatalf("bad Origin POST /api/ideas/attach = %d, want 403", code)
	}
	if code, _, _ := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "cross-site", token, "application/json", []byte(`{}`)); code != 403 {
		t.Fatalf("cross-site POST /api/ideas/attach = %d, want 403", code)
	}
	if code, hdr, body := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "same-origin", "00", "application/json", []byte(`{}`)); code != 401 || !strings.Contains(string(body), "./zn app --owner") || hdr.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("bad token POST /api/ideas/attach = %d body=%q acao=%q", code, string(body), hdr.Get("Access-Control-Allow-Origin"))
	}

	// 2. POST /api/ideas/attach refuses PDF (400), >2 MiB (413), >20 files on f0005 (409)
	badPDFBody, _ := json.Marshal(map[string]any{"id": "f0002", "name": "spec.pdf", "dataBase64": base64.StdEncoding.EncodeToString(pdfBytes)})
	if code, _, body := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "same-origin", token, "application/json", badPDFBody); code != 400 || !strings.Contains(string(body), "PNG") || !strings.Contains(string(body), "zn import") {
		t.Fatalf("PDF upload = %d body=%q, want 400 with accepted types & zn import", code, string(body))
	}
	bigBody, _ := json.Marshal(map[string]any{"id": "f0002", "name": "huge.png", "dataBase64": base64.StdEncoding.EncodeToString(bigPNG)})
	if code, _, _ := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "same-origin", token, "application/json", bigBody); code != 413 {
		t.Fatalf(">2 MiB upload = %d, want 413", code)
	}
	cap21Body, _ := json.Marshal(map[string]any{"id": "f0005", "name": "cap-21.png", "dataBase64": base64.StdEncoding.EncodeToString(pngBytes)})
	if code, _, _ := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "same-origin", token, "application/json", cap21Body); code != 409 {
		t.Fatalf("21st HTTP attachment on f0005 = %d, want 409", code)
	}

	// 3. POST /api/ideas/attach multipart upload succeeds on f0002 (PNG with \r\n bytes!) and leaves main checkout clean
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	_ = mw.WriteField("id", "f0002")
	fw, _ := mw.CreateFormFile("file", "Board Sketch.png")
	_, _ = fw.Write(pngBytes)
	_ = mw.Close()
	code, hdr, body := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "same-origin", token, mw.FormDataContentType(), mp.Bytes())
	if code != 200 {
		t.Fatalf("multipart POST /api/ideas/attach = %d body=%q", code, string(body))
	}
	if hdr.Get("Cache-Control") != "no-store" || hdr.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unexpected headers on POST /api/ideas/attach: %v", hdr)
	}
	if st := strings.TrimSpace(mustGitAC2(t, repoDir, env, "status", "--porcelain")); st != "" {
		t.Fatalf("main checkout must remain clean after POST /api/ideas/attach, got:\n%s", st)
	}

	// 4. Duplicate upload returns 409 Conflict (Non-goal 2); closed ticket f0003 returns 409
	dupJSON, _ := json.Marshal(map[string]any{"id": "f0002", "name": "BOARD-SKETCH.PNG", "dataBase64": base64.StdEncoding.EncodeToString(pngBytes)})
	if code, _, _ := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "same-origin", token, "application/json", dupJSON); code != 409 {
		t.Fatalf("duplicate upload = %d, want 409", code)
	}
	closedJSON, _ := json.Marshal(map[string]any{"id": "f0003", "name": "ok.png", "dataBase64": base64.StdEncoding.EncodeToString(pngBytes)})
	if code, _, _ := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "same-origin", token, "application/json", closedJSON); code != 409 {
		t.Fatalf("closed ticket upload = %d, want 409", code)
	}

	// 5. JSON base64 upload of HTML mockup on f0002 succeeds, and livefacts -> web GET /api/{ideas/list,units,approvals} all surface f0002's attachments
	htmlJSON, _ := json.Marshal(map[string]any{"id": "f0002", "name": "preview.html", "dataBase64": base64.StdEncoding.EncodeToString(htmlBytes)})
	if code, _, body := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "same-origin", token, "application/json", htmlJSON); code != 200 {
		t.Fatalf("JSON HTML upload = %d body=%q", code, string(body))
	}
	for _, ep := range []string{"/api/ideas/list", "/api/units", "/api/approvals"} {
		gCode, _, gBody := doHTTPAC2(t, "GET", baseURL+ep, host, origin, "same-origin", "", "", nil)
		if gCode != 200 {
			t.Fatalf("GET %s = %d body=%q", ep, gCode, string(gBody))
		}
		txt := string(gBody)
		if !strings.Contains(txt, `"/api/attachment/f0002/board-sketch.png"`) || !strings.Contains(txt, `"/api/attachment/f0002/preview.html"`) {
			t.Fatalf("GET %s must surface validated f0002 attachment URLs, got:\n%s", ep, txt)
		}
	}

	// 6. GET /api/attachment/<id>/<name> security, CSP sandbox, MIME, ETag 304, traversal, symlink, hard-link & 404 checks
	if code, _, _ := doHTTPAC2(t, "POST", baseURL+"/api/attachment/f0002/board-sketch.png", host, origin, "same-origin", token, "", nil); code != 405 {
		t.Fatalf("POST /api/attachment/ = %d, want 405", code)
	}
	if code, _, _ := doHTTPAC2(t, "GET", baseURL+"/api/attachment/f0002/board-sketch.png", "evil.example:80", "", "", "", "", nil); code != 403 {
		t.Fatalf("bad Host GET /api/attachment/ = %d, want 403", code)
	}
	for _, badPath := range []string{
		"/api/attachment/f0002/..%2Ff0002.md",
		"/api/attachment/f0002/a..png",
		"/api/attachment/f0002/sub/a.png",
		"/api/attachment/badid/a.png",
		"/api/attachment/f0002/bad.pdf",
	} {
		if code, _, _ := doHTTPAC2(t, "GET", baseURL+badPath, host, origin, "same-origin", "", "", nil); code != 400 && code != 404 {
			t.Fatalf("bad path %s = %d, want 400/404", badPath, code)
		}
	}
	if code, _, body := doHTTPAC2(t, "GET", baseURL+"/api/attachment/f0002/missing.png", host, origin, "same-origin", "", "", nil); code != 404 || strings.Contains(string(body), repoDir) {
		t.Fatalf("missing attachment = %d body=%q (must be 404 and leak no path)", code, string(body))
	}

	// Image GET + ETag 304
	code, hdr, gotPNG := doHTTPAC2(t, "GET", baseURL+"/api/attachment/f0002/board-sketch.png", host, origin, "same-origin", "", "", nil)
	if code != 200 || hdr.Get("Content-Type") != "image/png" || !bytes.Equal(gotPNG, pngBytes) {
		t.Fatalf("GET image = %d ct=%q len=%d", code, hdr.Get("Content-Type"), len(gotPNG))
	}
	if hdr.Get("X-Content-Type-Options") != "nosniff" || hdr.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("image security headers wrong: %v", hdr)
	}
	etag := hdr.Get("ETag")
	if etag == "" {
		t.Fatalf("expected ETag on GET /api/attachment/")
	}
	req304, _ := http.NewRequest("GET", baseURL+"/api/attachment/f0002/board-sketch.png", nil)
	req304.Host = host
	req304.Header.Set("If-None-Match", etag)
	resp304, err := (&http.Client{Timeout: 10 * time.Second}).Do(req304)
	if err != nil {
		t.Fatalf("304 req failed: %v", err)
	}
	_ = resp304.Body.Close()
	if resp304.StatusCode != 304 {
		t.Fatalf("If-None-Match GET /api/attachment/ = %d, want 304", resp304.StatusCode)
	}

	// Markdown GET served as text/plain + DENY
	code, hdr, gotMD := doHTTPAC2(t, "GET", baseURL+"/api/attachment/f0001/notes.md", host, origin, "same-origin", "", "", nil)
	if code != 200 || !strings.HasPrefix(hdr.Get("Content-Type"), "text/plain") || hdr.Get("X-Frame-Options") != "DENY" || !bytes.Equal(gotMD, mdBytes) {
		t.Fatalf("GET markdown = %d ct=%q xfo=%q", code, hdr.Get("Content-Type"), hdr.Get("X-Frame-Options"))
	}

	// HTML mockup GET served under strict script-disabled sandbox CSP + SAMEORIGIN (Non-goal 3)
	code, hdr, gotHTML := doHTTPAC2(t, "GET", baseURL+"/api/attachment/f0002/preview.html", host, origin, "same-origin", "", "", nil)
	if code != 200 || !strings.HasPrefix(hdr.Get("Content-Type"), "text/html") || !bytes.Equal(gotHTML, htmlBytes) {
		t.Fatalf("GET html = %d ct=%q", code, hdr.Get("Content-Type"))
	}
	csp := hdr.Get("Content-Security-Policy")
	for _, must := range []string{"sandbox", "default-src 'none'", "script-src 'none'", "connect-src 'none'", "form-action 'none'", "frame-ancestors 'self'"} {
		if !strings.Contains(csp, must) {
			t.Fatalf("HTML attachment CSP missing %q: %q", must, csp)
		}
	}
	if strings.Contains(csp, "allow-scripts") || strings.Contains(csp, "allow-same-origin") {
		t.Fatalf("HTML attachment CSP must never allow scripts or same-origin: %q", csp)
	}
	if hdr.Get("X-Frame-Options") != "SAMEORIGIN" || hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("HTML attachment framing/nosniff headers wrong: %v", hdr)
	}

	// Symlink file AND hard-linked file (nlink > 1) inside attachments/ are refused
	symPath := filepath.Join(repoDir, ".trackers/z-nile/issues/f0002/attachments/sym.png")
	if err := os.Symlink(filepath.Join(repoDir, ".trackers/z-nile/issues/f0002/f0002.md"), symPath); err == nil {
		symCode, _, symBody := doHTTPAC2(t, "GET", baseURL+"/api/attachment/f0002/sym.png", host, origin, "same-origin", "", "", nil)
		_ = os.Remove(symPath)
		if symCode == 200 || strings.Contains(string(symBody), "Ready ticket with pictures") {
			t.Fatalf("symlink attachment must be refused, got code=%d body=%q", symCode, string(symBody))
		}
	}
	hlSrc := filepath.Join(samples, "hl-target.png")
	writeFileAC2(t, hlSrc, pngBytes, 0o644)
	hlPath := filepath.Join(repoDir, ".trackers/z-nile/issues/f0002/attachments/hardlink.png")
	if err := os.Link(hlSrc, hlPath); err == nil {
		hlCode, _, _ := doHTTPAC2(t, "GET", baseURL+"/api/attachment/f0002/hardlink.png", host, origin, "same-origin", "", "", nil)
		_ = os.Remove(hlPath)
		if hlCode == 200 {
			t.Fatalf("hard-linked attachment (nlink > 1) must be refused, got 200")
		}
	}

	// --- Block D: CLI approval walk (`--queue` brief.md + Non-goal 1 hash invariance) and lifecycle moves (`ready` -> `active`, `stop` -> backlog) ---
	qOut, qErr, qCode := runCmdAC2(t, repoDir, env, nil, znBin, "approve", "--queue")
	if qCode != 0 {
		t.Fatalf("zn approve --queue failed (%d):\nstdout:\n%s\nstderr:\n%s", qCode, qOut, qErr)
	}
	hashAfterAttach := queueHashOf("f0002")
	if hashAfterAttach != hashBeforeAttach {
		t.Fatalf("Non-goal 1 violated: attaching files changed f0002 contract hash from %s to %s", hashBeforeAttach, hashAfterAttach)
	}
	briefMatches, _ := filepath.Glob(filepath.Join(repoDir, ".cache", "approve", "*", "brief.md"))
	if len(briefMatches) == 0 {
		t.Fatalf("expected brief.md from approve --queue")
	}
	briefRaw, _ := os.ReadFile(briefMatches[len(briefMatches)-1])
	if !strings.Contains(string(briefRaw), ".trackers/z-nile/issues/f0002/attachments/board-sketch.png") {
		t.Fatalf("CLI approval walk brief.md must list f0002's attached files beside idea:\n%s", string(briefRaw))
	}

	// Ready f0002 -> moves attachments byte-for-byte into active/ AND names them in prompt.md
	rdOut, rdErr, rdCode := runCmdAC2(t, repoDir, env, nil, znBin, "ready", "f0002")
	if rdCode != 0 {
		t.Fatalf("zn ready f0002 failed (%d):\nstdout:\n%s\nstderr:\n%s", rdCode, rdOut, rdErr)
	}
	activePNG, err := os.ReadFile(filepath.Join(repoDir, ".trackers/z-nile/issues/active/f0002/attachments/board-sketch.png"))
	if err != nil || !bytes.Equal(activePNG, pngBytes) {
		t.Fatalf("ready must move attachment byte-for-byte into active/: err=%v", err)
	}
	promptMatches, _ := filepath.Glob(filepath.Join(repoDir, ".trackers/z-nile/rafts/active/R*/prompt.md"))
	if len(promptMatches) != 1 {
		t.Fatalf("expected 1 readied prompt.md, got %v", promptMatches)
	}
	promptRaw, _ := os.ReadFile(promptMatches[0])
	if !strings.Contains(string(promptRaw), ".trackers/z-nile/issues/active/f0002/attachments/board-sketch.png") ||
		!strings.Contains(string(promptRaw), ".trackers/z-nile/issues/active/f0002/attachments/preview.html") {
		t.Fatalf("build brief (prompt.md) must name every attached file belonging to f0002:\n%s", string(promptRaw))
	}

	// Active issue f0002 is refused by both CLI `--attach` and HTTP `POST /api/ideas/attach` (409), while GET /api/attachment/ still serves it
	actWT := filepath.Join(repoDir, ".worktree", "capture-active-refusal")
	mustGitAC2(t, repoDir, env, "worktree", "add", "-q", "-b", "capture-active-refusal", actWT, "origin/main")
	if _, actErr, actCode := runCmdAC2(t, actWT, env, nil, znBin, "idea", "f0002", "--attach", filepath.Join(samples, "anim.gif")); actCode == 0 || !strings.Contains(actErr, "active") {
		t.Fatalf("CLI --attach on active issue f0002 must fail naming active, got code=%d stderr=%q", actCode, actErr)
	}
	actJSON, _ := json.Marshal(map[string]any{"id": "f0002", "name": "anim.gif", "dataBase64": base64.StdEncoding.EncodeToString(gifBytes)})
	if code, _, _ := doHTTPAC2(t, "POST", baseURL+"/api/ideas/attach", host, origin, "same-origin", token, "application/json", actJSON); code != 409 {
		t.Fatalf("POST /api/ideas/attach on active issue f0002 = %d, want 409", code)
	}
	if code, _, got := doHTTPAC2(t, "GET", baseURL+"/api/attachment/f0002/board-sketch.png", host, origin, "same-origin", "", "", nil); code != 200 || !bytes.Equal(got, pngBytes) {
		t.Fatalf("GET active attachment = %d len=%d", code, len(got))
	}

	// Stop raft -> moves attachments byte-for-byte back to backlog
	raftID := filepath.Base(filepath.Dir(promptMatches[0]))
	sOut, sErr, sCode := runCmdAC2(t, repoDir, env, nil, znBin, "stop", raftID)
	if sCode != 0 {
		t.Fatalf("zn stop %s failed (%d):\nstdout:\n%s\nstderr:\n%s", raftID, sCode, sOut, sErr)
	}
	backPNG, err := os.ReadFile(filepath.Join(repoDir, ".trackers/z-nile/issues/f0002/attachments/board-sketch.png"))
	if err != nil || !bytes.Equal(backPNG, pngBytes) {
		t.Fatalf("stop must move attachment byte-for-byte back to backlog: err=%v", err)
	}
}
