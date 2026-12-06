package livecmd

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/wire"
)

func seedAppFiles(t *testing.T, base, marker string) string {
	t.Helper()
	d := filepath.Join(base, "z-nile", "app")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(d, "index.html")
	if err := os.WriteFile(p, []byte("<p>"+marker+"</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "live.js"), []byte("// "+marker+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func startTestWireServer(t *testing.T, stateDir string, a *appd) string {
	t.Helper()
	sockDir, err := os.MkdirTemp("", "zn-own-")
	if err != nil {
		t.Fatal(err)
	}
	sockDir, _ = filepath.EvalSymlinks(sockDir)
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "l.sock")
	if err := os.WriteFile(filepath.Join(stateDir, "socket"), []byte(sock), 0o600); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.ctx = ctx
	srv := &wire.Server{
		Core:       a.core,
		Dir:        stateDir,
		SockPath:   sock,
		PID:        os.Getpid(),
		Started:    time.Now(),
		App:        a.ensure,
		AppReq:     a.handleApp,
		OwnerToken: a.ownerToken,
		ExtraOpen:  a.open,
	}
	done := make(chan struct{})
	go func() {
		srv.Serve(ctx, ln)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		ln.Close()
		a.close()
		<-done
	})
	return sockDir
}

func postApproveStatus(t *testing.T, baseURL, tok string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/approve", strings.NewReader(`{}`))
	req.Header.Set("Origin", strings.TrimRight(baseURL, "/"))
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("X-Zn-Token", tok)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

// TestRunAppWithAppRootAgainstRepoDaemon verifies installed zn (with AppRoot set) works seamlessly against a
// ./zn-started daemon (AppRoot == "") by preferring the main checkout's canonical page, and refuses non-canonical --page.
func TestRunAppWithAppRootAgainstRepoDaemon(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	seedAppFiles(t, repo, "canonical-repo")
	wt := filepath.Join(repo, ".worktree", "wt1")
	wtPage := seedAppFiles(t, wt, "worktree-page")
	embeddedRoot, _ := filepath.EvalSymlinks(t.TempDir())
	seedAppFiles(t, embeddedRoot, "embedded-zn")

	stateDir, _ := filepath.EvalSymlinks(t.TempDir())
	core := live.New(live.Config{})
	a := &appd{core: core, dir: stateDir, canonicalRepo: repo, named: true, appRoot: "", stderr: io.Discard}
	sockDir := startTestWireServer(t, stateDir, a)

	t.Setenv("ZN_LIVE_ROOT", repo)
	t.Setenv("ZN_LIVE_SOCKDIR", sockDir)
	yes := true
	var out, errb bytes.Buffer
	code := RunApp([]string{"--owner", "--dir", stateDir}, Options{
		AppRoot:   embeddedRoot,
		Stdout:    &out,
		Stderr:    &errb,
		StdinTTY:  &yes,
		StdoutTTY: &yes,
		Env:       []string{"PATH=/usr/bin:/bin", "HOME=" + repo, "ZN_LIVE_SOCKDIR=" + sockDir},
	})
	if code != ExitOK {
		t.Fatalf("RunApp --owner with AppRoot against repo daemon: code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	base, tok, ok := strings.Cut(strings.TrimSpace(out.String()), "#t=")
	if !ok || len(tok) != 64 {
		t.Fatalf("unexpected URL %q", out.String())
	}
	// Auth passes (empty JSON -> 400 rather than 401).
	if st := postApproveStatus(t, base, tok); st != http.StatusBadRequest {
		t.Fatalf("POST with active token: %d, want 400", st)
	}

	// Explicit worktree page with --owner is refused with exit 2 and leaves active token intact.
	out.Reset()
	errb.Reset()
	code = RunApp([]string{"--owner", "--dir", stateDir, "--page", wtPage}, Options{
		AppRoot:   embeddedRoot,
		Stdout:    &out,
		Stderr:    &errb,
		StdinTTY:  &yes,
		StdoutTTY: &yes,
		Env:       []string{"PATH=/usr/bin:/bin", "HOME=" + repo, "ZN_LIVE_SOCKDIR=" + sockDir},
	})
	if code != ExitUsage || strings.Contains(out.String(), "#t=") {
		t.Fatalf("worktree --page with --owner: code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	if st := postApproveStatus(t, base, tok); st != http.StatusBadRequest {
		t.Fatalf("refused --owner cleared existing token: got %d, want 400", st)
	}

	// Plain swap to non-canonical page clears the active owner token.
	out.Reset()
	errb.Reset()
	code = RunApp([]string{"--dir", stateDir, "--page", wtPage}, Options{
		Stdout: &out,
		Stderr: &errb,
		Env:    []string{"PATH=/usr/bin:/bin", "ZN_LIVE_SOCKDIR=" + sockDir},
	})
	if code != ExitOK {
		t.Fatalf("plain worktree swap: code=%d err=%q", code, errb.String())
	}
	if st := postApproveStatus(t, base, tok); st != http.StatusUnauthorized {
		t.Fatalf("after non-canonical swap: got %d, want 401", st)
	}
}

// TestRunAppPreservesHostRepoFallbackAcrossAppRootRefresh verifies that in a host repository with no in-repo
// z-nile/app/index.html, a newer zn binary with a refreshed AppRoot still works with --owner against the running daemon.
func TestRunAppPreservesHostRepoFallbackAcrossAppRootRefresh(t *testing.T) {
	hostRepo, _ := filepath.EvalSymlinks(t.TempDir())
	appRoot1, _ := filepath.EvalSymlinks(t.TempDir())
	seedAppFiles(t, appRoot1, "payload-v1")
	appRoot2, _ := filepath.EvalSymlinks(t.TempDir())
	seedAppFiles(t, appRoot2, "payload-v2")

	stateDir, _ := filepath.EvalSymlinks(t.TempDir())
	core := live.New(live.Config{})
	a := &appd{core: core, dir: stateDir, root: "", canonicalRepo: hostRepo, named: true, appRoot: appRoot1, stderr: io.Discard}
	sockDir := startTestWireServer(t, stateDir, a)

	t.Chdir(hostRepo)
	t.Setenv("ZN_LIVE_ROOT", hostRepo)
	t.Setenv("ZN_LIVE_SOCKDIR", sockDir)
	yes := true
	var out, errb bytes.Buffer
	code := RunApp([]string{"--owner", "--dir", stateDir}, Options{
		AppRoot:   appRoot2,
		Stdout:    &out,
		Stderr:    &errb,
		StdinTTY:  &yes,
		StdoutTTY: &yes,
		Env:       []string{"PATH=/usr/bin:/bin", "HOME=" + hostRepo, "ZN_LIVE_SOCKDIR=" + sockDir},
	})
	if code != ExitOK {
		t.Fatalf("host-repo refresh RunApp --owner: code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	base, tok, ok := strings.Cut(strings.TrimSpace(out.String()), "#t=")
	if !ok || len(tok) != 64 {
		t.Fatalf("unexpected URL %q", out.String())
	}
	if st := postApproveStatus(t, base, tok); st != http.StatusBadRequest {
		t.Fatalf("POST after AppRoot refresh: %d, want 400", st)
	}
	if code, body := httpGet(t, base); code != 200 || !strings.Contains(body, "payload-v1") {
		t.Fatalf("expected daemon fallback payload-v1, got %d %q", code, body)
	}
}

func TestEngineBuildEnvSanitizesMarkersAndPath(t *testing.T) {
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "conv-1")
	t.Setenv("ZN_DISPATCH", "1")
	t.Setenv("ZN_WORKER", "w1")
	t.Setenv("ZN_PUBLISH_TEST", "1")

	runner := newEngineRunner("/repo", "/repo/.cache/live", false)
	env := runner.buildEnv("/owner-home", sanitizeOwnerPath("/repo/z-nile/bin:/usr/bin:/bin"), []string{"GIT_CONFIG_GLOBAL=/evil"})
	m := map[string]string{}
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if ok {
			m[k] = v
		}
	}
	for _, banned := range []string{"CLAUDECODE", "ANTIGRAVITY_CONVERSATION_ID", "ZN_DISPATCH", "ZN_WORKER", "ZN_PUBLISH_TEST", "GIT_CONFIG_GLOBAL"} {
		if _, exists := m[banned]; exists {
			t.Fatalf("buildEnv leaked %s=%q", banned, m[banned])
		}
	}
	if m["HOME"] != "/owner-home" {
		t.Fatalf("HOME = %q, want /owner-home", m["HOME"])
	}
	if strings.Contains(m["PATH"], "z-nile/bin") {
		t.Fatalf("PATH still contains z-nile/bin: %q", m["PATH"])
	}
}
