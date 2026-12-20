package f0533_acceptance_test

// AC4: the model-free doc audit: dead paths and unknown ./zn subcommands with their place, and none from fenced, planned,
// placeholder, .cache or ignored spans.

import (
	"strings"
	"testing"
)

// deadRefs is the report's Dead references subsection.
func deadRefs(report string) string {
	sec := section(report, "Doc audit")
	i := strings.Index(sec, "### Dead references\n")
	if i < 0 {
		return ""
	}
	rest := sec[i:]
	if j := strings.Index(rest, "\n### Contradictions"); j >= 0 {
		rest = rest[:j+1]
	}
	return rest
}

func TestF0533DeadPathsAndCommands(t *testing.T) {
	f := newFixture(t)
	f.write(f.main, "z-nile/skills/zz-demo/SKILL.md", skillDoc+"Old home: `z-nile/skills/zz-demo/gone-folder/`.\n", 0o644)
	f.write(f.main, "pickman/game-design.md", "# game\nSee `pickman/src/gone.luau` and `pickman/src/here`.\n", 0o644)
	f.write(f.main, "pickman/src/here.luau", "--!strict\n", 0o644)
	f.commitPush("more docs")
	dead := deadRefs(f.mustDream(nil))
	for _, want := range []string{
		"- `AGENTS.md:2` command `./zn nosuchcmd`: zn has no `nosuchcmd`",
		"- `AGENTS.md:3` path `z-nile/gone.sh` does not exist",
		"- `z-nile/skills/zz-demo/SKILL.md:3` path `z-nile/skills/zz-demo/gone-folder/` does not exist",
	} {
		if !strings.Contains(dead, want) {
			t.Errorf("Dead references lacks %q:\n%s", want, dead)
		}
	}
	if strings.Contains(dead, "`./zn sync`") || strings.Contains(dead, "z-nile/check.sh") || strings.Contains(dead, "zz-demo/SKILL.md`") {
		t.Errorf("Dead references lists a command zn has or a path that exists:\n%s", dead)
	}
	// pickman is not a registered project in this fixture, so its game-design.md is not an instruction doc
	if strings.Contains(dead, "pickman/") {
		t.Errorf("Dead references read a doc of an unregistered folder:\n%s", dead)
	}
}

func TestF0533PlannedLinesAndPlaceholdersAreNotDead(t *testing.T) {
	f := newFixture(t)
	f.write(f.main, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n"+
		"[[project]]\nname = \"pickman\"\nroot = \"pickman/.tracker\"\n", 0o644)
	f.write(f.main, "pickman/.tracker/issues/.gitkeep", "", 0o644)
	f.write(f.main, "pickman/game-design.md", "# game\nSee `src/gone.luau`, `src/here` and `pickman/src/here`.\n", 0o644)
	f.write(f.main, "pickman/src/here.luau", "--!strict\n", 0o644)
	f.write(f.main, "pickman/skills/pickman-demo/SKILL.md", "# pickman-demo\nRun `./zn work` from `pickman/check.sh`.\n", 0o644)
	f.commitPush("a second project")
	report := f.mustDream(nil)
	dead := deadRefs(report)
	for _, never := range []string{"fenced-gone", "planned-gone", "x.luau", ".cache/run.log", "ignored-out", "src/here", "./zn work"} {
		if strings.Contains(dead, never) {
			t.Errorf("Dead references lists %q (fenced, planned, a placeholder, .cache, ignored, existing or a known command):\n%s", never, dead)
		}
	}
	for _, want := range []string{
		"- `pickman/game-design.md:2` path `src/gone.luau` does not exist",
		"- `pickman/skills/pickman-demo/SKILL.md:2` path `pickman/check.sh` does not exist",
	} {
		if !strings.Contains(dead, want) {
			t.Errorf("Dead references lacks %q (a registered home's docs, paths read from that home too):\n%s", want, dead)
		}
	}
	if !strings.Contains(report, "5 instruction docs") {
		t.Errorf("the Read line does not count the 5 instruction docs (AGENTS.md, the README, zz-demo, pickman-demo and pickman's game-design.md):\n%s", report)
	}
}

func TestF0533NamesWithoutAnExtensionAndToolFiles(t *testing.T) {
	f := newFixture(t)
	f.write(f.main, "z-nile/skills/zz-demo/SKILL.md", skillDoc+
		"The marker `.trackers/__root__`, the package `z-nile/ast` and the file `z-nile/nofile.txt`.\n"+
		"Consent is kept in `.trackers/z-nile/model-consent.md`.\n", 0o644)
	f.write(f.main, "z-nile/go/internal/consent/consent.go", "package consent\n\nconst File = \"model-consent.md\"\n", 0o644)
	f.write(f.main, "z-nile/go/internal/consent/consent_test.go", "package consent\n\nconst testOnly = \"nofile.txt\"\n", 0o644)
	f.commitPush("names and tool files")
	dead := deadRefs(f.mustDream(nil))
	for _, want := range []string{
		"- `z-nile/skills/zz-demo/SKILL.md:3` path `z-nile/nofile.txt` does not exist",
		"- `z-nile/skills/zz-demo/SKILL.md:4` path `.trackers/z-nile/model-consent.md` may not exist yet (z-nile's Go source names it)",
	} {
		if !strings.Contains(dead, want) {
			t.Errorf("Dead references lacks %q:\n%s", want, dead)
		}
	}
	for _, never := range []string{"__root__", "z-nile/ast`", "model-consent.md` does not exist"} {
		if strings.Contains(dead, never) {
			t.Errorf("Dead references lists %q (a name with no extension, or a file the tooling's Go source names):\n%s", never, dead)
		}
	}
}
