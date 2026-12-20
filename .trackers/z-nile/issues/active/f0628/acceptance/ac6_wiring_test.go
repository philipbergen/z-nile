package f0628_acceptance_test

// AC6: the three modes are wired and documented: `zn eval --help` names them; zz-rules' command table and main-checkout
// sentence and zz-arch's layout name calibrate, --ablate, --ab and the calibration record while keeping every string
// f0529 pins; the packages are gofmt-clean and vet-clean, carry a TestRuleC<n>_ test for each of the design's rules
// C1-C19, and hold Go only.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestF0628AC6_Help(t *testing.T) {
	f := newFixture(t)
	code, out, errOut := f.run("", "--help")
	wantExit(t, code, 0, out, errOut)
	for _, want := range []string{"usage: zn eval", "zn eval calibrate <target>", "--ablate", "lessons", "--ab <ref-a> <ref-b>", "--seed",
		"z-nile/evals/<target>.calibration.md", "needs the owner at a terminal", ".cache/evals/<target>/ablate/", ".cache/evals/<target>/ab/"} {
		contains(t, "zn eval --help", out, want)
	}
}

func TestF0628AC6_Docs(t *testing.T) {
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
	for _, want := range []string{"`./zn eval calibrate <target>", "--ablate", "--ab <ref-a> <ref-b>", "z-nile/evals/<target>.calibration.md",
		// f0529's pins stay
		"`./zn eval <target> [--trials N] [--model <alias>]... [--holdout]", "--relock --reason", "--set-baseline <report.json>", ".cache/evals/<target>/<date>.md"} {
		contains(t, "zz-rules eval row", row, want)
	}
	for _, want := range []string{"`./zn eval` runs in the main checkout", "a worktree nothing else edits", "`./zn eval calibrate` refuses there",
		"no agent writes or edits `z-nile/evals/<target>.calibration.md`"} {
		contains(t, "zz-rules", rules, want)
	}
	arch := read(t, filepath.Join(top, "z-nile", "skills", "zz-arch", "SKILL.md"))
	for _, want := range []string{"`z-nile/evals/<target>/`", "`z-nile/evals/<target>.calibration.md`", "`z-nile/go/internal/eval/`"} {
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

func TestF0628AC6_GofmtVet(t *testing.T) {
	if out := goTool(t, "gofmt", "-l", "internal/eval", "internal/cmd/eval"); strings.TrimSpace(out) != "" {
		t.Fatalf("gofmt -l lists:\n%s", out)
	}
	goTool(t, "go", "vet", "./internal/eval", "./internal/cmd/eval")
}

func TestF0628AC6_RuleTests(t *testing.T) {
	out := goTool(t, "go", "test", "-count=1", "-list", "^TestRuleC[0-9]+_", "./internal/eval", "./internal/cmd/eval")
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^TestRuleC([0-9]+)_\w+$`).FindAllStringSubmatch(out, -1) {
		seen[m[1]] = true
	}
	for n := 1; n <= 19; n++ {
		if !seen[strconv.Itoa(n)] {
			t.Fatalf("no TestRuleC%d_ test in internal/eval or internal/cmd/eval:\n%s", n, out)
		}
	}
	// and they pass
	goTool(t, "go", "test", "-count=1", "-run", "^TestRuleC[0-9]+_", "./internal/eval", "./internal/cmd/eval")
}

func TestF0628AC6_GoOnly(t *testing.T) {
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
	}
	for _, name := range []string{"calibrate.go", "ablate.go", "pairwise.go", "measure.go"} {
		if !exists(filepath.Join(root, "internal", "eval", name)) {
			t.Fatalf("internal/eval has no %s", name)
		}
	}
}
