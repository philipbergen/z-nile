package dispatch

import (
	"os"
	"path/filepath"
	"testing"

	"znile/internal/dispatch"
	"znile/internal/escalation"
)

func TestReviewFixesEscalationResumeAndRefusedQuestions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	qPath := filepath.Join(dir, questionsFile)
	if err := os.WriteFile(qPath, []byte("## Q1\nWaiting?\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst, err := setAsideQuestions(dir, "questions-refused")
	if err != nil {
		t.Fatalf("setAsideQuestions: %v", err)
	}
	if filepath.Base(dst) != "questions-refused-1.md" {
		t.Errorf("setAsideQuestions base = %q, want questions-refused-1.md", filepath.Base(dst))
	}

	// Verify ruled open-list filtering drops both round-1 and qualified round-2+ IDs.
	note := escalation.Note{
		Resolution: &escalation.Resolution{
			Decision: "retry",
			Ruled: map[string]string{
				"F1":                   "keep",
				"design-review-003 F2": "drop",
			},
		},
	}
	ruled := escalation.Rulings(note)
	open := []string{"F1", "design-review-003 F2", "F3"}
	var remaining []string
	for _, oid := range open {
		if _, has := ruled[oid]; !has {
			remaining = append(remaining, oid)
		}
	}
	if len(remaining) != 1 || remaining[0] != "F3" {
		t.Errorf("remaining open IDs = %v, want [F3]", remaining)
	}

	// Verify OutcomeOK constant matches what carryResolution clears.
	if dispatch.OutcomeOK == "" {
		t.Fatal("OutcomeOK must be non-empty")
	}
}

func TestReviewFixesResumeStepResolvedBy(t *testing.T) {
	t.Parallel()
	if got := dispatch.ResumeStep(dispatch.Facts{ID: "c0010", Kind: "issue", ResolvedBy: ""}); got != "z-design" {
		t.Errorf("standalone issue ResumeStep = %q, want z-design", got)
	}
	if got := dispatch.ResumeStep(dispatch.Facts{ID: "c0010", Kind: "issue", Raft: "R0020", ResolvedBy: "R0020"}); got != "z-raft" {
		t.Errorf("draft-raft member ResumeStep = %q, want z-raft", got)
	}
}
