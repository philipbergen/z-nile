package repoguards_test

import (
	"strings"
	"testing"

	"znile/internal/znguards"
)

func TestArchitecture(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	if probs := znguards.CheckArchitecture(root); len(probs) > 0 {
		t.Errorf("architecture violations:\n%s", strings.Join(probs, "\n"))
	}
}
