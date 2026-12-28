package c0845_acceptance_test

// Black-box acceptance tests for c0845 (one test per checked AC1..AC2):
// runs the real z-nile/tests/acceptance/f0533/{report_test,docs_test}.go files
// (copied into t.TempDir() with only buildZn / repoFile shimmed) against f0819-shaped inputs
// and negative tamper cases so both the narrowed allowance and the retained guards are verified.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	znOnce sync.Once
	znBin  string
	znErr  error
)

func goModuleRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Dir(filepath.Dir(goModuleRoot(t)))
}

func buildRealZn(t *testing.T) string {
	t.Helper()
	znOnce.Do(func() {
		dir, err := os.MkdirTemp("", "c0845-zn-")
		if err != nil {
			znErr = err
			return
		}
		bin := filepath.Join(dir, "zn-bin")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
		cmd.Dir = goModuleRoot(t)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			znErr = err
			t.Logf("go build ./cmd/zn output:\n%s", out.String())
			return
		}
		znBin = bin
	})
	if znErr != nil {
		t.Fatalf("buildRealZn: %v", znErr)
	}
	return znBin
}

// copyF0533Shimmed copies fixture_test.go and the specified f0533 test files into a temp dir,
// replacing buildZn and repoFile so a test can inject a wrapper zn binary or synthetic docs dir.
// Override base dir via ZN_C0845_F0533_DIR during stub-fixture checks.
func copyF0533Shimmed(t *testing.T, files ...string) string {
	t.Helper()
	srcDir := os.Getenv("ZN_C0845_F0533_DIR")
	if srcDir == "" {
		srcDir = filepath.Join(repoRoot(t), "z-nile", "tests", "acceptance", "f0533")
	}
	dst := t.TempDir()

	rawFixture, err := os.ReadFile(filepath.Join(srcDir, "fixture_test.go"))
	if err != nil {
		t.Fatalf("read fixture_test.go: %v", err)
	}
	fixtureSrc := string(rawFixture)
	origRepoFile := `func repoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))`
	replRepoFile := `func repoFile(t *testing.T, rel string) string {
	t.Helper()
	if ov := os.Getenv("ZN_C0845_DOCS_DIR"); ov != "" {
		if b, err := os.ReadFile(filepath.Join(ov, filepath.FromSlash(rel))); err == nil {
			return string(b)
		}
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))`
	if !strings.Contains(fixtureSrc, origRepoFile) {
		t.Fatal("fixture_test.go repoFile signature changed unexpectedly")
	}
	fixtureSrc = strings.Replace(fixtureSrc, origRepoFile, replRepoFile, 1)

	origBuildZn := `func buildZn(t *testing.T) string {
	t.Helper()`
	replBuildZn := `func buildZn(t *testing.T) string {
	t.Helper()
	if ov := os.Getenv("ZN_C0845_WRAPPER"); ov != "" {
		return ov
	}`
	if !strings.Contains(fixtureSrc, origBuildZn) {
		t.Fatal("fixture_test.go buildZn signature changed unexpectedly")
	}
	fixtureSrc = strings.Replace(fixtureSrc, origBuildZn, replBuildZn, 1)

	if err := os.WriteFile(filepath.Join(dst, "fixture_test.go"), []byte(fixtureSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// writeDreamSinceWrapper writes a shim simulating f0819's --since behavior or a negative fault.
func writeDreamSinceWrapper(t *testing.T, realZn, mode string) string {
	t.Helper()
	script := `#!/bin/bash
set -euo pipefail
REAL_ZN=` + shellQuote(realZn) + `
MODE=` + shellQuote(mode) + `
if [[ "${1:-}" == "dream" && "${2:-}" == "--since" ]]; then
  val="${3:-}"
  case "$MODE" in
    f0819)
      if [[ "$val" == "7" ]]; then
        printf 'dream: --since takes <N><d|w|m|q|y> (got "%s")\n' "$val" >&2
        exit 2
      fi
      exit 0
      ;;
    exit0)
      exit 0
      ;;
    no-since-msg)
      printf 'dream: invalid window (got "%s")\n' "$val" >&2
      exit 2
      ;;
    writes-report)
      day="${ZN_DREAM_NOW:0:10}"
      /bin/mkdir -p .cache/dream
      printf '# bogus report\n' > ".cache/dream/${day}.md"
      printf 'dream: --since invalid (got "%s")\n' "$val" >&2
      exit 2
      ;;
  esac
fi
exec "$REAL_ZN" "$@"
`
	p := filepath.Join(t.TempDir(), "zn-wrap.sh")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func runShimmedTest(t *testing.T, dir string, files []string, testName string, extraEnv ...string) (string, error) {
	t.Helper()
	args := []string{"test", "-count=1", "-v", "-run", "^" + testName + "$"}
	for _, f := range append([]string{"fixture_test.go"}, files...) {
		args = append(args, filepath.Join(dir, f))
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = goModuleRoot(t)
	cmd.Env = append(append(os.Environ(), "ZN_ROOT="+repoRoot(t)), extraEnv...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

// AC1: f0533/report_test.go::TestF0533DreamRefusesAnotherWindow rejects malformed --since "7"
// with exit 2, stderr mentioning --since, and no report written, while not rejecting arbitrary
// future windows ("30d", "2d") or pinning the old "--since takes 1d or 7d" wording.
func TestC0845AC1ReportNarrowsRefusal(t *testing.T) {
	realZn := buildRealZn(t)
	dir := copyF0533Shimmed(t, "report_test.go")

	// Positive 1: f0819-shaped wrapper (accepts 30d/2d, rejects 7 with new --since error wording).
	f0819Wrap := writeDreamSinceWrapper(t, realZn, "f0819")
	if out, err := runShimmedTest(t, dir, []string{"report_test.go"}, "TestF0533DreamRefusesAnotherWindow", "ZN_C0845_WRAPPER="+f0819Wrap); err != nil {
		t.Fatalf("expected TestF0533DreamRefusesAnotherWindow to PASS against f0819-shaped --since behavior:\n%s", out)
	}

	// Positive 2: current main zn binary must still pass.
	if out, err := runShimmedTest(t, dir, []string{"report_test.go"}, "TestF0533DreamRefusesAnotherWindow"); err != nil {
		t.Fatalf("expected TestF0533DreamRefusesAnotherWindow to PASS against current zn:\n%s", out)
	}

	// Negatives: exiting 0, omitting "--since" from stderr, or writing a report must fail.
	for _, badMode := range []string{"exit0", "no-since-msg", "writes-report"} {
		badWrap := writeDreamSinceWrapper(t, realZn, badMode)
		if out, err := runShimmedTest(t, dir, []string{"report_test.go"}, "TestF0533DreamRefusesAnotherWindow", "ZN_C0845_WRAPPER="+badWrap); err == nil {
			t.Errorf("expected TestF0533DreamRefusesAnotherWindow to FAIL for mode %s, but it passed:\n%s", badMode, out)
		}
	}
}

// AC2: f0533/docs_test.go::TestF0533DocsNameDream accepts both current 1d|7d wording and
// f0819's <N><d|w|m|q|y> wording in the | dream | table row of zz-rules/SKILL.md, while still
// failing when neither usage string is present or retained anchors are removed.
func TestC0845AC2DocsAcceptDreamSinceRanges(t *testing.T) {
	dir := copyF0533Shimmed(t, "docs_test.go")
	realRules, err := os.ReadFile(filepath.Join(repoRoot(t), "z-nile", "skills", "zz-rules", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	origRules := string(realRules)

	writeDocs := func(rules string) string {
		d := t.TempDir()
		p := filepath.Join(d, "z-nile", "skills", "zz-rules", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rules), 0o644); err != nil {
			t.Fatal(err)
		}
		return d
	}

	// Positive 1: current main docs must still pass.
	if out, err := runShimmedTest(t, dir, []string{"docs_test.go"}, "TestF0533DocsNameDream"); err != nil {
		t.Fatalf("expected TestF0533DocsNameDream to PASS on current main docs:\n%s", out)
	}

	// Positive 2: f0819-shaped dream --since usage wording must pass.
	const oldUsage = "`zn dream [--since 1d\\|7d] [--cli <name>]`"
	const newUsage = "`zn dream [--since <N><d\\|w\\|m\\|q\\|y>] [--cli <name>]`"
	activeUsage := ""
	switch {
	case strings.Contains(origRules, oldUsage):
		activeUsage = oldUsage
	case strings.Contains(origRules, newUsage):
		activeUsage = newUsage
	default:
		t.Fatalf("expected current zz-rules/SKILL.md to contain %s or %s", oldUsage, newUsage)
	}
	f0819Rules := strings.Replace(origRules, activeUsage, newUsage, 1)
	if out, err := runShimmedTest(t, dir, []string{"docs_test.go"}, "TestF0533DocsNameDream", "ZN_C0845_DOCS_DIR="+writeDocs(f0819Rules)); err != nil {
		t.Fatalf("expected TestF0533DocsNameDream to PASS on f0819-shaped zz-rules/SKILL.md:\n%s", out)
	}

	// Negative 1: dropping the --since usage string entirely must fail.
	dropUsage := strings.Replace(origRules, activeUsage, "`zn dream [--cli <name>]`", 1)
	if out, err := runShimmedTest(t, dir, []string{"docs_test.go"}, "TestF0533DocsNameDream", "ZN_C0845_DOCS_DIR="+writeDocs(dropUsage)); err == nil {
		t.Errorf("expected TestF0533DocsNameDream to FAIL when dream --since usage is dropped:\n%s", out)
	}

	// Negative 2: dropping .cache/dream/ from the Worktrees rule 1 bullet must fail.
	dropCache := strings.Replace(origRules, "`.cache/dream/`", "`.cache/other/`", 1)
	if out, err := runShimmedTest(t, dir, []string{"docs_test.go"}, "TestF0533DocsNameDream", "ZN_C0845_DOCS_DIR="+writeDocs(dropCache)); err == nil {
		t.Errorf("expected TestF0533DocsNameDream to FAIL when .cache/dream/ is dropped from Worktrees rule 1:\n%s", out)
	}

	// Negative 3: dropping f0533 from the dream row must fail.
	dropTag := strings.Replace(origRules, "(f0533, f0725)", "(f0725)", 1)
	if dropTag == origRules {
		dropTag = strings.Replace(origRules, "(f0533)", "(f0725)", 1)
	}
	if out, err := runShimmedTest(t, dir, []string{"docs_test.go"}, "TestF0533DocsNameDream", "ZN_C0845_DOCS_DIR="+writeDocs(dropTag)); err == nil {
		t.Errorf("expected TestF0533DocsNameDream to FAIL when f0533 is dropped from the dream row:\n%s", out)
	}
}
