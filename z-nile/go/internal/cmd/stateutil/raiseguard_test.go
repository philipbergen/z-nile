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
