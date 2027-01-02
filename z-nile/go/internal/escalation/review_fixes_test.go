package escalation

import (
	"strings"
	"testing"
)

func TestReviewFixesMultiLineAnswerAndSingleLineInserts(t *testing.T) {
	t.Parallel()
	raw := `Item: c0010
Reason: spec-conflict
From: preparing
Actor: bot
Session: sess-1
When: 2026-12-30T10:00:00Z

## Question
How should we resolve the conflict between two specs?

## What was tried
Checked both specs.

## Open findings or error
Spec A vs Spec B.

## Options
- retry: keep current design (recommended)
- abort: drop it

## Resume
./zn resolve c0010 retry --answer "<your answer>"
`
	multi := "Line one.\nLine two: with colon.\nLine three."
	resolved, err := AppendResolution(raw, Resolution{
		Decision: "retry",
		Answer:   multi,
		By:       "human",
		When:     "2026-12-30T11:00:00Z",
	})
	if err != nil {
		t.Fatalf("AppendResolution: %v", err)
	}
	parsed, err := Parse(resolved)
	if err != nil {
		t.Fatalf("Parse multi-line resolved note: %v", err)
	}
	if parsed.Resolution == nil || parsed.Resolution.Answer != multi {
		t.Fatalf("round-trip Answer = %q, want %q", parsed.Resolution.Answer, multi)
	}

	dec := DecidedLine("2026-12-30", "line one\nline two", "user said\nyes")
	if strings.ContainsAny(dec, "\r\n") {
		t.Errorf("DecidedLine must be single-line, got %q", dec)
	}
	sc := ScopeLine("2026-12-30", "split\nthis part", "c0099")
	if strings.ContainsAny(sc, "\r\n") {
		t.Errorf("ScopeLine must be single-line, got %q", sc)
	}
}

func TestReviewFixesQualifiedRound2OpenIDs(t *testing.T) {
	t.Parallel()
	draft := `## Question
How should we rule on the open review findings?

## What was tried
Two review rounds.

## Open findings or error
Review cap reached.

## Options
- retry: apply rulings (recommended)
- abort: stop
`
	stamped, err := Stamp(draft, Header{
		Item:            "c0010",
		Reason:          "review-exhausted",
		From:            "preparing",
		Stage:           "design",
		Avoidable:       "not-avoidable",
		AvoidableReason: "review cap reached",
		Actor:           "bot",
		Session:         "sess-1",
		Open:            []string{"F1", "design-review-003 F2"},
		When:            "2026-12-30T10:00:00Z",
	})
	if err != nil {
		t.Fatalf("Stamp: %v", err)
	}
	if !strings.Contains(stamped, `--rule F1="<your ruling>"`) {
		t.Errorf("expected single-token rule in Resume, got:\n%s", stamped)
	}
	if !strings.Contains(stamped, `--rule "design-review-003 F2=<your ruling>"`) {
		t.Errorf("expected shell-quoted qualified rule in Resume, got:\n%s", stamped)
	}

	note := Note{
		Resolution: &Resolution{
			Decision: "retry",
			Ruled: map[string]string{
				"F2":                   "round-1 ruling",
				"design-review-003 F2": "round-3 ruling",
			},
		},
	}
	doc := `## Open to the human
- F1: already ruled inline. Ruled (user, 2026-12-29): keep
- F2: round 1 finding.
- design-review-003 F2: round 3 finding.
`
	updated, err := ApplyRulings(doc, note, "2026-12-30")
	if err != nil {
		t.Fatalf("ApplyRulings: %v", err)
	}
	if strings.Count(updated, "Ruled (user, 2026-12-29): keep") != 1 {
		t.Errorf("inline ruled bullet should not be duplicated:\n%s", updated)
	}
	if !strings.Contains(updated, "- F2: round 1 finding.\n  Ruled (user, 2026-12-30): round-1 ruling\n") {
		t.Errorf("missing round-1 F2 ruling:\n%s", updated)
	}
	if !strings.Contains(updated, "- design-review-003 F2: round 3 finding.\n  Ruled (user, 2026-12-30): round-3 ruling\n") {
		t.Errorf("round-3 finding should use qualified ruling, got:\n%s", updated)
	}

	// Missing qualified ruling must name full target ID, not bare F2.
	missingNote := Note{
		Resolution: &Resolution{
			Decision: "retry",
			Ruled:    map[string]string{"F2": "round-1 only"},
		},
	}
	if _, err := ApplyRulings(doc, missingNote, "2026-12-30"); err == nil || !strings.Contains(err.Error(), "design-review-003 F2") {
		t.Errorf("expected error naming design-review-003 F2, got %v", err)
	}
}
