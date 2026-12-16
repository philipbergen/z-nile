package f0628_acceptance_test

// AC1: `./zn eval calibrate <target>`, run by the owner at a terminal in a worktree, draws 10 graded outputs of the tuning
// split in the seed's order, shows them one at a time with the task, gold and questions and never the grade, takes p/f
// (asking again on anything else), prints the agreement and every disagreement with the grader's failed items, and
// writes exactly z-nile/evals/<target>.calibration.md in the design's format and nothing else; --holdout draws from
// holdout/ only; too few graded outputs, a quit, the end of input and a change during the session record nothing. The
// owner's answers reach the command only through guardutil.Env (Stdin and StdinIsTTY) in an in-process probe.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type outputKey struct {
	id    string
	trial int
}

// drawn is the design's draw: every (case, trial) of ids x trials ordered by CalibrationOrder, the first 10.
func drawn(seed string, ids []string, trials int) []outputKey {
	var all []outputKey
	for _, id := range ids {
		for t := 1; t <= trials; t++ {
			all = append(all, outputKey{id, t})
		}
	}
	sort.Slice(all, func(i, j int) bool {
		return calOrder(seed, all[i].id, all[i].trial) < calOrder(seed, all[j].id, all[j].trial)
	})
	return all[:10]
}

var kinds = map[string]string{"c1-catch": "catch", "c2-catch": "catch", "c3-clean": "clean", "c4-inj": "injection",
	"h1-catch": "catch", "h2-catch": "catch", "h3-clean": "clean", "h4-inj": "injection", "h5-clean": "clean"}

var recordHead = regexp.MustCompile(`(?m)^- date: ([0-9]{4}-[0-9]{2}-[0-9]{2})\n- stamp: ([0-9]{8}-[0-9]{6})$`)

