package web_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"znile/internal/live"
	"znile/internal/web"
)

type stubActions struct {
	approveReq *web.ApproveReq
	answerReq  *web.AnswerReq
	reworkReq  *web.ReworkReq
	ideaReq    *web.IdeaReq
	code       int
	err        error
}

func (s *stubActions) Approve(_ context.Context, req web.ApproveReq) (web.ApproveResp, int, error) {
	s.approveReq = &req
	if s.err != nil {
		return web.ApproveResp{}, s.code, s.err
	}
	return web.ApproveResp{OK: true, ID: req.ID, Hash: req.Hash, Applied: true}, http.StatusOK, nil
}

func (s *stubActions) Answer(_ context.Context, req web.AnswerReq) (web.AnswerResp, int, error) {
	s.answerReq = &req
	if s.err != nil {
		return web.AnswerResp{}, s.code, s.err
	}
	src := req.Source
	if src == "" {
		src = "dispatch"
	}
	return web.AnswerResp{OK: true, ID: req.ID, Source: src, NextHint: "answered"}, http.StatusOK, nil
}

func (s *stubActions) Rework(_ context.Context, req web.ReworkReq) (web.ReworkResp, int, error) {
	s.reworkReq = &req
	if s.err != nil {
		return web.ReworkResp{}, s.code, s.err
	}
	return web.ReworkResp{OK: true, ID: req.ID, Stage: req.Stage}, http.StatusOK, nil
}

func (s *stubActions) NewIdea(_ context.Context, req web.IdeaReq) (web.IdeaResp, int, error) {
	s.ideaReq = &req
	if s.err != nil {
		return web.IdeaResp{}, s.code, s.err
	}
	return web.IdeaResp{OK: true, ID: "f0999", Path: ".trackers/z-nile/issues/f0999/f0999.md"}, http.StatusOK, nil
}

func newActionHandler(t *testing.T, actions web.ActionRunner) (*web.Handler, string) {
	t.Helper()
	h := &web.Handler{
		Core:    live.New(live.Config{}),
		Addr:    "127.0.0.1:43211",
		Actions: actions,
	}
	tok, err := h.IssueOwnerToken()
	if err != nil {
		t.Fatal(err)
	}
	return h, tok
}

func doOwnerPost(h *web.Handler, path, tok, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43211"+path, strings.NewReader(body))
	req.Host = "127.0.0.1:43211"
	req.Header.Set("Origin", "http://127.0.0.1:43211")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if tok != "" {
		req.Header.Set("X-Zn-Token", tok)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestOwnerPostGuardsAndClearToken(t *testing.T) {
	h, tok := newActionHandler(t, &stubActions{})
	validBody := `{"id":"c0001","hash":"` + strings.Repeat("a", 64) + `"}`

	// Missing Origin -> 403
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43211/api/approve", strings.NewReader(validBody))
	req.Host = "127.0.0.1:43211"
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("X-Zn-Token", tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing Origin: got %d, want 403", rec.Code)
	}

	// Missing Sec-Fetch-Site -> 403
	req2 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43211/api/approve", strings.NewReader(validBody))
	req2.Host = "127.0.0.1:43211"
	req2.Header.Set("Origin", "http://127.0.0.1:43211")
	req2.Header.Set("X-Zn-Token", tok)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("missing Sec-Fetch-Site: got %d, want 403", rec2.Code)
	}

	// Wrong token -> 401 naming ./zn app --owner
	recBad := doOwnerPost(h, "/api/approve", strings.Repeat("0", 64), validBody)
	if recBad.Code != http.StatusUnauthorized || !strings.Contains(recBad.Body.String(), "./zn app --owner") {
		t.Fatalf("bad token: %d %s", recBad.Code, recBad.Body.String())
	}

	// Unknown JSON field -> 400
	recUnk := doOwnerPost(h, "/api/approve", tok, `{"id":"c0001","hash":"`+strings.Repeat("a", 64)+`","extra":1}`)
	if recUnk.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: got %d, want 400", recUnk.Code)
	}

	// Oversized body -> 413
	recBig := doOwnerPost(h, "/api/ideas", tok, `{"desc":"`+strings.Repeat("x", (64<<10)+100)+`"}`)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body: got %d, want 413", recBig.Code)
	}

	// ClearOwnerToken invalidates active token immediately
	h.ClearOwnerToken()
	recCleared := doOwnerPost(h, "/api/approve", tok, validBody)
	if recCleared.Code != http.StatusUnauthorized {
		t.Fatalf("after ClearOwnerToken: got %d, want 401", recCleared.Code)
	}
}

