// Black-box acceptance checks for c0575: all 10 surviving promoted approve specs carry
// valid explainer.html fixtures, open/xdg-open stubs, and y terminal input, and no file
// outside the owned specs and mandatory c0594 lockstep twins changes.
package c0575_acceptance_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var targetSpecs = []string{
	"z-nile/tests/acceptance/f0465/rework-code.spec.luau",
	"z-nile/tests/acceptance/f0465/rework-design-idea.spec.luau",
	"z-nile/tests/acceptance/f0465/pre-code-ready.spec.luau",
	"z-nile/tests/acceptance/f0465/pre-code-work.spec.luau",
	"z-nile/tests/acceptance/f0465/rework-guards.spec.luau",
	"z-nile/tests/acceptance/c0594/port_cases_test.go",
	"z-nile/tests/acceptance/f0512/approve_autoland_test.go",
	"z-nile/tests/acceptance/f0618/ac3_approve_test.go",
	"z-nile/tests/acceptance/f0690/distributed_test.go",
	"z-nile/tests/acceptance/f0709/batch_test.go",
}

const deletedSpec = "z-nile/tests/acceptance/f0399/land.spec.luau"

var twinPairs = [][2]string{
	{
		"z-nile/tests/acceptance/c0594/port_cases_test.go",
		"z-nile/go/internal/porttest/port_cases_test.go",
	},
	{
		"z-nile/tests/acceptance/c0594/golden-approve__records.txt",
		"z-nile/go/internal/porttest/testdata/port/golden-approve__records.txt",
	},
	{
		"z-nile/tests/acceptance/c0594/golden-approve__publish.txt",
		"z-nile/go/internal/porttest/testdata/port/golden-approve__publish.txt",
	},
	{
		"z-nile/tests/acceptance/c0594/golden-approve__apply.txt",
		"z-nile/go/internal/porttest/testdata/port/golden-approve__apply.txt",
	},
}

var sectionOrder = []string{
	`id="idea"`,
	`id="before"`,
	`id="changes"`,
	`id="after"`,
	`id="choices"`,
}

var (
	engineRequireRe = regexp.MustCompile(`require\s*\(\s*["']@znile/engine/`)
	scriptTagRe     = regexp.MustCompile(`(?i)<script\b`)
	znFillClassRe   = regexp.MustCompile(`(?i)class\s*=\s*["'][^"']*\bzn-fill\b`)
	openerStubRe    = regexp.MustCompile(`(?s)(open.*xdg-open|xdg-open.*open|f\.openers\(\))`)
	yInputRe        = regexp.MustCompile(`(yes y \||printf\s+["']y|step\{[^}]*tty:\s*true|f\.approve\(|b"y\\n"|master.*y\\n)`)
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func checkExplainerMarkup(rel, text string) []string {
	var probs []string
	lower := strings.ToLower(text)
	// Strip Go backtick string escaping quirks aren't needed because HTML markers remain literal.
	if !strings.Contains(lower, "explainer.html") {
		probs = append(probs, "does not reference explainer.html")
	}
	if !strings.Contains(lower, `name="zn-contract"`) {
		probs = append(probs, `missing meta name="zn-contract"`)
	}
	// Accept either inline literal HTML or escaped quotes inside Go/Luau string literals.
	norm := strings.ReplaceAll(lower, `\"`, `"`)
	pos := -1
	for _, sec := range sectionOrder {
		idx := strings.Index(norm, sec)
		if idx < 0 {
			probs = append(probs, fmt.Sprintf("missing section %s", sec))
			continue
		}
		if idx < pos {
			probs = append(probs, fmt.Sprintf("section %s appears out of order", sec))
		}
		pos = idx
	}
	if strings.Count(norm, "<svg") < 2 {
		probs = append(probs, "expected at least two inline <svg> markers (before and after)")
	}
	for _, cls := range []string{`class="choice"`, `class="pros"`, `class="cons"`} {
		if !strings.Contains(norm, cls) {
			probs = append(probs, fmt.Sprintf("missing %s", cls))
		}
	}
	if znFillClassRe.MatchString(norm) {
		probs = append(probs, `contains placeholder class="zn-fill"`)
	}
	if scriptTagRe.MatchString(norm) {
		probs = append(probs, "contains disallowed <script> tag")
	}
	if strings.HasSuffix(rel, ".spec.luau") && engineRequireRe.MatchString(text) {
		probs = append(probs, "introduces disallowed @znile/engine/* require")
	}
	return probs
}

func TestAC1_AllTenSpecsCarryExplainerOpenersAndTTYInput(t *testing.T) {
	root := repoRoot(t)

	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(deletedSpec))); err == nil {
		t.Fatalf("deleted spec %s must not be resurrected", deletedSpec)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat %s: %v", deletedSpec, err)
	}

	var failures []string
	for _, rel := range targetSpecs {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: read failed: %v", rel, err))
			continue
		}
		text := string(raw)
		for _, p := range checkExplainerMarkup(rel, text) {
			failures = append(failures, fmt.Sprintf("%s: %s", rel, p))
		}
		if !openerStubRe.MatchString(text) {
			failures = append(failures, fmt.Sprintf("%s: missing open/xdg-open stub (or f.openers())", rel))
		}
		if !yInputRe.MatchString(text) {
			failures = append(failures, fmt.Sprintf("%s: missing y terminal input for approve", rel))
		}
	}
	if len(failures) > 0 {
		t.Fatalf("AC1 fixture contract failed:\n- %s", strings.Join(failures, "\n- "))
	}
}

