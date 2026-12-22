package c0570acc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AC3: zz-execute, zz-review, zz-test, and dispatch/prompt.go document the audited minimal acceptance/ fixture adaptation protocol
// (including round N+1 re-auditing), while trackerstate.go continues enforcing Sequestered for tracker-state pushes to main.
func TestC0570AC3_SkillsDocumentAdaptationProtocol(t *testing.T) {
	root := repoRoot(t)
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}

	execSkill := read("z-nile/skills/zz-execute/SKILL.md")
	for _, anchor := range []string{"--step build", "Acceptance audit:", "Overrides:"} {
		if !strings.Contains(execSkill, anchor) {
			t.Errorf("zz-execute/SKILL.md missing anchor %q", anchor)
		}
	}

	revSkill := read("z-nile/skills/zz-review/SKILL.md")
	codeIdx := strings.Index(revSkill, "\n## Code mode")
	finalIdx := strings.Index(revSkill, "\n## Final mode")
	if codeIdx < 0 || finalIdx < 0 || codeIdx >= finalIdx {
		t.Fatal("zz-review/SKILL.md missing Code mode or Final mode headings")
	}
	codeSec := revSkill[codeIdx:finalIdx]
	for _, anchor := range []string{"**Sequestration**", "Acceptance audit:", "origin/main"} {
		if !strings.Contains(codeSec, anchor) {
			t.Errorf("zz-review/SKILL.md Code mode missing anchor %q", anchor)
		}
	}
	if !strings.Contains(strings.ToLower(codeSec), "blocks landing") && !strings.Contains(strings.ToLower(codeSec), "block landing") {
		t.Errorf("zz-review/SKILL.md Code mode must state a negative finding blocks landing")
	}

	testSkill := read("z-nile/skills/zz-test/SKILL.md")
	if !strings.Contains(testSkill, "Acceptance audit:") {
		t.Errorf("zz-test/SKILL.md missing anchor %q", "Acceptance audit:")
	}

	promptGo := read("z-nile/go/internal/dispatch/prompt.go")
	if laterIdx := strings.Index(promptGo, "func LaterRule("); laterIdx < 0 || !strings.Contains(promptGo[laterIdx:], "Acceptance audit:") {
		t.Errorf("dispatch/prompt.go LaterRule must instruct round N+1+ reviewers to restate Acceptance audit: lines")
	}

	ts := read("z-nile/go/internal/trackerstate/trackerstate.go")
	if !strings.Contains(ts, "opts.Sequestered") || !strings.Contains(ts, "judgeItem(") {
		t.Errorf("trackerstate.go must keep enforcing opts.Sequestered via judgeItem for tracker-state pushes")
	}
}