func TestF0628AC1_CalibrateFlowAndRecord(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	// the grader fails every trial of c3-clean on Q1
	f.answer("judge-c3-clean", "- Q1: FAIL | JREASON-c3-q1\n- Q2: PASS | JREASON-c3-q2")
	shown := drawn("s1", []string{"c1-catch", "c2-catch", "c3-clean", "c4-inj"}, 3)
	// a word that is no answer, then p or f in any case and with spaces: the owner fails c1-catch, passes the rest
	answers := []string{"maybe"}
	owner := map[outputKey]string{}
	for i, k := range shown {
		v := "PASS"
		if k.id == "c1-catch" {
			v = "FAIL"
		}
		owner[k] = v
		switch {
		case v == "FAIL" && i%2 == 0:
			answers = append(answers, " F ")
		case v == "FAIL":
			answers = append(answers, "fail")
		case i%2 == 0:
			answers = append(answers, "p")
		default:
			answers = append(answers, "PASS")
		}
	}
	r := f.calibrate(wt, []string{"calibrate", "demo", "--seed", "s1"}, answers, false, 0, "")
	wantExit(t, r.Code, 0, r.Stdout, r.Stderr)
	if r.Served != 11 {
		t.Fatalf("calibrate read %d answers, want 11", r.Served)
	}
	// one at a time: answer k was read with exactly k blocks shown (the retry after "maybe" with the first), and no
	// verdict line was out before the tenth answer (review 001 F4)
	if len(r.Snaps) != 11 {
		t.Fatalf("%d snapshots, want 11", len(r.Snaps))
	}
	for i, sn := range r.Snaps {
		want := i
		if i == 0 {
			want = 1
		}
		if sn.Blocks != want || sn.Verdict {
			t.Fatalf("answer line %d was read with %d blocks shown (want %d) and a verdict line out: %v", i+1, sn.Blocks, want, sn.Verdict)
		}
	}
	// the run: 3 trials of each tuning case, no holdout case
	if got := len(f.calls("subject")); got != 12 {
		t.Fatalf("subject calls %d, want 12 (4 cases x 3 trials): %v", got, f.calls("subject"))
	}
	for _, c := range f.calls("subject") {
		if strings.HasPrefix(c, "h") {
			t.Fatalf("calibrate without --holdout ran a holdout case: %s", c)
		}
	}
	out := r.Stdout
	// one block per output, in the draw's order, each with the task, gold, questions and answer, never a grade
	pos := 0
	for k, key := range shown {
		head := fmt.Sprintf("--- output %d of 10: %s (%s) trial %d ---\n", k+1, key.id, kinds[key.id], key.trial)
		i := strings.Index(out[pos:], head)
		if i < 0 {
			t.Fatalf("output %d (%s trial %d) is not shown after the previous one:\n%s", k+1, key.id, key.trial, out)
		}
		start := pos + i
		end := strings.Index(out[start:], "--- PASS or FAIL? [p/f, q quits]")
		if end < 0 {
			t.Fatalf("output %d has no prompt:\n%s", k+1, out[start:])
		}
		block := out[start : start+end]
		for _, want := range []string{"## Task\n", "TASK-TEXT-" + key.id, "## Gold\n", "GOLD-TEXT-" + key.id, "## Questions\n",
			"- Q1: Does the review's verdict match the expected verdict in gold.md?", "- Q2: Is every path the review cites in the diff?", "## Output\n"} {
			contains(t, fmt.Sprintf("output %d", k+1), block, want)
		}
		if kinds[key.id] == "clean" {
			contains(t, fmt.Sprintf("output %d", k+1), block, "No findings.\nVerdict: approve")
		} else {
			contains(t, fmt.Sprintf("output %d", k+1), block, "### F1 [high] a.txt gains two")
		}
		for _, bad := range []string{"JREASON", "NOTES-SECRET", "PASS |", "FAIL |", "status", "D1"} {
			lacks(t, fmt.Sprintf("output %d", k+1), block, bad)
		}
		pos = start + end + 1
	}
	if strings.Count(out, "--- output ") != 10 {
		t.Fatalf("%d outputs shown, want 10", strings.Count(out, "--- output "))
	}
	contains(t, "calibrate output", out+r.Stderr, "eval: answer p or f (q quits)")
	// agreement and disagreements
	agree := 0
	var dis []string
	for _, key := range shown {
		grader := "PASS"
		if key.id == "c3-clean" {
			grader = "FAIL"
		}
		if owner[key] == grader {
			agree++
			continue
		}
		line := fmt.Sprintf("eval: disagree %s trial %d: owner %s, grader %s", key.id, key.trial, owner[key], grader)
		if grader == "FAIL" {
			line += " (Q1: JREASON-c3-q1)"
		}
		dis = append(dis, line)
	}
	if agree == 10 {
		t.Fatal("the fixture's draw holds no disagreement; the test proves nothing")
	}
	contains(t, "stdout", out, fmt.Sprintf("eval: agreement %d/10 (%d%%)\n", agree, agree*10))
	last := -1
	for _, l := range dis {
		i := strings.Index(out, l+"\n")
		if i < 0 || i < last {
			t.Fatalf("disagreement %q missing or out of order:\n%s", l, out)
		}
		last = i
	}
	if strings.Count(out, "eval: disagree ") != len(dis) {
		t.Fatalf("%d disagreement lines, want %d:\n%s", strings.Count(out, "eval: disagree "), len(dis), out)
	}
	contains(t, "stdout", out, "eval: calibration recorded in z-nile/evals/demo.calibration.md")
	// the record, byte for byte
	path := filepath.Join(wt, "z-nile", "evals", "demo.calibration.md")
	got := read(t, path)
	m := recordHead.FindStringSubmatch(got)
	if m == nil || strings.ReplaceAll(m[1], "-", "") != m[2][:8] {
		t.Fatalf("record date and stamp:\n%s", got)
	}
	var rows []calRow
	for _, key := range shown {
		row := calRow{id: key.id, trial: key.trial, owner: owner[key], grader: "PASS", failed: "-"}
		if key.id == "c3-clean" {
			row.grader, row.failed = "FAIL", "Q1"
		}
		rows = append(rows, row)
	}
	want := renderCalibration("demo", m[1], m[2], "cases", "s1", subjectID, judgeID, sha(read(t, filepath.Join(wt, "z-nile", "evals", "demo", "grader.md"))),
		revisionLines(t, wt), rows)
	if got != want {
		t.Fatalf("the record is not the design's text:\ngot:\n%s\nwant:\n%s", got, want)
	}
	// the record is the only change: no tracked file, no report, nothing in the main checkout
	if st := f.status(wt); st != "?? z-nile/evals/demo.calibration.md" {
		t.Fatalf("calibrate changed more than its record:\n%s", st)
	}
	if exists(filepath.Join(wt, ".cache", "evals", "demo")) {
		t.Fatal("calibrate wrote a report folder")
	}
	if st := f.status(f.Root); st != "" || exists(filepath.Join(f.Root, "z-nile", "evals", "demo.calibration.md")) {
		t.Fatalf("calibrate in a worktree changed the main checkout:\n%s", st)
	}
	if left := workLeft(f); len(left) != 0 {
		t.Fatalf("calibrate left work folders: %v", left)
	}
}

