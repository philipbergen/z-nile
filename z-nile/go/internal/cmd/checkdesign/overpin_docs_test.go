package checkdesign

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	overpinHTMLCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	overpinSpaceRe       = regexp.MustCompile(`\s+`)
)

func overpinSection(text, heading string) string {
	norm := "\n" + text
	i := strings.Index(norm, "\n"+heading)
	if i < 0 {
		return ""
	}
	rest := norm[i+1:]
	if j := strings.Index(rest[len(heading):], "\n## "); j >= 0 {
		return rest[:len(heading)+j]
	}
	return rest
}

func overpinNormalize(s string) string {
	s = overpinHTMLCommentRe.ReplaceAllString(s, " ")
	s = strings.ToLower(s)
	return overpinSpaceRe.ReplaceAllString(s, " ")
}

func overpinRequireAnchors(t *testing.T, where, text string, anchors ...string) {
	t.Helper()
	norm := overpinNormalize(text)
	for _, a := range anchors {
		if !strings.Contains(norm, strings.ToLower(a)) {
			t.Errorf("%s is missing anchor phrase %q", where, a)
		}
	}
}

func overpinSkillsDir(t *testing.T) string {
	t.Helper()
	// affected: z-nile/skills/z-design/SKILL.md, z-nile/skills/zz-review/SKILL.md
	skills := filepath.Join("..", "..", "..", "..", "skills")
	info, err := os.Stat(skills)
	if err != nil || !info.IsDir() {
		t.Skip("the module stands alone, without z-nile's skills")
	}
	return skills
}

func TestOverpinDocs(t *testing.T) {
	t.Parallel()
	skills := overpinSkillsDir(t)

	zDesignBytes, err := os.ReadFile(filepath.Join(skills, "z-design", "SKILL.md"))
	if err != nil {
		t.Fatalf("read z-design/SKILL.md: %v", err)
	}
	zDesignSec := overpinSection(string(zDesignBytes), "## 4. Write the executable acceptance")
	if zDesignSec == "" {
		t.Fatal(`z-nile/skills/z-design/SKILL.md is missing "## 4. Write the executable acceptance"`)
	}
	overpinRequireAnchors(t, "z-design section 4", zDesignSec,
		"new designs only",
		"retroactively rewrite",
		"owned contract",
		"full prompt prose",
		"exact file counts",
		"internal helper filenames",
		"structural invariants",
		"anchor phrases",
		"adjacent surface",
		"high",
		"design mode",
		"black-box",
		"one test per checked",
		"acn",
		"*_test.go",
		"stub-fixture",
		"normal",
		"risky",
		"synthetic",
		"throwaway implementation",
		"reachable",
		"satisfiable",
		"./zn run --time",
	)

	zzReviewBytes, err := os.ReadFile(filepath.Join(skills, "zz-review", "SKILL.md"))
	if err != nil {
		t.Fatalf("read zz-review/SKILL.md: %v", err)
	}
	zzReviewSec := overpinSection(string(zzReviewBytes), "## Design mode")
	if zzReviewSec == "" {
		t.Fatal(`z-nile/skills/zz-review/SKILL.md is missing "## Design mode"`)
	}
	overpinRequireAnchors(t, "zz-review Design mode", zzReviewSec,
		"over-pinning",
		"adjacent surface",
		"owned contract",
		"high",
		"structural invariants",
		"anchor phrases",
		"stub-fixture",
		"normal",
		"risky",
		"throwaway implementation",
		"reachable",
		"satisfiable",
		"new designs only",
		"black-box",
		"one test per checked",
		"acn",
		"*_test.go",
	)
}
