package f0629_acceptance_test

// AC1: the loop. In a linked worktree, optimize measures the starting skill on the tuning cases, gives the proposer the
// best SKILL.md each iteration, keeps an edit as one commit only when the passed trials rise with no errored trial and
// the subject tokens stay within grader.md's optimize_cost_margin over the start's, reverts it otherwise, stops at the
// iteration cap or after 3 iterations in a row with no kept edit, runs the holdout once after the last proposer call on
// the starting and the final skill (only with a kept edit), and offers a local branch only when the final holdout is not
// below the start's; every iteration is logged in .cache/evals/demo/optimize-<date>.md. Numbers: design E7.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// order gives the call-log index of the last proposer call and of the first holdout subject call (-1 for none).
func (f *fixture) order() (lastProposer, firstHoldout int) {
	lastProposer, firstHoldout = -1, -1
	for i, l := range f.callLines() {
		p := strings.Fields(l)
		if p[0] == "proposer" {
			lastProposer = i
		}
		if p[0] == "subject" && strings.HasPrefix(p[1], "h") && firstHoldout < 0 {
			firstHoldout = i
		}
	}
	return
}

func TestF0629AC1_KeepRevertAndBranch(t *testing.T) {
	f := newFixture(t)
	f.variants("v1", "v2", "v3", "v4")
	before := f.state()
	start := before.wtHead
	code, out, errOut := f.opt("--max-cost", "100000")
	wantExit(t, code, 0, out, errOut)
	f.unchanged(before)

	// the calls: start + 4 measured iterations on the 4 tuning cases, the holdout twice, after the last proposer call
	if got := len(f.calls("proposer")); got != 4 {
		t.Fatalf("%d proposer calls, want 4 (stop after 3 in a row with no kept edit)", got)
	}
	tuning, holdout := f.subjectCalls()
	if tuning != 20 || holdout != 10 {
		t.Fatalf("subject calls: %d tuning and %d holdout, want 20 and 10", tuning, holdout)
	}
	if lp, fh := f.order(); fh < lp {
		t.Fatalf("a holdout case ran (call %d) before the last proposer call (%d)", fh, lp)
	}
	// each iteration's proposer started from the best SKILL.md: v1 once kept, never a reverted v2 or v3
	contains(t, "iteration 1's SKILL.md", f.seen(1, "skill-in"), "VARIANT: base")
	for n := 2; n <= 4; n++ {
		contains(t, "a later iteration's SKILL.md", f.seen(n, "skill-in"), "VARIANT: v1")
	}

	// the branch: one commit on the start, changing only the skill's SKILL.md, by zn eval, local only
	bs := f.branches()
	if len(bs) != 1 || !stampRe.MatchString(bs[0]) {
		t.Fatalf("branches %v, want one eval-optimize/demo-<stamp>", bs)
	}
	b := bs[0]
	if n := git(t, f.Root, "rev-list", "--count", start+".."+b); n != "1" {
		t.Fatalf("%s has %s commits on the start, want 1", b, n)
	}
	if p := git(t, f.Root, "rev-parse", b+"^"); p != start {
		t.Fatalf("%s's parent is %s, want the start %s", b, p, start)
	}
	if d := git(t, f.Root, "diff", "--name-only", start, b); d != skillRel {
		t.Fatalf("%s changes %q, want only %s", b, d, skillRel)
	}
	contains(t, "the branch's SKILL.md", git(t, f.Root, "show", b+":"+skillRel), "VARIANT: v1")
	if who := git(t, f.Root, "log", "-1", "--format=%an <%ae>", b); who != "zn eval <zn-eval@example.invalid>" {
		t.Fatalf("the commit's author is %q", who)
	}
	if refs := git(t, f.Origin, "for-each-ref", "refs/heads/eval-optimize/"); refs != "" {
		t.Fatalf("the branch reached the origin: %s", refs)
	}
	if left := workLeft(f); len(left) != 0 {
		t.Fatalf("the run left work folders: %v", left)
	}

	// stdout
	for _, want := range []string{"eval: optimize: iteration 1: kept", "eval: optimize: iteration 2: reverted",
		"eval: optimize: branch " + b + " offered: 1 commit on " + start[:12] + ", each changing only " + skillRel,
		"eval: optimize: to read it: git log -p " + start[:12] + ".." + b,
		"the loop never pushes", "eval: optimize: to drop it: git branch -D " + b,
		"eval: optimize: spent 1485 of 100000 tokens", "eval: optimize: log "} {
		contains(t, "stdout", out, want)
	}

	// the log
	log := f.logText(f.WT)
	for _, want := range []string{"## Run ", ": demo\n", "- skill: " + skillRel, "- start: " + start, "- branch: eval-optimize/demo-",
		"- subject: " + subjectID + "; judge: " + judgeID + "; proposer: " + proposerID + " (design/risky)",
		"- trials: 1; tuning cases: 4; holdout cases: 5", "- max iterations: 10; max cost: 100000 tokens; cost margin: 10% (grader.md)",
		"### Iteration 0: start", "- tuning: 3/4 passed (0.7500); subject tokens 60; tokens 105",
		"### Iteration 1: kept", "- proposer: 150 tokens", "- tuning: 4/4 passed (1.0000), best 3/4; subject tokens 60 (start 60, limit 66); tokens 120",
		"-VARIANT: base", "+VARIANT: v1",
		"### Iteration 2: reverted (the tuning pass rate did not rise: 4/4, best 4/4)", "+VARIANT: v2",
		"### Iteration 3: reverted (the tuning pass rate did not rise: 4/4, best 4/4)",
		"### Iteration 4: reverted (the tuning pass rate did not rise: 4/4, best 4/4)",
		"### Holdout", "- start: 5/5 passed (1.0000)", "- final: 5/5 passed (1.0000)",
		"### Outcome", "- stop: 3 iterations in a row with no kept edit", "- result: branch " + b + " offered (1 commit on " + start[:12] + ")",
		"- spent: 1485 of 100000 tokens", "- exit: 0"} {
		contains(t, "the log", log, want)
	}
	if c := git(t, f.Root, "log", "-1", "--format=%s", b); c != "eval optimize demo: iteration 1" {
		t.Fatalf("the commit's subject is %q", c)
	}
	if i := strings.Index(log, "### Iteration 4"); i < 0 || strings.Index(log, "### Holdout") < i || strings.Index(log, "### Outcome") < strings.Index(log, "### Holdout") {
		t.Fatal("the log's blocks are not in run order")
	}
}

