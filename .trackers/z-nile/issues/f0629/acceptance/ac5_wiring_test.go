package f0629_acceptance_test

// AC5: the optimize mode is wired and documented: `zn eval --help` names it; zz-rules' command table and main-checkout
// sentence and zz-arch's layout name it, its flags, the margin key, the log and the branch, keeping every string f0529
// and f0628 pin; the packages are gofmt-clean and vet-clean, carry a TestRuleO<n>_ test for each of the design's rules
// O1-O24, and hold Go only, with optimize.go in both.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestF0629AC5_Help(t *testing.T) {
	f := newFixture(t)
	code, out, errOut := f.run(f.WT, "--help")
	wantExit(t, code, 0, out, errOut)
	for _, want := range []string{"usage: zn eval", "zn eval optimize <target> --max-cost <tokens>", "--max-iters", "--proposer <alias>",
		"--proposer-cli", "optimize_cost_margin", ".cache/evals/<target>/optimize-<date>.md", "eval-optimize/<target>-<stamp>", "never pushes",
		"ZN_DISPATCH", "the proposer may only read and edit files in its own folder",
		// f0529's and f0628's strings stay
		"ZN_EVAL_WORK_ROOT", "zn eval calibrate <target>", "--ablate", "--ab <ref-a> <ref-b>"} {
		contains(t, "zn eval --help", out, want)
	}
}

func TestF0629AC5_Docs(t *testing.T) {
	top := repoTop(t)
	rules := read(t, filepath.Join(top, "z-nile", "skills", "zz-rules", "SKILL.md"))
	var row string
	for _, l := range strings.Split(rules, "\n") {
		if strings.HasPrefix(l, "| eval |") {
			row = l
		}
	}
	if row == "" {
		t.Fatal("zz-rules has no eval row")
	}
	for _, want := range []string{"`./zn eval optimize <target> --max-cost <tokens> [--max-iters N]`", "`optimize_cost_margin`",
		"`.cache/evals/<target>/optimize-<date>.md`", "`eval-optimize/<target>-<stamp>`", "never pushes",
		// f0529's and f0628's pins stay
		"`./zn eval <target> [--trials N] [--model <alias>]... [--holdout]", "--relock --reason", "--set-baseline <report.json>",
		".cache/evals/<target>/<date>.md", "`./zn eval calibrate <target>", "--ablate", "--ab <ref-a> <ref-b>", "z-nile/evals/<target>.calibration.md"} {
		contains(t, "zz-rules eval row", row, want)
	}
	for _, want := range []string{"`./zn eval optimize` refuses there", "`./zn eval` runs in the main checkout", "a worktree nothing else edits",
		"`./zn eval calibrate` refuses there"} {
		contains(t, "zz-rules", rules, want)
	}
	arch := read(t, filepath.Join(top, "z-nile", "skills", "zz-arch", "SKILL.md"))
	for _, want := range []string{"`optimize_cost_margin`", "`z-nile/evals/<target>/`", "`z-nile/evals/<target>.calibration.md`", "`z-nile/go/internal/eval/`"} {
		contains(t, "zz-arch", arch, want)
	}
}

func goTool(t *testing.T, args ...string) string {
	t.Helper()
	root, err := goModuleRoot()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = root
	cmd.Env = cleanEnv("CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func TestF0629AC5_GofmtVet(t *testing.T) {
	if out := goTool(t, "gofmt", "-l", "internal/eval", "internal/cmd/eval", "internal/modelstep"); strings.TrimSpace(out) != "" {
		t.Fatalf("gofmt -l lists:\n%s", out)
	}
	goTool(t, "go", "vet", "./internal/eval", "./internal/cmd/eval", "./internal/modelstep")
}

func TestF0629AC5_RuleTests(t *testing.T) {
	out := goTool(t, "go", "test", "-count=1", "-list", "^TestRuleO[0-9]+_", "./internal/eval", "./internal/cmd/eval")
	ms := goTool(t, "go", "test", "-count=1", "-list", "^TestRuleO[0-9]+_", "./internal/modelstep")
	for _, n := range []string{"12", "20"} {
		if !regexp.MustCompile(`(?m)^TestRuleO` + n + `_\w+$`).MatchString(ms) {
			t.Fatalf("no TestRuleO%s_ test in internal/modelstep (B3 and B4):\n%s", n, ms)
		}
	}
	goTool(t, "go", "test", "-count=1", "-run", "^TestRuleO[0-9]+_", "./internal/modelstep")
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^TestRuleO([0-9]+)_\w+$`).FindAllStringSubmatch(out, -1) {
		seen[m[1]] = true
	}
	for n := 1; n <= 24; n++ {
		if !seen[strconv.Itoa(n)] {
			t.Fatalf("no TestRuleO%d_ test in internal/eval or internal/cmd/eval:\n%s", n, out)
		}
	}
	// and they pass
	goTool(t, "go", "test", "-count=1", "-run", "^TestRuleO[0-9]+_", "./internal/eval", "./internal/cmd/eval")
}

func TestF0629AC5_GoOnly(t *testing.T) {
	root, err := goModuleRoot()
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"internal/eval", "internal/cmd/eval"} {
		err := filepath.WalkDir(filepath.Join(root, rel), func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if strings.HasSuffix(p, ".luau") || strings.HasSuffix(p, ".lua") {
				t.Errorf("Luau in a Go package: %s", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if !exists(filepath.Join(root, rel, "optimize.go")) {
			t.Fatalf("%s has no optimize.go", rel)
		}
	}
}
