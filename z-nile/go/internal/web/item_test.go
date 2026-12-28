package web_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"znile/internal/web"
)

type itemTestIndex struct {
	items map[string]string
}

func (s itemTestIndex) UnitsJSON(context.Context) ([]byte, string, bool)     { return nil, "", false }
func (s itemTestIndex) ThemesJSON(context.Context) ([]byte, string, bool)    { return nil, "", false }
func (s itemTestIndex) ApprovalsJSON(context.Context) ([]byte, string, bool) { return nil, "", false }
func (s itemTestIndex) BusClaims(context.Context) []web.BusClaim             { return nil }
func (s itemTestIndex) BusWorkers(context.Context) []web.BusWorker           { return nil }
func (s itemTestIndex) ItemJSON(_ context.Context, id string) ([]byte, string, bool) {
	body, ok := s.items[id]
	if !ok {
		return nil, "", false
	}
	return []byte(body), `W/"idx-item-` + id + `"`, true
}
func (s itemTestIndex) ExplainerHTML(context.Context, string) ([]byte, string, bool) {
	return nil, "", false
}

func TestItemRouteValidatesIDIsGetOnlyAndSupportsETag(t *testing.T) {
	t.Parallel()
	r := newRig(t, "", 0)
	r.h.Index = itemTestIndex{
		items: map[string]string{
			"c0570": `{"state":"ok","item":{"id":"c0570","kind":"ticket","title":"Fixture adaptation","check_sh":"check ac1 true"}}`,
		},
	}

	// Valid item returns 200 with ETag and answers matching If-None-Match with 304.
	resp := r.get("/api/item/c0570", r.host, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/item/c0570 = %d, want 200", resp.StatusCode)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag header")
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(readAll(resp)), &out); err != nil {
		t.Fatal(err)
	}
	if out["state"] != "ok" {
		t.Fatalf("state = %v, want ok", out["state"])
	}
	req304, _ := http.NewRequest("GET", r.srv.URL+"/api/item/c0570", nil)
	req304.Host = r.host
	req304.Header.Set("If-None-Match", etag)
	resp304, err := http.DefaultClient.Do(req304)
	if err != nil {
		t.Fatal(err)
	}
	defer resp304.Body.Close()
	if resp304.StatusCode != http.StatusNotModified {
		t.Errorf("If-None-Match status = %d, want 304", resp304.StatusCode)
	}

	// Unknown valid ID returns 404 JSON missing.
	if resp := r.get("/api/item/c9999", r.host, ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown id status = %d, want 404", resp.StatusCode)
	}

	// Malformed or path-traversal IDs fail closed with 404.
	for _, bad := range []string{"/api/item/", "/api/item/approve", "/api/item/../secret", "/api/item/c0570/extra", "/api/item/bad"} {
		if resp := r.get(bad, r.host, ""); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", bad, resp.StatusCode)
		}
	}

	// Non-GET methods are refused with 405.
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		req := httptest.NewRequest(m, "/api/item/c0570", strings.NewReader(`{}`))
		req.Host = r.host
		rec := httptest.NewRecorder()
		r.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /api/item/c0570 = %d, want 405", m, rec.Code)
		}
	}

	// Wrong host/origin is refused with 403.
	if resp := r.get("/api/item/c0570", "evil.example:80", ""); resp.StatusCode != http.StatusForbidden {
		t.Errorf("wrong host = %d, want 403", resp.StatusCode)
	}
	if resp := r.get("/api/item/c0570", r.host, "http://evil.example"); resp.StatusCode != http.StatusForbidden {
		t.Errorf("wrong origin = %d, want 403", resp.StatusCode)
	}
}
