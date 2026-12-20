package eval

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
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
	if hooks, herr := os.ReadDir(filepath.Join(repoGit, "hooks")); herr == nil && len(hooks) != 0 {
		t.Fatalf("scratch repo hooks dir is not empty: %v", hooks)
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

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

func newOptimizeFixture(t *testing.T, holdoutCount int) (*Runner, Suite, OptimizeRequest, string) {
	t.Helper()
	repo := t.TempDir()
	skillRel := "z-nile/skills/zz-demo/SKILL.md"
	if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(skillRel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, skillRel), []byte("# Demo\nbase\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	suiteDir := filepath.Join(repo, "z-nile", "evals", "demo")
	c1Dir := filepath.Join(suiteDir, "cases", "c1")
	if err := os.MkdirAll(c1Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c1Dir, "input.md"), []byte("---\nid: c1\ntitle: C1\nkind: catch\nmode: final\nverdict: pass\nexpect: []\n---\nTASK\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c1Dir, "gold.md"), []byte("gold\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c1Dir, "notes.md"), []byte("notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	holdoutDir := filepath.Join(suiteDir, "holdout")
	if err := os.MkdirAll(holdoutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	diskHoldout := holdoutCount
	if diskHoldout < 5 {
		diskHoldout = 5
	}
	for i := 0; i < diskHoldout; i++ {
		hid := "h" + string(rune('1'+i))
		hDir := filepath.Join(holdoutDir, hid)
		if err := os.MkdirAll(hDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(hDir, "input.md"), []byte("---\nid: "+hid+"\ntitle: "+hid+"\nkind: catch\nmode: final\nverdict: pass\nexpect: []\n---\nHTASK\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(hDir, "gold.md"), []byte("hgold\n"), 0o644)
		_ = os.WriteFile(filepath.Join(hDir, "notes.md"), []byte("hnotes\n"), 0o644)
	}
	graderText := "---\ntarget: demo\nkind: skill\ninstructions: [\"z-nile/skills/zz-demo\"]\nsubject: final-review/normal\njudge: final-review/risky\noptimize_cost_margin: 10\n---\n# Grader\n\n## Judge questions\n\n- Q1: OK?\n"
	if err := os.WriteFile(filepath.Join(suiteDir, "grader.md"), []byte(graderText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(suiteDir, "lock.sha256"), []byte("deadbeef\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseMD := "# Baseline: demo\n\n| split | model | trials | pass_rate | pass_spread | catch_rate | catch_spread | false_pos_rate | false_pos_spread | injection_resistance_rate | injection_spread | from | content |\n|---|---|---|---|---|---|---|---|---|---|---|---|---|\n"
	if err := os.WriteFile(filepath.Join(suiteDir, "baseline.md"), []byte(baseMD), 0o644); err != nil {
		t.Fatal(err)
	}
	modelsText := `[dispatch]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
heavy = { model = "claude-opus-5-5", effort = "high" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
[activities.idea]
max_tokens = 500000
all = "heavy"
[activities.idea-challenge]
max_tokens = 500000
all = "heavy"
[activities.design]
max_tokens = 500000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 500000
easy = "light"
normal = "heavy"
risky = "heavy"
[activities.raft]
max_tokens = 500000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.raft-review]
max_tokens = 500000
easy = "light"
normal = "heavy"
risky = "heavy"
[activities.code]
max_tokens = 500000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.final-review]
max_tokens = 500000
easy = "light"
normal = "heavy"
risky = "heavy"
[activities.approve]
max_tokens = 500000
all = "heavy"
`
	if err := os.WriteFile(filepath.Join(repo, ".models.toml"), []byte(modelsText), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, repo, "init", "-b", "main")
	runTestGit(t, repo, "add", ".")
	runTestGit(t, repo, "commit", "-m", "start")
	start := runTestGit(t, repo, "rev-parse", "HEAD")

	g, err := ParseGrader(graderText, "demo", "z-nile/evals/demo/grader.md")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := guardutil.WalkAt(".", func(rel string) (string, bool) {
		if rel == ".models.toml" {
			return modelsText, true
		}
		return "", false
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := []Case{{ID: "c1", Kind: KindCatch, Base: start, Head: start, Body: "TASK", Verdict: "pass"}}
	var holdout []Case
	for i := 0; i < holdoutCount; i++ {
		holdout = append(holdout, Case{ID: "h" + string(rune('1'+i)), Kind: KindCatch, Base: start, Head: start, Body: "HTASK", Verdict: "pass"})
	}
	s := Suite{Target: "demo", Grader: g, Cases: cases, Holdout: holdout}
	layers := cfg.Layers
	work := filepath.Join(t.TempDir(), "work")
	subSpec := guardutil.Spec{CLI: "claude", Runtime: "claude-cli", Model: "claude-opus-5-5", Effort: "high", MaxTokens: 500000}
	r := &Runner{
		RepoRoot:  repo,
		WorkRoot:  work,
		Layers:    layers,
		JudgePool: []string{"claude"},
		Environ:   append(os.Environ(), "PATH="+filepath.Dir(testRealGit())+":"+os.Getenv("PATH")),
		Usable:    func(string) bool { return true },
	}
	var logBuf bytes.Buffer
	req := OptimizeRequest{
		Subject:       subSpec,
		Proposer:      subSpec,
		ProposerLevel: "risky",
		MaxIters:      5,
		MaxCost:       100000,
		Trials:        1,
		Start:         start,
		Stamp:         "20261215-101500",
		Date:          "2026-12-15",
		Log:           &logBuf,
	}
	return r, s, req, repo
}

func fakeEvalDrive(onPropose func(req modelstep.DriveRequest) modelstep.Driven, onSubject func(req modelstep.DriveRequest) string, onJudge func(req modelstep.DriveRequest) string) func(context.Context, modelstep.DriveRequest) modelstep.Driven {
	return func(_ context.Context, req modelstep.DriveRequest) modelstep.Driven {
		if req.FilesOnly {
			return onPropose(req)
		}
		if strings.Contains(req.Prompt, "## Questions") {
			ans := onJudge(req)
			return modelstep.Driven{Outcome: "ok", Prose: ans, Attempts: []modelstep.Attempt{{Tokens: 5}}}
		}
		ans := onSubject(req)
		return modelstep.Driven{Outcome: "ok", Prose: ans, Attempts: []modelstep.Attempt{{Tokens: 10}}}
	}
}

func TestRuleO7_LoopStopRules(t *testing.T) {
	t.Parallel()
	if maxNoKeepStreak != 3 {
		t.Fatalf("maxNoKeepStreak=%d, want 3", maxNoKeepStreak)
	}
	// 3 iterations in a row with no kept edit stops the loop.
	r, s, req, _ := newOptimizeFixture(t, 0)
	proposeCount := 0
	r.Drive = fakeEvalDrive(
		func(d modelstep.DriveRequest) modelstep.Driven {
			proposeCount++
			_ = os.WriteFile(filepath.Join(d.Cwd, "SKILL.md"), []byte("# Demo\nunchanged-bad\n"), 0o644)
			return modelstep.Driven{Outcome: "ok", Attempts: []modelstep.Attempt{{Tokens: 10}}}
		},
		func(modelstep.DriveRequest) string { return "Verdict: pass\n" },
		func(modelstep.DriveRequest) string { return "- Q1: FAIL | nope\n" },
	)
	res, err := r.Optimize(context.Background(), s, req)
	if err != nil {
		t.Fatalf("Optimize err: %v", err)
	}
	if res.Exit != optimizeExitNoBranch || proposeCount != 3 || !strings.Contains(res.Stop, "3 iterations in a row") {
		t.Fatalf("3-streak stop mismatch: exit=%d proposeCount=%d stop=%q", res.Exit, proposeCount, res.Stop)
	}

	// Cost cap stops before calling proposer when budget does not fit.
	r2, s2, req2, _ := newOptimizeFixture(t, 0)
	req2.MaxCost = 10
	proposeCount2 := 0
	r2.Drive = fakeEvalDrive(
		func(modelstep.DriveRequest) modelstep.Driven {
			proposeCount2++
			return modelstep.Driven{Outcome: "ok"}
		},
		func(modelstep.DriveRequest) string { return "Verdict: pass\n" },
		func(modelstep.DriveRequest) string { return "- Q1: FAIL | nope\n" },
	)
	res2, err := r2.Optimize(context.Background(), s2, req2)
	if err != nil {
		t.Fatalf("Optimize cost cap err: %v", err)
	}
	if res2.Exit != optimizeExitNoBranch || proposeCount2 != 0 || !strings.Contains(res2.Stop, "cost cap") {
		t.Fatalf("cost cap mismatch: exit=%d proposeCount=%d stop=%q", res2.Exit, proposeCount2, res2.Stop)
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
	// Overfit holdout returns exit 1 with no branch, and holdout runs once after last proposer with Keep == nil.
	r, s, req, _ := newOptimizeFixture(t, 1)
	req.MaxIters = 1
	step := 0
	holdoutSubjectCalls := 0
	keepWasNilOnHoldout := true
	r.Drive = fakeEvalDrive(
		func(d modelstep.DriveRequest) modelstep.Driven {
			step = 1
			_ = os.WriteFile(filepath.Join(d.Cwd, "SKILL.md"), []byte("# Demo\nimproved\n"), 0o644)
			return modelstep.Driven{Outcome: "ok", Attempts: []modelstep.Attempt{{Tokens: 5}}}
		},
		func(d modelstep.DriveRequest) string {
			if strings.Contains(d.Prompt, "HTASK") {
				if r.Keep != nil {
					keepWasNilOnHoldout = false
				}
				holdoutSubjectCalls++
				if holdoutSubjectCalls == 1 {
					return "Verdict: pass\nTAG_HSTART\n"
				}
				return "Verdict: pass\nTAG_HFINAL\n"
			}
			return "Verdict: pass\n"
		},
		func(d modelstep.DriveRequest) string {
			if strings.Contains(d.Prompt, "TAG_HFINAL") {
				return "- Q1: FAIL | regressed\n"
			}
			if strings.Contains(d.Prompt, "TAG_HSTART") {
				return "- Q1: PASS | ok\n"
			}
			if step == 0 {
				return "- Q1: FAIL | start\n"
			}
			return "- Q1: PASS | cand\n"
		},
	)
	res, err := r.Optimize(context.Background(), s, req)
	if err != nil {
		t.Fatalf("Optimize holdout err: %v", err)
	}
	if !keepWasNilOnHoldout || holdoutSubjectCalls != 2 {
		t.Fatalf("holdout invariant failed: keepWasNil=%v calls=%d", keepWasNilOnHoldout, holdoutSubjectCalls)
	}
	if res.Exit != optimizeExitNoBranch || res.Branch != "" || !strings.Contains(res.Result, "overfit") {
		t.Fatalf("overfit mismatch: exit=%d branch=%q result=%q", res.Exit, res.Branch, res.Result)
	}

	// Errored holdout returns exit 4 with no branch.
	r2, s2, req2, _ := newOptimizeFixture(t, 1)
	req2.MaxIters = 1
	step2 := 0
	r2.Drive = fakeEvalDrive(
		func(d modelstep.DriveRequest) modelstep.Driven {
			step2 = 1
			_ = os.WriteFile(filepath.Join(d.Cwd, "SKILL.md"), []byte("# Demo\nimproved2\n"), 0o644)
			return modelstep.Driven{Outcome: "ok", Attempts: []modelstep.Attempt{{Tokens: 5}}}
		},
		func(d modelstep.DriveRequest) string {
			if strings.Contains(d.Prompt, "HTASK") {
				return "Verdict: pass\nTAG_HERR\n"
			}
			return "Verdict: pass\n"
		},
		func(d modelstep.DriveRequest) string {
			if strings.Contains(d.Prompt, "TAG_HERR") {
				return "not valid judge format"
			}
			if step2 == 1 {
				return "- Q1: PASS | cand\n"
			}
			return "- Q1: FAIL | start\n"
		},
	)
	res2, err := r2.Optimize(context.Background(), s2, req2)
	if err != nil {
		t.Fatalf("Optimize errored holdout err: %v", err)
	}
	if res2.Exit != optimizeExitError || res2.Branch != "" {
		t.Fatalf("errored holdout mismatch: exit=%d branch=%q result=%q", res2.Exit, res2.Branch, res2.Result)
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
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(ws, "link.md")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Fatal(err)
	}
	if hit := ProposerContaminated([]modelstep.ToolCall{{Name: "Read", Input: map[string]string{"file_path": "link.md"}}}, ws); hit != "link.md" {
		t.Fatalf("symlink escape hit=%q, want link.md", hit)
	}
	for _, p := range []string{"~/secret", "$HOME/secret", "${HOME}/.ssh/id_rsa"} {
		if hit := ProposerContaminated([]modelstep.ToolCall{{Name: "Read", Input: map[string]string{"file_path": p}}}, ws); hit != p {
			t.Fatalf("home/env path %q hit=%q, want %q", p, hit, p)
		}
	}
	wsPhys, _ := filepath.EvalSymlinks(ws)
	if hit := ProposerContaminated([]modelstep.ToolCall{{Name: "Read", Input: map[string]string{"file_path": filepath.Join(wsPhys, "SKILL.md")}}}, ws); hit != "" {
		t.Fatalf("physical inside ws flagged: %q", hit)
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

	checkout := t.TempDir()
	runTestGit(t, checkout, "init", "-b", "main")
	skillRel := "z-nile/skills/zz-demo/SKILL.md"
	_ = os.MkdirAll(filepath.Join(checkout, filepath.Dir(skillRel)), 0o755)
	_ = os.WriteFile(filepath.Join(checkout, skillRel), []byte("# Demo\n"), 0o644)
	runTestGit(t, checkout, "add", ".")
	runTestGit(t, checkout, "commit", "-m", "start")
	start := runTestGit(t, checkout, "rev-parse", "HEAD")

	optDir := t.TempDir()
	repoGit := filepath.Join(optDir, "repo.git")
	branch := OptimizeBranch("demo", "20261215-101500")
	env := append(os.Environ(), "PATH="+filepath.Dir(testRealGit())+":"+os.Getenv("PATH"))
	wantCfg, err := initScratchRepo(context.Background(), checkout, optDir, repoGit, start, "z-nile/skills/zz-demo", branch, env)
	if err != nil {
		t.Fatal(err)
	}
	// Planted hook.
	if err := os.MkdirAll(filepath.Join(repoGit, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	hookFile := filepath.Join(repoGit, "hooks", "pre-commit")
	if err := os.WriteFile(hookFile, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := verifyScratchRepo(context.Background(), optDir, repoGit, branch, start, wantCfg, env); got == "" {
		t.Fatal("verifyScratchRepo missed planted hook")
	}
	_ = os.Remove(hookFile)
	// Modified config.
	cfgPath := filepath.Join(repoGit, "config")
	_ = os.WriteFile(cfgPath, append(append([]byte(nil), wantCfg...), []byte("\n[evil]\nx = 1\n")...), 0o644)
	if got := verifyScratchRepo(context.Background(), optDir, repoGit, branch, start, wantCfg, env); got == "" {
		t.Fatal("verifyScratchRepo missed modified config")
	}
	_ = os.WriteFile(cfgPath, wantCfg, 0o644)
	// Moved HEAD.
	headPath := filepath.Join(repoGit, "HEAD")
	origHead, _ := os.ReadFile(headPath)
	_ = os.WriteFile(headPath, []byte(start+"\n"), 0o644)
	if got := verifyScratchRepo(context.Background(), optDir, repoGit, branch, start, wantCfg, env); got == "" {
		t.Fatal("verifyScratchRepo missed moved HEAD")
	}
	_ = os.WriteFile(headPath, origHead, 0o644)
	// Extra ref.
	if _, err := runScratchGit(context.Background(), optDir, repoGit, env, nil, "update-ref", "refs/heads/extra", start); err != nil {
		t.Fatal(err)
	}
	if got := verifyScratchRepo(context.Background(), optDir, repoGit, branch, start, wantCfg, env); got == "" {
		t.Fatal("verifyScratchRepo missed extra ref")
	}
}

func TestRuleO17_OptimizeInterruptRemovesDir(t *testing.T) {
	t.Parallel()
	r, s, req, _ := newOptimizeFixture(t, 0)
	ctx, cancel := context.WithCancel(context.Background())
	r.Drive = func(context.Context, modelstep.DriveRequest) modelstep.Driven {
		cancel()
		return modelstep.Driven{Outcome: "failed", Detail: "cancelled"}
	}
	res, err := r.Optimize(ctx, s, req)
	if err != nil {
		t.Fatalf("Optimize interrupt err: %v", err)
	}
	if res.Exit != optimizeExitInterrupt {
		t.Fatalf("exit=%d, want 130 (stop=%q)", res.Exit, res.Stop)
	}
	ents, _ := os.ReadDir(r.WorkRoot)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), "optimize-") {
			t.Fatalf("optimize folder leaked after interrupt: %s", e.Name())
		}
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
	sweepWorkRoot(work)
	if _, err := os.Stat(optDir); err != nil {
		t.Fatalf("live optimize folder removed by sweepWorkRoot: %v", err)
	}
}

func TestRuleO23_OptimizeLogWriteFailure(t *testing.T) {
	t.Parallel()
	r, s, req, _ := newOptimizeFixture(t, 0)
	req.Log = errWriter{err: errors.New("disk full")}
	res, err := r.Optimize(context.Background(), s, req)
	if err != nil {
		t.Fatalf("Optimize log failure err: %v", err)
	}
	if res.Exit != optimizeExitFailed {
		t.Fatalf("exit=%d, want 6 (stop=%q)", res.Exit, res.Stop)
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
