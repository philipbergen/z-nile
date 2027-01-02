package escalation

import (
	"strings"
	"testing"

	"znile/internal/escalation"
	"znile/internal/publish"
)

func TestReviewFixesResolveEditsUnfoldAndSplit(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		".trackers/next": "issue 50 alpha-bravo-charlie\nraft 20 delta-echo-foxtrot\n",
		".trackers/z-nile/rafts/R0010/R0010.md": `---
id: R0010
type: chore
title: Raft ten
slug: raft-ten
issues: [c0010, c0011]
status: blocked-aaa-bbb-ccc
blocked: scope-change
design: ready
created: 2026-12-20
---

# R0010: Raft ten
`,
		".trackers/z-nile/rafts/R0010/escalation.md": `Item: R0010
Reason: scope-change
From: active
Layer: c0010
Actor: bot
Session: sess-1
When: 2026-12-30T10:00:00Z

## Question
Should we split out the second part?

## What was tried
Checked scope.

## Open findings or error
Scope grew.

## Options
- split: split out second part (recommended)
- abort: drop

## Decided and why
none

## Done and left
none

## Key files
none

## Tried and failed
none

## Resume
./zn resolve R0010 split --answer "<your answer>" --title "<the new issue's title>"
`,
		".trackers/z-nile/issues/c0010/c0010.md": `---
id: c0010
type: chore
title: Existing slug
slug: follow-up-work
raft: R0010
status: blocked-aaa-bbb-ccc
blocked: scope-change
design: ready
created: 2026-12-20
---

# c0010: Existing slug

## Problem
Original problem.
`,
		".trackers/z-nile/issues/c0010/escalation.md": "Item: c0010\nReason: design-gap\nFrom: preparing\nActor: bot\nSession: s0\nWhen: 2026-12-29T10:00:00Z\n\n## Question\nOld?\n\n## What was tried\nOld.\n\n## Open findings or error\nOld.\n\n## Options\n- retry: go (recommended)\n- abort: stop\n\n## Resolution\nDecision: retry\nAnswer: ok\nBy: human\nWhen: 2026-12-29T11:00:00Z\n",
		".trackers/z-nile/issues/c0011/c0011.md": `---
id: c0011
type: chore
title: Sibling
slug: sibling
raft: R0010
status: blocked-aaa-bbb-ccc
blocked: scope-change
design: ready
created: 2026-12-20
---

# c0011: Sibling
`,
	}
	var paths []string
	for p := range files {
		paths = append(paths, p)
	}
	snap := publish.Snapshot{
		Paths: paths,
		Read: func(p string) (string, bool, error) {
			v, ok := files[p]
			return v, ok, nil
		},
	}

	resolvedTxt, err := escalation.AppendResolution(files[".trackers/z-nile/rafts/R0010/escalation.md"], escalation.Resolution{
		Decision: "split",
		Answer:   "split it",
		By:       "human",
		When:     "2026-12-30T11:00:00Z",
	})
	if err != nil {
		t.Fatalf("AppendResolution: %v", err)
	}
	parsedNote, err := escalation.Parse(resolvedTxt)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	plan, err := escalation.PlanOf("active", true, "split")
	if err != nil {
		t.Fatalf("PlanOf: %v", err)
	}

	// Newline in --title must be refused.
	if _, err := ResolveEdits(snap, ResolveArgs{
		ID:          "R0010",
		Decision:    "split",
		Plan:        plan,
		Note:        parsedNote,
		StatusStamp: "prepared-xxx-yyy-zzz",
		NewStamp:    "new-xxx-yyy-zzz",
		ResolvedTxt: resolvedTxt,
		SplitTitle:  "Line one\nLine two",
		Today:       "2026-12-30",
		NowUTC:      "2026-12-30T11:00:00Z",
		Actor:       "human:alice",
	}); err == nil {
		t.Fatal("expected error for multi-line SplitTitle")
	}

	ed, err := ResolveEdits(snap, ResolveArgs{
		ID:          "R0010",
		Decision:    "split",
		Plan:        plan,
		Note:        parsedNote,
		StatusStamp: "prepared-xxx-yyy-zzz",
		NewStamp:    "new-xxx-yyy-zzz",
		ResolvedTxt: resolvedTxt,
		SplitTitle:  "Follow up work",
		Today:       "2026-12-30",
		NowUTC:      "2026-12-30T11:00:00Z",
		Actor:       "human:alice",
	})
	if err != nil {
		t.Fatalf("ResolveEdits: %v", err)
	}

	byPath := make(map[string]publish.Change, len(ed.Changes))
	for _, c := range ed.Changes {
		byPath[c.Path] = c
	}

	// 1. Unfolded member keeps empty raft: line (not deleted).
	c10, ok := byPath[".trackers/z-nile/issues/c0010/c0010.md"]
	if !ok {
		t.Fatal("missing c0010.md change")
	}
	if !strings.Contains(c10.Content, "\nraft:") {
		t.Errorf("unfolded c0010.md must retain empty raft: line, got:\n%s", c10.Content)
	}

	// 2. Pre-existing member escalation.md was archived to escalation-001.md.
	if _, ok := byPath[".trackers/z-nile/issues/c0010/escalation-001.md"]; !ok {
		t.Errorf("expected pre-existing c0010/escalation.md to be archived to escalation-001.md")
	}

	// 3. Split stub deduplicates slug ("follow-up-work-2"), includes standard keys, and sources ac.sh.
	newDoc, ok := byPath[".trackers/z-nile/issues/"+ed.NewID+"/"+ed.NewID+".md"]
	if !ok {
		t.Fatalf("missing split stub %s.md", ed.NewID)
	}
	for _, want := range []string{"slug: follow-up-work-2", "\nraft:\n", "\ndepends_on: []\n", "\nemergent: false\n", "\nidea: unchallenged\n"} {
		if !strings.Contains(newDoc.Content, want) {
			t.Errorf("split stub missing %q:\n%s", want, newDoc.Content)
		}
	}
	newCheck, ok := byPath[".trackers/z-nile/issues/"+ed.NewID+"/check.sh"]
	if !ok {
		t.Fatalf("missing split stub check.sh")
	}
	if !strings.Contains(newCheck.Content, "z-nile/lib/ac.sh") {
		t.Errorf("split stub check.sh must source z-nile/lib/ac.sh, got:\n%s", newCheck.Content)
	}
}
