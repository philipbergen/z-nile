package f0884accept

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/livecmd"
	"znile/internal/statebus"
	"znile/internal/trackerindex"
	"znile/internal/web"
)

func TestMain(m *testing.M) {
	if os.Getenv("ZN_F0884_SERVE_HELPER") == "1" {
		args := strings.Split(os.Getenv("ZN_F0884_SERVE_ARGS"), "\x1f")
		code := livecmd.RunLive(args, livecmd.Options{
			Stdout: os.Stdout,
			Stderr: os.Stderr,
		})
		os.Exit(code)
	}
	os.Exit(m.Run())
}

type diskSnapFixture struct {
	t           *testing.T
	repo        string
	liveDir     string
	snapPath    string
	viewsPath   string
	gitCalls    atomic.Int64
	rebuilds    atomic.Int64
	inFlight    atomic.Int64
	maxInFlight atomic.Int64

	gateMu  sync.Mutex
	gateCh  chan struct{}
	entered chan struct{}
	armGate bool
}

func stripWrapperFromPath(p string) string {
	var kept []string
	for _, seg := range filepath.SplitList(p) {
		norm := filepath.ToSlash(filepath.Clean(seg))
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		kept = append(kept, seg)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func findRealGit(t *testing.T) (string, string) {
	t.Helper()
	cleanPath := stripWrapperFromPath(os.Getenv("PATH"))
	if g := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); g != "" && !strings.HasSuffix(filepath.ToSlash(g), "/z-nile/bin/git") {
		if st, err := os.Stat(g); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return g, cleanPath
		}
	}
	for _, dir := range filepath.SplitList(cleanPath) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand, cleanPath
		}
	}
	t.Fatalf("no real git binary found in PATH %q", cleanPath)
	return "", cleanPath
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	realGit, cleanPath := findRealGit(t)
	cmd := exec.Command(realGit, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"PATH="+cleanPath,
		"GIT_AUTHOR_NAME=F0884 Test",
		"GIT_AUTHOR_EMAIL=f0884@example.invalid",
		"GIT_COMMITTER_NAME=F0884 Test",
		"GIT_COMMITTER_EMAIL=f0884@example.invalid",
		"GIT_OPTIONAL_LOCKS=0",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func writeFixtureFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func newDiskSnapFixture(t *testing.T) *diskSnapFixture {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	liveDir := filepath.Join(tmp, "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}

	runGit(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	runGit(t, tmp, "clone", "-q", origin, repo)
	runGit(t, repo, "config", "user.name", "F0884 Test")
	runGit(t, repo, "config", "user.email", "f0884@example.invalid")

	writeFixtureFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Open item v1\nslug: open-item\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Open item v1\n\n## Problem\nInitial problem.\n\n## Solution\nInitial solution.\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0010/explainer.html",
		"<!doctype html><html><body><h1>f0010 v1</h1></body></html>")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "seed v1")
	runGit(t, repo, "push", "-q", "-u", "origin", "main")

	viewsPath := filepath.Join(liveDir, "stats-views.json")
	if err := os.WriteFile(viewsPath, []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}

	return &diskSnapFixture{
		t:         t,
		repo:      repo,
		liveDir:   liveDir,
		snapPath:  filepath.Join(liveDir, trackerindex.DiskSnapshotFile),
		viewsPath: viewsPath,
	}
}

func (fx *diskSnapFixture) newIndexAndServer(armBarrier bool) (*trackerindex.Index, *httptest.Server, string) {
	fx.t.Helper()
	fx.rebuilds.Store(0)
	fx.inFlight.Store(0)
	fx.maxInFlight.Store(0)
	if armBarrier {
		fx.armBarrier()
	} else {
		fx.releaseBarrier()
	}

	_, cleanPath := findRealGit(fx.t)
	bus := &statebus.Bus{RepoRoot: fx.repo, Remote: "origin"}
	core := live.New(live.Config{})
	idx := trackerindex.New(trackerindex.Config{
		RepoRoot:       fx.repo,
		Env:            append(os.Environ(), "PATH="+cleanPath),
		LiveCore:       core,
		Bus:            bus,
		LostAfter:      60 * time.Second,
		RebuildTimeout: 10 * time.Second,
		SnapshotPath:   fx.snapPath,
		Loader: trackerindex.LoaderHooks{
			OnGitExec: func(_ []string) {
				fx.gitCalls.Add(1)
			},
			OnRebuildStart: func(ctx context.Context) {
				cur := fx.inFlight.Add(1)
				for {
					prev := fx.maxInFlight.Load()
					if cur <= prev || fx.maxInFlight.CompareAndSwap(prev, cur) {
						break
					}
				}
				fx.rebuilds.Add(1)
				defer fx.inFlight.Add(-1)

				fx.gateMu.Lock()
				armed := fx.armGate
				ch := fx.gateCh
				entered := fx.entered
				fx.gateMu.Unlock()
				if armed && ch != nil {
					select {
					case entered <- struct{}{}:
					default:
					}
					select {
					case <-ch:
					case <-ctx.Done():
					}
				}
			},
		},
	})
	h := &web.Handler{
		Core:           core,
		Index:          livecmd.NewWebIndexAdapter(idx),
		StatsViewsPath: fx.viewsPath,
	}
	srv := httptest.NewServer(h)
	host := srv.Listener.Addr().String()
	h.Addr = host
	return idx, srv, host
}

func (fx *diskSnapFixture) armBarrier() {
	fx.gateMu.Lock()
	fx.gateCh = make(chan struct{})
	fx.entered = make(chan struct{}, 8)
	fx.armGate = true
	fx.gateMu.Unlock()
}

func (fx *diskSnapFixture) releaseBarrier() {
	fx.gateMu.Lock()
	if fx.armGate && fx.gateCh != nil {
		close(fx.gateCh)
		fx.armGate = false
	}
	fx.gateMu.Unlock()
}

func (fx *diskSnapFixture) waitBarrierEntered(timeout time.Duration) {
	fx.t.Helper()
	fx.gateMu.Lock()
	entered := fx.entered
	fx.gateMu.Unlock()
	select {
	case <-entered:
	case <-time.After(timeout):
		fx.t.Fatalf("timed out after %v waiting for background rebuild to enter barrier", timeout)
	}
}

func (fx *diskSnapFixture) commitV2(title, explainerHTML string) {
	fx.t.Helper()
	writeFixtureFile(fx.t, fx.repo, ".trackers/z-nile/issues/f0010/f0010.md",
		fmt.Sprintf("---\nid: f0010\ntype: feature\ntitle: %s\nslug: open-item\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: %s\n\n## Problem\nUpdated problem.\n\n## Solution\nUpdated solution.\n", title, title))
	writeFixtureFile(fx.t, fx.repo, ".trackers/z-nile/issues/f0010/explainer.html", explainerHTML)
	runGit(fx.t, fx.repo, "add", "-A")
	runGit(fx.t, fx.repo, "commit", "-qm", "update "+title)
	runGit(fx.t, fx.repo, "push", "-q", "origin", "main")
}

func doGET(t *testing.T, baseURL, host, path, ifNoneMatch string) (int, http.Header, []byte, time.Duration) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, baseURL+path, nil)
	if err != nil {
		t.Fatalf("new request %s: %v", path, err)
	}
	req.Host = host
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	t0 := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(t0)
	if err != nil {
		t.Fatalf("GET %s failed: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s body: %v", path, err)
	}
	return resp.StatusCode, resp.Header, body, elapsed
}

