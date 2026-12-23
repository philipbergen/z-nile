package obsolescence_test

import (
	"reflect"
	"strings"
	"testing"

	"znile/internal/obsolescence"
)

func TestParseDiffTree(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		"",
		"   ",
		"A\t./z-nile/go/internal/a.go/",
		"M\tz-nile\\go\\internal\\b.go",
		"T\tz-nile/go/internal/c.go",
		"D\tz-nile/engine/old.luau",
		"R092\t./z-nile/go/old.go\t./z-nile/go/new.go",
		"R100\t.trackers/z-nile/issues/f0001/f0001.md\t.trackers/z-nile/issues/done/f0001/f0001.md",
		"D\t.trackers/z-nile/issues/active/f0010/f0010.md",
		"M\t./.trackers/pickman/issues/c0001/c0001.md",
		"A\tz-nile/go/old2.go",
	}, "\n")

	got := obsolescence.ParseDiffTree(raw)
	want := []obsolescence.ChangedFile{
		{Status: obsolescence.StatusAdded, Path: "z-nile/go/internal/a.go"},
		{Status: obsolescence.StatusModified, Path: "z-nile/go/internal/b.go"},
		{Status: obsolescence.StatusModified, Path: "z-nile/go/internal/c.go"},
		{Status: obsolescence.StatusDeleted, Path: "z-nile/engine/old.luau"},
		{Status: obsolescence.StatusRenamed, Path: "z-nile/go/old.go", NewPath: "z-nile/go/new.go"},
		{Status: obsolescence.StatusAdded, Path: "z-nile/go/old2.go"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseDiffTree = %+v, want %+v", got, want)
	}
}

func TestParseSupersedes(t *testing.T) {
	t.Parallel()

	doc := strings.Join([]string{
		"---",
		"id: f0100",
		"---",
		"",
		"Supersedes: c0205, c0201 c0205",
		"```md",
		"Supersedes: c0299",
		"```",
		"~~~",
		"Supersedes: c0298",
		"~~~",
		"supersedes: d0010, f0020",
		"Not a line: Supersedes: c0297",
	}, "\n")

	got := obsolescence.ParseSupersedes(doc)
	want := []string{"c0201", "c0205", "d0010", "f0020"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseSupersedes = %v, want %v", got, want)
	}
}

func TestExtractBodyPaths(t *testing.T) {
	t.Parallel()

	body := strings.Join([]string{
		"Touches `z-nile/go/internal/a.go` and `./z-nile/go/internal/b.go`.",
		"Duplicates `z-nile/go/internal/a.go`.",
		"Ignores dir `z-nile/go/internal/dir` and bare `README`.",
		"Ignores URL `https://example.com/foo/bar.go`.",
		"Ignores tracker `.trackers/z-nile/issues/c0001/c0001.md`.",
		"Ignores placeholders `z-nile/go/*.go`, `z-nile/go/<id>.go`, `z-nile/go/foo bar.go`.",
		"```",
		"`z-nile/go/internal/fenced_backtick.go`",
		"```",
		"~~~",
		"`z-nile/go/internal/fenced_tilde.go`",
		"~~~",
	}, "\n")

	got := obsolescence.ExtractBodyPaths(body)
	want := []string{"z-nile/go/internal/a.go", "z-nile/go/internal/b.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractBodyPaths = %v, want %v", got, want)
	}
}

