package stats

import (
	"strings"
	"testing"

	"znile/internal/leadtime"
)

func f64Ptr(v float64) *float64 { return &v }

func TestAnalyzeBottlenecksEmpty(t *testing.T) {
	t.Parallel()
	cards := AnalyzeBottlenecks(StatsFacts{Version: FactsVersion})
	if len(cards) != 0 {
		t.Fatalf("empty facts produced %d cards, want 0", len(cards))
	}
}

func TestAnalyzeBottlenecksWaitStageLeadTimeAndFallback(t *testing.T) {
	t.Parallel()

	// Complete leadtime with HumanWait as top bucket -> #/inbox.
	facts := StatsFacts{
		Version: FactsVersion,
		LeadTime: &LeadTimeSummary{
			HasHistory: true,
			All: LeadTimeGroup{
				Group:       "all",
				Tickets:     2,
				LeadSeconds: 4000,
				Buckets: map[string]int64{
					leadtime.HumanWait.Key():      2500,
					leadtime.MeasuredActive.Key(): 1500,
				},
				Unavailable: 0,
				Bottleneck:  leadtime.HumanWait.Key(),
			},
			Tickets: []LeadTimeTicket{
				{TicketID: "f0002", Project: "z-nile", LeadSeconds: 1500, Buckets: map[string]int64{leadtime.HumanWait.Key(): 1000}, Quota: "complete"},
				{TicketID: "f0001", Project: "z-nile", LeadSeconds: 2500, Buckets: map[string]int64{leadtime.HumanWait.Key(): 1500}, Quota: "complete"},
				{TicketID: "f0003", Project: "z-nile", LeadSeconds: 500, Buckets: map[string]int64{leadtime.MeasuredActive.Key(): 500}, Quota: "complete"},
				{TicketID: "R0001", Project: "z-nile", LeadSeconds: 9999, Buckets: map[string]int64{leadtime.HumanWait.Key(): 9999}, Quota: "complete"},
			},
		},
	}
	cards := AnalyzeBottlenecks(facts)
	if len(cards) != 1 || cards[0].Category != BottleneckWaitStage {
		t.Fatalf("cards = %+v, want 1 wait_stage card", cards)
	}
	if cards[0].SliceKey != leadtime.HumanWait.Key() || cards[0].Route != InboxRoute {
		t.Fatalf("card = %+v, want human_wait -> %q", cards[0], InboxRoute)
	}
	if len(cards[0].Tickets) != 2 || cards[0].Tickets[0].TicketID != "f0001" || cards[0].Tickets[1].TicketID != "f0002" {
		t.Fatalf("tickets = %+v, want [f0001, f0002]", cards[0].Tickets)
	}
	if cards[0].Tickets[0].Route != InboxRoute || cards[0].Tickets[1].Route != InboxRoute {
		t.Fatalf("HumanWait ticket routes must be %q, got %+v", InboxRoute, cards[0].Tickets)
	}

	// Non-HumanWait bucket routes to #/ticket/<id>.
	factsActive := StatsFacts{
		Version: FactsVersion,
		LeadTime: &LeadTimeSummary{
			HasHistory: true,
			All: LeadTimeGroup{
				Group:       "all",
				Tickets:     1,
				LeadSeconds: 2000,
				Buckets: map[string]int64{
					leadtime.MeasuredActive.Key(): 2000,
				},
				Unavailable: 0,
				Bottleneck:  leadtime.MeasuredActive.Key(),
			},
			Tickets: []LeadTimeTicket{
				{TicketID: "f0010", Project: "z-nile", LeadSeconds: 2000, Buckets: map[string]int64{leadtime.MeasuredActive.Key(): 2000}, Quota: "complete"},
			},
		},
	}
	cardsActive := AnalyzeBottlenecks(factsActive)
	if len(cardsActive) != 1 || cardsActive[0].Tickets[0].Route != TicketRoute("f0010") {
		t.Fatalf("non-HumanWait route = %+v, want %q", cardsActive, TicketRoute("f0010"))
	}

	// Fallback when LeadTime is nil or Unavailable > 0: alphabetical tie-break on stage_seconds.
	fb := StatsFacts{
		Version: FactsVersion,
		Tickets: []TicketLifecycle{
			{TicketID: "f0020", TicketType: "feature", StageSeconds: map[string]float64{"design": 300, "build": 300}},
			{TicketID: "f0021", TicketType: "feature", StageSeconds: map[string]float64{"build": 300, "design": 300}},
			{TicketID: "R0022", TicketType: "raft", StageSeconds: map[string]float64{"alpha": 9999}},
		},
	}
	fbCards := AnalyzeBottlenecks(fb)
	if len(fbCards) != 1 || fbCards[0].SliceDimension != "stage" || fbCards[0].SliceKey != "build" {
		t.Fatalf("fallback = %+v, want stage:build", fbCards)
	}
	if len(fbCards[0].Tickets) != 2 || fbCards[0].Tickets[0].TicketID != "f0020" || fbCards[0].Tickets[1].TicketID != "f0021" {
		t.Fatalf("fallback tickets tie-break = %+v, want [f0020, f0021]", fbCards[0].Tickets)
	}
}

