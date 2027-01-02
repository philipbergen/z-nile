package escalation_test

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/escalation"
)

func c0321DraftNote(extraHeaders string) string {
	return extraHeaders + strings.Join([]string{
		"## Question",
		"Should we add a helper or reuse the existing one?",
		"",
		"## What was tried",
		"Checked existing helpers in the repo.",
		"",
		"## Open findings or error",
		"Ambiguity between two approaches.",
		"",
		"## Options",
		"- retry: retry with the current helper (recommended)",
		"- amend-design: revise the design",
		"",
	}, "\n")
}

// TestC0321AC1_EscalationStageAndAvoidableSchema pins AC1.
func TestC0321AC1_EscalationStageAndAvoidableSchema(t *testing.T) {
	t.Parallel()

	wantStages := []string{"design", "implementation", "verification", "merge"}
	if !slices.Equal(escalation.Stages, wantStages) {
		t.Fatalf("Stages = %v, want %v", escalation.Stages, wantStages)
	}
	for _, st := range wantStages {
		if !escalation.IsStage(st) {
			t.Errorf("IsStage(%q) = false, want true", st)
		}
	}
	for _, bad := range []string{"", "idea", "other", "DESIGN"} {
		if escalation.IsStage(bad) {
			t.Errorf("IsStage(%q) = true, want false", bad)
		}
	}

	wantAvoid := []string{"avoidable", "not-avoidable"}
	if !slices.Equal(escalation.Avoidables, wantAvoid) {
		t.Fatalf("Avoidables = %v, want %v", escalation.Avoidables, wantAvoid)
	}
	if !escalation.IsAvoidable("avoidable") || !escalation.IsAvoidable("not-avoidable") || escalation.IsAvoidable("maybe") || escalation.IsAvoidable("") {
		t.Fatal("IsAvoidable did not enforce closed list [avoidable, not-avoidable]")
	}

	// Parse accepts a pre-c0321 note without Stage:, while Check requires Stage:.
	legacy, err := escalation.Parse(c0321DraftNote(""))
	if err != nil {
		t.Fatalf("Parse rejected pre-c0321 note missing Stage: %v", err)
	}
	if err := escalation.Check(legacy, false); err == nil {
		t.Fatal("Check accepted note missing Stage:")
	}

	// Parse rejects Stage: idea and unknown Avoidable / Check cost values.
	for name, hdr := range map[string]string{
		"idea stage":     "Stage: idea\n",
		"unknown stage":  "Stage: planning\n",
		"bad avoidable":  "Stage: design\nAvoidable: maybe\nAvoidable reason: r\n",
		"bad check cost": "Stage: design\nAvoidable: not-avoidable\nAvoidable reason: r\nCheck cost: sometimes\n",
		"dup stage":      "Stage: design\nStage: merge\n",
	} {
		if _, err := escalation.Parse(c0321DraftNote(hdr)); err == nil {
			t.Errorf("Parse accepted invalid case %q", name)
		}
	}

	// Check-only invalid cases must parse cleanly and be rejected by Check (never silently skipped).
	for name, hdr := range map[string]string{
		"design missing avoidable":       "Stage: design\nAvoidable reason: only design could know\n",
		"design missing reason":          "Stage: design\nAvoidable: not-avoidable\n",
		"implementation with avoidable":  "Stage: implementation\nAvoidable: avoidable\n",
		"verification with avoid reason": "Stage: verification\nAvoidable reason: not allowed\n",
		"merge with avoidable":           "Stage: merge\nAvoidable: not-avoidable\n",
	} {
		n, perr := escalation.Parse(c0321DraftNote(hdr))
		if perr != nil {
			t.Errorf("case %q: expected Check error (Parse should accept syntax), got Parse error: %v", name, perr)
			continue
		}
		if cerr := escalation.Check(n, false); cerr == nil {
			t.Errorf("Check accepted invalid case %q", name)
		}
	}

	// Valid non-design stages pass Stamp, Parse, and Check without Avoidable fields.
	for _, st := range []string{"implementation", "verification", "merge"} {
		stamped, err := escalation.Stamp(c0321DraftNote(""), escalation.Header{
			Item:   "c0010",
			Reason: "red-gate",
			From:   "preparing",
			Actor:  "human:Ada",
			When:   "2026-12-27 12:00",
			Stage:  st,
		})
		if err != nil {
			t.Fatalf("Stamp valid %s note: %v", st, err)
		}
		if strings.Contains(stamped, "Avoidable:") || strings.Contains(stamped, "Avoidable reason:") {
			t.Errorf("non-design %s stamp should omit Avoidable headers:\n%s", st, stamped)
		}
		n, perr := escalation.Parse(stamped)
		if perr != nil {
			t.Fatalf("Parse valid %s note: %v", st, perr)
		}
		if cerr := escalation.Check(n, false); cerr != nil {
			t.Fatalf("Check valid %s note: %v", st, cerr)
		}
	}

	// Check cost: no parses cleanly and leaves CheckCost false.
	ccNo, err := escalation.Parse(c0321DraftNote("Stage: design\nAvoidable: not-avoidable\nAvoidable reason: api\nCheck cost: no\n"))
	if err != nil || ccNo.CheckCost {
		t.Fatalf("Parse Check cost: no = (%+v, %v), want CheckCost=false", ccNo, err)
	}
	if err := escalation.Check(ccNo, false); err != nil {
		t.Fatalf("Check valid Check cost: no note: %v", err)
	}

	// Stamp replaces pre-existing draft headers instead of emitting duplicates.
	draftWithHeaders := c0321DraftNote("Stage: design\nAvoidable: not-avoidable\nAvoidable reason: draft reason\nCheck cost: yes\n")
	restamped, err := escalation.Stamp(draftWithHeaders, escalation.Header{
		Item:            "c0010",
		Reason:          "design-gap",
		From:            "preparing",
		Actor:           "human:Ada",
		When:            "2026-12-27 12:00",
		Stage:           "design",
		Avoidable:       "not-avoidable",
		AvoidableReason: "draft reason",
		CheckCost:       true,
	})
	if err != nil {
		t.Fatalf("Stamp draft carrying headers: %v", err)
	}
	if strings.Count(restamped, "Stage: ") != 1 || strings.Count(restamped, "Avoidable: ") != 1 || strings.Count(restamped, "Avoidable reason: ") != 1 || strings.Count(restamped, "Check cost: ") != 1 {
		t.Fatalf("Stamp duplicated pre-existing draft headers:\n%s", restamped)
	}
	parsed, err := escalation.Parse(restamped)
	if err != nil {
		t.Fatalf("Parse restamped design note: %v", err)
	}
	if err := escalation.Check(parsed, false); err != nil {
		t.Fatalf("Check restamped design note: %v", err)
	}

	// Stamp refuses Stage: idea.
	if _, err := escalation.Stamp(c0321DraftNote(""), escalation.Header{
		Item:   "c0010",
		Reason: "needs-decision",
		From:   "preparing",
		Actor:  "human:Ada",
		When:   "2026-12-27 12:00",
		Stage:  "idea",
	}); err == nil {
		t.Fatal("Stamp accepted Stage: idea")
	}
}

