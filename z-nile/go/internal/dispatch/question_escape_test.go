package dispatch

import (
	"strings"
	"testing"
)

func TestPromptStageAndCaptureSeparation(t *testing.T) {
	t.Parallel()
	for _, in := range []PromptInput{
		{Step: "z-design", ID: "c0010", SkillPath: "z-nile/skills/z-design/SKILL.md", Worktree: "/w", StateDir: "/s"},
		{Step: "z-run", ID: "R0040", SkillPath: "z-nile/skills/z-code/SKILL.md", Worktree: "/w/.worktree/R0040", StateDir: "/s", PromptPath: "/p"},
	} {
		p := Prompt(in)
		for _, want := range []string{"escalation.md", "zn block", "--stage", "Stage:", "Avoidable:", "Avoidable reason:", "Check cost:"} {
			if !strings.Contains(p, want) {
				t.Errorf("%s prompt missing %q:\n%s", in.Step, want, p)
			}
		}
	}
	cap := Prompt(PromptInput{Step: "z-ticket", Description: "fix bug", SkillPath: "z-nile/skills/z-idea/SKILL.md", Worktree: "/w", StateDir: "/s"})
	if !strings.Contains(cap, "/s/questions.md") || strings.Contains(cap, "--stage idea") {
		t.Errorf("capture prompt unexpected:\n%s", cap)
	}
}