func TestF0629AC1_Overfit(t *testing.T) {
	f := newFixture(t)
	f.variants("v1")
	f.answer("subject-v1-h1-catch", failAnswer)
	before := f.state()
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 1, out, errOut)
	f.unchanged(before)
	f.noBranch()
	_, holdout := f.subjectCalls()
	if holdout != 10 {
		t.Fatalf("%d holdout subject calls, want 10 (start and final)", holdout)
	}
	log := f.logText(f.WT)
	for _, want := range []string{"### Iteration 1: kept", "- start: 5/5 passed", "- final: 4/5 passed", "- stop: iteration cap 1",
		"- result: overfit: holdout 4/5 below the start's 5/5; no branch", "- exit: 1"} {
		contains(t, "the log", log, want)
	}
	contains(t, "stdout", out, "overfit: holdout 4/5 below the start's 5/5; no branch")
}

func TestF0629AC1_IterationCapAndTwoCommits(t *testing.T) {
	f := newFixture(t)
	f.answer("subject-base-c2-catch", failAnswer)
	f.answer("subject-v1-c2-catch", failAnswer)
	f.variants("v1", "v2", "v3")
	start := git(t, f.WT, "rev-parse", "HEAD")
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "2")
	wantExit(t, code, 0, out, errOut)
	if got := len(f.calls("proposer")); got != 2 {
		t.Fatalf("%d proposer calls, want 2 (--max-iters 2)", got)
	}
	bs := f.branches()
	if len(bs) != 1 {
		t.Fatalf("branches %v", bs)
	}
	if n := git(t, f.Root, "rev-list", "--count", start+".."+bs[0]); n != "2" {
		t.Fatalf("%s commits on the start, want 2 (one per kept edit)", n)
	}
	if subj := git(t, f.Root, "log", "--format=%s", start+".."+bs[0]); subj != "eval optimize demo: iteration 2\neval optimize demo: iteration 1" {
		t.Fatalf("commit subjects %q", subj)
	}
	for _, c := range strings.Fields(git(t, f.Root, "rev-list", start+".."+bs[0])) {
		if d := git(t, f.Root, "diff-tree", "--no-commit-id", "--name-only", "-r", c); d != skillRel {
			t.Fatalf("commit %s changes %q", c, d)
		}
	}
	log := f.logText(f.WT)
	for _, want := range []string{"- tuning: 2/4 passed (0.5000)", "### Iteration 1: kept", "- tuning: 3/4 passed (0.7500), best 2/4",
		"### Iteration 2: kept", "- tuning: 4/4 passed (1.0000), best 3/4", "- stop: iteration cap 2", "offered (2 commits on " + start[:12] + ")"} {
		contains(t, "the log", log, want)
	}
	lacks(t, "the log", log, "### Iteration 3")
}

