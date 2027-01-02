package watchmap

import (
	"slices"
	"testing"

	"znile/internal/projects"
)

func TestGameHomesAndSuiteOf(t *testing.T) {
	t.Parallel()
	homes := GameHomes()
	if !slices.IsSorted(homes) {
		t.Fatalf("GameHomes not sorted: %v", homes)
	}
	for _, g := range []string{"arcade", "artillery", "asteroids", "invaders", "pickman", "portal", "snake"} {
		if !slices.Contains(homes, g) {
			t.Errorf("GameHomes() = %v, missing %s", homes, g)
		}
		if got := SuiteOf(g); got != SuiteGame {
			t.Errorf("SuiteOf(%q) = %q, want %q", g, got, SuiteGame)
		}
	}
	for _, h := range []string{"z-nile", "other-tool", ""} {
		if got := SuiteOf(h); got != SuiteHarness {
			t.Errorf("SuiteOf(%q) = %q, want %q", h, got, SuiteHarness)
		}
	}
}

func TestSuiteProjects(t *testing.T) {
	t.Parallel()
	names := []string{"pickman", "z-nile", "arcade", "snake"}

	gotAll, err := SuiteProjects(names, "all")
	if err != nil || !slices.Equal(gotAll, names) {
		t.Errorf("SuiteProjects(all) = %v, %v; want %v", gotAll, err, names)
	}
	gotGame, err := SuiteProjects(names, "game")
	if err != nil || !slices.Equal(gotGame, []string{"pickman", "arcade", "snake"}) {
		t.Errorf("SuiteProjects(game) = %v, %v; want [pickman arcade snake]", gotGame, err)
	}
	gotHarness, err := SuiteProjects(names, "harness")
	if err != nil || !slices.Equal(gotHarness, []string{"z-nile"}) {
		t.Errorf("SuiteProjects(harness) = %v, %v; want [z-nile]", gotHarness, err)
	}
	if _, err := SuiteProjects(names, "bogus"); err == nil {
		t.Errorf("SuiteProjects(bogus) succeeded, want error")
	}
}

func TestChangedSuites(t *testing.T) {
	t.Parallel()
	reg := projects.Registry{
		Projects: []projects.Project{
			{Name: "pickman", Home: "pickman", Root: ".trackers/pickman"},
			{Name: "z-nile", Home: "z-nile", Root: ".trackers/z-nile"},
			{Name: "arcade", Home: "arcade", Root: ".trackers/arcade"},
		},
	}
	rules := BuildRules(reg, nil)

	cases := []struct {
		name    string
		changed []string
		want    []Suite
	}{
		{"empty", nil, nil},
		{"tracker only", []string{".trackers/z-nile/issues/c0083/c0083.md", ".trackers/pickman/issues/f0001/f0001.md"}, nil},
		{"game path", []string{"pickman/src/A.luau"}, []Suite{SuiteGame}},
		{"arcade path", []string{"arcade/src/B.luau"}, []Suite{SuiteGame}},
		{"tooling path", []string{"z-nile/check.sh"}, []Suite{SuiteHarness}},
		{"root config", []string{".luaurc"}, []Suite{SuiteHarness}},
		{"root zn", []string{"zn"}, []Suite{SuiteHarness}},
		{"root hook", []string{"scripts/hooks/pre-bash.sh"}, []Suite{SuiteHarness}},
		{"root doc", []string{"AGENTS.md"}, []Suite{SuiteHarness}},
		{"both sorted", []string{"z-nile/check.sh", "pickman/src/A.luau"}, []Suite{SuiteGame, SuiteHarness}},
		{"tracker plus game", []string{".trackers/z-nile/issues/c0083/c0083.md", "pickman/src/A.luau"}, []Suite{SuiteGame}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := ChangedSuites(rules, tc.changed)
			if !slices.Equal(got, tc.want) {
				t.Errorf("ChangedSuites(%v) = %v, want %v", tc.changed, got, tc.want)
			}
		})
	}
}

func TestCrossings(t *testing.T) {
	t.Parallel()
	reg := projects.Registry{
		Projects: []projects.Project{
			{Name: "pickman", Home: "pickman", Root: ".trackers/pickman"},
			{Name: "z-nile", Home: "z-nile", Root: ".trackers/z-nile"},
			{Name: "arcade", Home: "arcade", Root: ".trackers/arcade"},
		},
	}

	if got := Crossings("pickman/tests/unit/a.spec.luau", []string{"pickman/src/A.luau", "arcade/src/B.luau"}, &reg); len(got) != 0 {
		t.Errorf("valid game watch had crossings: %v", got)
	}
	if got := Crossings("pickman/tests/unit/a.spec.luau", []string{"pickman/src/A.luau", "z-nile/check.sh", ".luaurc"}, &reg); !slices.Equal(got, []string{".luaurc", "z-nile/check.sh"}) {
		t.Errorf("game watch crossings = %v, want [.luaurc z-nile/check.sh]", got)
	}
	if got := Crossings("z-nile/tests/tooling/z.spec.luau", []string{"z-nile/check.sh", "pickman/src/A.luau"}, &reg); !slices.Equal(got, []string{"pickman/src/A.luau"}) {
		t.Errorf("tooling watch crossings = %v, want [pickman/src/A.luau]", got)
	}
}

func TestSuitesAgreeWithForSuite(t *testing.T) {
	t.Parallel()
	reg := projects.Registry{
		Projects: []projects.Project{
			{Name: "z-nile", Home: "z-nile", Root: ".trackers/z-nile"},
		},
	}
	for _, g := range GameHomes() {
		reg.Projects = append(reg.Projects, projects.Project{Name: g, Home: g, Root: ".trackers/" + g})
	}
	sample := []string{"pickman/src/A.luau", "z-nile/check.sh"}
	for _, p := range reg.Projects {
		spec := p.Home + "/tests/unit/x.spec.luau"
		kept := ForSuite(spec, sample, &reg)
		if SuiteOf(p.Name) == SuiteGame {
			if !slices.Equal(kept, []string{"pickman/src/A.luau"}) {
				t.Errorf("game project %s: ForSuite=%v", p.Name, kept)
			}
		} else {
			if !slices.Equal(kept, []string{"z-nile/check.sh"}) {
				t.Errorf("harness project %s: ForSuite=%v", p.Name, kept)
			}
		}
	}
}

func TestPromotionByProject(t *testing.T) {
	t.Parallel()
	reg := projects.Registry{
		Projects: []projects.Project{
			{Name: "pickman", Home: "pickman", Root: ".trackers/pickman"},
			{Name: "z-nile", Home: "z-nile", Root: ".trackers/z-nile"},
		},
	}
	for _, id := range []string{"c0099", "f0099", "d0099"} {
		if got, want := reg.PromotedDir(".trackers/pickman", id), "pickman/tests/acceptance/"+id; got != want {
			t.Errorf("PromotedDir(pickman, %s) = %q, want %q", id, got, want)
		}
		if got, want := reg.PromotedDir(".trackers/z-nile", id), "z-nile/tests/acceptance/"+id; got != want {
			t.Errorf("PromotedDir(z-nile, %s) = %q, want %q", id, got, want)
		}
	}
}
