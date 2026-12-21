package modtest

import (
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/znguards"
)

// TestZnGuardsTwin runs z-nile's five static repo guards on every Go change (internal/modtest is always selected,
// keeping goaffected.AlwaysOn() strictly at ["internal/modtest"]).
func TestZnGuardsTwin(t *testing.T) {
	t.Parallel()
	goRoot, err := filepath.Abs("../..") // affected: local (the module this package checks; internal/modtest is always run)
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(goRoot))

	for _, tc := range []struct {
		name string
		fn   func(string) []string
	}{
		{"repo-fence", znguards.CheckRepoFence},
		{"spec-isolation", znguards.CheckSpecIsolation},
		{"architecture", znguards.CheckArchitecture},
		{"cache-paths", znguards.CheckCachePaths},
		{"scanning-loops", znguards.CheckScanningLoops},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if probs := tc.fn(repoRoot); len(probs) > 0 {
				t.Errorf("%s violations:\n%s", tc.name, strings.Join(probs, "\n"))
			}
			if tc.name == "repo-fence" {
				rules, err := znguards.LoadFenceRules(repoRoot)
				if err != nil {
					t.Fatalf("repo-fence load fencerules.luau: %v", err)
				}
				for _, sample := range znguards.PlantedOverrideSamples() {
					if got := znguards.BannedIn(sample, rules.Names, nil); len(got) == 0 {
						t.Errorf("repo-fence fencerules.luau missed planted override sample: %s", sample)
					}
				}
			}
		})
	}
}
