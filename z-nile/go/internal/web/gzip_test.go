package web

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/live"
)

func gunzipTestBytes(t *testing.T, gz []byte) []byte {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}
	return out
}

func TestAcceptsGzip(t *testing.T) {
	t.Parallel()
	cases := []struct {
		header string
		want   bool
	}{
		{"", false},
		{"   ", false},
		{"identity", false},
		{"deflate, br", false},
		{"gzip", true},
		{"GZIP", true},
		{"x-gzip", true},
		{"X-GZIP", true},
		{"br, gzip;q=0.8", true},
		{"deflate, x-gzip; Q=0.5", true},
		{"gzip;q=1.0", true},
		{"gzip;q=1", true},
		{"gzip;q=0", false},
		{"gzip; q=0.000", false},
		{"x-gzip;q=0", false},
		{"br, gzip;q=0, deflate", false},
		{"gzip, gzip;q=0", false},
		{"gzip;q=-0.1", false},
		{"gzip;q=1.5", false},
		{"gzip;q=abc", false},
		{"gzip;q=NaN", false},
		{"gzip;q=Inf", false},
		{"gzip;foo=bar", true},
		{"gzip;foo=bar;q=0", false},
		{"*", false},
	}
	for _, tc := range cases {
		if got := acceptsGzip(tc.header); got != tc.want {
			t.Errorf("acceptsGzip(%q) = %v, want %v", tc.header, got, tc.want)
		}
	}
}

func TestWeakETagHelpersAndMatching(t *testing.T) {
	t.Parallel()
	if got := plainWeakETag(""); got != "" {
		t.Errorf("plainWeakETag(\"\") = %q, want empty", got)
	}
	if got := plainWeakETag(`W/"abc"`); got != `W/"abc"` {
		t.Errorf("plainWeakETag weak = %q, want W/\"abc\"", got)
	}
	if got := plainWeakETag(`"abc"`); got != `W/"abc"` {
		t.Errorf("plainWeakETag strong = %q, want W/\"abc\"", got)
	}
	if got := plainWeakETag(`abc`); got != `W/"abc"` {
		t.Errorf("plainWeakETag bare = %q, want W/\"abc\"", got)
	}

	if got := gzipWeakETag(""); got != "" {
		t.Errorf("gzipWeakETag(\"\") = %q, want empty", got)
	}
	if got := gzipWeakETag(`W/"abc"`); got != `W/"abc-gzip"` {
		t.Errorf("gzipWeakETag weak = %q, want W/\"abc-gzip\"", got)
	}
	if got := gzipWeakETag(`"abc"`); got != `W/"abc-gzip"` {
		t.Errorf("gzipWeakETag strong = %q, want W/\"abc-gzip\"", got)
	}

	// Empty tag must never match any If-None-Match header (including empty).
	if etagMatches("", "") {
		t.Errorf("etagMatches(\"\", \"\") = true, want false")
	}
	if etagMatches(`W/"abc"`, "") {
		t.Errorf("etagMatches(non-empty, \"\") = true, want false")
	}

	plain := plainWeakETag(`"abc"`)
	gz := gzipWeakETag(plain)
	if !etagMatches(plain, plain) {
		t.Errorf("plain ETag did not match itself")
	}
	if !etagMatches(gz, gz) {
		t.Errorf("gzip ETag did not match itself")
	}
	if etagMatches(plain, gz) {
		t.Errorf("plain ETag must not match gzip ETag")
	}
	if etagMatches(gz, plain) {
		t.Errorf("gzip ETag must not match plain ETag")
	}
}

