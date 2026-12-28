package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const producerConsumerMatrixHeading = "**Producer / Consumer / Lifecycle Matrix**"

var producerConsumerMatrixLabels = []string{
	"**Writers / producers**:",
	"**Readers / consumers**:",
	"**Runtime path-existence assumptions**:",
	"**Concurrent worktree / ticket blast radius**:",
}

func checkProducerConsumerMatrix(label, text string) []string {
	var probs []string
	if !strings.Contains(text, producerConsumerMatrixHeading) {
		probs = append(probs, label+" is missing "+producerConsumerMatrixHeading)
	}
	for _, needle := range producerConsumerMatrixLabels {
		if !strings.Contains(text, needle) {
			probs = append(probs, label+" is missing "+needle)
		}
	}
	return probs
}

func designModeSection(review string) string {
	lines := strings.Split(review, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "## Design mode") {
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

func TestProducerConsumerMatrixInSkills(t *testing.T) {
	t.Parallel()
	// affected: z-nile/skills/z-design/checklists, z-nile/skills/zz-review/SKILL.md, z-nile/skills/z-idea/SKILL.md
	skillsDir := filepath.Join("..", "..", "..", "..", "skills")
	if info, err := os.Stat(skillsDir); err != nil || !info.IsDir() {
		t.Skip("the module stands alone, without z-nile's skills")
	}

	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(skillsDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}

	for _, rel := range []string{
		"z-design/checklists/feature.md",
		"z-design/checklists/defect.md",
		"z-design/checklists/chore.md",
	} {
		for _, prob := range checkProducerConsumerMatrix("z-nile/skills/"+rel, read(rel)) {
			t.Error(prob)
		}
	}

	review := read("zz-review/SKILL.md")
	designMode := designModeSection(review)
	if designMode == "" {
		t.Fatal("z-nile/skills/zz-review/SKILL.md is missing ## Design mode")
	}
	for _, prob := range checkProducerConsumerMatrix("z-nile/skills/zz-review/SKILL.md (Design mode)", designMode) {
		t.Error(prob)
	}

	idea := read("z-idea/SKILL.md")
	if strings.Contains(idea, producerConsumerMatrixHeading) {
		t.Errorf("z-nile/skills/z-idea/SKILL.md must not contain %s (Non-goal)", producerConsumerMatrixHeading)
	}
}

func TestProducerConsumerMatrixChecks(t *testing.T) {
	t.Parallel()
	valid := strings.Join(append([]string{producerConsumerMatrixHeading}, producerConsumerMatrixLabels...), "\n")

	if probs := checkProducerConsumerMatrix("valid", valid); len(probs) != 0 {
		t.Fatalf("expected valid matrix to have no problems, got %v", probs)
	}

	withoutHeading := strings.Join(producerConsumerMatrixLabels, "\n")
	if probs := checkProducerConsumerMatrix("no-heading", withoutHeading); len(probs) != 1 || !strings.Contains(probs[0], producerConsumerMatrixHeading) {
		t.Errorf("expected missing heading error, got %v", probs)
	}

	for _, missing := range producerConsumerMatrixLabels {
		lines := []string{producerConsumerMatrixHeading}
		for _, lbl := range producerConsumerMatrixLabels {
			if lbl != missing {
				lines = append(lines, lbl)
			}
		}
		probs := checkProducerConsumerMatrix("missing-label", strings.Join(lines, "\n"))
		if len(probs) != 1 || !strings.Contains(probs[0], missing) {
			t.Errorf("missing %q: expected 1 matching error, got %v", missing, probs)
		}
	}

	outside := "## Design mode\nSome checks.\n\n## Code mode\n" + valid + "\n"
	sec := designModeSection(outside)
	if sec == "" {
		t.Fatal("expected non-empty Design mode section")
	}
	if probs := checkProducerConsumerMatrix("outside-design", sec); len(probs) != 1+len(producerConsumerMatrixLabels) {
		t.Errorf("expected heading and all %d labels missing outside Design mode, got %v", len(producerConsumerMatrixLabels), probs)
	}

	if got := designModeSection("## Code mode\n" + valid + "\n"); got != "" {
		t.Errorf("expected empty Design mode section when heading is absent, got %q", got)
	}
}
