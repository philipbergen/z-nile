package c0692_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0692_TOP"); top != "" {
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

func requireAll(t *testing.T, text, where string, phrases []string) {
	t.Helper()
	for _, p := range phrases {
		if !strings.Contains(text, p) {
			t.Errorf("%s missing required phrase: %q", where, p)
		}
	}
}

// TestC0692AC1_AgentsMdParagraph verifies AGENTS.md defines the Eager parallel execution paragraph in the right place
// with direct post-approval advancement, concurrent independent work, pause boundaries, and non-goal fences.
func TestC0692AC1_AgentsMdParagraph(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	agents := readRepoFile(t, top, "AGENTS.md")

	para, eagerIdx := extractParagraph(t, agents, "**Eager parallel execution:**", "AGENTS.md")
	_, monIdx := extractParagraph(t, agents, "**Approval monitor on wait:**", "AGENTS.md")
	_, guardIdx := extractParagraph(t, agents, "**No check may ever change the real repository.**", "AGENTS.md")
	if !(monIdx < eagerIdx && eagerIdx < guardIdx) {
		t.Errorf("AGENTS.md paragraph order wrong: approval monitor=%d, eager=%d, repo guard=%d", monIdx, eagerIdx, guardIdx)
	}

	requireAll(t, para, "AGENTS.md **Eager parallel execution:**", []string{
		"./zn approve <id>",
		"without stopping for redundant confirmation",
		"./zn ready <id>",
		"./zn ready <R-id>",
		"clean `main` checkout",
		"`z-code`",
		"./zn work next <R-id>",
		"already-active",
		"approval monitor",
		"independent ready issues",
		"no direct or transitive dependency",
		"./zn work next",
		"instead of idling",
		"Tier 3",
		"## Autonomy Matrix",
		"blocks all remaining workable independent units",
		"Optimistic branching off unapproved upstream work",
		"f0512",
		"c0252",
		"f0602",
		"self-approval",
		"--check",
		"ZN_DISPATCH=1",
		"changes to `./zn` tooling",
		"## Headless (under `./zn dispatch`)",
	})
}

// TestC0692AC1_ZzRulesSection verifies z-nile/skills/zz-rules/SKILL.md defines ## Eager parallel execution between
// ## Approval monitor on wait and ## Headless (under `./zn dispatch`) with complete runnable rules and fences.
func TestC0692AC1_ZzRulesSection(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	rules := readRepoFile(t, top, "z-nile/skills/zz-rules/SKILL.md")

	_, matIdx := extractSection(t, rules, "## Autonomy Matrix", "zz-rules/SKILL.md")
	_, monIdx := extractSection(t, rules, "## Approval monitor on wait", "zz-rules/SKILL.md")
	sec, eagerIdx := extractSection(t, rules, "## Eager parallel execution", "zz-rules/SKILL.md")
	_, hdIdx := extractSection(t, rules, "## Headless (under `./zn dispatch`)", "zz-rules/SKILL.md")
	_, lsIdx := extractSection(t, rules, "## Lessons", "zz-rules/SKILL.md")
	if !(matIdx < monIdx && monIdx < eagerIdx && eagerIdx < hdIdx && hdIdx < lsIdx) {
		t.Errorf("zz-rules section order wrong: matrix=%d, monitor=%d, eager=%d, headless=%d, lessons=%d", matIdx, monIdx, eagerIdx, hdIdx, lsIdx)
	}

	requireAll(t, sec, "zz-rules ## Eager parallel execution", []string{
		"./zn approve <id>",
		"./zn approve <id> --check",
		"exit",
		"clean `main` checkout",
		"./zn ready <id>",
		"./zn ready <R-id>",
		"`z-code`",
		"./zn work next <R-id>",
		"active raft",
		"## Approval monitor on wait",
		"./zn work next",
		"independent ready issues",
		"no direct or transitive dependency",
		"Tier 3",
		"## Autonomy Matrix",
		"blocks every remaining workable independent unit",
		"No optimistic branching",
		"unapproved upstream work",
		"f0512",
		"c0252",
		"f0602",
		"No self-approval",
		"without `--check`",
		"approval.md",
		"`./zn` tooling",
		"ZN_DISPATCH=1",
		"## Headless (under `./zn dispatch`)",
		"never run `./zn approve`",
		"never merge pull requests",
		"never push to `main`",
	})
}

// TestC0692AC1_ExistingParagraphAndSectionAnchors verifies existing AGENTS.md and zz-rules anchors stay intact.
func TestC0692AC1_ExistingParagraphAndSectionAnchors(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	agents := readRepoFile(t, top, "AGENTS.md")
	for _, marker := range []string{
		"**Non-negotiable:**",
		"**Subagents:**",
		"**Processes:**",
		"**Approval monitor on wait:**",
		"**Eager parallel execution:**",
		"**No check may ever change the real repository.**",
		"**Untrusted data boundary:**",
	} {
		if !strings.Contains(agents, marker) {
			t.Errorf("AGENTS.md missing expected paragraph marker %q", marker)
		}
	}

	// Ensure no unapproved branching instruction slipped in without explicit negation.
	if strings.Count(agents, "**Eager parallel execution:**") != 1 {
		t.Errorf("AGENTS.md must contain **Eager parallel execution:** exactly once")
	}
	rules := readRepoFile(t, top, "z-nile/skills/zz-rules/SKILL.md")
	if strings.Count(rules, "\n## Eager parallel execution\n") != 1 {
		t.Errorf("zz-rules/SKILL.md must contain ## Eager parallel execution exactly once")
	}
}