func TestServePreEncodedGzip200And304(t *testing.T) {
	t.Parallel()
	body := []byte(`{"state":"ok","hello":"world world world"}`)
	gzBody, err := gzipBytes(body)
	if err != nil {
		t.Fatal(err)
	}
	resp := PreEncodedResponse{
		Body:     body,
		ETag:     `W/"test-1"`,
		GzipBody: gzBody,
		GzipETag: `W/"test-1-gzip"`,
	}

	// Plain 200.
	reqP := httptest.NewRequest(http.MethodGet, "/api/units", nil)
	recP := httptest.NewRecorder()
	servePreEncodedGzip(recP, reqP, "application/json", resp)
	if recP.Code != http.StatusOK || recP.Header().Get("Content-Encoding") != "" || recP.Header().Get("Vary") != "Accept-Encoding" || recP.Header().Get("ETag") != `W/"test-1"` {
		t.Fatalf("plain 200 mismatch: code=%d hdr=%v", recP.Code, recP.Header())
	}
	if !bytes.Equal(recP.Body.Bytes(), body) {
		t.Fatalf("plain 200 body mismatch")
	}

	// Gzip 200.
	reqG := httptest.NewRequest(http.MethodGet, "/api/units", nil)
	reqG.Header.Set("Accept-Encoding", "br, gzip;q=0.7")
	recG := httptest.NewRecorder()
	servePreEncodedGzip(recG, reqG, "application/json", resp)
	if recG.Code != http.StatusOK || recG.Header().Get("Content-Encoding") != "gzip" || recG.Header().Get("Vary") != "Accept-Encoding" || recG.Header().Get("ETag") != `W/"test-1-gzip"` {
		t.Fatalf("gzip 200 mismatch: code=%d hdr=%v", recG.Code, recG.Header())
	}
	if !bytes.Equal(gunzipTestBytes(t, recG.Body.Bytes()), body) {
		t.Fatalf("gzip 200 gunzip mismatch")
	}

	// Gzip 304: no Content-Encoding, empty body, Vary set.
	req304 := httptest.NewRequest(http.MethodGet, "/api/units", nil)
	req304.Header.Set("Accept-Encoding", "gzip")
	req304.Header.Set("If-None-Match", `W/"test-1-gzip"`)
	rec304 := httptest.NewRecorder()
	servePreEncodedGzip(rec304, req304, "application/json", resp)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 || rec304.Header().Get("Content-Encoding") != "" || rec304.Header().Get("Vary") != "Accept-Encoding" || rec304.Header().Get("ETag") != `W/"test-1-gzip"` {
		t.Fatalf("gzip 304 mismatch: code=%d len=%d hdr=%v", rec304.Code, rec304.Body.Len(), rec304.Header())
	}

	// Cross-encoding If-None-Match returns 200.
	reqCross := httptest.NewRequest(http.MethodGet, "/api/units", nil)
	reqCross.Header.Set("Accept-Encoding", "gzip")
	reqCross.Header.Set("If-None-Match", `W/"test-1"`)
	recCross := httptest.NewRecorder()
	servePreEncodedGzip(recCross, reqCross, "application/json", resp)
	if recCross.Code != http.StatusOK || recCross.Header().Get("Content-Encoding") != "gzip" || recCross.Header().Get("ETag") != `W/"test-1-gzip"` {
		t.Fatalf("cross-encoding mismatch: code=%d hdr=%v", recCross.Code, recCross.Header())
	}
}

