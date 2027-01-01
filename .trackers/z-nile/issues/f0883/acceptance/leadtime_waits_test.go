package leadtime_test

import (
	"testing"

	"znile/internal/leadtime"
)

// TestAC2_LeadtimeIdleDecomposition verifies BlockedWait, AIFanoutWait, AIWait, HumanWait, and UnknownWait
// decomposition while keeping leadtime.Buckets (6 elements) and SplitTicket unchanged.
func TestAC2_LeadtimeIdleDecomposition(t *testing.T) {
	t.Parallel()

	// Preserve f0532's 6-bucket contract.
	if len(leadtime.Buckets) != 6 {
		t.Fatalf("len(leadtime.Buckets) = %d, want 6 (f0532 compatibility)", len(leadtime.Buckets))
	}

	// Ticket window [0, 1000):
	// - depends_on f0001 landed at t=300 -> BlockedSpan [0, 300)
	// - Active work during [100, 200) (active takes precedence over blocked) and [500, 700) -> 300s active
	// - Human wait during [400, 450) -> 50s human wait
	// - Quota wait during [700, 750) -> 50s quota wait
	// - Remaining blocked idle: [0, 100) + [200, 300) = 200s blocked wait
	// - Remaining unblocked idle with QuotaComplete: [300, 400) + [450, 500) + [750, 1000) = 400s AI fan-out wait
	w := leadtime.Window{ID: "f0100", Project: "z-nile", Start: 0, End: 1000}
	blocked, unknownDeps := leadtime.BlockedSpans(w, map[string]int64{"f0001": 300}, []string{"f0001"}, nil)
	if unknownDeps != 0 || len(blocked) != 1 || blocked[0].From != 0 || blocked[0].To != 300 {
		t.Fatalf("BlockedSpans = %+v, unknown=%d", blocked, unknownDeps)
	}
	tk := leadtime.Ticket{
		Window: w,
		Quota:  leadtime.QuotaComplete,
		Spans: []leadtime.Span{
			{From: 100, To: 200, Bucket: leadtime.MeasuredActive, Source: "spend"},
			{From: 500, To: 700, Bucket: leadtime.UnmeasuredActive, Source: "spend"},
			{From: 400, To: 450, Bucket: leadtime.HumanWait, Source: "approval"},
			{From: 700, To: 750, Bucket: leadtime.QuotaWait, Source: "quota"},
		},
	}
	ws, err := leadtime.DecomposeWaits(tk, blocked, unknownDeps)
	if err != nil {
		t.Fatalf("DecomposeWaits: %v", err)
	}
	if ws.LeadSeconds != 1000 || ws.ActiveSeconds != 300 || ws.HumanWaitSeconds != 50 ||
		ws.BlockedWaitSeconds != 200 || ws.QuotaWaitSeconds != 50 ||
		ws.AIFanoutWaitSeconds != 400 || ws.AIWaitSeconds != 450 || ws.UnknownWaitSeconds != 0 {
		t.Fatalf("unexpected WaitSplit: %+v", ws)
	}
	if ws.ActiveSeconds+ws.HumanWaitSeconds+ws.BlockedWaitSeconds+ws.AIWaitSeconds+ws.UnknownWaitSeconds != ws.LeadSeconds {
		t.Fatalf("wait split does not sum to LeadSeconds: %+v", ws)
	}

	// Untracked upstream dependency must not be guessed as blocked or AI fan-out wait.
	b2, unk2 := leadtime.BlockedSpans(w, map[string]int64{}, []string{"f9999"}, nil)
	if unk2 != 1 || len(b2) != 0 {
		t.Fatalf("expected 1 unknown dep and 0 blocked spans, got %d, %+v", unk2, b2)
	}
	wsUnk, err := leadtime.DecomposeWaits(tk, b2, unk2)
	if err != nil {
		t.Fatalf("DecomposeWaits(unknown dep): %v", err)
	}
	if wsUnk.AIFanoutWaitSeconds != 0 || wsUnk.UnknownWaitSeconds != 600 {
		t.Fatalf("unknown dep must route unattributed idle to UnknownWaitSeconds, got %+v", wsUnk)
	}

	sum := leadtime.SummarizeWaits("all", []leadtime.WaitSplit{ws})
	if pct, ok := sum.RatioPct(sum.AIWaitSeconds); !ok || pct != 150.0 {
		t.Fatalf("RatioPct(AIWait) = %v, %v; want 150.0, true", pct, ok)
	}
}
