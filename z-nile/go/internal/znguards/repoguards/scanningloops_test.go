package repoguards_test

import (
	"strings"
	"testing"

	"znile/internal/znguards"
)

func TestScanningLoops(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	if probs := znguards.CheckScanningLoops(root); len(probs) > 0 {
		t.Errorf("scanning-loops violations:\n%s", strings.Join(probs, "\n"))
	}
}
