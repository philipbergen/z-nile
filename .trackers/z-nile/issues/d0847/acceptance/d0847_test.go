// Black-box acceptance tests for d0847 (canonical checkout detection with .cache/.git fence sentinel).
// check.sh runs this file from z-nile/go inside pickman_signal_jail with D0847_TOP set to the checkout root.
// Standard library only.
package d0847

import (
	"bytes"
	"context"
	"encoding/json"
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

func d0847GoRoot(t *testing.T) string {
	t.Helper()
	top := os.Getenv("D0847_TOP")
	if top == "" {
		t.Fatal("D0847_TOP is not set: run this file through d0847/check.sh")
	}
	return filepath.Join(top, "z-nile", "go")
}

func d0847RealTempDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if r, err := filepath.EvalSymlinks(d); err == nil {
		return r
	}
	return d
}

func d0847Write(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func d0847SeedApp(t *testing.T, root, marker string) string {
	t.Helper()
	p := filepath.Join(root, "z-nile", "app", "index.html")
	d0847Write(t, p, "<p>"+marker+"</p>\n", 0o644)
	d0847Write(t, filepath.Join(root, "z-nile", "app", "live.js"), "// "+marker+"\n", 0o644)
	return p
}

func d0847EnvWithout(extra ...string) []string {
	drop := map[string]bool{
		"ZN_LIVE_ROOT":                true,
		"ZN_LIVE_DIR":                 true,
		"ZN_LIVE_BIN":                 true,
		"ZN_LIVE":                     true,
		"ZN_LIVE_NO_START":            true,
		"ZN_WORKER":                   true,
		"ZN_DISPATCH":                 true,
		"ZN_APPROVE_SESSION":          true,
		"CLAUDECODE":                  true,
		"AI_AGENT":                    true,
		"CLAUDE_CODE_SESSION_ID":      true,
		"CURSOR_AGENT":                true,
		"GROK_SESSION_ID":             true,
		"KIMI_SESSION_ID":             true,
		"KIMI_CODE_SESSION_ID":        true,
		"ANTIGRAVITY_AGENT":           true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"PICKMAN_FENCE_SPECS":         true,
		"PICKMAN_TEST_FENCE":          true,
		"ZN_BOUNDED_DEADLINE":         true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra))
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || drop[k] || strings.HasPrefix(k, "ZN_DISPATCH") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, extra...)
}

