package c0720_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func ac5RepoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0720_TOP"); top != "" {
		return top
	}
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
			t.Fatalf("could not locate repository root containing AGENTS.md from %s", dir)
		}
		dir = parent
	}
}

// TestC0720AC5_HygieneAndRobloxNonGoalPreserved checks that no Roblox project tests/ tree is modified or deleted and
// that no bulk deletion of legacy z-nile .spec.luau files occurs.
func TestC0720AC5_HygieneAndRobloxNonGoalPreserved(t *testing.T) {
	t.Parallel()
	top := ac5RepoTop(t)

	base := "origin/main"
	if err := exec.Command("git", "-C", top, "rev-parse", "--verify", "-q", base).Run(); err != nil {
		t.Fatalf("origin/main ref unavailable in %s: %v", top, err)
	}

	var out, errBuf bytes.Buffer
	cmd := exec.Command("git", "-C", top, "diff", "--name-status", base+"...HEAD")
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("git diff --name-status failed: %v\n%s", err, errBuf.String())
	}

	robloxPrefixes := []string{
		"pickman/tests/",
		"snake/tests/",
		"invaders/tests/",
		"asteroids/tests/",
		"artillery/tests/",
		"portal/tests/",
		"arcade/tests/",
	}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 2 {
			continue
		}
		status := cols[0]
		for _, p := range cols[1:] {
			for _, rp := range robloxPrefixes {
				if strings.HasPrefix(p, rp) {
					t.Errorf("Roblox project test path changed (%s): %s", status, p)
				}
			}
			if strings.HasPrefix(status, "D") && strings.HasPrefix(p, "z-nile/tests/") && strings.HasSuffix(p, ".spec.luau") {
				t.Errorf("legacy z-nile spec deleted: %s", p)
			}
		}
	}
}
