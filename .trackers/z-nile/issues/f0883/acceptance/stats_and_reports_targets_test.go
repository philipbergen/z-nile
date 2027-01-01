package stats_test

import (
	"testing"

	"znile/internal/leadtime"
	"znile/internal/stats"
)

// TestAC3_StatsAndReportsWaitTargetsStageMix verifies independent per-group wait-to-active ratios,
// 33/33/33 stage distribution against configurable targets, and first-class gate/blocked/AI-fanout bottlenecks.
func TestAC3_StatsAndReportsWaitTargetsStageMix(t *testing.T) {
	t.Parallel()

	targets := stats.DefaultTargets()
	if targets.AIWaitMaxPct != 10 || targets.BlockedWaitMaxPct != 10 || targets.HumanWaitMaxPct != 10 ||
		targets.StageIdeaDesignPct != 33 || targets.StageCodePct != 33 || targets.StageReviewPct != 33 ||
		targets.ReworkMaxPct != 20 || targets.EscapesMax != 0 {
		t.Fatalf("unexpected DefaultTargets: %+v", targets)
	}

	// Independent wait groups vs active time (1000s active):
	// - AI wait = 80s (8% < 10% -> pass)
	// - Blocked wait = 100s (10.0% not < 10% -> fail)
	// - Human wait = 90s (9% < 10% -> pass)
	// Note: sum is 27%, yet AI and Human each pass independently because targets are per-group.
	ws := leadtime.WaitSummary{
		Group:               "all",
		Tickets:             2,
		LeadSeconds:         1270,
		ActiveSeconds:       1000,
		QuotaWaitSeconds:    20,
		AIFanoutWaitSeconds: 60,
		AIWaitSeconds:       80,
		BlockedWaitSeconds:  100,
		HumanWaitSeconds:    90,
	}
	wt := stats.ComputeWaitTargets(ws, targets)
	if len(wt.Groups) != 3 {
		t.Fatalf("expected 3 wait groups, got %d", len(wt.Groups))
	}
	byGroup := map[string]stats.WaitGroupRatio{}
	for _, g := range wt.Groups {
		byGroup[g.Group] = g
	}
	if byGroup["ai_wait"].Pass == nil || !*byGroup["ai_wait"].Pass {
		t.Fatalf("ai_wait (8%% < 10%%) must pass independently: %+v", byGroup["ai_wait"])
	}
	if byGroup["blocked_wait"].Pass == nil || *byGroup["blocked_wait"].Pass {
		t.Fatalf("blocked_wait (10%% not < 10%%) must fail: %+v", byGroup["blocked_wait"])
	}
	if byGroup["human_wait"].Pass == nil || !*byGroup["human_wait"].Pass {
		t.Fatalf("human_wait (9%% < 10%%) must pass independently: %+v", byGroup["human_wait"])
	}

	// Active-time stage distribution: idea+design 300s (30%), code 500s (50%), review 200s (20%), other 50s (excluded).
	steps := []stats.StepRow{
		{TicketID: "f0101", TicketType: "feature", Stage: "design", AISeconds: 300},
		{TicketID: "f0101", TicketType: "feature", Stage: "code", AISeconds: 500, GateSeconds: 420, GateRuns: 1},
		{TicketID: "f0101", TicketType: "feature", Stage: "review", AISeconds: 200},
		{TicketID: "f0101", TicketType: "feature", Stage: "other", AISeconds: 50},
		{TicketID: "R0001", TicketType: "raft", Stage: "code", AISeconds: 9999}, // excluded raft
	}
	mix := stats.ComputeStageMix(steps, targets)
	if mix.TotalActiveSeconds != 1000 || mix.OtherSeconds != 50 || len(mix.Buckets) != 3 {
		t.Fatalf("unexpected StageMix: %+v", mix)
	}
	if mix.Buckets[0].Stage != "idea_design" || mix.Buckets[0].ActualPct == nil || *mix.Buckets[0].ActualPct != 30.0 {
		t.Fatalf("idea_design mismatch: %+v", mix.Buckets[0])
	}
	if mix.Buckets[1].Stage != "code" || mix.Buckets[1].ActualPct == nil || *mix.Buckets[1].ActualPct != 50.0 {
		t.Fatalf("code mismatch: %+v", mix.Buckets[1])
	}
	if mix.Buckets[2].Stage != "review" || mix.Buckets[2].ActualPct == nil || *mix.Buckets[2].ActualPct != 20.0 {
		t.Fatalf("review mismatch: %+v", mix.Buckets[2])
	}

	// Bottlenecks surface gate_slowness, blocked_wait, and ai_fanout_wait as first-class cards.
	facts := stats.StatsFacts{
		Version:     stats.FactsVersion,
		Steps:       steps,
		Targets:     &targets,
		WaitTargets: &wt,
		StageMix:    &mix,
		LeadTime: &stats.LeadTimeSummary{
			HasHistory: true,
			Tickets: []stats.LeadTimeTicket{
				{TicketID: "f0101", Project: "z-nile", LeadSeconds: 1270, ActiveSeconds: 1000, BlockedWaitSeconds: 100, AIFanoutWaitSeconds: 60, AIWaitSeconds: 80},
			},
		},
	}
	cards := stats.AnalyzeBottlenecks(facts)
	seen := map[string]bool{}
	for _, c := range cards {
		seen[c.Category] = true
	}
	for _, wantCat := range []string{stats.BottleneckGateSlowness, stats.BottleneckBlockedWait, stats.BottleneckAIFanoutWait} {
		if !seen[wantCat] {
			t.Errorf("AnalyzeBottlenecks missing category %q (got cards: %+v)", wantCat, cards)
		}
	}
}
