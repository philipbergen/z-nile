package dispatch

// f0627 AC6: the dispatched raft step (z-run) reads the last worker's handoff first and leaves its own when it ends
// with its layer unfinished; no other step's prompt changes, so the promoted dispatch goldens (whose prompts are
// z-design, zz-review and z-ticket steps) keep every byte. check.sh copies this file into z-nile/go/internal/dispatch.

import (
	"strings"
	"testing"

	"znile/internal/handoff"
)

func TestF0627RaftStepPromptCarriesTheHandoff(t *testing.T) {
	p := Prompt(PromptInput{Step: "z-run", ID: "R0040", SkillPath: "z-nile/skills/z-code/SKILL.md", Worktree: "/w/.worktree/R0040",
		StateDir: "/w/.cache/dispatch/R0040", PromptPath: "/w/.trackers/z-nile/rafts/active/R0040/prompt.md"})
	for _, s := range []string{handoff.ReadFirst, handoff.WriteAtStop} {
		if !strings.Contains(p, s) {
			t.Errorf("the z-run prompt lacks %q:\n%s", s, p)
		}
	}
	// read first: the handoff sentences come before the step's working rules
	if i, j := strings.Index(p, handoff.ReadFirst), strings.Index(p, "Work only in"); i < 0 || j < 0 || i > j {
		t.Errorf("the read-first sentence is not before the working rules:\n%s", p)
	}
	// c0250: z-run directs item steps to escalation.md + ./zn block (keeping f0627 handoff sentences intact)
	if !strings.Contains(p, "escalation.md") || !strings.Contains(p, "./zn block") {
		t.Errorf("the z-run prompt lost its escalation.md / ./zn block instruction:\n%s", p)
	}
}

func TestF0627OtherStepPromptsDoNotChange(t *testing.T) {
	for _, in := range []PromptInput{
		{Step: "z-design", ID: "c0010", SkillPath: "z-nile/skills/z-design/SKILL.md", Worktree: "/w", StateDir: "/s"},
		{Step: "z-raft", ID: "R0010", SkillPath: "z-nile/skills/z-raft/SKILL.md", Worktree: "/w", StateDir: "/s"},
		{Step: "zz-review", ID: "c0010", Mode: "design", Round: 1, SkillPath: "z-nile/skills/zz-review/SKILL.md", Worktree: "/w", StateDir: "/s"},
		{Step: "zz-review", ID: "R0010", Mode: "final", Round: 2, SkillPath: "z-nile/skills/zz-review/SKILL.md", Worktree: "/w", StateDir: "/s"},
		{Step: "z-ticket", Description: "a bug", SkillPath: "z-nile/skills/z-idea/SKILL.md", Worktree: "/w", StateDir: "/s"},
	} {
		p := Prompt(in)
		if strings.Contains(p, "handoff") {
			t.Errorf("the %s prompt names the handoff:\n%s", in.Step, p)
		}
	}
}
