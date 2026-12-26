package trackerfmt

import (
	"testing"
)

func TestNextRoundStepZeroMax(t *testing.T) {
	t.Parallel()
	step := NextRoundStep(nil, 0)
	if step.Kind != "settled" || step.Number != 0 || step.Max != 0 || step.Reason != "review_rounds=0" {
		t.Fatalf("NextRoundStep(nil, 0) = %+v", step)
	}
}

func TestHasPostCodeApprovalWithProfile(t *testing.T) {
	t.Parallel()
	hash := "abcdef0123456789"
	base := "# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n"
	ok := base + "| 2026-12-25 10:00 | approved | human:pat | design=abcdef012345; stage=post-code; profile=fast |\n"
	if !HasPostCodeApproval(ok, hash) {
		t.Fatal("expected valid profile=fast post-code approval to pass")
	}
	bad := base + "| 2026-12-25 10:00 | approved | human:pat | design=abcdef012345; stage=post-code; profile=none |\n"
	if HasPostCodeApproval(bad, hash) {
		t.Fatal("expected reserved profile=none post-code approval to fail")
	}
	bad2 := base + "| 2026-12-25 10:00 | approved | human:pat | design=abcdef012345; stage=post-code; profile=BAD |\n"
	if HasPostCodeApproval(bad2, hash) {
		t.Fatal("expected invalid profile=BAD post-code approval to fail")
	}
}

func TestSpendTSVProfileRoundTrip(t *testing.T) {
	t.Parallel()
	r := SpendRow{When: "2026-12-25 10:00", Subject: "s", Added: 1, Removed: 0, Phase: "build", Unmeasured: "tokens,wall,cpu,ai", WorkProfile: "fast"}
	line := RenderSpendTSVRow(r)
	parsed, err := ParseSpendTSV(ProfileSpendTSVHeader + "\n" + line + "\n")
	if err != nil || len(parsed) != 1 || parsed[0].WorkProfile != "fast" {
		t.Fatalf("ParseSpendTSV 13-col = (%+v, %v)", parsed, err)
	}
	legacy := RenderSpendTSVRow(SpendRow{When: "2026-12-25 10:00", Subject: "s", Added: 1, Removed: 0, Phase: "build", Unmeasured: "tokens,wall,cpu,ai"})
	mixed, err := ParseSpendTSV(ProfileSpendTSVHeader + "\n" + legacy + "\n" + line + "\n")
	if err != nil || len(mixed) != 2 || mixed[0].WorkProfile != "" || mixed[1].WorkProfile != "fast" {
		t.Fatalf("ParseSpendTSV mixed = (%+v, %v)", mixed, err)
	}
	if line == legacy {
		t.Fatal("expected WorkProfile to differentiate rendered TSV dedup key")
	}
}
