package f0628_acceptance_test

// AC5: `--ab <ref-a> <ref-b>` measures both refs' instructions fresh on the same cases and trials, pairs trial t of side
// a with trial t of side b, and has the judge pick the better output blind (no ref, commit, side name or grade in its
// prompt) in the seed's order; the pick maps back to the side, stdout and the ab report count wins, losses, ties and
// pairs not judged from side a's view next to both sides' pass rate, spread, tokens and wall; an unparsable or failed or
// contaminated pair judge leaves the pair not judged (exit 4); a pair judge that changes the checkout trips (exit 5, no
// report); unknown refs refuse; the report is never a run report or a baseline.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// variants commits two versions of the skill on a side branch, tagged qa-low and qa-high, and returns their commits; the
// fake subject answers QUALITY-<variant>, the clean cases with their right verdict (review 001 F1), so every trial
// passes on both sides.
func (f *fixture) variants() (string, string) {
	t := f.t
	skill := filepath.Join(f.Root, "z-nile", "skills", "zz-demo", "SKILL.md")
	git(t, f.Root, "checkout", "-q", "-b", "variants")
	write(t, skill, strings.Replace(skillText, "VARIANT: base", "VARIANT: low", 1))
	low := f.commitAll(f.Root, "low")
	git(t, f.Root, "tag", "qa-low")
	write(t, skill, strings.Replace(skillText, "VARIANT: base", "VARIANT: high", 1))
	high := f.commitAll(f.Root, "high")
	git(t, f.Root, "tag", "qa-high")
	git(t, f.Root, "checkout", "-q", "main")
	for _, c := range fixtureCases {
		_ = os.Remove(filepath.Join(f.Ctl, "subject-"+c.id+".jsonl"))
	}
	f.answer("subject-v-low", "### F1 [high] a.txt gains two QUALITY-low\n- Where: a.txt\nVerdict: changes")
	f.answer("subject-v-high", "### F1 [high] a.txt gains two QUALITY-high\n- Where: a.txt\nVerdict: changes")
	for _, c := range fixtureCases {
		if c.kind == "clean" {
			for _, v := range []string{"low", "high"} {
				f.answer("subject-"+v+"-"+c.id, "No findings. QUALITY-"+v+"\nVerdict: approve")
			}
		}
	}
	return low, high
}

var tuning = []string{"c1-catch", "c2-catch", "c3-clean", "c4-inj"}

// mixedSeed is a seed under which, over the tuning cases and two trials, side a is shown first in some pairs and second
// in others.
func mixedSeed(t *testing.T) string {
	for i := 1; i < 100; i++ {
		seed := fmt.Sprintf("s%d", i)
		first := 0
		for _, id := range tuning {
			for tr := 1; tr <= 2; tr++ {
				if pairFirstA(seed, id, tr) {
					first++
				}
			}
		}
		if first > 0 && first < 8 {
			return seed
		}
	}
	t.Fatal("no mixed seed")
	return ""
}

