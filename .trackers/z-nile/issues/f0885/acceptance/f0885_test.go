package f0885accept

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/livecmd"
	"znile/internal/statebus"
	"znile/internal/trackerindex"
	"znile/internal/web"
)

type gzipFixture struct {
	t        *testing.T
	repo     string
	stateDir string
	idx      *trackerindex.Index
	h        *web.Handler
	srv      *httptest.Server
	host     string
	client   *http.Client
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
		"GIT_AUTHOR_NAME=F0885 Test",
		"GIT_AUTHOR_EMAIL=f0885@example.invalid",
		"GIT_COMMITTER_NAME=F0885 Test",
		"GIT_COMMITTER_EMAIL=f0885@example.invalid",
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

func newGzipFixture(t *testing.T) *gzipFixture {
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
	runGit(t, repo, "config", "user.name", "F0885 Test")
	runGit(t, repo, "config", "user.email", "f0885@example.invalid")

	writeFixtureFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Open item v1\nslug: open-item\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Open item v1\n\n## Problem\nInitial problem description with repeated text for compression.\n\n## Solution\nInitial solution description with repeated text for compression.\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0010/explainer.html",
		"<!doctype html><html><body><h1>f0010 v1</h1><p>Explainer body repeated content for compression.</p></body></html>")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/f0009/f0009.md",
		"---\nid: f0009\ntype: feature\ntitle: Done item\nslug: done-item\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n\n# f0009: Done item\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/f0009/explainer.html",
		"<!doctype html><html><body><h1>f0009 done explainer</h1></body></html>")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/f0009/spend.d/w1.tsv",
		"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\twork_profile\ttokens_in\ttokens_out\ttokens_cached\tlist_usd\trework_kind\tskills_sha\tcli\tworker\talias\n"+
			"2026-12-06 10:00\tbuild f0009\t40\t10\tbuild\t1200\tclaude-opus-4-6\t15.000\t1.000\t8.000\t\t\t\t800\t400\t1000\t0.400000\tfirst-pass\taabbccddeeff\tclaude\tw1\theavy\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "seed v1")
	runGit(t, repo, "push", "-q", "-u", "origin", "main")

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
	})
	t.Cleanup(func() { idx.Close() })

	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("warm idx.Get: %v", err)
	}

	viewsPath := filepath.Join(stateDir, "stats-views.json")
	if err := os.WriteFile(viewsPath, []byte(`[{"name":"saved-v1","measure":"list_usd","divide_by":"none","slice":"stage","time_bucket":"day","range":"all"}]`), 0o644); err != nil {
		t.Fatal(err)
	}

	h := &web.Handler{
		Core:           core,
		Index:          livecmd.NewWebIndexAdapter(idx),
		StatsViewsPath: viewsPath,
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	h.Addr = srv.Listener.Addr().String()

	// DisableCompression prevents Go's http.Transport from transparently injecting Accept-Encoding: gzip
	// or auto-decompressing responses so tests observe exact wire headers and compressed bytes.
	client := &http.Client{
		Transport: &http.Transport{DisableCompression: true},
		Timeout:   10 * time.Second,
	}

	return &gzipFixture{
		t:        t,
		repo:     repo,
		stateDir: stateDir,
		idx:      idx,
		h:        h,
		srv:      srv,
		host:     h.Addr,
		client:   client,
	}
}

func (fx *gzipFixture) get(path, acceptEncoding, ifNoneMatch string) (int, http.Header, []byte) {
	fx.t.Helper()
	req, err := http.NewRequest(http.MethodGet, fx.srv.URL+path, nil)
	if err != nil {
		fx.t.Fatalf("new request %s: %v", path, err)
	}
	req.Host = fx.host
	if acceptEncoding != "" {
		req.Header.Set("Accept-Encoding", acceptEncoding)
	}
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	resp, err := fx.client.Do(req)
	if err != nil {
		fx.t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fx.t.Fatalf("read %s: %v", path, err)
	}
	return resp.StatusCode, resp.Header.Clone(), body
}

