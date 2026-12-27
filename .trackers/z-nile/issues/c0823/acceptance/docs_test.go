package c0823_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0823_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root containing AGENTS.md from %s", dir)
		}
		dir = parent
	}
}

func readRepoFile(t *testing.T, top, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func extractParagraph(t *testing.T, text, marker, where string) (string, int) {
	t.Helper()
	idx := strings.Index(text, marker)
	if idx < 0 {
		t.Fatalf("%s missing paragraph starting with %q", where, marker)
	}
	rest := text[idx:]
	if end := strings.Index(rest, "\n\n"); end >= 0 {
		rest = rest[:end]
	}
	return rest, idx
}

func extractSection(t *testing.T, text, heading, where string) (string, int) {
	t.Helper()
	needle := "\n" + heading + "\n"
	idx := strings.Index(text, needle)
	if idx < 0 {
		t.Fatalf("%s missing heading %q", where, heading)
	}
	start := idx + len(needle)
	rest := text[start:]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		rest = rest[:end]
	}
	return rest, idx
}

func requireGuidance(t *testing.T, text, where string) {
	t.Helper()
	lower := strings.ToLower(text)
	required := []struct {
		label  string
		needle string
		ci     bool
	}{
		{"copy-pasteable approve command", "./zn approve <id1> [<id2> ...]", false},
		{"single-line requirement", "single-line", true},
		{"status update site", "status update", true},
		{"wait message site", "wait message", true},
		{"re-armed log line site", "re-armed log line", true},
		{"pending approval trigger", "awaits owner approval", true},
	}
	for _, req := range required {
		hay := text
		if req.ci {
			hay = lower
		}
		if !strings.Contains(hay, req.needle) {
			t.Errorf("%s missing %s (%q)", where, req.label, req.needle)
		}
	}
}

// TestC0823AC1_ApproveCommandInUpdates verifies AGENTS.md and z-nile/skills/zz-rules/SKILL.md
// instruct agents to include the exact single-line `./zn approve <id1> [<id2> ...]` command in every
// status update, wait message, and approval-monitor re-armed log line while any issue awaits owner
// approval, without altering the canonical monitor command, ordering, or safety fences.
func TestC0823AC1_ApproveCommandInUpdates(t *testing.T) {
	t.Parallel()
	top := repoTop(t)

	agents := readRepoFile(t, top, "AGENTS.md")
	_, procIdx := extractParagraph(t, agents, "**Processes:**", "AGENTS.md")
	monPara, monIdx := extractParagraph(t, agents, "**Approval monitor on wait:**", "AGENTS.md")
	_, eagerIdx := extractParagraph(t, agents, "**Eager parallel execution:**", "AGENTS.md")
	if !(procIdx < monIdx && monIdx < eagerIdx) {
		t.Errorf("AGENTS.md paragraph order wrong: processes=%d, monitor=%d, eager=%d", procIdx, monIdx, eagerIdx)
	}
	requireGuidance(t, monPara, "AGENTS.md **Approval monitor on wait:**")
	for _, keep := range []string{
		"ZN_DISPATCH=1",
		"--check",
		"--wait",
		"z-nile/skills/zz-rules/SKILL.md",
		"## Approval monitor on wait",
	} {
		if !strings.Contains(monPara, keep) {
			t.Errorf("AGENTS.md **Approval monitor on wait:** missing existing anchor %q", keep)
		}
	}

	rules := readRepoFile(t, top, "z-nile/skills/zz-rules/SKILL.md")
	_, matIdx := extractSection(t, rules, "## Autonomy Matrix", "zz-rules/SKILL.md")
	monSec, secIdx := extractSection(t, rules, "## Approval monitor on wait", "zz-rules/SKILL.md")
	_, secEagerIdx := extractSection(t, rules, "## Eager parallel execution", "zz-rules/SKILL.md")
	if !(matIdx < secIdx && secIdx < secEagerIdx) {
		t.Errorf("zz-rules section order wrong: matrix=%d, monitor=%d, eager=%d", matIdx, secIdx, secEagerIdx)
	}
	requireGuidance(t, monSec, "zz-rules ## Approval monitor on wait")

	wantCmd := "```bash\n./zn run --time 7200 -- ./zn approve --wait --until \"$(( $(date +%s) + 129600 ))\" <id1> [<id2> ...]\n```"
	if !strings.Contains(monSec, wantCmd) {
		t.Errorf("zz-rules ## Approval monitor on wait canonical fenced bash command changed or missing")
	}
	for _, keep := range []string{
		"ZN_DISPATCH=1",
		"--check",
		"--wait",
		"never edit `approval.md`",
	} {
		if !strings.Contains(monSec, keep) {
			t.Errorf("zz-rules ## Approval monitor on wait missing existing anchor %q", keep)
		}
	}
}