func TestF0629AC1_CostMargin(t *testing.T) {
	f := newFixture(t)
	f.variants("vcost", "vcheap")
	f.usageOf("vcost", 12)  // 17 a call, 68 a measure: over 60 x 1.10 = 66
	f.usageOf("vcheap", 11) // 16 a call, 64 a measure: within it
	start := git(t, f.WT, "rev-parse", "HEAD")
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "2")
	wantExit(t, code, 0, out, errOut)
	log := f.logText(f.WT)
	contains(t, "the log", log, "### Iteration 1: reverted (cost over the margin: subject tokens 68, limit 66)")
	contains(t, "the log", log, "### Iteration 2: kept")
	contains(t, "the log", log, "subject tokens 64 (start 60, limit 66)")
	bs := f.branches()
	if len(bs) != 1 {
		t.Fatalf("branches %v", bs)
	}
	contains(t, "the branch's SKILL.md", git(t, f.Root, "show", bs[0]+":"+skillRel), "VARIANT: vcheap")
	if n := git(t, f.Root, "rev-list", "--count", start+".."+bs[0]); n != "1" {
		t.Fatalf("%s commits, want 1: the reverted edit leaves none", n)
	}
}

func TestF0629AC1_NoEditKept(t *testing.T) {
	f := newFixture(t)
	f.answer("subject-c1-catch", failAnswer) // every variant fails c1-catch: no edit can rise
	f.variants("v1", "v2", "v3", "v4")
	before := f.state()
	code, out, errOut := f.opt("--max-cost", "100000")
	wantExit(t, code, 1, out, errOut)
	f.unchanged(before)
	f.noBranch()
	if got := len(f.calls("proposer")); got != 3 {
		t.Fatalf("%d proposer calls, want 3", got)
	}
	if _, holdout := f.subjectCalls(); holdout != 0 {
		t.Fatalf("%d holdout calls with no kept edit", holdout)
	}
	log := f.logText(f.WT)
	for _, want := range []string{"- stop: 3 iterations in a row with no kept edit", "- result: no edit kept; no branch", "- exit: 1"} {
		contains(t, "the log", log, want)
	}
	lacks(t, "the log", log, "### Holdout")
	contains(t, "stdout", out, "no edit kept; no branch")
}

func TestF0629AC1_ErroredStartMeasure(t *testing.T) {
	f := newFixture(t)
	f.fail("subject-c2-catch-t1")
	f.variants("v1")
	code, out, errOut := f.opt("--max-cost", "100000")
	wantExit(t, code, 4, out, errOut)
	if got := len(f.calls("proposer")); got != 0 {
		t.Fatalf("%d proposer calls after an errored start measure", got)
	}
	contains(t, "stderr", errOut, "errored trials in the start measure: 1")
	f.noBranch()
	if left := workLeft(f); len(left) != 0 {
		t.Fatalf("the run left work folders: %v", left)
	}
	// a killed loop's optimize folder (its .owner unlocked) is swept by the next eval, as f0529 sweeps its run folders
	dead := filepath.Join(f.Work, "optimize-demo-20200101-000000-99999-1")
	write(t, filepath.Join(dead, ".owner"), "")
	write(t, filepath.Join(dead, "repo.git", "x"), "x")
	f.fail("subject-c2-catch-t2")
	code, out, errOut = f.opt("--max-cost", "100000")
	wantExit(t, code, 4, out, errOut)
	if exists(dead) {
		t.Fatal("a dead optimize folder was not swept")
	}
}

