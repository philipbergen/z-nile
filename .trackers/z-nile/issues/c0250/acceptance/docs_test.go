package escalation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func c0250Read(t *testing.T, rel string) string {
	t.Helper()
	root := os.Getenv("ZN_ROOT")
	if root == "" {
		t.Fatal("ZN_ROOT is not set: run this through the ticket's check.sh")
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func c0250MustContain(t *testing.T, where, text string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(text, n) {
			t.Errorf("%s missing %q", where, n)
		}
	}
}

func TestC0250DocsBlockAndResolve(t *testing.T) {
	t.Parallel()
	rules := c0250Read(t, "z-nile/skills/zz-rules/SKILL.md")
	c0250MustContain(t, "zz-rules", rules,
		"blocked",
		"escalation.md",
		"./zn block",
		"./zn resolve",
		"./zn rulings",
		"quota_cap_hours",
		"tripwire",
		"--said",
		"do not run `./zn done`",
		"no further review round may run",
	)
	work := c0250Read(t, "z-nile/skills/z-work/SKILL.md")
	c0250MustContain(t, "z-work", work,
		"escalation.md",
		"./zn block",
		"--layer",
		"A human decision is answered with a recorded guess",
		"Never narrow scope to get green.",
	)
	if embedded := c0250Read(t, "z-nile/go/internal/cmd/work/z-work.md"); embedded != work {
		t.Error("z-nile/go/internal/cmd/work/z-work.md is not byte-identical to z-nile/skills/z-work/SKILL.md")
	}
	for _, skill := range []string{"z-design", "z-raft", "zz-execute"} {
		c0250MustContain(t, skill, c0250Read(t, "z-nile/skills/"+skill+"/SKILL.md"), "escalation.md", "## Resolution")
	}
	c0250MustContain(t, "z-stop", c0250Read(t, "z-nile/skills/z-stop/SKILL.md"), "resolve", "abort")
	c0250MustContain(t, "zz-review", c0250Read(t, "z-nile/skills/zz-review/SKILL.md"), "escalation.md", "./zn block")
	c0250MustContain(t, "prompt.md", c0250Read(t, "z-nile/templates/prompt.md"), "Under `./zn dispatch` do not run `./zn done`", "./zn block")
	readme := c0250Read(t, "z-nile/README.md")
	c0250MustContain(t, "README.md", readme,
		"*exists* (c0250)",
		"quota_cap_hours",
		"next raft that does not depend on the blocked one",
		"| `blocked`, `escalation.md`, `./zn resolve` | c0250 | exists |",
	)
}
