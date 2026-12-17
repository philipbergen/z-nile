package f0629_acceptance_test

// AC2: optimize refuses with exit 3 before any CLI starts, writing nothing and leaving no work folder or branch: a broken
// lock, a suite that is not kind: skill, a grader.md without or with a malformed optimize_cost_margin, the main
// checkout, ZN_DISPATCH set, a skill, suite or other instructions path that differs from HEAD (also when the index
// hides it: --skip-worktree, --assume-unchanged, an ignored file), a
// first instructions path that is neither a skill folder nor its SKILL.md, a proposer CLI that cannot confine its tools,
// a symlinked .cache/evals or optimize.lock, a log path that cannot be opened, and another optimize of the target
// holding its lock; its usage errors exit 2, and values at their bounds are accepted.

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// withInstructions is the demo grader with its instructions list replaced.
func withInstructions(list string) string {
	return strings.Replace(graderText("10"), `["z-nile/skills/zz-demo"]`, list, 1)
}

func TestF0629AC2_Refusals(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f *fixture)
		dir   func(f *fixture) string
		args  []string
		extra []string
		want  []string
	}{
		{name: "broken lock", setup: func(f *fixture) {
			f.setGrader(graderText("10")+"\nEDITED WITHOUT A RELOCK\n", true)
		}, want: []string{"lock"}},
		{name: "not a skill suite", setup: func(f *fixture) {
			f.setGrader(strings.Replace(strings.Replace(graderText("10"), "kind: skill", "kind: prompt", 1),
				`["z-nile/skills/zz-demo"]`, `["z-nile/skills/zz-demo/SKILL.md"]`, 1), false)
		}, want: []string{"is a prompt suite", "optimize edits a skill's SKILL.md"}},
		{name: "no margin", setup: func(f *fixture) { f.setGrader(graderText(""), false) },
			want: []string{"z-nile/evals/demo/grader.md sets no optimize_cost_margin"}},
		{name: "malformed margin", setup: func(f *fixture) { f.setGrader(graderText("12.345"), false) },
			want: []string{"grader.md", "optimize_cost_margin"}},
		{name: "margin above 100", setup: func(f *fixture) { f.setGrader(graderText("150"), false) },
			want: []string{"grader.md", "optimize_cost_margin"}},
		{name: "repeated margin", setup: func(f *fixture) {
			f.setGrader(strings.Replace(graderText("10"), "optimize_cost_margin: 10\n", "optimize_cost_margin: 10\noptimize_cost_margin: 20\n", 1), false)
		}, want: []string{"grader.md", "optimize_cost_margin"}},
		{name: "main checkout", dir: func(f *fixture) string { return f.Root }, want: []string{"eval optimize must run inside a worktree"}},
		{name: "unattended", extra: []string{"ZN_DISPATCH=1"}, want: []string{"never run unattended", "ZN_DISPATCH"}},
		{name: "skill edited", setup: func(f *fixture) {
			write(f.t, filepath.Join(f.WT, skillRel), skillText+"UNCOMMITTED\n")
		}, want: []string{"z-nile/skills/zz-demo", "differs from HEAD"}},
		{name: "untracked skill file", setup: func(f *fixture) {
			write(f.t, filepath.Join(f.WT, "z-nile", "skills", "zz-demo", "new.md"), "new\n")
		}, want: []string{"differs from HEAD"}},
		{name: "second instructions path edited", setup: func(f *fixture) {
			f.setGrader(withInstructions(`["z-nile/skills/zz-demo", "doc.md"]`), false)
			write(f.t, filepath.Join(f.WT, "doc.md"), "# doc\nUNCOMMITTED\n")
		}, want: []string{"doc.md differs from HEAD"}},
		{name: "skill edited under skip-worktree", setup: func(f *fixture) {
			git(f.t, f.WT, "update-index", "--skip-worktree", skillRel)
			write(f.t, filepath.Join(f.WT, skillRel), skillText+"HIDDEN\n")
		}, want: []string{skillRel + " differs from HEAD"}},
		{name: "second instructions path edited under assume-unchanged", setup: func(f *fixture) {
			f.setGrader(withInstructions(`["z-nile/skills/zz-demo", "doc.md"]`), false)
			git(f.t, f.WT, "update-index", "--assume-unchanged", "doc.md")
			write(f.t, filepath.Join(f.WT, "doc.md"), "# doc\nHIDDEN\n")
		}, want: []string{"doc.md differs from HEAD"}},
		{name: "ignored file in the skill folder", setup: func(f *fixture) {
			write(f.t, filepath.Join(f.WT, "z-nile", "skills", "zz-demo", ".cache", "notes.md"), "ignored\n")
		}, want: []string{"z-nile/skills/zz-demo/.cache/notes.md differs from HEAD"}},
		{name: "skill line hidden by a filter", setup: func(f *fixture) {
			git(f.t, f.WT, "config", "filter.hide.clean", "grep -v HIDDEN")
			write(f.t, filepath.Join(f.Root, ".git", "info", "attributes"), skillRel+" filter=hide\n")
			write(f.t, filepath.Join(f.WT, skillRel), skillText+"HIDDEN\n")
		}, want: []string{skillRel + " differs from HEAD", "(only by a filter or line-ending conversion of this checkout)"}},
		{name: "suite relocked under skip-worktree", setup: func(f *fixture) {
			git(f.t, f.WT, "update-index", "--skip-worktree", "z-nile/evals/demo/grader.md", "z-nile/evals/demo/lock.sha256")
			write(f.t, filepath.Join(f.wtSuite(), "grader.md"), graderText("100"))
			lockSuite(f.t, f.wtSuite(), "hidden relock")
		}, want: []string{"z-nile/evals/demo/grader.md differs from HEAD"}},
		{name: "first instructions path not a skill", setup: func(f *fixture) {
			f.setGrader(withInstructions(`["doc.md", "z-nile/skills/zz-demo"]`), false)
		}, want: []string{"the grader's first instructions path doc.md is neither a skill folder nor its SKILL.md"}},
		{name: "proposer CLI without a tool limit grok", args: []string{"--proposer-cli", "grok", "--proposer", "light"},
			want: []string{"the proposer's CLI grok ", "cannot confine its tools to its folder", "--proposer-cli claude"}},
		{name: "proposer CLI without a tool limit agy", args: []string{"--proposer-cli", "agy"},
			want: []string{"the proposer's CLI agy ", "cannot confine its tools to its folder"}},
		{name: "symlinked optimize.lock", setup: func(f *fixture) {
			other := filepath.Join(f.T, ".cache", "elsewhere")
			if err := os.MkdirAll(other, 0o755); err != nil {
				f.t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(f.WT, ".cache", "evals", "demo"), 0o755); err != nil {
				f.t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(other, "lock"), filepath.Join(f.WT, ".cache", "evals", "demo", "optimize.lock")); err != nil {
				f.t.Fatal(err)
			}
		}, want: []string{"optimize.lock"}},
		{name: "log path not a file", setup: func(f *fixture) {
			day := time.Now().Format("2006-01-02")
			if err := os.MkdirAll(filepath.Join(f.WT, ".cache", "evals", "demo", "optimize-"+day+".md"), 0o755); err != nil {
				f.t.Fatal(err)
			}
		}, want: []string{"optimize-"}},
		{name: "symlinked .cache/evals", setup: func(f *fixture) {
			other := filepath.Join(f.T, ".cache", "elsewhere")
			if err := os.MkdirAll(other, 0o755); err != nil {
				f.t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(f.WT, ".cache"), 0o755); err != nil {
				f.t.Fatal(err)
			}
			if err := os.Symlink(other, filepath.Join(f.WT, ".cache", "evals")); err != nil {
				f.t.Fatal(err)
			}
		}, want: []string{".cache/evals"}},
	}
	for _, c := range cases {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			f := newFixture(t)
			f.variants("v1")
			if c.setup != nil {
				c.setup(f)
			}
			dir := f.WT
			if c.dir != nil {
				dir = c.dir(f)
			}
			f.ExtraEnv = append(f.ExtraEnv, c.extra...)
			args := append([]string{"optimize", "demo", "--max-cost", "100000", "--trials", "1"}, c.args...)
			code, out, errOut := f.run(dir, args...)
			refused(t, f, dir, code, out, errOut, c.want...)
			if strings.HasPrefix(c.name, "symlinked ") {
				if ents, _ := os.ReadDir(filepath.Join(f.T, ".cache", "elsewhere")); len(ents) != 0 {
					t.Fatal("the refusal wrote through the symlink")
				}
			}
			// the dry run refuses the same way, but for what only a run takes (the run lock and the log)
			if c.name != "symlinked optimize.lock" && c.name != "log path not a file" {
				code, out, errOut = f.run(dir, append(args, "--dry-run")...)
				wantExit(t, code, 3, out, errOut)
			}
		})
	}
}

