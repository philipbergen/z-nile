package f0874_acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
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

func repoRootAC2(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("cannot locate repo root from %s", wd)
		}
		dir = parent
	}
}

func runCmdAC2(t *testing.T, dir string, env []string, bin string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	err := cmd.Run()
	if err == nil {
		return so.String(), se.String(), 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return so.String(), se.String(), ee.ExitCode()
	}
	t.Fatalf("run %s %v: %v", bin, args, err)
	return "", "", -1
}

func writeFileAC2(t *testing.T, p, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func gitBinAC2(cleanPath string) string {
	if p := os.Getenv("ZN_REAL_GIT"); p != "" {
		return p
	}
	for _, d := range filepath.SplitList(cleanPath) {
		cand := filepath.Join(d, "git")
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func mustGitAC2(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	bin := "git"
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			bin = gitBinAC2(strings.TrimPrefix(kv, "PATH="))
			break
		}
	}
	so, se, code := runCmdAC2(t, dir, env, bin, args...)
	if code != 0 {
		t.Fatalf("git %v failed (%d):\n%s\n%s", args, code, so, se)
	}
	return strings.TrimSpace(so)
}

func dialReqAC2(t *testing.T, sock string, req map[string]any) map[string]any {
	t.Helper()
	conn, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", sock, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		t.Fatalf("encode socket req: %v", err)
	}
	var out map[string]any
	if err := json.NewDecoder(conn).Decode(&out); err != nil {
		t.Fatalf("decode socket resp: %v", err)
	}
	return out
}

