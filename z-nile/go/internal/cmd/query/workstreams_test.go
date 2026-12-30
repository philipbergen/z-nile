package query_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func TestPathOverlapsAndTouchedModules(t *testing.T) {
	t.Parallel()
	if !query.PathOverlaps("a/b", "a/b") || !query.PathOverlaps("a/b", "a/b/c") || !query.PathOverlaps("a/b/c", "a/b") {
		t.Fatal("PathOverlaps failed positive cases")
	}
	if query.PathOverlaps("a/b", "a/bc") || query.PathOverlaps("a/bc", "a/b") {
		t.Fatal("PathOverlaps failed whole-component boundary")
	}

	doc := "# c0010\n\n### Touched modules\n- `z-nile/go/a/`\n- `z-nile/go/b.go` (notes)\n\n## Acceptance criteria\n"
	got := query.TouchedModules(doc)
	if !slices.Equal(got, []string{"z-nile/go/a", "z-nile/go/b.go"}) {
		t.Fatalf("TouchedModules = %v", got)
	}
	if got := query.TouchedModules("# c0010\n\n### Touched modules\n<!-- empty -->\n\n## Acceptance criteria\n"); got != nil {
		t.Fatalf("empty TouchedModules = %v, want nil", got)
	}
}

func TestWorkstreamsCommand(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	physDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeFileQ(t, filepath.Join(physDir, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")

	// Parallel raft with overlap + depends_on + missing touched modules warning
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "rafts", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Main\nslug: main\nissues: [c0010, c0020, c0030]\n---\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\n---\n\n### Touched modules\n- `z-nile/a`\n\n## Acceptance criteria\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0020", "c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Two\nslug: two\nraft: R0010\ndepends_on: []\n---\n\n### Touched modules\n- `z-nile/b`\n\n## Acceptance criteria\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0030", "c0030.md"),
		"---\nid: c0030\ntype: chore\ntitle: Three\nslug: three\nraft: R0010\ndepends_on: []\n---\n\n### Touched modules\n- `z-nile/a/x.go`\n\n## Acceptance criteria\n")

	c, o, e, _ := execQueryQ(physDir, nil, "workstreams", "R0010")
	if c != 0 || e != "" {
		t.Fatalf("workstreams R0010 = (%d, %q, %q)", c, o, e)
	}
	for _, want := range []string{
		"raft R0010: 3 issues",
		"c0010 wave 1",
		"c0020 wave 1",
		"c0030 wave 2 after c0010 (overlap)",
		"parallel: yes (wave 1: c0010 c0020)",
	} {
		if !strings.Contains(o, want) {
			t.Fatalf("workstreams missing %q in:\n%s", want, o)
		}
	}

	// Single-issue raft with no Touched modules prints singular "1 issue" and warning on stderr
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "rafts", "R0011", "R0011.md"),
		"---\nid: R0011\ntype: chore\ntitle: Single\nslug: single\nissues: [c0040]\n---\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0040", "c0040.md"),
		"---\nid: c0040\ntype: chore\ntitle: No touched\nslug: no-touched\nraft: R0011\ndepends_on: []\n---\n")
	c, o, e, _ = execQueryQ(physDir, nil, "workstreams", "R0011")
	if c != 0 || !strings.Contains(o, "raft R0011: 1 issue\n") || !strings.Contains(e, "warning: c0040 has no Touched modules; serialized") {
		t.Fatalf("workstreams R0011 = (%d, %q, %q)", c, o, e)
	}

	// Cycle refusal
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "rafts", "R0012", "R0012.md"),
		"---\nid: R0012\ntype: chore\ntitle: Cycle\nslug: cycle\nissues: [c0050, c0051]\n---\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0050", "c0050.md"),
		"---\nid: c0050\ntype: chore\ntitle: A\nslug: a\nraft: R0012\ndepends_on: [c0051]\n---\n\n### Touched modules\n- `z-nile/a`\n\n## Acceptance criteria\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0051", "c0051.md"),
		"---\nid: c0051\ntype: chore\ntitle: B\nslug: b\nraft: R0012\ndepends_on: [c0050]\n---\n\n### Touched modules\n- `z-nile/b`\n\n## Acceptance criteria\n")
	c, _, e, _ = execQueryQ(physDir, nil, "workstreams", "R0012")
	if c != 1 || strings.TrimSpace(e) != "dependency cycle among: c0050, c0051" {
		t.Fatalf("workstreams cycle = (%d, %q)", c, e)
	}

	// Usage / non-raft / unknown errors
	if c, _, e, _ := execQueryQ(physDir, nil, "workstreams"); c != 1 || strings.TrimSpace(e) != "usage: workstreams <R-id>" {
		t.Fatalf("workstreams no args = (%d, %q)", c, e)
	}
	if c, _, e, _ := execQueryQ(physDir, nil, "workstreams", "c0010"); c != 1 || strings.TrimSpace(e) != "c0010 is not a raft" {
		t.Fatalf("workstreams issue = (%d, %q)", c, e)
	}
	if c, _, e, _ := execQueryQ(physDir, nil, "workstreams", "R9999"); c != 1 || strings.TrimSpace(e) != "tracker workstreams: no such tracker item: R9999" {
		t.Fatalf("workstreams unknown = (%d, %q)", c, e)
	}
}

// serial: testing.AllocsPerRun requires a non-parallel test.
func TestPathOverlapsZeroAlloc(t *testing.T) {
	allocs := testing.AllocsPerRun(1000, func() {
		_ = query.PathOverlaps("z-nile/go/internal/cmd/query", "z-nile/go/internal/cmd/query/workstreams.go")
		_ = query.PathOverlaps("z-nile/go/internal/cmd/query", "z-nile/go/internal/cmd/query2")
		_ = query.PathOverlaps("a/b", "a/b")
	})
	if allocs != 0 {
		t.Fatalf("PathOverlaps allocs = %.2f; want 0", allocs)
	}
}
