package f0871accept

import (
	"context"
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
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/livecmd"
	"znile/internal/statebus"
	"znile/internal/trackerindex"
	"znile/internal/web"
)

type swrFixture struct {
	t           *testing.T
	repo        string
	stateDir    string
	idx         *trackerindex.Index
	srv         *httptest.Server
	host        string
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
		"GIT_AUTHOR_NAME=F0871 Test",
		"GIT_AUTHOR_EMAIL=f0871@example.invalid",
		"GIT_COMMITTER_NAME=F0871 Test",
		"GIT_COMMITTER_EMAIL=f0871@example.invalid",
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

func newSWRFixture(t *testing.T, armColdGate bool) *swrFixture {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	stateDir := filepath.Join(tmp, "live")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}

	runGit(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	runGit(t, tmp, "clone", "-q", origin, repo)
	runGit(t, repo, "config", "user.name", "F0871 Test")
	runGit(t, repo, "config", "user.email", "f0871@example.invalid")

	writeFixtureFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Open item v1\nslug: open-item\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Open item v1\n\n## Problem\nInitial problem.\n\n## Solution\nInitial solution.\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0010/explainer.html",
		"<!doctype html><html><body><h1>f0010 v1</h1></body></html>")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/f0009/f0009.md",
		"---\nid: f0009\ntype: feature\ntitle: Done item\nslug: done-item\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n\n# f0009: Done item\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/f0009/explainer.html",
		"<!doctype html><html><body><h1>f0009 done explainer</h1></body></html>")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/f0009/spend.d/w1.tsv",
		"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\twork_profile\ttokens_in\ttokens_out\ttokens_cached\tlist_usd\trework_kind\tskills_sha\tcli\tworker\talias\n"+
			"2026-12-06 10:00\tbuild f0009\t40\t10\tbuild\t1200\tclaude-opus-4-6\t15.000\t1.000\t8.000\t\t\t\t800\t400\t1000\t0.400000\tfirst-pass\taabbccddeeff\tclaude\tw1\theavy\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/rafts/R0001/R0001.md",
		"---\nid: R0001\ntype: feature\ntitle: Sample raft\nslug: sample-raft\nissues: [f0010]\ndepends_on: []\ntributary: ui\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# R0001: Sample raft\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "seed v1")
	runGit(t, repo, "push", "-q", "-u", "origin", "main")

	fx := &swrFixture{
		t:        t,
		repo:     repo,
		stateDir: stateDir,
	}
	if armColdGate {
		fx.armBarrier()
	}

	_, cleanPath := findRealGit(t)
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin"}
	core := live.New(live.Config{})
	idx := trackerindex.New(trackerindex.Config{
		RepoRoot:       repo,
		Env:            append(os.Environ(), "PATH="+cleanPath),
		LiveCore:       core,
		Bus:            bus,
		LostAfter:      60 * time.Second,
		RebuildTimeout: 10 * time.Second,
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
	fx.idx = idx

	viewsPath := filepath.Join(stateDir, "stats-views.json")
	if err := os.WriteFile(viewsPath, []byte(`{"version":1,"views":[{"name":"saved-v1","measure":"list_usd","divide_by":"none","slice":"stage","time_bucket":"day","range":"all"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	h := &web.Handler{
		Core:           core,
		Index:          livecmd.NewWebIndexAdapter(idx),
		StatsViewsPath: viewsPath,
	}
	srv := httptest.NewServer(h)
	h.Addr = srv.Listener.Addr().String()
	fx.srv = srv
	fx.host = srv.Listener.Addr().String()

	t.Cleanup(func() {
		fx.releaseBarrier()
		srv.Close()
		idx.Close()
	})
	return fx
}

func (fx *swrFixture) armBarrier() {
	fx.gateMu.Lock()
	fx.gateCh = make(chan struct{})
	fx.entered = make(chan struct{}, 8)
	fx.armGate = true
	fx.gateMu.Unlock()
}

func (fx *swrFixture) releaseBarrier() {
	fx.gateMu.Lock()
	if fx.armGate && fx.gateCh != nil {
		close(fx.gateCh)
		fx.armGate = false
	}
	fx.gateMu.Unlock()
}

func (fx *swrFixture) waitBarrierEntered(timeout time.Duration) {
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

func (fx *swrFixture) commitV2(title, explainerHTML string) {
	fx.t.Helper()
	writeFixtureFile(fx.t, fx.repo, ".trackers/z-nile/issues/f0010/f0010.md",
		fmt.Sprintf("---\nid: f0010\ntype: feature\ntitle: %s\nslug: open-item\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: %s\n\n## Problem\nUpdated problem.\n\n## Solution\nUpdated solution.\n", title, title))
	writeFixtureFile(fx.t, fx.repo, ".trackers/z-nile/issues/f0010/explainer.html", explainerHTML)
	runGit(fx.t, fx.repo, "add", "-A")
	runGit(fx.t, fx.repo, "commit", "-qm", "update "+title)
	runGit(fx.t, fx.repo, "push", "-q", "origin", "main")
}

func (fx *swrFixture) doGET(path, ifNoneMatch string) (int, http.Header, []byte, time.Duration) {
	fx.t.Helper()
	req, err := http.NewRequest(http.MethodGet, fx.srv.URL+path, nil)
	if err != nil {
		fx.t.Fatalf("new request %s: %v", path, err)
	}
	req.Host = fx.host
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	t0 := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(t0)
	if err != nil {
		fx.t.Fatalf("GET %s failed: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fx.t.Fatalf("read %s body: %v", path, err)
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

func TestF0871AC1_StaleWhileRevalidateUnderBarrier(t *testing.T) {
	t.Parallel()
	fx := newSWRFixture(t, false)

	// Warm initial snapshot (v1) and capture ETags for all six endpoints.
	if _, _, err := fx.idx.Get(context.Background()); err != nil {
		t.Fatalf("warm Get: %v", err)
	}
	v1ETags := make(map[string]string, len(sixEndpoints))
	for _, ep := range sixEndpoints {
		code, hdr, _, _ := fx.doGET(ep, "")
		if code != http.StatusOK {
			t.Fatalf("warm GET %s = %d, want 200", ep, code)
		}
		if got := hdr.Get("X-Zn-Index-State"); got != "fresh" {
			t.Fatalf("warm GET %s X-Zn-Index-State = %q, want fresh", ep, got)
		}
		v1ETags[ep] = hdr.Get("ETag")
		if v1ETags[ep] == "" {
			t.Fatalf("warm GET %s returned empty ETag", ep)
		}
	}

	// Arm barrier, push v2 commit so snapshot is stale, and trigger background rebuild.
	fx.armBarrier()
	fx.commitV2("Open item v2", "<!doctype html><html><body><h1>f0010 v2</h1></body></html>")

	// First stale hit triggers background rebuild and returns v1 immediately (<100ms).
	code, hdr, body, elapsed := fx.doGET("/api/units", "")
	if code != http.StatusOK || hdr.Get("X-Zn-Index-State") != "stale" || elapsed >= 100*time.Millisecond {
		t.Fatalf("trigger GET /api/units: code=%d state=%q elapsed=%v", code, hdr.Get("X-Zn-Index-State"), elapsed)
	}
	if !strings.Contains(string(body), "Open item v1") {
		t.Fatalf("stale /api/units body did not serve v1 snapshot: %s", string(body))
	}
	fx.waitBarrierEntered(3 * time.Second)

	// While barrier is held (idx.mu locked), verify all six endpoints return 200 and 304 in <100ms with 0 git calls.
	gitBefore := fx.gitCalls.Load()
	for _, ep := range sixEndpoints {
		c200, h200, _, d200 := fx.doGET(ep, "")
		if c200 != http.StatusOK {
			t.Errorf("stale GET %s = %d, want 200", ep, c200)
		}
		if st := h200.Get("X-Zn-Index-State"); st != "stale" {
			t.Errorf("stale GET %s X-Zn-Index-State = %q, want stale", ep, st)
		}
		if d200 >= 100*time.Millisecond {
			t.Errorf("stale GET %s took %v, want <100ms", ep, d200)
		}

		c304, h304, _, d304 := fx.doGET(ep, v1ETags[ep])
		if c304 != http.StatusNotModified {
			t.Errorf("stale 304 GET %s = %d, want 304", ep, c304)
		}
		if st := h304.Get("X-Zn-Index-State"); st != "stale" {
			t.Errorf("stale 304 GET %s X-Zn-Index-State = %q, want stale", ep, st)
		}
		if d304 >= 100*time.Millisecond {
			t.Errorf("stale 304 GET %s took %v, want <100ms", ep, d304)
		}
	}
	// Also verify done-item /explainer/f0009 serves from RAM with 0 git calls while barrier is held.
	cDone, hDone, bDone, dDone := fx.doGET("/explainer/f0009", "")
	if cDone != http.StatusOK || hDone.Get("X-Zn-Index-State") != "stale" || !strings.Contains(string(bDone), "f0009 done explainer") || dDone >= 100*time.Millisecond {
		t.Errorf("stale done /explainer/f0009: code=%d state=%q elapsed=%v", cDone, hDone.Get("X-Zn-Index-State"), dDone)
	}
	if gitAfter := fx.gitCalls.Load(); gitAfter != gitBefore {
		t.Errorf("stale HTTP GETs spawned %d git subprocess(es), want 0", gitAfter-gitBefore)
	}

	// Release barrier and wait for convergence to fresh v2.
	fx.releaseBarrier()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, h, b, _ := fx.doGET("/api/item/f0010", "")
		if h.Get("X-Zn-Index-State") == "fresh" && strings.Contains(string(b), "Open item v2") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	for _, ep := range sixEndpoints {
		c, h, b, _ := fx.doGET(ep, "")
		if c != http.StatusOK || h.Get("X-Zn-Index-State") != "fresh" {
			t.Errorf("post-release GET %s: code=%d state=%q", ep, c, h.Get("X-Zn-Index-State"))
		}
		if ep == "/api/units" || ep == "/api/item/f0010" || ep == "/explainer/f0010" {
			if h.Get("ETag") == v1ETags[ep] {
				t.Errorf("post-release GET %s ETag did not advance from %q", ep, v1ETags[ep])
			}
			if !strings.Contains(string(b), "v2") {
				t.Errorf("post-release GET %s body missing v2 content", ep)
			}
		}
	}
}

func TestF0871AC2_ColdStartAbsentReturnsImmediately(t *testing.T) {
	t.Parallel()
	fx := newSWRFixture(t, true) // barrier armed before first snapshot exists

	// Hit all six endpoints while cold rebuild is blocked at the barrier.
	for _, ep := range sixEndpoints {
		code, hdr, body, elapsed := fx.doGET(ep, "")
		if elapsed >= 100*time.Millisecond {
			t.Errorf("cold GET %s took %v, want <100ms", ep, elapsed)
		}
		if st := hdr.Get("X-Zn-Index-State"); st != "absent" {
			t.Errorf("cold GET %s X-Zn-Index-State = %q, want absent", ep, st)
		}
		if ep == "/explainer/f0010" {
			if code != http.StatusServiceUnavailable {
				t.Errorf("cold GET %s = %d, want 503", ep, code)
			}
			if hdr.Get("Retry-After") == "" {
				t.Errorf("cold GET %s missing Retry-After header", ep)
			}
			if !strings.Contains(hdr.Get("Content-Security-Policy"), "default-src 'none'") {
				t.Errorf("cold GET %s missing strict CSP: %q", ep, hdr.Get("Content-Security-Policy"))
			}
		} else {
			if code != http.StatusOK {
				t.Errorf("cold GET %s = %d, want 200", ep, code)
			}
			var env map[string]any
			if err := json.Unmarshal(body, &env); err != nil || env["state"] != "absent" {
				t.Errorf("cold GET %s body = %s, want state=absent", ep, string(body))
			}
		}
	}
	fx.waitBarrierEntered(3 * time.Second)

	// Release barrier and confirm all six endpoints converge to fresh.
	fx.releaseBarrier()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, h, _, _ := fx.doGET("/api/units", "")
		if h.Get("X-Zn-Index-State") == "fresh" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	for _, ep := range sixEndpoints {
		code, hdr, _, _ := fx.doGET(ep, "")
		if code != http.StatusOK || hdr.Get("X-Zn-Index-State") != "fresh" {
			t.Errorf("post-cold GET %s: code=%d state=%q", ep, code, hdr.Get("X-Zn-Index-State"))
		}
	}
}

func TestF0871AC3_CoalescesConcurrentStaleAndAbsentRebuilds(t *testing.T) {
	t.Parallel()
	// Phase 1: Cold start (snap == nil) concurrent absent burst must coalesce into exactly 1 rebuild.
	fx := newSWRFixture(t, true)
	var coldWG sync.WaitGroup
	for i := 0; i < 18; i++ {
		coldWG.Add(1)
		go func(i int) {
			defer coldWG.Done()
			ep := sixEndpoints[i%len(sixEndpoints)]
			c, h, body, d := fx.doGET(ep, "")
			if h.Get("X-Zn-Index-State") != "absent" || d >= 100*time.Millisecond {
				t.Errorf("cold burst req %d (%s): code=%d state=%q elapsed=%v", i, ep, c, h.Get("X-Zn-Index-State"), d)
				return
			}
			if ep == "/explainer/f0010" {
				if c != http.StatusServiceUnavailable || h.Get("Retry-After") == "" {
					t.Errorf("cold burst req %d (%s): code=%d retry=%q, want 503 with Retry-After", i, ep, c, h.Get("Retry-After"))
				}
			} else {
				var env map[string]any
				if c != http.StatusOK || json.Unmarshal(body, &env) != nil || env["state"] != "absent" {
					t.Errorf("cold burst req %d (%s): code=%d body=%s, want 200 state=absent", i, ep, c, string(body))
				}
			}
		}(i)
	}
	coldWG.Wait()
	fx.waitBarrierEntered(3 * time.Second)

	if maxC := fx.maxInFlight.Load(); maxC != 1 {
		t.Fatalf("cold max concurrent rebuilds = %d, want 1", maxC)
	}
	if got := fx.rebuilds.Load(); got != 1 {
		t.Fatalf("cold in-flight rebuild count for 18-request absent burst = %d, want 1", got)
	}

	fx.releaseBarrier()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, h, b, _ := fx.doGET("/api/item/f0010", "")
		if h.Get("X-Zn-Index-State") == "fresh" && strings.Contains(string(b), "Open item v1") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := fx.rebuilds.Load(); got != 1 {
		t.Fatalf("total cold rebuild passes for 18-request absent burst = %d, want 1", got)
	}
	baseRebuilds := fx.rebuilds.Load()

	// Phase 2: Warm snapshot stale burst — arm barrier, advance repo, and send 20 concurrent stale HTTP requests.
	fx.armBarrier()
	fx.commitV2("Open item v2", "<!doctype html><html><body><h1>f0010 v2</h1></body></html>")

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ep := sixEndpoints[i%len(sixEndpoints)]
			c, h, _, d := fx.doGET(ep, "")
			if c != http.StatusOK || h.Get("X-Zn-Index-State") != "stale" || d >= 100*time.Millisecond {
				t.Errorf("burst req %d (%s): code=%d state=%q elapsed=%v", i, ep, c, h.Get("X-Zn-Index-State"), d)
			}
		}(i)
	}
	wg.Wait()
	fx.waitBarrierEntered(3 * time.Second)

	if maxC := fx.maxInFlight.Load(); maxC != 1 {
		t.Fatalf("max concurrent rebuilds = %d, want 1", maxC)
	}
	if got := fx.rebuilds.Load() - baseRebuilds; got != 1 {
		t.Fatalf("in-flight rebuild count for 20-request burst = %d, want 1", got)
	}

	// Release barrier and confirm the 20-request burst coalesced into exactly 1 rebuild pass.
	fx.releaseBarrier()
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, h, b, _ := fx.doGET("/api/item/f0010", "")
		if h.Get("X-Zn-Index-State") == "fresh" && strings.Contains(string(b), "Open item v2") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := fx.rebuilds.Load() - baseRebuilds; got != 1 {
		t.Fatalf("total rebuild passes for single stale burst = %d, want 1", got)
	}

	// Verify mid-rebuild commit triggers a follow-up pass and converges to v3.
	fx.armBarrier()
	fx.commitV2("Open item v2b", "<!doctype html><html><body><h1>f0010 v2b</h1></body></html>")
	_, _, _, _ = fx.doGET("/api/units", "")
	fx.waitBarrierEntered(3 * time.Second)
	fx.commitV2("Open item v3", "<!doctype html><html><body><h1>f0010 v3</h1></body></html>")
	_, _, _, _ = fx.doGET("/api/units", "") // sets rebuildPending for v3
	fx.releaseBarrier()

	convergedV3 := false
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, h, b, _ := fx.doGET("/api/item/f0010", "")
		if h.Get("X-Zn-Index-State") == "fresh" && strings.Contains(string(b), "Open item v3") {
			convergedV3 = true
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !convergedV3 {
		t.Fatal("mid-rebuild v3 commit did not converge via follow-up rebuild pass")
	}

	// Verify Index.Close() cancels a blocked background rebuild promptly without hanging.
	fx.armBarrier()
	fx.idx.Invalidate()
	_, _, _, _ = fx.doGET("/api/units", "")
	fx.waitBarrierEntered(3 * time.Second)
	done := make(chan struct{})
	go func() {
		fx.idx.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Index.Close() did not cancel blocked background rebuild within 2s")
	}
}

func TestF0871AC4_FreshPathAndSecurityPreserved(t *testing.T) {
	t.Parallel()
	fx := newSWRFixture(t, false)
	if _, _, err := fx.idx.Get(context.Background()); err != nil {
		t.Fatalf("warm Get: %v", err)
	}

	gitBefore := fx.gitCalls.Load()
	for _, ep := range sixEndpoints {
		c, h, body, d := fx.doGET(ep, "")
		if c != http.StatusOK || h.Get("X-Zn-Index-State") != "fresh" || d >= 100*time.Millisecond {
			t.Errorf("fresh GET %s: code=%d state=%q elapsed=%v", ep, c, h.Get("X-Zn-Index-State"), d)
		}
		etag := h.Get("ETag")
		c304, h304, _, _ := fx.doGET(ep, etag)
		if c304 != http.StatusNotModified || h304.Get("X-Zn-Index-State") != "fresh" {
			t.Errorf("fresh 304 GET %s: code=%d state=%q", ep, c304, h304.Get("X-Zn-Index-State"))
		}
		if ep == "/api/stats" {
			var doc struct {
				State string `json:"state"`
				Facts struct {
					Version int `json:"version"`
					Tickets []struct {
						TicketID string `json:"ticket_id"`
					} `json:"tickets"`
				} `json:"facts"`
				Views []struct {
					Name string `json:"name"`
				} `json:"views"`
			}
			if err := json.Unmarshal(body, &doc); err != nil || doc.State != "ok" || doc.Facts.Version != 1 {
				t.Fatalf("/api/stats payload invalid: err=%v body=%s", err, string(body))
			}
			for _, tk := range doc.Facts.Tickets {
				if strings.HasPrefix(tk.TicketID, "R") {
					t.Errorf("/api/stats leaked raft record %q", tk.TicketID)
				}
			}
			if len(doc.Views) != 1 || doc.Views[0].Name != "saved-v1" {
				t.Errorf("/api/stats views = %+v, want [saved-v1]", doc.Views)
			}
		}
		if ep == "/explainer/f0010" {
			csp := h.Get("Content-Security-Policy")
			if !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "script-src") {
				t.Errorf("/explainer/f0010 CSP weak: %q", csp)
			}
		}
	}
	if gitAfter := fx.gitCalls.Load(); gitAfter != gitBefore {
		t.Errorf("fresh HTTP GETs spawned %d git subprocess(es), want 0", gitAfter-gitBefore)
	}

	// Security guards: bad Host (403), cross-site Sec-Fetch-Site (403), POST (405), bad ID (404).
	client := &http.Client{Timeout: 2 * time.Second}
	reqHost, _ := http.NewRequest(http.MethodGet, fx.srv.URL+"/api/units", nil)
	reqHost.Host = "evil.example:80"
	if r, err := client.Do(reqHost); err != nil || r.StatusCode != http.StatusForbidden {
		t.Errorf("bad Host /api/units: err=%v code=%v, want 403", err, r)
	}
	reqSite, _ := http.NewRequest(http.MethodGet, fx.srv.URL+"/api/stats", nil)
	reqSite.Host = fx.host
	reqSite.Header.Set("Sec-Fetch-Site", "cross-site")
	if r, err := client.Do(reqSite); err != nil || r.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site /api/stats: err=%v code=%v, want 403", err, r)
	}
	reqPost, _ := http.NewRequest(http.MethodPost, fx.srv.URL+"/api/units", strings.NewReader(`{}`))
	reqPost.Host = fx.host
	if r, err := client.Do(reqPost); err != nil || r.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/units: err=%v code=%v, want 405", err, r)
	}
	if c, _, _, _ := fx.doGET("/api/item/bad-id", ""); c != http.StatusNotFound {
		t.Errorf("GET /api/item/bad-id = %d, want 404", c)
	}
	if c, _, _, _ := fx.doGET("/explainer/R0001", ""); c != http.StatusNotFound {
		t.Errorf("GET /explainer/R0001 = %d, want 404", c)
	}
}
