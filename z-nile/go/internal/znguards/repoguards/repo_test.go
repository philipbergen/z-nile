package repoguards_test

import (
	"os"
	"path/filepath"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	// affected: z-nile/lib/fence.sh, z-nile/lib/git-hooks, z-nile/lib, z-nile/tests/lib, z-nile/tests, scripts, zn, z-nile/projects.toml, z-nile/check.sh, .luaurc, z-nile/.luaurc, pickman/scripts, portal/scripts, pickman/tests, arcade/tests, portal/tests, snake/tests, invaders/tests, asteroids/tests, artillery/tests
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", dir)
		}
		dir = parent
	}
}
