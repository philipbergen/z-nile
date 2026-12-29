// Black-box acceptance tests for c0846 (one test per checked AC1..AC2).
// Verifies the 6 residual skill-prose lines and 6 distinct user-facing refusal strings (7 lines)
// in z-nile/go/internal/plumbing use publish/merge wording and keep bare zn (no ./zn).
package c0846_acceptance_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func c0846Top(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0846_TOP")
	if top == "" {
		t.Fatal("C0846_TOP is not set (check.sh sets it to the checkout)")
	}
	return top
}

func c0846Read(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(c0846Top(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func findLineContaining(text string, needles ...string) (string, bool) {
	for _, line := range strings.Split(text, "\n") {
		matched := true
		for _, n := range needles {
			if !strings.Contains(line, n) {
				matched = false
				break
			}
		}
		if matched {
			return line, true
		}
	}
	return "", false
}

func TestC0846AC1_SkillProseWording(t *testing.T) {
	t.Parallel()

	type lineRule struct {
		file    string
		label   string
		anchors []string
		forbid  *regexp.Regexp
		require *regexp.Regexp
	}

	rules := []lineRule{
		{
			file:    "z-nile/skills/z-raft/SKILL.md",
			label:   "z-raft Progress display stages",
			anchors: []string{"Stages: plan, claim and group, design each raft, coherence review,"},
			forbid:  regexp.MustCompile(`(?i)\bland(?:s|ed|ing)?\b`),
			require: regexp.MustCompile(`(?i)\b(?:merge|publish)\b`),
		},
		{
			file:    "z-nile/skills/zz-rules/SKILL.md",
			label:   "zz-rules close --carry row",
			anchors: []string{"`--carry` writes the same edit", "the branch's pull request"},
			forbid:  regexp.MustCompile(`the branch's pull request lands it`),
			require: regexp.MustCompile(`the branch's pull request merges it`),
		},
		{
			file:    "z-nile/skills/zz-rules/SKILL.md",
			label:   "zz-rules unfold row",
			anchors: []string{"The route back to z-design for a rafted issue, during a rafting or after it"},
			forbid:  regexp.MustCompile(`after it landed`),
			require: regexp.MustCompile(`after it merged`),
		},
		{
			file:    "z-nile/skills/zz-rules/SKILL.md",
			label:   "zz-rules PR is the visible record",
			anchors: []string{"(verdict and findings by severity)"},
			forbid:  regexp.MustCompile(`a review file lands`),
			require: regexp.MustCompile(`a review file (?:is posted|is committed|is pushed|merges)`),
		},
		{
			file:    "z-nile/skills/zz-rules/SKILL.md",
			label:   "zz-rules Provenance Merging command list",
			anchors: []string{"the commands that merge for you do the same:"},
			forbid:  regexp.MustCompile("`land`"),
			require: regexp.MustCompile("`publish`"),
		},
		{
			file:    "z-nile/skills/zz-rules/SKILL.md",
			label:   "zz-rules Cutover preps sentence",
			anchors: []string{"A prep that was open before this landed exists only on its branch"},
			forbid:  regexp.MustCompile(`(?i)\bLand such preps first\b`),
			require: regexp.MustCompile(`(?i)\bMerge such preps first\b`),
		},
	}

	cache := map[string]string{}
	for _, r := range rules {
		text, ok := cache[r.file]
		if !ok {
			text = c0846Read(t, r.file)
			cache[r.file] = text
		}
		line, found := findLineContaining(text, r.anchors...)
		if !found {
			t.Errorf("%s (%s): could not find line matching anchors %v", r.label, r.file, r.anchors)
			continue
		}
		if r.forbid.MatchString(line) {
			t.Errorf("%s (%s): residual non-done land wording matches %s in: %s", r.label, r.file, r.forbid, line)
		}
		if !r.require.MatchString(line) {
			t.Errorf("%s (%s): expected line to match %s in: %s", r.label, r.file, r.require, line)
		}
	}
}

func goStringLiterals(t *testing.T, rel string) []string {
	t.Helper()
	full := filepath.Join(c0846Top(t), filepath.FromSlash(rel))
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, full, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	var out []string
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatalf("unquote %s in %s: %v", lit.Value, rel, err)
		}
		out = append(out, s)
		return true
	})
	return out
}