// TestC0321AC3_QuestionEscapeAndNumbering pins AC3.
func TestC0321AC3_QuestionEscapeAndNumbering(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		note escalation.Note
		want bool
	}{
		{"implementation always escape", escalation.Note{Stage: "implementation"}, true},
		{"verification always escape", escalation.Note{Stage: "verification"}, true},
		{"merge always escape", escalation.Note{Stage: "merge"}, true},
		{"design avoidable is escape", escalation.Note{Stage: "design", Avoidable: "avoidable", AvoidableReason: "idea missed it"}, true},
		{"design not-avoidable not escape", escalation.Note{Stage: "design", Avoidable: "not-avoidable", AvoidableReason: "new API fact"}, false},
		{"design not-avoidable check-cost is escape", escalation.Note{Stage: "design", Avoidable: "not-avoidable", AvoidableReason: "cost", CheckCost: true}, true},
		{"legacy empty stage not escape", escalation.Note{}, false},
		{"legacy empty stage with check-cost is escape", escalation.Note{CheckCost: true}, true},
	}
	for _, tc := range cases {
		if got := escalation.IsQuestionEscape(tc.note); got != tc.want {
			t.Errorf("%s: IsQuestionEscape = %v, want %v", tc.name, got, tc.want)
		}
	}

	// IsNoteFile strictly matches escalation.md and escalation-NNN.md (NNN >= 1).
	for _, okName := range []string{"escalation.md", "escalation-001.md", "escalation-012.md"} {
		if !escalation.IsNoteFile(okName) {
			t.Errorf("IsNoteFile(%q) = false, want true", okName)
		}
	}
	for _, badName := range []string{"escalation-000.md", "escalation-1.md", "escalation-draft.md", "escalation-notes.md", "other.md"} {
		if escalation.IsNoteFile(badName) {
			t.Errorf("IsNoteFile(%q) = true, want false", badName)
		}
	}

	names := []string{"escalation-001.md", "escalation-002.md", "escalation.md"}
	if got := escalation.QuestionNumber("escalation-001.md", names); got != 1 {
		t.Errorf("QuestionNumber(001) = %d, want 1", got)
	}
	if got := escalation.QuestionNumber("escalation-002.md", names); got != 2 {
		t.Errorf("QuestionNumber(002) = %d, want 2", got)
	}
	if got := escalation.QuestionNumber("escalation.md", names); got != 3 {
		t.Errorf("QuestionNumber(current with 2 archives) = %d, want 3", got)
	}
	if got := escalation.QuestionNumber("escalation.md", []string{"escalation.md"}); got != 1 {
		t.Errorf("QuestionNumber(current with no archives) = %d, want 1", got)
	}
	if got := escalation.QuestionNumber("escalation-000.md", names); got != 0 {
		t.Errorf("QuestionNumber(000) = %d, want 0", got)
	}
	if got := escalation.QuestionNumber("escalation-draft.md", names); got != 0 {
		t.Errorf("QuestionNumber(draft) = %d, want 0", got)
	}
}
