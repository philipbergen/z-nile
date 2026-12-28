package f0562_acceptance_test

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

func goModuleRootAC2(t *testing.T) string {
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

func cleanPathAC2(stubs string) string {
	var kept []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.ToSlash(filepath.Clean(p))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, p)
	}
	if stubs != "" {
		return stubs + string(os.PathListSeparator) + strings.Join(kept, string(os.PathListSeparator))
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func fxEnvAC2(tmp, znBin, znliveBin, stateDir, repoDir, stubs string, extra map[string]string) []string {
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_APPROVE_SESSION": true, "ZN_APPROVE_RUN": true,
		"ZN_APPROVE_NO_DONE": true, "ZN_HEADLESS": true, "ZN_WORKER": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true,
		"ZN_LIVE": true, "ZN_LIVE_DIR": true, "ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true,
		"ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true, "ZN_TOP": true, "ZN_CWD": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"PICKMAN_PUBLISH": true, "PICKMAN_FENCE_SPECS": true, "PICKMAN_TEST_FENCE": true,
		"PICKMAN_DONE_GATE": true, "PICKMAN_PREFLIGHT": true, "PICKMAN_WATCH_NET": true, "GATE_LOG": true, "AC_LIST": true,
		"PATH": true,
	}
	out := make([]string, 0, len(os.Environ())+16)
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") || strings.HasPrefix(k, "GIT_CONFIG_") || strings.HasPrefix(k, "PICKMAN_FENCE_") || strings.HasPrefix(k, "ANTIGRAVITY_") || k == "ZN_CLI" {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"PATH="+cleanPathAC2(stubs),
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
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_PREFLIGHT=0",
		"PICKMAN_TEST_FENCE="+tmp,
	)
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func runCmdAC2(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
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

func mustCmdAC2(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	so, se, code := runCmdAC2(t, dir, env, name, args...)
	if code != 0 {
		t.Fatalf("%s %v in %s failed (%d):\nstdout:\n%s\nstderr:\n%s", name, args, dir, code, so, se)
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
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", route, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var parsed map[string]any
	_ = json.Unmarshal(body, &parsed)
	return resp.StatusCode, parsed, string(body)
}

func getApprovalsAC2(t *testing.T, addr string) map[string]any {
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

func findTicketAndRaftAC2(ap map[string]any, ticketID string) (map[string]any, map[string]any) {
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
				if tk["id"] == ticketID {
					return tk, rm
				}
			}
		}
	}
	return nil, nil
}

func extractContractHashAC2(t *testing.T, explainOut string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^contract ([0-9a-f]{64})$`)
	m := re.FindStringSubmatch(explainOut)
	if m == nil {
		t.Fatalf("explain output missing 'contract <64 hex>':\n%s", explainOut)
	}
	return m[1]
}

func validExplainerAC2(id, hash, touchedPath string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="zn-contract" content="%s">
<title>%s explainer</title>
<style>body { font-family: sans-serif; }</style>
</head>
<body>
<section id="idea">
  <h2>The idea</h2>
  <p>Plain-English explanation for %s.</p>
</section>
<section id="before">
  <h2>Before</h2>
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><rect x="2" y="2" width="40" height="20"/><text x="6" y="16">before %s</text></svg>
</section>
<section id="changes">
  <h2>What changes where</h2>
  <ul>
    <li><code>%s</code>: updates behavior for %s.</li>
  </ul>
</section>
<section id="after">
  <h2>After</h2>
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><rect x="2" y="2" width="90" height="20"/><text x="6" y="16">after %s</text></svg>
</section>
<section id="choices">
  <h2>Choices</h2>
  <div class="choice">
    <h3>Headless validation</h3>
    <ul class="pros"><li>No browser popup or TTY prompt.</li></ul>
    <ul class="cons"><li>Requires committed explainer page.</li></ul>
  </div>
</section>
</body>
</html>
`, hash, id, id, id, touchedPath, id, id)
}

