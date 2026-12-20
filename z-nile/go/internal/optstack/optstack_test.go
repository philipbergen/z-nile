package optstack

import (
	"reflect"
	"strings"
	"testing"

	"znile/internal/statebus"
)

func TestTributaryTipAndForks(t *testing.T) {
	t.Parallel()
	if got := TributaryTip(nil, ""); got.Tip != "" || got.Reason == "" {
		t.Fatalf("expected implicit empty tributary refusal; got %+v", got)
	}
	if got := TributaryTip(nil, "unsorted"); got.Tip != "" || got.Reason == "" {
		t.Fatalf("expected implicit unsorted refusal; got %+v", got)
	}
	if got := TributaryTip(nil, "earlier-work"); got.Tip != "" || got.Reason == "" {
		t.Fatalf("expected implicit earlier-work refusal; got %+v", got)
	}

	chain := []Node{
		{ID: "R0010", Tributary: "pipeline", Where: "active"},
		{ID: "R0020", Tributary: "pipeline", Where: "active", On: "R0010"},
		{ID: "R0030", Tributary: "pipeline", Where: "active", On: "R0020"},
		{ID: "R0040", Tributary: "gate", Where: "active"},
	}
	if got := TributaryTip(chain, "pipeline"); got.Tip != "R0030" || len(got.Ambiguous) != 0 {
		t.Fatalf("expected tip R0030; got %+v", got)
	}

	fork := append(chain, Node{ID: "R0050", Tributary: "pipeline", Where: "active"})
	if got := TributaryTip(fork, "pipeline"); !reflect.DeepEqual(got.Ambiguous, []string{"R0030", "R0050"}) || !strings.Contains(got.Reason, "forked") {
		t.Fatalf("expected fork [R0030 R0050]; got %+v", got)
	}
}

