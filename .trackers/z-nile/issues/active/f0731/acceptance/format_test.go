package obsolescence_test

import (
	"reflect"
	"strings"
	"testing"

	"znile/internal/obsolescence"
)

func TestF0731Format(t *testing.T) {
	t.Parallel()

	rawDiff := strings.Join([]string{
		"A\tz-nile/go/internal/a.go",
		"M\tz-nile/go/internal/b.go",
		"D\tz-nile/engine/old.luau",
		"R092\tz-nile/go/old.go\tz-nile/go/new.go",
		"D\t.trackers/z-nile/issues/active/f0010/f0010.md",
		"",
	}, "\n")
	gotChanges := obsolescence.ParseDiffTree(rawDiff)
	wantChanges := []obsolescence.ChangedFile{
		{Status: obsolescence.StatusAdded, Path: "z-nile/go/internal/a.go"},
		{Status: obsolescence.StatusModified, Path: "z-nile/go/internal/b.go"},
		{Status: obsolescence.StatusDeleted, Path: "z-nile/engine/old.luau"},
		{Status: obsolescence.StatusRenamed, Path: "z-nile/go/old.go", NewPath: "z-nile/go/new.go"},
	}
	if !reflect.DeepEqual(gotChanges, wantChanges) {
		t.Fatalf("ParseDiffTree = %+v, want %+v", gotChanges, wantChanges)
	}

	empty := obsolescence.Report{RaftID: "R0100", LandedIDs: []string{"f0100"}}
	if got := obsolescence.FormatStdout(empty); got != "" {
		t.Errorf("empty FormatStdout = %q, want empty", got)
	}
	if got := obsolescence.FormatPRSection(empty); got != "" {
		t.Errorf("empty FormatPRSection = %q, want empty", got)
	}
	if got := obsolescence.MergePRSection("## Theme\n\nKeep me.\n", ""); got != "## Theme\n\nKeep me.\n" {
		t.Errorf("MergePRSection with empty section mutated body: %q", got)
	}

	report := obsolescence.Report{
		RaftID:    "R0100",
		LandedIDs: []string{"f0100"},
		Candidates: []obsolescence.Candidate{
			{
				ID:     "c0210",
				Title:  "Old | title\nline2",
				Kind:   obsolescence.KindTargetDeleted,
				Reason: "target file z-nile/engine/old.luau deleted by R0100 (f0100)",
			},
		},
	}

	stdout := obsolescence.FormatStdout(report)
	for _, want := range []string{"obsolescence-sweep:", "R0100", "no backlog tickets modified", "c0210", "target-deleted", "proposed close reason:"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("FormatStdout missing %q in:\n%s", want, stdout)
		}
	}

	sec := obsolescence.FormatPRSection(report)
	for _, want := range []string{"## Obsolescence sweep", "| Ticket | Signal | Title | Proposed close reason |", "`c0210`", "`target-deleted`", `Old \| title line2`} {
		if !strings.Contains(sec, want) {
			t.Errorf("FormatPRSection missing %q in:\n%s", want, sec)
		}
	}

	baseBody := "Raft **R0100**: Demo\n\n## Theme\n\nKeep theme.\n"
	once := obsolescence.MergePRSection(baseBody, sec)
	if !strings.Contains(once, "## Theme") || !strings.Contains(once, "## Obsolescence sweep") {
		t.Fatalf("MergePRSection append lost sections:\n%s", once)
	}
	twice := obsolescence.MergePRSection(once+"\n## Footer\n\nKeep footer.\n", sec)
	if strings.Count(twice, "## Obsolescence sweep") != 1 || !strings.Contains(twice, "## Footer") || !strings.Contains(twice, "## Theme") {
		t.Fatalf("MergePRSection replace was not idempotent:\n%s", twice)
	}
}
