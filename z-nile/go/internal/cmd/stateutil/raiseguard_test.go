package stateutil

import (
	"strings"
	"testing"

	"znile/internal/publish"
)

// F3 (final-review-001): the raise-stop publish guard stop uses (GuardOptions with a RaiseSpec) accepts a raise only
// when the raft and every raised member move together, each as a raise, and leaves anything else to the default
// guard.
func TestRaiseGuardMovesTheWholeRaise(t *testing.T) {
	t.Parallel()
	if GuardOptions(nil).ValidateMovedDoc != nil {
		t.Fatal("a publish with no raise must not judge moved documents")
	}
	raise := &RaiseSpec{Raft: "R0001", Raised: map[string]string{"c0001": "risky"}}
	g := GuardOptions(raise)
	issueOld := "---\nid: c0001\nrisk: normal\ndesign: ready\nraft: R0001\nstatus: active\n---\n# c0001\n"
	raftOld := "---\nid: R0001\nissues: [c0001]\nstatus: active\n---\n# R0001\n"
	olds := map[string]string{
		".trackers/pickman/issues/active/c0001/c0001.md": issueOld,
		".trackers/pickman/rafts/active/R0001/R0001.md":  raftOld,
	}
	read := func(p string) (string, bool, error) { s, ok := olds[p]; return s, ok, nil }
	issue := publish.Change{
		From:    ".trackers/pickman/issues/active/c0001/c0001.md",
		Path:    ".trackers/pickman/issues/c0001/c0001.md",
		Content: "---\nid: c0001\nrisk: risky\ndesign: draft\nraft:\nstatus: prepared\n---\n# c0001\n",
	}
	raft := publish.Change{
		From:    ".trackers/pickman/rafts/active/R0001/R0001.md",
		Path:    ".trackers/pickman/rafts/R0001/R0001.md",
		Content: "---\nid: R0001\nissues: []\nstatus: prepared\n---\n# R0001\n",
	}
	if handled, err := g.ValidateMovedDoc(issue, issueOld, []publish.Change{issue, raft}, nil, read); !handled || err != nil {
		t.Fatalf("the whole raise: handled=%v err=%v", handled, err)
	}
	if handled, err := g.ValidateMovedDoc(issue, issueOld, []publish.Change{issue}, nil, read); !handled || err == nil || !strings.Contains(err.Error(), "move together") {
		t.Fatalf("a raise without its raft: handled=%v err=%v", handled, err)
	}
	lowered := issue
	lowered.Content = strings.Replace(issue.Content, "risk: risky", "risk: easy", 1)
	if handled, err := g.ValidateMovedDoc(lowered, issueOld, []publish.Change{lowered, raft}, nil, read); handled || err != nil {
		t.Fatalf("an edit that is not the raise is the default guard's: handled=%v err=%v", handled, err)
	}
}

