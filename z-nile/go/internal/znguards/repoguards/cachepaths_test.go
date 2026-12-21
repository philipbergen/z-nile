package repoguards_test

import (
	"strings"
	"testing"

	"znile/internal/znguards"
)

func TestCachePaths(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	if probs := znguards.CheckCachePaths(root); len(probs) > 0 {
		t.Errorf("cache-paths violations:\n%s", strings.Join(probs, "\n"))
	}
}
