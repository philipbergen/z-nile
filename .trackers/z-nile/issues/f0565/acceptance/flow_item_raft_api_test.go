package f0565_acceptance_test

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

type fixtureEnv struct {
	goRoot    string
	znileHome string
	baseDir   string
	repoRoot  string
	origin    string
	liveDir   string
	znBin     string
	liveBin   string
	baseEnv   []string
	buildEnv  []string
}

func locateGoRoot(t *testing.T) string {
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

func cleanPathNoWrapper() string {
	var kept []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.ToSlash(filepath.Clean(p))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, p)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func cleanEnv(baseDir string, extra map[string]string) []string {
	drop := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_APPROVE_SESSION": true, "ZN_APPROVE_RUN": true,
		"ZN_HEADLESS": true, "ZN_WORKER": true, "ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true,
		"ZN_LIVE": true, "ZN_LIVE_DIR": true, "ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true,
		"ZN_TOP": true, "ZN_CWD": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true,
		"PICKMAN_PUBLISH": true, "PICKMAN_FENCE_SPECS": true, "PICKMAN_TEST_FENCE": true,
		"PICKMAN_WATCH_NET": true, "GATE_LOG": true, "AC_LIST": true, "PATH": true,
		"HOME": true, "XDG_CONFIG_HOME": true, "XDG_CACHE_HOME": true,
		"XDG_DATA_HOME": true, "XDG_STATE_HOME": true, "GH_CONFIG_DIR": true, "TMPDIR": true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+16)
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || drop[k] || strings.HasPrefix(k, "GIT_") || strings.HasPrefix(k, "ZN_DISPATCH") {
			continue
		}
		// Preserve PICKMAN_FENCE_REAL_GIT and PICKMAN_FENCE_HOOKS from outer fence.sh.
		out = append(out, kv)
	}
	out = append(out,
		"PATH="+cleanPathNoWrapper(),
		"HOME="+filepath.Join(baseDir, "home"),
		"XDG_CONFIG_HOME="+filepath.Join(baseDir, "xdg-cfg"),
		"XDG_CACHE_HOME="+filepath.Join(baseDir, "xdg-cache"),
		"XDG_DATA_HOME="+filepath.Join(baseDir, "xdg-data"),
		"XDG_STATE_HOME="+filepath.Join(baseDir, "xdg-state"),
		"GH_CONFIG_DIR="+filepath.Join(baseDir, "gh"),
		"TMPDIR="+filepath.Join(baseDir, "tmp"),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"PICKMAN_WATCH_NET=off",
	)
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	resolved := name
	if !strings.Contains(name, "/") {
		for _, kv := range env {
			if pv, ok := strings.CutPrefix(kv, "PATH="); ok {
				for _, d := range filepath.SplitList(pv) {
					cand := filepath.Join(d, name)
					if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
						resolved = cand
						break
					}
				}
				break
			}
		}
	}
	cmd := exec.CommandContext(ctx, resolved, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return stdout.String(), stderr.String(), ee.ExitCode()
	}
	t.Fatalf("%s %v failed: %v\nstderr: %s", name, args, err, stderr.String())
	return "", "", -1
}

func mustGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	out, stderr, code := runCmd(t, dir, env, "git", args...)
	if code != 0 {
		t.Fatalf("git %v in %s failed (%d):\nstdout:\n%s\nstderr:\n%s", args, dir, code, out, stderr)
	}
	return out
}

func writeFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func copyTree(t *testing.T, srcRoot, dstRoot string) {
	t.Helper()
	err := filepath.Walk(srcRoot, func(p string, info os.FileInfo, werr error) error {
		if werr != nil || info.IsDir() {
			return werr
		}
		rel, rerr := filepath.Rel(srcRoot, p)
		if rerr != nil {
			return rerr
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		writeFile(t, filepath.Join(dstRoot, rel), string(raw), info.Mode().Perm())
		return nil
	})
	if err != nil {
		t.Fatalf("copyTree %s -> %s: %v", srcRoot, dstRoot, err)
	}
}

func setupFixture(t *testing.T) *fixtureEnv {
	t.Helper()
	goRoot := locateGoRoot(t)
	znileHome := filepath.Dir(goRoot)
	realRepoRoot := filepath.Dir(znileHome)

	// Place all mutable fixture state under <z-nile-home>/.cache/<unique> (zz-test repository safety).
	cacheRoot := filepath.Join(znileHome, ".cache")
	if err := os.MkdirAll(cacheRoot, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", cacheRoot, err)
	}
	base, err := os.MkdirTemp(cacheRoot, "f0565-api-*")
	if err != nil {
		t.Fatalf("mkdirtemp in %s: %v", cacheRoot, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })

	binDir := filepath.Join(base, "bin")
	origin := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	liveDir := filepath.Join(base, "live")
	for _, d := range []string{
		binDir, origin, repo, liveDir,
		filepath.Join(base, "home"),
		filepath.Join(base, "xdg-cfg"),
		filepath.Join(base, "xdg-cache"),
		filepath.Join(base, "xdg-data"),
		filepath.Join(base, "xdg-state"),
		filepath.Join(base, "gh"),
		filepath.Join(base, "tmp"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	znBin := filepath.Join(binDir, "zn")
	liveBin := filepath.Join(binDir, "znlive")

	hooksDir := filepath.Join(znileHome, "lib", "git-hooks")
	if v := os.Getenv("PICKMAN_FENCE_HOOKS"); v != "" {
		hooksDir = v
	}
	buildEnv := cleanEnv(base, map[string]string{
		"CGO_ENABLED":        "0",
		"GIT_CONFIG_COUNT":   "1",
		"GIT_CONFIG_KEY_0":   "core.hooksPath",
		"GIT_CONFIG_VALUE_0": hooksDir,
	})
	if _, stderr, code := runCmd(t, goRoot, buildEnv, "go", "build", "-buildvcs=false", "-o", znBin, "./cmd/zn"); code != 0 {
		t.Fatalf("go build ./cmd/zn failed:\n%s", stderr)
	}
	if _, stderr, code := runCmd(t, goRoot, buildEnv, "go", "build", "-buildvcs=false", "-o", liveBin, "./cmd/znlive"); code != 0 {
		t.Fatalf("go build ./cmd/znlive failed:\n%s", stderr)
	}

	baseEnv := cleanEnv(base, map[string]string{
		"GIT_CEILING_DIRECTORIES": base,
		"GIT_ALLOW_PROTOCOL":      "file",
		"GIT_TERMINAL_PROMPT":     "0",
		"ZN_LIVE":                 "",
		"ZN_LIVE_DIR":             liveDir,
		"ZN_LIVE_ROOT":            repo,
		"ZN_LIVE_BIN":             liveBin,
		"ZN_GO_BIN":               znBin,
		"ZN_PREBUILT_ZN":          znBin,
		"ZN_LAUNCHER_TOP":         repo,
		"PICKMAN_TEST_FENCE":      repo,
		"PICKMAN_PUBLISH":         "1",
	})

	mustGit(t, origin, baseEnv, "init", "--bare", "-b", "main")
	mustGit(t, repo, baseEnv, "init", "-b", "main")
	mustGit(t, repo, baseEnv, "config", "user.name", "Owner Test")
	mustGit(t, repo, baseEnv, "config", "user.email", "f0565-test@example.invalid")
	mustGit(t, repo, baseEnv, "remote", "add", "origin", origin)

	// Copy app page, templates, and fence.sh + git-hooks (required by stateutil.Publishing).
	appSrc := filepath.Join(realRepoRoot, "z-nile", "app")
	for _, name := range []string{"index.html", "live.js"} {
		raw, rerr := os.ReadFile(filepath.Join(appSrc, name))
		if rerr != nil {
			t.Fatalf("read %s: %v", name, rerr)
		}
		writeFile(t, filepath.Join(repo, "z-nile", "app", name), string(raw), 0o644)
	}
	copyTree(t, filepath.Join(realRepoRoot, "z-nile", "templates"), filepath.Join(repo, "z-nile", "templates"))
	if raw, rerr := os.ReadFile(filepath.Join(realRepoRoot, "z-nile", "lib", "fence.sh")); rerr == nil {
		writeFile(t, filepath.Join(repo, "z-nile", "lib", "fence.sh"), string(raw), 0o755)
	} else {
		t.Fatalf("read z-nile/lib/fence.sh: %v", rerr)
	}
	copyTree(t, filepath.Join(realRepoRoot, "z-nile", "lib", "git-hooks"), filepath.Join(repo, "z-nile", "lib", "git-hooks"))
	if raw, rerr := os.ReadFile(filepath.Join(realRepoRoot, "z-nile", "lib", "ac.sh")); rerr == nil {
		writeFile(t, filepath.Join(repo, "z-nile", "lib", "ac.sh"), string(raw), 0o755)
	}

	writeFile(t, filepath.Join(repo, "zn"), "#!/usr/bin/env bash\nset -euo pipefail\ntop=\"$(cd \"$(dirname \"$0\")\" && pwd -P)\"\nZN_LAUNCHER_TOP=\"$top\" exec \""+znBin+"\" \"$@\"\n", 0o755)
	writeFile(t, filepath.Join(repo, "z-nile", "projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile", "settings.toml"),
		"[tracker]\nmode = \"in-repo\"\n", 0o644)
	writeFile(t, filepath.Join(repo, ".gitignore"),
		".cache/\n.worktree/\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "next"), "issue 100 alpha-bravo-charlie\nraft 50 delta-echo-foxtrot\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "z-nile", "tributaries.toml"),
		"[[tributary]]\nname = \"alpha\"\ntitle = \"Alpha River\"\npurpose = \"Primary stream\"\n\n[[tributary]]\nname = \"beta\"\ntitle = \"Beta River\"\npurpose = \"Secondary stream\"\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "pickman", "tributaries.toml"),
		"[[tributary]]\nname = \"maze\"\ntitle = \"Maze River\"\npurpose = \"Game stream\"\n", 0o644)

	return &fixtureEnv{
		goRoot:    goRoot,
		znileHome: znileHome,
		baseDir:   base,
		repoRoot:  repo,
		origin:    origin,
		liveDir:   liveDir,
		znBin:     znBin,
		liveBin:   liveBin,
		baseEnv:   baseEnv,
		buildEnv:  buildEnv,
	}
}

func makeIssueDoc(id, typ, title, slug, trib, raft, deps, design, risk, status string, solo bool, designBody string) string {
	soloLine := ""
	if solo {
		soloLine = "solo: true\n"
	}
	return fmt.Sprintf(`---
id: %s
type: %s
title: %s
slug: %s
raft: %s
depends_on: [%s]
tributary: %s
emergent: false
design: %s
risk: %s
size: 120
%screated: 2026-12-01
idea: challenged
status: %s
---

# %s: %s

## Problem
- Problem for %s.

## Non-goals
- Out of scope for %s.

## Solution
- Solution for %s.

## Design
%s

### Touched modules
- `+"`z-nile/go/internal/example.go`"+`

### Affected specs
- none

## Unknowns & experiments
none

## Regression guard
Overrides: none

## Test plan
- acceptance/test.go :: TestOne -> AC1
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
`, id, typ, title, slug, raft, deps, trib, design, risk, soloLine, status, id, title, id, id, id, designBody, id, id)
}

func makeCheckSh(id string) string {
	return "#!/usr/bin/env bash\ncheck \"AC1: " + id + " passes\" true\nfinish\n"
}

func validExplainerHTML(id, hash string, badSVG bool) string {
	afterSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><rect x="2" y="2" width="90" height="20"/><text x="6" y="16">after</text></svg>`
	if badSVG {
		afterSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><script>alert(1)</script><rect x="2" y="2" width="90" height="20"/></svg>`
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="zn-contract" content="%s">
<title>%s explainer</title>
<style>body { font-family: sans-serif; }</style>
</head>
<body>
<section id="idea"><h2>The idea</h2><p>Plain summary for %s.</p></section>
<section id="before"><h2>Before</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><rect x="2" y="2" width="40" height="20"/><text x="6" y="16">before</text></svg></section>
<section id="changes"><h2>What changes where</h2><ul><li><code>z-nile/go/internal/example.go</code>: updates %s.</li></ul></section>
<section id="after"><h2>After</h2>%s</section>
<section id="choices"><h2>Choices</h2><div class="choice"><h3>Single choice</h3><ul class="pros"><li>Clear.</li></ul><ul class="cons"><li>More work.</li></ul></div></section>
</body>
</html>
`, hash, id, id, id, afterSVG)
}

func startDaemon(t *testing.T, fx *fixtureEnv) (addr, sockPath, ownerTok string, stop func()) {
	t.Helper()
	// Keep ONLY the Unix domain socket directory short in /tmp so sun_path stays below macOS's 104-byte cap.
	sockDir, err := os.MkdirTemp("", "znf-")
	if err != nil {
		t.Fatalf("mkdirtemp sockDir: %v", err)
	}
	if realSockDir, rerr := filepath.EvalSymlinks(sockDir); rerr == nil {
		sockDir = realSockDir
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, fx.liveBin, "serve", "--dir", fx.liveDir, "--sock-dir", sockDir, "--repo", fx.repoRoot)
	cmd.Dir = fx.repoRoot
	cmd.Env = fx.baseEnv
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start znlive serve: %v", err)
	}
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	stop = func() {
		if cmd.Process != nil {
			_ = cmd.Process.Signal(syscall.SIGTERM)
		}
		select {
		case <-waitCh:
		case <-time.After(3 * time.Second):
			cancel()
			<-waitCh
		}
		cancel()
	}
	ptrPath := filepath.Join(fx.liveDir, "socket")
	ready := false
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case werr := <-waitCh:
			cancel()
			t.Fatalf("znlive serve exited early (%v); stderr:\n%s", werr, errBuf.String())
		default:
		}
		if raw, rerr := os.ReadFile(ptrPath); rerr == nil {
			if p := strings.TrimSpace(string(raw)); p != "" {
				if c, derr := net.DialTimeout("unix", p, 100*time.Millisecond); derr == nil {
					_ = c.Close()
					sockPath = p
					ready = true
					break
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !ready {
		stop()
		t.Fatalf("znlive socket pointer %s never became ready; stderr:\n%s", ptrPath, errBuf.String())
	}
	pagePath := filepath.Join(fx.repoRoot, "z-nile", "app", "index.html")
	rep := sendSock(t, sockPath, map[string]any{
		"op":            "app",
		"proto":         1,
		"dir":           fx.liveDir,
		"page":          pagePath,
		"owner":         true,
		"explicit_page": false,
		"owner_home":    filepath.Join(fx.baseDir, "home"),
		"owner_path":    cleanPathNoWrapper(),
		"owner_env":     fx.baseEnv,
	})
	if ok, _ := rep["ok"].(bool); !ok {
		stop()
		t.Fatalf("app --owner socket req failed: %v\nstderr:\n%s", rep, errBuf.String())
	}
	rawURL, _ := rep["url"].(string)
	ownerTok, _ = rep["token"].(string)
	if ownerTok == "" && strings.Contains(rawURL, "#t=") {
		ownerTok = strings.SplitN(rawURL, "#t=", 2)[1]
	}
	if ownerTok == "" || !strings.Contains(rawURL, "#t=") {
		stop()
		t.Fatalf("missing owner token in socket reply: %v", rep)
	}
	baseURL := strings.TrimSuffix(strings.SplitN(rawURL, "#t=", 2)[0], "/")
	addr = strings.TrimPrefix(baseURL, "http://")
	return addr, sockPath, ownerTok, stop
}

func sendSock(t *testing.T, sockPath string, req map[string]any) map[string]any {
	t.Helper()
	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	raw, _ := json.Marshal(req)
	if _, err := conn.Write(append(raw, '\n')); err != nil {
		t.Fatalf("write sock: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read sock: %v", err)
	}
	var rep map[string]any
	if err := json.Unmarshal(line, &rep); err != nil {
		t.Fatalf("unmarshal sock reply %q: %v", string(line), err)
	}
	return rep
}

func doHTTP(t *testing.T, method, url, host, origin, fetchSite, token, ifNoneMatch, body string) (*http.Response, string) {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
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
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, string(raw)
}

func originHeadSHA(t *testing.T, fx *fixtureEnv) string {
	t.Helper()
	return strings.TrimSpace(mustGit(t, fx.origin, fx.baseEnv, "rev-parse", "refs/heads/main"))
}

func TestAC2_FlowEndpointAndF0446StatsRollups(t *testing.T) {
	fx := setupFixture(t)
	now := float64(time.Now().UTC().Unix())

	// Seed tickets: done (-1), active (0, with backward dep on Band 2), workable (1), after-1-step (2),
	// cycle pair (f0004 <-> f0005), 2-member raft R0002 (reverse doc order -> topological [f0006, f0007]),
	// defect d0009 (charged_to f0002), and empty backlog raft R0009 (omitted).
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/done/c0001/c0001.md"),
		makeIssueDoc("c0001", "chore", "Done base", "done-base", "alpha", "", "", "ready", "easy", "done-a-b-c", false, "Base done design."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/done/c0001/check.sh"), makeCheckSh("c0001"), 0o755)

	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0002/f0002.md"),
		makeIssueDoc("f0002", "feature", "Workable alpha", "workable-alpha", "alpha", "", "c0001", "ready", "normal", "prepared-a-b-c", false, "Workable alpha design."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0002/check.sh"), makeCheckSh("f0002"), 0o755)

	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0003/f0003.md"),
		makeIssueDoc("f0003", "feature", "Downstream beta", "downstream-beta", "beta", "", "f0002", "ready", "risky", "prepared-d-e-f", false, "Cross-trib dependent."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0003/check.sh"), makeCheckSh("f0003"), 0o755)

	// Active unit c0008 (Band 0) depending on Band-2 f0003 -> produces Backward: true edge.
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/active/R0008/R0008.md"),
		"---\nid: R0008\ntype: chore\ntitle: Active work\nslug: active-work\nsingle: true\nissues: [c0008]\ntributary: alpha\ndesign: ready\ncreated: 2026-12-01\nstatus: active-red-fox-oak\n---\n# R0008: Active work\n", 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/active/R0008/check.sh"), makeCheckSh("R0008"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/active/c0008/c0008.md"),
		makeIssueDoc("c0008", "chore", "Active chore", "active-chore", "alpha", "R0008", "f0003", "ready", "normal", "active-red-fox-oak", false, "Active chore."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/active/c0008/check.sh"), makeCheckSh("c0008"), 0o755)

	// Cycle pair f0004 <-> f0005.
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0004/f0004.md"),
		makeIssueDoc("f0004", "feature", "Cycle A", "cycle-a", "beta", "", "f0005", "ready", "normal", "prepared-a-b-c", false, "Cycle A."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0004/check.sh"), makeCheckSh("f0004"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0005/f0005.md"),
		makeIssueDoc("f0005", "feature", "Cycle B", "cycle-b", "beta", "", "f0004", "ready", "normal", "prepared-d-e-f", false, "Cycle B."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0005/check.sh"), makeCheckSh("f0005"), 0o755)

	// 2-member raft R0002 listed in reverse dependency order [f0007, f0006] -> must topologically order [f0006, f0007].
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/R0002/R0002.md"),
		"---\nid: R0002\ntype: feature\ntitle: Ordered pair\nslug: ordered-pair\nsingle: false\nissues: [f0007, f0006]\ntributary: alpha\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n# R0002: Ordered pair\n", 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/R0002/check.sh"), makeCheckSh("R0002"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0006/f0006.md"),
		makeIssueDoc("f0006", "feature", "Layer one", "layer-one", "alpha", "R0002", "", "ready", "normal", "prepared-a-b-c", false, "L1."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0006/check.sh"), makeCheckSh("f0006"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0007/f0007.md"),
		makeIssueDoc("f0007", "feature", "Layer two", "layer-two", "alpha", "R0002", "f0006", "ready", "normal", "prepared-d-e-f", false, "L2."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0007/check.sh"), makeCheckSh("f0007"), 0o755)

	// Defect d0009 whose rework is charged_to f0002 (no double-counting on alpha).
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/d0009/d0009.md"),
		makeIssueDoc("d0009", "defect", "Defect fix", "defect-fix", "alpha", "", "", "ready", "normal", "prepared-a-b-c", false, "Fix f0002."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/d0009/check.sh"), makeCheckSh("d0009"), 0o755)

	// Empty backlog raft must be omitted from Flow rafts.
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/R0009/R0009.md"),
		"---\nid: R0009\ntype: feature\ntitle: Empty raft\nslug: empty-raft\nsingle: false\nissues: []\ntributary: alpha\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n# R0009: Empty\n", 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/R0009/check.sh"), makeCheckSh("R0009"), 0o755)

	mustGit(t, fx.repoRoot, fx.baseEnv, "add", "-A")
	mustGit(t, fx.repoRoot, fx.baseEnv, "commit", "-q", "-m", "seed flow fixture")
	mustGit(t, fx.repoRoot, fx.baseEnv, "push", "-q", "-u", "origin", "main")

	// Seed f0446 stats.json: alpha has CLI-reported list_usd (5.00 over 500 lines => $10/kL), cache (90%),
	// rework (review 150s + defect charged_to f0002 50s = 200s out of 800s total => 25%), flow eff, 1st-round findings, guesses kept;
	// beta has NO list_usd (must remain null, never estimated!).
	statsJSON := fmt.Sprintf(`{
  "version": 1,
  "at": %.0f,
  "commit": "abc1234",
  "steps": [
    {"when":"2026-12-10T10:00:00Z","epoch":%.0f,"ticket_id":"f0002","ticket_type":"feature","risk":"normal","tributary":"alpha","project":"z-nile","stage":"build","model":"claude","alias":"heavy","cli":"claude","worker":"w1","rework_kind":"first-pass","skills_sha":"111111111111","work_profile":"none","landed":false,"list_usd":3.50,"tokens_in":1000,"tokens_out":200,"tokens_cached":9000,"tokens_total":1200,"ai_seconds":600,"wall_seconds":600,"gate_seconds":0,"lines_added":400,"lines_removed":100,"lines_changed":500},
    {"when":"2026-12-10T11:00:00Z","epoch":%.0f,"ticket_id":"f0002","ticket_type":"feature","risk":"normal","tributary":"alpha","project":"z-nile","stage":"review","model":"claude","alias":"heavy","cli":"claude","worker":"w1","rework_kind":"review-finding","skills_sha":"111111111111","work_profile":"none","landed":false,"list_usd":1.00,"tokens_in":500,"tokens_out":100,"tokens_cached":4500,"tokens_total":600,"ai_seconds":150,"wall_seconds":150,"gate_seconds":0,"lines_added":0,"lines_removed":0,"lines_changed":0},
    {"when":"2026-12-10T11:30:00Z","epoch":%.0f,"ticket_id":"d0009","ticket_type":"defect","risk":"normal","tributary":"alpha","project":"z-nile","stage":"build","model":"claude","alias":"heavy","cli":"claude","worker":"w1","rework_kind":"defect","charged_to":"f0002","skills_sha":"111111111111","work_profile":"none","landed":false,"list_usd":0.50,"tokens_in":500,"tokens_out":100,"tokens_cached":4500,"tokens_total":600,"ai_seconds":50,"wall_seconds":50,"gate_seconds":0,"lines_added":0,"lines_removed":0,"lines_changed":0},
    {"when":"2026-12-10T12:00:00Z","epoch":%.0f,"ticket_id":"f0003","ticket_type":"feature","risk":"risky","tributary":"beta","project":"z-nile","stage":"design","model":"agy","alias":"heavy","cli":"agy","worker":"w2","rework_kind":"first-pass","skills_sha":"111111111111","work_profile":"none","landed":false,"tokens_in":2000,"tokens_out":400,"tokens_cached":2000,"tokens_total":2400,"ai_seconds":300,"wall_seconds":300,"gate_seconds":0,"lines_added":0,"lines_removed":0,"lines_changed":0}
  ],
  "tickets": [
    {"ticket_id":"c0001","ticket_type":"chore","risk":"easy","tributary":"alpha","project":"z-nile","landed":true,"landed_epoch":%.0f,"stage_seconds":{"build":120},"owner_wait_seconds":200,"worker_wait_seconds":200,"review_rounds":1,"findings_total":2,"findings_round1":2,"guesses_total":2,"guesses_unchanged":2,"send_backs":0},
    {"ticket_id":"f0002","ticket_type":"feature","risk":"normal","tributary":"alpha","project":"z-nile","landed":false,"stage_seconds":{"design":240,"build":510},"owner_wait_seconds":400,"worker_wait_seconds":400,"review_rounds":1,"findings_total":3,"findings_round1":2,"guesses_total":4,"guesses_unchanged":3,"send_backs":0},
    {"ticket_id":"f0003","ticket_type":"feature","risk":"risky","tributary":"beta","project":"z-nile","landed":false,"stage_seconds":{"design":300},"owner_wait_seconds":120,"worker_wait_seconds":600,"review_rounds":0,"findings_total":0,"findings_round1":0,"guesses_total":1,"guesses_unchanged":1,"send_backs":0}
  ]
}`, now, now-7200, now-3600, now-2400, now-1800, now-86400)
	writeFile(t, filepath.Join(fx.liveDir, "stats.json"), statsJSON, 0o644)

	addr, _, _, stop := startDaemon(t, fx)
	defer stop()

	// 1. Before any CLI refresh, GET /api/flow must return 200 with state: "absent" (daemon never shells out to sync on startup).
	respAbs, bodyAbs := doHTTP(t, http.MethodGet, "http://"+addr+"/api/flow", addr, "http://"+addr, "same-origin", "", "", "")
	if respAbs.StatusCode != http.StatusOK || !strings.Contains(bodyAbs, `"state":"absent"`) {
		t.Fatalf("GET /api/flow before refresh = %d %s, want 200 state=absent", respAbs.StatusCode, bodyAbs)
	}

	// 2. Run zn sync to trigger livefacts.RefreshFlow and write <liveDir>/flow.json.
	if _, stderr, code := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "sync"); code != 0 {
		t.Fatalf("zn sync failed (%d):\n%s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(fx.liveDir, "flow.json")); err != nil {
		t.Fatalf("zn sync did not write flow.json: %v", err)
	}

	// 3. Guards on GET /api/flow: 405 on POST, 403 on evil Host/Origin/Sec-Fetch-Site.
	resp, _ := doHTTP(t, http.MethodPost, "http://"+addr+"/api/flow", addr, "http://"+addr, "same-origin", "", "", "{}")
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/flow = %d, want 405", resp.StatusCode)
	}
	resp, _ = doHTTP(t, http.MethodGet, "http://"+addr+"/api/flow", "evil.example:80", "", "", "", "", "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad Host GET /api/flow = %d, want 403", resp.StatusCode)
	}
	resp, _ = doHTTP(t, http.MethodGet, "http://"+addr+"/api/flow", addr, "http://evil.example", "cross-site", "", "", "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site GET /api/flow = %d, want 403", resp.StatusCode)
	}

	// 4. Valid GET /api/flow + ETag / 304.
	resp, body := doHTTP(t, http.MethodGet, "http://"+addr+"/api/flow", addr, "http://"+addr, "same-origin", "", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/flow = %d: %s", resp.StatusCode, body)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatalf("GET /api/flow missing ETag header")
	}
	resp304, _ := doHTTP(t, http.MethodGet, "http://"+addr+"/api/flow", addr, "http://"+addr, "same-origin", "", etag, "")
	if resp304.StatusCode != http.StatusNotModified {
		t.Fatalf("GET /api/flow with ETag = %d, want 304", resp304.StatusCode)
	}

	var view struct {
		State string `json:"state"`
		Facts struct {
			Version        int        `json:"version"`
			StatsAvailable bool       `json:"stats_available"`
			Cycles         [][]string `json:"cycles"`
			Tributaries    []struct {
				ID                   string   `json:"id"`
				Project              string   `json:"project"`
				FlowEffPct           *float64 `json:"flow_eff_pct"`
				ListUSD              *float64 `json:"list_usd"`
				ListUSDPer1kLines    *float64 `json:"list_usd_per_1k_lines"`
				CacheHitPct          *float64 `json:"cache_hit_pct"`
				ReworkDefectSeconds  float64  `json:"rework_defect_seconds"`
				ReworkTotalSeconds   float64  `json:"rework_total_seconds"`
				ReworkPct            *float64 `json:"rework_pct"`
				FirstRoundFindingPct *float64 `json:"first_round_finding_pct"`
				GuessesKeptPct       *float64 `json:"guesses_kept_pct"`
				WeeklyDone           []int    `json:"weekly_done"`
				WeeklySum            int      `json:"weekly_done_sum"`
				ActiveSec            float64  `json:"active_seconds"`
				OwnerWaitSec         float64  `json:"owner_wait_seconds"`
				QueueWaitSec         float64  `json:"queue_wait_seconds"`
			} `json:"tributaries"`
			Tickets []struct {
				ID                  string   `json:"id"`
				Band                int      `json:"band"`
				Unblocks            int      `json:"unblocks"`
				ListUSD             *float64 `json:"list_usd"`
				ReworkDefectSeconds float64  `json:"rework_defect_seconds"`
			} `json:"tickets"`
			Rafts []struct {
				ID      string   `json:"id"`
				Members []string `json:"members"`
			} `json:"rafts"`
			Edges []struct {
				From           string `json:"from"`
				To             string `json:"to"`
				CrossTributary bool   `json:"cross_tributary"`
				Backward       bool   `json:"backward"`
			} `json:"edges"`
		} `json:"facts"`
	}
	if err := json.Unmarshal([]byte(body), &view); err != nil {
		t.Fatalf("decode /api/flow: %v\n%s", err, body)
	}
	if view.State != "ok" || view.Facts.Version != 1 || !view.Facts.StatsAvailable {
		t.Fatalf("unexpected /api/flow envelope: %+v", view)
	}
	// Empty raft R0009 omitted; R0002 members topologically ordered [f0006, f0007].
	foundR0002 := false
	for _, r := range view.Facts.Rafts {
		if r.ID == "R0009" {
			t.Fatalf("empty backlog raft R0009 must be omitted from flow facts")
		}
		if r.ID == "R0002" {
			foundR0002 = true
			if strings.Join(r.Members, ",") != "f0006,f0007" {
				t.Fatalf("R0002 members = %v, want topological [f0006 f0007]", r.Members)
			}
		}
	}
	if !foundR0002 {
		t.Fatalf("expected R0002 in flow rafts, got %+v", view.Facts.Rafts)
	}
	// Cycles detected without hanging; cycle members placed at Band 1.
	if len(view.Facts.Cycles) == 0 {
		t.Fatalf("expected dependency cycle [f0004, f0005] reported in facts.cycles")
	}
	bands := map[string]int{}
	unb := map[string]int{}
	defectSec := map[string]float64{}
	for _, tk := range view.Facts.Tickets {
		bands[tk.ID] = tk.Band
		unb[tk.ID] = tk.Unblocks
		defectSec[tk.ID] = tk.ReworkDefectSeconds
		if tk.ID == "f0003" && tk.ListUSD != nil {
			t.Fatalf("f0003 had no CLI-reported list_usd; must be null (never estimated), got %v", *tk.ListUSD)
		}
	}
	if bands["c0001"] != -1 || bands["c0008"] != 0 || bands["f0002"] != 1 || bands["f0003"] != 2 || bands["f0004"] != 1 || bands["f0005"] != 1 {
		t.Fatalf("unexpected plan bands: %v", bands)
	}
	if unb["f0002"] < 2 {
		t.Fatalf("f0002 unblocks = %d, want >= 2 (f0003 + c0008)", unb["f0002"])
	}
	if defectSec["f0002"] < 49.9 || defectSec["f0002"] > 50.1 {
		t.Fatalf("f0002 rework_defect_seconds = %v, want 50 (charged_to attribution)", defectSec["f0002"])
	}
	// Cross-tributary edge f0002 -> f0003 and backward edge f0003 (Band 2) -> c0008 (Band 0).
	foundCross, foundBack := false, false
	for _, e := range view.Facts.Edges {
		if e.From == "f0002" && e.To == "f0003" && e.CrossTributary {
			foundCross = true
		}
		if e.From == "f0003" && e.To == "c0008" && e.Backward {
			foundBack = true
		}
	}
	if !foundCross || !foundBack {
		t.Fatalf("expected cross-tributary f0002->f0003 (%v) and backward f0003->c0008 (%v); edges=%+v", foundCross, foundBack, view.Facts.Edges)
	}
	// Exact tributary rollups on alpha (zero double-counting of charged_to defect) and null list_usd on beta.
	for _, tr := range view.Facts.Tributaries {
		if tr.ID == "alpha" && tr.Project == "z-nile" {
			if tr.ListUSD == nil || *tr.ListUSD < 4.99 || *tr.ListUSD > 5.01 {
				t.Fatalf("alpha list_usd = %v, want 5.00", tr.ListUSD)
			}
			if tr.ListUSDPer1kLines == nil || *tr.ListUSDPer1kLines < 9.99 || *tr.ListUSDPer1kLines > 10.01 {
				t.Fatalf("alpha list_usd_per_1k_lines = %v, want 10.00", tr.ListUSDPer1kLines)
			}
			if tr.CacheHitPct == nil || *tr.CacheHitPct < 89.5 || *tr.CacheHitPct > 90.5 {
				t.Fatalf("alpha cache_hit_pct = %v, want 90.0", tr.CacheHitPct)
			}
			if tr.ReworkTotalSeconds < 199.9 || tr.ReworkTotalSeconds > 200.1 {
				t.Fatalf("alpha rework_total_seconds = %v, want 200 (no double-count)", tr.ReworkTotalSeconds)
			}
			if tr.ReworkPct == nil || *tr.ReworkPct < 24.5 || *tr.ReworkPct > 25.5 {
				t.Fatalf("alpha rework_pct = %v, want 25.0", tr.ReworkPct)
			}
			if tr.FlowEffPct == nil || *tr.FlowEffPct < 39.5 || *tr.FlowEffPct > 40.5 {
				t.Fatalf("alpha flow_eff_pct = %v, want 40.0 (800/(800+600+600))", tr.FlowEffPct)
			}
			if tr.FirstRoundFindingPct == nil || *tr.FirstRoundFindingPct < 79.5 || *tr.FirstRoundFindingPct > 80.5 {
				t.Fatalf("alpha first_round_finding_pct = %v, want 80.0 (4/5)", tr.FirstRoundFindingPct)
			}
			if tr.GuessesKeptPct == nil || *tr.GuessesKeptPct < 83.0 || *tr.GuessesKeptPct > 83.7 {
				t.Fatalf("alpha guesses_kept_pct = %v, want 83.33 (5/6)", tr.GuessesKeptPct)
			}
			if len(tr.WeeklyDone) != 7 || tr.WeeklySum < 1 {
				t.Fatalf("alpha weekly_done = %v (sum %d), want len 7 and sum >= 1", tr.WeeklyDone, tr.WeeklySum)
			}
		}
		if tr.ID == "beta" && tr.Project == "z-nile" && tr.ListUSD != nil {
			t.Fatalf("beta had no CLI-reported list_usd; must be null, got %v", *tr.ListUSD)
		}
	}

	// 5. O_NOFOLLOW symlink refusal on <liveDir>/flow.json with zero path leak.
	flowPath := filepath.Join(fx.liveDir, "flow.json")
	targetPath := filepath.Join(fx.liveDir, "real-flow.json")
	if err := os.Rename(flowPath, targetPath); err != nil {
		t.Fatalf("rename flow.json: %v", err)
	}
	if err := os.Symlink(targetPath, flowPath); err != nil {
		t.Fatalf("symlink flow.json: %v", err)
	}
	respSym, bodySym := doHTTP(t, http.MethodGet, "http://"+addr+"/api/flow", addr, "http://"+addr, "same-origin", "", "", "")
	if respSym.StatusCode != http.StatusOK || !strings.Contains(bodySym, `"state":"unreadable"`) {
		t.Fatalf("symlink flow.json = %d %s, want 200 state=unreadable", respSym.StatusCode, bodySym)
	}
	if strings.Contains(bodySym, fx.liveDir) || strings.Contains(bodySym, fx.repoRoot) {
		t.Fatalf("unreadable /api/flow leaked filesystem path: %s", bodySym)
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestAC3_OnDemandUnclippedItemReaderAndDiffs(t *testing.T) {
	fx := setupFixture(t)

	// f0010: long (>10 KiB) Design, digest-pinned non-.spec.luau acceptance file, guesses, review/refute, rework, attachment.
	longPara := strings.Repeat("Unclipped design sentence proving zero truncation across the full reader. ", 160)
	itemDir := filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0010")
	helperV1 := "package helper_test\n// helper version 1\n"
	checkV1 := "#!/usr/bin/env bash\n# digest=" + sha256Hex(helperV1) + "\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nA=\"$HERE/.trackers/z-nile/issues/f0010/acceptance\"\ncheck \"AC1: f0010 passes\" true\nfinish\n"
	writeFile(t, filepath.Join(itemDir, "f0010.md"),
		makeIssueDoc("f0010", "feature", "Long unclipped item", "long-unclipped", "alpha", "R0010", "", "ready", "risky", "prepared-a-b-c", false,
			"Line one of design.\n\n"+longPara+"\n\nSENTINEL_END_MARKER"), 0o644)
	writeFile(t, filepath.Join(itemDir, "check.sh"), checkV1, 0o755)
	writeFile(t, filepath.Join(itemDir, "acceptance/helper_test.go"), helperV1, 0o644)
	writeFile(t, filepath.Join(itemDir, "guesses.md"),
		"# guesses\n- G1 (design, 2026-12-01): Choice one Chose: Option A Why: simpler\n", 0o644)
	writeFile(t, filepath.Join(itemDir, "design-review-001.md"),
		"# Design review 001\n\n## Findings\n- F1 (medium): Check boundary.\n\n## Verdict\nrevise\n", 0o644)
	writeFile(t, filepath.Join(itemDir, "design-refute-001.md"),
		"# Design refute 001\n\n- F1: fixed: tightened boundary; consequences: none\n", 0o644)
	writeFile(t, filepath.Join(itemDir, "rework.md"),
		"# rework\n\n## W1 (design, 2026-12-05T09:00:00Z)\n- guess: G1\n- rejected: "+strings.Repeat("e", 64)+"\n- owner: Clarify edge case\n", 0o644)
	writeFile(t, filepath.Join(itemDir, "attachments/sketch.png"), "PNGDATA", 0o644)

	// f0011: unapproved (diff.state == "none") WITH tampered <script> SVG explainer -> must fail closed (Valid: false).
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0011/f0011.md"),
		makeIssueDoc("f0011", "feature", "Never approved", "never-approved", "alpha", "R0010", "f0010", "ready", "normal", "prepared-d-e-f", false, "Fresh design."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0011/check.sh"), makeCheckSh("f0011"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0011/explainer.html"), validExplainerHTML("f0011", strings.Repeat("a", 64), true), 0o644)

	// f0012: corrupt approval.md -> diff.state == "unknown".
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0012/f0012.md"),
		makeIssueDoc("f0012", "feature", "Corrupt approval", "corrupt-approval", "alpha", "", "", "ready", "normal", "prepared-g-h-i", false, "Corrupt approval design."), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0012/check.sh"), makeCheckSh("f0012"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0012/approval.md"), "not-a-valid-approval-tsv\n", 0o644)

	// R0010: backlog raft holding [f0010, f0011] for GET /api/item/R0010.
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/R0010/R0010.md"),
		"---\nid: R0010\ntype: feature\ntitle: Reader raft\nslug: reader-raft\nsingle: false\nissues: [f0010, f0011]\ntributary: alpha\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# R0010: Reader raft\n\n## Theme\nCohesive reader raft theme.\n\n## Order & dependencies\n1. f0010\n2. f0011\n\n## Interfaces\nShared reader API.\n", 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/R0010/check.sh"), makeCheckSh("R0010"), 0o755)

	mustGit(t, fx.repoRoot, fx.baseEnv, "add", "-A")
	mustGit(t, fx.repoRoot, fx.baseEnv, "commit", "-q", "-m", "seed item reader fixture")
	mustGit(t, fx.repoRoot, fx.baseEnv, "push", "-q", "-u", "origin", "main")

	// Compute f0010 contract hash via zn item --json, then commit valid explainer.html + approval.md matching that hash.
	out1, stderr1, code1 := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "item", "f0010", "--json")
	if code1 != 0 {
		t.Fatalf("zn item f0010 --json failed (%d):\n%s", code1, stderr1)
	}
	var itemBefore struct {
		ContractHash string `json:"contract_hash"`
		Diff         struct {
			State string `json:"state"`
		} `json:"diff"`
	}
	if err := json.Unmarshal([]byte(out1), &itemBefore); err != nil {
		t.Fatalf("decode zn item output: %v\n%s", err, out1)
	}
	if len(itemBefore.ContractHash) != 64 || itemBefore.Diff.State != "none" {
		t.Fatalf("expected 64-hex contract_hash and diff.state=none before approval, got %+v", itemBefore)
	}
	h := itemBefore.ContractHash
	writeFile(t, filepath.Join(itemDir, "explainer.html"), validExplainerHTML("f0010", h, false), 0o644)
	writeFile(t, filepath.Join(itemDir, "approval.md"),
		fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-12-08T10:00:00Z\tOwner Test\t%s\tdesign=%s\n", h, h), 0o644)
	mustGit(t, fx.repoRoot, fx.baseEnv, "add", "-A")
	mustGit(t, fx.repoRoot, fx.baseEnv, "commit", "-q", "-m", "tracker: approve f0010")
	mustGit(t, fx.repoRoot, fx.baseEnv, "push", "-q", "origin", "main")

	// Right after approval: diff.state must be "unchanged".
	outUnch, _, codeUnch := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "item", "f0010", "--json")
	if codeUnch != 0 || !strings.Contains(outUnch, `"state":"unchanged"`) {
		t.Fatalf("expected diff.state=unchanged right after approval, got (%d): %s", codeUnch, outUnch)
	}

	// Simulate backlog -> active move rewriting check.sh /issues/f0010 -> /issues/active/f0010: MUST remain unchanged (zero spurious diff).
	activeDir := filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/active/f0010")
	if err := os.MkdirAll(filepath.Dir(activeDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(itemDir, activeDir); err != nil {
		t.Fatal(err)
	}
	checkActive := strings.ReplaceAll(checkV1, "/issues/f0010", "/issues/active/f0010")
	writeFile(t, filepath.Join(activeDir, "check.sh"), checkActive, 0o755)
	mustGit(t, fx.repoRoot, fx.baseEnv, "add", "-A")
	mustGit(t, fx.repoRoot, fx.baseEnv, "commit", "-q", "-m", "tracker: ready R0010")
	mustGit(t, fx.repoRoot, fx.baseEnv, "push", "-q", "origin", "main")

	outMoved, _, codeMoved := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "item", "f0010", "--json")
	if codeMoved != 0 || !strings.Contains(outMoved, `"state":"unchanged"`) {
		t.Fatalf("backlog->active check.sh path rewrite must remain diff.state=unchanged, got (%d): %s", codeMoved, outMoved)
	}

	// Now edit Design + guesses.md + digest-pinned non-.spec.luau acceptance/helper_test.go + check.sh digest.
	helperV2 := "package helper_test\n// helper version 2 post-approval\n"
	checkV2 := strings.ReplaceAll(checkActive, sha256Hex(helperV1), sha256Hex(helperV2))
	writeFile(t, filepath.Join(activeDir, "f0010.md"),
		makeIssueDoc("f0010", "feature", "Long unclipped item", "long-unclipped", "alpha", "R0010", "", "ready", "risky", "active-a-b-c", false,
			"Line one of design.\nADDED_POST_APPROVAL_RULE\n\n"+longPara+"\n\nSENTINEL_END_MARKER"), 0o644)
	writeFile(t, filepath.Join(activeDir, "guesses.md"),
		"# guesses\n- G1 (design, 2026-12-01): Choice one Chose: Option A Why: simpler\n- G2 (build, 2026-12-09): Post-code guess Chose: Option B Why: faster\n", 0o644)
	writeFile(t, filepath.Join(activeDir, "acceptance/helper_test.go"), helperV2, 0o644)
	writeFile(t, filepath.Join(activeDir, "check.sh"), checkV2, 0o755)
	mustGit(t, fx.repoRoot, fx.baseEnv, "add", "-A")
	mustGit(t, fx.repoRoot, fx.baseEnv, "commit", "-q", "-m", "post-approval edit on f0010")
	mustGit(t, fx.repoRoot, fx.baseEnv, "push", "-q", "origin", "main")

	// CLI refusal checks: missing -> exit 4, bad id -> exit 2.
	if _, _, code := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "item", "f9999", "--json"); code != 4 {
		t.Fatalf("zn item f9999 exit = %d, want 4", code)
	}
	if _, _, code := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "item", "../etc/passwd", "--json"); code != 2 {
		t.Fatalf("zn item invalid id exit = %d, want 2", code)
	}

	// Refresh live approvals.json so GET /api/approvals surfaces ticket.diff.
	if _, stderr, code := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "sync"); code != 0 {
		t.Fatalf("zn sync failed (%d):\n%s", code, stderr)
	}

	addr, _, _, stop := startDaemon(t, fx)
	defer stop()

	// HTTP guards: 400 invalid/traversal, 404 missing, 405 POST.
	for _, badPath := range []string{"/api/item/", "/api/item/bad", "/api/item/f0010/extra"} {
		resp, _ := doHTTP(t, http.MethodGet, "http://"+addr+badPath, addr, "http://"+addr, "same-origin", "", "", "")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("GET %s = %d, want 400", badPath, resp.StatusCode)
		}
	}
	resp404, _ := doHTTP(t, http.MethodGet, "http://"+addr+"/api/item/f9999", addr, "http://"+addr, "same-origin", "", "", "")
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /api/item/f9999 = %d, want 404", resp404.StatusCode)
	}
	resp405, _ := doHTTP(t, http.MethodPost, "http://"+addr+"/api/item/f0010", addr, "http://"+addr, "same-origin", "", "", "{}")
	if resp405.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/item/f0010 = %d, want 405", resp405.StatusCode)
	}

	// Valid GET /api/item/f0010 + ETag/304.
	resp, body := doHTTP(t, http.MethodGet, "http://"+addr+"/api/item/f0010", addr, "http://"+addr, "same-origin", "", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/item/f0010 = %d: %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, "SENTINEL_END_MARKER") {
		t.Fatalf("GET /api/item/f0010 truncated Design section (missing SENTINEL_END_MARKER)")
	}
	if strings.Contains(body, fx.repoRoot) {
		t.Fatalf("GET /api/item/f0010 leaked host repo path")
	}
	if etag := resp.Header.Get("ETag"); etag != "" {
		r304, _ := doHTTP(t, http.MethodGet, "http://"+addr+"/api/item/f0010", addr, "http://"+addr, "same-origin", "", etag, "")
		if r304.StatusCode != http.StatusNotModified {
			t.Fatalf("GET /api/item/f0010 ETag = %d, want 304", r304.StatusCode)
		}
	}

	var got struct {
		ID          string                           `json:"id"`
		Sections    []struct{ Heading, Body string } `json:"sections"`
		Explainer   *struct{ Valid bool }            `json:"explainer"`
		Guesses     []struct{ ID string }            `json:"guesses"`
		Reviews     []struct{ Name, Body string }    `json:"reviews"`
		Rework      []struct{ ID string }            `json:"rework"`
		Attachments []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"attachments"`
		Provenance []struct{ Event string } `json:"provenance"`
		Diff       struct {
			State      string `json:"state"`
			BaseCommit string `json:"base_commit"`
			AddedLines int    `json:"added_lines"`
			Sections   []struct {
				Part    string `json:"part"`
				Heading string `json:"heading"`
				Changed bool   `json:"changed"`
				Lines   []struct {
					Kind string `json:"kind"`
					Text string `json:"text"`
				} `json:"lines"`
			} `json:"sections"`
		} `json:"diff"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode item: %v", err)
	}
	if got.Explainer == nil || !got.Explainer.Valid {
		t.Fatalf("expected valid explainer view on f0010, got %+v", got.Explainer)
	}
	if len(got.Guesses) != 2 || len(got.Reviews) < 2 || len(got.Rework) != 1 || len(got.Attachments) != 1 || got.Attachments[0].Name != "sketch.png" || got.Attachments[0].Kind != "image" {
		t.Fatalf("unexpected item detail payload: guesses=%d reviews=%d rework=%d attachments=%+v", len(got.Guesses), len(got.Reviews), len(got.Rework), got.Attachments)
	}
	if len(got.Provenance) == 0 {
		t.Fatalf("expected non-empty provenance rows")
	}
	if got.Diff.State != "changed" || got.Diff.BaseCommit == "" || got.Diff.AddedLines < 3 {
		t.Fatalf("expected structured post-approval diff with state=changed (never unknown for digest-pinned .go acceptance), got %+v", got.Diff)
	}
	foundDesign, foundCheckSh, foundGoSpec := false, false, false
	for _, sec := range got.Diff.Sections {
		if sec.Heading == "Design" && sec.Changed {
			for _, ln := range sec.Lines {
				if ln.Kind == "add" && strings.Contains(ln.Text, "ADDED_POST_APPROVAL_RULE") {
					foundDesign = true
				}
			}
		}
		if sec.Part == "check.sh" && sec.Changed {
			foundCheckSh = true
		}
		if strings.Contains(sec.Heading, "acceptance/helper_test.go") && sec.Changed {
			for _, ln := range sec.Lines {
				if ln.Kind == "add" && strings.Contains(ln.Text, "helper version 2") {
					foundGoSpec = true
				}
			}
		}
	}
	if !foundDesign || !foundCheckSh || !foundGoSpec {
		t.Fatalf("expected Design (%v), check.sh (%v), and acceptance/helper_test.go (%v) diff hunks, got %+v", foundDesign, foundCheckSh, foundGoSpec, got.Diff.Sections)
	}

	// Tampered SVG explainer on f0011 -> read-time SanitizeSVG fail-closed (explainer.valid == false) + diff.state == "none".
	resp11, body11 := doHTTP(t, http.MethodGet, "http://"+addr+"/api/item/f0011", addr, "http://"+addr, "same-origin", "", "", "")
	if resp11.StatusCode != http.StatusOK || !strings.Contains(body11, `"state":"none"`) || !strings.Contains(body11, `"attachments":[]`) || !strings.Contains(body11, `"valid":false`) {
		t.Fatalf("unexpected f0011 response (%d): %s", resp11.StatusCode, body11)
	}

	// Corrupt approval.md on f0012 -> diff.state == "unknown".
	resp12, body12 := doHTTP(t, http.MethodGet, "http://"+addr+"/api/item/f0012", addr, "http://"+addr, "same-origin", "", "", "")
	if resp12.StatusCode != http.StatusOK || !strings.Contains(body12, `"state":"unknown"`) {
		t.Fatalf("expected diff.state=unknown for corrupt approval.md f0012 (%d): %s", resp12.StatusCode, body12)
	}

	// GET /api/item/R0010 returns ordered raft members and sections.
	respR, bodyR := doHTTP(t, http.MethodGet, "http://"+addr+"/api/item/R0010", addr, "http://"+addr, "same-origin", "", "", "")
	if respR.StatusCode != http.StatusOK || !strings.Contains(bodyR, `"f0010"`) || !strings.Contains(bodyR, `"f0011"`) || !strings.Contains(bodyR, "Cohesive reader raft theme.") {
		t.Fatalf("unexpected GET /api/item/R0010 (%d): %s", respR.StatusCode, bodyR)
	}

	// GET /api/approvals carries ticket.diff for waiting ticket f0010.
	respAp, bodyAp := doHTTP(t, http.MethodGet, "http://"+addr+"/api/approvals", addr, "http://"+addr, "same-origin", "", "", "")
	if respAp.StatusCode != http.StatusOK || !strings.Contains(bodyAp, `"diff"`) || !strings.Contains(bodyAp, "ADDED_POST_APPROVAL_RULE") {
		t.Fatalf("expected GET /api/approvals to carry ticket.diff (%d): %s", respAp.StatusCode, bodyAp)
	}
}

func TestAC4_OwnerRaftEndpointPublishAndGuards(t *testing.T) {
	fx := setupFixture(t)

	// Seed 3 compatible prepared features in z-nile/alpha, 1 defect in alpha, 1 feature in beta,
	// 1 solo feature, 1 draft feature, 1 pickman prepared feature (cross-project), and 1 active raft R0040.
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0020/f0020.md"),
		makeIssueDoc("f0020", "feature", "First", "first", "alpha", "", "", "ready", "normal", "prepared-a-b-c", false, "D20"), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0020/check.sh"), makeCheckSh("f0020"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0021/f0021.md"),
		makeIssueDoc("f0021", "feature", "Second", "second", "alpha", "", "f0020", "ready", "normal", "prepared-d-e-f", false, "D21"), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0021/check.sh"), makeCheckSh("f0021"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0022/f0022.md"),
		makeIssueDoc("f0022", "feature", "Third", "third", "alpha", "", "f0021", "ready", "normal", "prepared-g-h-i", false, "D22"), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0022/check.sh"), makeCheckSh("f0022"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/d0023/d0023.md"),
		makeIssueDoc("d0023", "defect", "Wrong type", "wrong-type", "alpha", "", "", "ready", "normal", "prepared-j-k-l", false, "D23"), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/d0023/check.sh"), makeCheckSh("d0023"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0024/f0024.md"),
		makeIssueDoc("f0024", "feature", "Wrong trib", "wrong-trib", "beta", "", "", "ready", "normal", "prepared-m-n-o", false, "D24"), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0024/check.sh"), makeCheckSh("f0024"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0025/f0025.md"),
		makeIssueDoc("f0025", "feature", "Solo one", "solo-one", "alpha", "", "", "ready", "normal", "prepared-p-q-r", true, "D25"), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0025/check.sh"), makeCheckSh("f0025"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0026/f0026.md"),
		makeIssueDoc("f0026", "feature", "Draft one", "draft-one", "alpha", "", "", "draft", "normal", "new-s-t-u", false, "D26"), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0026/check.sh"), makeCheckSh("f0026"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/pickman/issues/f0027/f0027.md"),
		makeIssueDoc("f0027", "feature", "Other project", "other-project", "maze", "", "", "ready", "normal", "prepared-v-w-x", false, "D27"), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/pickman/issues/f0027/check.sh"), makeCheckSh("f0027"), 0o755)

	// Active raft R0040 holding active issue c0041 for op:"stop" and active-raft fold/unfold refusal.
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/active/R0040/R0040.md"),
		"---\nid: R0040\ntype: chore\ntitle: Active raft\nslug: active-raft\nsingle: true\nissues: [c0041]\ntributary: alpha\ndesign: ready\ncreated: 2026-12-01\nstatus: active-red-fox-oak\n---\n# R0040: Active raft\n", 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/active/R0040/check.sh"), makeCheckSh("R0040"), 0o755)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/active/c0041/c0041.md"),
		makeIssueDoc("c0041", "chore", "Active member", "active-member", "alpha", "R0040", "", "ready", "normal", "active-red-fox-oak", false, "D41"), 0o644)
	writeFile(t, filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/active/c0041/check.sh"), makeCheckSh("c0041"), 0o755)

	mustGit(t, fx.repoRoot, fx.baseEnv, "add", "-A")
	mustGit(t, fx.repoRoot, fx.baseEnv, "commit", "-q", "-m", "seed raft endpoint fixture")
	mustGit(t, fx.repoRoot, fx.baseEnv, "push", "-q", "-u", "origin", "main")

	shaBefore := originHeadSHA(t, fx)

	// 1. Agent marker guard on --owner-raft CLI flags: exit 2 naming CLAUDECODE, origin/main unchanged.
	agentEnv := append(append([]string(nil), fx.baseEnv...), "CLAUDECODE=1")
	if _, stderr, code := runCmd(t, fx.repoRoot, agentEnv, fx.znBin, "new", "raft", "feature", "x", "f0020", "f0021", "--project", "z-nile", "--owner-raft"); code != 2 || !strings.Contains(stderr, "CLAUDECODE") {
		t.Fatalf("--owner-raft under CLAUDECODE exit = %d, want 2 naming CLAUDECODE (stderr: %s)", code, stderr)
	}
	if originHeadSHA(t, fx) != shaBefore {
		t.Fatalf("origin/main changed after CLAUDECODE refusal")
	}
	// Plain CLI new raft still refuses main checkout.
	if _, _, code := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "new", "raft", "feature", "x", "f0020", "f0021", "--project", "z-nile"); code == 0 {
		t.Fatalf("plain CLI new raft must still refuse main checkout")
	}

	// 2. PreToolUse boundcmd guard (zn guard-bash): refuses bare & wrapped --owner-raft, allows plain commands.
	for _, blocked := range []string{
		`{"tool_name":"Bash","tool_input":{"command":"./zn new raft feature x f0020 f0021 --owner-raft"}}`,
		`{"tool_name":"Bash","tool_input":{"command":"env FOO=1 ./zn fold R0040 f0022 --owner-raft"}}`,
		`{"tool_name":"Bash","tool_input":{"command":"./zn unfold R0040 f0020 --owner-raft"}}`,
		`{"tool_name":"Bash","tool_input":{"command":"./zn stop R0040 --owner-raft"}}`,
	} {
		cmd := exec.Command(fx.znBin, "guard-bash")
		cmd.Dir = fx.repoRoot
		cmd.Env = fx.baseEnv
		cmd.Stdin = strings.NewReader(blocked)
		out, _ := cmd.CombinedOutput()
		if !strings.Contains(string(out), `"permissionDecision":"deny"`) && !strings.Contains(string(out), "only the person records an approval") {
			t.Fatalf("guard-bash must refuse %s, got: %s", blocked, string(out))
		}
	}
	for _, allowed := range []string{
		`{"tool_name":"Bash","tool_input":{"command":"./zn new raft feature x f0020 f0021"}}`,
		`{"tool_name":"Bash","tool_input":{"command":"./zn fold R0040 f0022"}}`,
		`{"tool_name":"Bash","tool_input":{"command":"./zn unfold R0040 f0020"}}`,
		`{"tool_name":"Bash","tool_input":{"command":"./zn stop R0040"}}`,
	} {
		cmd := exec.Command(fx.znBin, "guard-bash")
		cmd.Dir = fx.repoRoot
		cmd.Env = fx.baseEnv
		cmd.Stdin = strings.NewReader(allowed)
		out, err := cmd.CombinedOutput()
		if err != nil || strings.Contains(string(out), `"permissionDecision":"deny"`) {
			t.Fatalf("guard-bash must allow plain %s, got err=%v out=%s", allowed, err, string(out))
		}
	}

	// 3. Non-vacuous unit verification for ValidateRaftDoc + ValidateProvenance + ValidateMovedDoc (and ItemPath/Allowed rejecting /retired/) and dispatch backlog-raft chain.
	if out, stderr, code := runCmd(t, fx.goRoot, fx.buildEnv, "go", "test", "-v", "-count=1", "-run", "TestOwnerRaftGuard", "./internal/publish", "./internal/cmd/stateutil"); code != 0 || strings.Contains(out+stderr, "no tests to run") || !strings.Contains(out, "PASS") {
		t.Fatalf("negative owner-raft publish guard tests failed or ran vacuously (%d):\n%s\n%s", code, out, stderr)
	}
	if out, stderr, code := runCmd(t, fx.goRoot, fx.buildEnv, "go", "test", "-v", "-count=1", "-run", "TestDispatchBacklogRaftChain", "./internal/dispatch", "./internal/modelstep"); code != 0 || strings.Contains(out+stderr, "no tests to run") || !strings.Contains(out, "PASS") {
		t.Fatalf("dispatch backlog-raft chain unit tests failed or ran vacuously (%d):\n%s\n%s", code, out, stderr)
	}

	addr, _, tok, stop := startDaemon(t, fx)
	defer stop()
	u := "http://" + addr + "/api/raft"

	// 4. HTTP security guards on POST /api/raft (405, 403, 401, 413, 400).
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		resp, _ := doHTTP(t, m, u, addr, "http://"+addr, "same-origin", tok, "", "")
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s /api/raft = %d, want 405", m, resp.StatusCode)
		}
	}
	if resp, _ := doHTTP(t, http.MethodPost, u, "evil.example:80", "http://"+addr, "same-origin", tok, "", `{}`); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad Host = %d, want 403", resp.StatusCode)
	}
	if resp, _ := doHTTP(t, http.MethodPost, u, addr, "http://evil.example", "same-origin", tok, "", `{}`); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad Origin = %d, want 403", resp.StatusCode)
	}
	if resp, _ := doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "cross-site", tok, "", `{}`); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad Sec-Fetch-Site = %d, want 403", resp.StatusCode)
	}
	if resp, body := doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", "00", "", `{"op":"stop","raft":"R0040"}`); resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "./zn app --owner") {
		t.Fatalf("bad token = %d body=%q, want 401 naming ./zn app --owner", resp.StatusCode, body)
	}
	oversize := `{"op":"new","title":"` + strings.Repeat("a", 70*1024) + `","issues":["f0020","f0021"]}`
	if resp, _ := doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "", oversize); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize body = %d, want 413", resp.StatusCode)
	}
	if resp, _ := doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "", `{"op":"recombine","raft":"R0040"}`); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("disallowed op recombine = %d, want 400", resp.StatusCode)
	}
	if resp, _ := doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "", `{"op":"stop","raft":"R0040","extra":1}`); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown JSON field = %d, want 400", resp.StatusCode)
	}

	// 5. Domain refusals (409 Conflict) with origin/main SHA unchanged after every refusal.
	for name, tc := range map[string]struct{ payload, wantSubstr string }{
		"mixed type":    {`{"op":"new","issues":["f0020","d0023"]}`, "one type"},
		"mixed trib":    {`{"op":"new","issues":["f0020","f0024"]}`, "one tributary"},
		"mixed project": {`{"op":"new","issues":["f0020","f0027"]}`, "one project"},
		"solo":          {`{"op":"new","issues":["f0020","f0025"]}`, "solo"},
		"draft":         {`{"op":"new","issues":["f0020","f0026"]}`, "prepared"},
		"active fold":   {`{"op":"fold","raft":"R0040","issues":["f0020"]}`, "./zn stop R0040"},
		"active unfold": {`{"op":"unfold","raft":"R0040","issues":["c0041"]}`, "./zn stop R0040"},
	} {
		resp, body := doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "", tc.payload)
		if resp.StatusCode != http.StatusConflict || !strings.Contains(body, tc.wantSubstr) {
			t.Fatalf("%s = %d (%s), want 409 containing %q", name, resp.StatusCode, body, tc.wantSubstr)
		}
		if originHeadSHA(t, fx) != shaBefore {
			t.Fatalf("origin/main SHA changed after %s 409 refusal", name)
		}
	}

	// 6. POST /api/raft op:"new" (reverse order [f0021, f0020] -> topological [f0020, f0021]), rafted provenance, flow.json refresh, clean audit.
	resp, body := doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "", `{"op":"new","issues":["f0021","f0020"]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/raft new = %d: %s", resp.StatusCode, body)
	}
	if resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unexpected headers: Cache-Control=%q ACAO=%q", resp.Header.Get("Cache-Control"), resp.Header.Get("Access-Control-Allow-Origin"))
	}
	var newResp struct {
		OK      bool     `json:"ok"`
		Raft    string   `json:"raft"`
		Members []string `json:"members"`
	}
	if err := json.Unmarshal([]byte(body), &newResp); err != nil || !newResp.OK || !strings.HasPrefix(newResp.Raft, "R") {
		t.Fatalf("unexpected new resp: %s", body)
	}
	if strings.Join(newResp.Members, ",") != "f0020,f0021" {
		t.Fatalf("expected topological order [f0020, f0021], got %v", newResp.Members)
	}
	raftDoc, err := os.ReadFile(filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts", newResp.Raft, newResp.Raft+".md"))
	if err != nil || !strings.Contains(string(raftDoc), "design: draft") || !strings.Contains(string(raftDoc), "grouped: [") {
		t.Fatalf("created multi-ticket raft must stay design: draft with grouped:, err=%v doc:\n%s", err, string(raftDoc))
	}
	for _, mid := range []string{"f0020", "f0021"} {
		prov, perr := os.ReadFile(filepath.Join(fx.repoRoot, ".trackers/z-nile/issues", mid, "provenance.md"))
		if perr != nil || !strings.Contains(string(prov), "\trafted\t") || !strings.Contains(string(prov), "raft="+newResp.Raft) {
			t.Fatalf("%s missing rafted provenance row: err=%v content=%q", mid, perr, string(prov))
		}
	}
	flowRaw, ferr := os.ReadFile(filepath.Join(fx.liveDir, "flow.json"))
	if ferr != nil || !strings.Contains(string(flowRaw), newResp.Raft) {
		t.Fatalf("flow.json not refreshed after POST /api/raft new: err=%v", ferr)
	}
	if auditOut, auditErr, code := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "audit"); code != 0 || strings.Contains(auditOut+auditErr, "orphan-raft") {
		t.Fatalf("zn audit after new failed (%d):\n%s\n%s", code, auditOut, auditErr)
	}

	// 7. POST /api/raft op:"fold" adding f0022.
	resp, body = doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "",
		fmt.Sprintf(`{"op":"fold","raft":%q,"issues":["f0022"]}`, newResp.Raft))
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "f0022") {
		t.Fatalf("POST /api/raft fold = %d: %s", resp.StatusCode, body)
	}
	if prov22, perr := os.ReadFile(filepath.Join(fx.repoRoot, ".trackers/z-nile/issues/f0022/provenance.md")); perr != nil || !strings.Contains(string(prov22), "raft="+newResp.Raft) {
		t.Fatalf("f0022 missing rafted provenance row: err=%v content=%q", perr, string(prov22))
	}

	// 8. POST /api/raft op:"unfold": 3->2 keeps draft raft, then 2->1 auto-unbundles last member & retires raft cleanly (zero orphan-raft).
	resp, body = doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "",
		fmt.Sprintf(`{"op":"unfold","raft":%q,"issues":["f0022"]}`, newResp.Raft))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/raft unfold 3->2 = %d: %s", resp.StatusCode, body)
	}
	resp, body = doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "",
		fmt.Sprintf(`{"op":"unfold","raft":%q,"issues":["f0021"]}`, newResp.Raft))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/raft unfold 2->1 auto-unbundle = %d: %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, "f0020") || !strings.Contains(body, "f0021") {
		t.Fatalf("2->1 auto-unbundle must report both removed members, got: %s", body)
	}
	for _, mid := range []string{"f0020", "f0021"} {
		raw, rerr := os.ReadFile(filepath.Join(fx.repoRoot, ".trackers/z-nile/issues", mid, mid+".md"))
		if rerr != nil || strings.Contains(string(raw), "raft: "+newResp.Raft) {
			t.Fatalf("%s still holds raft %s after 2->1 auto-unbundle", mid, newResp.Raft)
		}
	}
	retiredDoc, rerr := os.ReadFile(filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/retired", newResp.Raft, newResp.Raft+".md"))
	if rerr != nil || !strings.Contains(string(retiredDoc), "retired: unbundled") {
		t.Fatalf("emptied backlog raft must move to rafts/retired/%s with retired: unbundled; err=%v doc=%s", newResp.Raft, rerr, string(retiredDoc))
	}
	if auditOut, auditErr, code := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "audit"); code != 0 || strings.Contains(auditOut+auditErr, "orphan-raft") || strings.Contains(auditOut+auditErr, "closed-not-backlog") {
		t.Fatalf("zn audit after auto-unbundle retirement failed (%d):\n%s\n%s", code, auditOut, auditErr)
	}
	// Retired raft must be invisible to zn status and never block CheckSingleReady for its former members (F1).
	if stOut, stErr, stCode := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "status"); stCode != 0 || strings.Contains(stOut, newResp.Raft) {
		t.Fatalf("retired raft %s must not appear in zn status (%d):\n%s\n%s", newResp.Raft, stCode, stOut, stErr)
	}
	if stOut, stErr, stCode := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "status", newResp.Raft); stCode == 0 || !strings.Contains(stOut+stErr, "not on origin/main") {
		t.Fatalf("zn status %s on retired raft must fail with not on origin/main, got (%d): %s %s", newResp.Raft, stCode, stOut, stErr)
	}
	if rdyOut, rdyErr, rdyCode := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "ready", "f0020", "--dry-run"); strings.Contains(rdyOut+rdyErr, newResp.Raft) || strings.Contains(rdyOut+rdyErr, "z-raft is grouping it") {
		t.Fatalf("retired raft %s must not block ready f0020 (%d): %s %s", newResp.Raft, rdyCode, rdyOut, rdyErr)
	}

	// 9. Downstream z-raft continuation (F2): both unnamed and named zn work next pick the browser-created raft,
	// dispatch --dry-run picks z-raft, and lowercase ./zn worktree raft-<lower(id)> supports status preparing + fold/unfold.
	resp, body = doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "", `{"op":"new","issues":["f0020","f0021"]}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second POST /api/raft new = %d: %s", resp.StatusCode, body)
	}
	var r2Resp struct {
		Raft string `json:"raft"`
	}
	_ = json.Unmarshal([]byte(body), &r2Resp)
	if wkOut, wkErr, wkCode := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "work", "next"); wkCode != 0 || !strings.Contains(wkOut, r2Resp.Raft) || !strings.Contains(wkOut, "raft") {
		t.Fatalf("unnamed zn work next must pick browser-created %s for rafting, got (%d): %s %s", r2Resp.Raft, wkCode, wkOut, wkErr)
	}
	if wkOut, wkErr, wkCode := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "work", "next", r2Resp.Raft); wkCode != 0 || !strings.Contains(wkOut, r2Resp.Raft) || !strings.Contains(wkOut, "raft") {
		t.Fatalf("named zn work next %s must pick rafting, got (%d): %s %s", r2Resp.Raft, wkCode, wkOut, wkErr)
	}
	if dispOut, dispErr, dispCode := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "dispatch", "--dry-run", r2Resp.Raft); dispCode != 0 || !strings.Contains(dispOut+dispErr, "z-raft") {
		t.Fatalf("dispatch --dry-run %s must pick z-raft (not deadlock on new), got (%d): %s %s", r2Resp.Raft, dispCode, dispOut, dispErr)
	}
	wtName := "raft-" + strings.ToLower(r2Resp.Raft)
	wtOut, wtErr, wtCode := runCmd(t, fx.repoRoot, fx.baseEnv, fx.znBin, "worktree", wtName)
	if wtCode != 0 {
		t.Fatalf("zn worktree %s failed (%d): %s %s", wtName, wtCode, wtOut, wtErr)
	}
	wtDir := strings.TrimSpace(wtOut)
	if _, stderr, code := runCmd(t, wtDir, fx.baseEnv, fx.znBin, "status", r2Resp.Raft, "preparing"); code != 0 {
		t.Fatalf("status %s preparing failed (%d): %s", r2Resp.Raft, code, stderr)
	}
	if _, stderr, code := runCmd(t, wtDir, fx.baseEnv, fx.znBin, "fold", r2Resp.Raft, "f0022"); code != 0 {
		t.Fatalf("worktree fold %s f0022 failed (%d): %s", r2Resp.Raft, code, stderr)
	}
	if _, stderr, code := runCmd(t, wtDir, fx.baseEnv, fx.znBin, "unfold", r2Resp.Raft, "f0022"); code != 0 {
		t.Fatalf("worktree unfold %s f0022 failed (%d): %s", r2Resp.Raft, code, stderr)
	}
	mustGit(t, fx.repoRoot, fx.baseEnv, "worktree", "remove", "--force", wtDir)

	// 10. POST /api/raft op:"stop" on active raft R0040 -> moves back to backlog prepared; second stop -> 409.
	resp, body = doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "", `{"op":"stop","raft":"R0040"}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"stopped":true`) {
		t.Fatalf("POST /api/raft stop R0040 = %d: %s", resp.StatusCode, body)
	}
	if _, err := os.Stat(filepath.Join(fx.repoRoot, ".trackers/z-nile/rafts/R0040/R0040.md")); err != nil {
		t.Fatalf("stopped R0040 not moved back to backlog: %v", err)
	}
	if resp, _ := doHTTP(t, http.MethodPost, u, addr, "http://"+addr, "same-origin", tok, "", `{"op":"stop","raft":"R0040"}`); resp.StatusCode != http.StatusConflict {
		t.Fatalf("stop backlog raft = %d, want 409", resp.StatusCode)
	}
	if st := mustGit(t, fx.repoRoot, fx.baseEnv, "status", "--porcelain"); st != "" {
		t.Fatalf("main checkout dirty after /api/raft ops:\n%s", st)
	}
}
