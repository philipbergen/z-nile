package ideas_acceptance_test

import (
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

func sha256HexAC2(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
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

func runCmdAC2(t *testing.T, dir string, env []string, bin string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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

func runCmdStdinAC2(t *testing.T, dir string, env []string, stdin, bin string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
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
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("http %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

func postJSONAC2(t *testing.T, addr, path, tok string, payload any) (int, http.Header, map[string]any, string) {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	code, hdrs, raw := httpReqAC2(t, http.MethodPost, "http://"+addr+path, "http://"+addr, "same-origin", tok, string(b))
	var parsed map[string]any
	_ = json.Unmarshal([]byte(raw), &parsed)
	return code, hdrs, parsed, raw
}

func getJSONAC2(t *testing.T, addr, path string) (int, map[string]any, string) {
	t.Helper()
	code, _, raw := httpReqAC2(t, http.MethodGet, "http://"+addr+path, "", "", "", "")
	var parsed map[string]any
	_ = json.Unmarshal([]byte(raw), &parsed)
	return code, parsed, raw
}

func TestAC2_IdeasMaturationAndOwnerRoutes(t *testing.T) {
	root := repoRootAC2(t)
	goDir := filepath.Join(root, "z-nile", "go")

	// Build native Go binaries inside a temp dir.
	binDir := t.TempDir()
	znBin := filepath.Join(binDir, "zn")
	znliveBin := filepath.Join(binDir, "znlive")
	for _, pair := range [][2]string{{znBin, "./cmd/zn"}, {znliveBin, "./cmd/znlive"}} {
		so, se, code := runCmdAC2(t, goDir, os.Environ(), "go", "build", "-o", pair[0], pair[1])
		if code != 0 {
			t.Fatalf("go build %s failed (%d):\n%s\n%s", pair[1], code, so, se)
		}
	}

	// Set up isolated fixture under .cache/fx (respecting repo fence).
	tmpBase := filepath.Join(root, ".cache", "fx")
	if err := os.MkdirAll(tmpBase, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", tmpBase, err)
	}
	tmp, err := os.MkdirTemp(tmpBase, "f0563-ac2-*")
	if err != nil {
		t.Fatalf("mkdtemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	tmp, _ = filepath.EvalSymlinks(tmp)

	// Short sockDir so Unix socket stays out of /tmp (E5).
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

	// Copy minimal repo seed (templates, projects.toml, tributaries.toml, .models.toml, .gitignore).
	mustGitAC2(t, bareDir, env, "init", "--bare", "-b", "main")
	mustGitAC2(t, mainDir, env, "init", "-b", "main")
	mustGitAC2(t, mainDir, env, "remote", "add", "origin", bareDir)
	writeFileAC2(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[projects.z-nile]\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/tributaries.toml"), "[[tributary]]\nname = \"ui\"\ntitle = \"UI\"\npurpose = \"God View\"\n\n[[tributary]]\nname = \"pipeline\"\ntitle = \"Pipeline\"\npurpose = \"Flow\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/next"), "issue 10 alpha-beta-gamma\nraft 1 delta-epsilon-zeta\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/app/index.html"), "<!doctype html><title>stub</title>", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/app/live.js"), "// stub", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".models.toml"), `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[activities.idea]
all = "xlight"
[activities.idea-challenge]
all = "light"
[activities.design]
easy = "xlight"
normal = "heavy"
risky = "heavy"
`, 0o644)
	// Copy issue templates and fence.sh so zn new issue and zn land work offline.
	for _, rel := range []string{"z-nile/templates/issue/doc.md", "z-nile/templates/issue/check.sh", "z-nile/lib/fence.sh"} {
		src, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("read template %s: %v", rel, rerr)
		}
		writeFileAC2(t, filepath.Join(mainDir, filepath.FromSlash(rel)), string(src), 0o644)
	}
	// Seed a legacy pre-idea: captured backlog ticket (c0005) with empty idea key.
	legacyDoc := "---\nid: c0005\ntype: chore\ntitle: Legacy ticket\nslug: legacy-ticket\nraft: \ndepends_on: []\ntributary: ui\nemergent: false\ndesign: draft\nrisk: normal\ncreated: 2026-12-01\nstatus: new-alpha-beta-gamma\n---\n\n# c0005: Legacy ticket\n\n## Problem\n- Old problem.\n\n## Non-goals\n- Keep simple.\n\n## Solution\n- Old solution.\n\n## Open to the human\nnone\n"
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0005/c0005.md"), legacyDoc, 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0005/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	// Seed an unchallenged stub (c0006).
	unchallengedDoc := "---\nid: c0006\ntype: chore\ntitle: Plain stub\nslug: plain-stub\nraft: \ndepends_on: []\ntributary: pipeline\nemergent: false\ndesign: draft\nrisk: normal\ncreated: 2026-12-01\nidea: unchallenged\nstatus: new-alpha-beta-gamma\n---\n\n# c0006: Plain stub\n\n## Problem\n- Rough stub.\n\n## Non-goals\nnone\n\n## Solution\n- Fix it.\n\n## Open to the human\nnone\n"
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0006/c0006.md"), unchallengedDoc, 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0006/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)

	mustGitAC2(t, mainDir, env, "add", "-A")
	mustGitAC2(t, mainDir, env, "commit", "-qm", "seed fixture")
	mustGitAC2(t, mainDir, env, "push", "-qu", "origin", "main")

	// Start znlive serve with --repo-root mainDir (f0482 flag).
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
		t.Fatalf("daemon socket not ready via %s; stderr:\n%s", ptrPath, dErr.String())
	}

	rep := dialReqAC2(t, sockPath, map[string]any{
		"op":            "app",
		"proto":         1,
		"dir":           stateDir,
		"page":          filepath.Join(mainDir, "z-nile", "app", "index.html"),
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
	if ok, _ := rep["ok"].(bool); !ok {
		t.Fatalf("owner app mint failed: %v", rep)
	}
	addr, _ := rep["addr"].(string)
	tok, _ := rep["token"].(string)

	// A. GET /api/ideas remains 405; POST /api/ideas/edit & /api/ideas/challenge enforce full POST guards.
	if code, _, _ := httpReqAC2(t, http.MethodGet, "http://"+addr+"/api/ideas", "", "", "", ""); code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/ideas = %d, want 405", code)
	}
	for _, route := range []string{"/api/ideas/edit", "/api/ideas/challenge"} {
		if code, _, _ := httpReqAC2(t, http.MethodGet, "http://"+addr+route, "", "", "", ""); code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s = %d, want 405", route, code)
		}
		if code, _, _ := httpReqAC2(t, http.MethodPost, "http://"+addr+route, "http://evil.example", "cross-site", tok, `{}`); code != http.StatusForbidden {
			t.Fatalf("cross-site POST %s = %d, want 403", route, code)
		}
		code, hdrs, _, _ := postJSONAC2(t, addr, route, "00", map[string]any{"id": "c0005", "hash": sha256HexAC2("x")})
		if code != http.StatusUnauthorized {
			t.Fatalf("bad-token POST %s = %d, want 401", route, code)
		}
		if hdrs.Get("Cache-Control") != "no-store" || hdrs.Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("bad security headers on %s: %v", route, hdrs)
		}
	}

	// B. PreToolUse hook refuses --owner-edit and --owner-challenge.
	for _, badCmd := range []string{
		"./zn idea --owner-edit c0005 --hash " + sha256HexAC2("x"),
		"./zn idea --owner-challenge c0005 --hash " + sha256HexAC2("x"),
	} {
		hookIn := fmt.Sprintf(`{"tool_name":"Bash","tool_input":{"command":%q}}`, badCmd)
		so, se, code := runCmdStdinAC2(t, mainDir, env, hookIn, znBin, "hook", "pre-bash")
		if code == 0 && !strings.Contains(so+se, "deny") {
			t.Fatalf("hook allowed forbidden owner command %q: %s %s", badCmd, so, se)
		}
	}

	// C. POST /api/ideas with tributary queues idea: queued and returns idea: "queued".
	code, _, resp, raw := postJSONAC2(t, addr, "/api/ideas", tok, map[string]any{
		"kind": "feature", "project": "z-nile", "tributary": "ui", "title": "Auto mature", "desc": "Queue me.",
	})
	if code != http.StatusOK || resp["idea"] != "queued" {
		t.Fatalf("POST /api/ideas = %d (%s), want 200 with idea=queued", code, raw)
	}
	newID, _ := resp["id"].(string)
	newDoc := mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/"+newID+"/"+newID+".md")
	if !strings.Contains(newDoc, "idea: queued") || !strings.Contains(newDoc, "tributary: ui") {
		t.Fatalf("POST /api/ideas doc missing idea: queued or tributary: ui:\n%s", newDoc)
	}

	// D. ./zn work next picks queued idea as action "idea", while unchallenged c0006 stays refused for the person.
	so, se, wcode := runCmdAC2(t, mainDir, env, znBin, "work", "next", newID, "--one")
	if wcode != 0 || !strings.Contains(so, "idea") || !strings.Contains(so, "--mature") {
		t.Fatalf("work next %s failed (%d): %s %s", newID, wcode, so, se)
	}
	so6, _, _ := runCmdAC2(t, mainDir, env, znBin, "work", "next", "c0006", "--one")
	if strings.Contains(so6, "--mature") {
		t.Fatalf("unchallenged c0006 must not be auto-matured: %s", so6)
	}

	// E. /api/units exposes idea & idea_stage; /api/item/<id> exposes idea, idea_stage, captured, doc_hash.
	_, unitsResp, unitsRaw := getJSONAC2(t, addr, "/api/units")
	if !strings.Contains(unitsRaw, `"idea_stage":"queued"`) {
		t.Fatalf("/api/units missing idea_stage=queued: %v", unitsResp)
	}
	code, itemResp, itemRaw := getJSONAC2(t, addr, "/api/item/"+newID)
	if code != http.StatusOK || !strings.Contains(itemRaw, `"doc_hash"`) || !strings.Contains(itemRaw, `"idea_stage":"queued"`) {
		t.Fatalf("/api/item/%s = %d (%s), want doc_hash and idea_stage", newID, code, itemRaw)
	}
	_ = itemResp

	// F. POST /api/ideas/edit enforces hash (409), captured scopeDecision (400 on legacy c0005), and clean main checkout.
	legacyHash := sha256HexAC2(legacyDoc)
	code, _, _, raw = postJSONAC2(t, addr, "/api/ideas/edit", tok, map[string]any{
		"id": "c0005", "hash": sha256HexAC2("stale"), "problem": "New problem.",
	})
	if code != http.StatusConflict {
		t.Fatalf("stale hash edit = %d (%s), want 409", code, raw)
	}
	code, _, _, raw = postJSONAC2(t, addr, "/api/ideas/edit", tok, map[string]any{
		"id": "c0005", "hash": legacyHash, "problem": "Changed scope.",
	})
	if code != http.StatusBadRequest || !strings.Contains(strings.ToLower(raw), "scope decision") {
		t.Fatalf("captured edit without scopeDecision = %d (%s), want 400 naming scope decision", code, raw)
	}
	code, _, editResp, raw := postJSONAC2(t, addr, "/api/ideas/edit", tok, map[string]any{
		"id": "c0005", "hash": legacyHash, "problem": "Changed scope.", "scopeDecision": "Owner narrowed wording",
	})
	if code != http.StatusOK || editResp["scopeChanged"] != true {
		t.Fatalf("valid edit = %d (%s), want 200 scopeChanged=true", code, raw)
	}
	updatedHash, _ := editResp["hash"].(string)
	if len(updatedHash) != 64 {
		t.Fatalf("edit response missing 64-hex hash: %v", editResp)
	}
	if dirty := mustGitAC2(t, mainDir, env, "status", "--porcelain"); dirty != "" {
		t.Fatalf("main checkout dirty after POST /api/ideas/edit:\n%s", dirty)
	}

	// G. POST /api/ideas/challenge re-queues c0005 to idea: queued.
	code, _, chalResp, raw := postJSONAC2(t, addr, "/api/ideas/challenge", tok, map[string]any{
		"id": "c0005", "hash": updatedHash,
	})
	if code != http.StatusOK || chalResp["idea"] != "queued" {
		t.Fatalf("challenge = %d (%s), want 200 idea=queued", code, raw)
	}
	afterChal := mustGitAC2(t, mainDir, env, "show", "origin/main:.trackers/z-nile/issues/c0005/c0005.md")
	if !strings.Contains(afterChal, "idea: queued") || !strings.Contains(afterChal, `Scope decision (user,`) {
		t.Fatalf("after challenge doc missing idea: queued or preserved Scope decision:\n%s", afterChal)
	}

	// H. Capture land refuses queued->challenged without fresh Basis:-matched idea-review-001.md or wrong subject.
	wt := filepath.Join(mainDir, ".worktree", "capture-"+newID)
	mustGitAC2(t, mainDir, env, "worktree", "add", "-q", "-b", "capture-"+newID, wt, "origin/main")
	docPath := filepath.Join(wt, ".trackers/z-nile/issues/"+newID+"/"+newID+".md")
	wtDoc, _ := os.ReadFile(docPath)
	writeFileAC2(t, docPath, strings.Replace(string(wtDoc), "idea: queued", "idea: challenged", 1), 0o644)
	mustGitAC2(t, wt, env, "add", "-A")
	mustGitAC2(t, wt, env, "commit", "-qm", "tracker: new "+newID+" Auto mature")
	if so, se, lcode := runCmdAC2(t, wt, env, znBin, "land", "-m", "tracker: new "+newID+" Auto mature"); lcode == 0 {
		t.Fatalf("land accepted queued->challenged without idea-review-001.md: %s %s", so, se)
	}
}