func gunzipBytes(t *testing.T, gz []byte) []byte {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("gunzip read: %v", err)
	}
	return out
}

func hasVaryAcceptEncoding(h http.Header) bool {
	for _, v := range h.Values("Vary") {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), "Accept-Encoding") {
				return true
			}
		}
	}
	return false
}

var sixRoutes = []string{
	"/api/units",
	"/api/themes",
	"/api/approvals",
	"/api/item/f0010",
	"/explainer/f0010",
	"/api/stats",
}

func TestF0885AC1_GzipNegotiationAndVaryHeaders(t *testing.T) {
	t.Parallel()
	fx := newGzipFixture(t)

	for _, route := range sixRoutes {
		// Plain request (no Accept-Encoding).
		codeP, hdrP, bodyP := fx.get(route, "", "")
		if codeP != http.StatusOK {
			t.Fatalf("%s plain status = %d, want 200 (body=%s)", route, codeP, string(bodyP))
		}
		if hdrP.Get("Content-Encoding") != "" {
			t.Errorf("%s plain Content-Encoding = %q, want empty", route, hdrP.Get("Content-Encoding"))
		}
		if !hasVaryAcceptEncoding(hdrP) {
			t.Errorf("%s plain missing Vary: Accept-Encoding (got %v)", route, hdrP.Values("Vary"))
		}
		plainETag := hdrP.Get("ETag")
		if !strings.HasPrefix(plainETag, `W/"`) {
			t.Errorf("%s plain ETag = %q, want weak ETag W/\"...\"", route, plainETag)
		}

		// Explicit gzip;q=0 must also stay uncompressed.
		codeQ0, hdrQ0, bodyQ0 := fx.get(route, "gzip;q=0", "")
		if codeQ0 != http.StatusOK {
			t.Fatalf("%s gzip;q=0 status = %d, want 200", route, codeQ0)
		}
		if hdrQ0.Get("Content-Encoding") != "" {
			t.Errorf("%s gzip;q=0 Content-Encoding = %q, want empty", route, hdrQ0.Get("Content-Encoding"))
		}
		if !bytes.Equal(bodyQ0, bodyP) {
			t.Errorf("%s gzip;q=0 body differs from plain body", route)
		}
		if hdrQ0.Get("ETag") != plainETag {
			t.Errorf("%s gzip;q=0 ETag = %q, want %q", route, hdrQ0.Get("ETag"), plainETag)
		}

		// Gzip request (Accept-Encoding: gzip) and weighted/alias variants.
		for _, ae := range []string{"gzip", "br, gzip;q=0.8", "x-gzip"} {
			codeG, hdrG, bodyG := fx.get(route, ae, "")
			if codeG != http.StatusOK {
				t.Fatalf("%s (%s) status = %d, want 200", route, ae, codeG)
			}
			if hdrG.Get("Content-Encoding") != "gzip" {
				t.Errorf("%s (%s) Content-Encoding = %q, want gzip", route, ae, hdrG.Get("Content-Encoding"))
			}
			if !hasVaryAcceptEncoding(hdrG) {
				t.Errorf("%s (%s) missing Vary: Accept-Encoding", route, ae)
			}
			gzipETag := hdrG.Get("ETag")
			if !strings.HasPrefix(gzipETag, `W/"`) {
				t.Errorf("%s (%s) ETag = %q, want weak ETag W/\"...\"", route, ae, gzipETag)
			}
			if gzipETag == plainETag {
				t.Errorf("%s (%s) gzip ETag %q equals plain ETag %q, want distinct weak ETags", route, ae, gzipETag, plainETag)
			}
			decompressed := gunzipBytes(t, bodyG)
			if !bytes.Equal(decompressed, bodyP) {
				t.Errorf("%s (%s) gunzipped body != plain body", route, ae)
			}
		}
	}
}

