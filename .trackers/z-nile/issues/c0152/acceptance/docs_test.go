package c0152_acceptance_test

// AC4: zz-rules (Worktrees, Merging step 4, Other commands) and zz-execute (Phase 6 step 1) document the tracker-only moving-main
// exception with `./zn merge-ready`, keeping every phrase pinned by c0172 and c0239 and introducing none they forbid.

import (
	"strings"
	"testing"
)

func TestAC4_SkillDocsStateTrackerOnlyException(t *testing.T) {
	rules := repoFile(t, "z-nile/skills/zz-rules/SKILL.md")

	// Worktrees main-checkout read-only list includes merge-ready.
	wtStart := strings.Index(rules, "The complete list of commands that may run there:")
	wtEnd := strings.Index(rules, "The tracker enforces")
	if wtStart < 0 || wtEnd <= wtStart {
		t.Fatal("cannot locate Worktrees read-only command list in zz-rules/SKILL.md")
	}
	if !strings.Contains(rules[wtStart:wtEnd], "`merge-ready`") {
		t.Fatal("zz-rules/SKILL.md Worktrees read-only command list must include `merge-ready`")
	}

	// Merging step 4 documents the exception using ./zn merge-ready.
	mStart := strings.Index(rules, "## Merging\n")
	if mStart < 0 {
		t.Fatal("cannot locate ## Merging in zz-rules/SKILL.md")
	}
	merging := rules[mStart:]
	s4 := strings.Index(merging, "\n4. ")
	s5 := strings.Index(merging[s4+1:], "\n5. ")
	if s4 < 0 || s5 < 0 {
		t.Fatal("cannot locate Merging step 4 in zz-rules/SKILL.md")
	}
	step4 := merging[s4 : s4+1+s5]
	for _, want := range []string{
		"./zn merge-ready",
		"--base",
		"tracker-only",
		"disjoint",
		"rerun `z-nile/check.sh --full`",
		"lune run scripts/cicd",
	} {
		if !strings.Contains(step4, want) {
			t.Errorf("zz-rules Merging step 4 missing %q", want)
		}
	}

	// Other commands lists ./zn merge-ready.
	oStart := strings.Index(rules, "## Other commands")
	oEnd := strings.Index(rules, "## Sync and claim")
	if oStart < 0 || oEnd <= oStart || !strings.Contains(rules[oStart:oEnd], "./zn merge-ready") {
		t.Fatal("zz-rules/SKILL.md Other commands must list ./zn merge-ready")
	}

	// c0172 / c0239 forbidden phrases remain absent in zz-rules/SKILL.md.
	for _, forbid := range []string{"green CI", "statusCheckRollup", "missing CI"} {
		if strings.Contains(rules, forbid) {
			t.Errorf("zz-rules/SKILL.md must not contain %q (pinned by c0172)", forbid)
		}
	}

	// zz-execute Phase 6 step 1 aligns with Merging step 4.
	execSkill := repoFile(t, "z-nile/skills/zz-execute/SKILL.md")
	if !strings.Contains(execSkill, "./zn merge-ready") {
		t.Fatal("zz-execute/SKILL.md Phase 6 step 1 must reference ./zn merge-ready")
	}
}
