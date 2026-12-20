package f0533_acceptance_test

// AC10: zz-rules allows ./zn dream in the main checkout and has its row; the README's Roadmap has the f0533 row.

import (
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
	if !strings.Contains(allowed, "\n   - `./zn dream` and `./zn dream schedule on|off|status`, which write only the ignored `.cache/dream/`") {
		t.Errorf("the main checkout's list does not allow ./zn dream as the Design's Text states:\n%s", allowed)
	}
	row := ""
	for _, line := range strings.Split(rules, "\n") {
		if strings.HasPrefix(line, "| dream | ") {
			row = line
		}
	}
	for _, want := range []string{"`./zn dream [--since 1d\\|7d] [--cli <name>]`", "`.cache/dream/<YYYY-MM-DD>.md`",
		"`doc audit skipped: <why>`", "launchd on macOS, cron on Linux", "(f0533)"} {
		if !strings.Contains(row, want) {
			t.Errorf("zz-rules' dream row lacks %q:\n%s", want, row)
		}
	}
	readme := repoFile(t, "z-nile/README.md")
	if strings.Count(readme, "\n| nightly dream: `./zn dream`, `./zn dream schedule` | f0533 | exists |\n") != 1 {
		t.Error("the README's Roadmap does not have the one f0533 row")
	}
}
