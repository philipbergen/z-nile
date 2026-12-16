package f0530_acceptance_test

// AC4: the template, the skills, the README and the final review's brief say what the two notes are and who reads the Avoid lists.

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
	for _, n := range needles {
		if !strings.Contains(text, n) {
			t.Errorf("%s is missing %q", where, n)
		}
	}
}

var commentRe = regexp.MustCompile(`(?s)<!--.*?-->`)

func TestAC4_TemplateCarriesSteelmanAndTheAvoidSlot(t *testing.T) {
	tpl := repoFile(t, "z-nile/templates/issue/doc.md")
	sol, steel, design := strings.Index(tpl, "\n## Solution\n"), strings.Index(tpl, "\n## Steelman\n"), strings.Index(tpl, "\n## Design\n")
	if sol < 0 || steel < 0 || design < 0 || !(sol < steel && steel < design) {
		t.Fatalf("the template needs \"## Steelman\" between \"## Solution\" and \"## Design\" (at %d, %d, %d)", sol, steel, design)
	}
	section := tpl[steel:design]
	mustHave(t, "the template's Steelman comment", section, "Premise:", "Simpler:", "none found", "z-idea", "z-design")
	visible := commentRe.ReplaceAllString(tpl, "")
	if strings.Contains(visible, "## Avoid / Tried & rejected") {
		t.Error("the template must not carry an empty Avoid section: it is added when the first rejection is recorded")
	}
	if !strings.Contains(tpl, "## Avoid / Tried & rejected") || !strings.Contains(tpl, "- YYYY-MM-DD, ") {
		t.Error("the template's comment must name the optional \"## Avoid / Tried & rejected\" section and its entry form")
	}
}

func TestAC4_SkillsSayWhoWritesAndReads(t *testing.T) {
	idea := repoFile(t, "z-nile/skills/z-idea/SKILL.md")
	mustHave(t, "z-idea", idea, "## Steelman", "`Premise:`", "none found", "c0260", "f0513")
	designSkill := repoFile(t, "z-nile/skills/z-design/SKILL.md")
	mustHave(t, "z-design", designSkill, "`Simpler:`", "## Avoid / Tried & rejected", "Avoid override (user, YYYY-MM-DD)",
		"Steelman and Avoid")
	review := repoFile(t, "z-nile/skills/zz-review/SKILL.md")
	mustHave(t, "zz-review Design mode", between(review, "## Design mode", "## "), "**Avoid list**", "Avoid override (user, YYYY-MM-DD)")
	mustHave(t, "zz-review Code mode", between(review, "## Code mode", "## "), "**Avoid list**", "c0394")
}

func TestAC4_ReadmeMapsEachProjectToItsList(t *testing.T) {
	readme := repoFile(t, "z-nile/README.md")
	section := between(readme, "## Steelman and Avoid", "## ")
	if section == "" {
		t.Fatal(`z-nile/README.md needs a "## Steelman and Avoid" section`)
	}
	mustHave(t, "README Steelman and Avoid", section, "Premise:", "Simpler:", "z-nile/README.md", "arcade/architecture.md",
		"<home>/game-design.md", "Avoid override (user, YYYY-MM-DD)", "- YYYY-MM-DD, ")
}

func TestAC4_FinalBriefNamesTheAvoidCheck(t *testing.T) {
	src := repoFile(t, "z-nile/go/internal/dispatch/prompt.go")
	block := regexp.MustCompile(`(?s)var codeChecks = \[\]string\{(.*?)\n\}`).FindStringSubmatch(src)
	if block == nil || !strings.Contains(block[1], `"Avoid list",`) {
		t.Error(`internal/dispatch's codeChecks must name "Avoid list", so the final review's brief names the check`)
	}
}
