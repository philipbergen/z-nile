package c0720_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ac1RepoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0720_TOP"); top != "" {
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

func ac1Read(t *testing.T, top, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func ac1Section(t *testing.T, doc, heading, where string) string {
	t.Helper()
	norm := "\n" + doc
	needle := "\n" + heading
	idx := strings.Index(norm, needle)
	if idx < 0 {
		t.Fatalf("%s missing heading %q", where, heading)
	}
	rest := norm[idx+1:]
	if end := strings.Index(rest[len(heading):], "\n## "); end >= 0 {
		return rest[:len(heading)+end]
	}
	return rest
}

func ac1RequireAll(t *testing.T, where, text string, needles ...string) {
	t.Helper()
	lower := strings.ToLower(text)
	for _, n := range needles {
		if !strings.Contains(lower, strings.ToLower(n)) {
			t.Errorf("%s missing anchor phrase %q", where, n)
		}
	}
}

// TestC0720AC1_SkillRulesRequireGoAcceptanceForZnile verifies zz-test and z-design require Go (*_test.go) acceptance
// tests for every new or redesigned z-nile issue while keeping Roblox projects on .spec.luau and documenting the
// risk: easy EasyNote boundary.
func TestC0720AC1_SkillRulesRequireGoAcceptanceForZnile(t *testing.T) {
	t.Parallel()
	top := ac1RepoTop(t)

	zDesign := ac1Read(t, top, "z-nile/skills/z-design/SKILL.md")
	zDesignSec := ac1Section(t, zDesign, "## 4. Write the executable acceptance", "z-design/SKILL.md")
	ac1RequireAll(t, "z-design section 4", zDesignSec,
		"z-nile",
		"new or redesigned",
		"*_test.go",
		"go",
		".spec.luau",
		"pickman",
		"EasyNote",
	)

	zzTest := ac1Read(t, top, "z-nile/skills/zz-test/SKILL.md")
	zzTestAcc := ac1Section(t, zzTest, "## Acceptance checks", "zz-test/SKILL.md")
	ac1RequireAll(t, "zz-test Acceptance checks", zzTestAcc,
		"z-nile",
		"new or redesigned",
		"*_test.go",
		"go",
		".spec.luau",
		"pickman_signal_jail",
	)
	ac1RequireAll(t, "zz-test suspension note", zzTest,
		"internal/znguards",
		"suspend.GUARDS",
	)
}
