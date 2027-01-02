package publish

import (
	"errors"
	"strings"
	"testing"
)

func TestReviewFixesEscalationPublishGuards(t *testing.T) {
	t.Parallel()
	raftDoc := `---
id: R0010
type: chore
title: Raft ten
slug: raft-ten
issues: [c0010]
status: preparing-aaa-bbb-ccc
design: ready
created: 2026-12-20
---

# R0010: Raft ten
`
	otherDoc := `---
id: c0099
type: chore
title: Unrelated
slug: unrelated
raft:
status: active-aaa-bbb-ccc
design: ready
created: 2026-12-20
---

# c0099: Unrelated
`
	onOrigin := map[string]string{
		".trackers/z-nile/rafts/R0010/R0010.md":         "blob1",
		".trackers/z-nile/issues/active/c0099/c0099.md": "blob2",
	}
	contents := map[string]string{
		".trackers/z-nile/rafts/R0010/R0010.md":         raftDoc,
		".trackers/z-nile/issues/active/c0099/c0099.md": otherDoc,
	}
	read := func(p string) (string, bool, error) {
		v, ok := contents[p]
		return v, ok, nil
	}
	opts := GuardOptions{Escalation: true}
	roots := []string{".trackers/z-nile"}

	// 1. Raft escalation note missing f0627 handoff parts must be refused.
	badRaftNote := `Item: R0010
Reason: design-gap
From: preparing
Actor: bot
Session: sess-1
When: 2026-12-30T10:00:00Z

## Question
What should we do?

## What was tried
Checked draft.

## Open findings or error
Missing handoff parts.

## Options
- retry: try again (recommended)
- abort: stop
`
	blockedRaft := strings.Replace(raftDoc, "status: preparing-aaa-bbb-ccc", "status: blocked-aaa-bbb-ccc\nblocked: design-gap", 1)
	err := ValidateChanges([]Change{
		{Path: ".trackers/z-nile/rafts/R0010/R0010.md", Content: blockedRaft},
		{Path: ".trackers/z-nile/rafts/R0010/escalation.md", Content: badRaftNote},
	}, onOrigin, read, roots, ".trackers/next", opts)
	if err == nil {
		t.Fatal("expected publish guard to reject raft escalation.md missing f0627 handoff parts")
	}

	// 2. Unauthorized moved unrelated .md file must be refused even when its only change is status:.
	goodRaftNote := badRaftNote + "\n## Decided and why\nnone\n\n## Done and left\nnone\n\n## Key files\nnone\n\n## Tried and failed\nnone\n"
	movedOther := strings.Replace(otherDoc, "status: active-aaa-bbb-ccc", "status: prepared-aaa-bbb-ccc", 1)
	err = ValidateChanges([]Change{
		{Path: ".trackers/z-nile/rafts/R0010/R0010.md", Content: blockedRaft},
		{Path: ".trackers/z-nile/rafts/R0010/escalation.md", Content: goodRaftNote},
		{From: ".trackers/z-nile/issues/active/c0099/c0099.md", Path: ".trackers/z-nile/issues/c0099/c0099.md", Content: movedOther},
	}, onOrigin, read, roots, ".trackers/next", opts)
	if err == nil {
		t.Fatal("expected publish guard to reject moving unrelated issue c0099 in escalation commit")
	}

	// 3. Moving raft to done/ during block (not resolve) or with zero done members must be refused.
	err = ValidateChanges([]Change{
		{From: ".trackers/z-nile/rafts/R0010/R0010.md", Path: ".trackers/z-nile/rafts/done/R0010/R0010.md", Content: blockedRaft},
		{Path: ".trackers/z-nile/rafts/done/R0010/escalation.md", Content: goodRaftNote},
	}, onOrigin, read, roots, ".trackers/next", opts)
	if err == nil {
		t.Fatal("expected publish guard to reject moving raft to done/ during block")
	}
}

