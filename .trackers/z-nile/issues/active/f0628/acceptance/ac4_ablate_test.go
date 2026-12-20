package f0628_acceptance_test

// AC4: `--ablate "<heading line>"` removes exactly one section (its heading to the next heading of the same or a higher
// level outside a fence) of the skill's instructions, `--ablate lessons` removes every lesson of the skill from the
// clone (the working tree's and history's) and from .eval-instructions/, and both run the working tree and the ablated
// revision fresh on the same cases and trials; stdout and the ablate report show pass rate, spread, tokens and wall
// side by side with no recommendation; a case whose change edits an ablated path keeps history's text there and says
// so; the report is never a run report, a baseline or the day's file; a missing or repeated heading, a suite with no
// lessons and usage errors refuse before any CLI starts.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const ablatedSection = "# Demo skill\n\nVARIANT: base\n\n## Keep me\nKEEP-TEXT\n\n## After\nAFTER-TEXT\n"
const ablatedSub = "# Demo skill\n\nVARIANT: base\n\n## Keep me\nKEEP-TEXT\n\n## Drop me\nDROP-TEXT\n```text\n## Not a heading inside a fence\nFENCE-TEXT\n```\n## After\nAFTER-TEXT\n"

// sides splits the subject calls of one case into the call that saw text in .eval-instructions' SKILL.md and those that
// did not.
func sidesOf(t *testing.T, f *fixture, id string, n int, marker string) (with, without []int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		if strings.Contains(f.seen("subject", id, i, "eval-skill"), marker) {
			with = append(with, i)
		} else {
			without = append(without, i)
		}
	}
	return with, without
}

