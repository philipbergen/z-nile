package c0735_acceptance_test

// Black-box acceptance tests for c0735 (one test per checked AC1..AC3):
// runs the real z-nile/tests/acceptance/f0533/{report_test,evalcases_test,docs_test}.go files
// (copied into t.TempDir() with only buildZn / repoFile shimmed) against f0725-shaped inputs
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
		dir, err := os.MkdirTemp("", "c0735-zn-")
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
// Override base dir via ZN_C0735_F0533_DIR during stub-fixture checks.
func copyF0533Shimmed(t *testing.T, files ...string) string {
	t.Helper()
	srcDir := os.Getenv("ZN_C0735_F0533_DIR")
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
	if ov := os.Getenv("ZN_C0735_DOCS_DIR"); ov != "" {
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
	if ov := os.Getenv("ZN_C0735_WRAPPER"); ov != "" {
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

// writeDreamWrapper writes an executable script that runs the real zn binary and, when running
// `dream`, applies the requested git side effect (e.g. creating+pushing refs/heads/dream-log,
// updating another ref, or advancing HEAD) so the real f0533 tests exercise it end to end.
func writeDreamWrapper(t *testing.T, realZn, mode string) string {
	t.Helper()
	script := `#!/usr/bin/env bash
set -euo pipefail
REAL_ZN=` + shellQuote(realZn) + `
MODE=` + shellQuote(mode) + `
"$REAL_ZN" "$@"
rc=$?
if [[ $rc -ne 0 || "${1:-}" != "dream" ]]; then
  exit $rc
fi
if [[ "${2:-}" == "schedule" ]]; then
  exit $rc
fi
make_orphan_ref() {
  local ref="$1"
  local msg="$2"
  local blob tree commit
  blob=$(printf '# dream-log stub\n' | git hash-object -w --stdin)
  tree=$(printf '100644 blob %s\tspend.tsv\n' "$blob" | git mktree)
  commit=$(GIT_AUTHOR_NAME=stub GIT_AUTHOR_EMAIL=stub@example.invalid GIT_COMMITTER_NAME=stub GIT_COMMITTER_EMAIL=stub@example.invalid \
    git commit-tree "$tree" -m "$msg")
  git update-ref "$ref" "$commit"
}
case "$MODE" in
  dream-log)
    if git rev-parse --verify -q refs/heads/dream-log >/dev/null; then
      parent=$(git rev-parse refs/heads/dream-log)
      blob=$(printf '# dream-log updated\n' | git hash-object -w --stdin)
      tree=$(printf '100644 blob %s\tspend.tsv\n' "$blob" | git mktree)
      commit=$(GIT_AUTHOR_NAME=stub GIT_AUTHOR_EMAIL=stub@example.invalid GIT_COMMITTER_NAME=stub GIT_COMMITTER_EMAIL=stub@example.invalid \
        git commit-tree "$tree" -p "$parent" -m "dream: rerun")
      git update-ref refs/heads/dream-log "$commit" "$parent"
    else
      make_orphan_ref refs/heads/dream-log "dream: initial"
    fi
    git push -q origin refs/heads/dream-log:refs/heads/dream-log
    ;;
  evil-ref)
    make_orphan_ref refs/heads/dream-log-evil "bad ref"
    ;;
  eval-ref)
    make_orphan_ref refs/z-nile/evals/bogus "bad eval ref"
    ;;
  dirty-tree)
    printf 'dirty\n' > .c0735-dirty
    ;;
  move-head)
    prev=$(git rev-parse HEAD)
    new=$(GIT_AUTHOR_NAME=stub GIT_AUTHOR_EMAIL=stub@example.invalid GIT_COMMITTER_NAME=stub GIT_COMMITTER_EMAIL=stub@example.invalid \
      git commit-tree "$(git rev-parse 'HEAD^{tree}')" -p "$prev" -m "moved head")
    git update-ref HEAD "$new" "$prev"
    ;;
esac
`
	p := filepath.Join(t.TempDir(), "zn-wrap.sh")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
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

// AC1: f0533/report_test.go::TestF0533DreamWritesOnlyTheDatedReport allows refs/heads/dream-log
// (and refs/remotes/origin/dream-log) while still failing on other refs, HEAD, index, or tree writes.
func TestC0735AC1ReportAllowsDreamLogOnly(t *testing.T) {
	realZn := buildRealZn(t)
	dir := copyF0533Shimmed(t, "report_test.go")

	wrap := writeDreamWrapper(t, realZn, "dream-log")
	if out, err := runShimmedTest(t, dir, []string{"report_test.go"}, "TestF0533DreamWritesOnlyTheDatedReport", "ZN_C0735_WRAPPER="+wrap); err != nil {
		t.Fatalf("expected TestF0533DreamWritesOnlyTheDatedReport to PASS when dream-log is created and pushed:\n%s", out)
	}
	for _, badMode := range []string{"evil-ref", "dirty-tree", "move-head"} {
		badWrap := writeDreamWrapper(t, realZn, badMode)
		if out, err := runShimmedTest(t, dir, []string{"report_test.go"}, "TestF0533DreamWritesOnlyTheDatedReport", "ZN_C0735_WRAPPER="+badWrap); err == nil {
			t.Errorf("expected TestF0533DreamWritesOnlyTheDatedReport to FAIL for mode %s, but it passed:\n%s", badMode, out)
		}
	}
}

// AC2: f0533/evalcases_test.go::TestF0533EvalCaseHeadFromTheRound allows refs/heads/dream-log
// (and refs/remotes/origin/dream-log) while still failing if any other ref is written.
func TestC0735AC2EvalCasesAllowsDreamLogOnly(t *testing.T) {
	realZn := buildRealZn(t)
	dir := copyF0533Shimmed(t, "evalcases_test.go")

	wrap := writeDreamWrapper(t, realZn, "dream-log")
	if out, err := runShimmedTest(t, dir, []string{"evalcases_test.go"}, "TestF0533EvalCaseHeadFromTheRound", "ZN_C0735_WRAPPER="+wrap); err != nil {
		t.Fatalf("expected TestF0533EvalCaseHeadFromTheRound to PASS when dream-log is created and pushed:\n%s", out)
	}
	badWrap := writeDreamWrapper(t, realZn, "eval-ref")
	if out, err := runShimmedTest(t, dir, []string{"evalcases_test.go"}, "TestF0533EvalCaseHeadFromTheRound", "ZN_C0735_WRAPPER="+badWrap); err == nil {
		t.Errorf("expected TestF0533EvalCaseHeadFromTheRound to FAIL when refs/z-nile/evals/bogus is written, but it passed:\n%s", out)
	}
}

// AC3: f0533/docs_test.go::TestF0533DocsNameDream accepts both current main wording and f0725's
// updated wording mentioning refs/heads/dream-log and (f0533, f0725), while still failing when
// required anchors are removed.
func TestC0735AC3DocsAcceptF0725Wording(t *testing.T) {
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

	// Positive 2: f0725-shaped updated wording must pass.
	f0725Rules := strings.Replace(
		origRules,
		"which write only the ignored `.cache/dream/`",
		"which write the ignored `.cache/dream/` and commit the redacted report and spend TSV to `refs/heads/dream-log`",
		1,
	)
	f0725Rules = strings.Replace(f0725Rules, "(f0533)", "(f0533, f0725)", 1)
	if out, err := runShimmedTest(t, dir, []string{"docs_test.go"}, "TestF0533DocsNameDream", "ZN_C0735_DOCS_DIR="+writeDocs(f0725Rules)); err != nil {
		t.Fatalf("expected TestF0533DocsNameDream to PASS on f0725-shaped zz-rules/SKILL.md:\n%s", out)
	}

	// Negative 1: dropping .cache/dream/ from the Worktrees rule 1 bullet must fail.
	dropCache := strings.Replace(origRules, "`.cache/dream/`", "`.cache/other/`", 1)
	if out, err := runShimmedTest(t, dir, []string{"docs_test.go"}, "TestF0533DocsNameDream", "ZN_C0735_DOCS_DIR="+writeDocs(dropCache)); err == nil {
		t.Errorf("expected TestF0533DocsNameDream to FAIL when .cache/dream/ is dropped from Worktrees rule 1:\n%s", out)
	}

	// Negative 2: dropping f0533 from the dream row must fail.
	dropTag := strings.Replace(origRules, "(f0533)", "(f0725)", 1)
	if out, err := runShimmedTest(t, dir, []string{"docs_test.go"}, "TestF0533DocsNameDream", "ZN_C0735_DOCS_DIR="+writeDocs(dropTag)); err == nil {
		t.Errorf("expected TestF0533DocsNameDream to FAIL when f0533 is dropped from the dream row:\n%s", out)
	}
}
