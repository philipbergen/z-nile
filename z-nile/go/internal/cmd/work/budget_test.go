package work

import (
	"strings"
	"testing"
)

func TestBudgetBlockedBacklogRaftReworkSkippedWhileActiveDrains(t *testing.T) {
	t.Parallel()
	const budgetReason = "tributary pipeline budget envelope spent for 2026-12 ($100.00 / $100.00); review in origin/main:z-nile/budgets.toml"

	backlogMember := IssueFact{
		ID:          "f0101",
		Status:      "prepared",
		Raft:        "R0100",
		DesignReady: true,
		Sized:       true,
		ReworkOpen:  &ReworkOpen{Summary: "rework design"},
	}
	backlogRaft := RaftFact{
		ID:          "R0100",
		Title:       "backlog rework raft",
		Where:       "backlog",
		Status:      "prepared",
		DesignReady: true,
		DepsMet:     true,
		Issues:      []string{"f0101"},
		Tributary:   "pipeline",
		BudgetWhy:   budgetReason,
	}

	// 1. Named backlog raft with open rework must be refused by budget wall (ForRaft / Decide with Raft set).
	dNamed := Decide(Input{
		Asked:  "R0100",
		Rafts:  []RaftFact{backlogRaft},
		Issues: []IssueFact{backlogMember},
	})
	if dNamed.Action != "none" || !strings.Contains(dNamed.Why, "pipeline") || !strings.Contains(dNamed.Why, "budgets.toml") {
		t.Fatalf("named budget-blocked backlog raft with rework: got action=%q why=%q, want none with budget reason", dNamed.Action, dNamed.Why)
	}

	// 2. General pick (work next) must skip the budget-blocked backlog raft even when its member has open rework.
	dNext := Decide(Input{
		Rafts:  []RaftFact{backlogRaft},
		Issues: []IssueFact{backlogMember},
	})
	if dNext.Action != "none" {
		t.Fatalf("work next on budget-blocked backlog raft with rework: got action=%q raft=%q why=%q, want none", dNext.Action, dNext.Raft, dNext.Why)
	}
	if q := strings.Join(Queue(Input{Rafts: []RaftFact{backlogRaft}, Issues: []IssueFact{backlogMember}}), "\n"); !strings.Contains(q, "pipeline") {
		t.Fatalf("work queue did not mention budget reason for R0100:\n%s", q)
	}

	// 3. An active raft in the same spent tributary continues to drain (no BudgetWhy set).
	activeMember := IssueFact{
		ID:          "f0102",
		Status:      "active",
		Raft:        "R0101",
		DesignReady: true,
		Sized:       true,
	}
	activeRaft := RaftFact{
		ID:          "R0101",
		Title:       "active draining raft",
		Where:       "active",
		Status:      "active",
		DesignReady: true,
		DepsMet:     true,
		Issues:      []string{"f0102"},
		Tributary:   "pipeline",
		Holder:      "Tester <test@example.invalid>",
	}
	dDrain := Decide(Input{
		Asked:  "R0101",
		Author: "Tester <test@example.invalid>",
		Rafts:  []RaftFact{backlogRaft, activeRaft},
		Issues: []IssueFact{backlogMember, activeMember},
	})
	if dDrain.Raft != "R0101" || dDrain.Action != "implement" {
		t.Fatalf("expected active raft R0101 to drain with action=implement, got raft=%q action=%q why=%q", dDrain.Raft, dDrain.Action, dDrain.Why)
	}
}
