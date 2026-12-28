package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQueueEndpointValidationAndSafety(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	qpath := filepath.Join(dir, "queue.json")
	h := &Handler{Addr: "127.0.0.1:12345", QueuePath: qpath}
	newReq := func(method string) *http.Request {
		r := httptest.NewRequest(method, "/api/queue", nil)
		r.Host = "127.0.0.1:12345"
		return r
	}

	// Missing file -> absent
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodGet))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"absent"`) {
		t.Fatalf("absent: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Method not allowed
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodPost))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/queue: code=%d, want 405", rec.Code)
	}

	// Symlink rejected by O_NOFOLLOW
	target := filepath.Join(dir, "real.json")
	if err := os.WriteFile(target, []byte(`{"version":1,"at":1,"commit":"a","next_picks":[],"skipped":[],"claims":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, qpath); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodGet))
	if !strings.Contains(rec.Body.String(), `"state":"unreadable"`) || strings.Contains(rec.Body.String(), dir) {
		t.Fatalf("symlink: code=%d body=%s", rec.Code, rec.Body.String())
	}
	_ = os.Remove(qpath)

	// Corrupt JSON, wrong version, unknown field -> unreadable
	for name, body := range map[string]string{
		"corrupt":       `{not json`,
		"wrong_version": `{"version":2,"at":1,"commit":"a","next_picks":[],"skipped":[],"claims":[]}`,
		"unknown_field": `{"version":1,"at":1,"commit":"a","extra":1,"next_picks":[],"skipped":[],"claims":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sub := t.TempDir()
			p := filepath.Join(sub, "queue.json")
			if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			sh := &Handler{Addr: "127.0.0.1:12345", QueuePath: p}
			rr := httptest.NewRecorder()
			sh.ServeHTTP(rr, newReq(http.MethodGet))
			if !strings.Contains(rr.Body.String(), `"state":"unreadable"`) || strings.Contains(rr.Body.String(), sub) {
				t.Fatalf("%s: body=%s", name, rr.Body.String())
			}
		})
	}

	// Oversize > 4 MiB -> unreadable
	big := bytes.Repeat([]byte(" "), (4<<20)+16)
	if err := os.WriteFile(qpath, big, 0o600); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodGet))
	if !strings.Contains(rec.Body.String(), `"state":"unreadable"`) {
		t.Fatalf("oversize: body=%s", rec.Body.String())
	}

	// Valid file -> ok + ETag/304
	valid := `{"version":1,"at":1,"commit":"abc","next_picks":[],"skipped":[],"claims":[]}`
	if err := os.WriteFile(qpath, []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, newReq(http.MethodGet))
	if rec.Code != http.StatusOK {
		t.Fatalf("valid: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.State != "ok" {
		t.Fatalf("valid envelope: %v %s", err, rec.Body.String())
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag header")
	}
	req304 := newReq(http.MethodGet)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("ETag 304: code=%d, want 304", rec304.Code)
	}
}
