package repoguards_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/znguards"
)

func TestSpecIsolation(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	if info, err := os.Stat(filepath.Join(root, "pickman", "tests")); err != nil || !info.IsDir() {
		t.Fatalf("expected pickman/tests directory to exist on real repo")
	}
	if probs := znguards.CheckSpecIsolation(root); len(probs) > 0 {
		t.Errorf("spec-isolation violations:\n%s", strings.Join(probs, "\n"))
	}
}
