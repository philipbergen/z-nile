package query

import (
	"testing"
)

func TestPartitionCoupledGroups_WithBindingRules(t *testing.T) {
	t.Parallel()
	// (a) Mixed-type feature + defect (with: feature) stay grouped in one proposal.
	mixed := []ClusterIssue{
		{ID: "f0020", Root: ".trackers/z-nile", Type: "feature", Status: "prepared", DesignReady: true},
		{ID: "d0100", Root: ".trackers/z-nile", Type: "defect", Status: "prepared", DesignReady: true, With: "f0020"},
	}
	groups := PartitionCoupledGroups(mixed, nil)
	if len(groups) != 1 || len(groups[0].Members) != 2 {
		t.Fatalf("expected mixed-type with: pair in 1 group of 2, got %+v", groups)
	}

	// (b) Prepared parent + preparing with: child plans neither.
	half := []ClusterIssue{
		{ID: "f0020", Root: ".trackers/z-nile", Type: "feature", Status: "prepared", DesignReady: true},
		{ID: "d0100", Root: ".trackers/z-nile", Type: "defect", Status: "preparing", DesignReady: false, With: "f0020"},
	}
	halfGroups := PartitionCoupledGroups(half, nil)
	if len(halfGroups) != 1 || len(halfGroups[0].BlockedBy) != 1 || halfGroups[0].BlockedBy[0] != "d0100" {
		t.Fatalf("expected half-prepared with: pair blocked by d0100, got %+v", halfGroups)
	}

	// (c) solo: true parent + with: child stay grouped together WITHOUT coupling to unrelated issues.
	solo := []ClusterIssue{
		{ID: "c0030", Root: ".trackers/z-nile", Type: "chore", Status: "prepared", DesignReady: true, Solo: true, Tributary: "core", Touched: []string{"a.go"}},
		{ID: "f0101", Root: ".trackers/z-nile", Type: "feature", Status: "prepared", DesignReady: true, With: "c0030"},
		{ID: "c0040", Root: ".trackers/z-nile", Type: "chore", Status: "prepared", DesignReady: true, Tributary: "core", Touched: []string{"a.go"}},
	}
	soloGroups := PartitionCoupledGroups(solo, nil)
	if len(soloGroups) != 2 {
		t.Fatalf("expected solo+with group separate from unrelated c0040, got %+v", soloGroups)
	}
	if len(soloGroups[0].Members) != 2 || soloGroups[0].Members[0] != "c0030" || soloGroups[0].Members[1] != "f0101" {
		t.Fatalf("expected solo parent + with: child grouped alone, got %+v", soloGroups)
	}

	// (d) ClosureOf includes with: children and parent.
	closure := ClosureOf(mixed, nil, "f0020")
	if !closure["f0020"] || !closure["d0100"] {
		t.Fatalf("ClosureOf(f0020) must include bound child d0100, got %+v", closure)
	}
	closureChild := ClosureOf(mixed, nil, "d0100")
	if !closureChild["f0020"] || !closureChild["d0100"] {
		t.Fatalf("ClosureOf(d0100) must include parent f0020, got %+v", closureChild)
	}
}
