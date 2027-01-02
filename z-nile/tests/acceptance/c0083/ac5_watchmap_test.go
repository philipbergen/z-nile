package watchmap_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/projects"
	"znile/internal/watchmap"
)

func ac5RepoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0083_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", dir)
		}
		dir = parent
	}
}

// TestAC5_PromotionByProjectAndSuiteAgreement directly verifies:
// (1) watchmap.SuiteOf agrees with watchmap.ForSuite for every registered project and defaults unlisted projects to harness;
// (2) projects.Registry.PromotedDir routes acceptance specs by project home, never by item type;
// (3) for every watched path in every real-tree watch file, watchmap.ChangedSuites contains the watching spec's suite.
func TestAC5_PromotionByProjectAndSuiteAgreement(t *testing.T) {
	t.Parallel()
	top := ac5RepoTop(t)
	reg, err := projects.Load(top)
	if err != nil {
		t.Fatalf("projects.Load: %v", err)
	}

	// 1. SuiteOf agrees with ForSuite for every registered project, and unlisted defaults to harness.
	samplePaths := []string{"pickman/src/A.luau", "z-nile/check.sh"}
	for _, p := range reg.Projects {
		suite := watchmap.SuiteOf(p.Name)
		spec := p.Home + "/tests/unit/sample.spec.luau"
		if p.Home == "." {
			spec = "tests/unit/sample.spec.luau"
		}
		kept := watchmap.ForSuite(spec, samplePaths, &reg)
		switch suite {
		case watchmap.SuiteGame:
			if !slices.Contains(kept, "pickman/src/A.luau") || slices.Contains(kept, "z-nile/check.sh") {
				t.Errorf("project %s is SuiteGame, but ForSuite(%q) = %v", p.Name, spec, kept)
			}
		case watchmap.SuiteHarness:
			if !slices.Contains(kept, "z-nile/check.sh") || slices.Contains(kept, "pickman/src/A.luau") {
				t.Errorf("project %s is SuiteHarness, but ForSuite(%q) = %v", p.Name, spec, kept)
			}
		default:
			t.Errorf("project %s returned unknown suite %q", p.Name, suite)
		}
	}
	if got := watchmap.SuiteOf("future-tooling-app"); got != watchmap.SuiteHarness {
		t.Errorf("SuiteOf(unlisted) = %q, want %q", got, watchmap.SuiteHarness)
	}

	// 2. Promotion routes by project home regardless of item type (chore, feature, defect).
	for _, id := range []string{"c0099", "f0099", "d0099"} {
		if got, want := reg.PromotedDir(".trackers/pickman", id), "pickman/tests/acceptance/"+id; got != want {
			t.Errorf("PromotedDir(pickman, %s) = %q, want %q", id, got, want)
		}
		if got, want := reg.PromotedDir(".trackers/z-nile", id), "z-nile/tests/acceptance/"+id; got != want {
			t.Errorf("PromotedDir(z-nile, %s) = %q, want %q", id, got, want)
		}
	}

	// 3. Real-tree watch-list invariant: every path in every watch file triggers the watching spec's suite.
	ctx, problems := watchmap.BuildContext(top, reg)
	if ctx == nil || len(problems) > 0 {
		t.Fatalf("BuildContext failed: %v", problems)
	}
	if len(ctx.Watches) == 0 {
		t.Fatalf("BuildContext returned 0 watches on real tree")
	}
	for spec, paths := range ctx.Watches {
		specProj := ""
		for _, h := range ctx.Rules.Homes {
			if h.Prefix != "" && strings.HasPrefix(spec, h.Prefix) {
				specProj = h.Name
				break
			}
		}
		if specProj == "" {
			t.Fatalf("could not resolve project for spec %s", spec)
		}
		wantSuite := watchmap.SuiteOf(specProj)
		for _, p := range paths {
			gotSuites := watchmap.ChangedSuites(ctx.Rules, []string{p})
			if !slices.Contains(gotSuites, wantSuite) {
				t.Errorf("watch-list invariant violated: spec %s (%s) watches %s, but ChangedSuites=%v lacks %s", spec, specProj, p, gotSuites, wantSuite)
			}
		}
	}
}
