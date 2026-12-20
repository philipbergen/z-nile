package c0664_acceptance_test

// Acceptance tests for c0664: Producer / Consumer / Lifecycle Matrix in z-design checklists
// and zz-review Design mode, pinned by a Go unit test in internal/cmd/skills and watched by goaffected.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const matrixHeader = "**Producer / Consumer / Lifecycle Matrix**"

var matrixLines = []string{
	"**Writers / producers**:",
	"**Readers / consumers**:",
	"**Runtime path-existence assumptions**:",
	"**Concurrent worktree / ticket blast radius**:",
}

// repoRoot finds the checkout root by checking ZN_ROOT or walking up from cwd for z-nile/projects.toml.
func repoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		if _, err := os.Stat(filepath.Join(root, "z-nile", "projects.toml")); err == nil {
			return root
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	t.Fatalf("cannot locate checkout root (z-nile/projects.toml) from %s", wd)
	return ""
}

func readRepoFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// section returns the text starting at the first line beginning with heading up to the next "## " heading.
func section(text, heading string) string {
	lines := strings.Split(text, "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, heading) {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n")
}

func assertMatrix(t *testing.T, label, text string) {
	t.Helper()
	if !strings.Contains(text, matrixHeader) {
		t.Errorf("%s is missing %s", label, matrixHeader)
	}
	for _, needle := range matrixLines {
		if !strings.Contains(text, needle) {
			t.Errorf("%s is missing %s", label, needle)
		}
	}
}

func TestAC1_ChecklistsAndReviewContainMatrix(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)

	for _, rel := range []string{
		"z-nile/skills/z-design/checklists/feature.md",
		"z-nile/skills/z-design/checklists/defect.md",
		"z-nile/skills/z-design/checklists/chore.md",
	} {
		assertMatrix(t, rel, readRepoFile(t, root, rel))
	}

	review := readRepoFile(t, root, "z-nile/skills/zz-review/SKILL.md")
	designMode := section(review, "## Design mode")
	if designMode == "" {
		t.Fatal("z-nile/skills/zz-review/SKILL.md is missing ## Design mode")
	}
	assertMatrix(t, "z-nile/skills/zz-review/SKILL.md (Design mode)", designMode)

	idea := readRepoFile(t, root, "z-nile/skills/z-idea/SKILL.md")
	if strings.Contains(idea, matrixHeader) {
		t.Errorf("z-nile/skills/z-idea/SKILL.md must not contain %s (Non-goal)", matrixHeader)
	}
}

func TestAC2_SkillsUnitTestPinsMatrix(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	unitTest := filepath.Join(root, "z-nile", "go", "internal", "cmd", "skills", "matrix_test.go")
	if _, err := os.Stat(unitTest); err != nil {
		t.Fatalf("missing Go unit test %s: %v", unitTest, err)
	}

	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "TestProducerConsumerMatrix", "./internal/cmd/skills")
	cmd.Dir = filepath.Join(root, "z-nile", "go")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go test ./internal/cmd/skills failed: %v\n%s", err, string(out))
	}
	got := string(out)
	for _, want := range []string{
		"--- PASS: TestProducerConsumerMatrixInSkills",
		"--- PASS: TestProducerConsumerMatrixChecks",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in go test output:\n%s", want, got)
		}
	}
}

func TestAC3_GoAffectedWatchesSkills(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	src := readRepoFile(t, root, "z-nile/go/internal/goaffected/goaffected.go")
	found := false
	for _, line := range strings.Split(src, "\n") {
		if strings.Contains(line, `"z-nile/skills"`) && strings.Contains(line, `"internal/cmd/skills"`) {
			found = true
			break
		}
	}
	if !found {
		t.Errorf(`z-nile/go/internal/goaffected/goaffected.go must list "internal/cmd/skills" on the "z-nile/skills" row of WatchedScripts()`)
	}
}