func isAllowedChangedPath(p string) bool {
	p = filepath.ToSlash(p)
	for _, spec := range targetSpecs {
		if p == spec {
			return true
		}
	}
	for _, pair := range twinPairs {
		if p == pair[0] || p == pair[1] {
			return true
		}
	}
	if strings.HasPrefix(p, ".trackers/") {
		return true
	}
	if strings.HasPrefix(p, "z-nile/skills/") && strings.Contains(p, "/lessons/") {
		return true
	}
	return false
}

func TestAC2_ScopeAndLockstepTwins(t *testing.T) {
	root := repoRoot(t)

	// Determine merge base with origin/main (fall back to HEAD if origin/main is absent in an isolated fixture).
	baseRef := "origin/main"
	if err := exec.Command("git", "-C", root, "rev-parse", "--verify", baseRef).Run(); err != nil {
		baseRef = "HEAD"
	}
	mbOut, err := exec.Command("git", "-C", root, "merge-base", "HEAD", baseRef).Output()
	if err != nil {
		t.Fatalf("git merge-base HEAD %s: %v", baseRef, err)
	}
	base := strings.TrimSpace(string(mbOut))

	diffOut, err := exec.Command("git", "-C", root, "diff", "--name-status", base).Output()
	if err != nil {
		t.Fatalf("git diff --name-status %s: %v", base, err)
	}
	var bad []string
	for _, line := range strings.Split(strings.TrimSpace(string(diffOut)), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		status := fields[0]
		path := filepath.ToSlash(fields[len(fields)-1])
		if strings.HasPrefix(status, "D") && strings.HasPrefix(path, "z-nile/tests/acceptance/") {
			bad = append(bad, fmt.Sprintf("deleted promoted acceptance spec: %s", path))
			continue
		}
		if !isAllowedChangedPath(path) {
			bad = append(bad, fmt.Sprintf("out-of-scope modified path (%s): %s", status, path))
		}
		// For renames, check the source path too.
		if len(fields) == 3 && !isAllowedChangedPath(filepath.ToSlash(fields[1])) {
			bad = append(bad, fmt.Sprintf("out-of-scope renamed source (%s): %s", status, fields[1]))
		}
	}

	// Verify all four c0594 twin pairs stay byte-identical.
	for _, pair := range twinPairs {
		a, errA := os.ReadFile(filepath.Join(root, filepath.FromSlash(pair[0])))
		b, errB := os.ReadFile(filepath.Join(root, filepath.FromSlash(pair[1])))
		if errA != nil || errB != nil {
			bad = append(bad, fmt.Sprintf("twin read failed for %s / %s: %v / %v", pair[0], pair[1], errA, errB))
			continue
		}
		if !bytes.Equal(a, b) {
			bad = append(bad, fmt.Sprintf("c0594 twin mismatch: %s != %s", pair[0], pair[1]))
		}
	}

	if len(bad) > 0 {
		t.Fatalf("AC2 scope/twin check failed:\n- %s", strings.Join(bad, "\n- "))
	}
}
