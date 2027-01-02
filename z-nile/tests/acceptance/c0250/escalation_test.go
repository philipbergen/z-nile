package escalation

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/handoff"
)

func c0250SampleIssueNote() string {
	return strings.Join([]string{
		"Stage: design",
		"Avoidable: not-avoidable",
		"Avoidable reason: surfaced during design",
		"",
		"## Question",
		"Should we add dependency c0999 or keep the existing helper?",
		"",
		"## What was tried",
		"Attempted to reuse the local helper; it lacks cross-host support.",
		"",
		"## Open findings or error",
		"missing helper method CrossHostSync",
		"",
		"## Options",
		"- approve: accept dependency c0999 (recommended)",
		"- amend-design: redesign without c0999",
		"",
	}, "\n")
}

func c0250SampleRaftNote(parts [4]string) string {
	return c0250SampleIssueNote() + "\n" + handoff.Render(2, parts)
}

func TestC0250EscalationReasonsAndDecisions(t *testing.T) {
	t.Parallel()
	wantReasons := []string{"review-exhausted", "design-gap", "needs-decision", "red-gate", "quota", "tripwire"}
	if !slices.Equal(Reasons, wantReasons) {
		t.Fatalf("Reasons = %v, want %v", Reasons, wantReasons)
	}
	wantDecisions := []string{"amend-design", "approve", "split", "retry", "abort"}
	if !slices.Equal(Decisions, wantDecisions) {
		t.Fatalf("Decisions = %v, want %v", Decisions, wantDecisions)
	}
	for _, r := range wantReasons {
		if !IsReason(r) {
			t.Errorf("IsReason(%q) = false, want true", r)
		}
	}
	if IsReason("other") || IsReason("") {
		t.Error("IsReason accepted an unknown reason")
	}
	for _, d := range wantDecisions {
		if !IsDecision(d) {
			t.Errorf("IsDecision(%q) = false, want true", d)
		}
	}
	if IsDecision("ignore") || IsDecision("") {
		t.Error("IsDecision accepted an unknown decision")
	}
	if FileName != "escalation.md" {
		t.Errorf("FileName = %q, want escalation.md", FileName)
	}
	if Superseded != "(no reply: the item was blocked, and its resolution answers in the next message)" {
		t.Errorf("unexpected Superseded text: %q", Superseded)
	}
}

func TestC0250EscalationParseAndCheck(t *testing.T) {
	t.Parallel()
	goodIssue := c0250SampleIssueNote()
	note, err := Parse(goodIssue)
	if err != nil {
		t.Fatalf("Parse valid issue note: %v", err)
	}
	if err := Check(note, false); err != nil {
		t.Fatalf("Check valid issue note: %v", err)
	}

	// Raft note must satisfy f0627 handoff four parts and 60-line cap.
	if err := Check(note, true); err == nil {
		t.Fatal("Check accepted raft note missing f0627 handoff parts")
	}
	raftNoteText := c0250SampleRaftNote([4]string{"kept api", "layer 2 left", "internal/x.go", "retry timed out"})
	rnote, err := Parse(raftNoteText)
	if err != nil {
		t.Fatalf("Parse valid raft note: %v", err)
	}
	if err := Check(rnote, true); err != nil {
		t.Fatalf("Check valid raft note: %v", err)
	}

	// Over-60-line handoff section fails raft check.
	longTried := strings.Repeat("tried step\n", 62)
	longRaftText := c0250SampleRaftNote([4]string{"a", "b", "c", longTried})
	if ln, err := Parse(longRaftText); err == nil {
		if cerr := Check(ln, true); cerr == nil {
			t.Fatal("Check accepted raft note whose handoff parts exceed 60 lines")
		}
	}

	badCases := map[string]string{
		"missing question": strings.Replace(goodIssue, "## Question\nShould we add dependency c0999 or keep the existing helper?\n\n", "", 1),
		"missing tried":    strings.Replace(goodIssue, "## What was tried\nAttempted to reuse the local helper; it lacks cross-host support.\n\n", "", 1),
		"missing findings": strings.Replace(goodIssue, "## Open findings or error\nmissing helper method CrossHostSync\n\n", "", 1),
		"missing options":  strings.Replace(goodIssue, "## Options\n- approve: accept dependency c0999 (recommended)\n- amend-design: redesign without c0999\n", "", 1),
		"unknown decision": strings.Replace(goodIssue, "- amend-design:", "- defer:", 1),
		"zero recommended": strings.Replace(goodIssue, " (recommended)", "", 1),
		"two recommended":  strings.Replace(goodIssue, "without c0999", "without c0999 (recommended)", 1),
		"carriage return":  strings.ReplaceAll(goodIssue, "\n", "\r\n"),
		"already resolved": goodIssue + "\n## Resolution\nDecision: retry\nAnswer: none\nBy: human:Ada\nWhen: 2026-12-20 01:00\n",
	}
	for name, raw := range badCases {
		parsed, perr := Parse(raw)
		if perr != nil {
			continue
		}
		if cerr := Check(parsed, false); cerr == nil {
			t.Errorf("case %q: expected Parse or Check error, got nil", name)
		}
	}
}