func TestF0885AC2_DistinctWeakETagsAnd304WithoutBody(t *testing.T) {
	t.Parallel()
	fx := newGzipFixture(t)

	for _, route := range sixRoutes {
		_, hdrP, _ := fx.get(route, "", "")
		_, hdrG, _ := fx.get(route, "gzip", "")
		plainETag := hdrP.Get("ETag")
		gzipETag := hdrG.Get("ETag")
		if plainETag == "" || gzipETag == "" || plainETag == gzipETag {
			t.Fatalf("%s invalid ETags plain=%q gzip=%q", route, plainETag, gzipETag)
		}

		// Matching plain If-None-Match -> 304 with empty body and Vary.
		code304P, hdr304P, body304P := fx.get(route, "", plainETag)
		if code304P != http.StatusNotModified {
			t.Errorf("%s plain 304 status = %d, want 304", route, code304P)
		}
		if len(body304P) != 0 {
			t.Errorf("%s plain 304 body len = %d, want 0", route, len(body304P))
		}
		if !hasVaryAcceptEncoding(hdr304P) || hdr304P.Get("ETag") != plainETag {
			t.Errorf("%s plain 304 headers Vary=%v ETag=%q, want Vary: Accept-Encoding and ETag=%q", route, hdr304P.Values("Vary"), hdr304P.Get("ETag"), plainETag)
		}

		// Matching gzip If-None-Match -> 304 with empty body and Vary.
		code304G, hdr304G, body304G := fx.get(route, "gzip", gzipETag)
		if code304G != http.StatusNotModified {
			t.Errorf("%s gzip 304 status = %d, want 304", route, code304G)
		}
		if len(body304G) != 0 {
			t.Errorf("%s gzip 304 body len = %d, want 0", route, len(body304G))
		}
		if !hasVaryAcceptEncoding(hdr304G) || hdr304G.Get("ETag") != gzipETag {
			t.Errorf("%s gzip 304 headers Vary=%v ETag=%q, want Vary: Accept-Encoding and ETag=%q", route, hdr304G.Values("Vary"), hdr304G.Get("ETag"), gzipETag)
		}

		// Cross-encoding If-None-Match must NOT return 304.
		codeCross1, hdrCross1, _ := fx.get(route, "gzip", plainETag)
		if codeCross1 != http.StatusOK || hdrCross1.Get("Content-Encoding") != "gzip" || hdrCross1.Get("ETag") != gzipETag {
			t.Errorf("%s gzip with plain ETag: status=%d ce=%q etag=%q, want 200 gzip %q", route, codeCross1, hdrCross1.Get("Content-Encoding"), hdrCross1.Get("ETag"), gzipETag)
		}
		codeCross2, hdrCross2, _ := fx.get(route, "", gzipETag)
		if codeCross2 != http.StatusOK || hdrCross2.Get("Content-Encoding") != "" || hdrCross2.Get("ETag") != plainETag {
			t.Errorf("%s plain with gzip ETag: status=%d ce=%q etag=%q, want 200 plain %q", route, codeCross2, hdrCross2.Get("Content-Encoding"), hdrCross2.Get("ETag"), plainETag)
		}
	}

	// Verify POST /api/stats/views immediately invalidates both plain and gzip /api/stats ETags.
	_, hdrSP1, _ := fx.get("/api/stats", "", "")
	_, hdrSG1, _ := fx.get("/api/stats", "gzip", "")
	oldPlain := hdrSP1.Get("ETag")
	oldGzip := hdrSG1.Get("ETag")

	postBody := `{"action":"save","view":{"name":"saved-v2","measure":"list_usd","divide_by":"none","slice":"stage","time_bucket":"day","range":"all"}}`
	postReq, err := http.NewRequest(http.MethodPost, fx.srv.URL+"/api/stats/views", strings.NewReader(postBody))
	if err != nil {
		t.Fatal(err)
	}
	postReq.Host = fx.host
	postReq.Header.Set("Origin", "http://"+fx.host)
	postReq.Header.Set("Sec-Fetch-Site", "same-origin")
	postResp, err := fx.client.Do(postReq)
	if err != nil {
		t.Fatalf("POST /api/stats/views: %v", err)
	}
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/stats/views status = %d, want 200", postResp.StatusCode)
	}

	codeSP2, hdrSP2, bodySP2 := fx.get("/api/stats", "", oldPlain)
	if codeSP2 != http.StatusOK {
		t.Fatalf("GET /api/stats plain after view save with old ETag = %d, want 200", codeSP2)
	}
	if hdrSP2.Get("ETag") == oldPlain {
		t.Errorf("GET /api/stats plain ETag did not change after POST /api/stats/views (%q)", oldPlain)
	}
	if !strings.Contains(string(bodySP2), "saved-v2") {
		t.Errorf("GET /api/stats plain body missing saved-v2")
	}

	codeSG2, hdrSG2, bodySG2 := fx.get("/api/stats", "gzip", oldGzip)
	if codeSG2 != http.StatusOK || hdrSG2.Get("Content-Encoding") != "gzip" {
		t.Fatalf("GET /api/stats gzip after view save with old ETag = %d ce=%q, want 200 gzip", codeSG2, hdrSG2.Get("Content-Encoding"))
	}
	if hdrSG2.Get("ETag") == oldGzip {
		t.Errorf("GET /api/stats gzip ETag did not change after POST /api/stats/views (%q)", oldGzip)
	}
	var decoded map[string]any
	if err := json.Unmarshal(gunzipBytes(t, bodySG2), &decoded); err != nil {
		t.Fatalf("decode gunzipped /api/stats: %v", err)
	}
	if code304New, _, _ := fx.get("/api/stats", "gzip", hdrSG2.Get("ETag")); code304New != http.StatusNotModified {
		t.Errorf("GET /api/stats gzip with new ETag = %d, want 304", code304New)
	}
}

