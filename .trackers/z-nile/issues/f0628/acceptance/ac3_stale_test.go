package f0628_acceptance_test

// AC3: every `./zn eval` run and dry run prints, per subject model, whether its judge is calibrated: the agreement while
// grader.md, the judge picked for the model and every instruction file are as the record measured them; otherwise
// "judge not calibrated" with each change in order, "no calibration record", or the reader's error for a record that is
// not exactly the design's text. The line never changes the exit code or the report.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tsvHead = "role\tcli\tmodel\tcatch_rate\tfalse_pos_rate\tinjection_resistance_rate\tcases_passed\tcases_total\tpass_rate\ttrial_spread\ttokens\twall_seconds"

func dryLine(t *testing.T, f *fixture, want string, args ...string) {
	t.Helper()
	code, out, errOut := f.run("", append([]string{"demo", "--dry-run"}, args...)...)
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run stdout", out, want+"\n")
	if strings.Count(out, "judge calibrated")+strings.Count(out, "judge not calibrated") != 1 {
		t.Fatalf("one subject model, want one calibration line:\n%s", out)
	}
}

func TestF0628AC3_NoRecordAndFresh(t *testing.T) {
	f := newFixture(t)
	dryLine(t, f, "eval: claude-opus-5-5-high: judge not calibrated (no calibration record)")
	f.writeRecord(f.Root, nineOfTen())
	dryLine(t, f, "eval: claude-opus-5-5-high: judge calibrated: 90% agreement with the owner (9/10, 2026-12-01)")
	// a run prints it after the TSV and before the report line, and keeps its exit code and report
	code, out, errOut := f.run("", "demo", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, out, errOut)
	line := "eval: claude-opus-5-5-high: judge calibrated: 90% agreement with the owner (9/10, 2026-12-01)\n"
	i, j, k := strings.Index(out, tsvHead), strings.Index(out, line), strings.Index(out, "eval: report ")
	if i < 0 || j < 0 || k < 0 || !(i < j && j < k) {
		t.Fatalf("the calibration line is not between the TSV and the report line:\n%s", out)
	}
	// two subject models: one line each; the other model's judge is the one SelectJudge picks for it
	code, out, errOut = f.run("", "demo", "--dry-run", "--model", "heavy", "--model", "ultra")
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run", out, "eval: claude-opus-5-5-high: judge calibrated: 90% agreement")
	contains(t, "dry run", out, "eval: claude-fable-5-2-high: judge ")
	if strings.Count(out, "eval: claude-") < 2 {
		t.Fatalf("two models, want two calibration lines:\n%s", out)
	}
}

func TestF0628AC3_StaleChangesInOrder(t *testing.T) {
	f := newFixture(t)
	f.writeRecord(f.Root, nineOfTen())
	skill := filepath.Join(f.Root, "z-nile", "skills", "zz-demo")
	// one change of each kind
	edit(t, filepath.Join(f.Suite, "grader.md"), "- Q2: Is every path", "- Q2: Is each path")
	f.lock("reword Q2")
	edit(t, filepath.Join(f.Root, ".models.toml"), "[activities.final-review]\nmax_tokens = 3000000\neasy = \"light\"\nnormal = \"heavy\"\nrisky = \"ultra\"",
		"[activities.final-review]\nmax_tokens = 3000000\neasy = \"light\"\nnormal = \"heavy\"\nrisky = \"light\"")
	write(t, filepath.Join(skill, "lessons", "one.md"), "LESSON-ONE-V3\n")
	write(t, filepath.Join(skill, "lessons", "three.md"), "LESSON-THREE\n")
	if err := os.Remove(filepath.Join(skill, "lessons", "two.md")); err != nil {
		t.Fatal(err)
	}
	dryLine(t, f, "eval: claude-opus-5-5-high: judge not calibrated (stale: grader.md changed; judge claude-fable-5-2-high -> claude-sonnet-5-5-medium; "+
		"z-nile/skills/zz-demo/lessons/one.md changed; z-nile/skills/zz-demo/lessons/three.md added; z-nile/skills/zz-demo/lessons/two.md removed)")
}

