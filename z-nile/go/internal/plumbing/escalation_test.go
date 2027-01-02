package plumbing

import (
	"strings"
	"testing"
)

func TestMergeEscalationDocReconcilesStatusDesignAndProblem(t *testing.T) {
	t.Parallel()
	staged := `---
id: c0010
type: chore
title: Demo
slug: demo
status: new-aaa-bbb-ccc
design: reviewed
---

# c0010: Demo

## Problem
Original problem statement.

## Design
In-progress draft design.
`
	fresh := `---
id: c0010
type: chore
title: Demo
slug: demo
status: new-ddd-eee-fff
design: draft
---

# c0010: Demo

## Problem
Original problem statement.
Decided with the user (2026-12-30), resolve approve: "keep option A"
`
	resolvedNote := `Item: c0010
Reason: design-gap
From: preparing
Actor: bot
Session: sess-1
When: 2026-12-30T10:00:00Z

## Question
Which option?

## What was tried
Checked both.

## Open findings or error
Gap.

## Options
- approve: keep option A (recommended)
- abort: stop

## Resolution
Decision: approve
Answer: keep option A
By: human
When: 2026-12-30T11:00:00Z
`
	got, err := mergeEscalationDoc(staged, fresh, resolvedNote)
	if err != nil {
		t.Fatalf("mergeEscalationDoc: %v", err)
	}
	if !strings.Contains(got, "status: new-ddd-eee-fff") {
		t.Errorf("expected fresh status in merged doc:\n%s", got)
	}
	if !strings.Contains(got, `Decided with the user (2026-12-30), resolve approve: "keep option A"`) {
		t.Errorf("expected Decided line carried into staged doc:\n%s", got)
	}
	if !strings.Contains(got, "In-progress draft design.") {
		t.Errorf("staged draft design must be preserved:\n%s", got)
	}

	// amend-design must reset design: draft on staged doc.
	amendNote := strings.Replace(resolvedNote, "Decision: approve", "Decision: amend-design", 1)
	gotAmend, err := mergeEscalationDoc(staged, fresh, amendNote)
	if err != nil {
		t.Fatalf("mergeEscalationDoc amend-design: %v", err)
	}
	if !strings.Contains(gotAmend, "design: draft") {
		t.Errorf("expected design: draft on amend-design:\n%s", gotAmend)
	}
}