func issueDocAC2(id, slug, raft, status, touchedPath string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: Demo %s
slug: %s
raft: %s
depends_on: []
tributary: alpha
emergent: false
design: ready
risk: normal
size: 100
created: 2026-12-08
idea: challenged
status: %s
---

# %s: Demo %s

## Problem
- Demo problem for %s.

## Non-goals
- None.

## Solution
- Demo solution for %s.

## Design
Concrete design for %s.

### Touched modules
- `+"`%s`"+`

### Affected specs
- none

## Unknowns & experiments
- none

## Regression guard
Overrides: none

## Test plan
- check.sh :: AC1 -> AC1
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
`, id, id, slug, raft, status, id, id, id, id, id, touchedPath, id, id)
}

func TestAC2_WebApproveExplainerAndStagedAutoLand(t *testing.T) {
	goRoot := goModuleRootAC2(t)
	znileDir := filepath.Dir(goRoot)
	repoTop := filepath.Dir(znileDir)

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "b")
	stubsDir := filepath.Join(tmp, "stubs")
	bareDir := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	stateDir := filepath.Join(tmp, "d")
	sockDir := filepath.Join(tmp, "s")
	gateLog := filepath.Join(tmp, "gate.log")
	openTrapLog := filepath.Join(tmp, "open-trap.log")
	for _, d := range []string{binDir, stubsDir, bareDir, mainDir, stateDir, sockDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Trap open/xdg-open stubs: if --owner-apply ever launches an OS browser, this records and fails.
	trapBody := fmt.Sprintf("#!/usr/bin/env bash\necho \"OPENED:$*\" >> %q\nexit 99\n", openTrapLog)
	for _, name := range []string{"open", "xdg-open"} {
		writeFileAC2(t, filepath.Join(stubsDir, name), trapBody, 0o755)
	}
	assertNoBrowserOpened := func(where string) {
		t.Helper()
		if b, err := os.ReadFile(openTrapLog); err == nil && len(bytes.TrimSpace(b)) > 0 {
			t.Fatalf("%s: headless web approve must NEVER open an OS browser, saw:\n%s", where, string(b))
		}
	}
	gateCount := func() int {
		b, err := os.ReadFile(gateLog)
		if err != nil {
			return 0
		}
		n := 0
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			if strings.TrimSpace(line) != "" {
				n++
			}
		}
		return n
	}

	znBin := buildBinAC2(t, goRoot, binDir, "zn", "./cmd/zn")
	znliveBin := buildBinAC2(t, goRoot, binDir, "znlive", "./cmd/znlive")
	env := fxEnvAC2(tmp, znBin, znliveBin, stateDir, mainDir, stubsDir, map[string]string{
		"PICKMAN_DONE_GATE": "1",
		"GATE_LOG":          gateLog,
	})

	mustCmdAC2(t, bareDir, env, "git", "init", "--bare", "-q", "-b", "main")
	mustCmdAC2(t, mainDir, env, "git", "init", "-q", "-b", "main")
	mustCmdAC2(t, mainDir, env, "git", "config", "user.name", "Owner Test")
	mustCmdAC2(t, mainDir, env, "git", "config", "user.email", "f0562@example.invalid")
	mustCmdAC2(t, mainDir, env, "git", "remote", "add", "origin", bareDir)

	writeFileAC2(t, filepath.Join(mainDir, "zn"),
		"#!/usr/bin/env bash\nset -euo pipefail\ntop=\"$(cd \"$(dirname \"$0\")\" && pwd -P)\"\nZN_LAUNCHER_TOP=\"$top\" exec \""+znBin+"\" \"$@\"\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/next"),
		"issue 200 quiet-copper-falcon\nraft 200 quiet-copper-falcon\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/tributaries.toml"),
		"[[tributary]]\nname = \"alpha\"\ntitle = \"Alpha\"\npurpose = \"Test tributary\"\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/app/index.html"), "<!doctype html><title>z-nile app</title>", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/app/live.js"), "// live", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"),
		"#!/usr/bin/env bash\npickman_guarded() { echo \"unguarded\"; }\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/lib/ac.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\nZN_ROOT=\"$(git rev-parse --show-toplevel)\"\ncd \"$ZN_ROOT/z-nile\"\n_ac_fail=0\ncheck() {\n  local label=\"$1\"; shift\n  if [[ -n ${AC_LIST:-} ]]; then echo \"LIST  $label\"; return 0; fi\n  if \"$@\"; then echo \"PASS  $label\"; else echo \"FAIL  $label\"; _ac_fail=1; fi\n}\nfinish() { exit $_ac_fail; }\n", 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/check.sh"),
		"#!/usr/bin/env bash\nset -euo pipefail\nif [[ -n ${GATE_LOG:-} ]]; then echo \"gate: $*\" >> \"$GATE_LOG\"; fi\nexit 0\n", 0o755)
	for _, rel := range []string{
		"z-nile/templates/issue/doc.md",
		"z-nile/templates/issue/check.sh",
		"z-nile/templates/raft/doc.md",
		"z-nile/templates/raft/check.sh",
		"z-nile/templates/prompt.md",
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

	checkOK := "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\nfinish\n"
	guessOK := "# guesses\n- G1 (design, 2026-12-08): Pick approach Chose: A Why: simple\n"

	// c0001: backlog ticket initially MISSING explainer.html
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/c0001.md"),
		issueDocAC2("c0001", "backlog-one", "", "prepared-red-fox-oak", "z-nile/f1.txt"), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/check.sh"), checkOK, 0o755)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/guesses.md"), guessOK, 0o644)

	// c0002: preparing ticket whose design + explainer live in prep-prep-two worktree
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/c0002.md"),
		issueDocAC2("c0002", "prep-two", "", "preparing-blue-fox-oak", "z-nile/f2.txt"), 0o644)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0002/check.sh"), checkOK, 0o755)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/f1.txt"), "base\n", 0o644)
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/f2.txt"), "base\n", 0o644)

	mustCmdAC2(t, mainDir, env, "git", "add", "-A")
	mustCmdAC2(t, mainDir, env, "git", "commit", "-qm", "seed fixture")
	mustCmdAC2(t, mainDir, env, "git", "push", "-qu", "origin", "main")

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
	ptrPath := filepath.Join(stateDir, "socket")
	sockPath := ""
	ready := false
	for i := 0; i < 300; i++ {
		if raw, rerr := os.ReadFile(ptrPath); rerr == nil {
			if p := strings.TrimSpace(string(raw)); p != "" {
				if c, err := net.DialTimeout("unix", p, 100*time.Millisecond); err == nil {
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
		t.Fatalf("daemon socket not ready; stderr:\n%s", dErr.String())
	}

	rep := dialReqAC2(t, sockPath, map[string]any{
		"op":            "app",
		"proto":         1,
		"dir":           stateDir,
		"page":          filepath.Join(mainDir, "z-nile/app/index.html"),
		"owner":         true,
		"explicit_page": false,
		"owner_home":    os.Getenv("HOME"),
		"owner_path":    cleanPathAC2(stubsDir),
		"owner_env": []string{
			"ZN_GO_BIN=" + znBin,
			"ZN_PREBUILT_ZN=" + znBin,
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CEILING_DIRECTORIES=" + tmp,
			"GIT_ALLOW_PROTOCOL=file",
			"GIT_TERMINAL_PROMPT=0",
			"PICKMAN_DONE_GATE=1",
			"PICKMAN_WATCH_NET=off",
		"PICKMAN_PREFLIGHT=0",
		"PICKMAN_TEST_FENCE="+tmp,
			"GATE_LOG=" + gateLog,
		},
	})
	if ok, _ := rep["ok"].(bool); !ok {
		t.Fatalf("owner app mint failed: %v", rep)
	}
	addr, _ := rep["addr"].(string)
	tok, _ := rep["token"].(string)

	refreshFacts := func() map[string]any {
		t.Helper()
		mustCmdAC2(t, mainDir, env, znBin, "board", "-O")
		return getApprovalsAC2(t, addr)
	}

	// ---- 1. Backlog c0001 missing/invalid explainer -> 409, zero writes, no browser; valid -> 200 landed:false ----
	ap := refreshFacts()
	tk1, _ := findTicketAndRaftAC2(ap, "c0001")
	if tk1 == nil {
		t.Fatalf("c0001 missing from /api/approvals")
	}
	h1, _ := tk1["hash"].(string)
	exp1, _ := tk1["explainer"].(map[string]any)
	if exp1 == nil || exp1["valid"] != false {
		t.Fatalf("missing explainer on c0001 must surface explainer.valid=false, got %#v", exp1)
	}
	code, _, body := postJSONAC2(t, addr, "/api/approve", tok, map[string]any{"id": "c0001", "hash": h1})
	if code != http.StatusConflict || !strings.Contains(strings.ToLower(body), "explainer") {
		t.Fatalf("missing explainer POST /api/approve = %d (%s), want 409 naming explainer", code, body)
	}
	assertNoBrowserOpened("missing explainer")

	// Scripted/stale explainer on origin/main -> 409
	badHTML := strings.Replace(validExplainerAC2("c0001", h1, "z-nile/f1.txt"), "</body>", "<script>alert(1)</script></body>", 1)
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/explainer.html"), badHTML, 0o644)
	mustCmdAC2(t, mainDir, env, "git", "add", ".trackers/z-nile/issues/c0001/explainer.html")
	mustCmdAC2(t, mainDir, env, "git", "commit", "-qm", "add bad explainer")
	mustCmdAC2(t, mainDir, env, "git", "push", "-q", "origin", "main")
	code, _, body = postJSONAC2(t, addr, "/api/approve", tok, map[string]any{"id": "c0001", "hash": h1})
	if code != http.StatusConflict || !strings.Contains(strings.ToLower(body), "explainer") {
		t.Fatalf("scripted explainer POST /api/approve = %d (%s), want 409 naming explainer", code, body)
	}
	assertNoBrowserOpened("scripted explainer")

	// Valid committed explainer on origin/main -> approvals.json valid=true, POST /api/approve -> 200 landed:false
	writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues/c0001/explainer.html"),
		validExplainerAC2("c0001", h1, "z-nile/f1.txt"), 0o644)
	mustCmdAC2(t, mainDir, env, "git", "add", ".trackers/z-nile/issues/c0001/explainer.html")
	mustCmdAC2(t, mainDir, env, "git", "commit", "-qm", "add valid explainer c0001")
	mustCmdAC2(t, mainDir, env, "git", "push", "-q", "origin", "main")
	ap = refreshFacts()
	tk1, rf1 := findTicketAndRaftAC2(ap, "c0001")
	exp1, _ = tk1["explainer"].(map[string]any)
	if exp1 == nil || exp1["valid"] != true || !strings.Contains(fmt.Sprint(exp1["idea"]), "Plain-English explanation for c0001") ||
		!strings.Contains(fmt.Sprint(exp1["beforeSvg"]), "<svg") || !strings.Contains(fmt.Sprint(exp1["afterSvg"]), "<svg") {
		t.Fatalf("valid explainer missing extracted sections in /api/approvals: %#v", exp1)
	}
	if _, hasStaged := rf1["staged"]; hasStaged {
		t.Fatalf("backlog raft must omit staged status, got %#v", rf1["staged"])
	}
	code, respObj, body := postJSONAC2(t, addr, "/api/approve", tok, map[string]any{"id": "c0001", "hash": h1})
	if code != http.StatusOK || respObj["ok"] != true || respObj["applied"] != true || respObj["landed"] != false {
		t.Fatalf("valid backlog POST /api/approve = %d (%s), want 200 ok/applied/landed=false", code, body)
	}
	assertNoBrowserOpened("valid backlog approve")

	// ---- 2. prep-<slug> worktree: dirty explainer -> 409, clean committed -> 200 landed:false ----
	prepWt := filepath.Join(mainDir, ".worktree/prep-prep-two")
	mustCmdAC2(t, mainDir, env, "git", "worktree", "add", "-q", "-b", "prep-prep-two", prepWt, "origin/main")
	writeFileAC2(t, filepath.Join(prepWt, ".trackers/z-nile/issues/c0002/c0002.md"),
		issueDocAC2("c0002", "prep-two", "", "prepared-blue-fox-oak", "z-nile/f2.txt"), 0o644)
	writeFileAC2(t, filepath.Join(prepWt, ".trackers/z-nile/issues/c0002/guesses.md"), guessOK, 0o644)
	mustCmdAC2(t, prepWt, env, "git", "add", "-A")
	mustCmdAC2(t, prepWt, env, "git", "commit", "-qm", "prep c0002")
	mustCmdAC2(t, prepWt, env, "git", "push", "-qu", "origin", "prep-prep-two")
	outExp2, _, _ := runCmdAC2(t, prepWt, env, znBin, "explain", "c0002")
	h2 := extractContractHashAC2(t, outExp2)
	// Untracked/dirty explainer.html -> 409 naming commit
	writeFileAC2(t, filepath.Join(prepWt, ".trackers/z-nile/issues/c0002/explainer.html"),
		validExplainerAC2("c0002", h2, "z-nile/f2.txt"), 0o644)
	code, _, body = postJSONAC2(t, addr, "/api/approve", tok, map[string]any{"id": "c0002", "hash": h2})
	if code != http.StatusConflict || !strings.Contains(strings.ToLower(body), "commit") {
		t.Fatalf("dirty explainer on prep-<slug> = %d (%s), want 409 naming commit", code, body)
	}
	mustCmdAC2(t, prepWt, env, "git", "add", ".trackers/z-nile/issues/c0002/explainer.html")
	mustCmdAC2(t, prepWt, env, "git", "commit", "-qm", "commit explainer c0002")
	mustCmdAC2(t, prepWt, env, "git", "push", "-q", "origin", "prep-prep-two")
	code, respObj, body = postJSONAC2(t, addr, "/api/approve", tok, map[string]any{"id": "c0002", "hash": h2})
	if code != http.StatusOK || respObj["ok"] != true || respObj["landed"] != false {
		t.Fatalf("clean prep-<slug> POST /api/approve = %d (%s), want 200 landed=false", code, body)
	}
	assertNoBrowserOpened("clean prep-<slug> approve")

	// Helper to seed a reviewed, traced active raft with valid committed explainer.html on every member
	seedReviewedActiveRaft := func(raftID string, issueIDs []string, srcFile string) string {
		t.Helper()
		mustCmdAC2(t, mainDir, env, "git", "pull", "--ff-only", "-q", "origin", "main")
		for _, id := range issueIDs {
			writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues", id, id+".md"),
				strings.Replace(issueDocAC2(id, "demo-"+id, raftID, "prepared-quiet-copper-falcon", srcFile), "risk: normal", "risk: easy", 1), 0o644)
			writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues", id, "check.sh"), checkOK, 0o755)
			writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/issues", id, "acceptance", ".gitkeep"), "", 0o644)
		}
		raftDoc := fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Demo %s\nslug: demo-%s\nissues: [%s]\ntributary: alpha\ndesign: ready\nrisk: easy\ncreated: 2026-12-08\nstatus: prepared-quiet-copper-falcon\n---\n\n# %s: Demo %s\n\n## Theme\nDemo theme.\n",
			raftID, raftID, raftID, strings.Join(issueIDs, ", "), raftID, raftID)
		writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/rafts", raftID, raftID+".md"), raftDoc, 0o644)
		writeFileAC2(t, filepath.Join(mainDir, ".trackers/z-nile/rafts", raftID, "check.sh"), checkOK, 0o755)
		if _, err := os.Stat(filepath.Join(mainDir, srcFile)); os.IsNotExist(err) {
			writeFileAC2(t, filepath.Join(mainDir, srcFile), "base\n", 0o644)
		}
		mustCmdAC2(t, mainDir, env, "git", "add", "-A")
		mustCmdAC2(t, mainDir, env, "git", "commit", "-qm", fmt.Sprintf("tracker: new %s %s", strings.Join(issueIDs, " "), raftID))
		mustCmdAC2(t, mainDir, env, "git", "push", "-q", "origin", "main")

		mustCmdAC2(t, mainDir, env, znBin, "ready", raftID)
		wt := strings.TrimSpace(mustCmdAC2(t, mainDir, env, znBin, "worktree", raftID))
		for i, id := range issueIDs {
			mustCmdAC2(t, wt, env, znBin, "start", raftID)
			writeFileAC2(t, filepath.Join(wt, srcFile), fmt.Sprintf("line %d by %s\n", i+1, id), 0o644)
			mustCmdAC2(t, wt, env, znBin, "guess", id, "--step", "build", "--open", "value", "--chose", id, "--why", "test")
			outExp, _, _ := runCmdAC2(t, wt, env, znBin, "explain", id)
			h := extractContractHashAC2(t, outExp)
			writeFileAC2(t, filepath.Join(wt, ".trackers/z-nile/issues/active", id, "explainer.html"),
				validExplainerAC2(id, h, srcFile), 0o644)
			mustCmdAC2(t, wt, env, "git", "add", "-A")
			mustCmdAC2(t, wt, env, "git", "commit", "-qm", "work on "+id)
			finishEnv := append(append([]string(nil), env...), "PICKMAN_FENCE_SPECS=1")
			mustCmdAC2(t, wt, finishEnv, znBin, "finish", id)
		}
		finishSHA := strings.TrimSpace(mustCmdAC2(t, wt, env, "git", "rev-parse", "HEAD"))
		activeRaft := ".trackers/z-nile/rafts/active/" + raftID
		var claimRows, allClaims []string
		for _, id := range issueIDs {
			activeIssue := ".trackers/z-nile/issues/active/" + id
			claimRows = append(claimRows,
				fmt.Sprintf("| %s:P1: Demo problem for %s. | %s/%s.md:21 | %s/check.sh:4 | %s:1 |", id, id, activeIssue, id, activeIssue, srcFile),
				fmt.Sprintf("| %s:S1: Demo solution for %s. | %s/%s.md:27 | %s/check.sh:4 | %s:1 |", id, id, activeIssue, id, activeIssue, srcFile),
				fmt.Sprintf("| %s:AC1: %s passes. | %s/%s.md:54 | %s/check.sh:4 | %s:1 |", id, id, activeIssue, id, activeIssue, srcFile),
				fmt.Sprintf("| %s:AC2: none | %s/%s.md:57 | %s/check.sh:4 | %s:1 |", id, activeIssue, id, activeIssue, srcFile),
				fmt.Sprintf("| %s:AC3: none | %s/%s.md:60 | %s/check.sh:4 | %s:1 |", id, activeIssue, id, activeIssue, srcFile),
			)
			allClaims = append(allClaims, id+":P1", id+":S1", id+":AC1", id+":AC2", id+":AC3")
		}
		traceText := fmt.Sprintf("# Trace: %s\n\nCommit: %s\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n%s\n\n## Source files\n\n| file | claims |\n|---|---|\n| %s | %s |\n",
			raftID, finishSHA, strings.Join(claimRows, "\n"), srcFile, strings.Join(allClaims, ", "))
		reviewText := fmt.Sprintf("# Review 001: %s (final mode)\n\nNo findings.\n\nVerdict: approve\n", raftID)
		writeFileAC2(t, filepath.Join(wt, activeRaft, "trace.md"), traceText, 0o644)
		writeFileAC2(t, filepath.Join(wt, activeRaft, "final-review-001.md"), reviewText, 0o644)
		mustCmdAC2(t, wt, env, znBin, "commit", "-m", raftID+": trace and final review", "--phase", "code-review")
		mustCmdAC2(t, wt, env, znBin, "trace", raftID, "--check")
		return wt
	}

	originHas := func(path string) bool {
		mustCmdAC2(t, mainDir, env, "git", "fetch", "-q", "origin", "main")
		_, _, rc := runCmdAC2(t, mainDir, env, "git", "cat-file", "-e", "origin/main:"+path)
		return rc == 0
	}

	// ---- 3. Un-staged active raft: approvals.json shows unstaged, POST /api/approve returns landed:false and does NOT merge (Non-goal 3) ----
	_ = seedReviewedActiveRaft("R0010", []string{"c0010"}, "z-nile/r10.txt")
	ap = refreshFacts()
	tk10, rf10 := findTicketAndRaftAC2(ap, "c0010")
	if tk10 == nil || rf10 == nil {
		t.Fatalf("c0010/R0010 missing from /api/approvals")
	}
	st10, _ := rf10["staged"].(map[string]any)
	if st10 == nil || st10["state"] != "unstaged" || st10["ready"] != false {
		t.Fatalf("un-staged active raft must surface staged.state=unstaged ready=false, got %#v", st10)
	}
	h10, _ := tk10["hash"].(string)
	code, respObj, body = postJSONAC2(t, addr, "/api/approve", tok, map[string]any{"id": "c0010", "hash": h10})
	if code != http.StatusOK || respObj["ok"] != true || respObj["landed"] != false || respObj["raft"] != "R0010" {
		t.Fatalf("un-staged active raft POST /api/approve = %d (%s), want 200 landed=false raft=R0010", code, body)
	}
	if originHas(".trackers/z-nile/rafts/done/R0010/R0010.md") {
		t.Fatalf("Non-goal 3 violated: un-staged active raft R0010 must NOT auto-merge")
	}
	assertNoBrowserOpened("un-staged active raft")

	// ---- 4. Stale-staged active raft (origin/main moved after --stage): shows stale, POST /api/approve returns landed:false and does NOT merge ----
	wt15 := seedReviewedActiveRaft("R0015", []string{"c0015"}, "z-nile/r15.txt")
	mustCmdAC2(t, wt15, env, znBin, "done", "R0015", "--stage")
	mustCmdAC2(t, mainDir, env, "git", "pull", "--ff-only", "-q", "origin", "main")
	writeFileAC2(t, filepath.Join(mainDir, "z-nile/unrelated.txt"), "advance main\n", 0o644)
	mustCmdAC2(t, mainDir, env, "git", "add", "z-nile/unrelated.txt")
	mustCmdAC2(t, mainDir, env, "git", "commit", "-qm", "advance main")
	mustCmdAC2(t, mainDir, env, "git", "push", "-q", "origin", "main")
	ap = refreshFacts()
	tk15, rf15 := findTicketAndRaftAC2(ap, "c0015")
	st15, _ := rf15["staged"].(map[string]any)
	if st15 == nil || st15["state"] != "stale" || st15["ready"] != false {
		t.Fatalf("stale-staged active raft must surface staged.state=stale ready=false, got %#v", st15)
	}
	h15, _ := tk15["hash"].(string)
	code, respObj, body = postJSONAC2(t, addr, "/api/approve", tok, map[string]any{"id": "c0015", "hash": h15})
	if code != http.StatusOK || respObj["ok"] != true || respObj["landed"] != false {
		t.Fatalf("stale-staged active raft POST /api/approve = %d (%s), want 200 landed=false", code, body)
	}
	if originHas(".trackers/z-nile/rafts/done/R0015/R0015.md") {
		t.Fatalf("stale-staged active raft R0015 must NOT auto-merge")
	}

	// ---- 5. Multi-member staged active raft R0020: partial -> landed:false; final -> in-process done landed:true skipping affected gate ----
	wt20 := seedReviewedActiveRaft("R0020", []string{"c0021", "c0022"}, "z-nile/r20.txt")
	mustCmdAC2(t, wt20, env, znBin, "done", "R0020", "--stage")
	ap = refreshFacts()
	tk21, rf20 := findTicketAndRaftAC2(ap, "c0021")
	tk22, _ := findTicketAndRaftAC2(ap, "c0022")
	if tk21 == nil || tk22 == nil || rf20 == nil {
		t.Fatalf("R0020/c0021/c0022 missing from /api/approvals")
	}
	st20, _ := rf20["staged"].(map[string]any)
	if st20 == nil || st20["state"] != "staged" || st20["ready"] != true || st20["gate"] != "affected" {
		t.Fatalf("staged active raft R0020 must surface staged.state=staged ready=true gate=affected, got %#v", st20)
	}
	h21, _ := tk21["hash"].(string)
	h22, _ := tk22["hash"].(string)

	// First member approval: landed=false, R0020 NOT in done/
	code, respObj, body = postJSONAC2(t, addr, "/api/approve", tok, map[string]any{"id": "c0021", "hash": h21})
	if code != http.StatusOK || respObj["ok"] != true || respObj["landed"] != false || respObj["raft"] != "R0020" {
		t.Fatalf("partial staged raft POST /api/approve = %d (%s), want 200 landed=false raft=R0020", code, body)
	}
	if originHas(".trackers/z-nile/rafts/done/R0020/R0020.md") {
		t.Fatalf("partial approval must NOT auto-land R0020")
	}

	// Final member approval: landed=true, 0 redundant gate runs, R0020 + members in done/ on origin/main
	beforeFinalGate := gateCount()
	code, respObj, body = postJSONAC2(t, addr, "/api/approve", tok, map[string]any{"id": "c0022", "hash": h22})
	if code != http.StatusOK || respObj["ok"] != true || respObj["applied"] != true || respObj["landed"] != true || respObj["raft"] != "R0020" {
		t.Fatalf("final staged raft POST /api/approve = %d (%s), want 200 ok/applied/landed=true raft=R0020", code, body)
	}
	if got := gateCount(); got != beforeFinalGate {
		t.Fatalf("staged auto-land must skip redundant affected gate run, ran %d extra", got-beforeFinalGate)
	}
	if !originHas(".trackers/z-nile/rafts/done/R0020/R0020.md") || !originHas(".trackers/z-nile/issues/done/c0022/approval.md") {
		t.Fatalf("final staged approval must land R0020 and c0022/approval.md to done/ on origin/main")
	}
	assertNoBrowserOpened("final staged auto-land")

	// ---- 6. Non-goal 1: CLI ./zn approve and --owner-apply still enforce agentenv and TTY guards ----
	agentEnv := append(append([]string(nil), env...), "CLAUDECODE=1")
	_, se, rc := runCmdAC2(t, mainDir, agentEnv, znBin, "approve", "--owner-apply", "c0001", "--hash", h1)
	if rc == 0 || !strings.Contains(se, "CLAUDECODE") {
		t.Fatalf("approve --owner-apply must refuse CLAUDECODE, got rc=%d stderr=%q", rc, se)
	}
	_, se, rc = runCmdAC2(t, mainDir, env, znBin, "approve", "c0001")
	if rc == 0 || !strings.Contains(strings.ToLower(se), "terminal") {
		t.Fatalf("CLI approve without TTY must still refuse naming terminal, got rc=%d stderr=%q", rc, se)
	}

	// ---- 7. Defense-in-depth: tampered unsafe SVG inside approvals.json is rejected by GET /api/approvals ----
	// Set a non-empty scope so GET /api/approvals takes the disk readFacts() path instead of a warm trackerindex cache.
	tampered := `{"version":2,"at":100,"run":"r1","scope":"tampered","projects":["z-nile"],"questions":[],"themes":[{"id":"alpha","project":"z-nile","title":"Alpha","purpose":"","rafts":[{"id":"c0099","title":"Tampered","single":true,"tickets":[{"id":"c0099","title":"Tampered","hash":"` + strings.Repeat("a", 64) + `","why":"no approval","place":"origin/main","idea":{"problem":"P","solution":"S"},"design":[],"extra":[],"comments":0,"fenced":[],"guesses":[],"reviews":[],"links":{},"explainer":{"valid":true,"contract":"` + strings.Repeat("a", 64) + `","idea":"Safe","beforeSvg":"<svg xmlns=\"http://www.w3.org/2000/svg\"><script>alert(1)</script></svg>","afterSvg":"<svg xmlns=\"http://www.w3.org/2000/svg\"><rect width=\"10\" height=\"10\"/></svg>","changes":["a"],"choices":[{"title":"C","pros":["p"],"cons":["c"]}]}}]}]}]}`
	writeFileAC2(t, filepath.Join(stateDir, "approvals.json"), tampered, 0o644)
	apTampered := getApprovalsAC2(t, addr)
	tk99, _ := findTicketAndRaftAC2(apTampered, "c0099")
	if tk99 == nil {
		t.Fatalf("expected c0099 in tampered approvals response")
	}
	exp99, _ := tk99["explainer"].(map[string]any)
	if exp99 == nil || exp99["valid"] != false || strings.Contains(fmt.Sprint(exp99["beforeSvg"]), "<script") {
		t.Fatalf("daemon readFacts must reject tampered unsafe SVG in approvals.json, got %#v", exp99)
	}
}