func TestReviewFixesEmptiedRaftMoveWithExistingProvenance(t *testing.T) {
	t.Parallel()
	raftDoc := `---
id: R0010
type: chore
title: Raft ten
slug: raft-ten
issues: [c0010]
status: blocked-aaa-bbb-ccc
blocked: scope-change
design: ready
created: 2026-12-20
---

# R0010: Raft ten
`
	memberDoc := `---
id: c0010
type: chore
title: Member ten
slug: member-ten
raft: R0010
status: blocked-aaa-bbb-ccc
blocked: scope-change
design: ready
created: 2026-12-20
---

# c0010: Member ten

## Problem
Original.
`
	origNote := `Item: R0010
Reason: scope-change
From: active
Layer: c0010
Actor: bot
Session: sess-1
When: 2026-12-30T10:00:00Z

## Question
Amend design?

## What was tried
Checked.

## Open findings or error
Gap.

## Options
- amend-design: take c0010 out (recommended)
- abort: stop

## Decided and why
none

## Done and left
none

## Key files
none

## Tried and failed
none
`
	resolvedNote := origNote + "\n## Resolution\nDecision: amend-design\nAnswer: take out\nBy: human\nWhen: 2026-12-30T11:00:00Z\n"
	origProv := "# Provenance: R0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-20T00:00:00Z | rafted | human:alice | R0010 |\n"
	nextProv := origProv + "| 2026-12-30T11:00:00Z | unblocked | human:alice | amend-design |\n"

	retiredRaft := strings.Replace(raftDoc, "issues: [c0010]\nstatus: blocked-aaa-bbb-ccc\nblocked: scope-change", "issues: []\nstatus: prepared-xxx-yyy-zzz\nretired: emptied", 1)
	unfoldedMember := strings.Replace(memberDoc, "raft: R0010\nstatus: blocked-aaa-bbb-ccc\nblocked: scope-change\ndesign: ready", "raft:\nstatus: new-xxx-yyy-zzz\ndesign: draft", 1)

	onOrigin := map[string]string{
		".trackers/z-nile/rafts/R0010/R0010.md":      "b1",
		".trackers/z-nile/rafts/R0010/escalation.md": "b2",
		".trackers/z-nile/rafts/R0010/provenance.md": "b3",
		".trackers/z-nile/issues/c0010/c0010.md":     "b4",
	}
	contents := map[string]string{
		".trackers/z-nile/rafts/R0010/R0010.md":      raftDoc,
		".trackers/z-nile/rafts/R0010/escalation.md": origNote,
		".trackers/z-nile/rafts/R0010/provenance.md": origProv,
		".trackers/z-nile/issues/c0010/c0010.md":     memberDoc,
	}
	read := func(p string) (string, bool, error) {
		v, ok := contents[p]
		return v, ok, nil
	}
	roots := []string{".trackers/z-nile"}
	opts := GuardOptions{
		Escalation: true,
		ValidateProvenance: func(p, id, old string, hasOld bool, next string, allowNew bool) error {
			if !strings.HasPrefix(next, old) {
				return errors.New("provenance must be append-only")
			}
			return nil
		},
	}

	changes := []Change{
		{From: ".trackers/z-nile/rafts/R0010/R0010.md", Path: ".trackers/z-nile/rafts/retired/R0010/R0010.md", Content: retiredRaft},
		{From: ".trackers/z-nile/rafts/R0010/escalation.md", Path: ".trackers/z-nile/rafts/retired/R0010/escalation.md", Content: resolvedNote},
		{From: ".trackers/z-nile/rafts/R0010/provenance.md", Path: ".trackers/z-nile/rafts/retired/R0010/provenance.md", Content: nextProv},
		{Path: ".trackers/z-nile/issues/c0010/c0010.md", Content: unfoldedMember},
		{Path: ".trackers/z-nile/issues/c0010/escalation.md", Content: resolvedNote},
	}
	if err := ValidateChanges(changes, onOrigin, read, roots, ".trackers/next", opts); err != nil {
		t.Fatalf("expected emptied raft move with appended provenance.md to pass, got: %v", err)
	}

	// Tampered moved provenance.md must still be refused.
	badChanges := append([]Change(nil), changes...)
	badChanges[2].Content = "# Provenance: R0010\nrewritten\n"
	if err := ValidateChanges(badChanges, onOrigin, read, roots, ".trackers/next", opts); err == nil {
		t.Fatal("expected tampered moved provenance.md to be rejected")
	}
}
