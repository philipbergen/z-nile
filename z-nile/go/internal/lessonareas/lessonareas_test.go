package lessonareas

import (
	"slices"
	"strings"
	"testing"
)

func TestValidPathAndOverlap(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"AGENTS.md", "z-nile/check.sh", "z-nile/go/internal/cmd/lessons", "pickman/src"} {
		if !ValidPath(ok) {
			t.Errorf("ValidPath(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"", "/abs/path", "trailing/", "a//b", "../escape", "a/../b", ".", "./a", "has space/a", "@skill", "@item"} {
		if ValidPath(bad) {
			t.Errorf("ValidPath(%q) = true, want false", bad)
		}
	}
	if !Overlap("z-nile/go/internal/cmd/lessons/lessons.go", "z-nile/go/internal/cmd/lessons") {
		t.Error("expected whole-component prefix overlap")
	}
	if Overlap("z-nile/go/internal/cmd/lessons2", "z-nile/go/internal/cmd/lessons") {
		t.Error("unexpected partial-component overlap")
	}
	if !IsItemPath(".trackers/z-nile/issues/c0166/c0166.md") {
		t.Error("expected .trackers issue path to match")
	}
	if !IsItemPath("pickman/.tracker/rafts/done/R0010/R0010.md") {
		t.Error("expected legacy .tracker raft path to match")
	}
	if IsItemPath("z-nile/go/internal/cmd/lessons/lessons.go") {
		t.Error("unexpected non-item path match")
	}
}

func TestParseAndRejects(t *testing.T) {
	t.Parallel()
	src := strings.Join([]string{
		"# comment",
		"core: process, review, scope, sequestration",
		"mode design: z-design, zz-review",
		"mode raft: z-raft, zz-review",
		"mode final: zz-execute, zz-review",
		"skill pickman-arch: pickman/src",
		"skill: @skill",
		"gate: z-nile/check.sh",
		"tracker-item: @item",
	}, "\n")
	tbl := Parse(src)
	if len(tbl.Problems) != 0 {
		t.Fatalf("unexpected problems: %v", tbl.Problems)
	}
	if !slices.Equal(tbl.Core, []string{"process", "review", "scope", "sequestration"}) {
		t.Fatalf("Core = %v", tbl.Core)
	}
	if !slices.Equal(tbl.Exercised["design"], []string{"z-design", "zz-review"}) {
		t.Fatalf("Exercised[design] = %v", tbl.Exercised["design"])
	}
	if !slices.Equal(tbl.Skills["pickman-arch"], []string{"pickman/src"}) {
		t.Fatalf("Skills[pickman-arch] = %v", tbl.Skills["pickman-arch"])
	}
	if !slices.Equal(tbl.Areas["skill"], []string{"@skill"}) {
		t.Fatalf("Areas[skill] = %v", tbl.Areas["skill"])
	}
	if !slices.Equal(tbl.Areas["tracker-item"], []string{"@item"}) {
		t.Fatalf("Areas[tracker-item] = %v", tbl.Areas["tracker-item"])
	}

	bad := strings.Join([]string{
		"core: process",
		"core: review",
		"mode: @skill",
		"mode code: zz-execute",
		"mode stream: zz-execute",
		"mode design: z-design",
		"mode design: zz-review",
		"skill pickman-arch: pickman/src",
		"skill pickman-arch: pickman/tests",
		"gate: z-nile/check.sh",
		"gate: scripts",
		"bad-path: ../escape",
		"abs-path: /etc/passwd",
		"trail-path: z-nile/",
		"empty-seg: a//b",
	}, "\n")
	bt := Parse(bad)
	joined := strings.Join(bt.Problems, "\n")
	for _, want := range []string{
		"core is repeated",
		"mode is reserved",
		"unknown mode code",
		"unknown mode stream",
		"mode design is repeated",
		"skill pickman-arch is repeated",
		"gate is repeated",
		"path ../escape is not a repository path",
		"path /etc/passwd is not a repository path",
		"path z-nile/ is not a repository path",
		"path a//b is not a repository path",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("Parse(bad) missing %q in:\n%s", want, joined)
		}
	}
	if !slices.Equal(bt.Areas["gate"], []string{"z-nile/check.sh"}) {
		t.Errorf("duplicate gate should keep first, got %v", bt.Areas["gate"])
	}
}

func TestUnion(t *testing.T) {
	t.Parallel()
	base := Parse("core: process\nmode design: z-design\ngate: z-nile/check.sh\n")
	overlay := Parse("core: review\nmode design: zz-review\ngate: scripts\nlessons: z-nile/go/internal/cmd/lessons\n")
	u := Union(&base, &overlay)
	if !slices.Equal(u.Core, []string{"process", "review"}) {
		t.Errorf("Union Core = %v", u.Core)
	}
	if !slices.Equal(u.Exercised["design"], []string{"z-design", "zz-review"}) {
		t.Errorf("Union Exercised[design] = %v", u.Exercised["design"])
	}
	if !slices.Equal(u.Areas["gate"], []string{"z-nile/check.sh", "scripts"}) {
		t.Errorf("Union Areas[gate] = %v", u.Areas["gate"])
	}
	if !slices.Equal(u.Areas["lessons"], []string{"z-nile/go/internal/cmd/lessons"}) {
		t.Errorf("Union Areas[lessons] = %v", u.Areas["lessons"])
	}
}
