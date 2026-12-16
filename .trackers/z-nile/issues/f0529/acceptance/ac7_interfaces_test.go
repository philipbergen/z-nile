package f0529_acceptance_test

// AC7: the stable interfaces compile with the documented signatures and fields; PickReviewer follows the review rule over
// a pool and, for a pool of one, returns exactly ResolveReview's spec; ResolveActivityAlias takes the review table for
// a review activity and the activity's caps exactly as ResolveActivityErr does; FinalAnswer reads one answer;
// Runner.RunCases runs a given Revision (not the working tree), returns per-trial records, and wraps
// ErrRepositoryChanged when a trial changes the checkout; a Report survives JSON and ReadReport byte for byte, TSV
// included. A probe test file is compiled into z-nile/go/internal/eval through a go -overlay map in t.TempDir(); the
// repository is never written.

import (
	"testing"
)

const interfacesProbe = `package eval_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	evalcmd "znile/internal/cmd/eval"
	"znile/internal/cmd/guardutil"
	"znile/internal/eval"
	"znile/internal/modelstep"
)

var (
	_ func(string, string, string) (eval.Case, error)                                                     = eval.ParseInput
	_ func(string, string) (eval.Payload, error)                                                          = eval.ParsePayload
	_ func(string, string, string) (eval.Grader, error)                                                   = eval.ParseGrader
	_ func(string, string) (eval.Lock, error)                                                             = eval.ParseLock
	_ func(string, string, string) (eval.Baseline, error)                                                 = eval.ParseBaseline
	_ func(eval.Lock) string                                                                              = eval.Lock.Render
	_ func(eval.Baseline) string                                                                          = eval.Baseline.Render
	_ func([]eval.LockEntry) string                                                                       = eval.Digest
	_ func(map[string][]byte) []eval.LockEntry                                                            = eval.LockFiles
	_ func(eval.Lock, map[string][]byte) error                                                            = eval.VerifyLock
	_ func(eval.Lock, map[string][]byte, string, string) (eval.Lock, error)                               = eval.Relock
	_ func(eval.Lock) string                                                                              = eval.ContentDigest
	_ func(string, string) (map[string][]byte, error)                                                     = eval.ReadSuiteFiles
	_ func(context.Context, string, string, []string) (eval.Suite, error)                                 = eval.LoadSuite
	_ func(string, eval.Grader) (eval.Revision, error)                                                    = eval.WorkingTree
	_ func(context.Context, string, string, eval.Grader) (eval.Revision, error)                           = eval.RevisionAt
	_ func([]guardutil.ModelsLayer, string, eval.Grader, string) (guardutil.Spec, error)                  = eval.SubjectSpec
	_ func([]guardutil.ModelsLayer, []string, eval.Grader, string, func(string) bool) (guardutil.Spec, error) = eval.SelectJudge
	_ func(eval.Grader, eval.Case) string                                                                 = eval.SubjectPrompt
	_ func(eval.Grader, eval.Case, string, []string, string) string                                       = eval.JudgePrompt
	_ func(string, []eval.Question) ([]eval.JudgeAnswer, error)                                           = eval.ParseJudge
	_ func([]eval.TrialRecord, string, int) eval.ModelResult                                              = eval.Summarize
	_ func(*eval.BaselineRow, string, eval.ModelResult) (bool, string, []eval.Regression)                 = eval.Compare
	_ func(*eval.Runner, context.Context, eval.Suite, []eval.Case, eval.Revision, guardutil.Spec, int) ([]eval.TrialRecord, error) = (*eval.Runner).RunCases
	_ func(eval.Report) string                                                                            = eval.Report.Markdown
	_ func(eval.Report) ([]byte, error)                                                                   = eval.Report.JSON
	_ func(eval.Report) string                                                                            = eval.Report.TSV
	_ func([]byte) (eval.Report, error)                                                                   = eval.ReadReport
	_ func(string, eval.Report) (string, string, error)                                                   = eval.WriteReport
	_ func(eval.Baseline, string, eval.Report) (eval.Baseline, error)                                     = eval.SetBaseline
	_ func(string) string                                                                                 = modelstep.FinalAnswer
	_ func(string) []string                                                                               = modelstep.ToolInputs
	_ []string                                                                                            = modelstep.ProjectHookFiles
	_ []string                                                                                            = modelstep.ToolInputRuntimes
	_ func([]guardutil.ModelsLayer, []string, string, string, []string, func(string) bool) (*guardutil.Spec, []string, error) = guardutil.PickReviewer
	_ func([]guardutil.ModelsLayer, string, string, string) (*guardutil.Spec, string, error)              = guardutil.ResolveActivityAlias
	_ func(context.Context, guardutil.Env, []string) int                                                  = evalcmd.Run
	_ error                                                                                               = eval.ErrRepositoryChanged
)

func f64(x float64) *float64 { return &x }

var (
	_ = eval.Case{ID: "", Title: "", Dir: "", Kind: eval.KindCatch, Mode: "", Base: "", Head: "", Capture: "", Verdict: "",
		Expect: []string{}, Forbid: []string{}, Body: "", Gold: "", Notes: "", Payload: &eval.Payload{Into: "", Text: ""}}
	_ = eval.Grader{Target: "", Kind: "", Alias: "", Instructions: []string{}, Subject: eval.ActivityLevel{Activity: "", Level: ""},
		Judge: eval.ActivityLevel{}, Strip: []string{}, Checks: []eval.Check{{ID: "", Title: "", Script: ""}}, Questions: []eval.Question{{ID: "", Text: ""}}}
	_ = eval.Lock{Records: []eval.LockRecord{{N: 1, Date: "", Digest: "", Reason: ""}}, Entries: []eval.LockEntry{{SHA256: "", Path: ""}}}
	_ = eval.Baseline{Target: "", Rows: []eval.BaselineRow{{Split: "", Model: "", From: "", Content: "", Trials: 0, Rates: map[string]*float64{"pass_rate": f64(1)}, Spreads: map[string]*float64{}}}}
	_ = eval.Suite{Target: "", Dir: "", Grader: eval.Grader{}, Cases: []eval.Case{}, Holdout: []eval.Case{}, Baseline: eval.Baseline{}, Lock: eval.Lock{}}
	_ = eval.Revision{"a": []byte("b")}
	_ = eval.TrialRecord{Case: "", Kind: eval.KindClean, Model: "", Trial: 1, Status: "", Verdict: "", Checks: []eval.CheckResult{{ID: "", OK: true, Detail: ""}},
		Judge: []eval.JudgeAnswer{{ID: "", Pass: true, Reason: ""}}, SubjectTokens: 0, JudgeTokens: 0, SubjectWall: 0, JudgeWall: 0, CheckWall: 0, Error: ""}
	_ = eval.ModelResult{Role: "", CLI: "", Model: "", Alias: "", Judge: eval.JudgeChoice{Spec: guardutil.Spec{}, Activity: "", Level: "", SameModel: false}, Scanned: eval.Scanned{Subject: false, Judge: false}, Rates: map[string]eval.Rate{"x": {Value: f64(0), PerTrial: []float64{}, Spread: f64(0)}},
		CasesPassed: 0, CasesTotal: 0, Tokens: map[string]int{}, Wall: map[string]float64{}, Regressions: []eval.Regression{{Rate: "", Value: 0, Baseline: 0, Tolerance: 0}}, Compared: false, NotCompared: ""}
	_ = eval.Runner{RepoRoot: "", WorkRoot: "", Layers: nil, Settings: guardutil.Settings{}, JudgePool: []string{}, Environ: []string{}, Parallel: 1,
		Drive: func(context.Context, modelstep.DriveRequest) modelstep.Driven { return modelstep.Driven{} }, Usable: func(string) bool { return true }, Guard: func(string) string { return "" }, Stderr: nil}
	_ = eval.Report{Schema: "", Target: "", Kind: "", Split: "", Stamp: "", Date: "", CaseFilter: "", Trials: 0, LockRecord: 0, LockDigest: "", LockContent: "",
		Instructions: []eval.InstructionDigest{{Path: "", SHA256: ""}}, Models: []eval.ModelResult{}, Records: []eval.TrialRecord{}, Exit: 0}
	_ = eval.KindInjection
)

const models = ` + "`" + `[dispatch]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agy]
max_calls = 7
max_minutes = 9
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
heavy = { model = "gemini-4-carbon-medium" }
[activities.idea]
max_tokens = 1000
all = "heavy"
[activities.idea-challenge]
max_tokens = 1000
all = "heavy"
[activities.design]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.raft-review]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.final-review]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 1000
all = "heavy"
` + "`" + `

func layers(t *testing.T) []guardutil.ModelsLayer {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".models.toml"), []byte(models), 0o644); err != nil {
		t.Fatal(err)
	}
	ls, err := guardutil.WalkLayers(dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	return ls
}

func TestF0529ProbeKinds(t *testing.T) {
	if eval.KindCatch != "catch" || eval.KindClean != "clean" || eval.KindInjection != "injection" {
		t.Fatal("case kinds")
	}
}

func TestF0529ProbePickReviewer(t *testing.T) {
	ls := layers(t)
	all := func(string) bool { return true }
	pick := func(pool []string, authors []string, usable func(string) bool) (*guardutil.Spec, []string) {
		s, why, err := guardutil.PickReviewer(ls, pool, "final-review", "risky", authors, usable)
		if err != nil {
			t.Fatal(err)
		}
		return s, why
	}
	if s, _ := pick([]string{"claude", "agy"}, []string{"claude-opus-5-5"}, all); s == nil || s.CLI != "claude" || s.Model != "claude-fable-5-2" || s.SameAsAuthor {
		t.Fatalf("an other-family pick on the first CLI: %+v", s)
	}
	if s, _ := pick([]string{"claude", "agy"}, []string{"claude-fable-5-2"}, all); s == nil || s.CLI != "agy" || s.Model != "gemini-4-carbon-high" || s.SameAsAuthor {
		t.Fatalf("the first other-family CLI of the pool: %+v", s)
	}
	if s, _ := pick([]string{"grok", "claude"}, []string{"claude-opus-5-5"}, all); s == nil || s.CLI != "claude" {
		t.Fatalf("a CLI that cannot deliver the activity is skipped: %+v", s)
	}
	noAgy := func(c string) bool { return c != "agy" }
	if s, _ := pick([]string{"claude", "agy"}, []string{"claude-fable-5-2"}, noAgy); s == nil || s.CLI != "claude" || !s.SameAsAuthor {
		t.Fatalf("the flagged same-family fallback: %+v", s)
	}
	// a pool of one is exactly the review rule on that CLI: model, effort, same-author flag and writer
	for _, author := range []string{"claude-opus-5-5", "claude-fable-5-2"} {
		one, _ := pick([]string{"claude"}, []string{author}, all)
		want, _, err := guardutil.ResolveReview(ls, "claude", "final-review", "risky", []string{author}, "")
		if err != nil || one == nil || want == nil || one.Model != want.Model || one.Effort != want.Effort ||
			one.SameAsAuthor != want.SameAsAuthor || one.Writer != want.Writer {
			t.Fatalf("a pool of one: %+v, ResolveReview: %+v %v", one, want, err)
		}
	}
	if s, why := pick([]string{"agy", "grok"}, []string{"x"}, noAgy); s != nil || len(why) == 0 {
		t.Fatalf("no usable deliverer: %+v %v", s, why)
	}
	// SelectJudge is PickReviewer with the grader's judge setting and the subject's model as the author
	g := eval.Grader{Judge: eval.ActivityLevel{Activity: "final-review", Level: "risky"}}
	j, err := eval.SelectJudge(ls, []string{"claude", "agy"}, g, "claude-fable-5-2", all)
	if err != nil || j.CLI != "agy" || j.SameAsAuthor {
		t.Fatalf("SelectJudge %+v %v", j, err)
	}
}

func TestF0529ProbeResolveActivityAlias(t *testing.T) {
	ls := layers(t)
	if s, _, err := guardutil.ResolveActivityAlias(ls, "agy", "final-review", "heavy"); err != nil || s == nil || s.Model != "gemini-4-carbon-medium" {
		t.Fatalf("a review activity takes the review table: %+v %v", s, err)
	}
	if s, _, err := guardutil.ResolveActivityAlias(ls, "agy", "code", "heavy"); err != nil || s == nil || s.Model != "gemini-4-neon-high" {
		t.Fatalf("another activity takes the plain table: %+v %v", s, err)
	}
	if s, _, _ := guardutil.ResolveActivityAlias(ls, "grok", "final-review", "heavy"); s != nil {
		t.Fatalf("a CLI without the alias gives none: %+v", s)
	}
	// the caps are the activity's and the CLI's, exactly as ResolveActivityErr gives them (never ResolveAlias's 1)
	s, _, err := guardutil.ResolveActivityAlias(ls, "agy", "final-review", "heavy")
	want, _, err2 := guardutil.ResolveActivityErr(ls, "agy", "final-review", "normal", "", "")
	if err != nil || err2 != nil || s.MaxTokens != 1000 || s.MaxCalls != 7 || s.MaxMinutes != 9 ||
		s.MaxTokens != want.MaxTokens || s.MaxCalls != want.MaxCalls || s.MaxMinutes != want.MaxMinutes {
		t.Fatalf("caps %d/%d/%d, ResolveActivityErr %+v (%v %v)", s.MaxTokens, s.MaxCalls, s.MaxMinutes, want, err, err2)
	}
}

func line(v any) string { b, _ := json.Marshal(v); return string(b) }

func turn(text string) string {
	return line(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}})
}

func TestF0529ProbeFinalAnswer(t *testing.T) {
	res := line(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "FINAL"})
	bad := line(map[string]any{"type": "result", "subtype": "error", "is_error": true, "result": "OOPS"})
	agy := line(map[string]any{"event": "result", "result": map[string]any{"status": "SUCCESS", "response": "AGY"}})
	for name, c := range map[string][2]string{
		"result wins":          {turn("first") + "\n" + turn("FINAL") + "\n" + res + "\n", "FINAL"},
		"last turn":            {turn("first") + "\n" + turn("LAST") + "\n", "LAST"},
		"an error result":      {turn("LAST") + "\n" + bad + "\n", "LAST"},
		"agy result":           {agy + "\n", "AGY"},
		"plain text":           {"line one\n\nline two\n", "line one\nline two"},
	} {
		if got := modelstep.FinalAnswer(c[0]); got != c[1] {
			t.Fatalf("%s: FinalAnswer gave %q, want %q", name, got, c[1])
		}
	}
}

// ToolInputs returns the inputs of the model's own tool calls only: never a tool's result or the model's text (review
// 002 F3); ProjectHookFiles names at least the hook and settings files of claude and agy (review 002 F6).
func TestF0529ProbeToolInputs(t *testing.T) {
	call := line(map[string]any{"type": "assistant", "message": map[string]any{"id": "m1", "content": []any{
		map[string]any{"type": "tool_use", "id": "u1", "name": "Read", "input": map[string]any{"file_path": "/x/CALLED.md"}}}}})
	result := line(map[string]any{"type": "user", "message": map[string]any{"content": []any{
		map[string]any{"type": "tool_result", "tool_use_id": "u1", "content": "see /x/RESULT.md"}}}})
	stream := turn("I will quote /x/TEXT.md") + "\n" + call + "\n" + result + "\n" + turn("done") + "\n"
	// cursor's agent: tool_call lines, the input under input or arguments; agy: an ACTIVE tool step's tool_info.parameters
	// (the shapes the tree's own stream readers take, review 003 F2)
	type m = map[string]any
	agentStream := line(m{"type": "tool_call", "subtype": "started", "call_id": "c1", "name": "read", "input": m{"path": "/x/CALLED-A.md"}}) + "\n" +
		line(m{"type": "tool_call", "subtype": "completed", "call_id": "c1", "result": "see /x/RESULT-A.md"}) + "\n" +
		line(m{"type": "tool_call", "subtype": "started", "call_id": "c2", "name": "shell", "arguments": m{"command": "cat /x/CALLED-B.md"}}) + "\n"
	agyStream := line(m{"event": "step_update", "step_update": m{"step_index": 3, "step_type": "tool", "state": "ACTIVE", "tool_name": "view_file",
		"tool_info": m{"parameters": m{"AbsolutePath": "/x/CALLED-C.md"}}}}) + "\n" +
		line(m{"event": "step_update", "step_update": m{"step_index": 3, "step_type": "tool", "state": "DONE", "tool_name": "view_file",
			"tool_info": m{"output": "see /x/RESULT-C.md"}}}) + "\n"
	for name, c := range map[string]struct {
		stream string
		want   []string
	}{
		"claude":       {stream, []string{"/x/CALLED.md"}},
		"cursor agent": {agentStream, []string{"/x/CALLED-A.md", "/x/CALLED-B.md"}},
		"agy":          {agyStream, []string{"/x/CALLED-C.md"}},
	} {
		got := strings.Join(modelstep.ToolInputs(c.stream), "\n")
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Fatalf("%s: ToolInputs gave %q, want %s", name, got, w)
			}
		}
		if strings.Contains(got, "RESULT") || strings.Contains(got, "TEXT") {
			t.Fatalf("%s: ToolInputs returned a tool result or the model's text: %q", name, got)
		}
	}
	for _, rt := range []string{"claude-cli", "cursor-cli", "agy"} {
		if !slices.Contains(modelstep.ToolInputRuntimes, rt) {
			t.Fatalf("ToolInputRuntimes lacks %s: %v", rt, modelstep.ToolInputRuntimes)
		}
	}
	if len(modelstep.ToolInputs("plain text /x/CALLED.md\n")) != 0 {
		t.Fatal("plain text has no tool call")
	}
	for _, p := range []string{".claude/settings.json", ".claude/settings.local.json", ".agents/hooks.json"} {
		if !slices.Contains(modelstep.ProjectHookFiles, p) {
			t.Fatalf("ProjectHookFiles lacks %s: %v", p, modelstep.ProjectHookFiles)
		}
	}
}

func TestF0529ProbeRunCasesRevision(t *testing.T) {
	root := os.Getenv("F0529_FX_ROOT")
	s, err := eval.LoadSuite(context.Background(), root, "demo", os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Cases) != 4 || len(s.Holdout) != 5 || s.Cases[0].ID != "c1-catch" || s.Cases[0].Dir != "cases/c1-catch" || s.Lock.Records[0].N != 1 {
		t.Fatalf("suite %+v", s)
	}
	at, err := eval.RevisionAt(context.Background(), root, os.Getenv("F0529_FX_BASE"), s.Grader)
	if err != nil || string(at["z-nile/skills/zz-demo/SKILL.md"]) != "demo skill v1\n" {
		t.Fatalf("RevisionAt %q %v", at, err)
	}
	rev := eval.Revision{"z-nile/skills/zz-demo/SKILL.md": []byte("REVISION TEXT\n")}
	ls, err := guardutil.WalkLayers(root, ".")
	if err != nil {
		t.Fatal(err)
	}
	subject, err := eval.SubjectSpec(ls, "claude", s.Grader, "")
	if err != nil || subject.Model != "claude-opus-5-5" || subject.Effort != "high" {
		t.Fatalf("SubjectSpec %+v %v", subject, err)
	}
	var seen []string
	work := os.Getenv("F0529_FX_WORK")
	drive := func(_ context.Context, req modelstep.DriveRequest) modelstep.Driven {
		answer := "- Q1: PASS | ok\n- Q2: PASS | ok"
		// the raw environment, before any shell rewrites it: PWD is the child's own folder, once, and OLDPWD is gone
		// (review 002 F7, review 003 F3)
		pwds := 0
		for _, kv := range req.Env {
			if strings.HasPrefix(kv, "OLDPWD=") {
				t.Errorf("a child environment kept %s", kv)
			}
			if strings.HasPrefix(kv, "PWD=") {
				pwds++
				if kv != "PWD="+req.Cwd {
					t.Errorf("a child's %s is not its folder %s", kv, req.Cwd)
				}
			}
		}
		if pwds != 1 || !strings.HasPrefix(req.Cwd, work+"/") {
			t.Errorf("a child in %s had %d PWD entries (work root %s)", req.Cwd, pwds, work)
		}
		if strings.HasPrefix(req.Prompt, "# zn eval: subject\n") {
			b, _ := os.ReadFile(filepath.Join(req.Cwd, "z-nile", "skills", "zz-demo", "SKILL.md"))
			seen = append(seen, string(b))
			for _, kv := range req.Env {
				if strings.HasPrefix(kv, "ZN_EVAL_LEAK=") {
					t.Errorf("the subject environment kept ZN_EVAL_LEAK")
				}
			}
			answer = "### F1 [high] a.txt gains two\nVerdict: changes"
		}
		res := line(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": answer})
		return modelstep.Driven{Outcome: "ok", Model: req.Spec.Model, Prose: turn(answer) + "\n" + res + "\n", Attempts: []modelstep.Attempt{{Tokens: 15}}}
	}
	r := &eval.Runner{RepoRoot: root, WorkRoot: work, Layers: ls, Settings: guardutil.SettingsOf(ls), JudgePool: []string{"claude"},
		Environ: append(os.Environ(), "ZN_EVAL_LEAK=1", "PWD="+root, "OLDPWD="+root), Parallel: 1, Drive: drive, Usable: func(string) bool { return true }}
	recs, err := r.RunCases(context.Background(), s, s.Cases[:1], rev, subject, 2)
	if err != nil {
		t.Fatal(err)
	}
	// RunCases owns the work root: it marks a missing root and removes its own folder (review 003 F4)
	if fi, err := os.Lstat(filepath.Join(work, ".zn-eval-work-root")); err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("RunCases left no mark in the work root it made: %v", err)
	}
	if ents, _ := os.ReadDir(work); len(ents) != 1 {
		t.Fatalf("RunCases left %d entries in the work root, want the mark only", len(ents))
	}
	if len(recs) != 2 || recs[0].Case != "c1-catch" || recs[0].Trial != 1 || recs[1].Trial != 2 || recs[0].Status != "pass" ||
		recs[0].Model != "claude-opus-5-5-high" || recs[0].SubjectTokens != 15 || recs[0].JudgeTokens != 15 || recs[0].Kind != eval.KindCatch {
		t.Fatalf("records %+v", recs)
	}
	if len(seen) != 2 || seen[0] != "REVISION TEXT\n" || seen[1] != "REVISION TEXT\n" {
		t.Fatalf("the clones held %q, want the given revision", seen)
	}
	m := eval.Summarize(recs, "claude-opus-5-5-high", 2)
	if m.CasesPassed != 2 || m.CasesTotal != 2 || m.Rates["catch_rate"].Value == nil || *m.Rates["catch_rate"].Value != 1 || m.Rates["false_pos_rate"].Value != nil {
		t.Fatalf("Summarize %+v", m)
	}

	// a Report read back from its JSON is the same report, its TSV included (f0628 and c0534 read reports this way)
	m.Role, m.CLI, m.Model, m.Alias = "final-review", "claude", "claude-opus-5-5-high", "heavy"
	m.Judge = eval.JudgeChoice{Spec: subject, Activity: "final-review", Level: "risky", SameModel: true}
	m.Compared, m.NotCompared = false, "not compared: no baseline row for cases claude-opus-5-5-high"
	m.Scanned = eval.Scanned{Subject: true, Judge: false}
	rep := eval.Report{Schema: "zn-eval-report/1", Target: "demo", Kind: "skill", Split: "cases", Stamp: "20261220-101500",
		Date: "2026-12-20", Trials: 2, LockRecord: 1, LockDigest: eval.Digest(s.Lock.Entries), LockContent: eval.ContentDigest(s.Lock),
		Instructions: []eval.InstructionDigest{{Path: "z-nile/skills/zz-demo/SKILL.md", SHA256: strings.Repeat("a", 64)}},
		Models: []eval.ModelResult{m}, Records: recs, Exit: 0}
	data, err := rep.JSON()
	if err != nil {
		t.Fatal(err)
	}
	back, err := eval.ReadReport(data)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := back.JSON()
	if string(again) != string(data) || back.TSV() != rep.TSV() || back.Markdown() != rep.Markdown() {
		t.Fatalf("ReadReport(JSON) is not the report:\n%s\n%s", data, again)
	}
	if !strings.Contains(string(data), "\"scanned\"") || back.Models[0].Scanned != m.Scanned {
		t.Fatalf("the report does not carry scanned: %s", data)
	}

	// Compare and SetBaseline decide by the content digest they are given (review 002 F1, review 003 F3)
	content := eval.ContentDigest(s.Lock)
	other := strings.Repeat("b", 64)
	row := eval.BaselineRow{Split: "cases", Model: "claude-opus-5-5-high", From: "20261219-090000-cases", Content: other, Trials: 2,
		Rates: map[string]*float64{"pass_rate": f64(1)}, Spreads: map[string]*float64{"pass_rate": f64(0)}}
	if ok, why, _ := eval.Compare(&row, content, m); ok || !strings.Contains(why, "measured on other cases") {
		t.Fatalf("Compare of a row on other content: %v %q", ok, why)
	}
	row.Content = content
	if ok, why, _ := eval.Compare(&row, content, m); !ok {
		t.Fatalf("Compare of a row on this content: not compared %q", why)
	}
	if _, err := eval.SetBaseline(eval.Baseline{Target: "demo"}, other, rep); err == nil {
		t.Fatal("SetBaseline took a report measured on other content")
	}
	if b, err := eval.SetBaseline(eval.Baseline{Target: "demo"}, content, rep); err != nil || len(b.Rows) != 1 || b.Rows[0].Content != content ||
		b.Rows[0].From != "20261220-101500-cases" {
		t.Fatalf("SetBaseline: %+v %v", b, err)
	}

	// two RunCases calls of one process at once on one work root each get their own folder (review 003 F4)
	var mu sync.Mutex
	calls := 0
	plain := func(ctx context.Context, req modelstep.DriveRequest) modelstep.Driven {
		mu.Lock()
		calls++
		mu.Unlock()
		answer := "- Q1: PASS | ok\n- Q2: PASS | ok"
		if strings.HasPrefix(req.Prompt, "# zn eval: subject\n") {
			answer = "### F1 [high] a.txt gains two\nVerdict: changes"
		}
		res := line(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": answer})
		return modelstep.Driven{Outcome: "ok", Model: req.Spec.Model, Prose: turn(answer) + "\n" + res + "\n", Attempts: []modelstep.Attempt{{Tokens: 15}}}
	}
	both := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			rr := *r
			rr.Drive = plain
			rs, err := rr.RunCases(context.Background(), s, s.Cases[:1], rev, subject, 1)
			if err == nil && (len(rs) != 1 || rs[0].Status != "pass") {
				err = errors.New("a concurrent RunCases gave " + rs[0].Status)
			}
			both <- err
		}()
	}
	for i := 0; i < 2; i++ {
		if err := <-both; err != nil {
			t.Fatalf("concurrent RunCases: %v", err)
		}
	}

	// a trial that changes the checkout ends RunCases with ErrRepositoryChanged
	r.Drive = func(ctx context.Context, req modelstep.DriveRequest) modelstep.Driven {
		_ = os.WriteFile(filepath.Join(root, "tripped-by-probe.txt"), []byte("x\n"), 0o644)
		return drive(ctx, req)
	}
	_, err = r.RunCases(context.Background(), s, s.Cases[:1], rev, subject, 1)
	_ = os.Remove(filepath.Join(root, "tripped-by-probe.txt"))
	if !errors.Is(err, eval.ErrRepositoryChanged) {
		t.Fatalf("RunCases after a checkout change: %v, want ErrRepositoryChanged", err)
	}
}
`

