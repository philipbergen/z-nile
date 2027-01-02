package dispatch

import (
	"testing"
)

func TestPlanFilingFrontier(t *testing.T) {
	t.Parallel()

	if ExitQuota != 7 {
		t.Fatalf("ExitQuota = %d, want 7", ExitQuota)
	}
	settled := &RoundStep{Kind: "settled", Number: 1, Max: 1}
	got := PlanFiling(FilingInput{
		Mode:     "final",
		Dir:      ".trackers/z-nile/rafts/active/R0010",
		Prefix:   "final-review-",
		RaftID:   "R0010",
		Reviews:  map[string]string{"final-review-001.md": "Verdict: approve\n"},
		Step:     settled,
		Frontier: true,
	})
	if got.Refusal != "" || got.Number != 2 {
		t.Fatalf("PlanFiling(settled, Frontier=true) = %+v, want Number=2", got)
	}

	malformed := &RoundStep{Kind: "malformed", Number: 1, Max: 1, Reason: "final-review-001.md has no verdict"}
	gotBad := PlanFiling(FilingInput{
		Mode:     "final",
		Dir:      ".trackers/z-nile/rafts/active/R0010",
		Prefix:   "final-review-",
		RaftID:   "R0010",
		Reviews:  map[string]string{"final-review-001.md": "no verdict\n"},
		Step:     malformed,
		Frontier: true,
	})
	if gotBad.Refusal == "" {
		t.Fatalf("PlanFiling(malformed, Frontier=true) must still refuse")
	}
}