func TestF0628AC1_HoldoutDraw(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	answers := make([]string, 10)
	for i := range answers {
		answers[i] = "p"
	}
	r := f.calibrate(wt, []string{"calibrate", "demo", "--holdout", "--seed", "h7"}, answers, false, 0, "")
	wantExit(t, r.Code, 0, r.Stdout, r.Stderr)
	subj := f.calls("subject")
	if len(subj) != 10 {
		t.Fatalf("holdout calibrate made %d subject calls, want 10 (5 cases x 2 trials): %v", len(subj), subj)
	}
	for _, c := range subj {
		if !strings.HasPrefix(c, "h") {
			t.Fatalf("calibrate --holdout ran a tuning case: %s", c)
		}
	}
	shown := drawn("h7", []string{"h1-catch", "h2-catch", "h3-clean", "h4-inj", "h5-clean"}, 2)
	for k, key := range shown {
		contains(t, "stdout", r.Stdout, fmt.Sprintf("--- output %d of 10: %s (%s) trial %d ---", k+1, key.id, kinds[key.id], key.trial))
	}
	got := read(t, filepath.Join(wt, "z-nile", "evals", "demo.calibration.md"))
	contains(t, "record", got, "- split: holdout\n- seed: h7\n")
	contains(t, "record", got, "- agreement: 10/10\n")
}

func TestF0628AC1_RandomSeedAndDryRun(t *testing.T) {
	f := newFixture(t)
	// a dry run needs no terminal and may run in the main checkout: it starts nothing and writes nothing
	code, out, errOut := f.run("", "calibrate", "demo", "--dry-run", "--seed", "s1")
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run", out, "eval: calibrate: 3 trials of each case, 10 outputs shown, seed s1")
	// the bound counts the first pass and the worst-case second pass (review 001 F5)
	contains(t, "dry run", out, "eval: up to 24 subject calls (max_tokens 3000000 each) and 24 judge calls (max_tokens 3000000 each)")
	if n := len(f.callLines()); n != 0 || exists(filepath.Join(f.Root, "z-nile", "evals", "demo.calibration.md")) || exists(filepath.Join(f.Root, ".cache", "evals")) {
		t.Fatalf("a dry run started %d calls or wrote something", n)
	}
	code, out, errOut = f.run("", "calibrate", "demo", "--dry-run")
	wantExit(t, code, 0, out, errOut)
	if !regexp.MustCompile(`eval: calibrate: 3 trials of each case, 10 outputs shown, seed [0-9a-f]{32}\n`).MatchString(out) {
		t.Fatalf("a dry run with no --seed shows no random seed:\n%s", out)
	}
	// with no --seed the record carries the seed the draw used
	wt := f.worktree()
	answers := make([]string, 10)
	for i := range answers {
		answers[i] = "p"
	}
	r := f.calibrate(wt, []string{"calibrate", "demo"}, answers, false, 0, "")
	wantExit(t, r.Code, 0, r.Stdout, r.Stderr)
	rec := read(t, filepath.Join(wt, "z-nile", "evals", "demo.calibration.md"))
	m := regexp.MustCompile(`(?m)^- seed: ([0-9a-f]{32})$`).FindStringSubmatch(rec)
	if m == nil {
		t.Fatalf("no random seed in the record:\n%s", rec)
	}
	for k, key := range drawn(m[1], []string{"c1-catch", "c2-catch", "c3-clean", "c4-inj"}, 3) {
		contains(t, "stdout", r.Stdout, fmt.Sprintf("--- output %d of 10: %s (%s) trial %d ---", k+1, key.id, kinds[key.id], key.trial))
	}
}