var sixEndpoints = []string{
	"/api/units",
	"/api/themes",
	"/api/approvals",
	"/api/item/f0010",
	"/explainer/f0010",
	"/api/stats",
}

func TestF0884AC1_AtomicPersistAndColdRestartHydratesStale(t *testing.T) {
	t.Parallel()
	fx := newDiskSnapFixture(t)
	headBefore := runGit(t, fx.repo, "rev-parse", "HEAD")

	// Boot 1: trigger background refresh so v1 snapshot is built and persisted atomically to <liveDir>.
	idx1, srv1, host1 := fx.newIndexAndServer(false)
	idx1.TriggerWarmRefresh()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if idx1.Stats().DiskWrites >= 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := idx1.Stats().DiskWrites; got < 1 {
		t.Fatalf("boot 1 DiskWrites = %d, want >= 1", got)
	}
	v1ETags := make(map[string]string, len(sixEndpoints))
	for _, ep := range sixEndpoints {
		c, h, _, _ := doGET(t, srv1.URL, host1, ep, "")
		if c != http.StatusOK || h.Get("X-Zn-Index-State") != "fresh" {
			t.Fatalf("boot 1 GET %s: code=%d state=%q", ep, c, h.Get("X-Zn-Index-State"))
		}
		v1ETags[ep] = h.Get("ETag")
	}
	srv1.Close()
	idx1.Close()

	// Verify snapshot file exists inside <liveDir>, is regular 0600, no temp leftovers, zero repo mutations.
	st, err := os.Lstat(fx.snapPath)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		t.Fatalf("snapshot file invalid: stat=%v err=%v", st, err)
	}
	if entries, err := os.ReadDir(fx.liveDir); err == nil {
		for _, e := range entries {
			if strings.Contains(e.Name(), ".zn-tmp.") {
				t.Errorf("leftover temp file in liveDir: %s", e.Name())
			}
		}
	}
	if headAfter := runGit(t, fx.repo, "rev-parse", "HEAD"); headAfter != headBefore {
		t.Fatalf("repo HEAD changed from %s to %s", headBefore, headAfter)
	}
	if porcelain := runGit(t, fx.repo, "status", "--porcelain"); porcelain != "" {
		t.Fatalf("repo working tree dirty after snapshot write: %s", porcelain)
	}

	// Advance repo to v2 while daemon is stopped, then cold-restart with rebuild barrier armed.
	fx.commitV2("Open item v2", "<!doctype html><html><body><h1>f0010 v2</h1></body></html>")

	idx2, srv2, host2 := fx.newIndexAndServer(true)
	t.Cleanup(func() {
		fx.releaseBarrier()
		srv2.Close()
		idx2.Close()
	})
	if got := idx2.Stats().DiskHydrations; got != 1 {
		t.Fatalf("boot 2 DiskHydrations = %d, want 1", got)
	}

	idx2.TriggerWarmRefresh()
	fx.waitBarrierEntered(3 * time.Second)

	// While background refresh is blocked at the barrier, concurrent GETs across all six routes serve hydrated v1 as stale in <100ms with 0 git calls.
	gitBefore := fx.gitCalls.Load()
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ep := sixEndpoints[i%len(sixEndpoints)]
			c, h, body, d := doGET(t, srv2.URL, host2, ep, "")
			if c != http.StatusOK || h.Get("X-Zn-Index-State") != "stale" || d >= 100*time.Millisecond {
				t.Errorf("hydrated GET %s: code=%d state=%q elapsed=%v", ep, c, h.Get("X-Zn-Index-State"), d)
			}
			if ep == "/api/units" && !strings.Contains(string(body), "Open item v1") {
				t.Errorf("hydrated /api/units missing v1 content: %s", string(body))
			}
			c304, h304, _, d304 := doGET(t, srv2.URL, host2, ep, v1ETags[ep])
			if c304 != http.StatusNotModified || h304.Get("X-Zn-Index-State") != "stale" || d304 >= 100*time.Millisecond {
				t.Errorf("hydrated 304 GET %s: code=%d state=%q elapsed=%v", ep, c304, h304.Get("X-Zn-Index-State"), d304)
			}
		}(i)
	}
	wg.Wait()
	if gitAfter := fx.gitCalls.Load(); gitAfter != gitBefore {
		t.Errorf("hydrated stale GETs spawned %d git subprocess(es), want 0", gitAfter-gitBefore)
	}
	if maxC := fx.maxInFlight.Load(); maxC != 1 {
		t.Fatalf("max concurrent background refreshes = %d, want 1", maxC)
	}

	// Release barrier and verify convergence to fresh v2 and updated disk snapshot.
	fx.releaseBarrier()
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, h, b, _ := doGET(t, srv2.URL, host2, "/api/item/f0010", "")
		if h.Get("X-Zn-Index-State") == "fresh" && strings.Contains(string(b), "Open item v2") && idx2.Stats().DiskWrites >= 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	for _, ep := range sixEndpoints {
		c, h, _, _ := doGET(t, srv2.URL, host2, ep, "")
		if c != http.StatusOK || h.Get("X-Zn-Index-State") != "fresh" {
			t.Errorf("post-refresh GET %s: code=%d state=%q", ep, c, h.Get("X-Zn-Index-State"))
		}
	}
	if got := fx.rebuilds.Load(); got != 1 {
		t.Errorf("total background refresh passes on cold restart = %d, want 1", got)
	}
}

