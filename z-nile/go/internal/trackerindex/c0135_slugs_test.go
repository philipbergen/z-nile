package trackerindex

import (
	"slices"
	"testing"
)

func TestQueryWorkSummaryPopulatesRaftSlugsAcrossAllStates(t *testing.T) {
	t.Parallel()
	snap := &Snapshot{
		Key: IndexKey{MainCommitSHA: "c1", TrackerTreeSHA: "t1"},
		Items: map[string]*IndexedItem{
			"R0010": {ID: "R0010", Kind: "raft", Where: "backlog", Root: ".trackers/z-nile", Project: "z-nile", Slug: "coupled-new", EffectiveStatus: "new", DocExists: true},
			"R0011": {ID: "R0011", Kind: "raft", Where: "backlog", Root: ".trackers/z-nile", Project: "z-nile", Slug: "coupled-prep", EffectiveStatus: "preparing", DocExists: true},
			"R0012": {ID: "R0012", Kind: "raft", Where: "active", Root: ".trackers/z-nile", Project: "z-nile", Slug: "coupled-active", EffectiveStatus: "active", DocExists: true},
			"R0013": {ID: "R0013", Kind: "raft", Where: "done", Root: ".trackers/pickman", Project: "pickman", Slug: "coupled-done", DocExists: true},
			"R0014": {ID: "R0014", Kind: "raft", Where: "retired", Root: ".trackers/pickman", Project: "pickman", Slug: "coupled-retired", DocExists: true},
			"c0020": {ID: "c0020", Kind: "issue", Where: "backlog", Root: ".trackers/z-nile", Project: "z-nile", Slug: "coupled-issue-only", EffectiveStatus: "new", DocExists: true},
			"R0015": {ID: "R0015", Kind: "raft", Where: "done", Root: ".trackers/z-nile", Project: "z-nile", Slug: "ghost-slug", DocExists: false},
		},
		ItemIDs: []string{"R0010", "R0011", "R0012", "R0013", "R0014", "R0015", "c0020"},
	}

	sum, err := QueryWorkSummary(snap, WorkQuery{Project: "z-nile"})
	if err != nil {
		t.Fatalf("QueryWorkSummary: %v", err)
	}
	wantTaken := []string{"coupled-active", "coupled-done", "coupled-new", "coupled-prep", "coupled-retired"}
	if !slices.Equal(sum.TakenRaftSlugs, wantTaken) {
		t.Fatalf("TakenRaftSlugs = %v, want %v", sum.TakenRaftSlugs, wantTaken)
	}

	slugsByID := make(map[string]string, len(sum.Rafts))
	for _, rf := range sum.Rafts {
		slugsByID[rf.ID] = rf.Slug
	}
	if slugsByID["R0010"] != "coupled-new" || slugsByID["R0011"] != "coupled-prep" || slugsByID["R0012"] != "coupled-active" {
		t.Fatalf("WorkRaftSummary slugs = %v, want R0010=coupled-new R0011=coupled-prep R0012=coupled-active", slugsByID)
	}
}