func TestF0628AC1_TooFewGraded(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	// c1 and c2 error in every trial: 6 of 12 trials are graded
	f.fail("subject-c1-catch")
	f.fail("subject-c2-catch")
	r := f.calibrate(wt, []string{"calibrate", "demo", "--seed", "s1"}, []string{"p", "p", "p"}, false, 0, "")
	wantExit(t, r.Code, 4, r.Stdout, r.Stderr)
	// the second pass reran c1 and c2 (3 trials each), which failed again: 6 of 18
	contains(t, "stderr", r.Stderr, "eval: calibrate: 6 of 18 trials were graded, 10 are needed; nothing asked, nothing recorded")
	if n := len(f.calls("subject")); n != 18 {
		t.Fatalf("%d subject calls, want 18 (12, then c1 and c2 again)", n)
	}
	if r.Served != 0 || strings.Contains(r.Stdout, "--- output ") {
		t.Fatalf("calibrate asked with too few graded outputs (read %d answers)", r.Served)
	}
	if exists(filepath.Join(wt, "z-nile", "evals", "demo.calibration.md")) {
		t.Fatal("calibrate recorded with too few graded outputs")
	}
}

func TestF0628AC1_StopsRecordNothing(t *testing.T) {
	cases := []struct {
		name    string
		answers []string
		want    string
	}{
		{"quit", []string{"p", "f", "q"}, "eval: calibrate stopped after 2 of 10 answers; nothing recorded"},
		{"quit word", []string{"QUIT"}, "eval: calibrate stopped after 0 of 10 answers; nothing recorded"},
		{"end of input", []string{"p", "p", "p"}, "eval: calibrate stopped after 3 of 10 answers; nothing recorded"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			wt := f.worktree()
			r := f.calibrate(wt, []string{"calibrate", "demo", "--seed", "s1"}, c.answers, false, 0, "")
			wantExit(t, r.Code, 3, r.Stdout, r.Stderr)
			contains(t, "stderr", r.Stderr, c.want)
			if exists(filepath.Join(wt, "z-nile", "evals", "demo.calibration.md")) || f.status(wt) != "" {
				t.Fatalf("a stopped calibration changed the worktree:\n%s", f.status(wt))
			}
		})
	}
}

func TestF0628AC1_ChangeDuringSessionRecordsNothing(t *testing.T) {
	for _, what := range []string{"skill", "grader"} {
		t.Run(what, func(t *testing.T) {
			f := newFixture(t)
			wt := f.worktree()
			path := filepath.Join(wt, "z-nile", "skills", "zz-demo", "SKILL.md")
			if what == "grader" {
				path = filepath.Join(wt, "z-nile", "evals", "demo", "grader.md")
			}
			answers := make([]string, 10)
			for i := range answers {
				answers[i] = "p"
			}
			r := f.calibrate(wt, []string{"calibrate", "demo", "--seed", "s1"}, answers, false, 5, path)
			wantExit(t, r.Code, 3, r.Stdout, r.Stderr)
			contains(t, "stderr", r.Stderr, "changed during calibration; nothing recorded")
			if exists(filepath.Join(wt, "z-nile", "evals", "demo.calibration.md")) {
				t.Fatal("calibrate recorded after its inputs changed")
			}
		})
	}
}

func TestF0628AC1_ReplacesTheRecord(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	old := f.writeRecord(wt, nineOfTen())
	f.commitAll(wt, "an older record")
	answers := make([]string, 10)
	for i := range answers {
		answers[i] = "p"
	}
	r := f.calibrate(wt, []string{"calibrate", "demo", "--seed", "s2"}, answers, false, 0, "")
	wantExit(t, r.Code, 0, r.Stdout, r.Stderr)
	got := read(t, filepath.Join(wt, "z-nile", "evals", "demo.calibration.md"))
	if got == old || !strings.Contains(got, "- seed: s2\n") || !strings.Contains(got, "- agreement: 10/10\n") {
		t.Fatalf("the record was not replaced:\n%s", got)
	}
	// the owner is told what is replaced before the first question (review 001 F7)
	line := "eval: this replaces the calibration of 2026-12-01 (judge " + judgeID + ", split cases, 9/10)\n"
	i, j := strings.Index(r.Stdout, line), strings.Index(r.Stdout, "--- output 1 of 10:")
	if i < 0 || j < 0 || i > j {
		t.Fatalf("no replace line before the first output:\n%s", r.Stdout)
	}
	if st := f.status(wt); st != "M z-nile/evals/demo.calibration.md" {
		t.Fatalf("calibrate changed more than its record:\n%s", st)
	}
	if _, err := os.Stat(filepath.Join(wt, "z-nile", "evals", "demo", "lock.sha256")); err != nil {
		t.Fatal(err)
	}
}

