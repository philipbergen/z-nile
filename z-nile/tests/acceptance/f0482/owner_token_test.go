package f0482_acceptance_test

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
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

var hex64Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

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

func cleanEnvAC2(extra ...string) []string {
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_APPROVE_SESSION": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true, "ZN_WORKER": true, "ZN_PUBLISH_BROKER": true,
		"ZN_PUBLISH_TOKEN": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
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

func sendSocketReq(t *testing.T, sockPath string, req map[string]any) map[string]any {
	t.Helper()
	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal req: %v", err)
	}
	if _, err := conn.Write(append(raw, '\n')); err != nil {
		t.Fatalf("write req: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read reply: %v", err)
	}
	var rep map[string]any
	if err := json.Unmarshal(line, &rep); err != nil {
		t.Fatalf("unmarshal reply %q: %v", string(line), err)
	}
	return rep
}

func startDaemonAC2(t *testing.T, znliveBin, stateDir, sockDir, repoDir string) (string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, znliveBin, "serve", "--dir", stateDir, "--sock-dir", sockDir, "--repo-root", repoDir)
	cmd.Env = cleanEnvAC2("ZN_LIVE=", "ZN_LIVE_ROOT="+repoDir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start znlive serve: %v", err)
	}
	stop := func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			cancel()
			<-done
		}
		cancel()
	}
	t.Cleanup(stop)
	// Readiness: the daemon writes the socket pointer only once its listener is up, so read it and dial the path it names.
	ptrPath := filepath.Join(stateDir, "socket")
	for i := 0; i < 300; i++ {
		if raw, rerr := os.ReadFile(ptrPath); rerr == nil {
			if p := strings.TrimSpace(string(raw)); p != "" {
				if c, derr := net.DialTimeout("unix", p, 100*time.Millisecond); derr == nil {
					_ = c.Close()
					return p, stop
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("daemon socket not ready: no dialable path named by %s; stderr:\n%s", ptrPath, stderr.String())
	return "", stop
}

func TestAC2_OwnerToken(t *testing.T) {
	goRoot := goRootAC2(t)

	// 1. Run Go unit tests covering web route review, actions, livecmd owner flow, and cmd/zn work --ui / live launcher
	for _, goArgs := range [][]string{
		{"test", "-count=1", "./internal/web", "./internal/livecmd"},
		{"test", "-count=1", "-run", "^(TestWorkUI|TestLiveLauncher|TestNativeGoCommands)", "./cmd/zn"},
	} {
		testCmd := exec.Command("go", goArgs...)
		testCmd.Dir = goRoot
		var outBuf, errBuf bytes.Buffer
		testCmd.Stdout = &outBuf
		testCmd.Stderr = &errBuf
		if err := testCmd.Run(); err != nil {
			t.Fatalf("go %s failed (%v):\n%s\n%s", strings.Join(goArgs, " "), err, outBuf.String(), errBuf.String())
		}
	}

	// 2. Build fresh zn and znlive binaries into t.TempDir()
	tmp := t.TempDir()
	if realTmp, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = realTmp
	}
	binDir := filepath.Join(tmp, "b")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	znBin := buildBinAC2(t, goRoot, binDir, "zn", "./cmd/zn")
	znliveBin := buildBinAC2(t, goRoot, binDir, "znlive", "./cmd/znlive")

	// Prepare fixture repo with canonical app page and non-canonical alt page
	repoDir := filepath.Join(tmp, "r")
	appDir := filepath.Join(repoDir, "z-nile", "app")
	altDir := filepath.Join(tmp, "alt", "z-nile", "app")
	for _, d := range []string{appDir, altDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "index.html"), []byte("<!doctype html><title>z-nile app</title>"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "live.js"), []byte("// live"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	canonPage := filepath.Join(appDir, "index.html")
	altPage := filepath.Join(altDir, "index.html")

	// 3. CLI --owner refuses non-TTY stdin/stdout with exit 2 and prints no #t=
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
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	nonTTY := exec.Command(znliveBin, "app", "--owner", "--dir", stateDir, "--sock-dir", sockDir, "--repo-root", repoDir)
	nonTTY.Env = cleanEnvAC2("ZN_LIVE=", "ZN_LIVE_ROOT="+repoDir)
	var ntOut, ntErr bytes.Buffer
	nonTTY.Stdout = &ntOut
	nonTTY.Stderr = &ntErr
	err = nonTTY.Run()
	if err == nil {
		t.Fatalf("expected non-TTY app --owner to exit 2, got 0 (stdout=%q)", ntOut.String())
	}
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 {
		t.Fatalf("expected non-TTY app --owner exit 2, got %v (stderr=%q)", err, ntErr.String())
	}
	if strings.Contains(ntOut.String(), "#t=") || !strings.Contains(strings.ToLower(ntErr.String()), "terminal") {
		t.Fatalf("non-TTY refusal wrong: stdout=%q stderr=%q", ntOut.String(), ntErr.String())
	}

	// 4. Start real znlive serve daemon and test socket token lifecycle + live HTTP POST guards
	sockPath, stopDaemon := startDaemonAC2(t, znliveBin, stateDir, sockDir, repoDir)

	// 4a. Non-canonical --page with owner:true is refused with page error and mints no token
	badPageRep := sendSocketReq(t, sockPath, map[string]any{
		"op": "app", "proto": 1, "dir": stateDir, "page": altPage, "owner": true, "explicit_page": true,
	})
	if ok, _ := badPageRep["ok"].(bool); ok {
		t.Fatalf("expected owner:true with non-canonical page to be refused, got %v", badPageRep)
	}
	if ref, _ := badPageRep["refused"].(string); ref != "page" {
		t.Fatalf("expected refused=page for non-canonical owner page, got %v", badPageRep)
	}

	// 4b. Canonical owner request mints 64-hex token and returns http://127.0.0.1:PORT/#t=<tok>
	rep1 := sendSocketReq(t, sockPath, map[string]any{
		"op": "app", "proto": 1, "dir": stateDir, "page": canonPage, "owner": true, "explicit_page": false,
	})
	if ok, _ := rep1["ok"].(bool); !ok {
		t.Fatalf("canonical owner app failed: %v", rep1)
	}
	addr, _ := rep1["addr"].(string)
	tok1, _ := rep1["token"].(string)
	url1, _ := rep1["url"].(string)
	if !hex64Re.MatchString(tok1) || url1 != "http://"+addr+"/#t="+tok1 {
		t.Fatalf("unexpected token/url reply: addr=%q tok=%q url=%q", addr, tok1, url1)
	}

	// Verify token is never persisted in http or http.last
	for _, f := range []string{"http", "http.last"} {
		if b, rerr := os.ReadFile(filepath.Join(stateDir, f)); rerr == nil && strings.Contains(string(b), tok1) {
			t.Fatalf("owner token leaked into %s", f)
		}
	}

	// 4c. Plain app request on canonical page does NOT return or rotate the token
	plainRep := sendSocketReq(t, sockPath, map[string]any{
		"op": "app", "proto": 1, "dir": stateDir, "page": canonPage, "owner": false, "explicit_page": false,
	})
	if ok, _ := plainRep["ok"].(bool); !ok {
		t.Fatalf("plain app failed: %v", plainRep)
	}
	if pUrl, _ := plainRep["url"].(string); strings.Contains(pUrl, "#t=") {
		t.Fatalf("plain app must never return #t=, got %q", pUrl)
	}
	if _, hasTok := plainRep["token"]; hasTok {
		t.Fatalf("plain app must never return token field: %v", plainRep)
	}

	// 4d. HTTP POST security guards on all 4 audited routes
	client := &http.Client{Timeout: 5 * time.Second}
	postRoutes := []string{"/api/approve", "/api/answer", "/api/rework", "/api/ideas"}
	for _, route := range postRoutes {
		// Non-POST methods -> 405
		for _, method := range []string{"GET", "PUT", "PATCH", "DELETE"} {
			req, _ := http.NewRequest(method, "http://"+addr+route, nil)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("%s %s: %v", method, route, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 405", method, route, resp.StatusCode)
			}
		}

		// Bad Host -> 403
		{
			req, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{}`))
			req.Host = "evil.example:80"
			req.Header.Set("Origin", "http://"+addr)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Header.Set("X-Zn-Token", tok1)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("bad host POST %s: %v", route, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("bad host POST %s = %d, want 403", route, resp.StatusCode)
			}
		}

		// Missing or cross-origin Origin -> 403
		for _, orig := range []string{"", "http://evil.example"} {
			req, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{}`))
			if orig != "" {
				req.Header.Set("Origin", orig)
			}
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Header.Set("X-Zn-Token", tok1)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("origin=%q POST %s: %v", orig, route, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("origin=%q POST %s = %d, want 403", orig, route, resp.StatusCode)
			}
		}

		// Missing or cross-site Sec-Fetch-Site -> 403
		for _, sfs := range []string{"", "cross-site"} {
			req, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{}`))
			req.Header.Set("Origin", "http://"+addr)
			if sfs != "" {
				req.Header.Set("Sec-Fetch-Site", sfs)
			}
			req.Header.Set("X-Zn-Token", tok1)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("sfs=%q POST %s: %v", sfs, route, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("sfs=%q POST %s = %d, want 403", sfs, route, resp.StatusCode)
			}
		}

		// Missing or wrong X-Zn-Token -> 401 naming ./zn app --owner, Cache-Control: no-store, no Access-Control-*
		for _, badTok := range []string{"", strings.Repeat("0", 64)} {
			req, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{}`))
			req.Header.Set("Origin", "http://"+addr)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			if badTok != "" {
				req.Header.Set("X-Zn-Token", badTok)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("bad token POST %s: %v", route, err)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("bad token POST %s = %d, want 401 (body=%s)", route, resp.StatusCode, string(body))
			}
			if !strings.Contains(string(body), "./zn app --owner") {
				t.Fatalf("401 body for %s must name ./zn app --owner, got %s", route, string(body))
			}
			if resp.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("POST %s Cache-Control = %q, want no-store", route, resp.Header.Get("Cache-Control"))
			}
			for hk := range resp.Header {
				if strings.HasPrefix(strings.ToLower(hk), "access-control-") {
					t.Fatalf("POST %s must not emit %s header", route, hk)
				}
			}
		}

		// Valid token + unknown JSON field -> 400
		{
			req, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(`{"unknown_field":1}`))
			req.Header.Set("Origin", "http://"+addr)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Header.Set("X-Zn-Token", tok1)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("unknown field POST %s: %v", route, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("unknown field POST %s = %d, want 400", route, resp.StatusCode)
			}
		}

		// Valid token + >64 KiB body -> 413
		{
			big := `{"desc":"` + strings.Repeat("x", 70*1024) + `"}`
			req, _ := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(big))
			req.Header.Set("Origin", "http://"+addr)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Header.Set("X-Zn-Token", tok1)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("oversize POST %s: %v", route, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusRequestEntityTooLarge {
				t.Fatalf("oversize POST %s = %d, want 413", route, resp.StatusCode)
			}
		}
	}

	// 4e. Issuing a second token immediately supersedes tok1 (tok1 -> 401, tok2 -> 400 on bad payload)
	rep2 := sendSocketReq(t, sockPath, map[string]any{
		"op": "app", "proto": 1, "dir": stateDir, "page": canonPage, "owner": true, "explicit_page": false,
	})
	tok2, _ := rep2["token"].(string)
	if !hex64Re.MatchString(tok2) || tok2 == tok1 {
		t.Fatalf("expected distinct second token, got tok1=%q tok2=%q", tok1, tok2)
	}
	{
		req, _ := http.NewRequest("POST", "http://"+addr+"/api/approve", strings.NewReader(`{}`))
		req.Header.Set("Origin", "http://"+addr)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("X-Zn-Token", tok1)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("superseded tok1 returned %d, want 401", resp.StatusCode)
		}
	}

	// 4f. Swapping to a non-canonical page via plain app clears tok2 (-> 401)
	swapRep := sendSocketReq(t, sockPath, map[string]any{
		"op": "app", "proto": 1, "dir": stateDir, "page": altPage, "owner": false, "explicit_page": true,
	})
	if ok, _ := swapRep["ok"].(bool); !ok {
		t.Fatalf("plain non-canonical swap failed: %v", swapRep)
	}
	{
		req, _ := http.NewRequest("POST", "http://"+addr+"/api/approve", strings.NewReader(`{}`))
		req.Header.Set("Origin", "http://"+addr)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("X-Zn-Token", tok2)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("tok2 after non-canonical swap returned %d, want 401", resp.StatusCode)
		}
	}
	stopDaemon()

	// 5. PreToolUse hook (./zn guard-bash) refuses owner commands and allows plain app
	runGuard := func(command string) (int, string, string) {
		payload := fmt.Sprintf(`{"tool_name":"Bash","tool_input":{"command":%q}}`, command)
		c := exec.Command(znBin, "guard-bash")
		c.Stdin = strings.NewReader(payload)
		c.Env = cleanEnvAC2()
		var so, se bytes.Buffer
		c.Stdout = &so
		c.Stderr = &se
		err := c.Run()
		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				t.Fatalf("guard-bash %q error: %v", command, err)
			}
		}
		return code, so.String(), se.String()
	}
	mustDeny := []string{
		"./zn app --owner",
		"zn app --owner --open",
		"zn app -owner",
		"zn app --owner=true",
		"zn live app --owner",
		"znlive app --owner",
		"script -q /dev/null ./zn app --owner",
		"./zn run --time 10 -- ./zn app --owner",
		"./zn approve --owner-apply c0001 --hash " + strings.Repeat("a", 64),
		"./zn approve --owner-answer f0010 --hash " + strings.Repeat("a", 64),
		"./zn rework c0001 --stage design --note-stdin --hash " + strings.Repeat("a", 64) + " --owner-apply",
		"./zn new issue f test-idea --owner-idea --desc-stdin",
	}
	for _, cmdStr := range mustDeny {
		code, _, stderr := runGuard(cmdStr)
		if code != 2 || !strings.Contains(stderr, "(approve)") || !strings.Contains(stderr, "only the person records an approval") {
			t.Fatalf("guard-bash should refuse %q with exit 2 (approve), got code=%d stderr=%q", cmdStr, code, stderr)
		}
	}
	mustAllow := []string{
		"./zn app",
		"./zn app --open",
		"zn live app",
		"znlive app",
		"./zn app --owner=false",
	}
	for _, cmdStr := range mustAllow {
		code, _, stderr := runGuard(cmdStr)
		if code != 0 {
			t.Fatalf("guard-bash should allow %q, got code=%d stderr=%q", cmdStr, code, stderr)
		}
	}
}
