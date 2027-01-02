package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatsEndpointsAbsentOkAndViewsGuards(t *testing.T) {
	t.Parallel()
	r := newRig(t, "", 0)
	dir := t.TempDir()
	r.h.StatsPath = filepath.Join(dir, "stats.json")
	r.h.StatsViewsPath = filepath.Join(dir, "stats-views.json")

	// Absent stats.json.
	resp := r.get("/api/stats", r.host, "")
	if resp.StatusCode != 200 {
		t.Fatalf("GET /api/stats absent = %d", resp.StatusCode)
	}
	var absent map[string]any
	_ = json.Unmarshal([]byte(readAll(resp)), &absent)
	if absent["state"] != "absent" {
		t.Fatalf("expected absent, got %v", absent)
	}

	// Write valid stats.json and test ETag + 304.
	if err := os.WriteFile(r.h.StatsPath, []byte(`{"version":1,"at":1,"commit":"abc","steps":[],"tickets":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	okResp := r.get("/api/stats", r.host, "")
	etag := okResp.Header.Get("ETag")
	if okResp.StatusCode != 200 || etag == "" {
		t.Fatalf("GET /api/stats ok status=%d etag=%q", okResp.StatusCode, etag)
	}
	req304 := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	req304.Host = r.host
	req304.Header.Set("Accept-Encoding", "gzip")
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	r.h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304, got %d", rec304.Code)
	}

	// POST /api/stats/views guards.
	post := func(origin, fetchSite, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/stats/views", strings.NewReader(body))
		req.Host = r.host
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if fetchSite != "" {
			req.Header.Set("Sec-Fetch-Site", fetchSite)
		}
		rec := httptest.NewRecorder()
		r.h.ServeHTTP(rec, req)
		return rec
	}
	if rec := post("", "same-origin", `{"action":"save"}`); rec.Code != 403 {
		t.Errorf("missing origin = %d, want 403", rec.Code)
	}
	if rec := post("http://"+r.host, "cross-site", `{"action":"save"}`); rec.Code != 403 {
		t.Errorf("cross-site = %d, want 403", rec.Code)
	}
	if rec := post("http://"+r.host, "same-origin", `{"action":"save","extra":1}`); rec.Code != 400 {
		t.Errorf("unknown field = %d, want 400", rec.Code)
	}
	if rec := post("http://"+r.host, "same-origin", `{"action":"save","view":{"name":"bad","measure":"list_usd","divide_by":"none","slice":"raft","time_bucket":"day","range":"all"}}`); rec.Code != 400 {
		t.Errorf("raft slice = %d, want 400", rec.Code)
	}
	if rec := post("http://"+r.host, "same-origin", `{"action":"save","view":{"name":"ok-view","measure":"list_usd","divide_by":"none","slice":"stage","time_bucket":"day","range":"all"}}`); rec.Code != 200 {
		t.Fatalf("valid save = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := post("http://"+r.host, "same-origin", `{"action":"delete","name":"ok-view"}`); rec.Code != 200 {
		t.Fatalf("valid delete = %d: %s", rec.Code, rec.Body.String())
	}
}
