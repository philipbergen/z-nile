package livecmd

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/web"
	"znile/internal/where"
)

func TestClassifyBinaryChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "znlive")
	if err := os.WriteFile(bin, []byte("binary-v1"), 0o755); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(bin)
	if err != nil {
		t.Fatal(err)
	}

	// Unchanged file.
	cur, err := os.Stat(bin)
	if err != nil {
		t.Fatal(err)
	}
	if replaced, execOK, reason := classifyBinaryChange(first, cur, nil); replaced || execOK || reason != "" {
		t.Fatalf("unchanged: got (%v, %v, %q), want (false, false, \"\")", replaced, execOK, reason)
	}

	// Replaced with valid executable of different size.
	next := filepath.Join(dir, "znlive.new")
	if err := os.WriteFile(next, []byte("binary-v2-longer"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, bin); err != nil {
		t.Fatal(err)
	}
	cur, err = os.Stat(bin)
	if err != nil {
		t.Fatal(err)
	}
	if replaced, execOK, _ := classifyBinaryChange(first, cur, nil); !replaced || !execOK {
		t.Fatalf("valid replacement: got (%v, %v), want (true, true)", replaced, execOK)
	}

	// Same inode/size but different mtime triggers replacement.
	later := first.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(bin, later, later); err != nil {
		t.Fatal(err)
	}
	cur2, err := os.Stat(bin)
	if err != nil {
		t.Fatal(err)
	}
	if replaced, execOK, _ := classifyBinaryChange(cur, cur2, nil); !replaced || !execOK {
		t.Fatalf("mtime change: got (%v, %v), want (true, true)", replaced, execOK)
	}

	// Non-executable replacement.
	nonExec := filepath.Join(dir, "nonexec")
	if err := os.WriteFile(nonExec, []byte("not-exec"), 0o644); err != nil {
		t.Fatal(err)
	}
	curNonExec, err := os.Stat(nonExec)
	if err != nil {
		t.Fatal(err)
	}
	if replaced, execOK, reason := classifyBinaryChange(first, curNonExec, nil); !replaced || execOK || reason == "" {
		t.Fatalf("non-executable: got (%v, %v, %q), want (true, false, non-empty)", replaced, execOK, reason)
	}

	// Empty executable file.
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	curEmpty, err := os.Stat(empty)
	if err != nil {
		t.Fatal(err)
	}
	if replaced, execOK, reason := classifyBinaryChange(first, curEmpty, nil); !replaced || execOK || reason == "" {
		t.Fatalf("empty: got (%v, %v, %q), want (true, false, non-empty)", replaced, execOK, reason)
	}

	// Directory.
	curDir, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if replaced, execOK, reason := classifyBinaryChange(first, curDir, nil); !replaced || execOK || reason == "" {
		t.Fatalf("directory: got (%v, %v, %q), want (true, false, non-empty)", replaced, execOK, reason)
	}

	// Stat error (missing file).
	if replaced, execOK, reason := classifyBinaryChange(first, nil, errors.New("no such file")); !replaced || execOK || reason == "" {
		t.Fatalf("stat error: got (%v, %v, %q), want (true, false, non-empty)", replaced, execOK, reason)
	}
}

func TestReexecArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		self        string
		origArgs    []string
		servePrefix []string
		stateDir    string
		sockDir     string
		repoRoot    string
		poolScratch string
		hs          appState
		want        []string
	}{
		{
			name:     "http-off preserves flags and normalizes paths",
			self:     "/abs/bin/znlive",
			origArgs: []string{"znlive", "serve", "--dir", "rel/state", "--sock-dir=rel/sock", "--idle-exit", "30s"},
			stateDir: "/abs/state",
			sockDir:  "/abs/sock",
			hs:       appState{Serving: false},
			want:     []string{"/abs/bin/znlive", "serve", "--dir", "/abs/state", "--sock-dir=/abs/sock", "--idle-exit", "30s"},
		},
		{
			name:        "dynamic app adds http port and page",
			self:        "/abs/bin/znlive",
			origArgs:    []string{"znlive", "serve", "--dir", "/abs/state", "--repo-root", "rel/repo", "--pool-scratch=rel/scratch"},
			stateDir:    "/abs/state",
			repoRoot:    "/abs/repo",
			poolScratch: "/abs/scratch",
			hs:          appState{Serving: true, Port: 41234, Page: "/abs/repo/z-nile/app/index.html"},
			want:        []string{"/abs/bin/znlive", "serve", "--dir", "/abs/state", "--repo-root", "/abs/repo", "--pool-scratch=/abs/scratch", "--http", "--port", "41234", "--page", "/abs/repo/z-nile/app/index.html"},
		},
		{
			name:     "strips stale http port and page flags in both forms",
			self:     "/abs/bin/znlive",
			origArgs: []string{"znlive", "serve", "--http", "--port", "0", "--page=/old/index.html", "-http=true", "-port=9999", "-page", "/other/index.html", "--check-every", "500ms"},
			hs:       appState{Serving: true, Port: 51234, Page: "/new/index.html"},
			want:     []string{"/abs/bin/znlive", "serve", "--check-every", "500ms", "--http", "--port", "51234", "--page", "/new/index.html"},
		},
		{
			name:        "standalone zn live serve prefix and omitted page",
			self:        "/abs/bin/zn",
			origArgs:    []string{"zn", "live", "serve", "--dir", "/abs/state", "--http", "--port", "0"},
			servePrefix: []string{"live"},
			stateDir:    "/abs/state",
			hs:          appState{Serving: true, Port: 49999, Page: ""},
			want:        []string{"/abs/bin/zn", "live", "serve", "--dir", "/abs/state", "--http", "--port", "49999"},
		},
		{
			name:     "appends --dir when omitted from origArgs",
			self:     "/abs/bin/znlive",
			origArgs: []string{"znlive", "serve", "--http"},
			stateDir: "/abs/repo/.cache/live",
			hs:       appState{Serving: true, Port: 41234, Page: "/abs/repo/z-nile/app/index.html"},
			want:     []string{"/abs/bin/znlive", "serve", "--dir", "/abs/repo/.cache/live", "--http", "--port", "41234", "--page", "/abs/repo/z-nile/app/index.html"},
		},
		{
			name:     "drops bare -- before appended flags",
			self:     "/abs/bin/znlive",
			origArgs: []string{"znlive", "serve", "--http", "--"},
			stateDir: "/abs/repo/.cache/live",
			hs:       appState{Serving: true, Port: 41234, Page: ""},
			want:     []string{"/abs/bin/znlive", "serve", "--dir", "/abs/repo/.cache/live", "--http", "--port", "41234"},
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := reexecArgs(tc.self, tc.origArgs, tc.servePrefix, tc.stateDir, tc.sockDir, tc.repoRoot, tc.poolScratch, tc.hs)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("reexecArgs:\n got: %q\nwant: %q", got, tc.want)
			}
		})
	}
}

func TestReexecEnv(t *testing.T) {
	t.Parallel()
	base := []string{
		"PATH=/usr/bin",
		envInheritLockFD + "=99",
		"HOME=/tmp/home",
		envInheritHTTPFD + "=88",
	}
	got := reexecEnv(base, 5, 7)
	want := []string{
		"PATH=/usr/bin",
		"HOME=/tmp/home",
		envInheritLockFD + "=5",
		envInheritHTTPFD + "=7",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reexecEnv(5, 7) = %q, want %q", got, want)
	}

	gotNoHTTP := reexecEnv(base, 4, -1)
	for _, kv := range gotNoHTTP {
		if strings.HasPrefix(kv, envInheritHTTPFD+"=") {
			t.Fatalf("unexpected HTTP fd in env when httpFD=-1: %q", gotNoHTTP)
		}
	}
	wantNoHTTP := []string{
		"PATH=/usr/bin",
		"HOME=/tmp/home",
		envInheritLockFD + "=4",
	}
	if !reflect.DeepEqual(gotNoHTTP, wantNoHTTP) {
		t.Fatalf("reexecEnv(4, -1) = %q, want %q", gotNoHTTP, wantNoHTTP)
	}
}

