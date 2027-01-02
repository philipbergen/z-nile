package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/live"
)

type stubFastIndex struct {
	state     string
	units     []byte
	unitsTag  string
	themes    []byte
	themesTag string
	approvals []byte
	appTag    string
	item      []byte
	itemTag   string
	itemOK    bool
	exp       []byte
	expTag    string
	expOK     bool
	stats     []byte
	statsTag  string
	statsOK   bool
}

func (s *stubFastIndex) UnitsJSON(context.Context) ([]byte, string, bool) {
	return s.units, s.unitsTag, len(s.units) > 0
}
func (s *stubFastIndex) ThemesJSON(context.Context) ([]byte, string, bool) {
	return s.themes, s.themesTag, len(s.themes) > 0
}
func (s *stubFastIndex) ApprovalsJSON(context.Context) ([]byte, string, bool) {
	return s.approvals, s.appTag, len(s.approvals) > 0
}
func (s *stubFastIndex) ItemJSON(_ context.Context, _ string) ([]byte, string, bool) {
	return s.item, s.itemTag, s.itemOK
}
func (s *stubFastIndex) ExplainerHTML(_ context.Context, _ string) ([]byte, string, bool) {
	return s.exp, s.expTag, s.expOK
}
func (s *stubFastIndex) BusClaims(context.Context) []BusClaim   { return nil }
func (s *stubFastIndex) BusWorkers(context.Context) []BusWorker { return nil }

func (s *stubFastIndex) UnitsJSONFast() ([]byte, string, string, bool) {
	if s.state == "absent" {
		return nil, "", "absent", false
	}
	return s.units, s.unitsTag, s.state, len(s.units) > 0
}
func (s *stubFastIndex) ThemesJSONFast() ([]byte, string, string, bool) {
	if s.state == "absent" {
		return nil, "", "absent", false
	}
	return s.themes, s.themesTag, s.state, len(s.themes) > 0
}
func (s *stubFastIndex) ApprovalsJSONFast() ([]byte, string, string, bool) {
	if s.state == "absent" {
		return nil, "", "absent", false
	}
	return s.approvals, s.appTag, s.state, len(s.approvals) > 0
}
func (s *stubFastIndex) ItemJSONFast(_ string) ([]byte, string, string, bool) {
	if s.state == "absent" {
		return nil, "", "absent", false
	}
	return s.item, s.itemTag, s.state, s.itemOK
}
func (s *stubFastIndex) ExplainerHTMLFast(_ string) ([]byte, string, string, bool) {
	if s.state == "absent" {
		return nil, "", "absent", false
	}
	return s.exp, s.expTag, s.state, s.expOK
}
func (s *stubFastIndex) StatsJSONFast() ([]byte, string, string, bool) {
	if s.state == "absent" {
		return nil, "", "absent", false
	}
	return s.stats, s.statsTag, s.state, s.statsOK
}

var _ FastIndexProvider = (*stubFastIndex)(nil)

