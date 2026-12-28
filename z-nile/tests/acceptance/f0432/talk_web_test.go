package f0432_acceptance_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

var hex64WebRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func goRootWeb(t *testing.T) string {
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

func buildBinWeb(t *testing.T, goRoot, outDir, name, pkg string) string {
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

func cleanEnvWeb(extra ...string) []string {
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_APPROVE_SESSION": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true, "ZN_WORKER": true, "ZN_PUBLISH_BROKER": true,
		"ZN_PUBLISH_TOKEN": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "GIT_CEILING_DIRECTORIES": true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra))
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, extra...)
}

func sendSockWeb(t *testing.T, sockPath string, req map[string]any) map[string]any {
	t.Helper()
	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(append(raw, '\n')); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var rep map[string]any
	if err := json.Unmarshal(line, &rep); err != nil {
		t.Fatalf("unmarshal %q: %v", string(line), err)
	}
	return rep
}

func runGitWeb(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = cleanEnvWeb(
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
}

func writeFileWeb(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAC3_TalkWebAndBoardRoutes(t *testing.T) {
	goRoot := goRootWeb(t)

	// 1. internal/web/talk.go exists and internal/web has zero os/exec or znile/internal/cmd/ imports
	webDir := filepath.Join(goRoot, "internal", "web")
	if _, err := os.Stat(filepath.Join(webDir, "talk.go")); err != nil {
		t.Fatalf("missing required z-nile/go/internal/web/talk.go: %v", err)
	}
	err := filepath.WalkDir(webDir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return werr
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		s := string(b)
		if strings.Contains(s, `"os/exec"`) {
			t.Errorf("%s must not import os/exec", p)
		}
		if strings.Contains(s, `"znile/internal/cmd/`) {
			t.Errorf("%s must not import znile/internal/cmd/*", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// 2. Unit tests for internal/web (including TestRoutesAreTheReviewedSet + rate limiter) and internal/livecmd pass
	for _, pkg := range []string{"./internal/web", "./internal/livecmd"} {
		cmd := exec.Command("go", "test", "-count=1", pkg)
		cmd.Dir = goRoot
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go test %s failed (%v):\n%s", pkg, err, string(out))
		}
	}

	// 3. Build fresh zn & znlive and run live HTTP integration tests
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	znBin := buildBinWeb(t, goRoot, binDir, "zn", "./cmd/zn")
	znliveBin := buildBinWeb(t, goRoot, binDir, "znlive", "./cmd/znlive")

	// Stub opener + stub claude prepended to PATH
	stubDir := filepath.Join(tmp, "stubs")
	if err := os.MkdirAll(stubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	openLog := filepath.Join(tmp, "open.log")
	stubScript := "#!/bin/sh\nfor a in \"$@\"; do printf 'ARG=%s\\n' \"$a\" >> '" + openLog + "'; done\nprintf 'END\\n' >> '" + openLog + "'\n"
	for _, nm := range []string{"open", "x-terminal-emulator", "claude"} {
		if err := os.WriteFile(filepath.Join(stubDir, nm), []byte(stubScript), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Minimal repo with canonical app page, tracker ticket f0010, and .models.toml
	repoDir := filepath.Join(tmp, "repo")
	stateDir := filepath.Join(tmp, "state")
	sockDir := filepath.Join(tmp, "sock")
	for _, d := range []string{repoDir, stateDir, sockDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	runGitWeb(t, repoDir, "init", "-q", "-b", "main")
	writeFileWeb(t, filepath.Join(repoDir, "z-nile", "app", "index.html"), "<!doctype html><title>z-nile app</title>")
	writeFileWeb(t, filepath.Join(repoDir, "z-nile", "app", "live.js"), "// live")
	writeFileWeb(t, filepath.Join(repoDir, ".gitignore"), ".cache/\n.worktree/\n")
	writeFileWeb(t, filepath.Join(repoDir, ".trackers", "next"), "issue 50 a-b-c\nraft 50 a-b-c\n")
	writeFileWeb(t, filepath.Join(repoDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileWeb(t, filepath.Join(repoDir, ".trackers", "z-nile", "tributaries.toml"), "[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha\"\n")
	writeFileWeb(t, filepath.Join(repoDir, ".models.toml"), `[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 300
[clis.claude]
heavy = { model = "claude-opus-5-5", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "heavy"
[activities.idea-challenge]
max_tokens = 500000
all = "heavy"
[activities.design]
max_tokens = 3000000
all = "heavy"
[activities.design-review]
max_tokens = 3000000
all = "heavy"
[activities.raft]
max_tokens = 3000000
all = "heavy"
[activities.raft-review]
max_tokens = 3000000
all = "heavy"
[activities.code]
max_tokens = 12000000
all = "heavy"
[activities.final-review]
max_tokens = 3000000
all = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`)
	writeFileWeb(t, filepath.Join(repoDir, ".trackers", "z-nile", "issues", "f0010", "f0010.md"),
		"---\nid: f0010\ntype: feature\ntitle: Talk web test\nslug: talk-web-test\nraft: \ndepends_on: []\ntributary: alpha\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-12-01\nidea: challenged\nstatus: prepared-a-b-c\n---\n\n# f0010\n\n## Problem\n- Test\n")
	runGitWeb(t, repoDir, "add", "-A")
	runGitWeb(t, repoDir, "commit", "-q", "-m", "seed")

	// Start znlive serve daemon
	ctx, cancel := context.WithCancel(context.Background())
	srvCmd := exec.CommandContext(ctx, znliveBin, "serve", "--dir", stateDir, "--sock-dir", sockDir, "--repo-root", repoDir)
	srvCmd.Env = cleanEnvWeb("ZN_LIVE=", "ZN_LIVE_ROOT="+repoDir, "ZN_GO_BIN="+znBin)
	var srvErr bytes.Buffer
	srvCmd.Stderr = &srvErr
	if err := srvCmd.Start(); err != nil {
		cancel()
		t.Fatalf("start znlive serve: %v", err)
	}
	defer func() {
		_ = srvCmd.Process.Signal(syscall.SIGTERM)
		done := make(chan error, 1)
		go func() { done <- srvCmd.Wait() }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			cancel()
			<-done
		}
		cancel()
	}()

	ptrPath := filepath.Join(stateDir, "socket")
	sockPath := ""
	deadline := time.Now().Add(5 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		if raw, err := os.ReadFile(ptrPath); err == nil {
			if cand := strings.TrimSpace(string(raw)); cand != "" {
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
		t.Fatalf("daemon did not become ready; stderr:\n%s", srvErr.String())
	}

	// Non-TTY `znlive app --owner --board` refused with exit 2
	ntCmd := exec.Command(znliveBin, "app", "--owner", "--board", "--dir", stateDir, "--sock-dir", sockDir)
	ntCmd.Env = cleanEnvWeb("ZN_LIVE=", "ZN_LIVE_ROOT="+repoDir)
	if out, err := ntCmd.CombinedOutput(); err == nil {
		t.Fatalf("non-TTY app --owner --board must fail, got 0: %s", string(out))
	}

	// Mint owner token via socket with owner_path containing stubDir + owner_env containing ZN_GO_BIN
	canonPage := filepath.Join(repoDir, "z-nile", "app", "index.html")
	stubPath := stubDir + string(os.PathListSeparator) + os.Getenv("PATH")
	realStateDir := stateDir
	if r, err := filepath.EvalSymlinks(stateDir); err == nil {
		realStateDir = r
	}
	rep := sendSockWeb(t, sockPath, map[string]any{
		"op": "app", "proto": 1, "dir": realStateDir, "page": canonPage,
		"owner": true, "explicit_page": false,
		"owner_path": stubPath,
		"owner_env":  []string{"ZN_GO_BIN=" + znBin},
	})
	if ok, _ := rep["ok"].(bool); !ok {
		t.Fatalf("owner app socket req failed: %v", rep)
	}
	addr, _ := rep["addr"].(string)
	tok, _ := rep["token"].(string)
	if !hex64WebRe.MatchString(tok) {
		t.Fatalf("invalid token %q", tok)
	}

	client := &http.Client{Timeout: 5 * time.Second}

	// GET /board when .cache/board.html is absent -> 404 naming ./zn board and leaking no host path
	{
		resp, err := client.Get("http://" + addr + "/board")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), "./zn board") || strings.Contains(string(body), repoDir) {
			t.Fatalf("absent GET /board = %d %q, want 404 naming ./zn board with no path", resp.StatusCode, string(body))
		}
	}

	// Write <repoDir>/.cache/board.html -> GET /board returns 200 with Cache-Control: no-store
	boardPath := filepath.Join(repoDir, ".cache", "board.html")
	writeFileWeb(t, boardPath, "<!doctype html><title>local board ok</title>")
	{
		resp, err := client.Get("http://" + addr + "/board")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "local board ok") || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("GET /board = %d cc=%q body=%q", resp.StatusCode, resp.Header.Get("Cache-Control"), string(body))
		}
	}

	// POST /api/talk security guards: 405, 403 (host/origin/sfs), 401 (bad token), 413 (>64KiB), 400 (unknown field/bad addr/bad note)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		req, _ := http.NewRequest(method, "http://"+addr+"/api/talk", nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s /api/talk = %d, want 405", method, resp.StatusCode)
		}
	}
	doTalkPost := func(host, origin, sfs, token, body string) (*http.Response, string) {
		req, _ := http.NewRequest("POST", "http://"+addr+"/api/talk", strings.NewReader(body))
		if host != "" {
			req.Host = host
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if sfs != "" {
			req.Header.Set("Sec-Fetch-Site", sfs)
		}
		if token != "" {
			req.Header.Set("X-Zn-Token", token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST /api/talk error: %v", err)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp, string(b)
	}

	if resp, _ := doTalkPost("evil.example:80", "http://"+addr, "same-origin", tok, `{"address":"f0010"}`); resp.StatusCode != 403 {
		t.Errorf("bad host = %d, want 403", resp.StatusCode)
	}
	if resp, _ := doTalkPost("", "", "same-origin", tok, `{"address":"f0010"}`); resp.StatusCode != 403 {
		t.Errorf("missing origin = %d, want 403", resp.StatusCode)
	}
	if resp, _ := doTalkPost("", "http://"+addr, "cross-site", tok, `{"address":"f0010"}`); resp.StatusCode != 403 {
		t.Errorf("cross-site sfs = %d, want 403", resp.StatusCode)
	}
	if resp, body := doTalkPost("", "http://"+addr, "same-origin", strings.Repeat("0", 64), `{"address":"f0010"}`); resp.StatusCode != 401 || !strings.Contains(body, "./zn app --owner") {
		t.Errorf("bad token = %d %q, want 401 naming ./zn app --owner", resp.StatusCode, body)
	} else {
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", resp.Header.Get("Cache-Control"))
		}
		for hk := range resp.Header {
			if strings.HasPrefix(strings.ToLower(hk), "access-control-") {
				t.Errorf("unexpected CORS header %s", hk)
			}
		}
	}
	if resp, _ := doTalkPost("", "http://"+addr, "same-origin", tok, `{"address":"f0010","extra":1}`); resp.StatusCode != 400 {
		t.Errorf("unknown field = %d, want 400", resp.StatusCode)
	}
	if resp, _ := doTalkPost("", "http://"+addr, "same-origin", tok, `{"address":"../bad"}`); resp.StatusCode != 400 {
		t.Errorf("bad address = %d, want 400", resp.StatusCode)
	}
	if resp, _ := doTalkPost("", "http://"+addr, "same-origin", tok, `{"address":"f0010","note":"line1\nline2"}`); resp.StatusCode != 400 {
		t.Errorf("multiline note = %d, want 400", resp.StatusCode)
	}
	if resp, _ := doTalkPost("", "http://"+addr, "same-origin", tok, `{"address":"f0010","note":"`+strings.Repeat("x", 70*1024)+`"}`); resp.StatusCode != 413 {
		t.Errorf("oversize body = %d, want 413", resp.StatusCode)
	}

	// Valid POST /api/talk succeeds (200) and invokes stub opener
	resp, body := doTalkPost("", "http://"+addr, "same-origin", tok, `{"address":"f0010","note":"Why does f0010 wait?"}`)
	if resp.StatusCode != 200 {
		t.Fatalf("valid POST /api/talk = %d body=%q, want 200", resp.StatusCode, body)
	}
	var okResp map[string]any
	if err := json.Unmarshal([]byte(body), &okResp); err != nil || okResp["ok"] != true || okResp["command"] != "zn talk f0010" {
		t.Fatalf("unexpected 200 JSON: %q", body)
	}
	if _, err := os.Stat(openLog); err != nil {
		t.Fatalf("expected stub opener log after POST /api/talk: %v", err)
	}

	// Immediate second POST /api/talk within 5 s is rate-limited (429 with Retry-After)
	resp2, body2 := doTalkPost("", "http://"+addr, "same-origin", tok, `{"address":"f0010"}`)
	if resp2.StatusCode != http.StatusTooManyRequests || resp2.Header.Get("Retry-After") == "" {
		t.Fatalf("second rapid POST /api/talk = %d Retry-After=%q body=%q, want 429 with Retry-After", resp2.StatusCode, resp2.Header.Get("Retry-After"), body2)
	}
}
