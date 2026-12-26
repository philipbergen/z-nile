package work

import (
	"testing"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/stageproof"
	"znile/internal/workprofile"
)

func TestWorkProfileRulesInPlanner(t *testing.T) {
	t.Parallel()
	// Rule 7: RaftRequired=false skips z-raft clustering.
	reqFalse := false
	in := &Input{RaftRequired: &reqFalse}
	issues := []IssueFact{
		{ID: "c0010", Status: "prepared", DesignReady: true, Cohort: "grp"},
		{ID: "c0011", Status: "prepared", DesignReady: true, Cohort: "grp"},
	}
	if _, handled, _ := evalClusterCandidate(issues[0], issues, nil, 0, in, nil); handled {
		t.Fatal("expected RaftRequired=false to skip clustering")
	}

	// Rule 8: unset+interactive emits done; human+interactive stages then waits; dispatch+dispatched waits; agent/green+dispatched emits done.
	stagedOK := true
	stagedNo := false
	base := RaftFact{
		ID:          "R0010",
		Where:       "active",
		Status:      "active",
		DesignReady: true,
		DepsMet:     true,
		Stacked:     true,
		FinalReview: "approved",
		Trace:       true,
		TraceOK:     true,
		Layers:      []LayerFact{{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Finished: true}},
		Issues:      []string{"c0010"},
		Staged:      &stagedOK,
	}
	if d := ForRaft(base, nil); d.Action != "done" {
		t.Fatalf("unset+interactive: expected done, got %+v", d)
	}
	human := base
	human.HumanOnlyMerge = true
	human.Staged = &stagedNo
	if d := ForRaft(human, nil); d.Action != "stage" {
		t.Fatalf("human+interactive unstaged: expected stage, got %+v", d)
	}
	human.Staged = &stagedOK
	if d := ForRaft(human, nil); d.Action != "wait" {
		t.Fatalf("human+interactive staged: expected wait, got %+v", d)
	}
	dispatched := base
	dispatched.Dispatched = true
	if d := ForRaft(dispatched, nil); d.Action != "wait" {
		t.Fatalf("dispatch+dispatched: expected wait, got %+v", d)
	}
	dispatched.AgentCanFinishDone = true
	if d := ForRaft(dispatched, nil); d.Action != "done" {
		t.Fatalf("agent/green+dispatched: expected done, got %+v", d)
	}
}

func TestEffectiveDoneGateAndStageproofStrength(t *testing.T) {
	t.Parallel()
	staticProf := &workprofile.Profile{Gate: workprofile.GatePolicy{Done: "static"}}
	fullProf := &workprofile.Profile{Gate: workprofile.GatePolicy{Done: "full"}}

	if got := deliveryutil.EffectiveDoneGate(nil, nil); got != stageproof.GateAffected {
		t.Fatalf("unset: got %q, want affected", got)
	}
	if got := deliveryutil.EffectiveDoneGate(nil, staticProf); got != stageproof.GateStatic {
		t.Fatalf("static profile: got %q, want static", got)
	}
	if got := deliveryutil.EffectiveDoneGate(nil, fullProf); got != stageproof.GateFull {
		t.Fatalf("full profile: got %q, want full", got)
	}
	if got := deliveryutil.EffectiveDoneGate([]string{"PICKMAN_FENCE_SPECS=1"}, fullProf); got != stageproof.GatePromoted {
		t.Fatalf("fence spec: got %q, want promoted", got)
	}
	pStatic := &stageproof.Proof{Raft: "R0010", Tree: "abc", Main: "def", Gate: stageproof.GateStatic}
	pAffected := &stageproof.Proof{Raft: "R0010", Tree: "abc", Main: "def", Gate: stageproof.GateAffected}
	if !stageproof.Matches(pStatic, "R0010", "abc", "def", deliveryutil.EffectiveDoneGate(nil, staticProf)) {
		t.Fatal("static proof should match gate.done=static")
	}
	if stageproof.Matches(pAffected, "R0010", "abc", "def", deliveryutil.EffectiveDoneGate(nil, fullProf)) {
		t.Fatal("affected proof must not match gate.done=full")
	}
}

func TestZeroReviewRoundsSkipsTraceRequirementWhenApproved(t *testing.T) {
	t.Parallel()
	// F3: with FinalReview="approved" and Trace=true/TraceOK=true (set by workread when ReviewRounds==0),
	// forBuiltRaft advances past trace to stage/done; an open/malformed review still blocks.
	stagedOK := true
	r := RaftFact{
		ID:          "R0010",
		Where:       "active",
		Status:      "active",
		DesignReady: true,
		DepsMet:     true,
		Stacked:     true,
		FinalReview: "approved",
		FinalMax:    0,
		Trace:       true,
		TraceOK:     true,
		Layers:      []LayerFact{{Position: 1, Issue: "c0010", Name: "R0010/1/c0010", Finished: true}},
		Issues:      []string{"c0010"},
		Staged:      &stagedOK,
	}
	if d := ForRaft(r, nil); d.Action != "done" {
		t.Fatalf("review_rounds=0 approved without trace file: got %+v, want done", d)
	}
	r.FinalReview = "malformed"
	r.TraceOK = false
	if d := ForRaft(r, nil); d.Action != "final-review" {
		t.Fatalf("review_rounds=0 with malformed existing review: got %+v, want final-review", d)
	}
}