func TestTransitiveDependentsWithBacklogRoot(t *testing.T) {
	t.Parallel()
	nodes := []Node{
		{ID: "R0010", Tributary: "pipeline", Where: "backlog"},
		{ID: "R0020", Tributary: "pipeline", Where: "active", On: "R0010"},
		{ID: "R0030", Tributary: "pipeline", Where: "active", On: "R0020"},
		{ID: "R0025", Tributary: "pipeline", Where: "active", On: "R0010"},
	}
	got := TransitiveDependents(nodes, "R0010")
	want := []string{"R0020", "R0025", "R0030"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestEffectiveHoldsFailClosedAndDoneBase(t *testing.T) {
	t.Parallel()
	nodes := []Node{
		{ID: "R0001", Tributary: "pipeline", Where: "done"},
		{ID: "R0010", Tributary: "pipeline", Where: "active", On: "R0001", HasOpenRework: true},
		{ID: "R0020", Tributary: "pipeline", Where: "active", On: "R0010"},
		{ID: "R0030", Tributary: "pipeline", Where: "active", On: "R0020"},
		{ID: "R0040", Tributary: "gate", Where: "active", On: "R0001"},
	}
	holds := EffectiveHolds(nodes, nil)
	if _, ok := holds["R0040"]; ok {
		t.Fatalf("raft on done base must not be held: %+v", holds["R0040"])
	}
	if _, ok := holds["R0020"]; !ok || holds["R0020"].Cause != statebus.HoldCauseRework || !holds["R0020"].Derived {
		t.Fatalf("expected derived rework hold on R0020; got %+v", holds["R0020"])
	}
	if _, ok := holds["R0030"]; !ok || holds["R0030"].RootRaft != "R0010" || holds["R0030"].Cause != statebus.HoldCauseRework {
		t.Fatalf("expected transitive rework hold on R0030; got %+v", holds["R0030"])
	}

	// Stopped base derives stopped hold; design rework overrides stopped.
	stoppedNodes := []Node{
		{ID: "R0010", Tributary: "pipeline", Where: "backlog", HasOpenRework: true},
		{ID: "R0020", Tributary: "pipeline", Where: "active", On: "R0010"},
	}
	persisted := map[string]statebus.StackHoldRecord{
		"R0020": {Version: 1, Raft: "R0020", RootRaft: "R0010", Cause: statebus.HoldCauseStopped, Detail: "stopped"},
	}
	sh := EffectiveHolds(stoppedNodes, persisted)
	if sh["R0020"].Cause != statebus.HoldCauseRework {
		t.Fatalf("expected rework to override stopped; got %+v", sh["R0020"])
	}
}

func TestCanStackOptimistic(t *testing.T) {
	t.Parallel()
	nodes := []Node{
		{ID: "R0010", Tributary: "pipeline", Where: "active", AllFinished: true, Issues: []string{"c0010"}},
		{ID: "R0020", Tributary: "pipeline", Where: "active", On: "R0010", AllFinished: true, Issues: []string{"c0020"}},
	}
	if err := CanStackOptimistic(nodes, "R0030", "pipeline", []string{"c0010"}, nil, "R0020", nil); err != nil {
		t.Fatalf("expected ancestor depends_on allowed; got %v", err)
	}
	if err := CanStackOptimistic(nodes, "R0030", "pipeline", []string{"c0099"}, nil, "R0020", nil); err == nil || !strings.Contains(err.Error(), "c0099") {
		t.Fatalf("expected unmet external dep refusal; got %v", err)
	}
	if err := CanStackOptimistic(nodes, "R0030", "pipeline", nil, nil, "R0010", nil); err == nil || !strings.Contains(err.Error(), "R0020") {
		t.Fatalf("expected non-tip refusal; got %v", err)
	}
	if err := CanStackOptimistic(nodes, "R0030", "gate", nil, nil, "R0020", nil); err == nil || !strings.Contains(err.Error(), "tributary") {
		t.Fatalf("expected tributary mismatch refusal; got %v", err)
	}
}

func TestValidateResolveActionAndCascade(t *testing.T) {
	t.Parallel()
	nodes := []Node{
		{ID: "R0010", Tributary: "pipeline", Where: "backlog"},
		{ID: "R0020", Tributary: "pipeline", Where: "active", On: "R0010"},
		{ID: "R0030", Tributary: "pipeline", Where: "active", On: "R0020"},
	}
	if err := ValidateResolveAction("continue", "R0020", nodes, nil); err == nil {
		t.Fatalf("expected continue refused on backlog ancestor")
	}
	if err := ValidateResolveAction("restack", "R0020", nodes, nil); err == nil {
		t.Fatalf("expected restack refused on backlog ancestor")
	}
	if err := ValidateResolveAction("drop", "R0020", nodes, nil); err != nil {
		t.Fatalf("expected drop allowed on backlog ancestor; got %v", err)
	}
	steps := PlanCascade(nodes, "R0010")
	if len(steps) != 2 || steps[0].Raft != "R0020" || steps[0].Depth != 1 || steps[1].Raft != "R0030" || steps[1].Depth != 2 {
		t.Fatalf("unexpected cascade plan: %+v", steps)
	}
	now := "2026-12-20T05:00:00Z"
	held := HoldSubtree(nil, "R0020", "R0010", statebus.HoldCauseCheckRed, "red", "", now, "test", nodes)
	if len(held) != 2 {
		t.Fatalf("expected both R0020 and R0030 held; got %+v", held)
	}
	activeNodes := []Node{
		{ID: "R0010", Tributary: "pipeline", Where: "active"},
		{ID: "R0020", Tributary: "pipeline", Where: "active", On: "R0010"},
		{ID: "R0030", Tributary: "pipeline", Where: "active", On: "R0020"},
	}
	effHeld := EffectiveHolds(activeNodes, held)
	if err := ValidateResolveAction("continue", "R0030", activeNodes, effHeld); err == nil {
		t.Fatalf("expected continue refused on R0030 while ancestor R0020 is held")
	}
	if err := ValidateResolveAction("continue", "R0020", activeNodes, effHeld); err != nil {
		t.Fatalf("expected continue allowed on R0020 when healthy ancestor R0010 is unheld; got %v", err)
	}
	// R0030 cannot clear while R0020 is still held.
	still := ClearOnCascadePass(held, "R0030", activeNodes)
	if _, ok := still["R0030"]; !ok {
		t.Fatalf("expected R0030 kept held while parent R0020 held")
	}
	afterB := ClearOnCascadePass(held, "R0020", activeNodes)
	if _, ok := afterB["R0020"]; ok {
		t.Fatalf("expected R0020 cleared")
	}
	afterC := ClearOnCascadePass(afterB, "R0030", activeNodes)
	if _, ok := afterC["R0030"]; ok {
		t.Fatalf("expected R0030 cleared after R0020 cleared")
	}
}