func TestF0629AC1_ErroredHoldout(t *testing.T) {
	f := newFixture(t)
	f.variants("v1")
	f.fail("subject-v1-h2-catch-t2") // h2-catch's second call is the final skill's holdout trial
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 4, out, errOut)
	f.noBranch()
	log := f.logText(f.WT)
	contains(t, "the log", log, "- result: errored holdout trials: 1; no branch")
	contains(t, "the log", log, "- exit: 4")
}

// No hook runs in the scratch repository: it is made from an empty template and every command on it pins
// core.hooksPath. The fixture's global git configuration names a template whose reference-transaction hook records
// the git folder it ran for ($GIT_DIR); under the fence's hook pair that hook would still run through the fence's chain
// to the repository's own hooks folder. The case is red when the scratch is made from the default template and its
// commands are not pinned; AC3 (the scratch's hooks folder is empty while the proposer runs) is red when the template
// alone is dropped, and O6's package test, which asserts the pin on every scratch command, when the pin alone is.
func TestF0629AC1_NoHooksInTheScratch(t *testing.T) {
	f := newFixture(t)
	f.variants("v1")
	tmpl := filepath.Join(f.T, ".cache", "template")
	marker := filepath.Join(f.T, ".cache", "hook-ran")
	write(t, filepath.Join(tmpl, "hooks", "reference-transaction"), "#!/bin/sh\n(cd \"$GIT_DIR\" && pwd -P) >> '"+marker+"'\nexit 0\n")
	if err := os.Chmod(filepath.Join(tmpl, "hooks", "reference-transaction"), 0o755); err != nil {
		t.Fatal(err)
	}
	gc := filepath.Join(f.T, ".cache", "gitconfig")
	write(t, gc, "[init]\n\ttemplateDir = "+tmpl+"\n")
	f.ExtraEnv = append(f.ExtraEnv, "GIT_CONFIG_GLOBAL="+gc)
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 0, out, errOut)
	if len(f.branches()) != 1 {
		t.Fatalf("branches %v", f.branches())
	}
	if b, err := os.ReadFile(marker); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			if regexp.MustCompile(`/optimize-demo-[^/]+/repo\.git$`).MatchString(l) {
				t.Fatalf("a hook ran in the scratch repository %s", l)
			}
		}
	}
}

// The offer is the checkout's own git, with its hooks: a reference-transaction hook of the checkout that refuses
// eval-optimize/ refs makes the offer fail (exit 6, no branch, the diffs in the log). The case is red when the loop
// switches the checkout's hooks off (which would also switch off the fence's ref guard).
func TestF0629AC1_OfferRunsTheCheckoutsHooks(t *testing.T) {
	f := newFixture(t)
	f.variants("v1")
	hook := filepath.Join(f.Root, ".git", "hooks", "reference-transaction")
	write(t, hook, "#!/bin/sh\n[ \"$1\" = prepared ] || exit 0\nwhile read old new ref; do\n  case \"$ref\" in refs/heads/eval-optimize/*) echo refused-by-the-owners-hook >&2; exit 1 ;; esac\ndone\nexit 0\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	before := f.state()
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 6, out, errOut)
	f.unchanged(before)
	f.noBranch()
	contains(t, "stderr", errOut, "eval: optimize: the branch could not be offered: ")
	log := f.logText(f.WT)
	contains(t, "the log", log, "+VARIANT: v1")
	contains(t, "the log", log, "- exit: 6")
}

func TestF0629AC1_ErroredCandidateReverted(t *testing.T) {
	f := newFixture(t)
	f.variants("v1")
	f.fail("subject-v1-c2-catch-t2") // c2-catch's second call is iteration 1's
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 1, out, errOut)
	f.noBranch()
	log := f.logText(f.WT)
	contains(t, "the log", log, "### Iteration 1: reverted (errored trials: 1)")
	contains(t, "the log", log, "- result: no edit kept; no branch")
}