// d0847RunGoOverlay executes a single test function from a temporary Go test file overlaid onto pkg
// without writing anything into the repository.
func d0847RunGoOverlay(t *testing.T, goRoot, pkg, virtualName, testName, src string, env []string) (int, string, string) {
	t.Helper()
	tmp := d0847RealTempDir(t)
	probePath := filepath.Join(tmp, virtualName)
	d0847Write(t, probePath, src, 0o644)
	virtualPath := filepath.Join(goRoot, filepath.FromSlash(strings.TrimPrefix(pkg, "./")), virtualName)
	ov := struct {
		Replace map[string]string
	}{
		Replace: map[string]string{virtualPath: probePath},
	}
	ovBytes, err := json.Marshal(ov)
	if err != nil {
		t.Fatalf("marshal overlay: %v", err)
	}
	ovPath := filepath.Join(tmp, "overlay.json")
	d0847Write(t, ovPath, string(ovBytes), 0o644)
	cmd := exec.Command("go", "test", "-overlay="+ovPath, "-count=1", "-v", "-run", "^"+testName+"$", pkg)
	cmd.Dir = goRoot
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("go test -overlay failed: %v", err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func d0847StartDaemon(t *testing.T, znliveBin, stateDir, sockDir, cwd string, env []string, extraArgs ...string) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	args := append([]string{"serve", "--dir", stateDir, "--sock-dir", sockDir}, extraArgs...)
	cmd := exec.CommandContext(ctx, znliveBin, args...)
	cmd.Dir = cwd
	cmd.Env = env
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
	ptrPath := filepath.Join(stateDir, "socket")
	for i := 0; i < 300; i++ {
		if raw, err := os.ReadFile(ptrPath); err == nil {
			if p := strings.TrimSpace(string(raw)); p != "" {
				if c, derr := net.DialTimeout("unix", p, 100*time.Millisecond); derr == nil {
					_ = c.Close()
					return stop
				}
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("daemon socket not ready at %s; stderr:\n%s", ptrPath, stderr.String())
	return stop
}

func TestD0847AC1_IsDefaultDirPastCacheSentinel(t *testing.T) {
	goRoot := d0847GoRoot(t)
	base := d0847RealTempDir(t)

	// Main repo with .cache/.git fence sentinel and .cache/live.
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git", "worktrees", "w"), 0o755); err != nil {
		t.Fatal(err)
	}
	liveDir := filepath.Join(repo, ".cache", "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	d0847Write(t, filepath.Join(repo, ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)

	// Symlink pointing to repo/.cache/live.
	symLive := filepath.Join(base, "sym-live")
	if err := os.Symlink(liveDir, symLive); err != nil {
		t.Fatal(err)
	}

	// Linked worktree with its own .cache/live and sentinel.
	wt := filepath.Join(repo, ".worktree", "w")
	d0847Write(t, filepath.Join(repo, ".git", "worktrees", "w", "commondir"), "../..\n", 0o644)
	d0847Write(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(repo, ".git", "worktrees", "w")+"\n", 0o644)
	wtLive := filepath.Join(wt, ".cache", "live")
	if err := os.MkdirAll(wtLive, 0o700); err != nil {
		t.Fatal(err)
	}
	d0847Write(t, filepath.Join(wt, ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)

	// Non-default directories.
	customInCache := filepath.Join(repo, ".cache", "custom-live")
	otherLive := filepath.Join(repo, "other", "live")
	for _, d := range []string{customInCache, otherLive} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	d0847Write(t, filepath.Join(repo, "other", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)

	// Fenced repo root whose own .git is a sentinel.
	fenced := filepath.Join(base, "fenced")
	fencedLive := filepath.Join(fenced, ".cache", "live")
	if err := os.MkdirAll(fencedLive, 0o700); err != nil {
		t.Fatal(err)
	}
	d0847Write(t, filepath.Join(fenced, ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)
	d0847Write(t, filepath.Join(fenced, ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)

	// Subdirectory inside a real outer repo carrying its own .cache/.git sentinel.
	subLive := filepath.Join(repo, "sub", ".cache", "live")
	if err := os.MkdirAll(subLive, 0o700); err != nil {
		t.Fatal(err)
	}
	d0847Write(t, filepath.Join(repo, "sub", ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)

	probe := `package where_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"znile/internal/where"
)

// serial: changes env with t.Setenv
func TestD0847ProbeAC1(t *testing.T) {
	t.Setenv("ZN_LIVE_ROOT", "")
	liveDir := os.Getenv("D0847_LIVE")
	if _, err := where.MainCheckout(filepath.Dir(liveDir)); !errors.Is(err, where.ErrNoRepo) {
		t.Fatalf("MainCheckout(.cache) = %v, want ErrNoRepo", err)
	}
	checks := []struct {
		name string
		dir  string
		want bool
	}{
		{"default with sentinel", liveDir, true},
		{"symlink to default with sentinel", os.Getenv("D0847_SYM"), true},
		{"linked worktree .cache/live", os.Getenv("D0847_WT"), false},
		{"repo/.cache/custom-live", os.Getenv("D0847_CUSTOM"), false},
		{"repo/other/live with sentinel", os.Getenv("D0847_OTHER"), false},
		{"fenced root .cache/live", os.Getenv("D0847_FENCED"), false},
		{"outer repo sub/.cache/live", os.Getenv("D0847_SUB"), false},
	}
	for _, c := range checks {
		if got := where.IsDefaultDir(c.dir, "/"); got != c.want {
			t.Errorf("%s: IsDefaultDir(%q, \"/\") = %v, want %v", c.name, c.dir, got, c.want)
		}
	}
}
`
	env := d0847EnvWithout(
		"D0847_LIVE="+liveDir,
		"D0847_SYM="+symLive,
		"D0847_WT="+wtLive,
		"D0847_CUSTOM="+customInCache,
		"D0847_OTHER="+otherLive,
		"D0847_FENCED="+fencedLive,
		"D0847_SUB="+subLive,
	)
	code, out, errOut := d0847RunGoOverlay(t, goRoot, "./internal/where", "d0847_ac1_probe_test.go", "TestD0847ProbeAC1", probe, env)
	if code != 0 || !strings.Contains(out, "--- PASS: TestD0847ProbeAC1") {
		t.Fatalf("AC1 probe failed (code=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
}

func TestD0847AC2_AutostartedServeRecognizesCanonicalOwner(t *testing.T) {
	goRoot := d0847GoRoot(t)
	base := d0847RealTempDir(t)

	znliveBin := filepath.Join(base, "znlive")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", znliveBin, "./cmd/znlive")
	build.Dir = goRoot
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build znlive failed (%v):\n%s", err, string(out))
	}

	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	d0847SeedApp(t, repo, "canonical-d0847")
	liveDir := filepath.Join(repo, ".cache", "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	d0847Write(t, filepath.Join(repo, ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)

	sockDir, err := os.MkdirTemp("", "d0847-s-")
	if err != nil {
		t.Fatal(err)
	}
	if r, rerr := filepath.EvalSymlinks(sockDir); rerr == nil {
		sockDir = r
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	// Launch znlive serve from "/" with ZN_LIVE_ROOT and ZN_LIVE_DIR stripped (matching autostart.go).
	serveEnv := d0847EnvWithout("ZN_LIVE_ALLOW_DEFAULT=1")
	stop := d0847StartDaemon(t, znliveBin, liveDir, sockDir, "/", serveEnv)
	defer stop()

	probe := `package livecmd_test

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"znile/internal/livecmd"
)

// serial: changes cwd and env
func TestD0847ProbeAC2(t *testing.T) {
	t.Chdir(os.Getenv("D0847_REPO"))
	t.Setenv("ZN_LIVE_ROOT", "")
	t.Setenv("ZN_LIVE_DIR", "")
	t.Setenv("ZN_LIVE_ALLOW_DEFAULT", "1")
	t.Setenv("ZN_LIVE_SOCKDIR", os.Getenv("D0847_SOCKDIR"))
	yes := true
	var out, errb bytes.Buffer
	code := livecmd.RunApp([]string{"--owner"}, livecmd.Options{
		Stdout:    &out,
		Stderr:    &errb,
		StdinTTY:  &yes,
		StdoutTTY: &yes,
		Env:       os.Environ(),
	})
	if code != livecmd.ExitOK {
		t.Fatalf("RunApp --owner failed: code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	if err := os.WriteFile(os.Getenv("D0847_URL_OUT"), []byte(strings.TrimSpace(out.String())), 0o600); err != nil {
		t.Fatal(err)
	}
}
`
	urlFile := filepath.Join(base, "url.txt")
	env := d0847EnvWithout(
		"ZN_LIVE_ALLOW_DEFAULT=1",
		"ZN_LIVE_SOCKDIR="+sockDir,
		"D0847_REPO="+repo,
		"D0847_SOCKDIR="+sockDir,
		"D0847_URL_OUT="+urlFile,
	)
	code, out, errOut := d0847RunGoOverlay(t, goRoot, "./internal/livecmd", "d0847_ac2_probe_test.go", "TestD0847ProbeAC2", probe, env)
	if code != 0 || !strings.Contains(out, "--- PASS: TestD0847ProbeAC2") {
		t.Fatalf("AC2 probe failed (code=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	rawURL, err := os.ReadFile(urlFile)
	if err != nil {
		t.Fatalf("read url file: %v", err)
	}
	url := strings.TrimSpace(string(rawURL))
	baseURL, tok, ok := strings.Cut(url, "#t=")
	if !ok || !hex64Re.MatchString(tok) {
		t.Fatalf("expected #t=<64-hex> URL, got %q", url)
	}
	req, _ := http.NewRequest(http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/approve", strings.NewReader(`{}`))
	req.Header.Set("Origin", strings.TrimRight(baseURL, "/"))
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("X-Zn-Token", tok)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("POST /api/approve: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /api/approve with issued token = %d, want 400", resp.StatusCode)
	}
}

func TestD0847AC3_OwnerChecksCallerCWDAndEmptyCanonicalRepo(t *testing.T) {
	goRoot := d0847GoRoot(t)
	base := d0847RealTempDir(t)

	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git", "worktrees", "w"), 0o755); err != nil {
		t.Fatal(err)
	}
	repoPage := d0847SeedApp(t, repo, "canonical")
	wt := filepath.Join(repo, ".worktree", "w")
	d0847Write(t, filepath.Join(repo, ".git", "worktrees", "w", "commondir"), "../..\n", 0o644)
	d0847Write(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(repo, ".git", "worktrees", "w")+"\n", 0o644)
	wtPage := d0847SeedApp(t, wt, "worktree")

	znliveBin := filepath.Join(base, "znlive")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", znliveBin, "./cmd/znlive")
	build.Dir = goRoot
	if bOut, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build znlive failed (%v):\n%s", err, string(bOut))
	}
	namedDir := filepath.Join(base, "named-live")
	if err := os.MkdirAll(namedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sockDir, err := os.MkdirTemp("", "d0847-n-")
	if err != nil {
		t.Fatal(err)
	}
	if r, rerr := filepath.EvalSymlinks(sockDir); rerr == nil {
		sockDir = r
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	stop := d0847StartDaemon(t, znliveBin, namedDir, sockDir, "/", d0847EnvWithout())
	defer stop()

	probe := `package livecmd_test

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"znile/internal/livecmd"
)

// serial: changes cwd and env
func TestD0847ProbeAC3(t *testing.T) {
	t.Chdir(os.Getenv("D0847_REPO"))
	t.Setenv("ZN_LIVE_ROOT", "")
	t.Setenv("ZN_LIVE_DIR", "")
	t.Setenv("ZN_LIVE_ALLOW_DEFAULT", "1")
	t.Setenv("ZN_LIVE_NO_START", "1")
	t.Setenv("ZN_LIVE_SOCKDIR", os.Getenv("D0847_SOCKDIR"))
	yes := true

	// Part A: Client refuses non-canonical --page against caller CWD before starting any daemon.
	var out, errb bytes.Buffer
	code := livecmd.RunApp([]string{"--owner", "--page", os.Getenv("D0847_WT_PAGE")}, livecmd.Options{
		Stdout:    &out,
		Stderr:    &errb,
		StdinTTY:  &yes,
		StdoutTTY: &yes,
		Env:       os.Environ(),
	})
	if code != livecmd.ExitUsage || strings.Contains(out.String(), "#t=") || !strings.Contains(errb.String(), "owner mode requires the canonical checkout app page") {
		t.Errorf("Part A client non-canonical --owner: code=%d out=%q err=%q (want exit 2, canonical page refusal)", code, out.String(), errb.String())
	}

	// Part B: Running daemon with no canonicalRepo reports missing canonical repo (and zn live shutdown).
	out.Reset()
	errb.Reset()
	code = livecmd.RunApp([]string{"--owner", "--dir", os.Getenv("D0847_NAMED_DIR"), "--page", os.Getenv("D0847_REPO_PAGE")}, livecmd.Options{
		Stdout:    &out,
		Stderr:    &errb,
		StdinTTY:  &yes,
		StdoutTTY: &yes,
		Env:       os.Environ(),
	})
	if code != livecmd.ExitUsage || strings.Contains(out.String(), "#t=") ||
		!strings.Contains(strings.ToLower(errb.String()), "no canonical repo") ||
		!strings.Contains(errb.String(), "zn live shutdown") {
		t.Errorf("Part B empty canonicalRepo daemon refusal: code=%d out=%q err=%q (want exit 2 naming no canonical repo and zn live shutdown)", code, out.String(), errb.String())
	}
}
`
	env := d0847EnvWithout(
		"ZN_LIVE_ALLOW_DEFAULT=1",
		"ZN_LIVE_NO_START=1",
		"ZN_LIVE_SOCKDIR="+sockDir,
		"D0847_REPO="+repo,
		"D0847_REPO_PAGE="+repoPage,
		"D0847_WT_PAGE="+wtPage,
		"D0847_NAMED_DIR="+namedDir,
		"D0847_SOCKDIR="+sockDir,
	)
	code, out, errOut := d0847RunGoOverlay(t, goRoot, "./internal/livecmd", "d0847_ac3_probe_test.go", "TestD0847ProbeAC3", probe, env)
	if code != 0 || !strings.Contains(out, "--- PASS: TestD0847ProbeAC3") {
		t.Fatalf("AC3 probe failed (code=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
}