func TestC0250EscalationStamp(t *testing.T) {
	t.Parallel()
	// Active raft stamp includes Layer, Session, Open, and exact Resume commands.
	raw := strings.Join([]string{
		"## Question",
		"F2 and F5 remain open after the last round.",
		"",
		"## What was tried",
		"Two revisions tried.",
		"",
		"## Open findings or error",
		"- F2: still disputed",
		"- F5: high unclosed",
		"",
		"## Options",
		"- retry: grant another round (recommended)",
		"- split: split F5 out",
		"",
	}, "\n")
	stamped, err := Stamp(raw, Header{
		Item:    "R0120",
		Reason:  "review-exhausted",
		From:    "active",
		Layer:   "c0230",
		Stage:   "implementation",
		Actor:   "agent:gemini-helium-high effort unknown",
		Session: "sess-1234",
		Open:    []string{"F2", "F5"},
		When:    "2026-12-20 03:10",
	})
	if err != nil {
		t.Fatalf("Stamp: %v", err)
	}
	for _, want := range []string{
		"# Escalation: R0120",
		"Item: R0120",
		"Reason: review-exhausted",
		"From: active",
		"Layer: c0230",
		"Actor: agent:gemini-helium-high effort unknown",
		"Session: sess-1234",
		"Open: F2, F5",
		"When: 2026-12-20 03:10",
		"## Resume",
		`./zn resolve R0120 retry --answer "<your answer>" --rule F2="<your ruling>" --rule F5="<your ruling>"`,
		`./zn resolve R0120 split --answer "<your answer>" --title "<the new issue's title>" --rule F2="<your ruling>" --rule F5="<your ruling>"`,
		"--said",
	} {
		if !strings.Contains(stamped, want) {
			t.Errorf("stamped note missing %q:\n%s", want, stamped)
		}
	}
	// Resume lists only the options' decisions, not abort/approve/amend-design.
	for _, unexpected := range []string{"resolve R0120 abort", "resolve R0120 approve", "resolve R0120 amend-design"} {
		if strings.Contains(stamped, unexpected) {
			t.Errorf("stamped note unexpectedly contains %q", unexpected)
		}
	}
	// Draft raft stamp has no Layer line.
	draftStamped, err := Stamp(c0250SampleIssueNote(), Header{
		Item:            "R0200",
		Reason:          "design-gap",
		From:            "preparing",
		Stage:           "design",
		Avoidable:       "not-avoidable",
		AvoidableReason: "surfaced during design",
		Actor:           "agent:gemini-helium-high effort unknown",
		When:            "2026-12-20 03:10",
	})
	if err != nil {
		t.Fatalf("Stamp draft raft: %v", err)
	}
	if strings.Contains(draftStamped, "\nLayer:") {
		t.Errorf("draft raft stamp must not include Layer:\n%s", draftStamped)
	}
	// Unknown reason is refused.
	if _, err := Stamp(c0250SampleIssueNote(), Header{Item: "c0010", Reason: "bogus", From: "preparing", Actor: "human:Ada", When: "2026-12-20 03:10"}); err == nil {
		t.Fatal("Stamp accepted unknown reason")
	}
}

func TestC0250EscalationPlan(t *testing.T) {
	t.Parallel()
	if _, err := PlanOf("active", false, "retry"); err == nil {
		t.Fatal("PlanOf(active, false, retry) must error")
	}
	p, err := PlanOf("preparing", true, "split")
	if err != nil || p.Refuse == "" {
		t.Fatalf("draft raft split: got (%+v, %v), want Refuse", p, err)
	}
	p, err = PlanOf("preparing", true, "approve")
	if err != nil || p.Status != "new" || p.WriteDecided {
		t.Fatalf("draft raft approve: got (%+v, %v), want new with no Decided line", p, err)
	}
	p, err = PlanOf("preparing", true, "amend-design")
	if err != nil || p.Status != "new" || p.SetDesignDraft {
		t.Fatalf("draft raft amend-design: got (%+v, %v), want new without design:draft", p, err)
	}
	p, err = PlanOf("preparing", false, "amend-design")
	if err != nil || p.Status != "new" || !p.SetDesignDraft {
		t.Fatalf("issue amend-design: got (%+v, %v), want new with design:draft", p, err)
	}
	p, err = PlanOf("preparing", false, "split")
	if err != nil || p.Status != "new" || !p.SetDesignDraft || !p.WriteScope {
		t.Fatalf("issue split: got (%+v, %v), want new + design:draft + WriteScope", p, err)
	}
	p, err = PlanOf("active", true, "retry")
	if err != nil || p.Status != "prepared" || p.Unfold || p.WriteDecided {
		t.Fatalf("active raft retry: got (%+v, %v), want prepared", p, err)
	}
	p, err = PlanOf("active", true, "approve")
	if err != nil || p.Status != "prepared" || !p.WriteDecided || !p.Regroup {
		t.Fatalf("active raft approve: got (%+v, %v), want prepared + WriteDecided + Regroup", p, err)
	}
	p, err = PlanOf("active", true, "amend-design")
	if err != nil || p.Status != "prepared" || !p.Unfold || !p.SetDesignDraft {
		t.Fatalf("active raft amend-design: got (%+v, %v), want prepared + Unfold + SetDesignDraft", p, err)
	}
}

