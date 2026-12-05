package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"znile/internal/live"
	"znile/internal/setup"
	"znile/internal/web"
)

type fakeSetupBackend struct {
	state   setup.State
	saved   []setup.Update
	saveErr error
}

func (b *fakeSetupBackend) Load() (setup.State, error) {
	return b.state, nil
}

func (b *fakeSetupBackend) Save(upd setup.Update) (setup.State, error) {
	b.saved = append(b.saved, upd)
	if b.saveErr != nil {
		return b.state, b.saveErr
	}
	b.state.Mode = upd.Mode
	b.state.Project = upd.Project
	b.state.TestCommand = upd.TestCommand
	b.state.WebhookURL = upd.WebhookURL
	return b.state, nil
}

func newSetupRig(t *testing.T, be web.SetupBackend) *web.Handler {
	t.Helper()
	return &web.Handler{
		Core:  live.New(live.Config{}),
		Addr:  "127.0.0.1:43210",
		Setup: be,
	}
}

func TestSetupTokenAndHTTPAuth(t *testing.T) {
	t.Parallel()
	be := &fakeSetupBackend{
		state: setup.State{
			Mode:            setup.ModeInRepo,
			RecommendedMode: setup.ModeInRepo,
			Project:         "demo",
			TestCommand:     "go test ./...",
			CLIs:            []setup.CLIStatus{{Name: "agy", Installed: true}},
			Warnings:        setup.Warnings{XHigh: []setup.XHighWarning{}, SameFamily: []setup.SameFamilyWarning{}},
		},
	}
	h := newSetupRig(t, be)

	// 1. Before an owner token is minted, GET /api/setup returns 401 with no-store.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/api/setup", nil)
	req.Host = "127.0.0.1:43210"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET: %d, want 401", rec.Code)
	}
	if !strings.Contains(strings.ToLower(rec.Header().Get("Cache-Control")), "no-store") {
		t.Fatalf("missing Cache-Control: no-store on 401: %q", rec.Header().Get("Cache-Control"))
	}

	// 2. Minted owner token is 64 lowercase hex characters.
	tok, err := h.IssueOwnerToken()
	if err != nil {
		t.Fatalf("IssueOwnerToken: %v", err)
	}
	if len(tok) != 64 {
		t.Fatalf("token length = %d, want 64", len(tok))
	}
	for _, c := range tok {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			t.Fatalf("non-hex char %q in token %q", c, tok)
		}
	}

	// 3. Wrong token returns 401; valid token returns 200 with state JSON.
	reqBad := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/api/setup", nil)
	reqBad.Host = "127.0.0.1:43210"
	reqBad.Header.Set("X-Zn-Token", strings.Repeat("0", 64))
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusUnauthorized {
		t.Fatalf("bad token GET: %d, want 401", recBad.Code)
	}

	reqOK := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/api/setup", nil)
	reqOK.Host = "127.0.0.1:43210"
	reqOK.Header.Set("X-Zn-Token", tok)
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("valid token GET: %d (%s)", recOK.Code, recOK.Body.String())
	}
	var got setup.State
	if err := json.Unmarshal(recOK.Body.Bytes(), &got); err != nil {
		t.Fatalf("json unmarshal: %v", err)
	}
	if got.Project != "demo" || got.Mode != setup.ModeInRepo {
		t.Fatalf("state = %+v", got)
	}

	// 4. POST /api/setup refuses cross-site / missing Origin / oversized payloads.
	reqCross := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/api/setup", strings.NewReader(`{}`))
	reqCross.Host = "127.0.0.1:43210"
	reqCross.Header.Set("X-Zn-Token", tok)
	reqCross.Header.Set("Origin", "http://127.0.0.1:43210")
	reqCross.Header.Set("Sec-Fetch-Site", "cross-site")
	recCross := httptest.NewRecorder()
	h.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST: %d, want 403", recCross.Code)
	}

	reqNoOrg := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/api/setup", strings.NewReader(`{}`))
	reqNoOrg.Host = "127.0.0.1:43210"
	reqNoOrg.Header.Set("X-Zn-Token", tok)
	recNoOrg := httptest.NewRecorder()
	h.ServeHTTP(recNoOrg, reqNoOrg)
	if recNoOrg.Code != http.StatusForbidden {
		t.Fatalf("missing-Origin POST: %d, want 403", recNoOrg.Code)
	}

	bigBody := strings.Repeat("a", (64<<10)+128)
	reqBig := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/api/setup", strings.NewReader(bigBody))
	reqBig.Host = "127.0.0.1:43210"
	reqBig.Header.Set("X-Zn-Token", tok)
	reqBig.Header.Set("Origin", "http://127.0.0.1:43210")
	reqBig.Header.Set("Sec-Fetch-Site", "same-origin")
	recBig := httptest.NewRecorder()
	h.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge && recBig.Code != http.StatusBadRequest {
		t.Fatalf("oversized POST: %d, want 413 or 400", recBig.Code)
	}

	// 5. Existing GET-only route still refuses POST with 405.
	reqApr := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/api/approvals", strings.NewReader(`{}`))
	reqApr.Host = "127.0.0.1:43210"
	reqApr.Header.Set("Origin", "http://127.0.0.1:43210")
	recApr := httptest.NewRecorder()
	h.ServeHTTP(recApr, reqApr)
	if recApr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/approvals: %d, want 405", recApr.Code)
	}

	// 6. Valid POST /api/setup saves and returns updated State.
	reqPost := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/api/setup", strings.NewReader(`{"mode":"local","project":"demo2","test_command":"pytest"}`))
	reqPost.Host = "127.0.0.1:43210"
	reqPost.Header.Set("X-Zn-Token", tok)
	reqPost.Header.Set("Origin", "http://127.0.0.1:43210")
	reqPost.Header.Set("Sec-Fetch-Site", "same-origin")
	recPost := httptest.NewRecorder()
	h.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusOK {
		t.Fatalf("valid POST: %d (%s)", recPost.Code, recPost.Body.String())
	}
	var updated setup.State
	if err := json.Unmarshal(recPost.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Project != "demo2" || updated.TestCommand != "pytest" {
		t.Fatalf("updated = %+v", updated)
	}

	// 7. Re-issuing an owner token replaces and invalidates the previous token.
	tok2, err := h.IssueOwnerToken()
	if err != nil {
		t.Fatalf("second IssueOwnerToken: %v", err)
	}
	if tok2 == tok || len(tok2) != 64 {
		t.Fatalf("expected distinct 64-char token, got %q", tok2)
	}
	reqOld := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/api/setup", nil)
	reqOld.Host = "127.0.0.1:43210"
	reqOld.Header.Set("X-Zn-Token", tok)
	recOld := httptest.NewRecorder()
	h.ServeHTTP(recOld, reqOld)
	if recOld.Code != http.StatusUnauthorized {
		t.Fatalf("replaced token GET: %d, want 401", recOld.Code)
	}
	reqNew := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/api/setup", nil)
	reqNew.Host = "127.0.0.1:43210"
	reqNew.Header.Set("X-Zn-Token", tok2)
	recNew := httptest.NewRecorder()
	h.ServeHTTP(recNew, reqNew)
	if recNew.Code != http.StatusOK {
		t.Fatalf("new token GET: %d, want 200", recNew.Code)
	}

	// 8. POST without Sec-Fetch-Site: same-origin is rejected with 403.
	reqNoSite := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/api/setup", strings.NewReader(`{"mode":"local"}`))
	reqNoSite.Host = "127.0.0.1:43210"
	reqNoSite.Header.Set("X-Zn-Token", tok2)
	reqNoSite.Header.Set("Origin", "http://127.0.0.1:43210")
	recNoSite := httptest.NewRecorder()
	h.ServeHTTP(recNoSite, reqNoSite)
	if recNoSite.Code != http.StatusForbidden {
		t.Fatalf("missing Sec-Fetch-Site POST: %d, want 403", recNoSite.Code)
	}

	// 9. POST with trailing JSON tokens is rejected with 400.
	reqTrail := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/api/setup", strings.NewReader(`{"mode":"local"}{"extra":1}`))
	reqTrail.Host = "127.0.0.1:43210"
	reqTrail.Header.Set("X-Zn-Token", tok2)
	reqTrail.Header.Set("Origin", "http://127.0.0.1:43210")
	reqTrail.Header.Set("Sec-Fetch-Site", "same-origin")
	recTrail := httptest.NewRecorder()
	h.ServeHTTP(recTrail, reqTrail)
	if recTrail.Code != http.StatusBadRequest {
		t.Fatalf("trailing JSON POST: %d, want 400", recTrail.Code)
	}
}
