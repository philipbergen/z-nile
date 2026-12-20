package f0531_acceptance_test

// AC4: z-design, z-work's guess mode and zz-review read taste.md (zz-review quotes the line a change breaks and never edits the file),
// z-approve and zz-rules say what --taste and `taste mine` do, the README states the formats, zz-arch names the reader, and the final
// review's brief names the check.

import (
	"regexp"
	"strings"
	"testing"
)

// between returns text from the first line that starts with from up to the next line that starts with to ("" when from is missing).
func between(text, from, to string) string {
	i := strings.Index(text, "\n"+from)
	if i < 0 {
		return ""
	}
	rest := text[i+1:]
	if j := strings.Index(rest[len(from):], "\n"+to); j >= 0 {
		return rest[:len(from)+j]
	}
	return rest
}

func mustHave(t *testing.T, where, text string, needles ...string) {
	t.Helper()
	if text == "" {
		t.Errorf("%s: the section is missing", where)
		return
	}
	for _, n := range needles {
		if !strings.Contains(text, n) {
			t.Errorf("%s is missing %q", where, n)
		}
	}
}

func TestAC4_DesignWorkAndReviewReadTaste(t *testing.T) {
	design := repoFile(t, "z-nile/skills/z-design/SKILL.md")
	mustHave(t, "z-design step 2", between(design, "## 2. ", "## 3. "), "**Taste** (f0531)", "`taste.md`", "brief")
	work := repoFile(t, "z-nile/skills/z-work/SKILL.md")
	mustHave(t, "z-work Guess mode", between(work, "## Guess mode", "## "), "**Taste** (f0531)", "`taste.md`")
	review := repoFile(t, "z-nile/skills/zz-review/SKILL.md")
	mustHave(t, "zz-review Design mode", between(review, "## Design mode", "## "), "**Taste** (f0531)", "`taste.md`",
		"never edits `taste.md`", "**medium**")
	mustHave(t, "zz-review Code mode", between(review, "## Code mode", "## "), "**Taste**", "`taste.md`")
}

func TestAC4_ApproveAndRulesSayWhatTasteWrites(t *testing.T) {
	approve := repoFile(t, "z-nile/skills/z-approve/SKILL.md")
	mustHave(t, "z-approve", approve, "--taste", "taste-candidates.md")
	rules := repoFile(t, "z-nile/skills/zz-rules/SKILL.md")
	mustHave(t, "zz-rules", rules, "./zn taste mine [--last N]", "--taste", ".cache/taste-candidates.md")
	arch := repoFile(t, "z-nile/skills/zz-arch/SKILL.md")
	mustHave(t, "zz-arch", arch, "`internal/taste`")
}

func TestAC4_ReadmeStatesTheFormats(t *testing.T) {
	readme := repoFile(t, "z-nile/README.md")
	mustHave(t, "README Owner taste", between(readme, "## Owner taste", "## "), "`taste.md`", "60", "TestRepositoryTasteWithinCap",
		"`## Always`", "`## Never`", "`## Loved`", "`## Hated`", "`## The bar`",
		"- <the rule> (YYYY-MM-DD, <item id>[ <where in it>])",
		"- <the example>: <why, one line> (YYYY-MM-DD, <item id>[ <where in it>])",
		"- YYYY-MM-DD, <ticket>[ G<n>] run <run>: <the rule>",
		"- YYYY-MM-DD, <item id> <Ruled|Scope decision|Decided> line <n>: <the owner's words>",
		"- YYYY-MM-DD, <item id> rework W<n>: <the owner's words>",
		"./zn taste mine [--last N]", "--taste", ".cache/taste-candidates.md")
}

func TestAC4_FinalBriefNamesTheTasteCheck(t *testing.T) {
	src := repoFile(t, "z-nile/go/internal/dispatch/prompt.go")
	block := regexp.MustCompile(`(?s)var codeChecks = \[\]string\{(.*?)\n\}`).FindStringSubmatch(src)
	if block == nil || !strings.Contains(block[1], `"Taste",`) {
		t.Error(`internal/dispatch's codeChecks must name "Taste", so the final review's brief names the check`)
	}
}