func TestRaiseGuardStopFieldsAndDirection(t *testing.T) {
	t.Parallel()
	tip1 := "1111111111111111111111111111111111111111"
	tip2 := "2222222222222222222222222222222222222222"
	raise := &RaiseSpec{Raft: "R0001", Raised: map[string]string{"c0001": "risky"}}
	g := GuardOptions(raise)

	issueFrom := ".trackers/pickman/issues/active/c0001/c0001.md"
	issueTo := ".trackers/pickman/issues/c0001/c0001.md"
	raftFrom := ".trackers/pickman/rafts/active/R0001/R0001.md"
	raftTo := ".trackers/pickman/rafts/R0001/R0001.md"
	issueOld := "---\nid: c0001\nrisk: normal\ndesign: ready\nraft: R0001\nstatus: active\n---\n# c0001\n"
	raftOld := "---\nid: R0001\nissues: [c0001]\nstatus: active\n---\n# R0001\n"
	issue := publish.Change{
		From:    issueFrom,
		Path:    issueTo,
		Content: "---\nid: c0001\nrisk: risky\ndesign: draft\nraft:\nstatus: prepared\n---\n# c0001\n",
	}

	makeRead := func(rOld string) func(string) (string, bool, error) {
		olds := map[string]string{issueFrom: issueOld, raftFrom: rOld}
		return func(p string) (string, bool, error) { s, ok := olds[p]; return s, ok, nil }
	}

	// Valid first raise-stop (stops: 1 + 40-hex stopped_tip).
	raftStop1 := publish.Change{
		From:    raftFrom,
		Path:    raftTo,
		Content: "---\nid: R0001\nissues: []\nstatus: prepared\nstops: 1\nstopped_tip: " + tip1 + "\n---\n# R0001\n",
	}
	if handled, err := g.ValidateMovedDoc(raftStop1, raftOld, []publish.Change{issue, raftStop1}, nil, makeRead(raftOld)); !handled || err != nil {
		t.Fatalf("valid raise-stop 1: handled=%v err=%v", handled, err)
	}

	// Valid second raise-stop (stops: 2 + new 40-hex stopped_tip).
	raftOld2 := "---\nid: R0001\nissues: [c0001]\nstatus: active\nstops: 1\nstopped_tip: " + tip1 + "\n---\n# R0001\n"
	raftStop2 := publish.Change{
		From:    raftFrom,
		Path:    raftTo,
		Content: "---\nid: R0001\nissues: []\nstatus: prepared\nstops: 2\nstopped_tip: " + tip2 + "\n---\n# R0001\n",
	}
	if handled, err := g.ValidateMovedDoc(raftStop2, raftOld2, []publish.Change{issue, raftStop2}, nil, makeRead(raftOld2)); !handled || err != nil {
		t.Fatalf("valid raise-stop 2: handled=%v err=%v", handled, err)
	}

	// Refusals: skip (+2), unchanged tip, missing tip, non-hex tip, extra key.
	for _, tc := range []struct {
		name, oldDoc, content string
	}{
		{"skip increment", raftOld, "---\nid: R0001\nissues: []\nstatus: prepared\nstops: 2\nstopped_tip: " + tip1 + "\n---\n# R0001\n"},
		{"unchanged tip", raftOld2, "---\nid: R0001\nissues: []\nstatus: prepared\nstops: 2\nstopped_tip: " + tip1 + "\n---\n# R0001\n"},
		{"missing tip", raftOld, "---\nid: R0001\nissues: []\nstatus: prepared\nstops: 1\n---\n# R0001\n"},
		{"non-hex tip", raftOld, "---\nid: R0001\nissues: []\nstatus: prepared\nstops: 1\nstopped_tip: nothex\n---\n# R0001\n"},
		{"extra key", raftOld, "---\nid: R0001\nissues: []\nstatus: prepared\nstops: 1\nstopped_tip: " + tip1 + "\ntitle: hacked\n---\n# R0001\n"},
	} {
		bad := publish.Change{From: raftFrom, Path: raftTo, Content: tc.content}
		if handled, err := g.ValidateMovedDoc(bad, tc.oldDoc, []publish.Change{issue, bad}, nil, makeRead(tc.oldDoc)); handled || err != nil {
			t.Errorf("%s: expected handled=false, got handled=%v err=%v", tc.name, handled, err)
		}
	}

	// Refusal: backlog -> active direction.
	revRaft := publish.Change{From: raftTo, Path: raftFrom, Content: raftStop1.Content}
	revIssue := publish.Change{From: issueTo, Path: issueFrom, Content: issue.Content}
	revOlds := map[string]string{raftTo: raftOld, issueTo: issueOld}
	revRead := func(p string) (string, bool, error) { s, ok := revOlds[p]; return s, ok, nil }
	if handled, err := g.ValidateMovedDoc(revRaft, raftOld, []publish.Change{revIssue, revRaft}, nil, revRead); handled || err != nil {
		t.Errorf("backlog->active raise-stop: expected handled=false, got handled=%v err=%v", handled, err)
	}

	// Refusal: stops:/stopped_tip: on raised member issue.
	badIssue := publish.Change{
		From:    issueFrom,
		Path:    issueTo,
		Content: "---\nid: c0001\nrisk: risky\ndesign: draft\nraft:\nstatus: prepared\nstops: 1\nstopped_tip: " + tip1 + "\n---\n# c0001\n",
	}
	if handled, err := g.ValidateMovedDoc(badIssue, issueOld, []publish.Change{badIssue, raftStop1}, nil, makeRead(raftOld)); handled || err != nil {
		t.Errorf("member issue with stops: expected handled=false, got handled=%v err=%v", handled, err)
	}
}
