package c0665_acceptance_test

// Sequestered black-box acceptance checks for c0665 (Go only, one Test per Checked ACn).
// Check env vars allow running the stub-fixture sanity check against a minimal synthetic tree:
//   C0665_TOP        repository root override (defaults to `git rev-parse --show-toplevel`)
//   C0665_ACCEPT_DIR acceptance directory override (defaults to the directory holding this file)

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

var (
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	spaceRe       = regexp.MustCompile(`\s+`)
)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0665_TOP"); top != "" {
		return top
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo top (set C0665_TOP for synthetic fixtures): %v", err)
	}
	return strings.TrimSpace(string(out))
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoTop(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func section(text, heading string) string {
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

func normalize(s string) string {
	s = htmlCommentRe.ReplaceAllString(s, " ")
	s = strings.ToLower(s)
	return spaceRe.ReplaceAllString(s, " ")
}

func requireAnchors(t *testing.T, where, text string, anchors ...string) {
	t.Helper()
	norm := normalize(text)
	for _, a := range anchors {
		if !strings.Contains(norm, strings.ToLower(a)) {
			t.Errorf("%s is missing anchor phrase %q", where, a)
		}
	}
}

func TestAC1_ZDesignAntiOverpinRules(t *testing.T) {
	t.Parallel()
	doc := readRepoFile(t, "z-nile/skills/z-design/SKILL.md")
	sec := section(doc, "## 4. Write the executable acceptance")
	if sec == "" {
		t.Fatal(`z-nile/skills/z-design/SKILL.md is missing "## 4. Write the executable acceptance"`)
	}
	requireAnchors(t, "z-design section 4", sec,
		"new designs only",
		"retroactively rewrite",
		"owned contract",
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
}

func TestAC2_ZZReviewDesignModeOverpinCheck(t *testing.T) {
	t.Parallel()
	doc := readRepoFile(t, "z-nile/skills/zz-review/SKILL.md")
	sec := section(doc, "## Design mode")
	if sec == "" {
		t.Fatal(`z-nile/skills/zz-review/SKILL.md is missing "## Design mode"`)
	}
	requireAnchors(t, "zz-review Design mode", sec,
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

func TestAC3_GoUnitTestAndAffectedWiring(t *testing.T) {
	t.Parallel()

	// 1. acceptance/ holds no .luau files (Go only).
	accDir := os.Getenv("C0665_ACCEPT_DIR")
	if accDir == "" {
		_, self, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("runtime.Caller failed; set C0665_ACCEPT_DIR")
		}
		accDir = filepath.Dir(self)
	}
	entries, err := os.ReadDir(accDir)
	if err != nil {
		t.Fatalf("read acceptance dir %s: %v", accDir, err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".luau") {
			t.Errorf("acceptance dir %s contains forbidden Luau file %s", accDir, e.Name())
		}
	}

	// 2. Editable Go unit test exists and pins both skills with modtest directives.
	unitTest := readRepoFile(t, "z-nile/go/internal/cmd/checkdesign/overpin_docs_test.go")
	for _, want := range []string{
		"t.Parallel()",
		"// affected:",
		"z-nile/skills/z-design/SKILL.md",
		"z-nile/skills/zz-review/SKILL.md",
	} {
		if !strings.Contains(unitTest, want) {
			t.Errorf("overpin_docs_test.go is missing %q", want)
		}
	}

	// 3. goaffected WatchedScripts maps both skill files to internal/cmd/checkdesign.
	ga := readRepoFile(t, "z-nile/go/internal/goaffected/goaffected.go")
	for _, skill := range []string{
		"z-nile/skills/z-design/SKILL.md",
		"z-nile/skills/zz-review/SKILL.md",
	} {
		rowRe := regexp.MustCompile(`\{\s*"` + regexp.QuoteMeta(skill) + `"\s*,\s*\[\]string\{[^}]*"internal/cmd/checkdesign"[^}]*\}\s*\}`)
		if !rowRe.MatchString(ga) {
			t.Errorf("goaffected.go WatchedScripts is missing row mapping %s -> internal/cmd/checkdesign", skill)
		}
	}
}