func TestC0250EscalationResolutionAndRulings(t *testing.T) {
	t.Parallel()
	stamped, err := Stamp(c0250SampleIssueNote(), Header{
		Item:            "c0010",
		Reason:          "review-exhausted",
		From:            "preparing",
		Stage:           "design",
		Avoidable:       "not-avoidable",
		AvoidableReason: "surfaced during design",
		Actor:           "agent:gemini-helium-high effort unknown",
		Open:            []string{"F1", "F2"},
		When:            "2026-12-20 03:10",
	})
	if err != nil {
		t.Fatalf("Stamp: %v", err)
	}
	resText, err := AppendResolution(stamped, Resolution{
		Decision: "retry",
		Answer:   "Re-run after applying rulings",
		By:       "agent:gemini-helium-high effort unknown",
		Said:     "approve F1 and fix F2",
		Ruled:    map[string]string{"F1": "keep it", "F2": "fix the edge"},
		When:     "2026-12-20 04:00",
	})
	if err != nil {
		t.Fatalf("AppendResolution: %v", err)
	}
	for _, want := range []string{
		"## Resolution",
		"Decision: retry",
		"Answer: Re-run after applying rulings",
		"By: agent:gemini-helium-high effort unknown",
		`Said: "approve F1 and fix F2"`,
		`Ruled F1: "keep it"`,
		`Ruled F2: "fix the edge"`,
		"When: 2026-12-20 04:00",
	} {
		if !strings.Contains(resText, want) {
			t.Errorf("resolved note missing %q:\n%s", want, resText)
		}
	}
	// Double resolution refused.
	if _, err := AppendResolution(resText, Resolution{Decision: "abort", By: "human:Ada", When: "2026-12-20 05:00"}); err == nil {
		t.Fatal("AppendResolution accepted a second resolution")
	}
	parsed, err := Parse(resText)
	if err != nil {
		t.Fatalf("Parse resolved note: %v", err)
	}
	if Question(parsed) == "" {
		t.Error("Question returned empty")
	}
	if len([]rune(CardQuestion(Note{Question: strings.Repeat("a", 250)}))) != 200 {
		t.Error("CardQuestion did not cap at 200 runes")
	}
	if got := NextArchive([]string{"escalation.md", "escalation-001.md", "escalation-002.md"}); got != "escalation-003.md" {
		t.Errorf("NextArchive = %q, want escalation-003.md", got)
	}
	if got := DecidedLine("2026-12-20", "accept c0999", ""); got != `Decided with the user (2026-12-20), resolve approve: "accept c0999"` {
		t.Errorf("terminal DecidedLine = %q", got)
	}
	if got := DecidedLine("2026-12-20", "accept c0999", "go ahead"); got != `Decided with the user (2026-12-20), resolve approve: "go ahead" (the option: accept c0999)` {
		t.Errorf("agent DecidedLine = %q", got)
	}
	if got := ScopeLine("2026-12-20", "split out part B", "c0999"); got != `Scope decision (user, 2026-12-20): "split out part B" (split into c0999)` {
		t.Errorf("ScopeLine = %q", got)
	}
	if _, err := InsertIntoProblem("# No problem section\n", "Decided"); err == nil {
		t.Fatal("InsertIntoProblem accepted document without ## Problem")
	}

	doc := "# c0010\n\n## Problem\nOriginal.\n\n## Open to the human\n- F1: first issue.\n- F2: second issue.\n"
	applied, err := ApplyRulings(doc, parsed, "2026-12-20")
	if err != nil {
		t.Fatalf("ApplyRulings: %v", err)
	}
	if !strings.Contains(applied, "  Ruled (user, 2026-12-20): keep it") || !strings.Contains(applied, "  Ruled (user, 2026-12-20): fix the edge") {
		t.Errorf("ApplyRulings did not insert Ruled lines:\n%s", applied)
	}
	missingDoc := doc + "- F3: unruled.\n"
	if _, err := ApplyRulings(missingDoc, parsed, "2026-12-20"); err == nil {
		t.Fatal("ApplyRulings accepted bullet with no recorded ruling")
	}
	rev := "grouped: [c0010@111111111111, c0020@222222222222]\nGrouped: [c0010@111111111111]\n"
	updated := RerecordGrouped(rev, "c0010", "111111111111", "aaaaaaaaaaaa")
	if !strings.Contains(updated, "c0010@aaaaaaaaaaaa") || strings.Contains(updated, "c0010@111111111111") {
		t.Errorf("RerecordGrouped failed:\n%s", updated)
	}
}