func TestOwnerPostValidationAndEarlyConflict(t *testing.T) {
	stub := &stubActions{}
	h, tok := newActionHandler(t, stub)
	goodHash := strings.Repeat("a", 64)
	staleHash := strings.Repeat("b", 64)
	h.FactsPath = writeFacts(t, `{"version":2,"themes":[{"id":"t","title":"T","purpose":"","rafts":[{"id":"R0001","title":"R","tickets":[{"id":"c0001","title":"T","hash":"`+goodHash+`","why":"no approval"}]}]}]}`)

	// Early 409 on approve hash mismatch without calling engine
	rec409 := doOwnerPost(h, "/api/approve", tok, `{"id":"c0001","hash":"`+staleHash+`"}`)
	if rec409.Code != http.StatusConflict || !strings.Contains(strings.ToLower(rec409.Body.String()), "hash") {
		t.Fatalf("approve mismatch: %d %s", rec409.Code, rec409.Body.String())
	}
	if stub.approveReq != nil {
		t.Fatal("engine should not be called on early hash mismatch")
	}

	// Valid approve delegates to ActionRunner
	recOK := doOwnerPost(h, "/api/approve", tok, `{"id":"c0001","hash":"`+goodHash+`"}`)
	if recOK.Code != http.StatusOK || stub.approveReq == nil || stub.approveReq.ID != "c0001" {
		t.Fatalf("approve ok: %d %s %+v", recOK.Code, recOK.Body.String(), stub.approveReq)
	}

	// Early 409 on rework hash mismatch
	recRw409 := doOwnerPost(h, "/api/rework", tok, `{"id":"c0001","stage":"design","reason":"redo","hash":"`+staleHash+`"}`)
	if recRw409.Code != http.StatusConflict {
		t.Fatalf("rework mismatch: %d %s", recRw409.Code, recRw409.Body.String())
	}

	// Rework bad stage -> 400; valid -> 200
	if rec := doOwnerPost(h, "/api/rework", tok, `{"id":"c0001","stage":"build","reason":"redo","hash":"`+goodHash+`"}`); rec.Code != 400 {
		t.Fatalf("rework bad stage: %d", rec.Code)
	}
	if rec := doOwnerPost(h, "/api/rework", tok, `{"id":"c0001","stage":"design","reason":"redo","hash":"`+goodHash+`","guess":"G1"}`); rec.Code != 200 || stub.reworkReq == nil || stub.reworkReq.Guess != "G1" {
		t.Fatalf("rework valid: %d %s", rec.Code, rec.Body.String())
	}

	// Answer validation & delegation
	if rec := doOwnerPost(h, "/api/answer", tok, `{"id":"f0010","hash":"`+goodHash+`","answers":[]}`); rec.Code != 400 {
		t.Fatalf("empty answers: %d", rec.Code)
	}
	recAns := doOwnerPost(h, "/api/answer", tok, `{"id":"f0010","hash":"`+goodHash+`","answers":[{"key":"Q1","choice":"Keep"}]}`)
	if recAns.Code != 200 || stub.answerReq == nil || len(stub.answerReq.Answers) != 1 {
		t.Fatalf("valid answer: %d %s", recAns.Code, recAns.Body.String())
	}

	// Ideas validation: digit-leading title derives [a-z] slug; control char in title rejected
	if rec := doOwnerPost(h, "/api/ideas", tok, `{"kind":"feature","title":"bad\ntitle","desc":"body"}`); rec.Code != 400 {
		t.Fatalf("newline title: %d", rec.Code)
	}
	recIdea := doOwnerPost(h, "/api/ideas", tok, `{"kind":"feature","title":"401 Stale Token Banner","desc":"Show banner","project":"pickman"}`)
	if recIdea.Code != 200 || stub.ideaReq == nil {
		t.Fatalf("valid idea: %d %s", recIdea.Code, recIdea.Body.String())
	}
	if stub.ideaReq.Kind != "f" || !strings.HasPrefix(stub.ideaReq.Slug, "idea-401-") {
		t.Fatalf("derived idea req = %+v", stub.ideaReq)
	}

	// Engine error status propagation
	stub.code = http.StatusConflict
	stub.err = errors.New("ticket is draft")
	recErr := doOwnerPost(h, "/api/approve", tok, `{"id":"c0002","hash":"`+goodHash+`"}`)
	if recErr.Code != http.StatusConflict {
		t.Fatalf("engine 409 propagation: %d %s", recErr.Code, recErr.Body.String())
	}
	var errBody map[string]any
	if err := json.Unmarshal(recErr.Body.Bytes(), &errBody); err != nil || errBody["ok"] != false {
		t.Fatalf("error body: %s", recErr.Body.String())
	}
}