func TestAnalyzeBottlenecksHighReworkReviewGateAndModelOutliers(t *testing.T) {
	t.Parallel()

	facts := StatsFacts{
		Version: FactsVersion,
		Tickets: []TicketLifecycle{
			// Review friction: f0001 (3 rounds), f0002 (2 rounds, 2 send_backs), f0003 (1 round, 0 send_backs, 5 findings), f0004 (below all).
			{TicketID: "f0001", TicketType: "feature", Project: "z-nile", Tributary: "ui", ReviewRounds: 3, SendBacks: 0, FindingsTotal: 1},
			{TicketID: "f0002", TicketType: "feature", Project: "z-nile", Tributary: "ui", ReviewRounds: 2, SendBacks: 2, FindingsTotal: 1},
			{TicketID: "f0003", TicketType: "chore", Project: "z-nile", Tributary: "core", ReviewRounds: 1, SendBacks: 0, FindingsTotal: 5},
			{TicketID: "f0004", TicketType: "feature", Project: "z-nile", Tributary: "ui", ReviewRounds: 2, SendBacks: 1, FindingsTotal: 4},
			{TicketID: "R0099", TicketType: "raft", Project: "z-nile", ReviewRounds: 9, SendBacks: 9, FindingsTotal: 99},
		},
		Steps: []StepRow{
			// Rework > 20%: ui has 50% rework (f0001 review-finding 500, f0004 first-pass 500).
			// Gate slowness: 3 tickets -> means 10s (f0001), 10s (f0004), 25s (f0003 > 2*10s).
			// Model quality outlier: model-buggy has mean findings 10.0 across 2 tickets vs median 1.0 (> 2x).
			{Epoch: 1000, TicketID: "f0001", TicketType: "feature", Project: "z-nile", Tributary: "ui", Stage: "build", Model: "model-a", ReworkKind: ReworkReviewFinding, TokensTotal: 500, ListUSD: f64Ptr(1.0), Findings: 1, GateRuns: 2, GateSeconds: 20},
			{Epoch: 1100, TicketID: "f0004", TicketType: "feature", Project: "z-nile", Tributary: "ui", Stage: "build", Model: "model-a", ReworkKind: ReworkFirstPass, TokensTotal: 500, ListUSD: f64Ptr(1.0), Findings: 1, GateRuns: 2, GateSeconds: 20},
			{Epoch: 1200, TicketID: "f0003", TicketType: "chore", Project: "z-nile", Tributary: "core", Stage: "test", Model: "model-b", ReworkKind: ReworkFirstPass, TokensTotal: 500, ListUSD: f64Ptr(1.0), Findings: 1, GateRuns: 1, GateSeconds: 25},
			{Epoch: 1300, TicketID: "f0005", TicketType: "chore", Project: "z-nile", Tributary: "core", Stage: "test", Model: "model-b", ReworkKind: ReworkFirstPass, TokensTotal: 500, ListUSD: f64Ptr(1.0), Findings: 1},
			{Epoch: 1400, TicketID: "f0006", TicketType: "feature", Project: "pickman", Tributary: "core", Stage: "design", Model: "model-buggy", ReworkKind: ReworkFirstPass, TokensTotal: 500, ListUSD: f64Ptr(1.0), Findings: 12},
			{Epoch: 1500, TicketID: "f0007", TicketType: "feature", Project: "pickman", Tributary: "core", Stage: "design", Model: "model-buggy", ReworkKind: ReworkFirstPass, TokensTotal: 500, ListUSD: f64Ptr(1.0), Findings: 8},
			// Raft step must be ignored.
			{Epoch: 1600, TicketID: "R0099", TicketType: "raft", Project: "z-nile", Tributary: "ui", Stage: "build", Model: "model-raft", ReworkKind: ReworkSendBack, TokensTotal: 99999, ListUSD: f64Ptr(999.0), Findings: 99, GateRuns: 1, GateSeconds: 9999},
		},
	}

	cards := AnalyzeBottlenecks(facts)
	byCat := map[string][]BottleneckCard{}
	for _, c := range cards {
		for _, tk := range c.Tickets {
			if isRaftRecord(tk.TicketID, "") {
				t.Fatalf("raft ticket %s leaked into %s", tk.TicketID, c.Category)
			}
		}
		byCat[c.Category] = append(byCat[c.Category], c)
	}

	// Category 2: high_rework
	hr := byCat[BottleneckHighRework]
	if len(hr) == 0 {
		t.Fatalf("expected high_rework cards")
	}
	for i := 1; i < len(hr); i++ {
		if hr[i].MetricValue > hr[i-1].MetricValue {
			t.Fatalf("high_rework not sorted descending: %+v", hr)
		}
	}

	// Category 3: review_friction
	rf := byCat[BottleneckReviewFriction]
	if len(rf) != 1 || len(rf[0].Tickets) != 3 {
		t.Fatalf("review_friction = %+v, want 3 tickets", rf)
	}
	if rf[0].Tickets[0].TicketID != "f0001" || rf[0].Tickets[1].TicketID != "f0002" || rf[0].Tickets[2].TicketID != "f0003" {
		t.Fatalf("review_friction order = %+v, want [f0001, f0002, f0003]", rf[0].Tickets)
	}

	// Category 4: gate_slowness
	gs := byCat[BottleneckGateSlowness]
	if len(gs) != 1 || len(gs[0].Tickets) != 1 || gs[0].Tickets[0].TicketID != "f0003" {
		t.Fatalf("gate_slowness = %+v, want [f0003]", gs)
	}

	// Category 5: model_outlier (quality outlier)
	mo := byCat[BottleneckModelOutlier]
	if len(mo) != 1 || mo[0].SliceKey != "model-buggy" {
		t.Fatalf("model_outlier = %+v, want [model-buggy]", mo)
	}
	if len(mo[0].Tickets) != 2 || mo[0].Tickets[0].TicketID != "f0006" || mo[0].Tickets[1].TicketID != "f0007" {
		t.Fatalf("model_outlier tickets = %+v, want [f0006, f0007]", mo[0].Tickets)
	}
}

