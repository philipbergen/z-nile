package obsolescence_test

import (
	"reflect"
	"strings"
	"testing"

	"znile/internal/obsolescence"
)

func TestF0731Scan(t *testing.T) {
	t.Parallel()

	t.Run("priority rules deduplication and exclusions", func(t *testing.T) {
		t.Parallel()
		existingDirs := map[string]bool{
			"z-nile/go/internal/live/": true, // still contains other files
		}
		in := obsolescence.Input{
			RaftID:    "R0100",
			LandedIDs: []string{"f0100", "f0101"},
			LandedTitles: map[string]string{
				"f0100": "Obsolescence Sweep Engine",
				"f0101": "Fix",
			},
			LandedSupersede: map[string][]string{
				"f0100": obsolescence.ParseSupersedes("---\nid: f0100\n---\n\nSupersedes: c0200, c0201\n\n```\nSupersedes: c0299\n```\n"),
			},
			Changes: []obsolescence.ChangedFile{
				{Status: obsolescence.StatusDeleted, Path: "z-nile/engine/trace.luau"},
				{Status: obsolescence.StatusRenamed, Path: "z-nile/go/old/helper.go", NewPath: "z-nile/go/new/helper.go"},
				{Status: obsolescence.StatusDeleted, Path: "z-nile/go/internal/dead/only.go"},
				{Status: obsolescence.StatusDeleted, Path: "z-nile/go/internal/live/removed.go"},
				{Status: obsolescence.StatusAdded, Path: "z-nile/go/internal/brandnew/brandnew.go"},
				{Status: obsolescence.StatusModified, Path: "z-nile/go/internal/shared/a.go"},
				{Status: obsolescence.StatusModified, Path: "z-nile/go/internal/shared/b.go"},
				{Status: obsolescence.StatusModified, Path: "z-nile/go/internal/hub/done.go"},
				{Status: obsolescence.StatusDeleted, Path: ".trackers/z-nile/issues/active/f0100/f0100.md"},
			},
			TreeHasPrefix: func(prefix string) bool {
				return existingDirs[prefix]
			},
			Tickets: []obsolescence.BacklogTicket{
				// Excluded: landed member, active, done, closed, depends_on only, fenced Supersedes.
				{ID: "f0100", Title: "Obsolescence Sweep Engine", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/engine/trace.luau"}},
				{ID: "c0290", Title: "Active ticket", State: "active", Status: "active-a-b-c", Touched: []string{"z-nile/engine/trace.luau"}},
				{ID: "c0291", Title: "Done ticket", State: "done", Status: "done-a-b-c", Touched: []string{"z-nile/engine/trace.luau"}},
				{ID: "c0292", Title: "Closed ticket", State: "backlog", Status: "closed-a-b-c", Touched: []string{"z-nile/engine/trace.luau"}},
				{ID: "c0293", Title: "Dependent only", State: "backlog", Status: "new-a-b-c", DependsOn: []string{"f0100"}, Touched: []string{"z-nile/go/internal/other/x.go"}},
				{ID: "c0299", Title: "Fenced supersede ignored", State: "backlog", Status: "new-a-b-c"},
				// Excluded: short title (< 8 normalized chars).
				{ID: "c0294", Title: "Fix", State: "backlog", Status: "new-a-b-c"},
				// Excluded: directory still has remaining files in post-landing tree.
				{ID: "c0295", Title: "Partial dir deletion", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/live"}},
				// Excluded: single shared modified file (hub noise fence).
				{ID: "c0296", Title: "Single modified hub", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/hub/done.go", "AGENTS.md"}},
				// Flagged: explicit-supersede wins over target-deleted when both match.
				{ID: "c0200", Title: "Explicit and deleted", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/engine/trace.luau"}},
				{ID: "c0201", Title: "Explicit only", State: "backlog", Status: "new-a-b-c"},
				// Flagged: target-deleted (exact file in Touched).
				{ID: "c0210", Title: "Deleted file in touched", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/engine/trace.luau"}},
				// Flagged: target-deleted (renamed old path).
				{ID: "c0211", Title: "Renamed file in touched", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/old/helper.go"}},
				// Flagged: target-deleted (directory fully removed).
				{ID: "c0212", Title: "Removed directory", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/dead"}},
				// Flagged: target-deleted (exact backticked file path in unfenced body).
				{ID: "c0213", Title: "Deleted path in body", State: "backlog", Status: "new-a-b-c", Body: "Needs `z-nile/engine/trace.luau` updated.\n```\n`z-nile/go/internal/live/removed.go`\n```\n"},
				// Flagged: duplicate-title (normalized match, >= 8 chars).
				{ID: "c0220", Title: "obsolescence: sweep-engine!", State: "backlog", Status: "new-a-b-c"},
				// Flagged: targets-covered (single newly added file).
				{ID: "c0230", Title: "Adds brandnew file", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/brandnew/brandnew.go", "z-nile/skills/z-design/SKILL.md"}},
				// Flagged: targets-covered (2+ non-trivial modified files all covered).
				{ID: "c0231", Title: "Covers shared pair", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/shared/a.go", "z-nile/go/internal/shared/b.go"}},
				// Excluded: only 1 of 2 non-trivial targets modified.
				{ID: "c0297", Title: "Partial pair overlap", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/shared/a.go", "z-nile/go/internal/shared/c.go"}},
				// Excluded: body prose mentioning deleted directory (not a file with extension) does not match.
				{ID: "c0298", Title: "Body dir only", State: "backlog", Status: "new-a-b-c", Body: "Mentions `z-nile/go/internal/dead` only."},
			},
		}

		report := obsolescence.Scan(in)
		wantIDs := []string{"c0200", "c0201", "c0210", "c0211", "c0212", "c0213", "c0220", "c0230", "c0231"}
		gotIDs := make([]string, len(report.Candidates))
		byID := make(map[string]obsolescence.Candidate, len(report.Candidates))
		for i, c := range report.Candidates {
			gotIDs[i] = c.ID
			byID[c.ID] = c
		}
		if !reflect.DeepEqual(gotIDs, wantIDs) {
			t.Fatalf("candidates=%v, want %v (full=%+v)", gotIDs, wantIDs, report.Candidates)
		}
		if byID["c0200"].Kind != obsolescence.KindExplicitSupersede || !strings.Contains(byID["c0200"].Reason, "f0100") {
			t.Errorf("c0200 = %+v, want explicit-supersede citing f0100", byID["c0200"])
		}
		if byID["c0210"].Kind != obsolescence.KindTargetDeleted || !strings.Contains(byID["c0210"].Reason, "z-nile/engine/trace.luau") {
			t.Errorf("c0210 = %+v, want target-deleted citing trace.luau", byID["c0210"])
		}
		if byID["c0211"].Kind != obsolescence.KindTargetDeleted || !strings.Contains(byID["c0211"].Reason, "renamed") || !strings.Contains(byID["c0211"].Reason, "z-nile/go/new/helper.go") {
			t.Errorf("c0211 = %+v, want target-deleted rename citing new path", byID["c0211"])
		}
		if byID["c0212"].Kind != obsolescence.KindTargetDeleted || !strings.Contains(byID["c0212"].Reason, "z-nile/go/internal/dead") {
			t.Errorf("c0212 = %+v, want target-deleted citing removed directory", byID["c0212"])
		}
		if byID["c0213"].Kind != obsolescence.KindTargetDeleted || !strings.Contains(byID["c0213"].Reason, "z-nile/engine/trace.luau") {
			t.Errorf("c0213 = %+v, want target-deleted from body path", byID["c0213"])
		}
		if byID["c0220"].Kind != obsolescence.KindDuplicateTitle || !strings.Contains(byID["c0220"].Reason, "f0100") {
			t.Errorf("c0220 = %+v, want duplicate-title citing f0100", byID["c0220"])
		}
		if byID["c0230"].Kind != obsolescence.KindTargetsCovered {
			t.Errorf("c0230 = %+v, want targets-covered", byID["c0230"])
		}
		if byID["c0231"].Kind != obsolescence.KindTargetsCovered {
			t.Errorf("c0231 = %+v, want targets-covered", byID["c0231"])
		}
	})
}
