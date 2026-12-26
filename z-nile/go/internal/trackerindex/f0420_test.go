package trackerindex

import (
	"slices"
	"testing"
)

func TestQueryWorkSummarySeedsAllLandedBases(t *testing.T) {
	t.Parallel()
	snap := &Snapshot{
		Key: IndexKey{MainCommitSHA: "abc", TrackerTreeSHA: "def"},
		Items: map[string]*IndexedItem{
			"R0010": {ID: "R0010", Kind: "raft", Where: "done", Root: ".trackers/z-nile", DocExists: true},
			"R0020": {ID: "R0020", Kind: "raft", Where: "done", Root: ".trackers/z-nile", DocExists: true},
			"R0030": {ID: "R0030", Kind: "raft", Where: "active", Root: ".trackers/z-nile", EffectiveStatus: "active", Issues: []string{"f0030"}, DocExists: true},
			"f0030": {ID: "f0030", Kind: "issue", Where: "active", Root: ".trackers/z-nile", Raft: "R0030", EffectiveStatus: "active", Risk: "normal", DocExists: true},
		},
		ItemIDs: []string{"R0010", "R0020", "R0030", "f0030"},
		ReadyHolders: map[string]ReadyHolder{
			"R0030": {Who: "t", When: "2026-12-25", On: "R0010", Ons: []string{"R0010", "R0020"}},
		},
	}

	sum, err := QueryWorkSummary(snap, WorkQuery{})
	if err != nil {
		t.Fatalf("QueryWorkSummary: %v", err)
	}
	if !slices.Contains(sum.DoneDeps, "R0010") || !slices.Contains(sum.DoneDeps, "R0020") {
		t.Fatalf("expected DoneDeps to include both landed bases R0010 and R0020, got %v", sum.DoneDeps)
	}

	// Only second base landed: R0020 must still be in DoneDeps, R0010 must not.
	snapPartial := &Snapshot{
		Key: IndexKey{MainCommitSHA: "abc2", TrackerTreeSHA: "def2"},
		Items: map[string]*IndexedItem{
			"R0010": {ID: "R0010", Kind: "raft", Where: "active", Root: ".trackers/z-nile", EffectiveStatus: "active", DocExists: true},
			"R0020": {ID: "R0020", Kind: "raft", Where: "done", Root: ".trackers/z-nile", DocExists: true},
			"R0030": {ID: "R0030", Kind: "raft", Where: "active", Root: ".trackers/z-nile", EffectiveStatus: "active", Issues: []string{"f0030"}, DocExists: true},
			"f0030": {ID: "f0030", Kind: "issue", Where: "active", Root: ".trackers/z-nile", Raft: "R0030", EffectiveStatus: "active", Risk: "normal", DocExists: true},
		},
		ItemIDs: []string{"R0010", "R0020", "R0030", "f0030"},
		ReadyHolders: map[string]ReadyHolder{
			"R0030": {Who: "t", When: "2026-12-25", On: "R0010", Ons: []string{"R0010", "R0020"}},
		},
	}
	sumPartial, err := QueryWorkSummary(snapPartial, WorkQuery{})
	if err != nil {
		t.Fatalf("QueryWorkSummary partial: %v", err)
	}
	if slices.Contains(sumPartial.DoneDeps, "R0010") || !slices.Contains(sumPartial.DoneDeps, "R0020") {
		t.Fatalf("expected DoneDeps to include only landed secondary base R0020, got %v", sumPartial.DoneDeps)
	}
}
