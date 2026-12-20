package f0629_acceptance_test

// AC4: the cost cap counts every proposer, tuning and holdout token; an iteration starts only when the tokens spent, the
// largest iteration so far (the start measure before the first) and the holdout estimate fit the cap; with no room for
// the holdout no branch is offered; a cap below the first iteration's estimate calls no proposer; the log and stdout
// state the tokens spent of the cap and any overrun. Numbers (design E7): every subject and judge call 15 tokens, every
// proposer call 150; the start measure 105 (60 subject, 45 judge: c1-catch fails a check, so no judge), the holdout
// estimate 2 x ceil(105 x 5 / 4) = 264, a measured iteration of v1 150 + 120 = 270, a holdout measure 150. The proposer's
// call is capped at the tokens the cap leaves after the holdout's reserve (O24).

import (
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestF0629AC4_CapStopsBeforeAnIteration(t *testing.T) {
	f := newFixture(t)
	f.variants("v1", "v2")
	code, out, errOut := f.opt("--max-cost", "800")
	wantExit(t, code, 0, out, errOut)
	if got := len(f.calls("proposer")); got != 1 {
		t.Fatalf("%d proposer calls, want 1: 105 + 105 + 264 = 474 fits 800, 375 + 270 + 264 = 909 does not", got)
	}
	if _, holdout := f.subjectCalls(); holdout != 10 {
		t.Fatalf("%d holdout subject calls, want 10: 375 + 264 = 639 fits 800", holdout)
	}
	log := f.logText(f.WT)
	for _, want := range []string{"### Iteration 1: kept", "- spent: 375 of 800", "- stop: cost cap: 375 + 270 + 264 > 800",
		"- result: branch eval-optimize/demo-", "- spent: 675 of 800 tokens\n", "- exit: 0"} {
		contains(t, "the log", log, want)
	}
	lacks(t, "the log", log, "over by")
	contains(t, "stdout", out, "eval: optimize: spent 675 of 800 tokens\n")
	if len(f.branches()) != 1 {
		t.Fatalf("branches %v", f.branches())
	}
}

func TestF0629AC4_NoRoomForTheHoldout(t *testing.T) {
	f := newFixture(t)
	f.variants("v1", "v2")
	before := f.state()
	code, out, errOut := f.opt("--max-cost", "600") // the proposer's budget: 600 - 105 - 264 = 231, its 150 fit
	wantExit(t, code, 1, out, errOut)
	f.unchanged(before)
	f.noBranch()
	if got := len(f.calls("proposer")); got != 1 {
		t.Fatalf("%d proposer calls, want 1", got)
	}
	if _, holdout := f.subjectCalls(); holdout != 0 {
		t.Fatalf("%d holdout subject calls with no room for the holdout", holdout)
	}
	log := f.logText(f.WT)
	for _, want := range []string{"### Iteration 1: kept", "- stop: cost cap: 375 + 270 + 264 > 600",
		"- result: the cost cap leaves no room for the holdout (spent 375, holdout estimate 264, cap 600); no branch",
		"- spent: 375 of 600 tokens", "- exit: 1"} {
		contains(t, "the log", log, want)
	}
	lacks(t, "the log", log, "### Holdout")
}

func TestF0629AC4_CapBelowTheFirstIteration(t *testing.T) {
	f := newFixture(t)
	f.variants("v1")
	code, out, errOut := f.opt("--max-cost", "400")
	wantExit(t, code, 1, out, errOut)
	if got := len(f.calls("proposer")); got != 0 {
		t.Fatalf("%d proposer calls, want none: 105 + 105 + 264 = 474 > 400", got)
	}
	log := f.logText(f.WT)
	for _, want := range []string{"- stop: cost cap: 105 + 105 + 264 > 400", "- result: no edit kept; no branch", "- spent: 105 of 400 tokens", "- exit: 1"} {
		contains(t, "the log", log, want)
	}
	f.noBranch()

	// a cap below the start measure itself: the start runs (nothing is known before it), then the overrun is stated
	g := newFixture(t)
	g.variants("v1")
	code, out, errOut = g.opt("--max-cost", "100")
	wantExit(t, code, 1, out, errOut)
	if got := len(g.calls("proposer")); got != 0 {
		t.Fatalf("%d proposer calls past the cap", got)
	}
	contains(t, "the log", g.logText(g.WT), "- spent: 105 of 100 tokens, over by 5")
	contains(t, "stdout", out, "eval: optimize: spent 105 of 100 tokens, over by 5")
}

// With a cap of 480 the first iteration may start (105 + 105 + 264 = 474), and the proposer gets the 480 - 105 - 264 =
// 111 tokens left as its max_tokens. A proposer that reports 450 passes it: whether it ends by itself at once (the
// count rule alone must discard it) or keeps running after the report (modelstep must stop it, so it never reaches the
// line after its hold), the run ends at the cost cap, the candidate is never measured, and the overrun is at most what
// the stream reported.
func TestF0629AC4_ProposerCappedAtTheBudgetLeft(t *testing.T) {
	for _, held := range []bool{false, true} {
		t.Run(map[bool]string{false: "ends_at_once", true: "keeps_running"}[held], func(t *testing.T) { proposerCapped(t, held) })
	}
}

func proposerCapped(t *testing.T, held bool) {
	f := newFixture(t)
	f.variants("v1")
	write(t, filepath.Join(f.Ctl, "proposer-usage"), "400")
	if held {
		write(t, filepath.Join(f.Ctl, "proposer-hold-after-usage"), "")
	}
	code, out, errOut := f.opt("--max-cost", "480")
	wantExit(t, code, 1, out, errOut)
	f.noBranch()
	if got := len(f.calls("proposer")); got != 1 {
		t.Fatalf("%d proposer calls, want 1", got)
	}
	if tuning, holdout := f.subjectCalls(); tuning != 4 || holdout != 0 {
		t.Fatalf("%d tuning and %d holdout subject calls after a capped proposer, want 4 and 0", tuning, holdout)
	}
	log := f.logText(f.WT)
	for _, want := range []string{"### Iteration 1: discarded (the proposer passed the 111 tokens left)",
		"- stop: cost cap: the proposer passed the 111 tokens left", "- result: no edit kept; no branch", "- exit: 1"} {
		contains(t, "the log", log, want)
	}
	m := regexp.MustCompile(`- spent: ([0-9]+) of 480 tokens`).FindStringSubmatch(log)
	if m == nil {
		t.Fatalf("no outcome spent line:\n%s", log)
	}
	if n, _ := strconv.Atoi(m[1]); n > 105+450 {
		t.Fatalf("spent %d, want at most 555 (the start and the proposer's one reported chunk)", n)
	}
	if held && exists(filepath.Join(f.Log, "proposer-after-hold")) {
		t.Fatal("the proposer ran on past its budget: modelstep did not stop it")
	}
}
