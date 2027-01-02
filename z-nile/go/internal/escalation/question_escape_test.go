package escalation

import (
	"slices"
	"strings"
	"testing"
)

func testQuestionDraft(extra string) string {
	return extra + "## Question\nWhich path?\n\n## What was tried\nChecked code.\n\n## Open findings or error\nAmbiguous.\n\n## Options\n- retry: retry (recommended)\n- amend-design: revise\n"
}

func TestQuestionEscapeSchemaAndHelpers(t *testing.T) {
	t.Parallel()

	if !slices.Equal(Stages, []string{"design", "implementation", "verification", "merge"}) {
		t.Fatalf("Stages = %v", Stages)
	}
	if !slices.Equal(Avoidables, []string{"avoidable", "not-avoidable"}) {
		t.Fatalf("Avoidables = %v", Avoidables)
	}
	if IsStage("idea") || !IsStage("design") || !IsAvoidable("not-avoidable") || IsAvoidable("maybe") {
		t.Fatal("IsStage/IsAvoidable closed-list check failed")
	}

	// Parse tracks CheckCostSet for both yes and no, and keeps omitted false.
	nYes, err := Parse(testQuestionDraft("Stage: design\nAvoidable: not-avoidable\nAvoidable reason: api\nCheck cost: yes\n"))
	if err != nil || !nYes.CheckCost || !nYes.CheckCostSet {
		t.Fatalf("Check cost: yes => (%+v, %v)", nYes, err)
	}
	nNo, err := Parse(testQuestionDraft("Stage: design\nAvoidable: not-avoidable\nAvoidable reason: api\nCheck cost: no\n"))
	if err != nil || nNo.CheckCost || !nNo.CheckCostSet {
		t.Fatalf("Check cost: no => (%+v, %v)", nNo, err)
	}
	nOmit, err := Parse(testQuestionDraft("Stage: implementation\n"))
	if err != nil || nOmit.CheckCost || nOmit.CheckCostSet {
		t.Fatalf("omitted Check cost => (%+v, %v)", nOmit, err)
	}

	// Pre-c0321 note without Stage parses cleanly but fails Check.
	legacy, err := Parse(testQuestionDraft(""))
	if err != nil {
		t.Fatalf("Parse pre-c0321 note: %v", err)
	}
	if err := Check(legacy, false); err == nil {
		t.Fatal("Check accepted note missing Stage:")
	}

	// Stamp strips pre-existing headers so no duplicates appear.
	stamped, err := Stamp(testQuestionDraft("Stage: design\nAvoidable: avoidable\nAvoidable reason: old\nCheck cost: yes\n"), Header{
		Item:            "c0010",
		Reason:          "design-gap",
		From:            "preparing",
		Stage:           "design",
		Avoidable:       "avoidable",
		AvoidableReason: "old",
		CheckCost:       true,
		Actor:           "human:Ada",
		When:            "2026-12-27 12:00",
	})
	if err != nil {
		t.Fatalf("Stamp: %v", err)
	}
	if strings.Count(stamped, "Stage: ") != 1 || strings.Count(stamped, "Check cost: ") != 1 {
		t.Fatalf("Stamp duplicated headers:\n%s", stamped)
	}

	// IsQuestionEscape classification.
	if !IsQuestionEscape(Note{Stage: "implementation"}) || !IsQuestionEscape(Note{Stage: "verification"}) || !IsQuestionEscape(Note{Stage: "merge"}) {
		t.Error("non-design stages must always be question escapes")
	}
	if !IsQuestionEscape(Note{Stage: "design", Avoidable: "avoidable"}) {
		t.Error("avoidable design question must be an escape")
	}
	if IsQuestionEscape(Note{Stage: "design", Avoidable: "not-avoidable"}) {
		t.Error("not-avoidable design question without CheckCost must not be an escape")
	}
	if !IsQuestionEscape(Note{Stage: "design", Avoidable: "not-avoidable", CheckCost: true}) {
		t.Error("check-cost design question must be an escape")
	}

	// IsNoteFile and QuestionNumber.
	if !IsNoteFile("escalation.md") || !IsNoteFile("escalation-001.md") || IsNoteFile("escalation-000.md") || IsNoteFile("other.md") {
		t.Error("IsNoteFile mismatch")
	}
	names := []string{"escalation-001.md", "escalation-003.md", "escalation.md"}
	if QuestionNumber("escalation-001.md", names) != 1 || QuestionNumber("escalation.md", names) != 4 || QuestionNumber("escalation-000.md", names) != 0 {
		t.Error("QuestionNumber mismatch")
	}
}