func TestF0629AC2_AnotherRunHoldsTheLock(t *testing.T) {
	f := newFixture(t)
	f.variants("v1")
	p := filepath.Join(f.WT, ".cache", "evals", "demo", "optimize.lock")
	write(t, p, "")
	fh, err := os.OpenFile(p, os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	if err := syscall.Flock(int(fh.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := f.opt("--max-cost", "100000")
	refused(t, f, f.WT, code, out, errOut, "eval: optimize demo is already running in this checkout")
	// released, the same run goes ahead
	if err := syscall.Flock(int(fh.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 0, out, errOut)
}

func TestF0629AC2_Usage(t *testing.T) {
	f := newFixture(t)
	for _, args := range [][]string{
		{"optimize"},
		{"optimize", "demo"},
		{"optimize", "demo", "--max-cost"},
		{"optimize", "demo", "--max-cost", "0"},
		{"optimize", "demo", "--max-cost", "abc"},
		{"optimize", "demo", "--max-cost", "1000000000001"},
		{"optimize", "demo", "--max-cost", "5000", "--max-cost", "6000"},
		{"optimize", "demo", "extra", "--max-cost", "5000"},
		{"optimize", "demo", "--max-cost", "5000", "--max-iters", "0"},
		{"optimize", "demo", "--max-cost", "5000", "--max-iters", "101"},
		{"optimize", "demo", "--max-cost", "5000", "--trials", "0"},
		{"optimize", "demo", "--max-cost", "5000", "--trials", "21"},
		{"optimize", "demo", "--max-cost", "5000", "--model", "heavy", "--model", "ultra"},
		{"optimize", "demo", "--max-cost", "5000", "--proposer", "huge"},
		{"optimize", "demo", "--max-cost", "5000", "--proposer-cli", "nope"},
		{"optimize", "demo", "--max-cost", "5000", "--holdout"},
		{"optimize", "demo", "--max-cost", "5000", "--case", "c1-catch"},
		{"optimize", "demo", "--max-cost", "5000", "--relock"},
		{"optimize", "demo", "--max-cost", "5000", "--reason", "x"},
		{"optimize", "demo", "--max-cost", "5000", "--set-baseline", "r.json"},
		{"optimize", "demo", "--max-cost", "5000", "--ablate", "lessons"},
		{"optimize", "demo", "--max-cost", "5000", "--ab", "HEAD", "HEAD"},
		{"optimize", "demo", "--max-cost", "5000", "--seed", "s1"},
	} {
		usage(t, f, args...)
	}
	if left := workLeft(f); len(left) != 0 {
		t.Fatalf("usage errors left work folders: %v", left)
	}
	// every bound is accepted
	code, out, errOut := f.run(f.WT, "optimize", "demo", "--dry-run", "--max-cost", "1000000000000", "--max-iters", "100", "--trials", "20")
	wantExit(t, code, 0, out, errOut)
	code, out, errOut = f.run(f.WT, "optimize", "demo", "--dry-run", "--max-cost", "1", "--max-iters", "1", "--trials", "1")
	wantExit(t, code, 0, out, errOut)
}

// A suite whose first instructions path is the skill's SKILL.md itself optimizes that file.
func TestF0629AC2_SkillFileAsInstructions(t *testing.T) {
	f := newFixture(t)
	f.setGrader(withInstructions(`["z-nile/skills/zz-demo/SKILL.md"]`), false)
	code, out, errOut := f.run(f.WT, "optimize", "demo", "--dry-run", "--max-cost", "5000")
	wantExit(t, code, 0, out, errOut)
	contains(t, "stdout", out, "eval: optimize demo: "+skillRel+", 4 tuning and 5 holdout cases")
}