func TestAnalyzeBottlenecksModelOutlierNeedsTwoModels(t *testing.T) {
	t.Parallel()
	// Only 1 qualifying model -> must emit no model_outlier card.
	facts := StatsFacts{
		Version: FactsVersion,
		Steps: []StepRow{
			{Epoch: 1000, TicketID: "f0001", TicketType: "feature", Model: "solo", ListUSD: f64Ptr(100.0), Findings: 50},
			{Epoch: 1100, TicketID: "f0002", TicketType: "feature", Model: "solo", ListUSD: f64Ptr(100.0), Findings: 50},
		},
	}
	for _, c := range AnalyzeBottlenecks(facts) {
		if c.Category == BottleneckModelOutlier {
			t.Fatalf("expected no model_outlier with <2 qualifying models, got %+v", c)
		}
	}
}

func TestAnalyzeBottlenecksDualOutlierUnpricedTicketAndEmptyID(t *testing.T) {
	t.Parallel()
	facts := StatsFacts{
		Version: FactsVersion,
		LeadTime: &LeadTimeSummary{
			HasHistory: true,
			All: LeadTimeGroup{
				Group:       "all",
				Tickets:     1,
				LeadSeconds: 1000,
				Buckets:     map[string]int64{leadtime.MeasuredActive.Key(): 1000},
			},
			Tickets: []LeadTimeTicket{
				{TicketID: "", Project: "z-nile", LeadSeconds: 900, Buckets: map[string]int64{leadtime.MeasuredActive.Key(): 900}},
				{TicketID: "f0001", Project: "z-nile", LeadSeconds: 100, Buckets: map[string]int64{leadtime.MeasuredActive.Key(): 100}},
			},
		},
		Steps: []StepRow{
			{Epoch: 1000, TicketID: "f0001", TicketType: "feature", Model: "m1", ListUSD: f64Ptr(1.0), Findings: 1},
			{Epoch: 1100, TicketID: "f0002", TicketType: "feature", Model: "m1", ListUSD: f64Ptr(1.0), Findings: 1},
			{Epoch: 1200, TicketID: "f0003", TicketType: "feature", Model: "m2", ListUSD: f64Ptr(1.0), Findings: 1},
			{Epoch: 1300, TicketID: "f0004", TicketType: "feature", Model: "m2", ListUSD: f64Ptr(1.0), Findings: 1},
			// m-bad is both a cost outlier ($10 vs $1 median) and quality outlier (6.67 vs 1 median),
			// and f0007 is unpriced (ListUSD == nil) with 20 findings.
			{Epoch: 1400, TicketID: "f0005", TicketType: "feature", Model: "m-bad", ListUSD: f64Ptr(10.0), Findings: 0},
			{Epoch: 1500, TicketID: "f0006", TicketType: "feature", Model: "m-bad", ListUSD: f64Ptr(10.0), Findings: 0},
			{Epoch: 1600, TicketID: "f0007", TicketType: "feature", Model: "m-bad", ListUSD: nil, Findings: 20},
		},
	}

	cards := AnalyzeBottlenecks(facts)
	var waitCard, outlierCard *BottleneckCard
	for i := range cards {
		switch cards[i].Category {
		case BottleneckWaitStage:
			waitCard = &cards[i]
		case BottleneckModelOutlier:
			outlierCard = &cards[i]
		}
	}
	if waitCard == nil || len(waitCard.Tickets) != 1 || waitCard.Tickets[0].TicketID != "f0001" {
		t.Fatalf("empty TicketID should be skipped in wait_stage, got %+v", waitCard)
	}
	if outlierCard == nil || outlierCard.SliceKey != "m-bad" {
		t.Fatalf("expected m-bad outlier card, got %+v", outlierCard)
	}
	if !strings.Contains(outlierCard.Summary, "findings/ticket") || !strings.Contains(outlierCard.Summary, ListPriceLabel) {
		t.Fatalf("dual outlier summary should mention both cost and findings: %q", outlierCard.Summary)
	}
	var unpriced *BottleneckOffender
	for i := range outlierCard.Tickets {
		if outlierCard.Tickets[i].TicketID == "f0007" {
			unpriced = &outlierCard.Tickets[i]
		}
	}
	if unpriced == nil {
		t.Fatalf("unpriced high-findings ticket f0007 missing from m-bad offenders: %+v", outlierCard.Tickets)
	}
	if unpriced.ListPriceLabel != "" || unpriced.Unit != "findings" || unpriced.Value != 20 || strings.Contains(unpriced.Detail, "$0.00") {
		t.Fatalf("unpriced offender must not fabricate $0.00 list price: %+v", *unpriced)
	}

	// Empty TicketID in Tickets fallback must also be skipped.
	fb := StatsFacts{
		Version: FactsVersion,
		Tickets: []TicketLifecycle{
			{TicketID: "", TicketType: "feature", StageSeconds: map[string]float64{"build": 999}},
			{TicketID: "f0010", TicketType: "feature", StageSeconds: map[string]float64{"build": 100}},
		},
	}
	fbCards := AnalyzeBottlenecks(fb)
	if len(fbCards) != 1 || len(fbCards[0].Tickets) != 1 || fbCards[0].Tickets[0].TicketID != "f0010" {
		t.Fatalf("empty TicketID should be skipped in stage fallback, got %+v", fbCards)
	}
}