func TestF0629AC1_ExistingBranchName(t *testing.T) {
	f := newFixture(t)
	f.variants("v1")
	// a branch of every name this run could take in the next five minutes, so its own name exists
	var in strings.Builder
	now := time.Now()
	for s := -5; s <= 300; s++ {
		in.WriteString("create refs/heads/eval-optimize/demo-" + now.Add(time.Duration(s)*time.Second).Format("20060102-150405") + " " + f.Base + "\n")
	}
	cmd := exec.Command("git", "update-ref", "--stdin")
	cmd.Dir = f.Root
	cmd.Env = cleanEnv()
	cmd.Stdin = strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("update-ref: %v\n%s", err, out)
	}
	pre := map[string]bool{}
	for _, b := range f.branches() {
		pre[b] = true
	}
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 0, out, errOut)
	var offered []string
	for _, b := range f.branches() {
		if !pre[b] {
			offered = append(offered, b)
		}
	}
	if len(offered) != 1 || !strings.HasSuffix(offered[0], "-2") || !stampRe.MatchString(offered[0]) {
		t.Fatalf("offered %v, want one name ending -2", offered)
	}
	twin := strings.TrimSuffix(offered[0], "-2")
	if got := git(t, f.Root, "rev-parse", twin); got != f.Base {
		t.Fatalf("the existing branch %s moved to %s", twin, got)
	}
	contains(t, "stdout", out, "branch "+offered[0]+" offered")
}

func TestF0629AC1_DryRun(t *testing.T) {
	f := newFixture(t)
	f.variants("v1")
	before := f.state()
	code, out, errOut := f.run(f.WT, "optimize", "demo", "--dry-run", "--max-cost", "5000", "--trials", "3")
	wantExit(t, code, 0, out, errOut)
	for _, want := range []string{
		"eval: optimize demo: " + skillRel + ", 4 tuning and 5 holdout cases, 3 trials, cost margin 10%",
		"eval: optimize: up to 10 iterations: 162 subject calls (max_tokens 3000000 each), as many judge calls (max_tokens 3000000 each) and 10 proposer calls (max_tokens 3000000 each, and never more than the cap leaves); cost cap 5000 tokens",
		"eval: optimize: proposer " + proposerID + " (design/risky) on claude",
		"judge not calibrated (no calibration record)"} {
		contains(t, "stdout", out, want)
	}
	if n := len(f.callLines()); n != 0 {
		t.Fatalf("a dry run started %d CLI calls", n)
	}
	if exists(f.Work) {
		t.Fatal("a dry run made the work root")
	}
	if exists(f.WT + "/.cache/evals/demo") {
		t.Fatal("a dry run wrote under .cache/evals/demo")
	}
	f.unchanged(before)
	f.noBranch()
}

// The loop's own optimize folder is never swept by the RunCases sweeps of its own Measure calls, even when it is older
// than f0529's ten minutes: its .owner stays locked for the whole run (f0529 R16, O18).
func TestF0629AC1_BackDatedOptimizeFolder(t *testing.T) {
	f := newFixture(t)
	old := time.Now().Add(-11 * time.Minute).Format("200601021504")
	f.propose(1, "variant v1; touch -t "+old+" ../.. ../../.owner ../../repo.git")
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 0, out, errOut)
	if b := f.branches(); len(b) != 1 {
		t.Fatalf("branches %v, want the offered one", b)
	}
}

// An offer that fails for a reason other than an existing name (here a branch named eval-optimize, which blocks every
// eval-optimize/ name) ends with its own exit code, says why and that the kept edits' diffs are in the log, and moves
// no ref.
func TestF0629AC1_OfferFails(t *testing.T) {
	f := newFixture(t)
	git(t, f.Root, "branch", "eval-optimize", f.Base)
	f.variants("v1")
	before := f.state()
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 6, out, errOut)
	f.unchanged(before)
	f.noBranch()
	contains(t, "stderr", errOut, "eval: optimize: the branch could not be offered: ")
	contains(t, "stderr", errOut, "the kept edits' diffs are in the log")
	log := f.logText(f.WT)
	for _, want := range []string{"+VARIANT: v1", "- result: the offer failed: ", "- exit: 6"} {
		contains(t, "the log", log, want)
	}
	if got := git(t, f.Root, "rev-parse", "eval-optimize"); got != f.Base {
		t.Fatalf("the blocking branch moved to %s", got)
	}
	if left := workLeft(f); len(left) != 0 {
		t.Fatalf("the run left work folders: %v", left)
	}
}
