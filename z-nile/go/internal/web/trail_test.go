package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrailEndpointValidationAndSafety(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	h := &Handler{Addr: "127.0.0.1:12345", DispatchDir: dir}
	newReq := func(method, target string) *http.Request {
		r := httptest.NewRequest(method, target, nil)
		r.Host = "127.0.0.1:12345"
		return r
	}

	// Invalid ID -> 400
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodGet, "/api/trail/../secret"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id: code=%d, want 400", rec.Code)
	}

	// Method not allowed -> 405
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodPost, "/api/trail/R0001"))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/trail/R0001: code=%d, want 405", rec.Code)
	}

	// Absent file -> state absent
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodGet, "/api/trail/R0001"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"absent"`) {
		t.Fatalf("absent: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Symlink rejected by O_NOFOLLOW without path leak
	itemDir := filepath.Join(dir, "R0002")
	if err := os.MkdirAll(itemDir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "secret.log")
	if err := os.WriteFile(target, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(itemDir, "trail.log")); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodGet, "/api/trail/R0002"))
	if !strings.Contains(rec.Body.String(), `"state":"unreadable"`) || strings.Contains(rec.Body.String(), dir) {
		t.Fatalf("symlink: body=%s", rec.Body.String())
	}

	// Tail caps at 200 lines and 64 KiB + ETag/304
	bigDir := filepath.Join(dir, "R0003")
	if err := os.MkdirAll(bigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i := 1; i <= 260; i++ {
		fmt.Fprintf(&b, "line-%03d %s\n", i, strings.Repeat("x", 320))
	}
	if err := os.WriteFile(filepath.Join(bigDir, "trail.log"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodGet, "/api/trail/R0003"))
	if rec.Code != http.StatusOK {
		t.Fatalf("tail: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		State string   `json:"state"`
		Lines []string `json:"lines"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.State != "ok" {
		t.Fatalf("tail unmarshal: %v %s", err, rec.Body.String())
	}
	if len(resp.Lines) > 200 || len(resp.Lines) == 0 {
		t.Fatalf("tail line count = %d, want 1..200", len(resp.Lines))
	}
	if !strings.HasPrefix(resp.Lines[len(resp.Lines)-1], "line-260 ") {
		t.Fatalf("last line = %q, want line-260", resp.Lines[len(resp.Lines)-1])
	}
	etag := rec.Header().Get("ETag")
	req304 := newReq(http.MethodGet, "/api/trail/R0003")
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("ETag 304: code=%d, want 304", rec304.Code)
	}
}
