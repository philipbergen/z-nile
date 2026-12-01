package livecmd

import (
	"bytes"
	"context"
	"io"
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

func httpGet(t *testing.T, url string) (int, string) {
	t.Helper()
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// TestAppdRootRule verifies that for the default state folder the page must lie in the repository, its worktrees, or ExtraRoot.
func TestAppdRootRule(t *testing.T) {
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	mk := func(base string) string {
		d := filepath.Join(base, "z-nile", "app")
		os.MkdirAll(d, 0o700)
		p := filepath.Join(d, "index.html")
		os.WriteFile(p, []byte("<p>"+base+"</p>"), 0o600)
		os.WriteFile(filepath.Join(d, "live.js"), []byte("var x;"), 0o600)
		return p
	}
	mainPage, wt, outside := mk(root), mk(filepath.Join(root, ".worktree", "w1")), mk(t.TempDir())
	appRoot := t.TempDir()
	appRoot, _ = filepath.EvalSymlinks(appRoot)
	embeddedPage := mk(appRoot)

	state := filepath.Join(root, ".cache", "live")
	os.MkdirAll(state, 0o700)
	ctx, cancel := context.WithCancel(context.Background())
	a := &appd{ctx: ctx, core: live.New(live.Config{}), dir: state, root: root, appRoot: appRoot, stderr: io.Discard}
	t.Cleanup(func() { cancel(); a.close() })
	if _, err := a.ensure(0, outside); err == nil || !web.IsPage(err) {
		t.Fatalf("a page outside the repository: %v", err)
	}
	if a.h != nil {
		t.Fatal("a refused first page still opened a port")
	}
	addr, err := a.ensure(0, wt)
	if err != nil {
		t.Fatal(err)
	}
	if _, body := httpGet(t, "http://"+addr+"/"); !strings.Contains(body, "w1") {
		t.Fatalf("worktree page: %q", body)
	}
	if _, err := a.ensure(0, embeddedPage); err != nil {
		t.Fatalf("embedded AppRoot page refused: %v", err)
	}
	if _, body := httpGet(t, "http://"+addr+"/"); !strings.Contains(body, appRoot) {
		t.Fatalf("embedded page: %q", body)
	}
	if _, err := a.ensure(0, outside); err == nil {
		t.Fatal("a swap to a page outside the repository was accepted")
	}
	// Restore worktree page, then delete worktree: main checkout's page answers as fallback.
	if _, err := a.ensure(0, wt); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(filepath.Join(root, ".worktree"))
	code, body := httpGet(t, "http://"+addr+"/")
	if code != 200 || body != "<p>"+root+"</p>" {
		t.Fatalf("fallback: %d %q", code, body)
	}
	_ = mainPage
}

func TestUnknownOpMessage(t *testing.T) {
	var out, errb bytes.Buffer
	res := wire.Result{Reply: live.Reply{"ok": false, "refused": "usage", "why": "unknown op app"}}
	code := refusal("app", "/x", res, &out, &errb)
	if code != ExitUnavailable || !strings.Contains(errb.String(), "older build") {
		t.Fatalf("%d %q", code, errb.String())
	}
}

func TestDaemonEnvKeepsTZ(t *testing.T) {
	got := daemonEnv([]string{"TZ=Asia/Kolkata", "CLAUDECODE=1", "PATH=/bin", "LC_ALL=C", "TMPDIR=/x", "ZN_WORKER=w"})
	if strings.Join(got, " ") != "TZ=Asia/Kolkata PATH=/bin LC_ALL=C" {
		t.Fatalf("%v", got)
	}
}

func TestRunLiveUsageAndUnknown(t *testing.T) {
	var out, errb bytes.Buffer
	code := RunLive(nil, Options{Stdout: &out, Stderr: &errb})
	if code != ExitUsage || !strings.Contains(errb.String(), "|app|") {
		t.Fatalf("empty RunLive: code=%d err=%q", code, errb.String())
	}
	errb.Reset()
	code = RunLive([]string{"bogus"}, Options{Stdout: &out, Stderr: &errb})
	if code != ExitUsage || !strings.Contains(errb.String(), "unknown command") {
		t.Fatalf("unknown op: code=%d err=%q", code, errb.String())
	}
}

func TestAppPagePrefersAppRoot(t *testing.T) {
	dir := t.TempDir()
	appDir := filepath.Join(dir, "z-nile", "app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	idx := filepath.Join(appDir, "index.html")
	if err := os.WriteFile(idx, []byte("<h1>embedded</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := appPage("", dir)
	if err != nil {
		t.Fatalf("appPage: %v", err)
	}
	want, _ := filepath.Abs(idx)
	if got != want {
		t.Fatalf("appPage = %q, want %q", got, want)
	}
}
