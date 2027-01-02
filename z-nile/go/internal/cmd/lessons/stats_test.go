package lessons

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/lessonareas"
	"znile/internal/projects"
)

func TestClassifyEffectiveness(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		catch   int
		defects int
		want    EffectivenessStatus
	}{
		{name: "unused when both zero", catch: 0, defects: 0, want: StatusUnused},
		{name: "active below graduation threshold", catch: 1, defects: 0, want: StatusActive},
		{name: "active at four citations", catch: 4, defects: 0, want: StatusActive},
		{name: "graduate-candidate at five citations", catch: 5, defects: 0, want: StatusGraduateCandidate},
		{name: "graduate-candidate above five citations", catch: 9, defects: 0, want: StatusGraduateCandidate},
		{name: "ineffective with zero citations and one defect", catch: 0, defects: 1, want: StatusIneffective},
		{name: "ineffective beats graduate-candidate when defects positive", catch: 6, defects: 1, want: StatusIneffective},
		{name: "ineffective with multiple defects", catch: 2, defects: 3, want: StatusIneffective},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ClassifyEffectiveness(tc.catch, tc.defects); got != tc.want {
				t.Fatalf("ClassifyEffectiveness(%d, %d) = %q, want %q", tc.catch, tc.defects, got, tc.want)
			}
		})
	}
}