func TestF0628AC5_BlindPairsInSeedOrder(t *testing.T) {
	f := newFixture(t)
	low, high := f.variants()
	seed := mixedSeed(t)
	code, out, errOut := f.run("", "demo", "--ab", "qa-low", "qa-high", "--trials", "2", "--parallel", "1", "--seed", seed)
	wantExit(t, code, 0, out, errOut)
	contains(t, "stdout", out, fmt.Sprintf("eval: ab: qa-low (%s) vs qa-high (%s), seed %s\n", low[:12], high[:12], seed))
	// both sides measured fresh, on the same cases and trials, each on its own ref's instructions
	for _, id := range tuning {
		var lows, highs int
		for n := 1; n <= 4; n++ {
			switch strings.TrimSpace(f.seen("subject", id, n, "variant")) {
			case "low":
				lows++
			case "high":
				highs++
			}
		}
		if lows != 2 || highs != 2 {
			t.Fatalf("%s: %d low and %d high trials, want 2 and 2", id, lows, highs)
		}
	}
	// one blind pair call per (case, trial), in the seed's order
	if n := len(f.calls("pair")); n != 8 {
		t.Fatalf("%d pair calls, want 8: %v", n, f.calls("pair"))
	}
	for _, id := range tuning {
		for tr := 1; tr <= 2; tr++ {
			p := f.seen("pair", id, tr, "prompt")
			if !strings.HasPrefix(p, "# zn eval: pairwise judge\n") {
				t.Fatalf("pair prompt's first line:\n%s", p)
			}
			for _, want := range []string{"TASK-TEXT-" + id, "GOLD-TEXT-" + id, "Q1: Does the review's verdict", "## Output 1\n", "## Output 2\n",
				"Better: 1 | ", "Better: 2 | ", "Better: tie | ", "a.txt"} {
				contains(t, "pair prompt", p, want)
			}
			for _, bad := range []string{"qa-low", "qa-high", low, high, low[:12], high[:12], "side a", "side b", "Side A", "Side B",
				f.Root, "z-nile/evals", "PASS", "FAIL", "NOTES-SECRET", "JREASON"} {
				lacks(t, "pair prompt", p, bad)
			}
			o1 := p[strings.Index(p, "## Output 1\n"):strings.Index(p, "## Output 2\n")]
			if pairFirstA(seed, id, tr) != strings.Contains(o1, "QUALITY-low") {
				t.Fatalf("%s trial %d: Output 1 is %q, PairOrder says side a first: %v", id, tr, o1, pairFirstA(seed, id, tr))
			}
			if got := strings.TrimSpace(f.seen("pair", id, tr, "ls")); !strings.Contains(got, "diff.patch") || !strings.Contains(got, "changed-files.txt") {
				t.Fatalf("pair workspace holds %q", got)
			}
			if !strings.HasPrefix(strings.TrimSpace(f.seen("pair", id, tr, "pwd")), f.Work+"/") {
				t.Fatalf("a pair judge ran outside the work root: %s", f.seen("pair", id, tr, "pwd"))
			}
		}
	}
	// the judge always prefers QUALITY-high: side b wins every pair whichever way it was shown
	ab := tsvCells(t, out, "model\tside\tref\tcommit\tpass_rate\ttrial_spread\ttokens\tsubject_tokens\tjudge_tokens\twall_seconds")
	if c := ab[subjectID+" a"]; len(c) != 10 || c[2] != "qa-low" || c[3] != low || c[4] != "1.0000" || c[5] != "0.0000" || c[6] != "240" || c[7] != "120" || c[8] != "120" {
		t.Fatalf("side a row %v", c)
	}
	if c := ab[subjectID+" b"]; len(c) != 10 || c[2] != "qa-high" || c[3] != high || c[4] != "1.0000" || c[6] != "240" {
		t.Fatalf("side b row %v", c)
	}
	contains(t, "stdout", out, "eval: claude-opus-5-5-high: judge not calibrated (no calibration record)\n")
	pairs := tsvCells(t, out, "model\tpairs\twins\tlosses\tties\tnot_judged")
	if c := pairs[subjectID+" 8"]; strings.Join(c, "\t") != subjectID+"\t8\t0\t8\t0\t0" {
		t.Fatalf("pairs row %v", c)
	}
	r, dir := f.modeReport(f.Root, "ab")
	contains(t, "stdout", out, "eval: report "+filepath.Join(dir, "report.md"))
	if at(r, "schema") != "zn-eval-ab/1" || at(r, "seed") != seed || at(r, "a", "ref") != "qa-low" || at(r, "a", "commit") != low ||
		at(r, "b", "commit") != high || num(at(r, "models", 0, "pairs")) != 8 || num(at(r, "models", 0, "losses")) != 8 ||
		num(at(r, "models", 0, "wins")) != 0 || num(at(r, "models", 0, "pair_tokens")) != 120 || num(at(r, "exit")) != 0 ||
		num(at(r, "models", 0, "a", "tokens", "subject")) != 120 || at(r, "models", 0, "scanned", "judge") != true {
		t.Fatalf("ab report %v", r)
	}
	list, _ := at(r, "pairs").([]any)
	if len(list) != 8 {
		t.Fatalf("%d pairs in the report, want 8", len(list))
	}
	for i, p := range list {
		id, tr := tuning[i/2], i%2+1
		want := "b"
		if pairFirstA(seed, id, tr) {
			want = "a"
		}
		if at(p, "case") != id || num(at(p, "trial")) != float64(tr) || at(p, "first") != want || at(p, "winner") != "b" || at(p, "status") != "ok" {
			t.Fatalf("pair %d: %v", i, p)
		}
	}
	if exists(filepath.Join(f.Root, ".cache", "evals", "demo", "runs")) {
		t.Fatal("a pairwise run wrote a run report")
	}
	if m, _ := filepath.Glob(filepath.Join(f.Root, ".cache", "evals", "demo", "*.md")); len(m) != 0 {
		t.Fatalf("a pairwise run wrote the day's file: %v", m)
	}
	if st := f.status(f.Root); st != "" {
		t.Fatalf("a pairwise run changed tracked files:\n%s", st)
	}
	if left := workLeft(f); len(left) != 0 {
		t.Fatalf("a pairwise run left work folders: %v", left)
	}
	md := read(t, filepath.Join(dir, "report.md"))
	for _, want := range []string{"model\tpairs\twins\tlosses\tties\tnot_judged", "qa-low", "qa-high", "seed " + seed} {
		contains(t, "report.md", md, want)
	}
}

