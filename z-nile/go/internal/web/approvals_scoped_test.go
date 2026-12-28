package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type stubIndexProvider struct {
	approvalsBody []byte
}

func (s stubIndexProvider) UnitsJSON(context.Context) ([]byte, string, bool)  { return nil, "", false }
func (s stubIndexProvider) ThemesJSON(context.Context) ([]byte, string, bool) { return nil, "", false }
func (s stubIndexProvider) ApprovalsJSON(context.Context) ([]byte, string, bool) {
	return s.approvalsBody, `W/"idx-stub"`, true
}
func (s stubIndexProvider) ItemJSON(context.Context, string) ([]byte, string, bool) {
	return nil, "", false
}
func (s stubIndexProvider) ExplainerHTML(context.Context, string) ([]byte, string, bool) {
	return nil, "", false
}
func (s stubIndexProvider) BusClaims(context.Context) []BusClaim   { return nil }
func (s stubIndexProvider) BusWorkers(context.Context) []BusWorker { return nil }

// TestApprovalsPreservesScopedQueueFacts verifies that a scoped approvals.json
// written by `./zn approve <scope> --queue` is never shadowed by the unscoped
// hot tracker index.
func TestApprovalsPreservesScopedQueueFacts(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	h := &Handler{
		Index: stubIndexProvider{
			approvalsBody: []byte(`{"state":"ok","facts":{"version":2,"at":1,"run":"","scope":"","themes":[]}}`),
		},
	}
	getApprovals := func() map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/approvals", nil)
		h.approvals(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/approvals status = %d body=%s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		return out
	}

	// 1. Scoped FactsPath on disk must take precedence over unscoped Index.
	scopedFile := filepath.Join(tmp, "approvals-scoped.json")
	if err := os.WriteFile(scopedFile, []byte(`{"version":2,"at":2,"run":"20261218T000000Z-aaaa","scope":"R0336","themes":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h.FactsPath = scopedFile
	got := getApprovals()
	if got["state"] != "ok" {
		t.Fatalf("scoped approvals state = %v", got)
	}
	factsMap, _ := got["facts"].(map[string]any)
	if factsMap["scope"] != "R0336" {
		t.Fatalf("scoped approvals.json was shadowed by hot index: got scope=%v", factsMap["scope"])
	}

	// 2. Unscoped FactsPath on disk yields to hot Index when QueueExplicit is false.
	unscopedFile := filepath.Join(tmp, "approvals-unscoped.json")
	if err := os.WriteFile(unscopedFile, []byte(`{"version":2,"at":2,"run":"20261218T000000Z-bbbb","scope":"","themes":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h.FactsPath = unscopedFile
	got2 := getApprovals()
	factsMap2, _ := got2["facts"].(map[string]any)
	if factsMap2["run"] != "" {
		t.Fatalf("expected unscoped hot index reply when FactsPath scope is empty, got run=%v", factsMap2["run"])
	}

	// 3. QueueExplicit=true always serves FactsPath even when scope is empty.
	h.QueueExplicit = true
	got3 := getApprovals()
	factsMap3, _ := got3["facts"].(map[string]any)
	if factsMap3["run"] != "20261218T000000Z-bbbb" {
		t.Fatalf("QueueExplicit=true did not serve FactsPath: got run=%v", factsMap3["run"])
	}
}
