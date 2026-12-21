// c0359 AC4: z-nile/skills/zz-rules/SKILL.md records under ## Landing a change that CI green is not the gate and
// that whoever merges by hand first runs stylua --check and selene --quiet over the PR head's changed .luau files,
// citing the 2026-11-15 incident and c0292's E3, while preserving c0172/merge.spec.luau constraints.
// SEQUESTERED: check.sh runs it with C0359_TOP set.
package c0359_ac4_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestC0359AC4_ZzRulesStaticGateRule(t *testing.T) {
	t.Parallel()
	top := os.Getenv("C0359_TOP")
	if top == "" {
		t.Fatal("C0359_TOP is not set")
	}
	raw, err := os.ReadFile(filepath.Join(top, "z-nile", "skills", "zz-rules", "SKILL.md"))
	if err != nil {
		t.Fatalf("read zz-rules/SKILL.md: %v", err)
	}
	text := string(raw)

	padded := "\n" + text
	start := strings.Index(padded, "\n## Landing a change\n")
	if start < 0 {
		t.Fatal("missing section '## Landing a change'")
	}
	rest := padded[start+len("\n## Landing a change\n"):]
	end := strings.Index(rest, "\n## ")
	sec := rest
	if end >= 0 {
		sec = rest[:end]
	}

	mustHave := []string{
		"stylua --check",
		"selene",
		"2026-11-15",
		"c0292",
		"#397",
		"#399",
		"#408",
		"#417",
		"#433",
		"E3",
		"origin/main...HEAD",
	}
	for _, needle := range mustHave {
		if !strings.Contains(sec, needle) {
			t.Errorf("## Landing a change missing %q", needle)
		}
	}
	if !strings.Contains(strings.ToLower(sec), "not the gate") {
		t.Error("## Landing a change must state that CI green is not the gate")
	}

	// Preserve c0172/merge.spec.luau and c0152/docs_test.go constraints on zz-rules/SKILL.md.
	if !strings.Contains(text, "That is the verification. A merge does not read GitHub Actions.") {
		t.Error("zz-rules/SKILL.md dropped c0172 required sentence")
	}
	for _, banned := range []string{"green CI", "missing CI", "statusCheckRollup", "ci-verify"} {
		if strings.Contains(text, banned) {
			t.Errorf("zz-rules/SKILL.md must not contain %q (pinned absent by c0172/merge.spec.luau / c0152/docs_test.go)", banned)
		}
	}
}