func TestF0885AC3_ZeroPerRequestEncodeOrGzipOnCacheHits(t *testing.T) {
	t.Parallel()
	fx := newGzipFixture(t)

	// Warm all six endpoints once.
	plainTags := map[string]string{}
	gzipTags := map[string]string{}
	for _, route := range sixRoutes {
		codeP, hdrP, _ := fx.get(route, "", "")
		codeG, hdrG, _ := fx.get(route, "gzip", "")
		if codeP != http.StatusOK || codeG != http.StatusOK {
			t.Fatalf("warm %s: plain=%d gzip=%d", route, codeP, codeG)
		}
		plainTags[route] = hdrP.Get("ETag")
		gzipTags[route] = hdrG.Get("ETag")
	}

	beforeIdx := fx.idx.Stats()
	beforeStatsEnc, beforeStatsGz := fx.h.StatsCacheStats()
	if beforeIdx.GzipEncodes == 0 || beforeIdx.ViewEncodes == 0 || beforeStatsGz == 0 {
		t.Fatalf("expected non-zero warm encode/gzip counts: idx=(view=%d,gzip=%d) stats=(enc=%d,gz=%d)",
			beforeIdx.ViewEncodes, beforeIdx.GzipEncodes, beforeStatsEnc, beforeStatsGz)
	}

	// Repeat plain 200, gzip 200, and 304 hits across all six routes: 0 additional encodes or gzips.
	for i := 0; i < 3; i++ {
		for _, route := range sixRoutes {
			if code, _, _ := fx.get(route, "", ""); code != http.StatusOK {
				t.Fatalf("hit %d %s plain = %d", i, route, code)
			}
			if code, hdr, _ := fx.get(route, "gzip", ""); code != http.StatusOK || hdr.Get("Content-Encoding") != "gzip" {
				t.Fatalf("hit %d %s gzip = %d ce=%q", i, route, code, hdr.Get("Content-Encoding"))
			}
			if code, _, _ := fx.get(route, "", plainTags[route]); code != http.StatusNotModified {
				t.Fatalf("hit %d %s plain 304 = %d", i, route, code)
			}
			if code, _, _ := fx.get(route, "gzip", gzipTags[route]); code != http.StatusNotModified {
				t.Fatalf("hit %d %s gzip 304 = %d", i, route, code)
			}
		}
	}

	afterIdx := fx.idx.Stats()
	afterStatsEnc, afterStatsGz := fx.h.StatsCacheStats()
	if afterIdx.ViewEncodes != beforeIdx.ViewEncodes {
		t.Errorf("cache-hit ViewEncodes increased from %d to %d, want 0 delta", beforeIdx.ViewEncodes, afterIdx.ViewEncodes)
	}
	if afterIdx.GzipEncodes != beforeIdx.GzipEncodes {
		t.Errorf("cache-hit GzipEncodes increased from %d to %d, want 0 delta", beforeIdx.GzipEncodes, afterIdx.GzipEncodes)
	}
	if afterStatsEnc != beforeStatsEnc || afterStatsGz != beforeStatsGz {
		t.Errorf("cache-hit stats cache counts increased from (%d,%d) to (%d,%d), want 0 delta",
			beforeStatsEnc, beforeStatsGz, afterStatsEnc, afterStatsGz)
	}

	// Commit an update to origin/main and refresh Snapshot: ETags advance and re-gzip happens once per route.
	writeFixtureFile(t, fx.repo, ".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Open item v2\nslug: open-item\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Open item v2\n\n## Problem\nUpdated problem v2.\n\n## Solution\nUpdated solution v2.\n")
	writeFixtureFile(t, fx.repo, ".trackers/z-nile/issues/f0010/explainer.html",
		"<!doctype html><html><body><h1>f0010 v2</h1><p>Updated explainer v2.</p></body></html>")
	runGit(t, fx.repo, "add", "-A")
	runGit(t, fx.repo, "commit", "-qm", "update v2")
	runGit(t, fx.repo, "push", "-q", "origin", "main")
	if _, _, err := fx.idx.Get(context.Background()); err != nil {
		t.Fatalf("refresh idx.Get: %v", err)
	}

	for _, route := range sixRoutes {
		codeG, hdrG, bodyG := fx.get(route, "gzip", gzipTags[route])
		if codeG != http.StatusOK || hdrG.Get("Content-Encoding") != "gzip" {
			t.Fatalf("refreshed %s gzip = %d ce=%q, want 200 gzip", route, codeG, hdrG.Get("Content-Encoding"))
		}
		if hdrG.Get("ETag") == gzipTags[route] {
			t.Errorf("refreshed %s gzip ETag did not advance from %q", route, gzipTags[route])
		}
		if len(gunzipBytes(t, bodyG)) == 0 {
			t.Errorf("refreshed %s gunzipped body empty", route)
		}
	}

	postRefreshIdx := fx.idx.Stats()
	postRefreshStatsEnc, postRefreshStatsGz := fx.h.StatsCacheStats()
	for _, route := range sixRoutes {
		if code, _, _ := fx.get(route, "gzip", ""); code != http.StatusOK {
			t.Fatalf("post-refresh hit %s = %d", route, code)
		}
	}
	finalIdx := fx.idx.Stats()
	finalStatsEnc, finalStatsGz := fx.h.StatsCacheStats()
	if finalIdx.ViewEncodes != postRefreshIdx.ViewEncodes || finalIdx.GzipEncodes != postRefreshIdx.GzipEncodes {
		t.Errorf("post-refresh cache hits re-encoded/re-gzipped: idx (%d,%d) -> (%d,%d)",
			postRefreshIdx.ViewEncodes, postRefreshIdx.GzipEncodes, finalIdx.ViewEncodes, finalIdx.GzipEncodes)
	}
	if finalStatsEnc != postRefreshStatsEnc || finalStatsGz != postRefreshStatsGz {
		t.Errorf("post-refresh stats cache hits re-encoded/re-gzipped: (%d,%d) -> (%d,%d)",
			postRefreshStatsEnc, postRefreshStatsGz, finalStatsEnc, finalStatsGz)
	}
}
