package web_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/livefacts"
	"znile/internal/live"
	"znile/internal/trackerindex"
	"znile/internal/web"
)

func TestF0712AC3_UnitsEnrichmentAndWeakETag(t *testing.T) {
	t.Parallel()
	manyOpen := make([]string, 12)
	for i := range manyOpen {
		manyOpen[i] = "F" + string(rune('1'+i%9)) + ": pending decision"
	}
	rawUnits := map[string]any{
		"version":       1,
		"at":            1700000100,
		"commit":        "abc1234",
		"sig":           "s",
		"withdrawn_cut": 0,
		"dropped":       0,
		"units": []map[string]any{
			{
				"id":             "f0001",
				"kind":           "ticket",
				"title":          "Enriched ticket",
				"project":        "z-nile",
				"state":          "backlog",
				"tributary":      "ui",
				"themes":         []string{"ui"},
				"raft":           "",
				"members":        []string{},
				"depends_on":     []string{},
				"design_stage":   "ready",
				"has_questions":  true,
				"has_open_human": true,
				"open_human":     manyOpen,
			},
			{
				"id":           "f0002",
				"kind":         "ticket",
				"title":        "Bad design stage",
				"project":      "z-nile",
				"state":        "backlog",
				"tributary":    "ui",
				"themes":       []string{"ui"},
				"raft":         "",
				"members":      []string{},
				"depends_on":   []string{},
				"design_stage": "invalid-stage",
			},
		},
	}
	data, err := json.Marshal(rawUnits)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "units.json")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	h := &web.Handler{Core: live.New(live.Config{}), UnitsPath: p}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	h.Addr = srv.Listener.Addr().String()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/units", nil)
	req.Host = h.Addr
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/units = %d: %s", resp.StatusCode, body)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatalf("GET /api/units omitted ETag header")
	}

	var out struct {
		State string `json:"state"`
		Facts struct {
			Dropped int              `json:"dropped"`
			Units   []map[string]any `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.State != "ok" {
		t.Fatalf("decode /api/units: err=%v state=%q body=%s", err, out.State, body)
	}
	byID := map[string]map[string]any{}
	for _, u := range out.Facts.Units {
		id, _ := u["id"].(string)
		byID[id] = u
	}
	u1 := byID["f0001"]
	if u1["design_stage"] != "ready" {
		t.Errorf("f0001 design_stage = %v, want %q", u1["design_stage"], "ready")
	}
	if u1["has_questions"] != true {
		t.Errorf("f0001 has_questions = %v, want true", u1["has_questions"])
	}
	if u1["has_open_human"] != true {
		t.Errorf("f0001 has_open_human = %v, want true", u1["has_open_human"])
	}
	oh, _ := u1["open_human"].([]any)
	if len(oh) != 10 {
		t.Errorf("f0001 open_human len = %d, want capped at 10", len(oh))
	}
	u2 := byID["f0002"]
	if _, exists := u2["design_stage"]; exists {
		t.Errorf("f0002 invalid design_stage was not dropped: %v", u2["design_stage"])
	}
	if out.Facts.Dropped < 1 {
		t.Errorf("dropped = %d, want >= 1 for invalid design_stage", out.Facts.Dropped)
	}

	// Verify weak ETag matching via If-None-Match.
	req2, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/units", nil)
	req2.Host = h.Addr
	weak := etag
	if !strings.HasPrefix(weak, "W/") {
		weak = "W/" + weak
	}
	req2.Header.Set("If-None-Match", weak)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotModified {
		t.Errorf("GET /api/units with weak If-None-Match=%s returned %d, want 304", weak, resp2.StatusCode)
	}

	// Verify livefacts.BuildUnits and InputsSig handle empty enrichment fields cleanly.
	base := livefacts.TrackerModel{
		Issues: []livefacts.IssueFact{
			{ItemFact: livefacts.ItemFact{ID: "f0001", Title: "Open", Project: "z-nile", State: "backlog", Tributary: "ui", Themes: []string{"ui"}, Body: "## Problem\n- P\n"}},
			{ItemFact: livefacts.ItemFact{ID: "c0002", Title: "Done", Project: "z-nile", State: "done", Tributary: "ui", Themes: []string{"ui"}, Body: "## Problem\n- P\n"}},
		},
	}
	sigBase := livefacts.InputsSig(base, "head", "", "")
	uf, err := livefacts.BuildUnits(livefacts.UnitsInput{At: 100, Commit: "abc", Model: base})
	if err != nil {
		t.Fatalf("livefacts.BuildUnits: %v", err)
	}
	enc, err := json.Marshal(uf)
	if err != nil {
		t.Fatalf("marshal livefacts.BuildUnits: %v", err)
	}
	if len(uf.Units) != 2 {
		t.Fatalf("livefacts.BuildUnits count = %d, want 2", len(uf.Units))
	}
	if strings.Contains(string(enc), `"design_stage"`) || strings.Contains(string(enc), `"has_open_human"`) {
		t.Errorf("expected empty enrichment fields to be omitted: %s", enc)
	}
	_ = sigBase
}

func runGitFixture(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func writeFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestF0712AC4_ItemEndpointAndIndex(t *testing.T) {
	t.Parallel()
	if !slices.Contains(web.Routes, "/api/item/") {
		t.Fatalf("web.Routes = %v, missing /api/item/", web.Routes)
	}

	h := &web.Handler{Core: live.New(live.Config{}), Index: nil}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	h.Addr = srv.Listener.Addr().String()

	// Invalid ID shape -> 404.
	reqBad, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/item/not-an-id", nil)
	reqBad.Host = h.Addr
	respBad, err := http.DefaultClient.Do(reqBad)
	if err != nil {
		t.Fatal(err)
	}
	respBad.Body.Close()
	if respBad.StatusCode != http.StatusNotFound {
		t.Errorf("GET /api/item/not-an-id = %d, want 404", respBad.StatusCode)
	}

	// Non-GET -> 405.
	reqPost, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/item/f0001", strings.NewReader(`{}`))
	reqPost.Host = h.Addr
	respPost, err := http.DefaultClient.Do(reqPost)
	if err != nil {
		t.Fatal(err)
	}
	respPost.Body.Close()
	if respPost.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/item/f0001 = %d, want 405", respPost.StatusCode)
	}

	// Nil Index with valid ID -> 200 {"state":"absent"}.
	reqAbs, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/item/f0001", nil)
	reqAbs.Host = h.Addr
	respAbs, err := http.DefaultClient.Do(reqAbs)
	if err != nil {
		t.Fatal(err)
	}
	absBody, _ := io.ReadAll(respAbs.Body)
	respAbs.Body.Close()
	if respAbs.StatusCode != http.StatusOK || !strings.Contains(string(absBody), `"absent"`) {
		t.Errorf("GET /api/item/f0001 (nil Index) = %d %s, want 200 absent", respAbs.StatusCode, absBody)
	}

	// Wrong Host -> 403.
	reqHost, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/item/f0001", nil)
	reqHost.Host = "evil.example:80"
	respHost, err := http.DefaultClient.Do(reqHost)
	if err != nil {
		t.Fatal(err)
	}
	respHost.Body.Close()
	if respHost.StatusCode != http.StatusForbidden {
		t.Errorf("GET /api/item/f0001 wrong Host = %d, want 403", respHost.StatusCode)
	}

	// Verify trackerindex.Index implements ItemJSON with unclipped content, member_items, 64 KiB cap, and weak ETag.
	repo := t.TempDir()
	runGitFixture(t, repo, "init", "-b", "main")
	writeFixtureFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0001/f0001.md", strings.Join([]string{
		"---",
		"id: f0001",
		"type: feature",
		"title: Full detail fixture",
		"slug: full-detail-fixture",
		"raft: R0001",
		"tributary: ui",
		"design: ready",
		"risk: normal",
		"created: 2026-12-20",
		"status: prepared",
		"---",
		"",
		"# f0001: Full detail fixture",
		"",
		"## Problem",
		"- Problem body " + strings.Repeat("p", 300),
		"",
		"## Non-goals",
		"- No POST routes.",
		"",
		"## Solution",
		"- Solution body " + strings.Repeat("s", 300),
		"",
		"## Design",
		"### Architecture",
		"- Unclipped design details " + strings.Repeat("d", 300),
		"",
		"## Test plan",
		"- acceptance/big.spec.luau :: case -> AC1",
		"Mutants: mutants.md",
		"",
		"## Acceptance criteria",
		"### Checked",
		"- AC1: works",
		"",
		"## Open to the human",
		"- F1: Need owner ruling on tab order. Answer: pending. Decision: confirm.",
		"",
	}, "\n"))
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0001/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0001/acceptance/big.spec.luau", "--!strict\n-- "+strings.Repeat("x", 70*1024)+"\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0001/guesses.md", "G1\tdesign\tOpen?\tChose A\tWhy A\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0001/design-review-001.md", "# Design review 001\n\n## Verdict\n\nrevise\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0001/design-refute-001.md", "# Design refute 001\n- F1: fixed\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0001/approval.md", "2026-12-20\thuman\t0123456789abcdef\tapproved\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/f0001/rework.md", "## W1\nstage: design\nwhen: 2026-12-20\nguess: none\nnote: check spacing\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/c0002/c0002.md", "---\nid: c0002\ntype: chore\ntitle: Done chore\nslug: done-chore\ntributary: ui\ndesign: ready\nrisk: easy\nstatus: done\n---\n\n# c0002: Done chore\n\n## Problem\n- Old problem.\n")
	writeFixtureFile(t, repo, ".trackers/z-nile/rafts/R0001/R0001.md", "---\nid: R0001\ntype: raft\ntitle: Test raft\nslug: test-raft\ntributary: ui\ndesign: ready\nissues: [f0001]\n---\n\n# R0001: Test raft\n")
	runGitFixture(t, repo, "add", ".")
	runGitFixture(t, repo, "commit", "-m", "fixture")

	idx := trackerindex.New(trackerindex.Config{RepoRoot: repo})
	type itemJSONer interface {
		ItemJSON(ctx context.Context, id string) ([]byte, string, bool)
	}
	ij, ok := any(idx).(itemJSONer)
	if !ok {
		t.Fatalf("trackerindex.Index does not implement ItemJSON(context.Context, string) ([]byte, string, bool)")
	}
	ctx := context.Background()
	itemBody, itemETag, found := ij.ItemJSON(ctx, "f0001")
	if !found {
		t.Fatalf("ItemJSON(f0001) returned ok=false")
	}
	if !strings.HasPrefix(itemETag, `W/"`) {
		t.Errorf("ItemJSON(f0001) etag = %q, want weak ETag W/\"...\"", itemETag)
	}
	var env struct {
		State string `json:"state"`
		Item  struct {
			ID       string `json:"id"`
			Problem  string `json:"problem"`
			NonGoals string `json:"non_goals"`
			Solution string `json:"solution"`
			CheckSh  string `json:"check_sh"`
			Specs    []struct {
				Name string `json:"name"`
				Text string `json:"text"`
				Size int    `json:"size"`
			} `json:"specs"`
			Guesses   []map[string]any `json:"guesses"`
			Reviews   []map[string]any `json:"reviews"`
			Refutes   []map[string]any `json:"refutes"`
			OpenHuman []string         `json:"open_human"`
			Approval  map[string]any   `json:"approval"`
			Rework    []map[string]any `json:"rework"`
		} `json:"item"`
	}
	if err := json.Unmarshal(itemBody, &env); err != nil {
		t.Fatalf("decode ItemJSON(f0001): %v", err)
	}
	if env.State != "ok" || env.Item.ID != "f0001" {
		t.Fatalf("ItemJSON(f0001) state=%q id=%q", env.State, env.Item.ID)
	}
	if !strings.Contains(env.Item.NonGoals, "No POST routes.") {
		t.Errorf("ItemJSON(f0001) non_goals = %q", env.Item.NonGoals)
	}
	if len(env.Item.Problem) < 300 || len(env.Item.Solution) < 300 {
		t.Errorf("ItemJSON(f0001) unexpectedly clipped problem/solution")
	}
	if !strings.Contains(env.Item.CheckSh, `AC1: ok`) {
		t.Errorf("ItemJSON(f0001) check_sh = %q", env.Item.CheckSh)
	}
	if len(env.Item.Specs) != 1 {
		t.Fatalf("ItemJSON(f0001) specs len = %d, want 1", len(env.Item.Specs))
	}
	if len(env.Item.Specs[0].Text) > 65536+len("...") {
		t.Errorf("ItemJSON(f0001) spec text len = %d, exceeds 64 KiB ClipAt cap", len(env.Item.Specs[0].Text))
	}
	if !strings.HasSuffix(env.Item.Specs[0].Text, "...") {
		t.Errorf("ItemJSON(f0001) clipped spec missing ClipAt ellipsis suffix")
	}
	if env.Item.Specs[0].Size <= 65536 {
		t.Errorf("ItemJSON(f0001) spec full size = %d, want > 65536", env.Item.Specs[0].Size)
	}
	if len(env.Item.Reviews) == 0 || len(env.Item.Refutes) == 0 || len(env.Item.OpenHuman) == 0 || env.Item.Approval == nil {
		t.Errorf("ItemJSON(f0001) missing reviews=%d refutes=%d open_human=%d approval=%v",
			len(env.Item.Reviews), len(env.Item.Refutes), len(env.Item.OpenHuman), env.Item.Approval != nil)
	}

	// Raft includes member_items.
	raftBody, _, raftFound := ij.ItemJSON(ctx, "R0001")
	if !raftFound {
		t.Fatalf("ItemJSON(R0001) returned ok=false")
	}
	var rEnv struct {
		Item struct {
			MemberItems []struct {
				ID string `json:"id"`
			} `json:"member_items"`
		} `json:"item"`
	}
	if err := json.Unmarshal(raftBody, &rEnv); err != nil {
		t.Fatalf("decode ItemJSON(R0001): %v", err)
	}
	if len(rEnv.Item.MemberItems) != 1 || rEnv.Item.MemberItems[0].ID != "f0001" {
		t.Errorf("ItemJSON(R0001) member_items = %+v, want [f0001]", rEnv.Item.MemberItems)
	}

	// Done item is readable.
	if _, _, doneFound := ij.ItemJSON(ctx, "c0002"); !doneFound {
		t.Errorf("ItemJSON(c0002) returned ok=false for done item")
	}
	// Missing item returns ok=false.
	if _, _, missFound := ij.ItemJSON(ctx, "f0999"); missFound {
		t.Errorf("ItemJSON(f0999) returned ok=true for missing item")
	}
}
