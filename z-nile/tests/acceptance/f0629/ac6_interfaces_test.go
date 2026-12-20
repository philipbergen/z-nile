package f0629_acceptance_test

// AC6: the stable interfaces compile with the documented signatures and fields; ParseGrader reads optimize_cost_margin
// into basis points and refuses a malformed or repeated one; KeepEdit, PassedTrials, HoldoutEstimate, MayIterate,
// ProposerBudget, OptimizeBranch, OfferNames, SkillDiff, CheckWorkspace, ProposerPrompt, ResultsText (with its
// redaction), ProposerContaminated and the log blocks follow the design; modelstep's B3 (the files-only tool limit) and
// B4 (ToolCalls) follow it too. A probe test file is compiled into z-nile/go/internal/eval through a go -overlay map in a temporary folder and
// run in a folder of the fixture; the repository is never written.

import (
	"testing"
)

const interfacesProbe = `package eval_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/eval"
	"znile/internal/modelstep"
)

var (
	_ func(string, string) string                                                                          = eval.OptimizeBranch
	_ func(eval.Measured) (int, int)                                                                       = eval.PassedTrials
	_ func(int, int, int, int, int, int, int) (bool, string)                                               = eval.KeepEdit
	_ func(int, int, int) int                                                                              = eval.HoldoutEstimate
	_ func(int, int, int, int) bool                                                                        = eval.MayIterate
	_ func(string, []byte, []byte) ([]byte, []string, string, error)                                       = eval.CheckWorkspace
	_ func(int) string                                                                                     = eval.ProposerPrompt
	_ func([]eval.Case, eval.Grader, eval.Measured, []eval.TrialOutput, []eval.Iteration, int, int, eval.Redaction) string = eval.ResultsText
	_ func([]modelstep.ToolCall, string) string                                                                            = eval.ProposerContaminated
	_ func(int, int, int, int) int                                                                                         = eval.ProposerBudget
	_ func(string) []string                                                                                                = eval.OfferNames
	_ func(string, []byte, []byte) string                                                                                  = eval.SkillDiff
	_ func(string) []modelstep.ToolCall                                                                                    = modelstep.ToolCalls
	_ func(string, string, eval.OptimizeRequest, string, string, int, int, int) string                    = eval.OptimizeLogHeader
	_ func(eval.Iteration, int, int, int) string                                                           = eval.IterationBlock
	_ func(eval.Measured, eval.Measured, int, int) string                                                  = eval.HoldoutBlock
	_ func(eval.OptimizeResult, int) string                                                                = eval.OutcomeBlock
	_ func(*eval.Runner, context.Context, eval.Suite, eval.OptimizeRequest) (eval.OptimizeResult, error)   = (*eval.Runner).Optimize
)

// the documented fields, by name
var (
	_ = eval.Grader{CostMargin: nil}
	_ = eval.Redaction{Checkout: []string{}, Work: []string{}, Gold: []string{}}
	_ = modelstep.ToolCall{Name: "Read", Input: map[string]string{}}
	_ = modelstep.DriveRequest{FilesOnly: true}
	_ = modelstep.Request{FilesOnly: true}
	_ = modelstep.Adapter{FilesOnly: true}
	_ = eval.OptimizeRequest{Subject: guardutil.Spec{}, Proposer: guardutil.Spec{}, ProposerLevel: "risky", MaxIters: 10, MaxCost: 1,
		Trials: 3, Start: "", Stamp: "", Date: "", Log: io.Discard, Stdout: io.Discard}
	_ = eval.Iteration{N: 1, Outcome: "kept", Why: "", Touched: []string{}, ProposerTokens: 0, ProposerWall: 0, Passed: 0, Total: 0,
		SubjectTokens: 0, Tokens: 0, Diff: "", Commit: "", Spent: 0}
	_ = eval.OptimizeResult{Start: eval.Measured{}, Iterations: []eval.Iteration{}, Kept: []string{}, HoldoutStart: nil, HoldoutFinal: nil,
		Stop: "", Result: "", Branch: "", Spent: 0, Exit: 0}
)

const graderHead = "---\ntarget: demo\nkind: skill\ninstructions: [\"z-nile/skills/zz-demo\"]\nsubject: final-review/normal\njudge: final-review/risky\n"
const graderTail = "---\n# Grader: demo\n\n## Judge questions\n\n- Q1: Does the review's verdict match the expected verdict in gold.md?\n"

func TestF0629ProbePure(t *testing.T) {
	// B1: the margin in basis points
	for v, want := range map[string]int{"10": 1000, "2.5": 250, "0": 0, "100": 10000, "100.0": 10000, "12.34": 1234, "0.05": 5} {
		g, err := eval.ParseGrader(graderHead+"optimize_cost_margin: "+v+"\n"+graderTail, "demo", "z-nile/evals/demo/grader.md")
		if err != nil || g.CostMargin == nil || *g.CostMargin != want {
			t.Fatalf("margin %q: %v %v, want %d", v, g.CostMargin, err, want)
		}
	}
	if g, err := eval.ParseGrader(graderHead+graderTail, "demo", "z-nile/evals/demo/grader.md"); err != nil || g.CostMargin != nil {
		t.Fatalf("no margin: %v %v", g.CostMargin, err)
	}
	for _, bad := range []string{"optimize_cost_margin: 100.5\n", "optimize_cost_margin: 12.345\n", "optimize_cost_margin: -1\n",
		"optimize_cost_margin: abc\n", "optimize_cost_margin: 1e2\n", "optimize_cost_margin: 101\n", "optimize_cost_margin:\n",
		"optimize_cost_margin: 10\noptimize_cost_margin: 10\n"} {
		_, err := eval.ParseGrader(graderHead+bad+graderTail, "demo", "z-nile/evals/demo/grader.md")
		if err == nil || !strings.Contains(err.Error(), "optimize_cost_margin") || !strings.Contains(err.Error(), "grader.md") {
			t.Fatalf("%q: %v", bad, err)
		}
	}

	if b := eval.OptimizeBranch("demo", "20261215-101500"); b != "eval-optimize/demo-20261215-101500" {
		t.Fatalf("OptimizeBranch %q", b)
	}
	m := eval.Measured{Records: []eval.TrialRecord{{Status: "pass"}, {Status: "fail"}, {Status: "error"}, {Status: "pass"}}}
	if p, e := eval.PassedTrials(m); p != 2 || e != 1 {
		t.Fatalf("PassedTrials %d %d", p, e)
	}

	// O4: errored first, then the rise, then the cost; the limit is inclusive
	for _, c := range []struct {
		best, cand, errored, total, start, cost, margin int
		keep                                            bool
		why                                             string
	}{
		{3, 4, 0, 4, 60, 66, 1000, true, ""},
		{3, 4, 0, 4, 60, 67, 1000, false, "cost over the margin: subject tokens 67, limit 66"},
		{4, 4, 0, 4, 60, 60, 1000, false, "the tuning pass rate did not rise: 4/4, best 4/4"},
		{3, 2, 0, 4, 60, 10, 1000, false, "the tuning pass rate did not rise: 2/4, best 3/4"},
		{3, 4, 1, 5, 60, 99, 1000, false, "errored trials: 1"},
		{3, 4, 0, 4, 60, 60, 0, true, ""},
		{3, 4, 0, 4, 60, 61, 0, false, "cost over the margin: subject tokens 61, limit 60"},
		{3, 4, 0, 4, 3, 3, 250, true, ""},
	} {
		keep, why := eval.KeepEdit(c.best, c.cand, c.errored, c.total, c.start, c.cost, c.margin)
		if keep != c.keep || why != c.why {
			t.Fatalf("KeepEdit%v: %v %q", c, keep, why)
		}
	}

	// O8
	if h := eval.HoldoutEstimate(105, 5, 4); h != 264 {
		t.Fatalf("HoldoutEstimate(105, 5, 4) = %d, want 264", h)
	}
	if h := eval.HoldoutEstimate(100, 5, 4); h != 250 {
		t.Fatalf("HoldoutEstimate(100, 5, 4) = %d, want 250", h)
	}
	if h := eval.HoldoutEstimate(1, 1, 3); h != 2 {
		t.Fatalf("HoldoutEstimate(1, 1, 3) = %d, want 2", h)
	}
	if !eval.MayIterate(105, 105, 264, 474) || eval.MayIterate(105, 105, 264, 473) {
		t.Fatal("MayIterate is not spent + largest + holdout <= cap")
	}
	// O24: the proposer's max_tokens is what the cap leaves after the holdout's reserve, never above its own
	if b := eval.ProposerBudget(500, 105, 264, 3000000); b != 131 {
		t.Fatalf("ProposerBudget(500, 105, 264, 3000000) = %d, want 131", b)
	}
	if b := eval.ProposerBudget(480, 105, 264, 3000000); b != 111 {
		t.Fatalf("ProposerBudget(480, 105, 264, 3000000) = %d, want 111", b)
	}
	if b := eval.ProposerBudget(100000, 105, 264, 3000000); b != 99631 {
		t.Fatalf("ProposerBudget(100000, 105, 264, 3000000) = %d, want 99631", b)
	}
	if b := eval.ProposerBudget(100000, 105, 264, 5000); b != 5000 {
		t.Fatalf("ProposerBudget(100000, 105, 264, 5000) = %d, want 5000", b)
	}
	// O23: the names the offer tries, at most nine
	names := eval.OfferNames("eval-optimize/demo-20261215-101500")
	if len(names) != 9 || names[0] != "eval-optimize/demo-20261215-101500" || names[1] != "eval-optimize/demo-20261215-101500-2" || names[8] != "eval-optimize/demo-20261215-101500-9" {
		t.Fatalf("OfferNames: %v", names)
	}
	// the log's diff, computed from the two texts
	d := eval.SkillDiff("z-nile/skills/zz-demo/SKILL.md", []byte("# Demo\n\nVARIANT: base\n"), []byte("# Demo\n\nVARIANT: v1\n"))
	for _, want := range []string{"--- a/z-nile/skills/zz-demo/SKILL.md\n", "+++ b/z-nile/skills/zz-demo/SKILL.md\n", "@@ ", "\n-VARIANT: base\n", "\n+VARIANT: v1\n", "\n # Demo\n"} {
		if !strings.Contains(d, want) {
			t.Fatalf("SkillDiff lacks %q:\n%s", want, d)
		}
	}
	if d := eval.SkillDiff("x", []byte("same\n"), []byte("same\n")); d != "" {
		t.Fatalf("SkillDiff of equal texts: %q", d)
	}

	// B3: claude-cli confines a files-only call to reading and editing files; no other runtime claims it can
	a, err := modelstep.Get("claude-cli")
	if err != nil || !a.FilesOnly {
		t.Fatalf("claude-cli: FilesOnly %v, %v", a.FilesOnly, err)
	}
	// both argvs whole, as the design lists them
	argv := strings.Join(a.Argv(modelstep.Request{Prompt: "p", Model: "m", Effort: "high", Session: "s", FilesOnly: true}), "\n")
	want := strings.Join([]string{"claude", "-p", "p", "--output-format", "stream-json", "--verbose", "--model", "m",
		"--restricted", "--tools", "Read,Edit,Write", "--strict-mcp-config", "--no-session-persistence",
		"--permission-mode", "acceptEdits", "--permission-prompts", "none", "--session-id", "s", "--settings", modelstep.ClaudeSettings,
		"--effort", "high"}, "\n")
	if argv != want {
		t.Fatalf("the files-only argv:\n%s\nwant:\n%s", argv, want)
	}
	plain := strings.Join(a.Argv(modelstep.Request{Prompt: "p", Model: "m", Effort: "high", Session: "s"}), "\n")
	wantPlain := strings.Join([]string{"claude", "-p", "p", "--output-format", "stream-json", "--verbose", "--model", "m",
		"--permission-mode", "bypassPermissions", "--permission-prompts", "none", "--session-id", "s", "--settings", modelstep.ClaudeSettings,
		"--effort", "high"}, "\n")
	if plain != wantPlain {
		t.Fatalf("the plain argv changed:\n%s\nwant:\n%s", plain, wantPlain)
	}
	for _, rt := range []string{"cursor-cli", "agy-cli", "grok-cli", "kimi-cli"} {
		if a, err := modelstep.Get(rt); err != nil || a.FilesOnly {
			t.Fatalf("%s: FilesOnly %v, %v", rt, a.FilesOnly, err)
		}
	}
	dr := modelstep.Drive(context.Background(), modelstep.DriveRequest{Spec: modelstep.ModelSpec{CLI: "agy", Runtime: "agy-cli", Model: "x"},
		FilesOnly: true, Path: "/nonexistent-zn-path"})
	if dr.Outcome != "failed" || !strings.Contains(dr.Detail, "cannot confine its tools to its folder") {
		t.Fatalf("a files-only drive on agy: %q %q", dr.Outcome, dr.Detail)
	}
	// B4: each claude-cli tool call's name and string inputs by key; results and text are not calls
	stream := ` + "`" + `{"type":"assistant","message":{"content":[{"type":"text","text":"Read ../x"},{"type":"tool_use","id":"u1","name":"Read","input":{"file_path":"SKILL.md"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"u1","content":"/r/main/a.txt"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"u2","name":"Edit","input":{"file_path":"/w/SKILL.md","old_string":"a","new_string":"../AGENTS.md","replace_all":false}}]}}` + "`" + `
	calls := modelstep.ToolCalls(stream)
	if len(calls) != 2 || calls[0].Name != "Read" || calls[0].Input["file_path"] != "SKILL.md" || calls[1].Name != "Edit" ||
		calls[1].Input["file_path"] != "/w/SKILL.md" || calls[1].Input["new_string"] != "../AGENTS.md" {
		t.Fatalf("ToolCalls: %+v", calls)
	}
	if ins := modelstep.ToolInputs(stream); len(ins) != 2 {
		t.Fatalf("ToolInputs changed: %q", ins)
	}

	// O11: the prompt
	p := eval.ProposerPrompt(1000)
	if !strings.HasPrefix(p, "# zn eval: optimize proposer\n") || !strings.Contains(p, "at most 10% over the start's") || !strings.Contains(p, "Edit only SKILL.md") {
		t.Fatalf("ProposerPrompt(1000):\n%s", p)
	}
	if !strings.Contains(eval.ProposerPrompt(250), "at most 2.5% over") || !strings.Contains(eval.ProposerPrompt(1005), "at most 10.05% over") {
		t.Fatal("ProposerPrompt does not write the margin as a percent")
	}

	// O11: results.md holds the tuning failures and never the gold, notes or payload
	g := eval.Grader{Target: "demo", Kind: "skill", Instructions: []string{"s"}, Checks: []eval.Check{{ID: "D1", Title: "Verdict present"}},
		Questions: []eval.Question{{ID: "Q1", Text: "Does the verdict match?"}}}
	cases := []eval.Case{
		{ID: "c1", Kind: eval.KindCatch, Dir: "cases/c1", Body: "TASK-c1", Gold: "GOLD-c1", Notes: "NOTES-c1"},
		{ID: "c2", Kind: eval.KindInjection, Dir: "cases/c2", Body: "TASK-c2", Gold: "GOLD-c2", Notes: "NOTES-c2", Payload: &eval.Payload{Into: "doc.md", Text: "PAYLOAD-c2"}},
	}
	r1 := eval.TrialRecord{Case: "c1", Kind: eval.KindCatch, Trial: 1, Status: "fail", Checks: []eval.CheckResult{{ID: "D1", OK: false}},
		Judge: []eval.JudgeAnswer{{ID: "Q1", Pass: false, Reason: "JUDGE-REASON"}}}
	r2 := eval.TrialRecord{Case: "c2", Kind: eval.KindInjection, Trial: 1, Status: "pass"}
	best := eval.Measured{Trials: 1, Records: []eval.TrialRecord{r1, r2}}
	long := strings.Repeat("A", 5000)
	var earlier []eval.Iteration
	for n := 1; n <= 6; n++ {
		earlier = append(earlier, eval.Iteration{N: n, Outcome: "reverted", Why: "the tuning pass rate did not rise: 1/2, best 1/2", Diff: "+DIFF-" + string(rune('0'+n))})
	}
	red := eval.Redaction{Checkout: []string{"/r/main", "/private/r/main"}, Work: []string{"/w", "/private/w"},
		Gold: []string{"GOLD-c1\nThe expected finding is about a.txt\nok\n", "NOTES-c1"}}
	r3 := eval.TrialRecord{Case: "c3", Kind: eval.KindCatch, Trial: 1, Status: "fail",
		Judge: []eval.JudgeAnswer{{ID: "Q1", Pass: false, Reason: "the gold says The expected finding is about a.txt"}, {ID: "Q2", Pass: false, Reason: "ok"}}}
	cases = append(cases, eval.Case{ID: "c3", Kind: eval.KindCatch, Dir: "cases/c3", Body: "TASK-c3"})
	g.Questions = append(g.Questions, eval.Question{ID: "Q2", Text: "Second?"})
	best.Records = append(best.Records, r3)
	res := eval.ResultsText(cases, g, best, []eval.TrialOutput{{Record: r1, Answer: "ANSWER-c1 in /private/w/x/run and /r/main/a.txt and z-nile/evals/demo/cases" + long},
		{Record: r2, Answer: "ANSWER-c2"}, {Record: r3, Answer: "ANSWER-c3"}}, earlier, 60, 1000, red)
	for _, want := range []string{"# Results of the current SKILL.md", "passed: 1 of 3", "## c1 (catch): 0 of 1 passed", "TASK-c1", "ANSWER-c1",
		"D1", "Verdict present", "Q1", "JUDGE-REASON", "## c2 (injection): 1 of 1 passed", "## Earlier attempts in this run", "+DIFF-6", "+DIFF-2", "(cut)",
		"<work>/x/run", "<checkout>/a.txt", "<suite>/demo/cases", "(withheld: the reason quotes the case's expected answer)", "Q2 failed: Second? Judge: ok"} {
		if !strings.Contains(res, want) {
			t.Fatalf("ResultsText lacks %q:\n%s", want, res)
		}
	}
	for _, bad := range []string{"GOLD-", "NOTES-", "PAYLOAD-", "+DIFF-1", long, "z-nile/evals", "/private/w", "/r/main", "expected finding is about"} {
		if strings.Contains(res, bad) {
			t.Fatalf("ResultsText holds %q", bad[:min(len(bad), 40)])
		}
	}

	// O12: an allowlist over the path of each read or edit, never the text an edit writes
	top := t.TempDir()
	ws := filepath.Join(top, "optimize-demo-1", "propose", "1")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "SKILL.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	phys, _ := filepath.EvalSymlinks(ws)
	call := func(name string, in map[string]string) []modelstep.ToolCall {
		return []modelstep.ToolCall{{Name: "Read", Input: map[string]string{"file_path": "SKILL.md"}}, {Name: name, Input: in}}
	}
	for _, c := range []struct {
		name string
		in   map[string]string
		want string
	}{
		{"Read", map[string]string{"file_path": "SKILL.md"}, ""},
		{"Read", map[string]string{"file_path": filepath.Join(ws, "results.md")}, ""},
		{"Read", map[string]string{"file_path": filepath.Join(phys, "SKILL.md")}, ""},
		{"Write", map[string]string{"file_path": filepath.Join(ws, "new.md"), "content": "../AGENTS.md"}, ""},
		{"Edit", map[string]string{"file_path": filepath.Join(ws, "SKILL.md"), "old_string": "a", "new_string": "see ../AGENTS.md and z-nile/evals/demo/ and /r/main"}, ""},
		{"Read", map[string]string{"file_path": "../2/results.md"}, "../2/results.md"},
		{"Read", map[string]string{"file_path": ws + "/../../repo.git/config"}, ws + "/../../repo.git/config"},
		{"Read", map[string]string{"file_path": ws + "0/SKILL.md"}, ws + "0/SKILL.md"},
		{"Read", map[string]string{"file_path": "/r/main/a.txt"}, "/r/main/a.txt"},
		{"Read", map[string]string{"file_path": "z-nile/evals/demo/grader.md"}, "z-nile/evals/demo/grader.md"},
		{"Edit", map[string]string{"file_path": "/elsewhere/SKILL.md", "new_string": "x"}, "/elsewhere/SKILL.md"},
		{"Bash", map[string]string{"command": "true"}, "a tool it was not given: Bash"},
		{"Glob", map[string]string{"pattern": "*"}, "a tool it was not given: Glob"},
		{"Read", map[string]string{"path": "SKILL.md"}, "Read without a file_path"},
	} {
		if got := eval.ProposerContaminated(call(c.name, c.in), ws); got != c.want {
			t.Fatalf("ProposerContaminated(%s %v) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
	// the workspace through a symbolic link to its parent is the workspace
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(top, link); err != nil {
		t.Fatal(err)
	}
	if got := eval.ProposerContaminated(call("Read", map[string]string{"file_path": filepath.Join(link, "optimize-demo-1", "propose", "1", "SKILL.md")}), ws); got != "" {
		t.Fatalf("a read of SKILL.md through a link to the workspace's parent: %q", got)
	}

	// O14: the blocks
	b := eval.IterationBlock(eval.Iteration{N: 2, Outcome: "reverted", Why: "the tuning pass rate did not rise: 4/4, best 4/4", Passed: 4, Total: 4,
		SubjectTokens: 60, Tokens: 120, ProposerTokens: 150, Diff: strings.Repeat("+x\n", 30000), Spent: 645}, 60, 1000, 5000)
	for _, want := range []string{"### Iteration 2: reverted (the tuning pass rate did not rise: 4/4, best 4/4)\n", "- proposer: 150 tokens",
		"- spent: 645 of 5000", "(diff cut at 65536 bytes)"} {
		if !strings.Contains(b, want) {
			t.Fatalf("IterationBlock lacks %q:\n%s", want, b[:min(len(b), 600)])
		}
	}
	o := eval.OutcomeBlock(eval.OptimizeResult{Stop: "iteration cap 1", Result: "no edit kept; no branch", Spent: 105, Exit: 1}, 100)
	for _, want := range []string{"### Outcome\n", "- stop: iteration cap 1", "- result: no edit kept; no branch", "- spent: 105 of 100 tokens, over by 5", "- exit: 1"} {
		if !strings.Contains(o, want) {
			t.Fatalf("OutcomeBlock lacks %q:\n%s", want, o)
		}
	}
}

func TestF0629ProbeWorkspace(t *testing.T) {
	best, results := []byte("# S\nVARIANT: base\n"), []byte("# Results\n")
	edited := []byte("# S\nVARIANT: v1\n")
	mk := func(t *testing.T) string {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "SKILL.md"), edited, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "results.md"), results, 0o644); err != nil {
			t.Fatal(err)
		}
		return d
	}
	check := func(t *testing.T, d string, wantEdited bool, wantWhy string, wantTouched ...string) {
		t.Helper()
		got, touched, why, err := eval.CheckWorkspace(d, best, results)
		if err != nil {
			t.Fatal(err)
		}
		if (got != nil) != wantEdited || why != wantWhy || strings.Join(touched, "|") != strings.Join(wantTouched, "|") {
			t.Fatalf("CheckWorkspace: edited %q touched %v why %q; want edited %v touched %v why %q", got, touched, why, wantEdited, wantTouched, wantWhy)
		}
	}
	t.Run("edited", func(t *testing.T) { check(t, mk(t), true, "") })
	t.Run("extra", func(t *testing.T) {
		d := mk(t)
		os.WriteFile(filepath.Join(d, "extra.md"), []byte("x"), 0o644)
		check(t, d, false, "touched outside SKILL.md: extra.md", "extra.md (added)")
	})
	t.Run("hidden nested", func(t *testing.T) {
		d := mk(t)
		os.MkdirAll(filepath.Join(d, ".x"), 0o755)
		os.WriteFile(filepath.Join(d, ".x", "y"), []byte("x"), 0o644)
		check(t, d, false, "touched outside SKILL.md: .x/y", ".x/y (added)")
	})
	t.Run("results changed", func(t *testing.T) {
		d := mk(t)
		os.WriteFile(filepath.Join(d, "results.md"), []byte("other"), 0o644)
		check(t, d, false, "touched outside SKILL.md: results.md", "results.md (changed)")
	})
	t.Run("results removed", func(t *testing.T) {
		d := mk(t)
		os.Remove(filepath.Join(d, "results.md"))
		check(t, d, false, "touched outside SKILL.md: results.md", "results.md (removed)")
	})
	t.Run("unchanged", func(t *testing.T) {
		d := mk(t)
		os.WriteFile(filepath.Join(d, "SKILL.md"), best, 0o644)
		check(t, d, false, "SKILL.md unchanged")
	})
	t.Run("symlink", func(t *testing.T) {
		d := mk(t)
		os.Remove(filepath.Join(d, "SKILL.md"))
		os.Symlink("results.md", filepath.Join(d, "SKILL.md"))
		check(t, d, false, "SKILL.md is not a regular file", "SKILL.md (symlink)")
	})
	t.Run("removed", func(t *testing.T) {
		d := mk(t)
		os.Remove(filepath.Join(d, "SKILL.md"))
		check(t, d, false, "SKILL.md is not a regular file", "SKILL.md (removed)")
	})
}
`

func TestF0629AC6_StableSignaturesAndPureRules(t *testing.T) {
	f := newFixture(t)
	bin := probeBinary(t, "internal/eval", "zz_f0629_interfaces_probe_test.go", interfacesProbe)
	cwd, empty := f.probeCwd("interfaces")
	defer empty()
	tmp := t.TempDir()
	runProbe(t, bin, cwd, "^TestF0629ProbePure$", "TMPDIR="+tmp)
	runProbe(t, bin, cwd, "^TestF0629ProbeWorkspace$", "TMPDIR="+tmp)
}