// TestIsDefaultDirFromRoot verifies that passing --dir <main>/.cache/live from cwd "/" keeps named == false.
// serial: clears ZN_LIVE_ROOT via t.Setenv
func TestIsDefaultDirFromRoot(t *testing.T) {
	t.Setenv("ZN_LIVE_ROOT", "")
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	liveDir := filepath.Join(repo, ".cache", "live")
	if err := os.MkdirAll(liveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if !where.IsDefaultDir(liveDir, "/") {
		t.Fatalf("IsDefaultDir(%q, \"/\") = false, want true", liveDir)
	}
	throwaway := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(throwaway, 0o755); err != nil {
		t.Fatal(err)
	}
	if where.IsDefaultDir(throwaway, "/") {
		t.Fatalf("IsDefaultDir(%q, \"/\") = true, want false", throwaway)
	}
}

func TestAppdSnapshotClearsDeletedWorktreePage(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	mainPage := filepath.Join(repo, "z-nile", "app", "index.html")
	if err := os.MkdirAll(filepath.Dir(mainPage), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mainPage, []byte("<!doctype html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	wtPage := filepath.Join(repo, ".worktree", "R9999", "z-nile", "app", "index.html")
	if err := os.MkdirAll(filepath.Dir(wtPage), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wtPage, []byte("<!doctype html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := &appd{
		root:    repo,
		h:       &web.Handler{},
		addr:    "127.0.0.1:41234",
		page:    wtPage,
		lnDupFD: -1,
	}
	// While worktree page exists, snapshot preserves it.
	hs, _ := a.snapshot()
	if hs.Page != wtPage {
		t.Fatalf("existing worktree page: got %q, want %q", hs.Page, wtPage)
	}

	// Once worktree is pruned, snapshot clears page so exec falls back to main checkout page.
	if err := os.RemoveAll(filepath.Join(repo, ".worktree", "R9999")); err != nil {
		t.Fatal(err)
	}
	hs, _ = a.snapshot()
	if hs.Page != "" {
		t.Fatalf("deleted worktree page: got %q, want empty", hs.Page)
	}
	if !hs.Serving || hs.Port != 41234 {
		t.Fatalf("snapshot lost serving/port: %+v", hs)
	}
}

func TestCleanupExitFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	httpFile := filepath.Join(dir, "http")
	sockFile := filepath.Join(dir, "live.sock")
	if err := os.WriteFile(httpFile, []byte("127.0.0.1:41234\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sockFile, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	cleanupExitFiles(dir, sockFile)
	if _, err := os.Stat(httpFile); !os.IsNotExist(err) {
		t.Fatalf("http file still exists after cleanupExitFiles: %v", err)
	}
	if _, err := os.Stat(sockFile); !os.IsNotExist(err) {
		t.Fatalf("socket file still exists after cleanupExitFiles: %v", err)
	}
}

// TestTakeInheritedLockRejections verifies takeInheritedLock rejects bad FDs and inode mismatches and unsets the env var.
// serial: mutates ZN_LIVE_INHERIT_LOCK_FD via t.Setenv
func TestTakeInheritedLockRejections(t *testing.T) {
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "lock")
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	// Bad FD value (< 3).
	t.Setenv(envInheritLockFD, "2")
	if f, ok := takeInheritedLock(lockPath); ok || f != nil {
		t.Fatalf("fd=2: got (%v, %v), want (nil, false)", f, ok)
	}
	if v := os.Getenv(envInheritLockFD); v != "" {
		t.Fatalf("env var not unset after rejection: %q", v)
	}

	// Inode mismatch: open a different file and pass its fd.
	otherPath := filepath.Join(dir, "other")
	other, err := os.OpenFile(otherPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	t.Setenv(envInheritLockFD, strconv.Itoa(int(other.Fd())))
	if f, ok := takeInheritedLock(lockPath); ok || f != nil {
		t.Fatalf("inode mismatch: got (%v, %v), want (nil, false)", f, ok)
	}
	if v := os.Getenv(envInheritLockFD); v != "" {
		t.Fatalf("env var not unset after inode mismatch: %q", v)
	}
}

// TestTakeInheritedHTTPRejections verifies takeInheritedHTTP rejects bad FDs and port mismatches and unsets the env var.
// serial: mutates ZN_LIVE_INHERIT_HTTP_FD via t.Setenv
func TestTakeInheritedHTTPRejections(t *testing.T) {
	// Bad FD value.
	t.Setenv(envInheritHTTPFD, "not-an-int")
	if ln := takeInheritedHTTP(0); ln != nil {
		_ = ln.Close()
		t.Fatalf("bad fd: got non-nil listener")
	}
	if v := os.Getenv(envInheritHTTPFD); v != "" {
		t.Fatalf("env var not unset after bad fd: %q", v)
	}

	// Wrong port: dup a real loopback listener and ask for a different port.
	orig, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer orig.Close()
	dupFD, err := dupListenerFD(orig)
	if err != nil {
		t.Fatal(err)
	}
	actualPort := orig.Addr().(*net.TCPAddr).Port
	wrongPort := actualPort + 1
	if wrongPort >= 65535 {
		wrongPort = actualPort - 1
	}
	t.Setenv(envInheritHTTPFD, strconv.Itoa(dupFD))
	if ln := takeInheritedHTTP(wrongPort); ln != nil {
		_ = ln.Close()
		t.Fatalf("wrong port %d (actual %d): got non-nil listener", wrongPort, actualPort)
	}
	if v := os.Getenv(envInheritHTTPFD); v != "" {
		t.Fatalf("env var not unset after wrong port: %q", v)
	}
	// dupFD was closed by takeInheritedHTTP on mismatch; closing again should return EBADF.
	if err := syscall.Close(dupFD); err == nil {
		t.Fatalf("expected dupFD to be closed by takeInheritedHTTP")
	}
}
