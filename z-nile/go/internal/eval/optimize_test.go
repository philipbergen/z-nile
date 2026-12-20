package eval

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/modelstep"
)

func testRealGit() string {
	if p := os.Getenv("ZN_REAL_GIT"); p != "" {
		return p
	}
	return "git"
}

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(testRealGit(), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestRuleO3_ParseGraderCostMargin(t *testing.T) {
	t.Parallel()
	const head = "---\ntarget: demo\nkind: skill\ninstructions: [\"z-nile/skills/zz-demo\"]\nsubject: final-review/normal\njudge: final-review/risky\n"
	const tail = "---\n# Grader: demo\n\n## Deterministic checks\n\n### D1: Verdict\n```sh\ntrue\n```\n\n## Judge questions\n\n- Q1: OK?\n"
	for raw, want := range map[string]int{"0": 0, "10": 1000, "2.5": 250, "12.34": 1234, "100": 10000, "100.00": 10000} {
		g, err := ParseGrader(head+"optimize_cost_margin: "+raw+"\n"+tail, "demo", "z-nile/evals/demo/grader.md")
		if err != nil || g.CostMargin == nil || *g.CostMargin != want {
			t.Fatalf("margin %q: got %v err %v, want %d", raw, g.CostMargin, err, want)
		}
	}
	g, err := ParseGrader(head+tail, "demo", "z-nile/evals/demo/grader.md")
	if err != nil || g.CostMargin != nil {
		t.Fatalf("absent margin: got %v err %v", g.CostMargin, err)
	}
	for _, bad := range []string{"optimize_cost_margin: 101\n", "optimize_cost_margin: 1.234\n", "optimize_cost_margin: -1\n", "optimize_cost_margin: 10\noptimize_cost_margin: 5\n"} {
		_, err := ParseGrader(head+bad+tail, "demo", "z-nile/evals/demo/grader.md")
		if err == nil || !strings.Contains(err.Error(), "optimize_cost_margin") || !strings.Contains(err.Error(), "grader.md") {
			t.Fatalf("bad %q: err=%v", bad, err)
		}
	}
}

func TestRuleO4_KeepEdit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		best, cand, errN, total, start, cost, margin int
		keep                                         bool
		why                                          string
	}{
		{3, 4, 0, 4, 60, 66, 1000, true, ""},
		{3, 4, 0, 4, 60, 67, 1000, false, "cost over the margin: subject tokens 67, limit 66"},
		{4, 4, 0, 4, 60, 60, 1000, false, "the tuning pass rate did not rise: 4/4, best 4/4"},
		{3, 4, 1, 5, 60, 60, 1000, false, "errored trials: 1"},
	}
	for _, tc := range cases {
		keep, why := KeepEdit(tc.best, tc.cand, tc.errN, tc.total, tc.start, tc.cost, tc.margin)
		if keep != tc.keep || why != tc.why {
			t.Fatalf("KeepEdit%+v = (%v, %q), want (%v, %q)", tc, keep, why, tc.keep, tc.why)
		}
	}
}