func TestC0846AC2_PlumbingRefusalStrings(t *testing.T) {
	t.Parallel()

	type litRule struct {
		file    string
		label   string
		forbid  string
		require *regexp.Regexp
	}

	rules := []litRule{
		{
			file:    "z-nile/go/internal/plumbing/pack.go",
			label:   "pack.go symlink refusal",
			forbid:  "%s: a link is never a stage's to land",
			require: regexp.MustCompile(`^%s: a link is never a stage's to (?:publish|merge)$`),
		},
		{
			file:    "z-nile/go/internal/plumbing/stage.go",
			label:   "stage.go wrong-kind open stage refusal",
			forbid:  "%s has a %s stage open, not a %s one: land it, or zn stage drop %s",
			require: regexp.MustCompile(`^%s has a %s stage open, not a %s one: (?:publish|merge) it, or zn stage drop %s$`),
		},
		{
			file:    "z-nile/go/internal/plumbing/validate.go",
			label:   "validate.go config/authority refusal",
			forbid:  "%s: git's configuration or a setting that grants authority is never a stage's to land",
			require: regexp.MustCompile(`^%s: git's configuration or a setting that grants authority is never a stage's to (?:publish|merge)$`),
		},
		{
			file:    "z-nile/go/internal/plumbing/validate.go",
			label:   "validate.go CollectDelta symlink refusal",
			forbid:  "%s: a link is never a stage's to land",
			require: regexp.MustCompile(`^%s: a link is never a stage's to (?:publish|merge)$`),
		},
		{
			file:    "z-nile/go/internal/plumbing/validate.go",
			label:   "validate.go worktreeAdvice constant",
			forbid:  "land via worktree and pull request (zn worktree prep-<slug>), so the doc-pin gates run",
			require: regexp.MustCompile(`^(?:publish|merge) via worktree and pull request \(zn worktree prep-<slug>\), so the doc-pin gates run$`),
		},
		{
			file:    "z-nile/go/internal/plumbing/validate.go",
			label:   "validate.go other item file refusal",
			forbid:  "%s: another item's file (%s) is never %s's prep's to land: %s",
			require: regexp.MustCompile(`^%s: another item's file \(%s\) is never %s's prep's to (?:publish|merge): %s$`),
		},
		{
			file:    "z-nile/go/internal/plumbing/validate.go",
			label:   "validate.go ValidatePrepEntries symlink refusal",
			forbid:  "%s: a link is never a prep's to land",
			require: regexp.MustCompile(`^%s: a link is never a prep's to (?:publish|merge)$`),
		},
	}

	litsByFile := map[string][]string{}
	for _, rel := range []string{
		"z-nile/go/internal/plumbing/pack.go",
		"z-nile/go/internal/plumbing/stage.go",
		"z-nile/go/internal/plumbing/validate.go",
	} {
		lits := goStringLiterals(t, rel)
		litsByFile[rel] = lits
		for _, s := range lits {
			if strings.Contains(s, "./zn") {
				t.Errorf("%s: string literal contains ./zn (must use bare zn per c0734): %q", rel, s)
			}
		}
	}

	for _, r := range rules {
		lits := litsByFile[r.file]
		foundNew := false
		for _, s := range lits {
			if s == r.forbid {
				t.Errorf("%s (%s): still contains residual refusal literal %q", r.file, r.label, r.forbid)
			}
			if r.require.MatchString(s) {
				foundNew = true
			}
		}
		if !foundNew {
			t.Errorf("%s (%s): missing updated refusal literal matching %s", r.file, r.label, r.require)
		}
	}
}
