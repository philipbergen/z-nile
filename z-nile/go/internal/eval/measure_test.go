package eval

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
)

func makeDriven(answer string, tokens int) modelstep.Driven {
	b, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"id": "m1", "content": []any{map[string]any{"type": "text", "text": answer}}}})
	r, _ := json.Marshal(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": answer})
	return modelstep.Driven{Outcome: "ok", Prose: string(b) + "\n" + string(r) + "\n", Attempts: []modelstep.Attempt{{Tokens: tokens}}}
}

func TestRuleC12_RunnerKeepCalledOnce(t *testing.T) {
	t.Parallel()
	root, work, _, _, s, layers, spec := newRunnerFixture(t)
	var kept []TrialOutput
	r := &Runner{
		RepoRoot:  root,
		WorkRoot:  work,
		Layers:    layers,
		JudgePool: []string{"claude"},
		Usable:    func(string) bool { return true },
		Keep: func(o TrialOutput) {
			kept = append(kept, o)
		},
		Drive: func(_ context.Context, req modelstep.DriveRequest) modelstep.Driven {
			if strings.HasPrefix(req.Prompt, "# zn eval: subject\n") {
				return makeDriven("two\nVerdict: changes", 20)
			}
			return makeDriven("- Q1: PASS | ok", 10)
		},
	}
	recs, err := r.RunCases(context.Background(), s, s.Cases[:1], Revision{}, spec, 2)
	if err != nil {
		t.Fatalf("RunCases failed: %v", err)
	}
	if len(kept) != len(recs) || len(kept) != 2 {
		t.Fatalf("Keep saw %d calls, want 2", len(kept))
	}
	for _, o := range kept {
		if o.Answer == "" || len(o.Changed) == 0 || !strings.Contains(o.Diff, "a.txt") {
			t.Fatalf("unexpected TrialOutput: %+v", o)
		}
	}
}

func TestRuleC15_MeasureMatchesSummarize(t *testing.T) {
	t.Parallel()
	root, work, _, _, s, layers, spec := newRunnerFixture(t)
	r := &Runner{
		RepoRoot:  root,
		WorkRoot:  work,
		Layers:    layers,
		JudgePool: []string{"claude"},
		Usable:    func(string) bool { return true },
		Drive: func(_ context.Context, req modelstep.DriveRequest) modelstep.Driven {
			if strings.HasPrefix(req.Prompt, "# zn eval: subject\n") {
				return makeDriven("two\nVerdict: changes", 25)
			}
			return makeDriven("- Q1: PASS | ok", 15)
		},
	}
	m, err := r.Measure(context.Background(), s, s.Cases[:1], Revision{}, spec, 2)
	if err != nil {
		t.Fatalf("Measure failed: %v", err)
	}
	if m.SubjectTokens() != 50 || m.JudgeTokens() != 30 || m.Tokens() != 80 {
		t.Fatalf("tokens: subject=%d judge=%d total=%d", m.SubjectTokens(), m.JudgeTokens(), m.Tokens())
	}
	if m.PassRate() == nil || *m.PassRate() != 1 || m.Spread() == nil || *m.Spread() != 0 {
		t.Fatalf("rates: pass=%v spread=%v", m.PassRate(), m.Spread())
	}
	want := Summarize(m.Records, guardutil.SpecID(spec), 2)
	a, _ := json.Marshal(want)
	b, _ := json.Marshal(m.Result)
	if string(a) != string(b) {
		t.Fatalf("Measure result != Summarize:\n%s\n%s", a, b)
	}
}