func TestStatsCacheHitInvarianceAndViewsInvalidation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	viewsPath := filepath.Join(dir, "stats-views.json")
	if err := os.WriteFile(viewsPath, []byte(`[{"name":"v1","measure":"list_usd","divide_by":"none","slice":"stage","time_bucket":"day","range":"all"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	stub := &stubFastIndex{
		state:    "fresh",
		stats:    []byte(`{"version":1,"at":1,"commit":"aabbccddeeff","steps":[],"tickets":[]}`),
		statsTag: `W/"idx-aabbccddeeff-0011223344556677"`,
		statsOK:  true,
	}
	h := &Handler{
		Core:           live.New(live.Config{}),
		Index:          stub,
		StatsViewsPath: viewsPath,
		Addr:           "127.0.0.1:8080",
	}

	doGet := func(ae, inm string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/stats", nil)
		req.Host = "127.0.0.1:8080"
		if ae != "" {
			req.Header.Set("Accept-Encoding", ae)
		}
		if inm != "" {
			req.Header.Set("If-None-Match", inm)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	r1 := doGet("gzip", "")
	if r1.Code != http.StatusOK || r1.Header().Get("Content-Encoding") != "gzip" || r1.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("first gzip /api/stats: code=%d hdr=%v", r1.Code, r1.Header())
	}
	enc1, gz1 := h.StatsCacheStats()
	if enc1 != 1 || gz1 != 1 {
		t.Fatalf("after first /api/stats: enc=%d gz=%d, want (1,1)", enc1, gz1)
	}
	gzETag := r1.Header().Get("ETag")

	// Subsequent plain 200, gzip 200, and 304 must not re-encode or re-gzip.
	rPlain := doGet("", "")
	if rPlain.Code != http.StatusOK || rPlain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("plain hit: code=%d ce=%q", rPlain.Code, rPlain.Header().Get("Content-Encoding"))
	}
	plainETag := rPlain.Header().Get("ETag")
	if plainETag == gzETag {
		t.Fatalf("plain and gzip ETags must differ: %q", plainETag)
	}
	if r304 := doGet("gzip", gzETag); r304.Code != http.StatusNotModified {
		t.Fatalf("gzip 304 = %d", r304.Code)
	}
	if r304P := doGet("", plainETag); r304P.Code != http.StatusNotModified {
		t.Fatalf("plain 304 = %d", r304P.Code)
	}
	enc2, gz2 := h.StatsCacheStats()
	if enc2 != enc1 || gz2 != gz1 {
		t.Fatalf("stats cache hits incremented counters: (%d,%d) -> (%d,%d)", enc1, gz1, enc2, gz2)
	}

	// POST /api/stats/views invalidates statsCached immediately.
	postReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/stats/views",
		strings.NewReader(`{"action":"save","view":{"name":"v2","measure":"list_usd","divide_by":"none","slice":"stage","time_bucket":"day","range":"all"}}`))
	postReq.Host = "127.0.0.1:8080"
	postReq.Header.Set("Origin", "http://127.0.0.1:8080")
	postReq.Header.Set("Sec-Fetch-Site", "same-origin")
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST /api/stats/views = %d: %s", postRec.Code, postRec.Body.String())
	}

	rAfter := doGet("gzip", gzETag)
	if rAfter.Code != http.StatusOK || rAfter.Header().Get("ETag") == gzETag {
		t.Fatalf("after POST /api/stats/views, expected 200 with new gzip ETag, got code=%d etag=%q", rAfter.Code, rAfter.Header().Get("ETag"))
	}
	enc3, gz3 := h.StatsCacheStats()
	if enc3 != 2 || gz3 != 2 {
		t.Fatalf("after invalidation rebuild: enc=%d gz=%d, want (2,2)", enc3, gz3)
	}
}

func TestFallbackPathsNegotiateGzipAndVary(t *testing.T) {
	t.Parallel()
	// Non-GzipIndexProvider stubFastIndex and absent responses must still negotiate gzip and emit Vary: Accept-Encoding.
	stub := &stubFastIndex{
		state:     "fresh",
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

	for _, path := range []string{"/api/units", "/api/themes", "/api/approvals", "/api/item/f0010", "/explainer/f0010", "/api/stats"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path, nil)
		req.Host = "127.0.0.1:8080"
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Vary") != "Accept-Encoding" {
			t.Fatalf("fallback gzip %s: code=%d ce=%q vary=%q", path, rec.Code, rec.Header().Get("Content-Encoding"), rec.Header().Get("Vary"))
		}
		if len(gunzipTestBytes(t, rec.Body.Bytes())) == 0 {
			t.Fatalf("fallback gzip %s empty gunzip", path)
		}
	}

	// Absent responses must also set Vary: Accept-Encoding.
	stub.state = "absent"
	for _, path := range []string{"/api/units", "/api/themes", "/api/approvals", "/api/item/f0010", "/explainer/f0010", "/api/stats"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path, nil)
		req.Host = "127.0.0.1:8080"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Header().Get("Vary") != "Accept-Encoding" {
			t.Errorf("absent %s missing Vary: Accept-Encoding (got %q)", path, rec.Header().Get("Vary"))
		}
	}
}

func TestMultiHeaderAcceptEncodingAndIfNoneMatch(t *testing.T) {
	t.Parallel()
	body := []byte(`{"state":"ok","msg":"hello hello hello"}`)
	gzBody, err := gzipBytes(body)
	if err != nil {
		t.Fatal(err)
	}
	resp := PreEncodedResponse{
		Body:     body,
		ETag:     `W/"test-1"`,
		GzipBody: gzBody,
		GzipETag: `W/"test-1-gzip"`,
	}
	view := map[string]string{"state": "ok", "msg": "hello hello hello"}

	// Exercise all three serving helpers uniformly with multi-header Accept-Encoding and If-None-Match.
	runners := []struct {
		name string
		call func(w http.ResponseWriter, r *http.Request)
	}{
		{
			name: "servePreEncodedGzip",
			call: func(w http.ResponseWriter, r *http.Request) {
				servePreEncodedGzip(w, r, "application/json", resp)
			},
		},
		{
			name: "serveFacts",
			call: func(w http.ResponseWriter, r *http.Request) {
				serveFacts(w, r, view, `W/"test-1"`)
			},
		},
		{
			name: "servePreEncodedWithType",
			call: func(w http.ResponseWriter, r *http.Request) {
				servePreEncodedWithType(w, r, "application/json", body, `W/"test-1"`)
			},
		},
	}

	for _, run := range runners {
		// Accept-Encoding: ["br", "gzip"] -> 200 gzip.
		req1 := httptest.NewRequest(http.MethodGet, "/api/units", nil)
		req1.Header.Add("Accept-Encoding", "br")
		req1.Header.Add("Accept-Encoding", "gzip")
		rec1 := httptest.NewRecorder()
		run.call(rec1, req1)
		if rec1.Code != http.StatusOK || rec1.Header().Get("Content-Encoding") != "gzip" || rec1.Header().Get("ETag") != `W/"test-1-gzip"` {
			t.Errorf("%s [br, gzip]: code=%d ce=%q etag=%q", run.name, rec1.Code, rec1.Header().Get("Content-Encoding"), rec1.Header().Get("ETag"))
		}

		// Accept-Encoding: ["gzip", "gzip;q=0"] -> explicit q=0 wins, 200 plain.
		req2 := httptest.NewRequest(http.MethodGet, "/api/units", nil)
		req2.Header.Add("Accept-Encoding", "gzip")
		req2.Header.Add("Accept-Encoding", "gzip;q=0")
		rec2 := httptest.NewRecorder()
		run.call(rec2, req2)
		if rec2.Code != http.StatusOK || rec2.Header().Get("Content-Encoding") != "" || rec2.Header().Get("ETag") != `W/"test-1"` {
			t.Errorf("%s [gzip, gzip;q=0]: code=%d ce=%q etag=%q", run.name, rec2.Code, rec2.Header().Get("Content-Encoding"), rec2.Header().Get("ETag"))
		}

		// If-None-Match: ["other", W/"test-1-gzip"] with Accept-Encoding: ["br", "gzip"] -> 304.
		req3 := httptest.NewRequest(http.MethodGet, "/api/units", nil)
		req3.Header.Add("Accept-Encoding", "br")
		req3.Header.Add("Accept-Encoding", "gzip")
		req3.Header.Add("If-None-Match", `"other"`)
		req3.Header.Add("If-None-Match", `W/"test-1-gzip"`)
		rec3 := httptest.NewRecorder()
		run.call(rec3, req3)
		if rec3.Code != http.StatusNotModified || rec3.Body.Len() != 0 {
			t.Errorf("%s multi-header If-None-Match: code=%d bodyLen=%d", run.name, rec3.Code, rec3.Body.Len())
		}
	}
}
