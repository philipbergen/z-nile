package deliveryutil

import (
	"strings"
	"testing"

	"znile/internal/cmd/stateutil"
)

func TestWorkProfileReadyChecks(t *testing.T) {
	t.Parallel()
	// F6: malformed approval.md must still be refused even when UnapprovedGuesses=true.
	doc := "---\nid: c0010\ntype: chore\ntitle: T\nslug: t\nraft: R0010\ndepends_on: []\ntributary: stewardship\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-12-01\nidea: challenged\nstatus: prepared-a-b-c\n---\n\n# c0010: T\n\n## Problem\nP.\n\n## Solution\nS.\n"
	checkSh := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	why, blocked := ReadyCheckReason(ReadyRaft{
		ID:                "R0010",
		Where:             "backlog",
		Status:            "prepared",
		Design:            "ready",
		Listed:            []string{"c0010"},
		Loaded:            true,
		Files:             map[string]string{"check.sh": checkSh},
		UnapprovedGuesses: true,
		Members: []ReadyMember{{
			ID:           "c0010",
			Design:       "ready",
			Doc:          doc,
			Files:        map[string]string{"check.sh": checkSh},
			Approval:     "not valid approval table\n",
			HasApproval:  true,
			ApprovalFile: ".trackers/z-nile/issues/c0010/approval.md",
		}},
	})
	if !blocked || !strings.Contains(why, "approval.md does not parse") {
		t.Fatalf("malformed approval.md with UnapprovedGuesses=true: blocked=%v why=%q", blocked, why)
	}

	// F7: ReadyCheckRecordWithWaiver waives ReviewCovers only, still enforces ParseGrouped and Regrouped.
	m1 := ReadyMember{ID: "c0010", Files: map[string]string{"c0010.md": doc, "check.sh": checkSh}}
	m2 := ReadyMember{ID: "c0011", Files: map[string]string{"c0011.md": doc, "check.sh": checkSh}}
	h1 := stateutil.RecordHash("c0010", m1.Files)
	h2 := stateutil.RecordHash("c0011", m2.Files)
	grouped := "[c0010@" + h1 + ", c0011@" + h2 + "]"
	if got := ReadyCheckRecordWithWaiver("R0010", grouped, []ReadyMember{m1, m2}, nil, false); got == "" {
		t.Fatal("expected coherence review refusal when skipCoherenceReview=false")
	}
	if got := ReadyCheckRecordWithWaiver("R0010", grouped, []ReadyMember{m1, m2}, nil, true); got != "" {
		t.Fatalf("expected coherence review waived when skipCoherenceReview=true, got %q", got)
	}
	if got := ReadyCheckRecordWithWaiver("R0010", "not-valid-grouped", []ReadyMember{m1, m2}, nil, true); got == "" {
		t.Fatal("expected malformed grouped: to stay refused even when skipCoherenceReview=true")
	}
	staleGrouped := "[c0010@deadbeefdead, c0011@" + h2 + "]"
	if got := ReadyCheckRecordWithWaiver("R0010", staleGrouped, []ReadyMember{m1, m2}, nil, true); !strings.Contains(got, "changed on origin/main") {
		t.Fatalf("expected regrouped member to stay refused even when skipCoherenceReview=true, got %q", got)
	}
}
