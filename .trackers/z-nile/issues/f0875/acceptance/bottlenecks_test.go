package stats_test

import (
	"testing"

	"znile/internal/leadtime"
	"znile/internal/stats"
)

func f64p(v float64) *float64 { return &v }

func TestAC1_BottleneckAnalyzerContract(t *testing.T) {
	t.Parallel()

	// 1. Category 1 (wait_stage) with complete leadtime data -> HumanWait -> #/inbox.
	facts := stats.StatsFacts{
		Version: stats.FactsVersion,
		At:      1735600000,
		LeadTime: &stats.LeadTimeSummary{
			HasHistory: true,
			All: stats.LeadTimeGroup{
				Group:       "all",
				Tickets:     2,
				LeadSeconds: 5000,
				Buckets: map[string]int64{
					leadtime.HumanWait.Key():      3600,
					leadtime.MeasuredActive.Key(): 1400,
				},
				Unavailable: 0,
				Bottleneck:  leadtime.HumanWait.Key(),
			},
			Tickets: []stats.LeadTimeTicket{
				{TicketID: "f0002", Project: "z-nile", LeadSeconds: 2000, Buckets: map[string]int64{leadtime.HumanWait.Key(): 1200}, Quota: "complete"},
				{TicketID: "f0001", Project: "z-nile", LeadSeconds: 3000, Buckets: map[string]int64{leadtime.HumanWait.Key(): 2400}, Quota: "complete"},
				{TicketID: "R0009", Project: "z-nile", LeadSeconds: 9999, Buckets: map[string]int64{leadtime.HumanWait.Key(): 9999}, Quota: "complete"},
			},
		},
		Tickets: []stats.TicketLifecycle{
			// Category 3 (review_friction): f0010 (3 rounds), f0011 (2 send_backs), f0012 (5 findings), f0013 (below all thresholds).
			{TicketID: "f0010", TicketType: "feature", Project: "z-nile", Tributary: "ui", ReviewRounds: 3, SendBacks: 0, FindingsTotal: 2},
			{TicketID: "f0011", TicketType: "feature", Project: "z-nile", Tributary: "ui", ReviewRounds: 1, SendBacks: 2, FindingsTotal: 1},
			{TicketID: "f0012", TicketType: "chore", Project: "z-nile", Tributary: "core", ReviewRounds: 1, SendBacks: 0, FindingsTotal: 5},
			{TicketID: "f0013", TicketType: "feature", Project: "z-nile", Tributary: "ui", ReviewRounds: 2, SendBacks: 1, FindingsTotal: 4},
			{TicketID: "R0010", TicketType: "raft", Project: "z-nile", ReviewRounds: 9, SendBacks: 9, FindingsTotal: 99},
		},
		Steps: []stats.StepRow{
			// Category 2 (high_rework): tributary "ui" has 60% rework (f0010 rework-finding 600, f0013 first-pass 400).
			{Epoch: 1735590000, TicketID: "f0010", TicketType: "feature", Project: "z-nile", Tributary: "ui", Stage: "build", Model: "model-cheap", ReworkKind: stats.ReworkReviewFinding, TokensTotal: 600, ListUSD: f64p(1.0), Findings: 1, GateRuns: 2, GateSeconds: 20},
			{Epoch: 1735590100, TicketID: "f0013", TicketType: "feature", Project: "z-nile", Tributary: "ui", Stage: "build", Model: "model-cheap", ReworkKind: stats.ReworkFirstPass, TokensTotal: 400, ListUSD: f64p(1.0), Findings: 1, GateRuns: 2, GateSeconds: 20},
			// Category 4 (gate_slowness): 3 eligible tickets -> means 10s (f0010), 10s (f0013), 100s (f0012 -> > 2*10s median).
			{Epoch: 1735590200, TicketID: "f0012", TicketType: "chore", Project: "z-nile", Tributary: "core", Stage: "test", Model: "model-mid", ReworkKind: stats.ReworkFirstPass, TokensTotal: 500, ListUSD: f64p(2.0), Findings: 1, GateRuns: 1, GateSeconds: 100},
			{Epoch: 1735590300, TicketID: "f0014", TicketType: "chore", Project: "z-nile", Tributary: "core", Stage: "test", Model: "model-mid", ReworkKind: stats.ReworkFirstPass, TokensTotal: 500, ListUSD: f64p(2.0), Findings: 1},
			// Category 5 (model_outlier): model-expensive has mean list_usd 20.0 across 2 tickets vs median 2.0 (> 2x).
			{Epoch: 1735590400, TicketID: "f0020", TicketType: "feature", Project: "pickman", Tributary: "core", Stage: "design", Model: "model-expensive", ReworkKind: stats.ReworkFirstPass, TokensTotal: 500, ListUSD: f64p(25.0), Findings: 0},
			{Epoch: 1735590500, TicketID: "f0021", TicketType: "feature", Project: "pickman", Tributary: "core", Stage: "design", Model: "model-expensive", ReworkKind: stats.ReworkFirstPass, TokensTotal: 500, ListUSD: f64p(15.0), Findings: 0},
			// Raft step must be ignored everywhere.
			{Epoch: 1735590600, TicketID: "R0010", TicketType: "raft", Project: "z-nile", Tributary: "ui", Stage: "build", Model: "model-raft", ReworkKind: stats.ReworkSendBack, TokensTotal: 99999, ListUSD: f64p(999.0), Findings: 50, GateRuns: 1, GateSeconds: 9999},
		},
	}

	cards := stats.AnalyzeBottlenecks(facts)
	byCat := map[string][]stats.BottleneckCard{}
	for _, c := range cards {
		for _, tk := range c.Tickets {
			if len(tk.TicketID) > 0 && tk.TicketID[0] == 'R' {
				t.Fatalf("raft ticket %s leaked into bottleneck category %s", tk.TicketID, c.Category)
			}
		}
		byCat[c.Category] = append(byCat[c.Category], c)
	}

	// Verify Category 1 (HumanWait -> #/inbox, sorted descending: f0001 then f0002).
	ws := byCat[stats.BottleneckWaitStage]
	if len(ws) != 1 || ws[0].SliceKey != leadtime.HumanWait.Key() {
		t.Fatalf("wait_stage = %+v, want 1 card for human_wait", ws)
	}
	if len(ws[0].Tickets) != 2 || ws[0].Tickets[0].TicketID != "f0001" || ws[0].Tickets[1].TicketID != "f0002" {
		t.Fatalf("wait_stage tickets = %+v, want [f0001, f0002]", ws[0].Tickets)
	}
	if ws[0].Route != stats.InboxRoute || ws[0].Tickets[0].Route != stats.InboxRoute {
		t.Fatalf("HumanWait must route to %q, got card=%q ticket=%q", stats.InboxRoute, ws[0].Route, ws[0].Tickets[0].Route)
	}

	// Verify Category 2 (high_rework > 20%, lists only non-first-pass tickets).
	hr := byCat[stats.BottleneckHighRework]
	if len(hr) == 0 {
		t.Fatalf("expected high_rework cards, got none")
	}
	foundUI := false
	for _, c := range hr {
		if c.MetricValue <= 20.0 {
			t.Fatalf("high_rework card %s:%s has rework_pct %.2f <= 20", c.SliceDimension, c.SliceKey, c.MetricValue)
		}
		if c.SliceDimension == "tributary" && c.SliceKey == "ui" {
			foundUI = true
			if len(c.Tickets) != 1 || c.Tickets[0].TicketID != "f0010" || c.Tickets[0].Route != stats.TicketRoute("f0010") {
				t.Fatalf("ui high_rework tickets = %+v, want [f0010 -> #/ticket/f0010]", c.Tickets)
			}
		}
	}
	if !foundUI {
		t.Fatalf("expected tributary:ui high_rework card, got %+v", hr)
	}

	// Verify Category 3 (review_friction: f0010, f0011, f0012; f0013 excluded).
	rf := byCat[stats.BottleneckReviewFriction]
	if len(rf) != 1 || len(rf[0].Tickets) != 3 {
		t.Fatalf("review_friction = %+v, want 1 card with 3 tickets", rf)
	}
	wantRF := []string{"f0010", "f0011", "f0012"}
	for i, wid := range wantRF {
		if rf[0].Tickets[i].TicketID != wid || rf[0].Tickets[i].Route != stats.TicketRoute(wid) {
			t.Fatalf("review_friction[%d] = %+v, want %s", i, rf[0].Tickets[i], wid)
		}
	}

	// Verify Category 4 (gate_slowness: f0012 exceeds 2x median 10s).
	gs := byCat[stats.BottleneckGateSlowness]
	if len(gs) != 1 || len(gs[0].Tickets) != 1 || gs[0].Tickets[0].TicketID != "f0012" {
		t.Fatalf("gate_slowness = %+v, want [f0012]", gs)
	}
	if gs[0].Tickets[0].Route != stats.TicketRoute("f0012") {
		t.Fatalf("gate_slowness route = %q, want %q", gs[0].Tickets[0].Route, stats.TicketRoute("f0012"))
	}

	// Verify Category 5 (model_outlier: model-expensive labeled list price, f0020 then f0021).
	mo := byCat[stats.BottleneckModelOutlier]
	if len(mo) != 1 || mo[0].SliceKey != "model-expensive" {
		t.Fatalf("model_outlier = %+v, want 1 card for model-expensive", mo)
	}
	if mo[0].ListPriceLabel != stats.ListPriceLabel {
		t.Fatalf("model_outlier list_price_label = %q, want %q", mo[0].ListPriceLabel, stats.ListPriceLabel)
	}
	if len(mo[0].Tickets) != 2 || mo[0].Tickets[0].TicketID != "f0020" || mo[0].Tickets[1].TicketID != "f0021" {
		t.Fatalf("model_outlier tickets = %+v, want [f0020, f0021]", mo[0].Tickets)
	}

	// 2. Fallback paths: incomplete quota -> stage_seconds alphabetical tie-break; <3 gate tickets -> 300s threshold.
	fallbackFacts := stats.StatsFacts{
		Version: stats.FactsVersion,
		LeadTime: &stats.LeadTimeSummary{
			HasHistory: true,
			All: stats.LeadTimeGroup{
				Group:       "all",
				Tickets:     1,
				LeadSeconds: 1000,
				Unavailable: 1,
			},
		},
		Tickets: []stats.TicketLifecycle{
			{TicketID: "f0101", TicketType: "feature", StageSeconds: map[string]float64{"design": 500, "build": 500}},
			{TicketID: "f0102", TicketType: "feature", StageSeconds: map[string]float64{"build": 200, "design": 200}},
		},
		Steps: []stats.StepRow{
			{Epoch: 1735590000, TicketID: "f0101", TicketType: "feature", GateRuns: 1, GateSeconds: 301},
			{Epoch: 1735590100, TicketID: "f0102", TicketType: "feature", GateRuns: 1, GateSeconds: 300},
		},
	}
	fbCards := stats.AnalyzeBottlenecks(fallbackFacts)
	var fbWait, fbGate *stats.BottleneckCard
	for i := range fbCards {
		switch fbCards[i].Category {
		case stats.BottleneckWaitStage:
			fbWait = &fbCards[i]
		case stats.BottleneckGateSlowness:
			fbGate = &fbCards[i]
		}
	}
	if fbWait == nil || fbWait.SliceDimension != "stage" || fbWait.SliceKey != "build" {
		t.Fatalf("fallback wait_stage = %+v, want stage:build (alphabetical tie-break)", fbWait)
	}
	if len(fbWait.Tickets) != 2 || fbWait.Tickets[0].TicketID != "f0101" || fbWait.Tickets[0].Route != stats.TicketRoute("f0101") {
		t.Fatalf("fallback wait_stage tickets = %+v, want [f0101 -> #/ticket/f0101, f0102]", fbWait.Tickets)
	}
	if fbGate == nil || len(fbGate.Tickets) != 1 || fbGate.Tickets[0].TicketID != "f0101" {
		t.Fatalf("fallback gate_slowness (<3 tickets, >300s) = %+v, want [f0101]", fbGate)
	}
}
