package escalation

import (
	"strings"
	"testing"
)

func TestEscalationHelpersEdgeCases(t *testing.T) {
	t.Parallel()
	if got := AnswerText(Resolution{Answer: "none"}); got != "" {
		t.Errorf("AnswerText(none) = %q, want empty", got)
	}
	if got := AnswerText(Resolution{Answer: "use option A"}); got != "use option A" {
		t.Errorf("AnswerText = %q, want use option A", got)
	}
	if got := NextArchive(nil); got != "escalation-001.md" {
		t.Errorf("NextArchive(nil) = %q, want escalation-001.md", got)
	}
	if got := RenderHandoff(2, [4]string{"d", "", "k", "t"}); !strings.Contains(got, "## Done and left\nnone\n") {
		t.Errorf("RenderHandoff missing none default:\n%s", got)
	}
	doc := "---\nid: c0010\n---\n\n# c0010\n\n## Problem\nLine 1.\n\n## Solution\nLine 2.\n"
	inserted, err := InsertIntoProblem(doc, `Decided with the user (2026-12-20), resolve approve: "yes"`)
	if err != nil {
		t.Fatalf("InsertIntoProblem: %v", err)
	}
	if !strings.Contains(inserted, "Line 1.\nDecided with the user") || !strings.Contains(inserted, "## Solution\nLine 2.") {
		t.Errorf("InsertIntoProblem misplaced line:\n%s", inserted)
	}
	// Duplicate header key and unknown header key refused.
	if _, err := Parse("Item: c0010\nItem: c0020\n\n## Question\nhi\n"); err == nil {
		t.Error("Parse accepted duplicate header key")
	}
	if _, err := Parse("Bogus: x\n\n## Question\nhi\n"); err == nil {
		t.Error("Parse accepted unknown header key")
	}
	if _, err := Parse("## Question\na\n\n## Question\nb\n"); err == nil {
		t.Error("Parse accepted duplicate section")
	}
	// RerecordGrouped leaves non-grouped lines untouched.
	txt := "body c0010@111111111111\ngrouped: [c0010@111111111111]\n"
	got := RerecordGrouped(txt, "c0010", "111111111111", "222222222222")
	if !strings.Contains(got, "body c0010@111111111111") || !strings.Contains(got, "grouped: [c0010@222222222222]") {
		t.Errorf("RerecordGrouped unexpected:\n%s", got)
	}
}
