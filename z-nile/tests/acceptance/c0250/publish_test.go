package publish

import (
	"strings"
	"testing"
)

func c0250Doc(id, status, extraFront, problemExtra, bodyTail string) string {
	return "---\nid: " + id + "\ntype: chore\ntitle: demo\nslug: demo\nstatus: " + status + "\n" + extraFront + "---\n\n# " + id + "\n\n## Problem\nOriginal problem.\n" + problemExtra + "\n## Solution\nKeep it.\n" + bodyTail
}

func c0250ValidNote(item string) string {
	return "# Escalation: " + item + "\nItem: " + item + "\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: surfaced during design\nActor: human:Ada\nWhen: 2026-12-20 03:10\n\n## Question\nNeed choice.\n\n## What was tried\nChecked code.\n\n## Open findings or error\nMissing helper.\n\n## Options\n- retry: try again (recommended)\n\n## Resume\n./zn resolve " + item + " retry --answer \"<your answer>\"\n"
}

func TestC0250PublishEscalationAcceptsListedEdits(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	raftDoc := ".trackers/z-nile/rafts/R0100/R0100.md"
	memDoc := ".trackers/z-nile/issues/c0010/c0010.md"
	notePath := ".trackers/z-nile/rafts/R0100/escalation.md"
	reviewPath := ".trackers/z-nile/rafts/R0100/design-review-001.md"

	origRaft := c0250Doc("R0100", "blocked-a-b-c", "blocked: design-gap\nissues: [c0010]\ngrouped: [c0010@111111111111]\n", "", "")
	origMem := c0250Doc("c0010", "blocked-a-b-c", "blocked: design-gap\nraft: R0100\n", "", "")
	origNote := c0250ValidNote("R0100")
	origRev := "# Review 001\nGrouped: c0010@111111111111\nVerdict: approve\n"

	files := map[string]string{
		raftDoc:    origRaft,
		memDoc:     origMem,
		notePath:   origNote,
		reviewPath: origRev,
	}
	onOrigin := map[string]string{
		raftDoc:    "100644",
		memDoc:     "100644",
		notePath:   "100644",
		reviewPath: "100644",
	}
	read := func(p string) (string, bool, error) {
		s, ok := files[p]
		return s, ok, nil
	}

	nextRaft := c0250Doc("R0100", "prepared-d-e-f", "issues: [c0010]\ngrouped: [c0010@aaaaaaaaaaaa]\n", "", "")
	nextMem := c0250Doc("c0010", "prepared-d-e-f", "raft: R0100\n", "Decided with the user (2026-12-20), resolve approve: \"ok\"\n", "")
	nextNote := origNote + "\n## Resolution\nDecision: approve\nAnswer: ok\nBy: human:Ada\nWhen: 2026-12-20 04:00\n"
	nextRev := "# Review 001\nGrouped: c0010@aaaaaaaaaaaa\nVerdict: approve\n"

	opts := GuardOptions{Escalation: true}
	changes := []Change{
		{Path: raftDoc, Content: nextRaft},
		{Path: memDoc, Content: nextMem},
		{Path: notePath, Content: nextNote},
		{Path: reviewPath, Content: nextRev},
	}
	if err := ValidateChanges(changes, onOrigin, read, roots, CounterFile, opts); err != nil {
		t.Fatalf("ValidateChanges refused listed escalation edits: %v", err)
	}
}

