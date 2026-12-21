package repoguards_test

import (
	"strings"
	"testing"

	"znile/internal/znguards"
)

func TestSignalJail(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	if probs := znguards.CheckSignalJail(root); len(probs) > 0 {
		t.Errorf("signal-jail violations:\n%s", strings.Join(probs, "\n"))
	}
}