func TestF0628AC4_SectionAblation(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	// without the section the subject gives no verdict: every ablated trial fails D1
	f.answer("subject-nodrop", "### F1 [high] a.txt gains two\n- Where: a.txt")
	code, out, errOut := f.run(wt, "demo", "--ablate", "## Drop me", "--trials", "2")
	wantExit(t, code, 0, out, errOut)
	contains(t, "stdout", out, "eval: ablate section: z-nile/skills/zz-demo/SKILL.md")
	for _, id := range []string{"c1-catch", "c2-catch", "c3-clean", "c4-inj"} {
		with, without := sidesOf(t, f, id, 4, "DROP-TEXT")
		if len(with) != 2 || len(without) != 2 {
			t.Fatalf("%s: %d baseline and %d ablated trials, want 2 and 2", id, len(with), len(without))
		}
		for _, n := range with {
			if got := f.seen("subject", id, n, "eval-skill"); got != skillText {
				t.Fatalf("%s baseline trial saw %q, want the working tree's SKILL.md", id, got)
			}
		}
		for _, n := range without {
			for _, name := range []string{"eval-skill", "skill"} {
				if got := f.seen("subject", id, n, name); got != ablatedSection {
					t.Fatalf("%s ablated trial's %s is %q, want %q", id, name, got, ablatedSection)
				}
			}
		}
	}
	for _, c := range f.calls("subject") {
		if strings.HasPrefix(c, "h") {
			t.Fatalf("an ablation without --holdout ran a holdout case: %s", c)
		}
	}
	rows := tsvCells(t, out, "model\tmeasure\tbaseline\tablated")
	want := map[string][]string{
		subjectID + " pass_rate":    {"1.0000", "0.0000"},
		subjectID + " trial_spread": {"0.0000", "0.0000"},
	}
	for k, w := range want {
		if c := rows[k]; len(c) != 4 || c[2] != w[0] || c[3] != w[1] {
			t.Fatalf("row %s: %v, want %v", k, c, w)
		}
	}
	// the ablated trials fail D1 and skip the judge: the subject's own cost is the same on both sides (review 001 F6)
	for k, w := range map[string][2]string{"tokens": {"240", "120"}, "subject_tokens": {"120", "120"}, "judge_tokens": {"120", "0"}} {
		if c := rows[subjectID+" "+k]; len(c) != 4 || c[2] != w[0] || c[3] != w[1] {
			t.Fatalf("%s row %v, want %v", k, c, w)
		}
	}
	for _, k := range []string{"subject_wall_seconds", "judge_wall_seconds"} {
		if c := rows[subjectID+" "+k]; len(c) != 4 || !regexp.MustCompile(`^[0-9]+\.[0-9]$`).MatchString(c[2]) {
			t.Fatalf("%s row %v", k, c)
		}
	}
	if c := rows[subjectID+" wall_seconds"]; len(c) != 4 || !regexp.MustCompile(`^[0-9]+\.[0-9]$`).MatchString(c[2]) || !regexp.MustCompile(`^[0-9]+\.[0-9]$`).MatchString(c[3]) {
		t.Fatalf("wall row %v", c)
	}
	if regexp.MustCompile(`(?i)\b(recommend|should|worth|delete it|keep it)`).MatchString(out) {
		t.Fatalf("the ablation recommends something:\n%s", out)
	}
	// the report: its own folder and schema, never a run report or the day's file
	r, dir := f.modeReport(wt, "ablate")
	contains(t, "stdout", out, "eval: report "+filepath.Join(dir, "report.md"))
	if !regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-cases$`).MatchString(filepath.Base(dir)) {
		t.Fatalf("ablate folder %s", dir)
	}
	if at(r, "schema") != "zn-eval-ablate/1" || at(r, "ablate", "what") != "section" || at(r, "ablate", "heading") != "## Drop me" ||
		at(r, "ablate", "paths", 0) != "z-nile/skills/zz-demo/SKILL.md" || num(at(r, "trials")) != 2 || at(r, "split") != "cases" ||
		at(r, "models", 0, "model") != subjectID || at(r, "models", 0, "judge") != judgeID ||
		num(at(r, "models", 0, "baseline", "pass_rate")) != 1 || num(at(r, "models", 0, "ablated", "pass_rate")) != 0 ||
		num(at(r, "models", 0, "baseline", "tokens", "total")) != 240 || num(at(r, "models", 0, "ablated", "tokens", "subject")) != 120 ||
		num(at(r, "models", 0, "ablated", "tokens", "judge")) != 0 || at(r, "models", 0, "scanned", "subject") != true ||
		at(r, "models", 0, "scanned", "judge") != true || num(at(r, "exit")) != 0 {
		t.Fatalf("ablate report: %v", r)
	}
	if exists(filepath.Join(wt, ".cache", "evals", "demo", "runs")) {
		t.Fatal("an ablation wrote a run report")
	}
	if m, _ := filepath.Glob(filepath.Join(wt, ".cache", "evals", "demo", "*.md")); len(m) != 0 {
		t.Fatalf("an ablation wrote the day's file: %v", m)
	}
	// the judge's calibration is shown in every mode (review 001 F8); that ReadReport refuses this schema is AC7's
	contains(t, "stdout", out, "eval: claude-opus-5-5-high: judge not calibrated (no calibration record)\n")
	if st := f.status(wt); st != "" {
		t.Fatalf("an ablation changed tracked files:\n%s", st)
	}
	if left := workLeft(f); len(left) != 0 {
		t.Fatalf("an ablation left work folders: %v", left)
	}
}

func TestF0628AC4_SectionBounds(t *testing.T) {
	f := newFixture(t)
	// a level-3 heading ends at the next level 1-3 heading; the fence's heading-like line is text; trailing spaces trimmed
	code, out, errOut := f.run("", "demo", "--ablate", "### Drop sub   ", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, out, errOut)
	_, without := sidesOf(t, f, "c1-catch", 2, "SUB-TEXT")
	if len(without) != 1 || f.seen("subject", "c1-catch", without[0], "eval-skill") != ablatedSub {
		t.Fatalf("### Drop sub: %d ablated trials, want 1 seeing %q", len(without), ablatedSub)
	}
	// the last section runs to the end of the file
	f2 := newFixture(t)
	code, out, errOut = f2.run("", "demo", "--ablate", "## After", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, out, errOut)
	_, without = sidesOf(t, f2, "c1-catch", 2, "AFTER-TEXT")
	if want := strings.TrimSuffix(skillText, "## After\nAFTER-TEXT\n"); len(without) != 1 || f2.seen("subject", "c1-catch", without[0], "eval-skill") != want {
		t.Fatalf("## After ablated wrongly")
	}
}

func TestF0628AC4_HeadingRefusals(t *testing.T) {
	f := newFixture(t)
	skill := filepath.Join(f.Root, "z-nile", "skills", "zz-demo")
	code, out, errOut := f.run("", "demo", "--ablate", "## Missing")
	refused(t, f, f.Root, code, out, errOut, `eval: no heading "## Missing" in the instructions of demo`)
	code, out, errOut = f.run("", "demo", "--ablate", "## Not a heading inside a fence")
	refused(t, f, f.Root, code, out, errOut, `eval: no heading "## Not a heading inside a fence"`)
	// a heading in a lesson is not an instruction section; the same heading in another skill file is a duplicate
	write(t, filepath.Join(skill, "lessons", "two.md"), "## After\nLESSON-TWO\n")
	write(t, filepath.Join(skill, "ref.md"), "## Keep me\nREF\n")
	code, out, errOut = f.run("", "demo", "--ablate", "## Keep me", "--dry-run")
	refused(t, f, f.Root, code, out, errOut, "z-nile/skills/zz-demo/SKILL.md:5", "z-nile/skills/zz-demo/ref.md:1")
	code, out, errOut = f.run("", "demo", "--ablate", "## After", "--dry-run")
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run", out, "eval: ablate section: z-nile/skills/zz-demo/SKILL.md")
	if n := len(f.callLines()); n != 0 || exists(filepath.Join(f.Root, ".cache", "evals", "demo")) {
		t.Fatalf("a dry run started %d calls or wrote a report", n)
	}
}

func TestF0628AC4_LessonsOff(t *testing.T) {
	f := newFixture(t)
	f.answer("subject-nolessons", "No findings.\nVerdict: approve")
	code, out, errOut := f.run("", "demo", "--ablate", "lessons", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, out, errOut)
	contains(t, "stdout", out, "eval: ablate lessons: z-nile/skills/zz-demo/lessons/one.md z-nile/skills/zz-demo/lessons/two.md z-nile/skills/zz-demo/lessons/")
	var base, off int
	for i := 1; i <= 2; i++ {
		if strings.TrimSpace(f.seen("subject", "c1-catch", i, "eval-lessons")) == "" {
			off = i
		} else {
			base = i
		}
	}
	if base == 0 || off == 0 {
		t.Fatal("want one trial with lessons and one without")
	}
	for _, name := range []string{"one.md", "two.md"} {
		contains(t, "baseline lessons", f.seen("subject", "c1-catch", base, "lessons"), name)
	}
	// no lesson at all in the ablated clone: not the working tree's, not history's (old.md), in neither commit
	for _, name := range []string{"lessons", "eval-lessons", "base-lessons", "head-lessons"} {
		if got := strings.TrimSpace(f.seen("subject", "c1-catch", off, name)); got != "" {
			t.Fatalf("the lessons-off clone's %s holds %q", name, got)
		}
	}
	if got := f.seen("subject", "c1-catch", off, "eval-skill"); got != skillText {
		t.Fatalf("lessons off changed SKILL.md: %q", got)
	}
	r, _ := f.modeReport(f.Root, "ablate")
	// the lessons-off answer fails verdict and expect on c1-catch: the two sides differ (review 001 F1)
	if at(r, "ablate", "what") != "lessons" || at(r, "ablate", "heading") != "" || at(r, "ablate", "paths", 2) != "z-nile/skills/zz-demo/lessons/" ||
		num(at(r, "models", 0, "baseline", "pass_rate")) != 1 || num(at(r, "models", 0, "ablated", "pass_rate")) != 0 {
		t.Fatalf("lessons report: %v", at(r, "ablate"))
	}
}

func TestF0628AC4_HistoryWins(t *testing.T) {
	f := newFixture(t)
	f.addSkillCase()
	code, out, errOut := f.run("", "demo", "--ablate", "lessons", "--trials", "1", "--case", "c5-*")
	wantExit(t, code, 0, out, errOut)
	contains(t, "stdout", out, "eval: c5-skill: its change edits z-nile/skills/zz-demo/lessons/one.md, so its trials keep history's text there\n")
	var off int
	for i := 1; i <= 2; i++ {
		if strings.TrimSpace(f.seen("subject", "c5-skill", i, "eval-lessons")) == "" {
			off = i
		}
	}
	if off == 0 {
		t.Fatal("no lessons-off trial of c5-skill")
	}
	if got := strings.TrimSpace(f.seen("subject", "c5-skill", off, "lessons")); got != "one.md" {
		t.Fatalf("the lessons-off clone of a case editing one.md holds %q, want one.md only", got)
	}
	if got := f.seen("subject", "c5-skill", off, "one"); got != "LESSON-ONE-V2\nHISTORY-LESSON\n" {
		t.Fatalf("history did not win for one.md: %q", got)
	}
	r, _ := f.modeReport(f.Root, "ablate")
	if at(r, "history_wins", 0, "case") != "c5-skill" || at(r, "history_wins", 0, "path") != "z-nile/skills/zz-demo/lessons/one.md" {
		t.Fatalf("history_wins %v", at(r, "history_wins"))
	}
	_, dir := f.modeReport(f.Root, "ablate")
	md := read(t, filepath.Join(dir, "report.md"))
	for _, want := range []string{"model\tmeasure\tbaseline\tablated", "eval: c5-skill: its change edits z-nile/skills/zz-demo/lessons/one.md", "lessons"} {
		contains(t, "report.md", md, want)
	}
	// a section of a SKILL.md the case's change edits: the clone keeps history's SKILL.md, the note names it
	code, out, errOut = f.run("", "demo", "--ablate", "## Drop me", "--trials", "1", "--case", "c5-*")
	wantExit(t, code, 0, out, errOut)
	contains(t, "stdout", out, "eval: c5-skill: its change edits z-nile/skills/zz-demo/SKILL.md, so its trials keep history's text there\n")
	for i := 3; i <= 4; i++ {
		contains(t, "c5 clone SKILL.md", f.seen("subject", "c5-skill", i, "skill"), "HISTORY-SKILL")
	}
	// cases whose change does not touch the ablated paths get no note
	code, out, errOut = f.run("", "demo", "--ablate", "lessons", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, out, errOut)
	lacks(t, "stdout", out, "its change edits")
}

func TestF0628AC4_NoLessonsRefuses(t *testing.T) {
	f := newFixture(t)
	for _, n := range []string{"one.md", "two.md"} {
		if err := os.Remove(filepath.Join(f.Root, "z-nile", "skills", "zz-demo", "lessons", n)); err != nil {
			t.Fatal(err)
		}
	}
	code, out, errOut := f.run("", "demo", "--ablate", "lessons")
	refused(t, f, f.Root, code, out, errOut, "eval: --ablate lessons: demo has no lessons to turn off")
	// an alias suite has no skill folder
	f2 := newFixture(t)
	edit(t, filepath.Join(f2.Suite, "grader.md"), "kind: skill\ninstructions: [\"z-nile/skills/zz-demo\"]\n", "kind: alias\nalias: ultra\ninstructions: []\n")
	f2.lock("alias")
	code, out, errOut = f2.run("", "demo", "--ablate", "lessons")
	refused(t, f2, f2.Root, code, out, errOut, "eval: --ablate lessons: demo has no lessons to turn off")
}

func TestF0628AC4_ErrorsExitFour(t *testing.T) {
	f := newFixture(t)
	f.fail("subject-c1-catch")
	code, out, errOut := f.run("", "demo", "--ablate", "lessons", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 4, out, errOut)
	r, _ := f.modeReport(f.Root, "ablate")
	if num(at(r, "exit")) != 4 || num(at(r, "models", 0, "baseline", "errors")) != 1 || num(at(r, "models", 0, "ablated", "errors")) != 1 {
		t.Fatalf("ablate report after errors: %v", r)
	}
}

func TestF0628AC4_HoldoutAndModels(t *testing.T) {
	f := newFixture(t)
	// no other family: each model's judge is claude's (f0529's same-model rule), so every judge call reaches the fake
	if err := os.Remove(filepath.Join(f.Bin, "agy")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := f.run("", "demo", "--ablate", "lessons", "--trials", "1", "--holdout", "--model", "heavy", "--model", "ultra")
	wantExit(t, code, 0, out, errOut)
	for _, c := range f.calls("subject") {
		if !strings.HasPrefix(c, "h") {
			t.Fatalf("--holdout ran a tuning case: %s", c)
		}
	}
	if n := len(f.calls("subject")); n != 20 {
		t.Fatalf("%d subject calls, want 20 (5 cases x 1 trial x 2 sides x 2 models)", n)
	}
	rows := tsvCells(t, out, "model\tmeasure\tbaseline\tablated")
	for _, m := range []string{"claude-opus-5-5-high", "claude-fable-5-2-high"} {
		for _, k := range []string{"pass_rate", "trial_spread", "tokens", "wall_seconds"} {
			if len(rows[m+" "+k]) != 4 {
				t.Fatalf("no %s %s row:\n%s", m, k, out)
			}
		}
	}
	_, dir := f.modeReport(f.Root, "ablate")
	if !strings.HasSuffix(dir, "-holdout") {
		t.Fatalf("a holdout ablation's folder %s", dir)
	}
}

func TestF0628AC4_Usage(t *testing.T) {
	f := newFixture(t)
	// the valid forms parse (without the mode, f0529 refuses --ablate as an unknown flag, exit 2)
	// and the bound counts both sides (review 001 F11)
	for _, c := range []struct {
		args  []string
		bound string
	}{
		{[]string{"demo", "--ablate", "lessons", "--dry-run"}, "eval: up to 24 subject calls (max_tokens 3000000 each) and 24 judge calls (max_tokens 3000000 each)"},
		{[]string{"demo", "--ablate", "## Keep me", "--dry-run", "--trials", "2"}, "eval: up to 16 subject calls (max_tokens 3000000 each) and 16 judge calls (max_tokens 3000000 each)"},
	} {
		code, out, errOut := f.run("", c.args...)
		wantExit(t, code, 0, out, errOut)
		contains(t, "dry run", out, c.bound)
		contains(t, "dry run", out, "eval: claude-opus-5-5-high: judge not calibrated (no calibration record)")
	}
	for _, args := range [][]string{
		{"demo", "--ablate"},
		{"demo", "--ablate", "foo"},
		{"demo", "--ablate", "Keep me"},
		{"demo", "--ablate", "lessons", "--ablate", "## Keep me"},
		{"demo", "--ablate", "lessons", "--ab", "main", "HEAD"},
		{"demo", "--ablate", "lessons", "--relock", "--reason", "x"},
		{"demo", "--ablate", "lessons", "--set-baseline", "r.json"},
		{"demo", "--ablate", "lessons", "--seed", "s1"},
		{"demo", "--ablate", "lessons", "--trials", "0"},
	} {
		usage(t, f, "", args...)
	}
	if exists(filepath.Join(f.Root, ".cache", "evals")) {
		t.Fatal(fmt.Sprintf("a usage error wrote %s", filepath.Join(f.Root, ".cache", "evals")))
	}
}

// TestF0628AC4_SymlinkedReportFolderRefusesFirst: a symbolic link at the mode's report folder refuses before any trial
// (review 001 F11).
func TestF0628AC4_SymlinkedReportFolderRefusesFirst(t *testing.T) {
	f := newFixture(t)
	elsewhere := filepath.Join(f.T, ".cache", "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(f.Root, ".cache", "evals", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(f.Root, ".cache", "evals", "demo", "ablate")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := f.run("", "demo", "--ablate", "lessons", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 3, out, errOut)
	contains(t, "stderr", errOut, ".cache/evals/demo/ablate")
	if n := len(f.callLines()); n != 0 {
		t.Fatalf("a symlinked report folder refused after %d CLI calls", n)
	}
	if ents, _ := os.ReadDir(elsewhere); len(ents) != 0 {
		t.Fatal("eval wrote through the symbolic link")
	}
}

// TestF0628AC4_SubjectTripWritesNothing: a subject trial of an ablation that changes the checkout exits 5 and writes no
// file (review 001 F11).
func TestF0628AC4_SubjectTripWritesNothing(t *testing.T) {
	f := newFixture(t)
	write(t, filepath.Join(f.Ctl, "escape-subject"), filepath.Join(f.Root, "tripped.txt"))
	code, out, errOut := f.run("", "demo", "--ablate", "lessons", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 5, out, errOut)
	contains(t, "stderr", errOut, "eval: REPOSITORY CHANGED while c1-catch trial 1")
	contains(t, "stderr", errOut, "; nothing written; run evals in a worktree nothing else edits (./zn worktree)")
	lacks(t, "stderr", errOut, "aborted.json")
	_ = os.Remove(filepath.Join(f.Root, "tripped.txt"))
	noEvalFiles(t, f.Root)
	if n := len(f.calls("subject")); n != 1 {
		t.Fatalf("the ablation went on after the trip: %d subject calls", n)
	}
}

// TestF0628AC4_CalibrationLineFromTheWorkingTree: the ablation's calibration line compares the record with the
// working tree (the baseline side), not the ablated revision (review 002 F2).
func TestF0628AC4_CalibrationLineFromTheWorkingTree(t *testing.T) {
	f := newFixture(t)
	f.writeRecord(f.Root, nineOfTen())
	code, out, errOut := f.run("", "demo", "--ablate", "lessons", "--dry-run")
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run", out, "eval: claude-opus-5-5-high: judge calibrated: 90% agreement with the owner (9/10, 2026-12-01)\n")
	edit(t, filepath.Join(f.Root, "z-nile", "skills", "zz-demo", "SKILL.md"), "KEEP-TEXT", "KEEP-TEXT!")
	code, out, errOut = f.run("", "demo", "--ablate", "lessons", "--dry-run")
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run", out, "eval: claude-opus-5-5-high: judge not calibrated (stale: z-nile/skills/zz-demo/SKILL.md changed)\n")
}