func TestF0884AC2_FailClosedDiscardsCorruptTruncatedMismatchedAndSymlinked(t *testing.T) {
	t.Parallel()
	fx := newDiskSnapFixture(t)

	// Produce one valid snapshot bytes template to mutate for corruption/mismatch cases.
	idxSeed, srvSeed, _ := fx.newIndexAndServer(false)
	idxSeed.TriggerWarmRefresh()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if idxSeed.Stats().DiskWrites >= 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	srvSeed.Close()
	idxSeed.Close()

	validBytes, err := os.ReadFile(fx.snapPath)
	if err != nil || len(validBytes) < 64 {
		t.Fatalf("read seed snapshot: err=%v len=%d", err, len(validBytes))
	}

	sentinelPath := filepath.Join(t.TempDir(), "outside-sentinel.txt")
	sentinelBody := []byte("must-not-be-deleted-or-read")
	if err := os.WriteFile(sentinelPath, sentinelBody, 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name  string
		setup func()
		check func()
	}{
		{
			name: "corrupt-payload-bitflip",
			setup: func() {
				b := append([]byte(nil), validBytes...)
				b[len(b)-1] ^= 0xff
				if err := os.WriteFile(fx.snapPath, b, 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "truncated-file",
			setup: func() {
				if err := os.WriteFile(fx.snapPath, validBytes[:20], 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "schema-version-mismatch",
			setup: func() {
				b := append([]byte(nil), validBytes...)
				binary.BigEndian.PutUint32(b[8:12], 99)
				if err := os.WriteFile(fx.snapPath, b, 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "symlinked-snapshot",
			setup: func() {
				_ = os.Remove(fx.snapPath)
				if err := os.Symlink(sentinelPath, fx.snapPath); err != nil {
					t.Fatal(err)
				}
			},
			check: func() {
				got, err := os.ReadFile(sentinelPath)
				if err != nil || !bytes.Equal(got, sentinelBody) {
					t.Errorf("symlink target modified or removed: err=%v got=%q", err, string(got))
				}
			},
		},
	}

	for _, tc := range cases {
		tc.setup()
		idx, srv, host := fx.newIndexAndServer(true)

		if st := idx.Stats(); st.DiskHydrations != 0 || st.DiskDiscards != 1 {
			t.Errorf("%s: stats hydrations=%d discards=%d, want 0 and 1", tc.name, st.DiskHydrations, st.DiskDiscards)
		}
		if _, err := os.Lstat(fx.snapPath); !os.IsNotExist(err) {
			t.Errorf("%s: bad snapshot was not discarded (lstat err=%v)", tc.name, err)
		}
		if tc.check != nil {
			tc.check()
		}

		// Cold GETs must fall back to absent immediately in <100ms while triggering background rebuild.
		cU, hU, bU, dU := doGET(t, srv.URL, host, "/api/units", "")
		if cU != http.StatusOK || hU.Get("X-Zn-Index-State") != "absent" || dU >= 100*time.Millisecond {
			t.Errorf("%s: /api/units code=%d state=%q elapsed=%v", tc.name, cU, hU.Get("X-Zn-Index-State"), dU)
		}
		var env map[string]any
		if json.Unmarshal(bU, &env) != nil || env["state"] != "absent" {
			t.Errorf("%s: /api/units body=%s, want state=absent", tc.name, string(bU))
		}
		cE, hE, _, dE := doGET(t, srv.URL, host, "/explainer/f0010", "")
		if cE != http.StatusServiceUnavailable || hE.Get("X-Zn-Index-State") != "absent" || dE >= 100*time.Millisecond {
			t.Errorf("%s: /explainer/f0010 code=%d state=%q elapsed=%v", tc.name, cE, hE.Get("X-Zn-Index-State"), dE)
		}

		fx.waitBarrierEntered(3 * time.Second)
		fx.releaseBarrier()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			_, h, _, _ := doGET(t, srv.URL, host, "/api/units", "")
			if h.Get("X-Zn-Index-State") == "fresh" && idx.Stats().DiskWrites >= 1 {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}
		if _, err := os.Lstat(fx.snapPath); err != nil {
			t.Errorf("%s: recovery rebuild did not persist fresh snapshot: %v", tc.name, err)
		}
		srv.Close()
		idx.Close()
	}
}

func TestF0884AC3_ZnliveServeColdRestartPersistsAndHydrates(t *testing.T) {
	t.Parallel()
	fx := newDiskSnapFixture(t)
	_, cleanPath := findRealGit(t)
	sockDir := t.TempDir()

	startServe := func() (*exec.Cmd, string, *bytes.Buffer) {
		var stderr bytes.Buffer
		args := []string{
			"serve",
			"--dir", fx.liveDir,
			"--sock-dir", sockDir,
			"--repo-root", fx.repo,
			"--http",
			"--port", "0",
			"--idle-exit", "60s",
		}
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(),
			"PATH="+cleanPath,
			"ZN_LIVE_BUS_SYNC=off",
			"ZN_F0884_SERVE_HELPER=1",
			"ZN_F0884_SERVE_ARGS="+strings.Join(args, "\x1f"),
		)
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatalf("start znlive serve helper: %v", err)
		}
		httpFile := filepath.Join(fx.liveDir, "http")
		deadline := time.Now().Add(5 * time.Second)
		var addr string
		for time.Now().Before(deadline) {
			if b, err := os.ReadFile(httpFile); err == nil && strings.TrimSpace(string(b)) != "" {
				addr = strings.TrimSpace(string(b))
				break
			}
			time.Sleep(15 * time.Millisecond)
		}
		if addr == "" {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("znlive serve did not open HTTP listener within 5s: %s", stderr.String())
		}
		return cmd, addr, &stderr
	}

	stopServe := func(cmd *exec.Cmd) {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}

	// Run 1: wait for fresh HTTP response and snapshot persistence inside <liveDir>.
	cmd1, addr1, _ := startServe()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		c, h, _, _ := doGET(t, "http://"+addr1, addr1, "/api/units", "")
		if c == http.StatusOK && h.Get("X-Zn-Index-State") == "fresh" {
			if _, err := os.Lstat(fx.snapPath); err == nil {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	stopServe(cmd1)
	if _, err := os.Lstat(fx.snapPath); err != nil {
		t.Fatalf("run 1 did not persist %s: %v", fx.snapPath, err)
	}

	// Run 2 (cold restart): daemon opens HTTP listener immediately and serves hydrated data in <100ms (never absent).
	cmd2, addr2, _ := startServe()
	defer stopServe(cmd2)

	c, h, body, elapsed := doGET(t, "http://"+addr2, addr2, "/api/units", "")
	if c != http.StatusOK || elapsed >= 100*time.Millisecond {
		t.Fatalf("cold-restart GET /api/units: code=%d elapsed=%v", c, elapsed)
	}
	state := h.Get("X-Zn-Index-State")
	if state != "stale" && state != "fresh" {
		t.Fatalf("cold-restart GET /api/units X-Zn-Index-State = %q, want stale or fresh (not absent)", state)
	}
	if !strings.Contains(string(body), "Open item v1") {
		t.Fatalf("cold-restart /api/units missing hydrated item: %s", string(body))
	}

	// Verify `znlive status` exposes disk snapshot counters in index metadata.
	var statusOut bytes.Buffer
	statusCmd := exec.Command(os.Args[0])
	statusCmd.Env = append(os.Environ(),
		"PATH="+cleanPath,
		"ZN_F0884_SERVE_HELPER=1",
		"ZN_F0884_SERVE_ARGS="+strings.Join([]string{"status", "--dir", fx.liveDir, "--sock-dir", sockDir}, "\x1f"),
	)
	statusCmd.Stdout = &statusOut
	if err := statusCmd.Run(); err != nil {
		t.Fatalf("znlive status failed: %v", err)
	}
	var statusDoc struct {
		OK    bool           `json:"ok"`
		Index map[string]any `json:"index"`
	}
	if err := json.Unmarshal(statusOut.Bytes(), &statusDoc); err != nil || !statusDoc.OK {
		t.Fatalf("znlive status JSON invalid: err=%v out=%s", err, statusOut.String())
	}
	if hyd, _ := statusDoc.Index["disk_hydrations"].(float64); hyd < 1 {
		t.Errorf("znlive status index.disk_hydrations = %v, want >= 1", statusDoc.Index["disk_hydrations"])
	}
	for _, key := range []string{"disk_writes", "disk_discards", "disk_write_errors"} {
		if _, ok := statusDoc.Index[key]; !ok {
			t.Errorf("znlive status index missing key %q", key)
		}
	}
}