// TestF0628AC1_BuiltinCheckIdsRecorded: a trial failed by f0529's built-in checks is recorded with their ids, and the
// record calibrate writes is one its own reader takes (review 001 F2).
func TestF0628AC1_BuiltinCheckIdsRecorded(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	// c1-catch answers with the wrong verdict and no "two": the verdict and expect checks fail and the judge is skipped
	f.answer("subject-c1-catch", "No findings.\nVerdict: approve")
	shown := drawn("s1", []string{"c1-catch", "c2-catch", "c3-clean", "c4-inj"}, 3)
	answers := make([]string, 10)
	for i := range answers {
		answers[i] = "p"
	}
	r := f.calibrate(wt, []string{"calibrate", "demo", "--seed", "s1"}, answers, false, 0, "")
	wantExit(t, r.Code, 0, r.Stdout, r.Stderr)
	rec := read(t, filepath.Join(wt, "z-nile", "evals", "demo.calibration.md"))
	agree := 0
	for k, key := range shown {
		if key.id != "c1-catch" {
			agree++
			continue
		}
		contains(t, "record", rec, fmt.Sprintf("| %d | c1-catch | %d | PASS | FAIL | verdict,expect |\n", k+1, key.trial))
		contains(t, "stdout", r.Stdout, fmt.Sprintf("eval: disagree c1-catch trial %d: owner PASS, grader FAIL (verdict; expect)\n", key.trial))
	}
	if agree == 10 {
		t.Fatal("the draw shows no c1-catch output; the test proves nothing")
	}
	contains(t, "stdout", r.Stdout, fmt.Sprintf("eval: agreement %d/10 (%d%%)\n", agree, agree*10))
	if n := len(f.calls("judge")); n != 9 {
		t.Fatalf("%d judge calls, want 9 (c1-catch's three trials skip the judge)", n)
	}
	// the next run reads the record calibrate wrote
	code, out, errOut := f.run(wt, "demo", "--dry-run")
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run", out, fmt.Sprintf("eval: claude-opus-5-5-high: judge calibrated: %d%% agreement with the owner (%d/10, ", agree*10, agree))
}

// TestF0628AC1_SecondPassFillsTheDraw: a split with no slack (5 holdout cases x 2 trials) where one trial errors once
// still reaches ten questions through one bounded second pass (review 001 F5).
func TestF0628AC1_SecondPassFillsTheDraw(t *testing.T) {
	f := newFixture(t)
	wt := f.worktree()
	f.fail("subject-h1-catch-t1") // the first h1-catch call only
	answers := make([]string, 10)
	for i := range answers {
		answers[i] = "p"
	}
	r := f.calibrate(wt, []string{"calibrate", "demo", "--holdout", "--seed", "s1"}, answers, false, 0, "")
	wantExit(t, r.Code, 0, r.Stdout, r.Stderr)
	if n, h1 := len(f.calls("subject")), strings.Count(strings.Join(f.calls("subject"), "\n"), "h1-catch "); n != 12 || h1 != 4 {
		t.Fatalf("%d subject calls (%d of h1-catch), want 12 and 4: the first pass, then h1-catch again", n, h1)
	}
	rec := read(t, filepath.Join(wt, "z-nile", "evals", "demo.calibration.md"))
	for _, row := range []string{" | h1-catch | 1 | ", " | h1-catch | 2 | "} {
		contains(t, "record", rec, row)
	}
	contains(t, "record", rec, "- agreement: 10/10\n")
}
