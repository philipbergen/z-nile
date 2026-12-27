package backtest

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"znile/internal/projects"
)

func testRegistry() projects.Registry {
	return projects.Registry{
		Projects: []projects.Project{
			{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"},
			{Name: "demo", Root: ".trackers/demo", Home: "demo"},
		},
	}
}

func TestParseDefects(t *testing.T) {
	t.Parallel()
	paths := []string{
		".trackers/z-nile/issues/done/d0002/d0002.md",
		".trackers/z-nile/issues/done/d0002/decisions.md",
		".trackers/z-nile/issues/done/d0001/d0001.md",
		".trackers/z-nile/issues/done/d0001/d9999.md",
		".trackers/z-nile/issues/done/f0001/f0001.md",
		".trackers/z-nile/issues/done/c0001/c0001.md",
		".trackers/z-nile/issues/active/d0003/d0003.md",
		".trackers/z-nile/issues/done/dnotnum/dnotnum.md",
		".trackers/z-nile/issues/done/d0004/sub/d0004.md",
		".trackers/demo/issues/done/d0010/d0010.md",
		".trackers/other/issues/done/d0099/d0099.md",
	}

	got, err := ParseDefects(paths, testRegistry(), "")
	if err != nil {
		t.Fatalf("ParseDefects: %v", err)
	}
	want := []Defect{
		{ID: "d0001", Project: "z-nile", Path: ".trackers/z-nile/issues/done/d0001/d0001.md"},
		{ID: "d0002", Project: "z-nile", Path: ".trackers/z-nile/issues/done/d0002/d0002.md"},
		{ID: "d0010", Project: "demo", Path: ".trackers/demo/issues/done/d0010/d0010.md"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	filtered, err := ParseDefects(paths, testRegistry(), "demo")
	if err != nil {
		t.Fatalf("ParseDefects(demo): %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != "d0010" || filtered[0].Project != "demo" {
		t.Fatalf("filtered got %+v, want only d0010", filtered)
	}

	if _, err := ParseDefects(paths, testRegistry(), "nope"); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("expected unknown project error mentioning nope, got %v", err)
	}
}

func TestParseCommitLog(t *testing.T) {
	t.Parallel()
	raw := strings.Join([]string{
		"aaa\x00bbb ccc\x00R0002: bind d0002, d0003",
		"bbb\x00ddd\x00d0001: fix something",
		"ddd\x00\x00root commit",
		"",
	}, "\n")

	got := ParseCommitLog(raw)
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	if got[0].SHA != "aaa" || !slices.Equal(got[0].Parents, []string{"bbb", "ccc"}) || got[0].Order != 0 {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[1].SHA != "bbb" || !slices.Equal(got[1].Parents, []string{"ddd"}) || got[1].Order != 1 {
		t.Fatalf("got[1] = %+v", got[1])
	}
	if got[2].SHA != "ddd" || len(got[2].Parents) != 0 || got[2].Order != 2 {
		t.Fatalf("got[2] = %+v", got[2])
	}
}

func TestResolveDefects(t *testing.T) {
	t.Parallel()
	defects := []Defect{
		{ID: "d0001", Project: "z-nile"}, // bind beats direct commit
		{ID: "d0002", Project: "z-nile"}, // direct commit
		{ID: "d0003", Project: "z-nile"}, // missing
		{ID: "d0004", Project: "z-nile"}, // ambiguous bind
		{ID: "d0005", Project: "z-nile"}, // ambiguous direct
		{ID: "d0006", Project: "z-nile"}, // root commit (no parent)
		{ID: "d0007", Project: "z-nile"}, // whole word check: must not match d00070
		{ID: "d0008", Project: "z-nile"}, // root bind commit (no parent)
	}
	commits := []CommitInfo{
		{SHA: "c10", Parents: []string{"c9", "s10"}, Subject: "R0010: bind d0001", Order: 0},
		{SHA: "c9", Parents: []string{"c8"}, Subject: "d0001: direct also exists", Order: 1},
		{SHA: "c8", Parents: []string{"c7"}, Subject: "d0002: direct fix", Order: 2},
		{SHA: "c7", Parents: []string{"c6", "s7"}, Subject: "R0007: bind d0004, d0070", Order: 3},
		{SHA: "c6", Parents: []string{"c5", "s6"}, Subject: "R0006: bind d0004", Order: 4},
		{SHA: "c5", Parents: []string{"c4"}, Subject: "d0005: first", Order: 5},
		{SHA: "c4", Parents: []string{"c3"}, Subject: "d0005: second", Order: 6},
		{SHA: "c3", Parents: []string{"c2", "s3"}, Subject: "R0003: bind d00070", Order: 7},
		{SHA: "c2", Parents: nil, Subject: "R0001: bind d0008", Order: 8},
		{SHA: "c1", Parents: nil, Subject: "d0006: root", Order: 9},
	}

	resolved, skipped := ResolveDefects(defects, commits)
	if len(resolved) != 2 {
		t.Fatalf("resolved = %+v, want 2 (d0001, d0002)", resolved)
	}
	if resolved[0].Defect.ID != "d0001" || resolved[0].Source != "bind" || resolved[0].PreFixSHA != "c9" || resolved[0].FixSHA != "c10" {
		t.Fatalf("resolved[0] = %+v", resolved[0])
	}
	if resolved[1].Defect.ID != "d0002" || resolved[1].Source != "commit" || resolved[1].PreFixSHA != "c7" || resolved[1].FixSHA != "c8" {
		t.Fatalf("resolved[1] = %+v", resolved[1])
	}

	byID := map[string]SkippedDefect{}
	for _, s := range skipped {
		byID[s.ID] = s
	}
	wantReasons := map[string]string{
		"d0003": "no matching commit on first-parent history",
		"d0004": "ambiguous: 2 matching bind commits",
		"d0005": "ambiguous: 2 matching commits",
		"d0006": "root commit has no parent",
		"d0007": "no matching commit on first-parent history",
		"d0008": "root commit has no parent",
	}
	for id, want := range wantReasons {
		s, ok := byID[id]
		if !ok || s.Reason != want {
			t.Errorf("skipped[%s] = %+v, want reason %q", id, s, want)
		}
	}
}

func TestApplyLimitAndGroupByCommit(t *testing.T) {
	t.Parallel()
	resolved := []ResolvedDefect{
		{Defect: Defect{ID: "d0003"}, PreFixSHA: "sha-old", Order: 5},
		{Defect: Defect{ID: "d0002"}, PreFixSHA: "sha-shared", Order: 1},
		{Defect: Defect{ID: "d0001"}, PreFixSHA: "sha-shared", Order: 1},
		{Defect: Defect{ID: "d0004"}, PreFixSHA: "sha-new", Order: 0},
	}

	all := ApplyLimit(resolved, 0)
	if len(all) != 4 || all[0].Defect.ID != "d0004" || all[1].Defect.ID != "d0001" || all[2].Defect.ID != "d0002" || all[3].Defect.ID != "d0003" {
		t.Fatalf("ApplyLimit(0) = %+v", all)
	}

	limited := ApplyLimit(resolved, 2)
	if len(limited) != 2 || limited[0].Defect.ID != "d0004" || limited[1].Defect.ID != "d0001" {
		t.Fatalf("ApplyLimit(2) = %+v", limited)
	}

	groups := GroupByCommit(all)
	if len(groups) != 3 {
		t.Fatalf("groups len = %d, want 3", len(groups))
	}
	if groups[0].SHA != "sha-new" || len(groups[0].Defects) != 1 {
		t.Fatalf("groups[0] = %+v", groups[0])
	}
	if groups[1].SHA != "sha-shared" || len(groups[1].Defects) != 2 {
		t.Fatalf("groups[1] = %+v", groups[1])
	}
	if groups[2].SHA != "sha-old" || len(groups[2].Defects) != 1 {
		t.Fatalf("groups[2] = %+v", groups[2])
	}
}

func TestAggregateAndFormat(t *testing.T) {
	t.Parallel()
	groups := []UniqueCommit{
		{SHA: "p1", Order: 0, Defects: []ResolvedDefect{{Defect: Defect{ID: "d0001"}}, {Defect: Defect{ID: "d0002"}}}},
		{SHA: "p2", Order: 1, Defects: []ResolvedDefect{{Defect: Defect{ID: "d0003"}}}},
		{SHA: "p3", Order: 2, Defects: []ResolvedDefect{{Defect: Defect{ID: "d0004"}}}},
	}
	commands := []string{"cmd-a", "cmd-b"}
	mainRuns := map[string]CheckRun{
		"cmd-a": {Command: "cmd-a", ExitCode: 0, TimedOut: false, RuntimeMS: 10},
		"cmd-b": {Command: "cmd-b", ExitCode: 1, TimedOut: false, RuntimeMS: 20},
	}
	commitRuns := map[string]map[string]CheckRun{
		"p1": {
			"cmd-a": {Command: "cmd-a", ExitCode: 1, TimedOut: false, RuntimeMS: 100},
			"cmd-b": {Command: "cmd-b", ExitCode: 0, TimedOut: false, RuntimeMS: 50},
		},
		"p2": {
			"cmd-a": {Command: "cmd-a", ExitCode: 124, TimedOut: true, RuntimeMS: 1000},
			"cmd-b": {Command: "cmd-b", ExitCode: 0, TimedOut: false, RuntimeMS: 50},
		},
		"p3": {
			"cmd-a": {Command: "cmd-a", ExitCode: 0, TimedOut: false, RuntimeMS: 100},
			"cmd-b": {Command: "cmd-b", ExitCode: 0, TimedOut: false, RuntimeMS: 50},
		},
	}

	rep := Aggregate("origin/main", "0123456789abcdef", 5, groups, nil, mainRuns, commitRuns, commands)
	if rep.DefectsTotal != 5 || rep.DefectsResolved != 4 || rep.DefectsSkipped != 0 || rep.UniqueCommits != 3 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.Skipped == nil {
		t.Fatalf("Skipped must be non-nil slice")
	}

	ca := rep.Checks[0]
	if !ca.MainOK || ca.Caught != 2 || ca.Evaluated != 4 || ca.Timeouts != 1 {
		t.Fatalf("cmd-a = %+v", ca)
	}
	if ca.CaughtFraction == nil || math.Abs(*ca.CaughtFraction-0.5) > 0.001 {
		t.Fatalf("cmd-a fraction = %v, want 0.5", ca.CaughtFraction)
	}
	if !slices.Equal(ca.CaughtIDs, []string{"d0001", "d0002"}) {
		t.Fatalf("cmd-a caught_ids = %v", ca.CaughtIDs)
	}

	cb := rep.Checks[1]
	if cb.MainOK || cb.MainExitCode != 1 || cb.Caught != 0 || cb.CaughtIDs == nil {
		t.Fatalf("cmd-b = %+v", cb)
	}

	txt := FormatText(rep)
	for _, want := range []string{"origin/main", "0123456789ab", "main: pass", "main: fail (exit 1)", "caught: 2/4 (50.0%)", "timeouts=1"} {
		if !strings.Contains(txt, want) {
			t.Errorf("text missing %q:\n%s", want, txt)
		}
	}

	// Zero evaluated defects -> nil fraction, "0/0 (n/a)", non-nil empty arrays in JSON.
	empty := Aggregate("HEAD", "deadbeef0000", 0, nil, nil,
		map[string]CheckRun{"c": {Command: "c", ExitCode: 0, RuntimeMS: 5}},
		nil,
		[]string{"c"},
	)
	if empty.Checks[0].CaughtFraction != nil {
		t.Fatalf("empty fraction = %v, want nil", empty.Checks[0].CaughtFraction)
	}
	emptyTxt := FormatText(empty)
	if !strings.Contains(emptyTxt, "caught: 0/0 (n/a)") {
		t.Fatalf("empty text missing 0/0 (n/a):\n%s", emptyTxt)
	}
	raw, err := FormatJSON(empty)
	if err != nil {
		t.Fatalf("FormatJSON: %v", err)
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("FormatJSON missing trailing newline")
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if parsed["skipped"] == nil {
		t.Fatalf("json skipped should be [] not null: %s", raw)
	}
}
