package dispatch

import (
	"strings"
	"testing"

	"znile/internal/handoff"
)

func TestC0250DispatchBlockedFactsAndHelpers(t *testing.T) {
	t.Parallel()
	// Blocked stops before questions, open-human, tripwire and done.
	a := Next(Facts{
		ID:        "R0010",
		Kind:      "raft",
		Where:     "done",
		Status:    "blocked",
		Blocked:   "red-gate",
		Questions: true,
		OpenHuman: []string{"F1"},
		Last:      &LastStep{Step: "z-run", Outcome: OutcomeTripwire},
	})
	if a.Kind != ActionKindStop || a.Code != ExitUser || !strings.Contains(a.Why, "blocked") || !strings.Contains(a.Why, "./zn resolve R0010") {
		t.Fatalf("blocked stop = %+v, want exit 3 naming blocked and resolve", a)
	}
	// Issue blocked by a draft raft names the raft.
	b := Next(Facts{
		ID:        "c0010",
		Kind:      "issue",
		Where:     "backlog",
		Status:    "prepared",
		Blocked:   "design-gap",
		BlockedBy: "R0020",
	})
	if b.Kind != ActionKindStop || b.Code != ExitUser || !strings.Contains(b.Why, "R0020") || !strings.Contains(b.Why, "./zn resolve R0020") {
		t.Fatalf("blockedBy stop = %+v, want exit 3 naming R0020 and resolve", b)
	}
	// Non-blocked item with questions.md keeps c0256 stop (F4(a)).
	q := Next(Facts{ID: "c0010", Kind: "issue", Where: "backlog", Status: "preparing", Questions: true})
	if q.Kind != ActionKindStop || q.Code != ExitUser || !strings.Contains(q.Why, "questions.md") {
		t.Fatalf("c0256 questions stop = %+v, want exit 3 naming questions.md", q)
	}
	if got := BlockCommand("c0050", "R0010", "design-gap"); got != "./zn block R0010 design-gap --layer c0050" {
		t.Errorf("BlockCommand(raft) = %q", got)
	}
	if got := BlockCommand("c0020", "", "needs-decision"); got != "./zn block c0020 needs-decision" {
		t.Errorf("BlockCommand(issue) = %q", got)
	}
	rs := NestedStop("c0050", "R0010")
	if !strings.Contains(rs, "R0010") || !strings.Contains(rs, "--layer c0050") || !strings.Contains(rs, "only the step that started it can ask") {
		t.Errorf("NestedStop(raft) = %q", rs)
	}
	is := NestedStop("c0020", "")
	if !strings.Contains(is, "c0020") || strings.Contains(is, "--layer") || !strings.Contains(is, "only the step that started it can ask") {
		t.Errorf("NestedStop(issue) = %q", is)
	}
	if got := ResumeStep(Facts{ID: "R0010", Kind: "raft"}); got != "z-run" {
		t.Errorf("ResumeStep(raft) = %q, want z-run", got)
	}
	if got := ResumeStep(Facts{ID: "c0010", Kind: "issue", BlockedBy: "R0020"}); got != "z-raft" {
		t.Errorf("ResumeStep(blockedBy) = %q, want z-raft", got)
	}
	if got := ResumeStep(Facts{ID: "c0010", Kind: "issue", ResolvedBy: "R0020"}); got != "z-raft" {
		t.Errorf("ResumeStep(resolvedBy) = %q, want z-raft", got)
	}
	if got := ResumeStep(Facts{ID: "c0010", Kind: "issue"}); got != "z-design" {
		t.Errorf("ResumeStep(issue) = %q, want z-design", got)
	}
}

func TestC0250DispatchPromptBlockAndCapture(t *testing.T) {
	t.Parallel()
	// Item steps tell the worker to write escalation.md and run ./zn block, never ./zn done.
	for _, in := range []PromptInput{
		{Step: "z-design", ID: "c0010", SkillPath: "z-nile/skills/z-design/SKILL.md", Worktree: "/w", StateDir: "/s"},
		{Step: "z-run", ID: "R0040", SkillPath: "z-nile/skills/z-code/SKILL.md", Worktree: "/w/.worktree/R0040", StateDir: "/s", PromptPath: "/p"},
	} {
		p := Prompt(in)
		if !strings.Contains(p, "escalation.md") || !strings.Contains(p, "./zn block") || !strings.Contains(p, "do not run `./zn done`") {
			t.Errorf("%s prompt missing block instructions:\n%s", in.Step, p)
		}
		if in.Step == "z-run" && !strings.Contains(p, "--layer <issue>") {
			t.Errorf("z-run prompt missing --layer <issue>:\n%s", p)
		}
		if in.Step == "z-run" && (!strings.Contains(p, handoff.ReadFirst) || !strings.Contains(p, handoff.WriteAtStop)) {
			t.Errorf("z-run prompt lost f0627 handoff sentences:\n%s", p)
		}
	}
	// Capture keeps questions.md (no item to block yet).
	cap := Prompt(PromptInput{Step: "z-ticket", Description: "a bug", SkillPath: "z-nile/skills/z-idea/SKILL.md", Worktree: "/w", StateDir: "/s"})
	if !strings.Contains(cap, "/s/questions.md") {
		t.Errorf("capture prompt lost questions.md:\n%s", cap)
	}
}
