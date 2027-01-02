package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const choicePromptsPhrase = "the `## Choice prompts` section of `z-nile/skills/zz-rules/SKILL.md`"

func readSkill(t *testing.T, rel string) (string, bool) {
	t.Helper()
	// affected: local (reads repository skill file outside module when present)
	p := filepath.Join("..", "..", "..", "skills", rel, "SKILL.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false
		}
		t.Fatalf("read %s: %v", p, err)
	}
	return string(raw), true
}

func TestF0504ZzRulesHasChoicePrompts(t *testing.T) {
	t.Parallel()
	text, ok := readSkill(t, "zz-rules")
	if !ok {
		t.Skip("zz-rules/SKILL.md absent (standalone module)")
	}
	count := 0
	inFence := false
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "```") {
			inFence = !inFence
			continue
		}
		if !inFence && line == "## Choice prompts" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("zz-rules/SKILL.md has %d '## Choice prompts' headings outside fences, want 1", count)
	}
}

func TestF0504SkillsNameChoicePrompts(t *testing.T) {
	t.Parallel()
	if _, ok := readSkill(t, "zz-rules"); !ok {
		t.Skip("zz-rules/SKILL.md absent (standalone module)")
	}
	for _, name := range []string{"z-work", "z-design", "z-raft", "zz-execute", "z-approve"} {
		text, ok := readSkill(t, name)
		if !ok {
			t.Fatalf("missing skill %s/SKILL.md", name)
		}
		if !strings.Contains(text, choicePromptsPhrase) {
			t.Errorf("%s/SKILL.md missing %q", name, choicePromptsPhrase)
		}
	}
}

func TestF0504QuestionsInstructionNamesChoicePrompts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		step string
		mode string
	}{
		{"z-ticket", ""},
		{"z-design", ""},
		{"z-run", ""},
		{"zz-review", "final"},
	} {
		in := PromptInput{
			Step:     tc.step,
			Mode:     tc.mode,
			ID:       "f0504",
			Worktree: "/repo/.worktree/f0504",
			StateDir: "/repo/.cache/dispatch/f0504",
		}
		got := Prompt(in)
		marker := in.StateDir + "/questions.md"
		if tc.step != "z-ticket" {
			marker = "escalation.md"
		}
		idx := strings.Index(got, marker)
		if idx < 0 {
			t.Fatalf("Prompt(%s %s) missing %q", tc.step, tc.mode, marker)
		}
		if !strings.Contains(got[idx:], choicePromptsPhrase) {
			t.Errorf("Prompt(%s %s) missing %q after %q", tc.step, tc.mode, choicePromptsPhrase, marker)
		}
	}
}