func TestC0250PublishEscalationRefusesViolations(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	raftDoc := ".trackers/z-nile/rafts/R0100/R0100.md"
	memDoc := ".trackers/z-nile/issues/c0010/c0010.md"
	otherDoc := ".trackers/z-nile/issues/c0020/c0020.md"
	notePath := ".trackers/z-nile/rafts/R0100/escalation.md"
	archPath := ".trackers/z-nile/rafts/R0100/escalation-001.md"
	reviewPath := ".trackers/z-nile/rafts/R0100/design-review-001.md"

	origRaft := c0250Doc("R0100", "blocked-a-b-c", "blocked: design-gap\nissues: [c0010]\nrank: 5\n", "", "")
	origMem := c0250Doc("c0010", "blocked-a-b-c", "blocked: design-gap\nraft: R0100\n", "Decided with the user (2026-12-19), resolve approve: \"old\"\nScope decision (user, 2026-12-19): \"old\"\n", "tail line\n")
	origOther := c0250Doc("c0020", "new-a-b-c", "raft: \n", "", "")
	origNote := c0250ValidNote("R0100")
	origArch := origNote + "\n## Resolution\nDecision: retry\nAnswer: none\nBy: human:Ada\nWhen: 2026-12-19 01:00\n"
	origRev := "# Review 001\nGrouped: c0010@111111111111\nVerdict: approve\n"

	files := map[string]string{
		raftDoc:    origRaft,
		memDoc:     origMem,
		otherDoc:   origOther,
		notePath:   origNote,
		archPath:   origArch,
		reviewPath: origRev,
	}
	onOrigin := map[string]string{
		raftDoc:    "100644",
		memDoc:     "100644",
		otherDoc:   "100644",
		notePath:   "100644",
		archPath:   "100644",
		reviewPath: "100644",
	}
	read := func(p string) (string, bool, error) {
		s, ok := files[p]
		return s, ok, nil
	}
	opts := GuardOptions{Escalation: true}
	resolvedNote := origNote + "\n## Resolution\nDecision: retry\nAnswer: none\nBy: human:Ada\nWhen: 2026-12-20 04:00\n"

	cases := map[string][]Change{
		"edited scope line": {
			{Path: notePath, Content: resolvedNote},
			{Path: memDoc, Content: strings.Replace(origMem, `"old"`, `"new"`, 1)},
		},
		"removed decided line": {
			{Path: notePath, Content: resolvedNote},
			{Path: memDoc, Content: strings.Replace(origMem, "Decided with the user (2026-12-19), resolve approve: \"old\"\n", "", 1)},
		},
		"lost tail lines": {
			{Path: notePath, Content: resolvedNote},
			{Path: memDoc, Content: strings.TrimSuffix(origMem, "tail line\n")},
		},
		"decided line outside problem": {
			{Path: notePath, Content: resolvedNote},
			{Path: memDoc, Content: origMem + "Decided with the user (2026-12-20), resolve approve: \"bad\"\n"},
		},
		"arbitrary body line": {
			{Path: notePath, Content: resolvedNote},
			{Path: memDoc, Content: strings.Replace(origMem, "Original problem.\n", "Original problem.\nRandom edit.\n", 1)},
		},
		"non-member raft changed": {
			{Path: notePath, Content: resolvedNote},
			{Path: otherDoc, Content: strings.Replace(origOther, "raft: ", "raft: R0100", 1)},
		},
		"item rank changed": {
			{Path: notePath, Content: resolvedNote},
			{Path: raftDoc, Content: strings.Replace(origRaft, "rank: 5", "rank: 1", 1)},
		},
		"item title changed": {
			{Path: notePath, Content: resolvedNote},
			{Path: raftDoc, Content: strings.Replace(origRaft, "title: demo", "title: hacked", 1)},
		},
		"member issues changed": {
			{Path: notePath, Content: resolvedNote},
			{Path: memDoc, Content: strings.Replace(origMem, "raft: R0100\n", "raft: R0100\nissues: [c0020]\n", 1)},
		},
		"rewritten archive": {
			{Path: notePath, Content: resolvedNote},
			{Path: archPath, Content: origArch + "\nextra\n"},
		},
		"edited note body": {
			{Path: notePath, Content: strings.Replace(origNote, "Need choice.", "Changed.", 1)},
		},
		"second resolution": {
			{Path: notePath, Content: resolvedNote + "\n## Resolution\nDecision: abort\nAnswer: none\nBy: human:Ada\nWhen: 2026-12-20 05:00\n"},
		},
		"review changed outside grouped": {
			{Path: notePath, Content: resolvedNote},
			{Path: reviewPath, Content: strings.Replace(origRev, "approve", "reject", 1)},
		},
		"unparseable new note": {
			{Path: ".trackers/z-nile/issues/c0020/escalation.md", Content: "not a valid note\n"},
		},
	}

	for name, ch := range cases {
		if err := ValidateChanges(ch, onOrigin, read, roots, CounterFile, opts); err == nil {
			t.Errorf("case %q: expected refusal, got nil", name)
		}
	}
}
