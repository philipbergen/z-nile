package trackerindex

import (
	"strings"
	"testing"
)

func TestReviewFixesBlockedOrderingAndWorkSummary(t *testing.T) {
	t.Parallel()
	snap := &Snapshot{
		Items: map[string]*IndexedItem{
			"c0001": {ID: "c0001", Kind: "issue", Where: "backlog", Root: ".trackers/z-nile", Project: "z-nile", Dir: ".trackers/z-nile/issues/c0001", Doc: ".trackers/z-nile/issues/c0001/c0001.md", Title: "Alpha", EffectiveStatus: "new", DocExists: true},
			"c0002": {ID: "c0002", Kind: "issue", Where: "backlog", Root: ".trackers/z-nile", Project: "z-nile", Dir: ".trackers/z-nile/issues/c0002", Doc: ".trackers/z-nile/issues/c0002/c0002.md", Title: "Beta blocked", EffectiveStatus: "blocked", Blocked: "design-gap", DocExists: true},
			"R0001": {ID: "R0001", Kind: "raft", Where: "backlog", Root: ".trackers/z-nile", Project: "z-nile", Dir: ".trackers/z-nile/rafts/R0001", Doc: ".trackers/z-nile/rafts/R0001/R0001.md", Title: "Raft one", EffectiveStatus: "prepared", DocExists: true},
			"R0002": {ID: "R0002", Kind: "raft", Where: "backlog", Root: ".trackers/z-nile", Project: "z-nile", Dir: ".trackers/z-nile/rafts/R0002", Doc: ".trackers/z-nile/rafts/R0002/R0002.md", Title: "Raft blocked", EffectiveStatus: "blocked", Blocked: "spec-conflict", DocExists: true},
		},
	}
	for id, it := range snap.Items {
		snap.AllDirs = append(snap.AllDirs, *it)
		snap.ItemIDs = append(snap.ItemIDs, id)
	}

	st, err := QueryStatus(snap, "")
	if err != nil {
		t.Fatalf("QueryStatus: %v", err)
	}
	if len(st.Lines) < 4 {
		t.Fatalf("expected 4 status lines, got %v", st.Lines)
	}
	if !strings.Contains(st.Lines[0], " blocked ") || !strings.Contains(st.Lines[1], " blocked ") {
		t.Errorf("QueryStatus must put blocked items first, got:\n%s", strings.Join(st.Lines, "\n"))
	}

	ls, err := QueryList(snap, ListQuery{State: "backlog"})
	if err != nil {
		t.Fatalf("QueryList: %v", err)
	}
	// Rafts section: R0002 (blocked) before R0001; Issues section: c0002 (blocked) before c0001.
	joined := strings.Join(ls.Lines, "\n")
	if strings.Index(joined, "R0002") > strings.Index(joined, "R0001") {
		t.Errorf("QueryList must order blocked raft R0002 before R0001:\n%s", joined)
	}
	if strings.Index(joined, "c0002") > strings.Index(joined, "c0001") {
		t.Errorf("QueryList must order blocked issue c0002 before c0001:\n%s", joined)
	}

	ws, err := QueryWorkSummary(snap, WorkQuery{})
	if err != nil {
		t.Fatalf("QueryWorkSummary: %v", err)
	}
	foundR2 := false
	for _, r := range ws.Rafts {
		if r.ID == "R0002" {
			foundR2 = true
			if r.Blocked != "spec-conflict" {
				t.Errorf("WorkRaftSummary.Blocked = %q, want %q", r.Blocked, "spec-conflict")
			}
		}
	}
	if !foundR2 {
		t.Fatal("R0002 not found in WorkSummary.Rafts")
	}
}