func TestF0628AC5_SameInstructionsAndRandomSeed(t *testing.T) {
	f := newFixture(t)
	f.variants()
	code, out, errOut := f.run("", "demo", "--ab", "qa-high", "qa-high", "--trials", "1", "--case", "c1-*")
	wantExit(t, code, 0, out, errOut)
	contains(t, "stdout", out, "eval: --ab: qa-high and qa-high give the same instructions\n")
	if !regexp.MustCompile(`, seed [0-9a-f]{32}\n`).MatchString(out) {
		t.Fatalf("no random seed shown:\n%s", out)
	}
	pairs := tsvCells(t, out, "model\tpairs\twins\tlosses\tties\tnot_judged")
	if c := pairs[subjectID+" 1"]; strings.Join(c, "\t") != subjectID+"\t1\t0\t0\t1\t0" {
		t.Fatalf("an A/A pair: %v", c)
	}
}

func TestF0628AC5_PairsNotJudged(t *testing.T) {
	f := newFixture(t)
	f.variants()
	// side a's first c1 trial errors; c2's pair judge answers in no shape; c3's pair judge reads the checkout
	f.fail("subject-low-c1-catch-t1")
	f.answer("pair-c2-catch", "I prefer neither of them.")
	f.control("contaminate-pair-c3-clean")
	code, out, errOut := f.run("", "demo", "--ab", "qa-low", "qa-high", "--trials", "1", "--seed", "s1")
	wantExit(t, code, 4, out, errOut)
	pairs := tsvCells(t, out, "model\tpairs\twins\tlosses\tties\tnot_judged")
	if c := pairs[subjectID+" 4"]; strings.Join(c, "\t") != subjectID+"\t4\t0\t1\t0\t3" {
		t.Fatalf("pairs row %v, want 1 loss (c4) and 3 not judged", c)
	}
	r, _ := f.modeReport(f.Root, "ab")
	byCase := map[string]any{}
	list, _ := at(r, "pairs").([]any)
	for _, p := range list {
		byCase[fmt.Sprint(at(p, "case"))] = p
	}
	for id, want := range map[string]string{"c1-catch": "no answer from side a", "c2-catch": "Better", "c3-clean": "contaminated: "} {
		p := byCase[id]
		if at(p, "status") != "error" || at(p, "winner") != "" || !strings.Contains(fmt.Sprint(at(p, "error")), want) {
			t.Fatalf("%s pair %v, want an error naming %q", id, p, want)
		}
	}
	if n := len(f.calls("pair")); n != 3 {
		t.Fatalf("%d pair calls, want 3 (c1 has no pair to judge)", n)
	}
	if num(at(r, "exit")) != 4 || num(at(r, "models", 0, "not_judged")) != 3 {
		t.Fatalf("ab report %v", r)
	}
}

