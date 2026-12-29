package stats

import (
	"math"
	"strings"
	"testing"
)

func f64(v float64) *float64 { return &v }

func approx(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func sampleFacts() StatsFacts {
	return BuildFacts(
		1765000000,
		"abc1234",
		[]StepRow{
			{
				When:     "2026-12-05 10:00",
				TicketID: "f0010", TicketType: "feature", Risk: "normal", Tributary: "core", Project: "z-nile",
				Stage: "build", Model: "claude-opus-4-6", Alias: "heavy", CLI: "claude", Worker: "w1",
				ReworkKind: ReworkFirstPass, SkillsSHA: "aabbccddeeff", WorkProfile: "fast", Landed: true,
				ListUSD: f64(2.0), TokensIn: 2000, TokensOut: 1000, TokensCached: 6000,
				AISeconds: 100, WallSeconds: 150, LinesAdded: 80, LinesRemoved: 20, GateRuns: 1, Landings: 1,
			},
			{
				When:     "2026-12-05 11:00",
				TicketID: "f0010", TicketType: "feature", Risk: "normal", Tributary: "core", Project: "z-nile",
				Stage: "build", Model: "gemini-4-neon-high", Alias: "medium", CLI: "agy", Worker: "w2",
				ReworkKind: ReworkReviewFinding, SkillsSHA: "aabbccddeeff", WorkProfile: "", Landed: true,
				TokensIn: 1000, TokensOut: 500, TokensCached: 1000,
				AISeconds: 40, WallSeconds: 60, GateSeconds: 25, LinesAdded: 10, LinesRemoved: 5,
			},
			{
				When:     "2026-12-05 12:00",
				TicketID: "f0010", TicketType: "feature", Risk: "normal", Tributary: "core", Project: "z-nile",
				Stage: "prep", Model: "claude-opus-4-6", Alias: "heavy", CLI: "claude", Worker: "w1",
				ReworkKind: ReworkSendBack, SkillsSHA: "aabbccddeeff", WorkProfile: "", Landed: true,
				ListUSD: f64(0.5), TokensIn: 500, TokensOut: 250, TokensCached: 500,
				AISeconds: 20, WallSeconds: 30, LinesAdded: 5, LinesRemoved: 5,
			},
			{
				When:     "2026-12-06 14:00",
				TicketID: "d0020", TicketType: "defect", Risk: "easy", Tributary: "ui", Project: "z-nile",
				Stage: "build", Model: "claude-sonnet-4-6", Alias: "light", CLI: "claude", Worker: "w1",
				ReworkKind: ReworkDefect, SkillsSHA: "112233445566", WorkProfile: "", Landed: true,
				ListUSD: f64(1.0), TokensIn: 500, TokensOut: 500, TokensCached: 500,
				AISeconds: 30, WallSeconds: 50, LinesAdded: 15, LinesRemoved: 10,
			},
			// Must be dropped by BuildFacts.
			{
				When:     "2026-12-06 15:00",
				TicketID: "R0001", TicketType: "raft", ListUSD: f64(999.0),
			},
		},
		[]TicketLifecycle{
			{
				TicketID: "f0010", TicketType: "feature", Risk: "normal", Tributary: "core", Project: "z-nile",
				State: "done", Landed: true, IdeaToLandedSeconds: f64(7200),
				StageSeconds:      map[string]float64{"idea": 600, "build": 3600},
				OwnerWaitSeconds:  900,
				WorkerWaitSeconds: 300,
				ReviewRounds:      2, FindingsTotal: 4, FindingsRound1: 3, GuessesTotal: 4, GuessesUnchanged: 3,
			},
			{
				TicketID: "d0020", TicketType: "defect", Fixes: []string{"f0010"}, State: "done", Landed: true,
			},
			{
				TicketID: "R0001", TicketType: "raft",
			},
		},
	)
}

func TestBuildFactsDropsRaftsAndNormalizes(t *testing.T) {
	t.Parallel()
	f := sampleFacts()
	for _, s := range f.Steps {
		if strings.HasPrefix(s.TicketID, "R") || s.TicketType == "raft" {
			t.Fatalf("BuildFacts leaked raft step: %+v", s)
		}
	}
	for _, tk := range f.Tickets {
		if strings.HasPrefix(tk.TicketID, "R") || tk.TicketType == "raft" {
			t.Fatalf("BuildFacts leaked raft ticket: %+v", tk)
		}
	}
	if got := f.Steps[len(f.Steps)-1].CausalTargets; len(got) != 1 || got[0] != "f0010" {
		t.Fatalf("expected defect causal target [f0010], got %v", got)
	}
	if f.Steps[len(f.Steps)-1].TicketID != "f0010" {
		t.Fatalf("expected defect step attributed to causal target f0010, got %q", f.Steps[len(f.Steps)-1].TicketID)
	}
	if f.Steps[1].WorkProfile != "none" {
		t.Fatalf("empty work_profile must normalize to none, got %q", f.Steps[1].WorkProfile)
	}
}

func TestDefectMultiTargetChargingAndPerSliceQuality(t *testing.T) {
	t.Parallel()
	f := BuildFacts(
		1765000000,
		"abc1234",
		[]StepRow{
			{
				When: "2026-12-05 10:00", TicketID: "f0010", TicketType: "feature", Project: "p1",
				Stage: "build", ReworkKind: ReworkFirstPass, Landed: true, ListUSD: f64(4.0), TokensIn: 100, TokensOut: 50,
			},
			{
				When: "2026-12-05 11:00", TicketID: "f0020", TicketType: "feature", Project: "p2",
				Stage: "build", ReworkKind: ReworkFirstPass, Landed: true, ListUSD: f64(6.0), TokensIn: 200, TokensOut: 100,
			},
			{
				When: "2026-12-06 12:00", TicketID: "d0030", TicketType: "defect", Project: "p1",
				Stage: "build", ReworkKind: ReworkDefect, Landed: true, ListUSD: f64(2.0), TokensIn: 101, TokensOut: 40,
			},
		},
		[]TicketLifecycle{
			{
				TicketID: "f0010", TicketType: "feature", Project: "p1", State: "done", Landed: true,
				OwnerWaitSeconds: 100, FindingsTotal: 4, FindingsRound1: 4,
			},
			{
				TicketID: "f0020", TicketType: "feature", Project: "p2", State: "done", Landed: true,
				OwnerWaitSeconds: 500, FindingsTotal: 4, FindingsRound1: 1,
			},
			{
				TicketID: "d0030", TicketType: "defect", Project: "p1", Fixes: []string{"f0010", "f0020"}, State: "done", Landed: true,
			},
		},
	)

	// Global totals preserve exact sums (zero double-counting).
	globalUSD, err := QueryFacts(f, Query{Measure: "list_usd", Slice: "project", Range: "all"})
	if err != nil {
		t.Fatalf("global list_usd: %v", err)
	}
	if globalUSD.Total == nil || !approx(*globalUSD.Total, 12.0, 0.0001) {
		t.Fatalf("global list_usd = %v, want 12.0", globalUSD.Total)
	}
	if !approx(globalUSD.Rework.Defect, 2.0, 0.0001) {
		t.Fatalf("global defect rework = %v, want 2.0", globalUSD.Rework.Defect)
	}
	globalTok, err := QueryFacts(f, Query{Measure: "tokens_in", Slice: "project", Range: "all"})
	if err != nil || globalTok.Total == nil || !approx(*globalTok.Total, 401.0, 0.0001) {
		t.Fatalf("global tokens_in = %v err=%v, want 401", globalTok.Total, err)
	}

	// Single causal target f0010 receives 50% of d0030 ($1.00) as defect rework.
	f10, err := QueryFacts(f, Query{Measure: "list_usd", Slice: "pass_kind", Range: "all", TicketIDs: []string{"f0010"}})
	if err != nil {
		t.Fatalf("f0010 list_usd: %v", err)
	}
	if f10.Total == nil || !approx(*f10.Total, 5.0, 0.0001) {
		t.Fatalf("f0010 list_usd = %v, want 5.0", f10.Total)
	}
	if !approx(f10.Rework.Defect, 1.0, 0.0001) {
		t.Fatalf("f0010 defect rework = %v, want 1.0", f10.Rework.Defect)
	}

	// Per-slice lifecycle and quality metrics differ by project.
	ow, err := QueryFacts(f, Query{Measure: "owner_wait_seconds", Slice: "project", Range: "all"})
	if err != nil || len(ow.Rows) != 2 {
		t.Fatalf("owner_wait_seconds rows=%d err=%v, want 2", len(ow.Rows), err)
	}
	if ow.Rows[0].Value == nil || ow.Rows[1].Value == nil || !approx(*ow.Rows[0].Value, 100, 0.001) || !approx(*ow.Rows[1].Value, 500, 0.001) {
		t.Fatalf("per-project owner_wait_seconds = (%v, %v), want (100, 500)", ow.Rows[0].Value, ow.Rows[1].Value)
	}

	r1, err := QueryFacts(f, Query{Measure: "first_round_finding_share", Slice: "project", Range: "all"})
	if err != nil || len(r1.Rows) != 2 {
		t.Fatalf("first_round_finding_share rows=%d err=%v, want 2", len(r1.Rows), err)
	}
	if r1.Rows[0].Value == nil || r1.Rows[1].Value == nil || !approx(*r1.Rows[0].Value, 100, 0.001) || !approx(*r1.Rows[1].Value, 25, 0.001) {
		t.Fatalf("per-project first_round_finding_share = (%v, %v), want (100, 25)", r1.Rows[0].Value, r1.Rows[1].Value)
	}
}

func TestQueryFactsMeasuresReworkCacheAndRefusals(t *testing.T) {
	t.Parallel()
	f := sampleFacts()

	usd, err := QueryFacts(f, Query{Measure: "list_usd", Slice: "pass_kind", Range: "all"})
	if err != nil {
		t.Fatalf("list_usd query: %v", err)
	}
	if usd.Total == nil || !approx(*usd.Total, 3.5, 0.001) {
		t.Fatalf("list_usd total = %v, want 3.5", usd.Total)
	}
	if usd.ListPriceLabel != ListPriceLabel {
		t.Fatalf("list_price_label = %q, want %q", usd.ListPriceLabel, ListPriceLabel)
	}
	if !approx(usd.FirstPass, 2.0, 0.001) || !approx(usd.Rework.SendBack, 0.5, 0.001) || !approx(usd.Rework.Defect, 1.0, 0.001) || !approx(usd.Rework.Total, 1.5, 0.001) {
		t.Fatalf("usd rework breakdown mismatch: first=%v rework=%+v", usd.FirstPass, usd.Rework)
	}
	if usd.ListUSDCount != 3 || usd.ListUSDMissing != 1 {
		t.Fatalf("usd counts = (%d,%d), want (3,1)", usd.ListUSDCount, usd.ListUSDMissing)
	}

	tok, err := QueryFacts(f, Query{Measure: "tokens_total", Slice: "work_profile", Range: "all"})
	if err != nil {
		t.Fatalf("tokens_total query: %v", err)
	}
	if tok.CacheHitPct == nil || !approx(*tok.CacheHitPct, 8000.0*100.0/12000.0, 0.01) {
		t.Fatalf("cache_hit_pct = %v, want 66.67", tok.CacheHitPct)
	}
	if tok.ReworkPct == nil || !approx(*tok.ReworkPct, 5250.0*100.0/14250.0, 0.01) {
		t.Fatalf("rework_pct = %v, want 36.84", tok.ReworkPct)
	}
	if tok.CostPerLandedLine == nil || !approx(*tok.CostPerLandedLine, 3.5/150.0, 0.0001) {
		t.Fatalf("cost_per_landed_line = %v, want %.5f", tok.CostPerLandedLine, 3.5/150.0)
	}
	if tok.FirstRoundFindingShare == nil || !approx(*tok.FirstRoundFindingShare, 75.0, 0.01) {
		t.Fatalf("first_round_finding_share = %v, want 75", tok.FirstRoundFindingShare)
	}
	if tok.UnchangedGuessShare == nil || !approx(*tok.UnchangedGuessShare, 75.0, 0.01) {
		t.Fatalf("unchanged_guess_share = %v, want 75", tok.UnchangedGuessShare)
	}
	if tok.IdeaToLandedMeanSec == nil || !approx(*tok.IdeaToLandedMeanSec, 7200, 0.01) {
		t.Fatalf("idea_to_landed_mean_seconds = %v, want 7200", tok.IdeaToLandedMeanSec)
	}
	if tok.OwnerWaitSeconds != 900 || tok.WorkerWaitSeconds != 300 {
		t.Fatalf("wait times = (%v,%v), want (900,300)", tok.OwnerWaitSeconds, tok.WorkerWaitSeconds)
	}

	// Zero-denominator & missing-USD return nil (never NaN/Inf/0).
	empty := BuildFacts(1765000000, "x", []StepRow{{When: "2026-12-05 10:00", Epoch: 1764928800, TicketID: "c0001", TicketType: "chore"}}, nil)
	zeroUSD, err := QueryFacts(empty, Query{Measure: "list_usd", Range: "all"})
	if err != nil || zeroUSD.Total != nil {
		t.Fatalf("missing list_usd must return nil, got %v err=%v", zeroUSD.Total, err)
	}
	zeroCache, err := QueryFacts(empty, Query{Measure: "cache_hit_pct", Range: "all"})
	if err != nil || zeroCache.Total != nil {
		t.Fatalf("zero-denominator cache_hit_pct must return nil, got %v err=%v", zeroCache.Total, err)
	}
	zeroCPL, err := QueryFacts(empty, Query{Measure: "cost_per_landed_line", Range: "all"})
	if err != nil || zeroCPL.Total != nil {
		t.Fatalf("zero-denominator cost_per_landed_line must return nil, got %v err=%v", zeroCPL.Total, err)
	}

	// Every God View timeline preset works.
	for _, preset := range []string{"week", "month", "quarter", "half", "year", "6mo", "12mo", "ytd", "2year", "3year"} {
		if _, err := QueryFacts(f, Query{Measure: "ai_seconds", Slice: "stage", Range: preset}); err != nil {
			t.Errorf("preset %q failed: %v", preset, err)
		}
	}

	// Custom range + scope filtering.
	scoped, err := QueryFacts(f, Query{Measure: "list_usd", Slice: "ticket_type", Range: "custom", From: "2026-12-05", To: "2026-12-05", TicketIDs: []string{"f0010"}})
	if err != nil || scoped.Total == nil || !approx(*scoped.Total, 2.5, 0.001) {
		t.Fatalf("scoped custom query = %v err=%v, want 2.5", scoped.Total, err)
	}

	// Raft refusals.
	for _, bad := range []Query{
		{Measure: "list_usd", Slice: "raft"},
		{Measure: "rafts", Slice: "stage"},
		{Measure: "raft_count", Slice: "stage"},
	} {
		if _, err := QueryFacts(f, bad); err == nil || !strings.Contains(err.Error(), "2026-11-21") {
			t.Errorf("expected raft refusal for %+v, got %v", bad, err)
		}
	}
}

func TestSavedViewsRoundTripAndValidation(t *testing.T) {
	t.Parallel()
	v1 := SavedView{Name: "Zeta", Measure: "list_usd", DivideBy: "landed_line", Slice: "stage", TimeBucket: "week", Range: "quarter"}
	v2 := SavedView{Name: "alpha", Measure: "tokens_total", DivideBy: "none", Slice: "work_profile", TimeBucket: "day", Range: "all"}
	views, err := UpsertView(nil, v1)
	if err != nil {
		t.Fatalf("UpsertView v1: %v", err)
	}
	views, err = UpsertView(views, v2)
	if err != nil {
		t.Fatalf("UpsertView v2: %v", err)
	}
	if views[0].Name != "alpha" || views[1].Name != "Zeta" {
		t.Fatalf("views not sorted case-insensitively: %+v", views)
	}
	raw, err := RenderViews(views)
	if err != nil {
		t.Fatalf("RenderViews: %v", err)
	}
	parsed, err := ParseViews(raw)
	if err != nil || len(parsed) != 2 {
		t.Fatalf("ParseViews: len=%d err=%v", len(parsed), err)
	}
	afterDel, err := DeleteView(parsed, "ALPHA")
	if err != nil || len(afterDel) != 1 || afterDel[0].Name != "Zeta" {
		t.Fatalf("DeleteView: %+v err=%v", afterDel, err)
	}
	if _, err := DeleteView(afterDel, "missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected missing delete error, got %v", err)
	}
	if err := ValidateView(SavedView{Name: "bad", Measure: "list_usd", DivideBy: "none", Slice: "raft", TimeBucket: "day", Range: "all"}); err == nil || !strings.Contains(err.Error(), "2026-11-21") {
		t.Fatalf("expected raft refusal in ValidateView, got %v", err)
	}
	if err := ValidateView(SavedView{Name: "<script>", Measure: "list_usd", DivideBy: "none", Slice: "stage", TimeBucket: "day", Range: "all"}); err == nil {
		t.Fatalf("expected invalid view name error")
	}
}
