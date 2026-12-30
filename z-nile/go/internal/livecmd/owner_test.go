package livecmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/web"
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
		_ = srv.Serve(ctx, ln)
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

// serial: changes the process's environment (t.Setenv)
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
	url := strings.TrimSpace(out.String())
	base, tok, ok := strings.Cut(url, "#t=")
	if !ok || !isHex64(tok) {
		t.Fatalf("expected #t=<64-hex>, got %q", url)
	}
	// Valid token reaches JSON validation (400), not 401.
	if st := postApproveStatus(t, base, tok); st != http.StatusBadRequest {
		t.Fatalf("POST /api/approve with valid token = %d, want 400", st)
	}
	// Non-canonical worktree --page with --owner is refused with exit 2.
	out.Reset()
	errb.Reset()
	code = RunApp([]string{"--owner", "--dir", stateDir, "--page", wtPage}, Options{
		Stdout:    &out,
		Stderr:    &errb,
		StdinTTY:  &yes,
		StdoutTTY: &yes,
		Env:       []string{"PATH=/usr/bin:/bin", "HOME=" + repo, "ZN_LIVE_SOCKDIR=" + sockDir},
	})
	if code != ExitUsage || strings.Contains(out.String(), "#t=") {
		t.Fatalf("non-canonical --owner expected exit 2 no token, got code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	// Swapping to non-canonical page clears the active token (-> 401).
	out.Reset()
	errb.Reset()
	code = RunApp([]string{"--dir", stateDir, "--page", wtPage}, Options{
		Stdout: &out,
		Stderr: &errb,
		Env:    []string{"PATH=/usr/bin:/bin", "HOME=" + repo, "ZN_LIVE_SOCKDIR=" + sockDir},
	})
	if code != ExitOK {
		t.Fatalf("plain non-canonical swap failed: code=%d err=%q", code, errb.String())
	}
	if st := postApproveStatus(t, base, tok); st != http.StatusUnauthorized {
		t.Fatalf("token after non-canonical swap = %d, want 401", st)
	}
}

func TestEngineRunnerSanitizesPathAndStripsAgentEnv(t *testing.T) {
	t.Parallel()
	e := newEngineRunner(t.TempDir(), t.TempDir(), false, nil)
	env := e.buildEnv("/owner/home", sanitizeOwnerPath("/repo/z-nile/bin:/usr/bin:/bin"), []string{"ZN_GO_BIN=/evil/zn"})
	gotMap := map[string]string{}
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if ok {
			gotMap[k] = v
		}
	}
	if strings.Contains(gotMap["PATH"], "z-nile/bin") {
		t.Fatalf("PATH still contains z-nile/bin: %q", gotMap["PATH"])
	}
	if gotMap["HOME"] != "/owner/home" {
		t.Fatalf("HOME = %q, want /owner/home", gotMap["HOME"])
	}
	if _, leaked := gotMap["ZN_GO_BIN"]; leaked {
		t.Fatalf("default daemon (named=false) must not apply extra OwnerEnv ZN_GO_BIN")
	}
	if gotMap["ZN_LIVE"] != "" {
		t.Fatalf("ZN_LIVE = %q, want empty", gotMap["ZN_LIVE"])
	}
}