func httpReqAC2(t *testing.T, method, url, origin, fetchSite, token, body string) (int, http.Header, string) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if fetchSite != "" {
		req.Header.Set("Sec-Fetch-Site", fetchSite)
	}
	if token != "" {
		req.Header.Set("X-Zn-Token", token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("http %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

func postJSONAC2(t *testing.T, addr, p, tok string, payload any) (int, http.Header, map[string]any, string) {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	code, hdrs, raw := httpReqAC2(t, http.MethodPost, "http://"+addr+p, "http://"+addr, "same-origin", tok, string(b))
	var parsed map[string]any
	_ = json.Unmarshal([]byte(raw), &parsed)
	return code, hdrs, parsed, raw
}

func TestAC2_PDIOwnerRoutesAndLifecycle(t *testing.T) {
	root := repoRootAC2(t)
	goDir := filepath.Join(root, "z-nile", "go")

	binDir := t.TempDir()
	znBin := filepath.Join(binDir, "zn")
	znliveBin := filepath.Join(binDir, "znlive")
	for _, pair := range [][2]string{{znBin, "./cmd/zn"}, {znliveBin, "./cmd/znlive"}} {
		if so, se, code := runCmdAC2(t, goDir, os.Environ(), "go", "build", "-o", pair[0], pair[1]); code != 0 {
			t.Fatalf("go build %s failed (%d):\n%s\n%s", pair[1], code, so, se)
		}
	}

	tmpBase := filepath.Join(root, ".cache", "fx")
	if err := os.MkdirAll(tmpBase, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", tmpBase, err)
	}
	tmp, err := os.MkdirTemp(tmpBase, "f0874-ac2-*")
	if err != nil {
		t.Fatalf("mkdtemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	tmp, _ = filepath.EvalSymlinks(tmp)

	sockDir, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatalf("mkdtemp sock: %v", err)
	}
	sockDir, _ = filepath.EvalSymlinks(sockDir)
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	bareDir := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	stateDir := filepath.Join(tmp, "state")
	homeDir := filepath.Join(tmp, "home")
	for _, d := range []string{bareDir, mainDir, stateDir, homeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	cleanDirs := make([]string, 0)
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if d == "" || strings.HasSuffix(filepath.ToSlash(d), "/z-nile/bin") || filepath.ToSlash(d) == "z-nile/bin" {
			continue
		}
		cleanDirs = append(cleanDirs, d)
	}
	cleanPath := strings.Join(cleanDirs, string(os.PathListSeparator))
	env := []string{
		"PATH=" + cleanPath,
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(homeDir, ".config"),
		"XDG_STATE_HOME=" + filepath.Join(homeDir, ".local", "state"),
		"XDG_CACHE_HOME=" + filepath.Join(homeDir, ".cache"),
		"GH_CONFIG_DIR=" + filepath.Join(homeDir, ".config", "gh"),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES=" + tmp,
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"PICKMAN_FENCE_SPECS=1",
		"ZN_GO_BIN=" + znBin,
		"ZN_PREBUILT_ZN=" + znBin,
	}

	mustGitAC2(t, bareDir, env, "init", "--bare", "-b", "main")
	mustGitAC2(t, mainDir, env, "init", "-b", "main")
	mustGitAC2(t, mainDir, env, "remote", "add", "origin", bareDir)
	writeFileAC2(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/tributaries.toml"), "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/next"), "issue 20 alpha-beta-gamma\nraft 1 delta-epsilon-zeta\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/app/index.html"), "<!doctype html><title>stub</title>", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/app/live.js"), "// stub", 0o644)
	for _, rel := range []string{"z-nile/templates/issue/doc.md", "z-nile/templates/issue/check.sh", "z-nile/lib/fence.sh"} {
		src, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("read template %s: %v", rel, rerr)
		}
		writeFileAC2(t, filepath.Join(mainDir, filepath.FromSlash(rel)), string(src), 0o644)
	}

	// Seed a reported PDI (P0001) ready to graduate, and an open PDI (P0002) ready to close.
	p1Doc := "---\nid: P0001\ntitle: Ready to graduate\nslug: ready-to-graduate\nproject: z-nile\nstatus: reported\ncreated: 2026-12-31\npromoted_issue:\nclose_reason:\n---\n\n# P0001: Ready to graduate\n\n## Hunch\nCheck startup.\n\n## Questions\n- none\n\n## Evidence summary\nreported — see report.md\n\n## Outcome\npending\n"
	p1Report := "# Report: P0001\n\nReady to graduate\n\n## Scope\nRead-only check.\n\n## Findings\n### Measurements\nMeasured 12ms.\n\n### Code inspection\nindex.go:10\n\n### Logs\nnone — clean.\n\n### Web research & prior art\nnone — local.\n\n## Recommendation\npromote — build this.\n"
	p2Doc := "---\nid: P0002\ntitle: Ready to close\nslug: ready-to-close\nproject: z-nile\nstatus: open\ncreated: 2026-12-31\npromoted_issue:\nclose_reason:\n---\n\n# P0002: Ready to close\n\n## Hunch\nCheck false alarm.\n\n## Questions\n- none\n\n## Evidence summary\npending\n\n## Outcome\npending\n"
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/pdis/P0001/P0001.md"), p1Doc, 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/pdis/P0001/report.md"), p1Report, 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/pdis/P0002/P0002.md"), p2Doc, 0o644)

	mustGitAC2(t, mainDir, env, "add", ".")
	mustGitAC2(t, mainDir, env, "commit", "-m", "seed pdi lifecycle fixture")
	mustGitAC2(t, mainDir, env, "push", "-u", "origin", "main")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srvCmd := exec.CommandContext(ctx, znliveBin, "serve",
		"--dir", stateDir,
		"--sock-dir", sockDir,
		"--repo-root", mainDir,
	)
	srvCmd.Dir = mainDir
	srvCmd.Env = append(env, "ZN_LIVE_BUS_SYNC=off")
	srvCmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var srvOut bytes.Buffer
	srvCmd.Stdout = &srvOut
	srvCmd.Stderr = &srvOut
	if err := srvCmd.Start(); err != nil {
		t.Fatalf("start znlive: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		if srvCmd.Process != nil {
			_ = syscall.Kill(-srvCmd.Process.Pid, syscall.SIGKILL)
		}
		_ = srvCmd.Wait()
	})

	ptrPath := filepath.Join(stateDir, "socket")
	sockPath := ""
	for i := 0; i < 300 && sockPath == ""; i++ {
		if b, err := os.ReadFile(ptrPath); err == nil {
			if p := strings.TrimSpace(string(b)); p != "" {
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
		t.Fatalf("znlive did not write socket pointer:\n%s", srvOut.String())
	}

	// Open app and mint owner token via Unix socket.
	tokRep := dialReqAC2(t, sockPath, map[string]any{
		"op":            "app",
		"proto":         1,
		"dir":           stateDir,
		"page":          filepath.Join(mainDir, "z-nile/app/index.html"),
		"owner":         true,
		"explicit_page": false,
		"owner_home":    homeDir,
		"owner_path":    cleanPath,
		"owner_env": []string{
			"ZN_GO_BIN=" + znBin,
			"ZN_PREBUILT_ZN=" + znBin,
			"HOME=" + homeDir,
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CEILING_DIRECTORIES=" + tmp,
			"GIT_ALLOW_PROTOCOL=file",
			"GIT_TERMINAL_PROMPT=0",
		},
	})
	if ok, _ := tokRep["ok"].(bool); !ok {
		t.Fatalf("owner app mint failed: %v", tokRep)
	}
	addr, _ := tokRep["addr"].(string)
	tok, _ := tokRep["token"].(string)
	if len(tok) != 64 {
		t.Fatalf("owner token missing: %v", tokRep)
	}

	// 1. Guards: GET on POST-only PDI routes -> 405; missing/bad token -> 401; bad Origin -> 403; Cache-Control: no-store; no CORS.
	for _, route := range []string{"/api/pdis/investigate", "/api/pdis/promote", "/api/pdis/close"} {
		code, hdrs, raw := httpReqAC2(t, http.MethodGet, "http://"+addr+route, "", "", "", "")
		if code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s = %d, want 405 (body: %s)", route, code, raw)
		}
		if hdrs.Get("Cache-Control") != "no-store" || hdrs.Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("GET %s bad security headers: %v", route, hdrs)
		}
	}
	if code, _, _ := httpReqAC2(t, http.MethodPost, "http://"+addr+"/api/pdis", "http://evil.example", "cross-site", tok, `{}`); code != http.StatusForbidden {
		t.Fatalf("cross-site POST /api/pdis = %d, want 403", code)
	}
	if code, _, _ := httpReqAC2(t, http.MethodPost, "http://"+addr+"/api/pdis", "http://"+addr, "same-origin", "badtoken", `{}`); code != http.StatusUnauthorized {
		t.Fatalf("bad-token POST /api/pdis = %d, want 401", code)
	}

	// 2. POST /api/pdis creates P0003 cleanly on origin/main (leaving main checkout clean).
	code, hdrs, parsed, raw := postJSONAC2(t, addr, "/api/pdis", tok, map[string]any{
		"project": "z-nile",
		"title":   "New outbox hunch",
		"hunch":   "Verify outbox PDI creation.",
	})
	if code != http.StatusOK || parsed["ok"] != true || parsed["id"] != "P0003" {
		t.Fatalf("POST /api/pdis = %d %s", code, raw)
	}
	if hdrs.Get("Cache-Control") != "no-store" {
		t.Fatalf("POST /api/pdis Cache-Control = %q, want no-store", hdrs.Get("Cache-Control"))
	}
	if st := mustGitAC2(t, mainDir, env, "status", "--porcelain"); st != "" {
		t.Fatalf("main checkout dirty after POST /api/pdis:\n%s", st)
	}

	// 3. POST /api/pdis/promote refuses open P0002 (409), graduates reported P0001 to a queued z-idea issue.
	if code, _, _, raw := postJSONAC2(t, addr, "/api/pdis/promote", tok, map[string]any{"id": "P0002"}); code != http.StatusConflict {
		t.Fatalf("promote open P0002 = %d, want 409 (%s)", code, raw)
	}
	code, _, parsed, raw = postJSONAC2(t, addr, "/api/pdis/promote", tok, map[string]any{
		"id":        "P0001",
		"type":      "f",
		"tributary": "ui",
	})
	if code != http.StatusOK || parsed["ok"] != true {
		t.Fatalf("promote P0001 = %d %s", code, raw)
	}
	promotedIssue, _ := parsed["issue"].(string)
	if !strings.HasPrefix(promotedIssue, "f") {
		t.Fatalf("promote P0001 missing issue id: %s", raw)
	}
	// Confirm promoted issue has idea: queued on origin/main.
	issueDoc := mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/"+promotedIssue+"/"+promotedIssue+".md")
	if !strings.Contains(issueDoc, "idea: queued") {
		t.Fatalf("promoted issue %s missing idea: queued:\n%s", promotedIssue, issueDoc)
	}

	// 4. POST /api/pdis/close rejects blank reason (400), closes open P0002 outside backlog, refuses double-close (409).
	if code, _, _, raw := postJSONAC2(t, addr, "/api/pdis/close", tok, map[string]any{"id": "P0002", "reason": "   "}); code != http.StatusBadRequest {
		t.Fatalf("close with blank reason = %d, want 400 (%s)", code, raw)
	}
	code, _, parsed, raw = postJSONAC2(t, addr, "/api/pdis/close", tok, map[string]any{
		"id":     "P0002",
		"reason": "Confirmed false alarm; no backlog ticket needed",
	})
	if code != http.StatusOK || parsed["ok"] != true || parsed["status"] != "closed" {
		t.Fatalf("close P0002 = %d %s", code, raw)
	}
	if code, _, _, raw := postJSONAC2(t, addr, "/api/pdis/close", tok, map[string]any{"id": "P0002", "reason": "again"}); code != http.StatusConflict {
		t.Fatalf("double-close P0002 = %d, want 409 (%s)", code, raw)
	}

	// 5. POST /api/pdis/investigate refuses terminal P0002 (409) and accepts open P0003 (200).
	if code, _, _, raw := postJSONAC2(t, addr, "/api/pdis/investigate", tok, map[string]any{"id": "P0002"}); code != http.StatusConflict {
		t.Fatalf("investigate closed P0002 = %d, want 409 (%s)", code, raw)
	}
	code, _, parsed, raw = postJSONAC2(t, addr, "/api/pdis/investigate", tok, map[string]any{"id": "P0003"})
	if code != http.StatusOK || parsed["ok"] != true || parsed["id"] != "P0003" {
		t.Fatalf("investigate open P0003 = %d %s", code, raw)
	}
}

func strconvItoaAC2(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}
