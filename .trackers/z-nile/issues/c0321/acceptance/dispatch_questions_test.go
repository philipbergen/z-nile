package dispatch

import (
	"strings"
	"testing"
)

// TestC0321AC5_DispatchPromptAndNext pins AC5.
func TestC0321AC5_DispatchPromptAndNext(t *testing.T) {
	t.Parallel()

	// Prompt instructs item steps to record Stage (and Avoidable/reason for design, Check cost for check-cost) via escalation.md + ./zn block.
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

	// Capture prompt stays on questions.md (idea stage is out of scope).
	cap := Prompt(PromptInput{Step: "z-ticket", Description: "fix bug", SkillPath: "z-nile/skills/z-idea/SKILL.md", Worktree: "/w", StateDir: "/s"})
	if !strings.Contains(cap, "/s/questions.md") {
		t.Errorf("capture prompt lost questions.md:\n%s", cap)
	}
	if strings.Contains(cap, "--stage idea") {
		t.Errorf("capture prompt must not tell z-ticket to use --stage idea:\n%s", cap)
	}

	// Pure dispatch.Next still recognizes Facts.Questions (c0256 compatibility).
	a := Next(Facts{ID: "c0010", Kind: "issue", Where: "backlog", Status: "preparing", Questions: true})
	if a.Kind != ActionKindStop || a.Code != ExitUser {
		t.Errorf("pure Next(Questions:true) changed unexpectedly: %+v", a)
	}
}