func TestAutostartArgsRepoRootFallback(t *testing.T) {
	t.Parallel()
	hasRepoRoot := func(args []string, want string) bool {
		for i := 0; i < len(args); i++ {
			if args[i] == "--repo-root" && i+1 < len(args) {
				return args[i+1] == want
			}
		}
		return want == ""
	}
	env := []string{"ZN_LIVE_ROOT=/tmp/fallback-repo"}

	// Named owner daemon without --repo-root falls back to ZN_LIVE_ROOT.
	ownerArgs := autostartArgs("/tmp/s", "/tmp/sock", &optsState{owner: true}, true, env, nil)
	if !hasRepoRoot(ownerArgs, "/tmp/fallback-repo") {
		t.Fatalf("named owner autostartArgs missing --repo-root fallback: %v", ownerArgs)
	}
	// Named non-owner daemon must NOT forward ZN_LIVE_ROOT.
	plainArgs := autostartArgs("/tmp/s", "/tmp/sock", &optsState{owner: false}, true, env, nil)
	if !hasRepoRoot(plainArgs, "") {
		t.Fatalf("named non-owner autostartArgs unexpectedly forwarded --repo-root: %v", plainArgs)
	}
	// Explicit --repo-root wins over ZN_LIVE_ROOT.
	explicitArgs := autostartArgs("/tmp/s", "/tmp/sock", &optsState{owner: true, repoRoot: "/tmp/explicit-repo"}, true, env, nil)
	if !hasRepoRoot(explicitArgs, "/tmp/explicit-repo") {
		t.Fatalf("named owner autostartArgs did not prefer explicit --repo-root: %v", explicitArgs)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestPopulateAppRequestSetsExplicitPageAndOwnerEnv(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	canonicalPage := seedAppFiles(t, repo, "canonical")
	appRoot := t.TempDir()
	seedAppFiles(t, appRoot, "host-embedded")
	t.Setenv("ZN_LIVE_ROOT", repo)
	opts := Options{
		AppRoot: appRoot,
		Env: []string{
			"HOME=/owner/home",
			"PATH=/repo/z-nile/bin:/usr/bin:/bin",
			"ZN_GO_BIN=/tmp/fake-zn",
			"GIT_CEILING_DIRECTORIES=/tmp",
			"UNRELATED=ignored",
		},
	}
	o := &optsState{owner: true, page: canonicalPage, visited: map[string]bool{"page": true}}
	var req live.Request
	if err := populateAppRequest(&req, o, true, opts); err != nil {
		t.Fatalf("populateAppRequest(named=true): %v", err)
	}
	if !req.ExplicitPage || req.Page != canonicalPage {
		t.Fatalf("ExplicitPage=%v Page=%q, want true and %q", req.ExplicitPage, req.Page, canonicalPage)
	}
	if req.OwnerHome != "/owner/home" || strings.Contains(req.OwnerPath, "z-nile/bin") {
		t.Fatalf("OwnerHome=%q OwnerPath=%q", req.OwnerHome, req.OwnerPath)
	}
	joined := strings.Join(req.OwnerEnv, "\n")
	if !strings.Contains(joined, "ZN_GO_BIN=/tmp/fake-zn") || !strings.Contains(joined, "GIT_CEILING_DIRECTORIES=/tmp") || strings.Contains(joined, "UNRELATED=") {
		t.Fatalf("unexpected OwnerEnv: %v", req.OwnerEnv)
	}
	// Default daemon (named=false) must not forward OwnerEnv fence vars.
	var defReq live.Request
	if err := populateAppRequest(&defReq, o, false, opts); err != nil {
		t.Fatalf("populateAppRequest(named=false): %v", err)
	}
	if len(defReq.OwnerEnv) != 0 {
		t.Fatalf("default daemon populated OwnerEnv: %v", defReq.OwnerEnv)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestCheckOwnerCanonicalPage(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git", "worktrees", "w"), 0o755); err != nil {
		t.Fatal(err)
	}
	repoPage := seedAppFiles(t, repo, "canonical")
	wt := filepath.Join(repo, ".worktree", "w")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "worktrees", "w", "commondir"), []byte("../..\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+filepath.Join(repo, ".git", "worktrees", "w")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wtPage := seedAppFiles(t, wt, "worktree")
	customPage := filepath.Join(base, "custom.html")
	if err := os.WriteFile(customPage, []byte("<p>custom</p>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	embeddedRoot := filepath.Join(base, "embedded")
	embeddedPage := seedAppFiles(t, embeddedRoot, "embedded")
	hostRepo := filepath.Join(base, "host-repo")
	if err := os.MkdirAll(filepath.Join(hostRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ZN_LIVE_ROOT", "")
	if err := checkOwnerCanonicalPage(repoPage, true, repo, ""); err != nil {
		t.Fatalf("canonical page rejected: %v", err)
	}
	for _, tc := range []struct {
		name string
		page string
		cwd  string
		app  string
	}{
		{"worktree page", wtPage, repo, ""},
		{"custom page", customPage, repo, ""},
		{"missing page", filepath.Join(base, "missing.html"), repo, ""},
		{"embedded ignored when repo has page", embeddedPage, repo, embeddedRoot},
	} {
		err := checkOwnerCanonicalPage(tc.page, true, tc.cwd, tc.app)
		var pe *web.ErrPage
		if !errors.As(err, &pe) || !strings.Contains(pe.Why, "owner mode requires the canonical checkout app page") {
			t.Errorf("%s: got %v, want *web.ErrPage canonical refusal", tc.name, err)
		}
	}
	if err := checkOwnerCanonicalPage(embeddedPage, true, hostRepo, embeddedRoot); err != nil {
		t.Fatalf("host-repo embedded appRoot fallback rejected: %v", err)
	}
	if err := checkOwnerCanonicalPage(wtPage, false, repo, ""); err != nil {
		t.Fatalf("explicit=false should skip check, got %v", err)
	}
}

func TestHandleAppEmptyCanonicalRepoRefusal(t *testing.T) {
	t.Parallel()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	page := seedAppFiles(t, dir, "canonical")
	a := &appd{
		core:          live.New(live.Config{}),
		dir:           dir,
		root:          "",
		canonicalRepo: "",
		named:         true,
		stderr:        io.Discard,
	}
	_, _, err := a.handleApp(live.Request{Op: "app", Owner: true, Page: page})
	var pe *web.ErrPage
	if !errors.As(err, &pe) {
		t.Fatalf("handleApp error = %v, want *web.ErrPage", err)
	}
	if !strings.Contains(strings.ToLower(pe.Why), "no canonical repo") || !strings.Contains(pe.Why, "zn live shutdown") {
		t.Fatalf("handleApp ErrPage.Why = %q, want 'no canonical repo' and 'zn live shutdown'", pe.Why)
	}
}
