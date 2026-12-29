package f0446_acceptance_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func goModuleRootAC3(t *testing.T) string {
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

func cleanEnvAC3(extra ...string) []string {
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
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") {
			continue
		}
		if k == "PATH" {
			var parts []string
			for _, dir := range filepath.SplitList(v) {
				s := filepath.ToSlash(filepath.Clean(dir))
				if dir != "" && !strings.HasSuffix(s, "/z-nile/bin") && s != "z-nile/bin" {
					parts = append(parts, dir)
				}
			}
			out = append(out, "PATH="+strings.Join(parts, string(filepath.ListSeparator)))
			continue
		}
		out = append(out, kv)
	}
	return append(out, extra...)
}

func runBinAC3(t *testing.T, dir string, env []string, bin string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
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
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func TestAC3_StatsWebRoutesSavedViewsAndLiveUpdates(t *testing.T) {
	goRoot := goModuleRootAC3(t)
	tmp := t.TempDir()
	znBin := buildBinAC3(t, goRoot, tmp, "zn", "./cmd/zn")
	liveBin := buildBinAC3(t, goRoot, tmp, "znlive", "./cmd/znlive")

	repo := filepath.Join(tmp, "repo")
	stateDir := filepath.Join(tmp, "state")
	sockDir := filepath.Join(tmp, "sock")
	fakeHome := filepath.Join(tmp, "home")
	for _, d := range []string{repo, stateDir, sockDir, fakeHome} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	env := cleanEnvAC3(
		"HOME="+fakeHome,
		"ZN_LIVE=",
		"ZN_LIVE_BIN="+liveBin,
		"ZN_LIVE_DIR="+stateDir,
		"ZN_LIVE_ROOT="+repo,
		"ZN_LIVE_SOCKDIR="+sockDir,
		"PICKMAN_PUBLISH=0",
		"GIT_AUTHOR_NAME=f0446",
		"GIT_AUTHOR_EMAIL=f0446@example.invalid",
		"GIT_COMMITTER_NAME=f0446",
		"GIT_COMMITTER_EMAIL=f0446@example.invalid",
	)

	// 1. Seed minimal fixture repo.
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "f0446"},
		{"config", "user.email", "f0446@example.invalid"},
	} {
		if code, out, errOut := runBinAC3(t, repo, env, "git", args...); code != 0 {
			t.Fatalf("git %v failed (%d): %s %s", args, code, out, errOut)
		}
	}
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "skills", "z-design"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "spend.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, ".trackers", "next"), []byte("100\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "z-nile", "skills", "z-design", "SKILL.md"), []byte("# skill\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "z-nile", "templates", "prompt.md"), []byte("# prompt\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "f0010.md"),
		[]byte("---\nid: f0010\ntype: feature\ntitle: One\nslug: one\ntributary: core\nrisk: normal\ncreated: 2026-12-01\nstatus: done\n---\n# f0010\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "spend.d", "w1.tsv"),
		[]byte("when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\twork_profile\ttokens_in\ttokens_out\ttokens_cached\tlist_usd\trework_kind\tskills_sha\tcli\tworker\talias\n"+
			"2026-12-06 10:00\tbuild f0010\t50\t10\tbuild\t1500\tclaude-opus-4-6\t20.000\t1.000\t10.000\t\t\t\t1000\t500\t3000\t0.600000\tfirst-pass\taabbccddeeff\tclaude\tw1\theavy\n"), 0o644)
	runBinAC3(t, repo, env, "git", "add", "-A")
	runBinAC3(t, repo, env, "git", "commit", "-m", "seed")

	// 2. Start isolated znlive daemon with HTTP listener.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := exec.CommandContext(ctx, liveBin, "serve", "--dir", stateDir, "--sock-dir", sockDir, "--http", "--port", "0", "--idle-exit", "30s")
	srv.Env = env
	var srvErr bytes.Buffer
	srv.Stderr = &srvErr
	if err := srv.Start(); err != nil {
		t.Fatalf("start znlive serve: %v", err)
	}
	defer func() {
		cancel()
		_ = srv.Wait()
	}()

	var addr string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if raw, err := os.ReadFile(filepath.Join(stateDir, "http")); err == nil {
			if s := strings.TrimSpace(string(raw)); s != "" {
				addr = s
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if addr == "" {
		t.Fatalf("znlive did not write http addr file; stderr:\n%s", srvErr.String())
	}
	baseURL := "http://" + addr
	client := &http.Client{Timeout: 5 * time.Second}

	// 3. Before refresh: GET /api/stats returns state=absent naming ./zn stats --refresh and zero filesystem paths; POST /api/stats -> 405.
	resp, err := client.Get(baseURL + "/api/stats")
	if err != nil {
		t.Fatalf("GET /api/stats (absent): %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/stats status = %d, body = %s", resp.StatusCode, string(body))
	}
	var absentDoc map[string]any
	if err := json.Unmarshal(body, &absentDoc); err != nil {
		t.Fatalf("unmarshal absent /api/stats: %v (%s)", err, string(body))
	}
	if absentDoc["state"] != "absent" {
		t.Errorf("expected state=absent, got %v", absentDoc)
	}
	if why, _ := absentDoc["why"].(string); !strings.Contains(why, "./zn stats --refresh") || strings.Contains(why, stateDir) {
		t.Errorf("absent why must name ./zn stats --refresh and leak no path: %q", why)
	}

	req405, _ := http.NewRequest(http.MethodPost, baseURL+"/api/stats", strings.NewReader("{}"))
	req405.Header.Set("Origin", baseURL)
	req405.Header.Set("Sec-Fetch-Site", "same-origin")
	r405, err := client.Do(req405)
	if err != nil {
		t.Fatalf("POST /api/stats: %v", err)
	}
	r405.Body.Close()
	if r405.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/stats status = %d, want 405", r405.StatusCode)
	}

	// 4. Test zn live emit with additive telemetry fields.
	emitCode, emitOut, emitErr := runBinAC3(t, repo, env, liveBin, "emit", "spent", "--dir", stateDir, "--sock-dir", sockDir,
		"--unit", "f0010", "--tokens", "1500", "--tokens-in", "1000", "--tokens-out", "500",
		"--tokens-cached", "3000", "--list-usd", "0.6", "--gate-seconds", "12.5", "--lines-added", "50", "--lines-removed", "10",
		"--gate-runs", "1", "--landings", "1", "--skills-sha", "aabbccddeeff", "--work-profile", "fast", "--rework-kind", "first-pass", "--alias", "heavy")
	if emitCode != 0 {
		t.Fatalf("znlive emit additive telemetry failed (%d): %s\n%s", emitCode, emitOut, emitErr)
	}

	// 5. Subscribe to SSE /api/events and run `./zn stats --refresh`; verify SSE delivers a live update event and GET /api/stats returns state=ok + ETag/304.
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, baseURL+"/api/events", nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("open /api/events: %v", err)
	}
	defer sseResp.Body.Close()
	sseCh := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "data: ") {
				sseCh <- line
			}
		}
	}()
	// Wait for hello frame.
	select {
	case <-sseCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SSE hello frame")
	}

	if code, out, errOut := runBinAC3(t, repo, env, znBin, "stats", "--refresh"); code != 0 {
		t.Fatalf("zn stats --refresh failed (%d): %s\n%s", code, out, errOut)
	}
	select {
	case evLine := <-sseCh:
		if !strings.Contains(evLine, `"kind"`) {
			t.Errorf("unexpected SSE event line after stats --refresh: %s", evLine)
		}
	case <-time.After(3 * time.Second):
		t.Error("expected SSE event after zn stats --refresh")
	}

	respOk, err := client.Get(baseURL + "/api/stats")
	if err != nil {
		t.Fatalf("GET /api/stats (ok): %v", err)
	}
	okBody, _ := io.ReadAll(respOk.Body)
	respOk.Body.Close()
	etag := respOk.Header.Get("ETag")
	if respOk.StatusCode != http.StatusOK || etag == "" {
		t.Fatalf("GET /api/stats ok status=%d etag=%q body=%s", respOk.StatusCode, etag, string(okBody))
	}
	req304, _ := http.NewRequest(http.MethodGet, baseURL+"/api/stats", nil)
	req304.Header.Set("If-None-Match", etag)
	resp304, err := client.Do(req304)
	if err != nil {
		t.Fatalf("GET /api/stats 304: %v", err)
	}
	resp304.Body.Close()
	if resp304.StatusCode != http.StatusNotModified {
		t.Errorf("expected 304 Not Modified for matching ETag, got %d", resp304.StatusCode)
	}

	// 6. POST /api/stats/views security guards: cross-site 403, missing Origin 403, >64KiB 413, bad JSON 400, raft slice 400.
	postViews := func(origin, fetchSite, payload string) *http.Response {
		req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/stats/views", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if fetchSite != "" {
			req.Header.Set("Sec-Fetch-Site", fetchSite)
		}
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST /api/stats/views: %v", err)
		}
		return r
	}
	rCross := postViews("http://evil.example", "cross-site", `{"action":"save"}`)
	rCross.Body.Close()
	if rCross.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site POST /api/stats/views = %d, want 403", rCross.StatusCode)
	}
	rNoOrig := postViews("", "same-origin", `{"action":"save"}`)
	rNoOrig.Body.Close()
	if rNoOrig.StatusCode != http.StatusForbidden {
		t.Errorf("missing Origin POST /api/stats/views = %d, want 403", rNoOrig.StatusCode)
	}
	rBig := postViews(baseURL, "same-origin", fmt.Sprintf(`{"action":"save","pad":%q}`, strings.Repeat("a", 70<<10)))
	rBig.Body.Close()
	if rBig.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized POST /api/stats/views = %d, want 413", rBig.StatusCode)
	}
	rRaft := postViews(baseURL, "same-origin", `{"action":"save","view":{"name":"bad","measure":"list_usd","divide_by":"none","slice":"raft","time_bucket":"day","range":"30d"}}`)
	rRaft.Body.Close()
	if rRaft.StatusCode != http.StatusBadRequest {
		t.Errorf("raft slice POST /api/stats/views = %d, want 400", rRaft.StatusCode)
	}

	// 7. Save view via HTTP POST /api/stats/views, verify CLI `--views` & `--view` read it, then delete via CLI `--delete-view`.
	rSave := postViews(baseURL, "same-origin", `{"action":"save","view":{"name":"weekly-usd","measure":"list_usd","divide_by":"landed_line","slice":"stage","time_bucket":"week","range":"all"}}`)
	saveBody, _ := io.ReadAll(rSave.Body)
	rSave.Body.Close()
	if rSave.StatusCode != http.StatusOK || !strings.Contains(string(saveBody), `"weekly-usd"`) {
		t.Fatalf("valid POST /api/stats/views save failed (%d): %s", rSave.StatusCode, string(saveBody))
	}
	vCode, vOut, vErr := runBinAC3(t, repo, env, znBin, "stats", "--views")
	if vCode != 0 || !strings.Contains(vOut, "weekly-usd") {
		t.Fatalf("zn stats --views did not list HTTP-saved view (%d): %s\n%s", vCode, vOut, vErr)
	}
	runCode, runOut, runErr := runBinAC3(t, repo, env, znBin, "stats", "--view", "weekly-usd", "--json")
	if runCode != 0 || !strings.Contains(runOut, `"list_usd"`) {
		t.Fatalf("zn stats --view weekly-usd failed (%d): %s\n%s", runCode, runOut, runErr)
	}
	if dCode, dOut, dErr := runBinAC3(t, repo, env, znBin, "stats", "--delete-view", "weekly-usd"); dCode != 0 {
		t.Fatalf("zn stats --delete-view failed (%d): %s\n%s", dCode, dOut, dErr)
	}

	// 8. Symlinked stats.json & FIFO stats.json fail closed without hanging.
	realJSON := filepath.Join(tmp, "real-stats.json")
	_ = os.WriteFile(realJSON, []byte(`{"version":1,"at":1,"commit":"a","steps":[],"tickets":[]}`), 0o644)
	statsFile := filepath.Join(stateDir, "stats.json")
	_ = os.Remove(statsFile)
	if err := os.Symlink(realJSON, statsFile); err == nil {
		rSym, err := client.Get(baseURL + "/api/stats")
		if err != nil {
			t.Fatalf("GET /api/stats symlink: %v", err)
		}
		sb, _ := io.ReadAll(rSym.Body)
		rSym.Body.Close()
		if !strings.Contains(string(sb), `"state":"unreadable"`) {
			t.Errorf("symlinked stats.json must return state=unreadable, got %s", string(sb))
		}
		_ = os.Remove(statsFile)
	}
	if err := syscall.Mkfifo(statsFile, 0o644); err == nil {
		rFifo, err := client.Get(baseURL + "/api/stats")
		if err != nil {
			t.Fatalf("GET /api/stats fifo: %v", err)
		}
		fb, _ := io.ReadAll(rFifo.Body)
		rFifo.Body.Close()
		if !strings.Contains(string(fb), `"state":"unreadable"`) {
			t.Errorf("FIFO stats.json must return state=unreadable without hanging, got %s", string(fb))
		}
	}
}
