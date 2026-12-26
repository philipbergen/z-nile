package trackerfmt

import (
	"strings"
	"testing"
)

func TestAC11_AnswerChecks(t *testing.T) {
	t.Parallel()

	checks := AnswerChecks{
		IsBacklog: func(id string) bool { return id == "c0099" },
		HasNotWorthDoingLesson: func(id string) bool {
			return id == "zz-rules/not-worth"
		},
		IsAddedOfRaft: func(id string) bool {
			return id == "c0100" || id == "c0101"
		},
		IsInFrontOfTarget: func(addedID, targetID string) bool {
			return addedID == "c0100" && targetID == "c0010"
		},
	}

	// dropped: medium/low + not-worth-doing lesson accepted; high or ordinary lesson refused.
	revMed := "# Review 001\n\n### F1 [medium] med\nEvidence: x\n\nVerdict: revise\n"
	revHigh := "# Review 001\n\n### F1 [high] bug\nEvidence: x\n\nVerdict: revise\n"
	if got := Unresponded(JudgedReview{Review: revMed, Refute: "- F1: dropped zz-rules/not-worth: skip\n", Doc: "## Open to the human\nnone\n", ReviewName: "review-001.md", RefuteName: "refute-001.md", TargetID: "c0010", Checks: checks}); got != "" {
		t.Fatalf("medium dropped with not-worth-doing lesson should pass, got %q", got)
	}
	if got := Unresponded(JudgedReview{Review: revMed, Refute: "- F1: dropped zz-rules/ordinary: skip\n", Doc: "## Open to the human\nnone\n", ReviewName: "review-001.md", RefuteName: "refute-001.md", TargetID: "c0010", Checks: checks}); !strings.Contains(got, "not-worth-doing") {
		t.Fatalf("dropped with ordinary lesson must refuse naming not-worth-doing, got %q", got)
	}
	if got := Unresponded(JudgedReview{Review: revHigh, Refute: "- F1: dropped zz-rules/not-worth: skip\n", Doc: "## Open to the human\nnone\n", ReviewName: "review-001.md", RefuteName: "refute-001.md", TargetID: "c0010", Checks: checks}); !strings.Contains(strings.ToLower(got), "high") {
		t.Fatalf("high dropped must refuse naming high, got %q", got)
	}

	// added: non-member refused; high in front of target accepted; high last needs human ruling.
	if got := Unresponded(JudgedReview{Review: revMed, Refute: "- F1: added c0999: not member\n", Doc: "## Open to the human\nnone\n", ReviewName: "review-001.md", RefuteName: "refute-001.md", TargetID: "c0010", Checks: checks}); got == "" {
		t.Fatal("added naming non-member must refuse")
	}
	if got := Unanswered(JudgedReview{Review: revHigh, Refute: "- F1: added c0100: fix in front\n", Doc: "## Open to the human\nnone\n", ReviewName: "design-review-001.md", RefuteName: "design-refute-001.md", TargetID: "c0010", Checks: checks}); got != "" {
		t.Fatalf("high added in front of target should close without ruling, got %q", got)
	}
	if got := Unanswered(JudgedReview{Review: revHigh, Refute: "- F1: added c0101: fix last\n", Doc: "## Open to the human\nnone\n", ReviewName: "review-001.md", RefuteName: "refute-001.md", TargetID: "c0010", Checks: checks}); got == "" {
		t.Fatal("high added last without ruling must require human ruling")
	}
	ruledDoc := "## Open to the human\n- F1: high added last. Ruled (user, 2026-12-25): allow last.\n"
	if got := Unanswered(JudgedReview{Review: revHigh, Refute: "- F1: added c0101: fix last\n", Doc: ruledDoc, ReviewName: "final-review-001.md", RefuteName: "final-refute-001.md", TargetID: "", Checks: checks}); got != "" {
		t.Fatalf("final-review high added with human ruling should pass, got %q", got)
	}

	// Legacy deferred stays accepted for medium/low backlog issues.
	if got := Unresponded(JudgedReview{Review: revMed, Refute: "- F1: deferred c0099: legacy\n", Doc: "## Open to the human\nnone\n", ReviewName: "review-001.md", RefuteName: "refute-001.md", TargetID: "c0010", Checks: checks}); got != "" {
		t.Fatalf("legacy deferred medium backlog issue must stay accepted, got %q", got)
	}
}