func TestNormalizeTitle(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want string
	}{
		{"Obsolescence Sweep Engine", "obsolescence sweep engine"},
		{"obsolescence: sweep-engine!", "obsolescence sweep engine"},
		{"  Fix   BUG #12  ", "fix bug 12"},
		{"---", ""},
	}
	for _, tc := range cases {
		if got := obsolescence.NormalizeTitle(tc.in); got != tc.want {
			t.Errorf("NormalizeTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsGenericTarget(t *testing.T) {
	t.Parallel()

	generics := []string{
		".trackers/z-nile/issues/c0001/c0001.md",
		"AGENTS.md",
		"CLAUDE.md",
		"README.md",
		"taste.md",
		"go.mod",
		"go.sum",
		"z-nile/projects.toml",
		"z-nile/settings.toml",
		"z-nile/check.sh",
		"z-nile/go/cmd/zn/commands.go",
		"z-nile/skills/z-design/SKILL.md",
		"arcade/architecture.md",
		"pickman/game-design.md",
	}
	for _, p := range generics {
		if !obsolescence.IsGenericTarget(p) {
			t.Errorf("IsGenericTarget(%q) = false, want true", p)
		}
	}

	specifics := []string{
		"z-nile/go/internal/obsolescence/obsolescence.go",
		"pickman/src/server/Main.server.luau",
		"z-nile/skills/z-design/README.md",
	}
	for _, p := range specifics {
		if obsolescence.IsGenericTarget(p) {
			t.Errorf("IsGenericTarget(%q) = true, want false", p)
		}
	}
}

func TestScanEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("sorts landed IDs and candidates ascending", func(t *testing.T) {
		t.Parallel()
		r := obsolescence.Scan(obsolescence.Input{
			RaftID:    "R0200",
			LandedIDs: []string{"f0202", "f0201"},
			LandedSupersede: map[string][]string{
				"f0201": {"c0302", "c0301"},
			},
			Tickets: []obsolescence.BacklogTicket{
				{ID: "c0302", Title: "Second", State: "backlog", Status: "new-a-b-c"},
				{ID: "c0301", Title: "First", State: "backlog", Status: "new-a-b-c"},
			},
		})
		if !reflect.DeepEqual(r.LandedIDs, []string{"f0201", "f0202"}) {
			t.Fatalf("LandedIDs = %v, want [f0201 f0202]", r.LandedIDs)
		}
		if len(r.Candidates) != 2 || r.Candidates[0].ID != "c0301" || r.Candidates[1].ID != "c0302" {
			t.Fatalf("Candidates = %+v, want c0301 then c0302", r.Candidates)
		}
	})

	t.Run("duplicate title boundary 7 vs 8 chars", func(t *testing.T) {
		t.Parallel()
		r := obsolescence.Scan(obsolescence.Input{
			RaftID:    "R0200",
			LandedIDs: []string{"f0200"},
			LandedTitles: map[string]string{
				"f0200": "abcdefg",  // 7 chars
				"f0201": "abcdefgh", // 8 chars
			},
			Tickets: []obsolescence.BacklogTicket{
				{ID: "c0301", Title: "abcdefg", State: "backlog", Status: "new-a-b-c"},
				{ID: "c0302", Title: "abcdefgh", State: "backlog", Status: "new-a-b-c"},
			},
		})
		if len(r.Candidates) != 1 || r.Candidates[0].ID != "c0302" || r.Candidates[0].Kind != obsolescence.KindDuplicateTitle {
			t.Fatalf("Candidates = %+v, want only c0302 duplicate-title", r.Candidates)
		}
	})

	t.Run("nil TreeHasPrefix skips directory deletion match", func(t *testing.T) {
		t.Parallel()
		r := obsolescence.Scan(obsolescence.Input{
			RaftID:    "R0200",
			LandedIDs: []string{"f0200"},
			Changes: []obsolescence.ChangedFile{
				{Status: obsolescence.StatusDeleted, Path: "z-nile/go/internal/dead/only.go"},
			},
			TreeHasPrefix: nil,
			Tickets: []obsolescence.BacklogTicket{
				{ID: "c0301", Title: "Dir ref", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/dead"}},
			},
		})
		if len(r.Candidates) != 0 {
			t.Fatalf("Candidates = %+v, want none when TreeHasPrefix is nil", r.Candidates)
		}
	})

	t.Run("targets-covered single modified vs single added", func(t *testing.T) {
		t.Parallel()
		r := obsolescence.Scan(obsolescence.Input{
			RaftID:    "R0200",
			LandedIDs: []string{"f0200"},
			Changes: []obsolescence.ChangedFile{
				{Status: obsolescence.StatusAdded, Path: "z-nile/go/internal/one/add.go"},
				{Status: obsolescence.StatusModified, Path: "z-nile/go/internal/one/mod.go"},
			},
			Tickets: []obsolescence.BacklogTicket{
				{ID: "c0301", Title: "Single added", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/one/add.go"}},
				{ID: "c0302", Title: "Single modified", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/one/mod.go"}},
				{ID: "c0303", Title: "Duplicate added", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/one/add.go", "./z-nile/go/internal/one/add.go"}},
				{ID: "c0304", Title: "Added plus modified", State: "backlog", Status: "new-a-b-c", Touched: []string{"z-nile/go/internal/one/add.go", "z-nile/go/internal/one/mod.go"}},
			},
		})
		got := make([]string, len(r.Candidates))
		for i, c := range r.Candidates {
			got[i] = c.ID
		}
		want := []string{"c0301", "c0303", "c0304"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Candidates = %v, want %v (full=%+v)", got, want, r.Candidates)
		}
	})
}

func TestMergePRSection(t *testing.T) {
	t.Parallel()

	sec := "## Obsolescence sweep\n\nNew content.\n"
	existing := "Intro.\n\n## Obsolescence sweep\n\nOld content.\n\n## Notes\n\nKeep me.\n"
	if got := obsolescence.MergePRSection(existing, "   \n  "); got != existing {
		t.Errorf("whitespace section mutated existing: %q", got)
	}
	got := obsolescence.MergePRSection(existing, sec)
	if strings.Contains(got, "Old content.") {
		t.Errorf("old section not replaced:\n%s", got)
	}
	if !strings.Contains(got, "New content.") || !strings.Contains(got, "## Notes") || !strings.Contains(got, "Keep me.") {
		t.Errorf("replacement damaged surrounding sections:\n%s", got)
	}
	if strings.Count(got, "## Obsolescence sweep") != 1 {
		t.Errorf("expected single heading, got:\n%s", got)
	}
}