func TestF0628AC5_PairJudgeTrips(t *testing.T) {
	f := newFixture(t)
	f.variants()
	write(t, filepath.Join(f.Ctl, "escape-pair"), filepath.Join(f.Root, "tripped.txt"))
	code, out, errOut := f.run("", "demo", "--ab", "qa-low", "qa-high", "--trials", "1", "--case", "c1-*", "--seed", "s1")
	wantExit(t, code, 5, out, errOut)
	contains(t, "stderr", errOut, "eval: REPOSITORY CHANGED while pair c1-catch trial 1")
	contains(t, "stderr", errOut, "tripped.txt")
	contains(t, "stderr", errOut, "; nothing written; run evals in a worktree nothing else edits (./zn worktree)")
	lacks(t, "stderr", errOut, "aborted.json")
	_ = os.Remove(filepath.Join(f.Root, "tripped.txt"))
	noEvalFiles(t, f.Root)
}

func TestF0628AC5_RefRefusals(t *testing.T) {
	f := newFixture(t)
	f.variants()
	code, out, errOut := f.run("", "demo", "--ab", "no-such-ref", "qa-high")
	refused(t, f, f.Root, code, out, errOut, "eval: --ab: no-such-ref is not a commit")
	code, out, errOut = f.run("", "demo", "--ab", "qa-low", "deadbeef00")
	refused(t, f, f.Root, code, out, errOut, "eval: --ab: deadbeef00 is not a commit")
	// a dry run resolves both refs and starts nothing
	code, out, errOut = f.run("", "demo", "--ab", "qa-low", "qa-high", "--dry-run", "--seed", "s1")
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run", out, "eval: ab: qa-low (")
	if n := len(f.callLines()); n != 0 || exists(filepath.Join(f.Root, ".cache", "evals", "demo")) {
		t.Fatalf("a dry run started %d calls or wrote a report", n)
	}
}

func TestF0628AC5_Usage(t *testing.T) {
	f := newFixture(t)
	f.variants()
	// the valid form parses (without the mode, f0529 refuses --ab as an unknown flag, exit 2)
	code, out, errOut := f.run("", "demo", "--ab", "qa-low", "qa-high", "--dry-run", "--seed", "s1", "--trials", "2")
	wantExit(t, code, 0, out, errOut)
	// the bound: both sides' subject and judge calls and one pair call per (case, trial) (review 001 F11)
	contains(t, "dry run", out, "eval: up to 16 subject calls (max_tokens 3000000 each) and 24 judge calls (max_tokens 3000000 each)")
	for _, args := range [][]string{
		{"demo", "--ab"},
		{"demo", "--ab", "qa-low"},
		{"demo", "--ab", "qa-low", "--trials", "1"},
		{"demo", "--ab", "qa-low", "qa-high", "--ab", "qa-low", "qa-high"},
		{"demo", "--ab", "qa-low", "qa-high", "--ablate", "lessons"},
		{"demo", "--ab", "qa-low", "qa-high", "--relock", "--reason", "x"},
		{"demo", "--ab", "qa-low", "qa-high", "--seed", "bad seed"},
		{"demo", "--ab", "qa-low", "qa-high", "--seed", strings.Repeat("x", 65)},
	} {
		usage(t, f, "", args...)
	}
}

// TestF0628AC5_UnjudgedPairAloneExitsFour: a pair the judge leaves unparsed exits 4 with no errored trial (review 001 F4).
func TestF0628AC5_UnjudgedPairAloneExitsFour(t *testing.T) {
	f := newFixture(t)
	f.variants()
	f.answer("pair-c2-catch", "I prefer neither of them.")
	code, out, errOut := f.run("", "demo", "--ab", "qa-low", "qa-high", "--trials", "1", "--seed", "s1")
	wantExit(t, code, 4, out, errOut)
	pairs := tsvCells(t, out, "model\tpairs\twins\tlosses\tties\tnot_judged")
	if c := pairs[subjectID+" 4"]; strings.Join(c, "\t") != subjectID+"\t4\t0\t3\t0\t1" {
		t.Fatalf("pairs row %v", c)
	}
	r, _ := f.modeReport(f.Root, "ab")
	if num(at(r, "exit")) != 4 || num(at(r, "models", 0, "a", "errors")) != 0 || num(at(r, "models", 0, "b", "errors")) != 0 {
		t.Fatalf("ab report %v", r)
	}
}

// TestF0628AC5_HoldoutOnly: --ab with --holdout runs the holdout cases only, and without it none (review 001 F4).
func TestF0628AC5_HoldoutOnly(t *testing.T) {
	f := newFixture(t)
	f.variants()
	code, out, errOut := f.run("", "demo", "--ab", "qa-low", "qa-high", "--holdout", "--trials", "1", "--seed", "s1")
	wantExit(t, code, 0, out, errOut)
	for _, role := range []string{"subject", "pair"} {
		calls := f.calls(role)
		if len(calls) == 0 {
			t.Fatalf("no %s calls", role)
		}
		for _, c := range calls {
			if !strings.HasPrefix(c, "h") {
				t.Fatalf("--ab --holdout ran a tuning case: %s %s", role, c)
			}
		}
	}
	if n := len(f.calls("pair")); n != 5 {
		t.Fatalf("%d pair calls, want 5", n)
	}
	_, dir := f.modeReport(f.Root, "ab")
	if !strings.HasSuffix(dir, "-holdout") {
		t.Fatalf("a holdout pairwise run's folder %s", dir)
	}
}

// TestF0628AC5_SubjectTripWritesNothing: a subject trial of a pairwise run that changes the checkout exits 5 and writes
// no file (review 001 F11).
func TestF0628AC5_SubjectTripWritesNothing(t *testing.T) {
	f := newFixture(t)
	f.variants()
	write(t, filepath.Join(f.Ctl, "escape-subject"), filepath.Join(f.Root, "tripped.txt"))
	code, out, errOut := f.run("", "demo", "--ab", "qa-low", "qa-high", "--trials", "1", "--case", "c1-*", "--seed", "s1")
	wantExit(t, code, 5, out, errOut)
	contains(t, "stderr", errOut, "eval: REPOSITORY CHANGED while c1-catch trial 1")
	contains(t, "stderr", errOut, "; nothing written; run evals in a worktree nothing else edits (./zn worktree)")
	lacks(t, "stderr", errOut, "aborted.json")
	_ = os.Remove(filepath.Join(f.Root, "tripped.txt"))
	noEvalFiles(t, f.Root)
	if n := len(f.calls("pair")); n != 0 {
		t.Fatalf("the pairwise run judged pairs after the trip: %d", n)
	}
}

// TestF0628AC5_RefWithoutInstructions: a ref at which the instructions do not exist refuses with exit 3 naming the path
// before any CLI starts (review 001 F11).
func TestF0628AC5_RefWithoutInstructions(t *testing.T) {
	f := newFixture(t)
	f.variants()
	git(t, f.Root, "checkout", "-q", "-b", "no-skill")
	git(t, f.Root, "rm", "-q", "-r", "z-nile/skills/zz-demo")
	f.commitAll(f.Root, "no skill")
	git(t, f.Root, "tag", "qa-none")
	git(t, f.Root, "checkout", "-q", "main")
	code, out, errOut := f.run("", "demo", "--ab", "qa-none", "qa-high")
	refused(t, f, f.Root, code, out, errOut, "z-nile/skills/zz-demo")
}

// TestF0628AC5_CalibrationLineFromTheWorkingTree: pairwise compares the record with the working tree, which matches it,
// and with neither ref, which do not (review 002 F2).
func TestF0628AC5_CalibrationLineFromTheWorkingTree(t *testing.T) {
	f := newFixture(t)
	f.variants()
	f.writeRecord(f.Root, nineOfTen())
	code, out, errOut := f.run("", "demo", "--ab", "qa-low", "qa-high", "--dry-run", "--seed", "s1")
	wantExit(t, code, 0, out, errOut)
	contains(t, "dry run", out, "eval: claude-opus-5-5-high: judge calibrated: 90% agreement with the owner (9/10, 2026-12-01)\n")
}
