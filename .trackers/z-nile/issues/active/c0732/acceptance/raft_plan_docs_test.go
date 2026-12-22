package c0732_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ac1RepoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0732_TOP"); top != "" {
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

func ac1Section(t *testing.T, doc, heading, where string) string {
	t.Helper()
	norm := "\n" + doc
	needle := "\n" + heading
	idx := strings.Index(norm, needle)
	if idx < 0 {
		t.Fatalf("%s missing heading %q", where, heading)
	}
	rest := norm[idx+1:]
	if end := strings.Index(rest[len(heading):], "\n## "); end >= 0 {
		return rest[:len(heading)+end]
	}
	return rest
}

func ac1RequireAll(t *testing.T, where, text string, needles ...string) {
	t.Helper()
	lower := strings.ToLower(text)
	for _, n := range needles {
		if !strings.Contains(lower, strings.ToLower(n)) {
			t.Errorf("%s missing anchor phrase %q", where, n)
		}
	}
}

func ac1ForbidAll(t *testing.T, where, text string, needles ...string) {
	t.Helper()
	lower := strings.ToLower(text)
	for _, n := range needles {
		if strings.Contains(lower, strings.ToLower(n)) {
			t.Errorf("%s still contains stale phrase %q", where, n)
		}
	}
}

// TestC0732AC1_ZzRulesRaftPlanAndChain checks the raft-plan table row and the Dispatch chain bullet in zz-rules/SKILL.md.
func TestC0732AC1_ZzRulesRaftPlanAndChain(t *testing.T) {
	t.Parallel()
	path := os.Getenv("C0732_RULES_PATH")
	if path == "" {
		path = filepath.Join(ac1RepoTop(t), "z-nile", "skills", "zz-rules", "SKILL.md")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc := string(raw)

	var raftPlanRows []string
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "| raft-plan | `./zn raft-plan [--apply]` |") {
			raftPlanRows = append(raftPlanRows, line)
		}
	}
	if len(raftPlanRows) != 1 {
		t.Fatalf("zz-rules/SKILL.md has %d raft-plan table rows, want 1", len(raftPlanRows))
	}
	ac1RequireAll(t, "zz-rules raft-plan row", raftPlanRows[0],
		"coupled",
		"new raft",
		"fold",
		"query/cluster.go",
		"depends_on",
		"cohort:",
		"tributary:",
		"overlap",
		"skip",
		"--apply",
	)
	ac1ForbidAll(t, "zz-rules raft-plan row", raftPlanRows[0],
		"makes no raft by default",
		"runs nothing",
	)

	dispatchSec := ac1Section(t, doc, "## Dispatch", "zz-rules/SKILL.md")
	var chainBullets []string
	for _, line := range strings.Split(dispatchSec, "\n") {
		if strings.HasPrefix(line, "- **The chain.**") {
			chainBullets = append(chainBullets, line)
		}
	}
	if len(chainBullets) != 1 {
		t.Fatalf("zz-rules/SKILL.md ## Dispatch has %d 'The chain.' bullets, want 1", len(chainBullets))
	}
	ac1RequireAll(t, "zz-rules Dispatch 'The chain.'", chainBullets[0],
		"raft-plan",
		"coupled",
		"`z-ready`",
		"./zn ready <id>",
		"makes the ticket's single raft",
	)
	ac1ForbidAll(t, "zz-rules Dispatch 'The chain.'", chainBullets[0],
		"a prepared raftless issue gets `raft-plan --apply` in `raft-<id>`",
	)
}
