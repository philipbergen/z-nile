package skillexamples

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var skills = []string{"zz-review", "z-approve", "z-design"}

func repoRoot(t *testing.T) string {
	t.Helper()
	// tests run from z-nile/go/internal/skillexamples
	// affected: local (reads repo root to inspect c0534 experiment.md and skill SKILL.md files)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "skills")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not find repo root from %s", wd)
		}
		dir = parent
	}
}

func findExperimentMD(t *testing.T, root string) string {
	t.Helper()
	for _, state := range []string{"active", "done", "backlog"} {
		p := filepath.Join(root, ".trackers", "z-nile", "issues", state, "c0534", "experiment.md")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Fatalf("experiment.md not found under .trackers/z-nile/issues/{active,done,backlog}/c0534/")
	return ""
}

func parseExperimentStatuses(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	re := regexp.MustCompile(`(?m)^- (zz-review|z-approve|z-design): (kept|reverted)\s*$`)
	matches := re.FindAllStringSubmatch(string(data), -1)
	got := make(map[string]string)
	for _, m := range matches {
		skill, status := m[1], m[2]
		if prev, exists := got[skill]; exists {
			t.Fatalf("duplicate status line for %s: %s and %s", skill, prev, status)
		}
		got[skill] = status
	}
	return got
}

func TestC0534ExperimentRecorded(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	expPath := findExperimentMD(t, root)
	statuses := parseExperimentStatuses(t, expPath)
	for _, skill := range skills {
		status, ok := statuses[skill]
		if !ok {
			t.Errorf("experiment.md missing '- %s: kept' or '- %s: reverted' line", skill, skill)
			continue
		}
		if status != "kept" && status != "reverted" {
			t.Errorf("unexpected status %q for %s", status, skill)
		}
	}
}

func TestC0534ExampleBlocks(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	expPath := findExperimentMD(t, root)
	statuses := parseExperimentStatuses(t, expPath)

	const (
		acceptedMarker = "**Accepted example (c0534)**"
		rejectedMarker = "**Rejected example (c0534)**"
		endMarker      = "**End of example (c0534)**"
	)

	for _, skill := range skills {
		status, ok := statuses[skill]
		if !ok {
			t.Errorf("experiment.md missing status for %s", skill)
			continue
		}
		skillPath := filepath.Join(root, "z-nile", "skills", skill, "SKILL.md")
		data, err := os.ReadFile(skillPath)
		if err != nil {
			t.Fatalf("read %s: %v", skillPath, err)
		}
		lines := strings.Split(string(data), "\n")
		var acceptedLines, rejectedLines, endLines []int
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == acceptedMarker {
				acceptedLines = append(acceptedLines, i+1)
			}
			if trimmed == rejectedMarker {
				rejectedLines = append(rejectedLines, i+1)
			}
			if trimmed == endMarker {
				endLines = append(endLines, i+1)
			}
		}

		if status == "reverted" {
			if len(acceptedLines) != 0 || len(rejectedLines) != 0 || len(endLines) != 0 {
				t.Errorf("%s is reverted but still contains c0534 example markers (accepted=%v rejected=%v end=%v)",
					skill, acceptedLines, rejectedLines, endLines)
			}
			continue
		}

		// status == "kept"
		if len(acceptedLines) != 1 || len(rejectedLines) != 1 || len(endLines) != 1 {
			t.Errorf("%s is kept but must have exactly 1 Accepted, 1 Rejected, and 1 End marker (got accepted=%v rejected=%v end=%v)",
				skill, acceptedLines, rejectedLines, endLines)
			continue
		}
		acc, rej, end := acceptedLines[0], rejectedLines[0], endLines[0]
		if !(acc < rej && rej < end) {
			t.Errorf("%s markers out of order: accepted=%d rejected=%d end=%d", skill, acc, rej, end)
		}
		span := end - acc + 1
		if span > 60 {
			t.Errorf("%s example block spans %d lines (%d..%d), exceeds 60 lines", skill, span, acc, end)
		}
	}
}