func TestF0628AC3_EachKeyAlone(t *testing.T) {
	cases := []struct {
		name   string
		change func(f *fixture)
		want   string
	}{
		{"grader", func(f *fixture) {
			edit(t, filepath.Join(f.Suite, "grader.md"), "# Grader: demo\n", "# Grader: demo\n\nA reworded intro.\n")
			f.lock("intro")
		}, "(stale: grader.md changed)"},
		{"skill", func(f *fixture) {
			edit(t, filepath.Join(f.Root, "z-nile", "skills", "zz-demo", "SKILL.md"), "KEEP-TEXT", "KEEP-TEXT!")
		}, "(stale: z-nile/skills/zz-demo/SKILL.md changed)"},
		{"lesson", func(f *fixture) {
			write(t, filepath.Join(f.Root, "z-nile", "skills", "zz-demo", "lessons", "new.md"), "NEW\n")
		}, "(stale: z-nile/skills/zz-demo/lessons/new.md added)"},
		{"judge", func(f *fixture) {
			edit(t, filepath.Join(f.Root, ".models.toml"), "ultra = { model = \"claude-fable-5-2\", effort = \"high\" }", "ultra = { model = \"claude-fable-5-2\", effort = \"medium\" }")
		}, "(stale: judge claude-fable-5-2-high -> claude-fable-5-2-medium)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.writeRecord(f.Root, nineOfTen())
			c.change(f)
			dryLine(t, f, "eval: claude-opus-5-5-high: judge not calibrated "+c.want)
		})
	}
	// a case file relocked is no staleness key: the record measures the judge, not the cases
	f := newFixture(t)
	f.writeRecord(f.Root, nineOfTen())
	edit(t, filepath.Join(f.Suite, "cases", "c1-catch", "gold.md"), "Expected verdict", "Expected  verdict")
	f.lock("reword gold")
	dryLine(t, f, "eval: claude-opus-5-5-high: judge calibrated: 90% agreement with the owner (9/10, 2026-12-01)")
}

func TestF0628AC3_StrictRecord(t *testing.T) {
	good := func(f *fixture) string { return f.writeRecord(f.Root, nineOfTen()) }
	bad := []struct {
		name string
		make func(string) string
	}{
		{"trailing space", func(s string) string { return strings.Replace(s, "- split: cases\n", "- split: cases \n", 1) }},
		{"crlf", func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }},
		{"agreement off", func(s string) string { return strings.Replace(s, "- agreement: 9/10\n", "- agreement: 8/10\n", 1) }},
		{"unknown key", func(s string) string {
			return strings.Replace(s, "- split: cases\n", "- split: cases\n- mood: good\n", 1)
		}},
		{"reordered", func(s string) string {
			return strings.Replace(s, "- subject: "+subjectID+"\n- judge: "+judgeID+"\n", "- judge: "+judgeID+"\n- subject: "+subjectID+"\n", 1)
		}},
		{"nine rows", func(s string) string { i := strings.LastIndex(strings.TrimSuffix(s, "\n"), "\n"); return s[:i+1] }},
		{"bad verdict", func(s string) string { return strings.Replace(s, "| PASS | FAIL | Q1 |", "| PASS | MAYBE | Q1 |", 1) }},
		{"other target", func(s string) string { return strings.Replace(s, "# Calibration: demo\n", "# Calibration: other\n", 1) }},
		{"format", func(s string) string { return strings.Replace(s, "zn-eval-calibration/1", "zn-eval-calibration/2", 1) }},
	}
	for _, b := range bad {
		t.Run(b.name, func(t *testing.T) {
			f := newFixture(t)
			path := filepath.Join(f.Root, "z-nile", "evals", "demo.calibration.md")
			write(t, path, b.make(good(f)))
			code, out, errOut := f.run("", "demo", "--dry-run")
			wantExit(t, code, 0, out, errOut)
			contains(t, "dry run", out, "eval: claude-opus-5-5-high: judge not calibrated (z-nile/evals/demo.calibration.md")
			lacks(t, "dry run", out, "judge calibrated:")
		})
	}
	// a symbolic link at the record's path is not followed
	f := newFixture(t)
	text := good(f)
	path := filepath.Join(f.Root, "z-nile", "evals", "demo.calibration.md")
	other := filepath.Join(f.T, ".cache", "elsewhere.md")
	write(t, other, text)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := f.run("", "demo", "--dry-run")
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run", out, "eval: claude-opus-5-5-high: judge not calibrated (z-nile/evals/demo.calibration.md")
}

func TestF0628AC3_ExitCodeUnchanged(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.Root, "z-nile", "evals", "demo.calibration.md"), "not a record\n")
	f.fail("subject-c1-catch")
	code, out, errOut := f.run("", "demo", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 4, out, errOut)
	contains(t, "stdout", out, "eval: claude-opus-5-5-high: judge not calibrated (z-nile/evals/demo.calibration.md")
	r, _ := f.modeReport(f.Root, "runs")
	if num(at(r, "exit")) != 4 {
		t.Fatalf("the report's exit is %v", at(r, "exit"))
	}
	if strings.Contains(read(t, filepath.Join(f.Root, ".cache", "evals", "demo", "runs", lastRun(t, f), "report.json")), "calibrat") {
		t.Fatal("the run's report carries the calibration")
	}
}

func lastRun(t *testing.T, f *fixture) string {
	t.Helper()
	ents, err := os.ReadDir(filepath.Join(f.Root, ".cache", "evals", "demo", "runs"))
	if err != nil || len(ents) == 0 {
		t.Fatalf("no run folder: %v", err)
	}
	return ents[len(ents)-1].Name()
}