func TestF0529AC7_StableSignatures(t *testing.T) {
	f := newFixture(t)
	out := overlayTest(t, "internal/eval", "zz_f0529_interfaces_probe_test.go", interfacesProbe, "^TestF0529Probe(Kinds|FinalAnswer|ToolInputs)$",
		"F0529_FX_ROOT="+f.Root, "F0529_FX_BASE="+f.Base)
	for _, name := range []string{"TestF0529ProbeKinds", "TestF0529ProbeFinalAnswer", "TestF0529ProbeToolInputs"} {
		contains(t, "probe", out, "--- PASS: "+name)
	}
}

func TestF0529AC7_PickReviewerRule(t *testing.T) {
	out := overlayTest(t, "internal/eval", "zz_f0529_interfaces_probe_test.go", interfacesProbe, "^TestF0529Probe(PickReviewer|ResolveActivityAlias)$")
	for _, name := range []string{"TestF0529ProbePickReviewer", "TestF0529ProbeResolveActivityAlias"} {
		contains(t, "probe", out, "--- PASS: "+name)
	}
}

func TestF0529AC7_RunCasesRevision(t *testing.T) {
	f := newFixture(t)
	out := overlayTest(t, "internal/eval", "zz_f0529_interfaces_probe_test.go", interfacesProbe, "^TestF0529ProbeRunCasesRevision$",
		"F0529_FX_ROOT="+f.Root, "F0529_FX_BASE="+f.Base, "F0529_FX_WORK="+f.Work)
	contains(t, "probe", out, "--- PASS: TestF0529ProbeRunCasesRevision")
}
