package c0321_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readRootFile(t *testing.T, rel string) string {
	t.Helper()
	root := os.Getenv("ZN_ROOT")
	if root == "" {
		t.Fatal("ZN_ROOT is not set: run through c0321's check.sh")
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func requireAnchors(t *testing.T, where, text string, anchors ...string) {
	t.Helper()
	for _, a := range anchors {
		if !strings.Contains(text, a) {
			t.Errorf("%s missing anchor %q", where, a)
		}
	}
}

// TestC0321AC7_SkillsAndReviewRules pins AC7.
func TestC0321AC7_SkillsAndReviewRules(t *testing.T) {
	t.Parallel()

	rules := readRootFile(t, "z-nile/skills/zz-rules/SKILL.md")
	requireAnchors(t, "zz-rules/SKILL.md", rules,
		"Stage:",
		"Avoidable:",
		"Avoidable reason:",
		"Check cost:",
		"- escape question <n>",
		"--stage",
		"idea",
	)
	// Existing c0316 and c0667 anchors stay intact.
	requireAnchors(t, "zz-rules/SKILL.md (c0316/c0667)", rules,
		"z-nile/README.md, Goals",
		"Escape: z-idea | z-design | zz-execute | host | none",
		"questions.md Q<n> (erred <phase>",
	)

	work := readRootFile(t, "z-nile/skills/z-work/SKILL.md")
	requireAnchors(t, "z-work/SKILL.md", work,
		"escalation.md",
		"zn block",
		"Stage:",
		"Avoidable:",
		"Check cost:",
	)
	embedded := readRootFile(t, "z-nile/go/internal/cmd/work/z-work.md")
	if embedded != work {
		t.Error("z-nile/go/internal/cmd/work/z-work.md is not byte-identical to z-nile/skills/z-work/SKILL.md")
	}

	design := readRootFile(t, "z-nile/skills/z-design/SKILL.md")
	requireAnchors(t, "z-design/SKILL.md", design,
		"escalation.md",
		"Stage: design",
		"Avoidable:",
		"Avoidable reason:",
	)

	execSkill := readRootFile(t, "z-nile/skills/zz-execute/SKILL.md")
	requireAnchors(t, "zz-execute/SKILL.md", execSkill,
		"escalation.md",
		"zn block",
		"Stage:",
		"Escape: z-idea | z-design | zz-execute | host | none",
	)

	review := readRootFile(t, "z-nile/skills/zz-review/SKILL.md")
	requireAnchors(t, "zz-review/SKILL.md", review,
		"not-avoidable",
		"Check cost:",
		"escalation.md",
		"idea-stage",
		"high",
		"z-nile/README.md, Goals",
		"reworks:",
	)
}