func TestFastIndexProvider_Headers304AndColdStart503(t *testing.T) {
	t.Parallel()
	stub := &stubFastIndex{
		state:     "stale",
		units:     []byte(`{"state":"ok","facts":{"version":1,"units":[]}}`),
		unitsTag:  `W/"idx-u1"`,
		themes:    []byte(`{"state":"ok","facts":{"version":1,"themes":[]}}`),
		themesTag: `W/"idx-t1"`,
		approvals: []byte(`{"state":"ok","facts":{"version":2,"themes":[]}}`),
		appTag:    `W/"idx-a1"`,
		item:      []byte(`{"state":"ok","item":{"id":"f0010"}}`),
		itemTag:   `W/"idx-i1"`,
		itemOK:    true,
		exp:       []byte(`<!doctype html><html><body>hi</body></html>`),
		expTag:    `W/"idx-e1"`,
		expOK:     true,
		stats:     []byte(`{"version":1,"at":1,"commit":"aabbccddeeff","steps":[],"tickets":[]}`),
		statsTag:  `W/"idx-aabbccddeeff-0011223344556677"`,
		statsOK:   true,
	}
	h := &Handler{
		Core:  live.New(live.Config{}),
		Index: stub,
		Addr:  "127.0.0.1:8080",
	}

	routes := []string{"/api/units", "/api/themes", "/api/approvals", "/api/item/f0010", "/explainer/f0010", "/api/stats"}
	for _, path := range routes {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path, nil)
		req.Host = "127.0.0.1:8080"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("X-Zn-Index-State") != "stale" {
			t.Fatalf("stale GET %s: code=%d state=%q", path, rec.Code, rec.Header().Get("X-Zn-Index-State"))
		}
		etag := rec.Header().Get("ETag")
		if etag == "" {
			t.Fatalf("stale GET %s missing ETag", path)
		}
		// 304 with weak/strong match via etagMatches.
		req304 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path, nil)
		req304.Host = "127.0.0.1:8080"
		req304.Header.Set("If-None-Match", etag)
		rec304 := httptest.NewRecorder()
		h.ServeHTTP(rec304, req304)
		if rec304.Code != http.StatusNotModified || rec304.Header().Get("X-Zn-Index-State") != "stale" {
			t.Fatalf("stale 304 GET %s: code=%d state=%q", path, rec304.Code, rec304.Header().Get("X-Zn-Index-State"))
		}
	}

	// Cold start absent: JSON routes return 200 absent, /explainer returns 503 + Retry-After + CSP.
	stub.state = "absent"
	for _, path := range routes {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path, nil)
		req.Host = "127.0.0.1:8080"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Header().Get("X-Zn-Index-State") != "absent" {
			t.Fatalf("absent GET %s state=%q, want absent", path, rec.Header().Get("X-Zn-Index-State"))
		}
		if path == "/explainer/f0010" {
			if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "1" {
				t.Fatalf("absent /explainer: code=%d retry=%q", rec.Code, rec.Header().Get("Retry-After"))
			}
			if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'none'") {
				t.Fatalf("absent /explainer weak CSP: %q", rec.Header().Get("Content-Security-Policy"))
			}
		} else {
			var env map[string]any
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &env) != nil || env["state"] != "absent" {
				t.Fatalf("absent GET %s: code=%d body=%s", path, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestStatsGet_MemoizedStatsPathSpliceAndViewsETagInvalidation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	statsPath := filepath.Join(dir, "stats.json")
	viewsPath := filepath.Join(dir, "stats-views.json")
	if err := os.WriteFile(statsPath, []byte(`{"version":1,"at":1,"commit":"aabbccddeeff","steps":[],"tickets":[],"bottlenecks":[{"stage":"design"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(viewsPath, []byte(`{"version":1,"views":[{"name":"v1","measure":"list_usd","divide_by":"none","slice":"stage","time_bucket":"day","range":"all"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	stub := &stubFastIndex{
		state:    "fresh",
		stats:    []byte(`{"version":1,"at":2,"commit":"aabbccddeeff","steps":[],"tickets":[]}`),
		statsTag: `W/"idx-aabbccddeeff-1122334455667788"`,
		statsOK:  true,
	}
	h := &Handler{
		Core:           live.New(live.Config{}),
		Index:          stub,
		StatsPath:      statsPath,
		StatsViewsPath: viewsPath,
		Addr:           "127.0.0.1:8080",
	}

	// Matching commit splices stats.json verbatim (preserving bottlenecks) while emitting X-Zn-Index-State: fresh.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/stats", nil)
	req.Host = "127.0.0.1:8080"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Zn-Index-State") != "fresh" {
		t.Fatalf("GET /api/stats: code=%d state=%q", rec.Code, rec.Header().Get("X-Zn-Index-State"))
	}
	if !strings.Contains(rec.Body.String(), `"bottlenecks"`) {
		t.Fatalf("expected verbatim stats.json splice with bottlenecks, got %s", rec.Body.String())
	}
	etag1 := rec.Header().Get("ETag")

	// POST /api/stats/views saves a new view and immediately invalidates /api/stats ETag (no false 304).
	postReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/stats/views",
		strings.NewReader(`{"action":"save","view":{"name":"v2","measure":"tokens_total","divide_by":"none","slice":"stage","time_bucket":"day","range":"all"}}`))
	postReq.Host = "127.0.0.1:8080"
	postReq.Header.Set("Origin", "http://127.0.0.1:8080")
	postReq.Header.Set("Sec-Fetch-Site", "same-origin")
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST /api/stats/views: code=%d body=%s", postRec.Code, postRec.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/stats", nil)
	req2.Host = "127.0.0.1:8080"
	req2.Header.Set("If-None-Match", etag1)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Header().Get("ETag") == etag1 {
		t.Fatalf("after POST /api/stats/views, expected 200 with new ETag, got code=%d etag=%q (old=%q)", rec2.Code, rec2.Header().Get("ETag"), etag1)
	}

	// Same-size update with identical mtime must still invalidate the memoized views cache (no stale 304).
	postSameSize1 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/stats/views",
		strings.NewReader(`{"action":"save","view":{"name":"v2","measure":"tokens_total","divide_by":"none","slice":"stage","time_bucket":"day","range":"30d"}}`))
	postSameSize1.Host = "127.0.0.1:8080"
	postSameSize1.Header.Set("Origin", "http://127.0.0.1:8080")
	postSameSize1.Header.Set("Sec-Fetch-Site", "same-origin")
	recSS1 := httptest.NewRecorder()
	h.ServeHTTP(recSS1, postSameSize1)
	if recSS1.Code != http.StatusOK {
		t.Fatalf("POST same-size 30d: code=%d body=%s", recSS1.Code, recSS1.Body.String())
	}
	info30, err := os.Stat(viewsPath)
	if err != nil {
		t.Fatal(err)
	}
	req30 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/stats", nil)
	req30.Host = "127.0.0.1:8080"
	rec30 := httptest.NewRecorder()
	h.ServeHTTP(rec30, req30)
	if rec30.Code != http.StatusOK || !strings.Contains(rec30.Body.String(), `"range":"30d"`) {
		t.Fatalf("GET 30d: code=%d body=%s", rec30.Code, rec30.Body.String())
	}
	etag30 := rec30.Header().Get("ETag")

	postSameSize2 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/stats/views",
		strings.NewReader(`{"action":"save","view":{"name":"v2","measure":"tokens_total","divide_by":"none","slice":"stage","time_bucket":"day","range":"90d"}}`))
	postSameSize2.Host = "127.0.0.1:8080"
	postSameSize2.Header.Set("Origin", "http://127.0.0.1:8080")
	postSameSize2.Header.Set("Sec-Fetch-Site", "same-origin")
	recSS2 := httptest.NewRecorder()
	h.ServeHTTP(recSS2, postSameSize2)
	if recSS2.Code != http.StatusOK {
		t.Fatalf("POST same-size 90d: code=%d body=%s", recSS2.Code, recSS2.Body.String())
	}
	// Pin mtime back to info30.ModTime() to simulate coarse-tick filesystem mtime collision.
	if err := os.Chtimes(viewsPath, info30.ModTime(), info30.ModTime()); err != nil {
		t.Fatal(err)
	}
	req90 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/stats", nil)
	req90.Host = "127.0.0.1:8080"
	req90.Header.Set("If-None-Match", etag30)
	rec90 := httptest.NewRecorder()
	h.ServeHTTP(rec90, req90)
	if rec90.Code != http.StatusOK || rec90.Header().Get("ETag") == etag30 || !strings.Contains(rec90.Body.String(), `"range":"90d"`) {
		t.Fatalf("after same-size/same-mtime POST, expected 200 with 90d and new ETag, got code=%d etag=%q body=%s", rec90.Code, rec90.Header().Get("ETag"), rec90.Body.String())
	}

	// When snapshot commit advances past stats.json's commit, fallback to StatsJSONFast() bytes.
	stub.stats = []byte(`{"version":1,"at":3,"commit":"999988887777","steps":[],"tickets":[]}`)
	stub.statsTag = `W/"idx-999988887777-aabbccddeeff0011"`
	req3 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/stats", nil)
	req3.Host = "127.0.0.1:8080"
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK || strings.Contains(rec3.Body.String(), `"bottlenecks"`) || !strings.Contains(rec3.Body.String(), `"999988887777"`) {
		t.Fatalf("expected fallback to StatsJSONFast on newer commit, got %s", rec3.Body.String())
	}
}
