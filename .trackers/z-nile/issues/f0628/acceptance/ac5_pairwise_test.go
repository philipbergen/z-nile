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
// fake subject answers QUALITY-<variant>, and the clean cases answer like the others.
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
	ab := tsvCells(t, out, "model\tside\tref\tcommit\tpass_rate\ttrial_spread\ttokens\twall_seconds")
	if c := ab[subjectID+" a"]; len(c) != 8 || c[2] != "qa-low" || c[3] != low || c[4] != "1.0000" || c[5] != "0.0000" || c[6] != "240" {
		t.Fatalf("side a row %v", c)
	}
	if c := ab[subjectID+" b"]; len(c) != 8 || c[2] != "qa-high" || c[3] != high || c[4] != "1.0000" || c[6] != "240" {
		t.Fatalf("side b row %v", c)
	}
	pairs := tsvCells(t, out, "model\tpairs\twins\tlosses\tties\tnot_judged")
	if c := pairs[subjectID+" 8"]; strings.Join(c, "\t") != subjectID+"\t8\t0\t8\t0\t0" {
		t.Fatalf("pairs row %v", c)
	}
	r, dir := f.modeReport(f.Root, "ab")
	contains(t, "stdout", out, "eval: report "+filepath.Join(dir, "report.md"))
	if at(r, "schema") != "zn-eval-ab/1" || at(r, "seed") != seed || at(r, "a", "ref") != "qa-low" || at(r, "a", "commit") != low ||
		at(r, "b", "commit") != high || num(at(r, "models", 0, "pairs")) != 8 || num(at(r, "models", 0, "losses")) != 8 ||
		num(at(r, "models", 0, "wins")) != 0 || num(at(r, "models", 0, "pair_tokens")) != 120 || num(at(r, "exit")) != 0 {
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
	// the same seed replays the same order; the report cannot become a baseline
	wt := f.worktree()
	code, out, errOut = f.run(wt, "demo", "--set-baseline", filepath.Join(dir, "report.json"))
	wantExit(t, code, 3, out, errOut)
	if f.status(wt) != "" {
		t.Fatal("--set-baseline took a pairwise report")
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
	_ = os.Remove(filepath.Join(f.Root, "tripped.txt"))
	if m, _ := filepath.Glob(filepath.Join(f.Root, ".cache", "evals", "demo", "ab", "*", "report.json")); len(m) != 0 {
		t.Fatalf("a tripped pairwise run wrote a report: %v", m)
	}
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
