package repoguards_test

import (
	"strings"
	"testing"

	"znile/internal/znguards"
)

func TestRepoFence(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	if probs := znguards.CheckRepoFence(root); len(probs) > 0 {
		t.Errorf("repo-fence violations:\n%s", strings.Join(probs, "\n"))
	}
	if probs := znguards.CheckFenceHooks(root); len(probs) > 0 {
		t.Errorf("repo-fence hook violations:\n%s", strings.Join(probs, "\n"))
	}
	if probs := znguards.RunLiveFenceProbes(root); len(probs) > 0 {
		t.Errorf("repo-fence live fence.sh probe violations:\n%s", strings.Join(probs, "\n"))
	}
	rules, err := znguards.LoadFenceRules(root)
	if err != nil {
		t.Fatalf("repo-fence load fencerules.luau: %v", err)
	}
	for _, sample := range znguards.PlantedOverrideSamples() {
		if got := znguards.BannedIn(sample, rules.Names, nil); len(got) == 0 {
			t.Errorf("repo-fence fencerules.luau missed planted override sample: %s", sample)
		}
	}
}