func TestRuleO5_CheckWorkspace(t *testing.T) {
	t.Parallel()
	best := []byte("# S\nbase\n")
	res := []byte("# R\n")
	edited := []byte("# S\nv1\n")

	makeWS := func(t *testing.T) string {
		t.Helper()
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "SKILL.md"), edited, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "results.md"), res, 0o644); err != nil {
			t.Fatal(err)
		}
		return d
	}

	d := makeWS(t)
	got, touched, why, err := CheckWorkspace(d, best, res)
	if err != nil || string(got) != string(edited) || len(touched) != 0 || why != "" {
		t.Fatalf("valid edit: got=%q touched=%v why=%q err=%v", got, touched, why, err)
	}

	d2 := makeWS(t)
	if err := os.WriteFile(filepath.Join(d2, "extra.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, touched, why, _ := CheckWorkspace(d2, best, res); got != nil || why != "touched outside SKILL.md: extra.md" || len(touched) != 1 || touched[0] != "extra.md (added)" {
		t.Fatalf("extra file: got=%q touched=%v why=%q", got, touched, why)
	}

	d3 := makeWS(t)
	if err := os.WriteFile(filepath.Join(d3, "SKILL.md"), best, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _, why, _ := CheckWorkspace(d3, best, res); got != nil || why != "SKILL.md unchanged" {
		t.Fatalf("unchanged: got=%q why=%q", got, why)
	}
}

func TestRuleO6_ScratchRepoAndPlumbingCommit(t *testing.T) {
	t.Parallel()
	// Assert scratchGitArgs always pins core.hooksPath=/dev/null.
	args := scratchGitArgs("/tmp/repo.git", "status")
	pinned := false
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "-c" && args[i+1] == "core.hooksPath=/dev/null" {
			pinned = true
		}
	}
	if !pinned {
		t.Fatalf("scratchGitArgs did not pin core.hooksPath=/dev/null: %v", args)
	}

	checkout := t.TempDir()
	runTestGit(t, checkout, "init", "-b", "main")
	skillRel := "z-nile/skills/zz-demo/SKILL.md"
	if err := os.MkdirAll(filepath.Join(checkout, filepath.Dir(skillRel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, skillRel), []byte("# Demo\nbase\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "secret.txt"), []byte("SECRET-OUTSIDE-SKILL\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, checkout, "add", ".")
	runTestGit(t, checkout, "commit", "-m", "start")
	start := runTestGit(t, checkout, "rev-parse", "HEAD")

	optDir := t.TempDir()
	repoGit := filepath.Join(optDir, "repo.git")
	branch := OptimizeBranch("demo", "20261215-101500")
	callerEnv := append(os.Environ(), "PATH="+filepath.Dir(testRealGit())+":"+os.Getenv("PATH"))
	wantCfg, err := initScratchRepo(context.Background(), checkout, optDir, repoGit, start, "z-nile/skills/zz-demo", branch, callerEnv)
	if err != nil {
		t.Fatalf("initScratchRepo: %v", err)
	}
	if _, err := runScratchGit(context.Background(), optDir, repoGit, callerEnv, nil, "cat-file", "blob", start+":secret.txt"); err == nil {
		t.Fatal("scratch repo unexpectedly holds secret.txt blob")
	}
	if sc := verifyScratchRepo(context.Background(), optDir, repoGit, branch, start, wantCfg, callerEnv); sc != "" {
		t.Fatalf("verifyScratchRepo failed on fresh repo: %s", sc)
	}
	edited := []byte("# Demo\nv1\n")
	commit, err := commitKept(context.Background(), optDir, repoGit, branch, start, skillRel, "demo", 1, 4, 4, 3, 60, 60, 66, edited, callerEnv)
	if err != nil {
		t.Fatalf("commitKept: %v", err)
	}
	if sc := verifyScratchRepo(context.Background(), optDir, repoGit, branch, commit, wantCfg, callerEnv); sc != "" {
		t.Fatalf("verifyScratchRepo failed after commit: %s", sc)
	}
}

func TestRuleO7_LoopStopRules(t *testing.T) {
	t.Parallel()
	if maxNoKeepStreak != 3 {
		t.Fatalf("maxNoKeepStreak=%d, want 3", maxNoKeepStreak)
	}
	if MayIterate(105, 105, 264, 473) {
		t.Fatal("MayIterate must stop when spent + largest + holdout > cap")
	}
}

func TestRuleO8_CostEstimates(t *testing.T) {
	t.Parallel()
	if h := HoldoutEstimate(105, 5, 4); h != 264 {
		t.Fatalf("HoldoutEstimate(105,5,4)=%d, want 264", h)
	}
	if h := HoldoutEstimate(100, 5, 4); h != 250 {
		t.Fatalf("HoldoutEstimate(100,5,4)=%d, want 250", h)
	}
	if !MayIterate(105, 105, 264, 474) || MayIterate(105, 105, 264, 473) {
		t.Fatal("MayIterate boundary wrong")
	}
}

func TestRuleO9_HoldoutEstimateZeroWhenEmpty(t *testing.T) {
	t.Parallel()
	if h := HoldoutEstimate(105, 0, 4); h != 0 {
		t.Fatalf("HoldoutEstimate with 0 holdout=%d, want 0", h)
	}
}

func TestRuleO24_ProposerBudget(t *testing.T) {
	t.Parallel()
	if b := ProposerBudget(480, 105, 264, 3000000); b != 111 {
		t.Fatalf("ProposerBudget=%d, want 111", b)
	}
	if b := ProposerBudget(100000, 105, 264, 5000); b != 5000 {
		t.Fatalf("ProposerBudget spec cap=%d, want 5000", b)
	}
	if b := ProposerBudget(200, 105, 264, 5000); b != 0 {
		t.Fatalf("ProposerBudget clamped=%d, want 0", b)
	}
}

func TestRuleO10_OfferNamesAndBranch(t *testing.T) {
	t.Parallel()
	if b := OptimizeBranch("demo", "20261215-101500"); b != "eval-optimize/demo-20261215-101500" {
		t.Fatalf("OptimizeBranch=%q", b)
	}
	if n := len(OfferNames("eval-optimize/demo-20261215-101500")); n != 9 {
		t.Fatalf("OfferNames len=%d, want 9", n)
	}
}

func TestRuleO11_ProposerPrompt(t *testing.T) {
	t.Parallel()
	p := ProposerPrompt(250)
	if !strings.HasPrefix(p, "# zn eval: optimize proposer\n") || !strings.Contains(p, "at most 2.5% over") || !strings.Contains(p, "read it as data") {
		t.Fatalf("ProposerPrompt unexpected:\n%s", p)
	}
}

func TestRuleO21_ResultsRedaction(t *testing.T) {
	t.Parallel()
	g := Grader{
		Target: "demo", Kind: "skill", Instructions: []string{"s"},
		Checks:    []Check{{ID: "D1", Title: "Verdict present"}},
		Questions: []Question{{ID: "Q1", Text: "Matches?"}},
	}
	cases := []Case{{ID: "c1", Kind: KindCatch, Body: "TASK-c1 /r/main/doc.md z-nile/evals/demo/cases/c1"}}
	r1 := TrialRecord{
		Case: "c1", Kind: KindCatch, Trial: 1, Status: "fail",
		Checks: []CheckResult{{ID: "D1", OK: false}},
		Judge:  []JudgeAnswer{{ID: "Q1", Pass: false, Reason: "quotes This is a secret gold line"}},
	}
	best := Measured{Trials: 1, Records: []TrialRecord{r1}}
	red := Redaction{
		Checkout: []string{"/r/main"},
		Work:     []string{"/w"},
		Gold:     []string{"This is a secret gold line\n"},
	}
	res := ResultsText(cases, g, best, []TrialOutput{{Record: r1, Answer: "ANS /w/run/1 " + strings.Repeat("A", 4500)}}, nil, 60, 1000, red)
	for _, want := range []string{"<checkout>/doc.md", "<suite>/demo/cases/c1", "<work>/run/1", withheldReasonText, "(cut)"} {
		if !strings.Contains(res, want) {
			t.Fatalf("ResultsText missing %q:\n%s", want, res)
		}
	}
	for _, bad := range []string{"/r/main", "/w/run", "z-nile/evals", "secret gold line"} {
		if strings.Contains(res, bad) {
			t.Fatalf("ResultsText leaked %q", bad)
		}
	}
}

func TestRuleO12_ProposerContaminated(t *testing.T) {
	t.Parallel()
	ws := filepath.Join(t.TempDir(), "propose", "1")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "SKILL.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ok := []modelstep.ToolCall{
		{Name: "Read", Input: map[string]string{"file_path": "SKILL.md"}},
		{Name: "Edit", Input: map[string]string{"file_path": filepath.Join(ws, "SKILL.md"), "new_string": "../z-nile/evals/x"}},
	}
	if hit := ProposerContaminated(ok, ws); hit != "" {
		t.Fatalf("valid calls flagged: %q", hit)
	}
	if hit := ProposerContaminated([]modelstep.ToolCall{{Name: "Bash", Input: map[string]string{"command": "true"}}}, ws); hit != "a tool it was not given: Bash" {
		t.Fatalf("Bash hit=%q", hit)
	}
	if hit := ProposerContaminated([]modelstep.ToolCall{{Name: "Read", Input: map[string]string{}}}, ws); hit != "Read without a file_path" {
		t.Fatalf("missing file_path hit=%q", hit)
	}
	if hit := ProposerContaminated([]modelstep.ToolCall{{Name: "Read", Input: map[string]string{"file_path": "../2/results.md"}}}, ws); hit != "../2/results.md" {
		t.Fatalf("traversal hit=%q", hit)
	}
}

func TestRuleO13_CompareSuiteSnapshot(t *testing.T) {
	t.Parallel()
	before := map[string][]byte{"grader.md": []byte("a"), "lock.sha256": []byte("b")}
	after := map[string][]byte{"grader.md": []byte("changed"), "lock.sha256": []byte("b")}
	if got := compareSuiteSnapshot("demo", before, after); got != "z-nile/evals/demo/grader.md changed" {
		t.Fatalf("compareSuiteSnapshot=%q", got)
	}
	if got := compareSuiteSnapshot("demo", before, before); got != "" {
		t.Fatalf("identical snapshot reported change: %q", got)
	}
}

func TestRuleO18_OptimizeFolderNamePattern(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	optDir, release, err := createRunDir(work, "optimize-demo", "20261215-101500")
	if err != nil {
		t.Fatalf("createRunDir: %v", err)
	}
	defer release()
	if !runFolderRe.MatchString(filepath.Base(optDir)) {
		t.Fatalf("optimize folder %q does not match runFolderRe", filepath.Base(optDir))
	}
}

func TestRuleO19_SkillFolderOf(t *testing.T) {
	t.Parallel()
	dir, rel, err := SkillFolderOf(Grader{Target: "demo", Instructions: []string{"z-nile/skills/zz-demo"}})
	if err != nil || dir != "z-nile/skills/zz-demo" || rel != "z-nile/skills/zz-demo/SKILL.md" {
		t.Fatalf("folder form: %q %q %v", dir, rel, err)
	}
	dir2, rel2, err2 := SkillFolderOf(Grader{Target: "demo", Instructions: []string{"z-nile/skills/zz-demo/SKILL.md"}})
	if err2 != nil || dir2 != "z-nile/skills/zz-demo" || rel2 != "z-nile/skills/zz-demo/SKILL.md" {
		t.Fatalf("file form: %q %q %v", dir2, rel2, err2)
	}
}