func TestHasPathMetadata(t *testing.T) {
	t.Parallel()
	areas := &lessonareas.Table{
		Areas: map[string][]string{
			"engine":   {"z-nile/go/internal/cmd/lessons"},
			"meta":     {"@skill", "@item"},
			"mixed":    {"@skill", "z-nile/lib"},
			"itemonly": {"@item"},
		},
	}
	cases := []struct {
		name  string
		l     Lesson
		areas *lessonareas.Table
		want  bool
	}{
		{name: "explicit paths without areas", l: Lesson{Paths: []string{"z-nile/go"}}, areas: nil, want: true},
		{name: "no paths and nil areas", l: Lesson{Tags: []string{"engine"}}, areas: nil, want: false},
		{name: "tag mapped to concrete path", l: Lesson{Tags: []string{"engine"}}, areas: areas, want: true},
		{name: "tag mapped only to skill and item sentinels", l: Lesson{Tags: []string{"meta"}}, areas: areas, want: false},
		{name: "tag mapped only to item sentinel", l: Lesson{Tags: []string{"itemonly"}}, areas: areas, want: false},
		{name: "tag mapped to sentinel plus concrete path", l: Lesson{Tags: []string{"mixed"}}, areas: areas, want: true},
		{name: "unmapped tag", l: Lesson{Tags: []string{"unknown"}}, areas: areas, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := HasPathMetadata(tc.l, tc.areas); got != tc.want {
				t.Fatalf("HasPathMetadata() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMatchesDefect(t *testing.T) {
	t.Parallel()
	areas := &lessonareas.Table{
		Areas: map[string][]string{
			"engine":   {"z-nile/go/internal/cmd/lessons"},
			"meta":     {"@skill"},
			"approval": {"@item", "z-nile/go/internal/cmd/approve"},
		},
	}
	cases := []struct {
		name   string
		l      Lesson
		defect DefectFact
		areas  *lessonareas.Table
		want   bool
	}{
		{
			name:   "empty touched modules never matches",
			l:      Lesson{Paths: []string{"z-nile/go"}},
			defect: DefectFact{ID: "d0001", Created: "2026-12-01"},
			areas:  areas,
			want:   false,
		},
		{
			name:   "no path metadata never matches",
			l:      Lesson{Skill: "zz-arch", Tags: []string{"meta"}},
			defect: DefectFact{ID: "d0002", Created: "2026-12-01", Touched: []string{"z-nile/skills/zz-arch/SKILL.md"}},
			areas:  areas,
			want:   false,
		},
		{
			name:   "explicit path overlap matches",
			l:      Lesson{Paths: []string{"z-nile/go/cmd/zn/main.go"}},
			defect: DefectFact{ID: "d0003", Created: "2026-12-01", Touched: []string{"z-nile/go/cmd/zn/main.go"}},
			areas:  areas,
			want:   true,
		},
		{
			name:   "explicit path non-overlap does not match",
			l:      Lesson{Paths: []string{"z-nile/go/cmd/zn/main.go"}},
			defect: DefectFact{ID: "d0004", Created: "2026-12-01", Touched: []string{"z-nile/go/internal/cmd/lessons/lessons.go"}},
			areas:  areas,
			want:   false,
		},
		{
			name:   "area tag matches touched path",
			l:      Lesson{Tags: []string{"engine"}},
			defect: DefectFact{ID: "d0005", Created: "2026-12-01", Touched: []string{"z-nile/go/internal/cmd/lessons/stats.go"}},
			areas:  areas,
			want:   true,
		},
		{
			name:   "item sentinel does not match acceptance path on unrelated defect",
			l:      Lesson{Tags: []string{"approval"}},
			defect: DefectFact{ID: "d0696", Created: "2026-12-01", Touched: []string{"z-nile/go/internal/cmd/audit/audit.go", ".trackers/z-nile/issues/d0696/acceptance/a_test.go"}},
			areas:  areas,
			want:   false,
		},
		{
			name:   "approval tag matches concrete code path alongside acceptance path",
			l:      Lesson{Tags: []string{"approval"}},
			defect: DefectFact{ID: "d0814", Created: "2026-12-01", Touched: []string{"z-nile/go/internal/cmd/approve/approve.go", ".trackers/z-nile/issues/d0814/acceptance/a_test.go"}},
			areas:  areas,
			want:   true,
		},
		{
			name:   "explicit paths take precedence over matching tags",
			l:      Lesson{Paths: []string{"z-nile/go/cmd/zn/main.go"}, Tags: []string{"engine"}},
			defect: DefectFact{ID: "d0815", Created: "2026-12-01", Touched: []string{"z-nile/go/internal/cmd/lessons/stats.go"}},
			areas:  areas,
			want:   false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := MatchesDefect(tc.l, tc.defect, tc.areas); got != tc.want {
				t.Fatalf("MatchesDefect() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestComputeEffectiveness(t *testing.T) {
	t.Parallel()
	areas := &lessonareas.Table{
		Areas: map[string][]string{
			"engine":   {"z-nile/go/internal/cmd/lessons"},
			"meta":     {"@skill"},
			"approval": {"@item", "z-nile/go/internal/cmd/approve"},
		},
	}
	facts := []LessonFact{
		{
			ID:              "zz-arch/unused-b",
			FirstCommitDate: "2026-11-10",
			Lesson:          Lesson{ID: "zz-arch/unused-b", Paths: []string{"z-nile/lib/unused"}},
		},
		{
			ID:              "zz-arch/unused-a",
			FirstCommitDate: "2026-11-10",
			Lesson:          Lesson{ID: "zz-arch/unused-a", Tags: []string{"meta"}},
		},
		{
			ID:              "zz-arch/active-low",
			FirstCommitDate: "2026-11-10",
			Lesson:          Lesson{ID: "zz-arch/active-low", Paths: []string{"z-nile/lib/active"}},
		},
		{
			ID:              "zz-arch/active-high",
			FirstCommitDate: "2026-11-10",
			Lesson:          Lesson{ID: "zz-arch/active-high", Paths: []string{"z-nile/lib/active2"}},
		},
		{
			ID:              "zz-arch/grad",
			FirstCommitDate: "2026-11-10",
			Lesson:          Lesson{ID: "zz-arch/grad", Paths: []string{"z-nile/lib/grad"}},
		},
		{
			ID:              "zz-arch/ineff-one",
			FirstCommitDate: "2026-11-10",
			Lesson:          Lesson{ID: "zz-arch/ineff-one", Paths: []string{"z-nile/go/cmd/zn/main.go"}},
		},
		{
			ID:              "zz-arch/ineff-two",
			FirstCommitDate: "2026-11-10",
			Lesson:          Lesson{ID: "zz-arch/ineff-two", Tags: []string{"engine"}},
		},
		{
			ID:              "zz-arch/no-date",
			FirstCommitDate: "",
			Lesson:          Lesson{ID: "zz-arch/no-date", Tags: []string{"engine"}},
		},
	}
	sources := map[string][]string{
		"zz-arch/grad": {
			"c0001 design-review-001 F1",
			"c0001 design-review-001 F2", // duplicate item must count once
			"c0002 note a",
			"c0003 note b",
			"c0004 note c",
			"c0005 note d",
		},
		"zz-arch/active-low":  {"c0001 note a"},
		"zz-arch/active-high": {"c0001 note a", "c0002 note b", "c0003 note c"},
		"zz-arch/ineff-one":   {"c0001 note a", "c0002 note b"},
		"zz-arch/ineff-two":   {"c0001 note a"},
	}
	defects := []DefectFact{
		// Earlier than lesson: must not count.
		{ID: "d0001", Created: "2026-11-09", Touched: []string{"z-nile/go/cmd/zn/main.go", "z-nile/go/internal/cmd/lessons/lessons.go"}},
		// Same day as lesson: must not count (strictly after).
		{ID: "d0002", Created: "2026-11-10", Touched: []string{"z-nile/go/cmd/zn/main.go", "z-nile/go/internal/cmd/lessons/lessons.go"}},
		// Strictly after: counts for ineff-one and ineff-two (not no-date).
		{ID: "d0003", Created: "2026-11-11", Touched: []string{"z-nile/go/cmd/zn/main.go", "z-nile/go/internal/cmd/lessons/lessons.go"}},
		// Strictly after: counts second defect for ineff-two only.
		{ID: "d0004", Created: "2026-11-12", Touched: []string{"z-nile/go/internal/cmd/lessons/stats.go"}},
		// Strictly after, no touched modules: must not count.
		{ID: "d0005", Created: "2026-11-13", Touched: nil},
		// Invalid date: must not count.
		{ID: "d0006", Created: "not-a-date", Touched: []string{"z-nile/go/cmd/zn/main.go"}},
	}

	got := ComputeEffectiveness(facts, sources, defects, areas)
	want := []EffectivenessRow{
		{LessonID: "zz-arch/ineff-two", CatchCitations: 1, PostLessonDefects: 2, Status: StatusIneffective},
		{LessonID: "zz-arch/ineff-one", CatchCitations: 2, PostLessonDefects: 1, Status: StatusIneffective},
		{LessonID: "zz-arch/grad", CatchCitations: 5, PostLessonDefects: 0, Status: StatusGraduateCandidate},
		{LessonID: "zz-arch/active-high", CatchCitations: 3, PostLessonDefects: 0, Status: StatusActive},
		{LessonID: "zz-arch/active-low", CatchCitations: 1, PostLessonDefects: 0, Status: StatusActive},
		{LessonID: "zz-arch/no-date", CatchCitations: 0, PostLessonDefects: 0, Status: StatusUnused},
		{LessonID: "zz-arch/unused-a", CatchCitations: 0, PostLessonDefects: 0, Status: StatusUnused},
		{LessonID: "zz-arch/unused-b", CatchCitations: 0, PostLessonDefects: 0, Status: StatusUnused},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d rows %+v, want %d rows %+v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestRenderEffectiveness(t *testing.T) {
	t.Parallel()
	if got := RenderEffectiveness(nil); got != "lesson_id\tcatch_citations\tpost_lesson_defects\tstatus\n" {
		t.Fatalf("empty render = %q", got)
	}
	rows := []EffectivenessRow{
		{LessonID: "zz-arch/ineff", CatchCitations: 2, PostLessonDefects: 1, Status: StatusIneffective},
		{LessonID: "zz-arch/grad", CatchCitations: 5, PostLessonDefects: 0, Status: StatusGraduateCandidate},
	}
	got := RenderEffectiveness(rows)
	want := strings.Join([]string{
		"lesson_id\tcatch_citations\tpost_lesson_defects\tstatus",
		"zz-arch/ineff\t2\t1\tineffective",
		"zz-arch/grad\t5\t0\tgraduate-candidate",
		"",
	}, "\n")
	if got != want {
		t.Fatalf("render =\n%s\nwant:\n%s", got, want)
	}
}

func TestParseCommittedPaths(t *testing.T) {
	t.Parallel()
	bases := []string{"z-nile/skills", "pickman/skills"}
	if sk, sl, ok := parseCommittedLessonPath("z-nile/skills/zz-arch/lessons/pure-logic.md", bases); !ok || sk != "zz-arch" || sl != "pure-logic" {
		t.Fatalf("valid lesson path = (%q, %q, %v)", sk, sl, ok)
	}
	for _, bad := range []string{
		"z-nile/skills/zz-arch/lessons/.hidden.md",
		"z-nile/skills/zz-arch/lessons/nested/note.md",
		"z-nile/skills/zz-arch/lessons/readme.txt",
		"other/skills/zz-arch/lessons/pure-logic.md",
	} {
		if _, _, ok := parseCommittedLessonPath(bad, bases); ok {
			t.Errorf("parseCommittedLessonPath(%q) = ok, want false", bad)
		}
	}

	roots := []string{".trackers/z-nile", ".trackers/pickman"}
	for _, tc := range []struct {
		path   string
		wantID string
		wantOK bool
	}{
		{".trackers/z-nile/issues/c0517/harvest.md", "c0517", true},
		{".trackers/z-nile/issues/active/c0517/harvest.md", "c0517", true},
		{".trackers/z-nile/issues/done/d0010/harvest.md", "d0010", true},
		{".trackers/z-nile/issues/retired/f0010/harvest.md", "f0010", true},
		{".trackers/pickman/rafts/done/R0001/harvest.md", "R0001", true},
		{".trackers/z-nile/issues/other/c0517/harvest.md", "", false},
		{".trackers/z-nile/issues/done/c0517/notes.md", "", false},
	} {
		id, ok := parseCommittedHarvestPath(tc.path, roots)
		if ok != tc.wantOK || id != tc.wantID {
			t.Errorf("parseCommittedHarvestPath(%q) = (%q, %v), want (%q, %v)", tc.path, id, ok, tc.wantID, tc.wantOK)
		}
	}

	projs := []projects.Project{
		{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"},
		{Name: "pickman", Root: ".trackers/pickman", Home: "pickman"},
	}
	if p, id, ok := parseCommittedShippedDefectPath(".trackers/pickman/issues/done/d0123/d0123.md", projs); !ok || p.Name != "pickman" || id != "d0123" {
		t.Fatalf("valid defect path = (%q, %q, %v)", p.Name, id, ok)
	}
	for _, bad := range []string{
		".trackers/z-nile/issues/done/f0123/f0123.md",
		".trackers/z-nile/issues/active/d0123/d0123.md",
		".trackers/z-nile/issues/done/d0123/other.md",
		".trackers/z-nile/issues/done/d0123/sub/d0123.md",
	} {
		if _, _, ok := parseCommittedShippedDefectPath(bad, projs); ok {
			t.Errorf("parseCommittedShippedDefectPath(%q) = ok, want false", bad)
		}
	}
}

func writeStatsFixtureFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	full := filepath.Join(repo, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func commitStatsFixtureAt(t *testing.T, repo string, baseEnv []string, isoDate, msg string) {
	t.Helper()
	env := append([]string(nil), baseEnv...)
	env = append(env, "GIT_AUTHOR_DATE="+isoDate, "GIT_COMMITTER_DATE="+isoDate)
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-q", "-m", msg)
}

func TestLookupFirstCommitDatesRenamedLesson(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	env := gittest.Env(t)
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")

	lessonBody := strings.Join([]string{
		"---",
		"title: confirm landed before removing",
		"when: build",
		"tags: [land]",
		"paths: [z-nile/go/internal/cmd/done]",
		"check: did it land?",
		"---",
		"",
		"# Confirm landed before removing",
		"Check that the target commit landed before removing a branch.",
		"",
	}, "\n")
	writeStatsFixtureFile(t, repo, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeStatsFixtureFile(t, repo, ".claude/skills/z-ticket/lessons/confirm-landed.md", lessonBody)
	commitStatsFixtureAt(t, repo, env, "2026-10-25T12:00:00Z", "add legacy lesson")

	// Rename across skill folders on 2026-11-23.
	if err := os.MkdirAll(filepath.Join(repo, "z-nile/skills/z-idea/lessons"), 0o755); err != nil {
		t.Fatalf("mkdir rename target: %v", err)
	}
	gittest.Run(t, repo, env, "mv", ".claude/skills/z-ticket/lessons/confirm-landed.md", "z-nile/skills/z-idea/lessons/confirm-landed.md")
	commitStatsFixtureAt(t, repo, env, "2026-11-23T12:00:00Z", "rename lesson into z-nile/skills/z-idea")

	// Add a shipped defect created 2026-11-10 (strictly after 2026-10-25, before 2026-11-23).
	writeStatsFixtureFile(t, repo, ".trackers/z-nile/issues/done/d0500/d0500.md", strings.Join([]string{
		"---",
		"id: d0500",
		"type: defect",
		"created: 2026-11-10",
		"---",
		"",
		"# d0500: Done bug",
		"",
		"### Touched modules",
		"- `z-nile/go/internal/cmd/done/done.go`",
		"",
	}, "\n"))
	commitStatsFixtureAt(t, repo, env, "2026-11-24T12:00:00Z", "add shipped defect")

	facts, sources, defects, areas, err := loadCommittedStats(context.Background(), repo, env)
	if err != nil {
		t.Fatalf("loadCommittedStats: %v", err)
	}
	if len(facts) != 1 {
		t.Fatalf("got %d facts, want 1", len(facts))
	}
	if facts[0].FirstCommitDate != "2026-10-25" {
		t.Fatalf("FirstCommitDate = %q, want 2026-10-25 (original creation date, not rename date)", facts[0].FirstCommitDate)
	}
	rows := ComputeEffectiveness(facts, sources, defects, areas)
	if len(rows) != 1 || rows[0].PostLessonDefects != 1 || rows[0].Status != StatusIneffective {
		t.Fatalf("rows = %+v, want 1 ineffective row with PostLessonDefects=1", rows)
	}
}

func TestLoadCommittedStatsEdgeCases(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	env := gittest.Env(t)
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")

	writeStatsFixtureFile(t, repo, "z-nile/projects.toml", strings.Join([]string{
		"[[project]]",
		"name = \"z-nile\"",
		"root = \".trackers/z-nile\"",
		"",
		"[[project]]",
		"name = \"pickman\"",
		"root = \".trackers/pickman\"",
		"",
	}, "\n"))
	// Intentionally omit z-nile/lesson-areas.md to verify nil-areas fallback.
	writeStatsFixtureFile(t, repo, "z-nile/skills/zz-arch/lessons/shipped-check.md", strings.Join([]string{
		"---",
		"title: check shipped defects",
		"when: build",
		"tags: [audit]",
		"paths: [z-nile/go/internal/cmd/audit]",
		"check: did audit run?",
		"---",
		"",
		"# Shipped check",
		"",
	}, "\n"))
	writeStatsFixtureFile(t, repo, "pickman/skills/pickman-arch/lessons/server-guard.md", strings.Join([]string{
		"---",
		"title: server guard",
		"when: build",
		"tags: [server]",
		"paths: [pickman/src/Server]",
		"check: did server check?",
		"---",
		"",
		"# Server guard",
		"",
	}, "\n"))
	commitStatsFixtureAt(t, repo, env, "2026-11-01T12:00:00Z", "seed lessons")

	// 1. Owner-ruled shipped: no defect (must NOT be counted).
	writeStatsFixtureFile(t, repo, ".trackers/z-nile/issues/done/d0415/d0415.md", strings.Join([]string{
		"---",
		"id: d0415",
		"type: defect",
		"created: 2026-11-18",
		"shipped: no",
		"---",
		"",
		"# d0415: Not built yet",
		"",
		"- Ruled (user, 2026-11-24), shipped: no: \"not built yet\"",
		"",
		"### Touched modules",
		"- `z-nile/go/internal/cmd/audit/audit.go`",
		"",
	}, "\n"))
	// 2. Unhonoured shipped: no defect (Ruled line inside code fence -> MUST still be counted).
	writeStatsFixtureFile(t, repo, ".trackers/z-nile/issues/done/d0416/d0416.md", strings.Join([]string{
		"---",
		"id: d0416",
		"type: defect",
		"created: 2026-11-19",
		"shipped: no",
		"---",
		"",
		"# d0416: Unhonoured shipped no",
		"",
		"```",
		"- Ruled (user, 2026-11-24), shipped: no: \"fenced does not count\"",
		"```",
		"",
		"### Touched modules",
		"- `z-nile/go/internal/cmd/audit/audit.go`",
		"",
	}, "\n"))
	// 3. Non-root project (pickman) defect with home-relative Touched modules.
	writeStatsFixtureFile(t, repo, ".trackers/pickman/issues/done/d0417/d0417.md", strings.Join([]string{
		"---",
		"id: d0417",
		"type: defect",
		"created: 2026-11-20",
		"---",
		"",
		"# d0417: Pickman server defect",
		"",
		"### Touched modules",
		"- `src/Server/Foo.luau`",
		"",
	}, "\n"))
	commitStatsFixtureAt(t, repo, env, "2026-11-25T12:00:00Z", "seed defects")

	facts, sources, defects, areas, err := loadCommittedStats(context.Background(), repo, env)
	if err != nil {
		t.Fatalf("loadCommittedStats: %v", err)
	}
	if areas != nil {
		t.Fatalf("expected nil areas when z-nile/lesson-areas.md is absent, got %+v", areas)
	}
	rows := ComputeEffectiveness(facts, sources, defects, areas)
	byID := make(map[string]EffectivenessRow, len(rows))
	for _, r := range rows {
		byID[r.LessonID] = r
	}
	if r := byID["zz-arch/shipped-check"]; r.PostLessonDefects != 1 || r.Status != StatusIneffective {
		t.Fatalf("zz-arch/shipped-check = %+v, want PostLessonDefects=1 (d0416 only, d0415 excluded)", r)
	}
	if r := byID["pickman-arch/server-guard"]; r.PostLessonDefects != 1 || r.Status != StatusIneffective {
		t.Fatalf("pickman-arch/server-guard = %+v, want PostLessonDefects=1 (pickman home-relative normalization)", r)
	}
}
