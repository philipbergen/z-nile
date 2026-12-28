package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/web"
)

type stubTalkRunner struct {
	calls int
	last  web.TalkReq
}

func (s *stubTalkRunner) Talk(_ context.Context, req web.TalkReq) (web.TalkResp, int, error) {
	s.calls++
	s.last = req
	return web.TalkResp{OK: true, Address: req.Address, Command: "zn talk " + req.Address}, http.StatusOK, nil
}

func TestTalkLimiterBurstAndWindow(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	lim := web.NewTalkLimiter(func() time.Time { return now })

	if ok, _ := lim.Allow(); !ok {
		t.Fatal("first call must pass")
	}
	if ok, wait := lim.Allow(); ok || wait <= 0 {
		t.Fatalf("second call within 5s must block, got ok=%v wait=%v", ok, wait)
	}
	for i := 1; i < 6; i++ {
		now = now.Add(6 * time.Second)
		if ok, _ := lim.Allow(); !ok {
			t.Fatalf("call %d after 6s must pass", i+1)
		}
	}
	now = now.Add(6 * time.Second)
	if ok, wait := lim.Allow(); ok || wait <= 0 {
		t.Fatalf("7th call within 10m must block, got ok=%v wait=%v", ok, wait)
	}
	now = now.Add(10 * time.Minute)
	if ok, _ := lim.Allow(); !ok {
		t.Fatal("call after 10m window expires must pass")
	}
}

func TestTalkEndpointAuthValidationAndRateLimit(t *testing.T) {
	t.Parallel()
	r := newRig(t, "", 0)
	tok, err := r.h.IssueOwnerToken()
	if err != nil {
		t.Fatal(err)
	}
	stub := &stubTalkRunner{}
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	r.h.Talk = stub
	r.h.TalkLimit = web.NewTalkLimiter(func() time.Time { return now })

	post := func(token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/talk", strings.NewReader(body))
		req.Host = r.host
		req.Header.Set("Origin", "http://"+r.host)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if token != "" {
			req.Header.Set("X-Zn-Token", token)
		}
		rec := httptest.NewRecorder()
		r.h.ServeHTTP(rec, req)
		return rec
	}

	if rec := post(strings.Repeat("0", 64), `{"address":"f0432"}`); rec.Code != 401 {
		t.Fatalf("bad token = %d, want 401", rec.Code)
	}
	if rec := post(tok, `{"address":"../bad"}`); rec.Code != 400 {
		t.Fatalf("bad addr = %d, want 400", rec.Code)
	}
	if stub.calls != 0 {
		t.Fatalf("invalid requests must not call TalkRunner, got %d", stub.calls)
	}
	if rec := post(tok, `{"address":"f0432","note":"Why?"}`); rec.Code != 200 || stub.calls != 1 {
		t.Fatalf("valid POST = %d calls=%d body=%q", rec.Code, stub.calls, rec.Body.String())
	}
	rec := post(tok, `{"address":"f0432"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("rapid second POST = %d Retry-After=%q, want 429", rec.Code, rec.Header().Get("Retry-After"))
	}
	if stub.calls != 1 {
		t.Fatalf("rate-limited request must not call TalkRunner, got %d", stub.calls)
	}
}

func TestBoardRouteServesRegularFileAndRefusesSymlink(t *testing.T) {
	t.Parallel()
	r := newRig(t, "", 0)
	dir := t.TempDir()
	r.h.BoardPath = filepath.Join(dir, "missing.html")
	if resp := r.get("/board", r.host, ""); resp.StatusCode != 404 || !strings.Contains(readAll(resp), "./zn board") {
		t.Fatalf("missing board must return 404 naming ./zn board")
	}
	real := filepath.Join(dir, "board.html")
	if err := os.WriteFile(real, []byte("<!doctype html><title>ok</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.h.BoardPath = real
	if resp := r.get("/board", r.host, ""); resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("valid board = %d cc=%q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}
	link := filepath.Join(dir, "link.html")
	if err := os.Symlink(real, link); err == nil {
		r.h.BoardPath = link
		if resp := r.get("/board", r.host, ""); resp.StatusCode != 404 {
			t.Fatalf("symlink board = %d, want 404", resp.StatusCode)
		}
	}
}
