package f0533_acceptance_test

// AC10: zz-rules allows ./zn dream in the main checkout and has its row; the README's Roadmap has the f0533 row.

import (
	"regexp"
	"strings"
	"testing"
)

func TestF0533DocsNameDream(t *testing.T) {
	rules := repoFile(t, "z-nile/skills/zz-rules/SKILL.md")
	start := strings.Index(rules, "The complete list of commands that may run there:\n")
	end := strings.Index(rules, "\n   The tracker enforces")
	if start < 0 || end < start {
		t.Fatal("zz-rules lost its list of the commands the main checkout allows")
	}
	allowed := rules[start:end]
	bullet := ""
	for _, line := range strings.Split(allowed, "\n") {
		if strings.HasPrefix(line, "   - `zn dream`") {
			bullet = line
			break
		}
	}
	if bullet == "" {
		t.Errorf("the main checkout's list does not allow ./zn dream:\n%s", allowed)
	} else {
		for _, want := range []string{"`zn dream`", "`zn dream schedule on|off|status`", "`.cache/dream/`"} {
			if !strings.Contains(bullet, want) {
				t.Errorf("the main checkout's ./zn dream bullet lacks %q:\n%s", want, bullet)
			}
		}
	}
	row := ""
	for _, line := range strings.Split(rules, "\n") {
		if strings.HasPrefix(line, "| dream | ") {
			row = line
		}
	}
	if !strings.Contains(row, "`zn dream [--since 1d\\|7d] [--cli <name>]`") &&
		!strings.Contains(row, "`zn dream [--since <N><d\\|w\\|m\\|q\\|y>] [--cli <name>]`") {
		t.Errorf("zz-rules' dream row lacks --since usage:\n%s", row)
	}
	for _, want := range []string{"`.cache/dream/<YYYY-MM-DD>.md`",
		"`doc audit skipped: <why>`", "launchd on macOS, cron on Linux"} {
		if !strings.Contains(row, want) {
			t.Errorf("zz-rules' dream row lacks %q:\n%s", want, row)
		}
	}
	if !regexp.MustCompile(`\([^)]*\bf0533\b[^)]*\)`).MatchString(row) {
		t.Errorf("zz-rules' dream row lacks parenthesized f0533 ticket tag:\n%s", row)
	}
	readme := repoFile(t, "z-nile/README.md")
	if strings.Count(readme, "\n| nightly dream: `./zn dream`, `./zn dream schedule` | f0533 | exists |\n") != 1 {
		t.Error("the README's Roadmap does not have the one f0533 row")
	}
}
