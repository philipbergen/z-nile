package eval

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
)

func TestRuleC10_PairOrderPromptParseAndTally(t *testing.T) {
	t.Parallel()
	seenTrue, seenFalse := false, false
	for i := 1; i <= 64; i++ {
		if PairOrder("s1", "c1-catch", i) {
			seenTrue = true
		} else {
			seenFalse = true
		}
	}
	if !seenTrue || !seenFalse {
		t.Fatalf("PairOrder did not alternate: true=%v false=%v", seenTrue, seenFalse)
	}
	g := Grader{Target: "demo", Questions: []Question{{ID: "Q1", Text: "Accurate?"}}}
	c := Case{ID: "c1", Body: "TASK", Gold: "GOLD"}
	pp := PairPrompt(g, c, "ONE", "TWO", []string{"a.go"}, strings.Repeat("Z", maxJudgeDiffBytes+500))
	if !strings.HasPrefix(pp, "# zn eval: pairwise judge\n") {
		t.Fatalf("bad header: %.80s", pp)
	}
	for _, bad := range []string{"pass", "fail", "side a", "side b"} {
		if strings.Contains(strings.ToLower(pp), bad) {
			t.Fatalf("PairPrompt contains forbidden word %q", bad)
		}
	}
	if strings.Count(pp, "Z") > maxJudgeDiffBytes {
		t.Fatalf("diff was not capped: %d", strings.Count(pp, "Z"))
	}
	pick, reason, err := ParsePair("notes\nBetter: 2 | clearer\n")
	if err != nil || pick != "2" || reason != "clearer" {
		t.Fatalf("ParsePair=(%q,%q,%v)", pick, reason, err)
	}
	for _, bad := range []string{"", "Better: 3 | x", "Better: 1 | ", "Better: 1 | a\nBetter: 2 | b"} {
		if _, _, err := ParsePair(bad); err == nil {
			t.Fatalf("ParsePair accepted %q", bad)
		}
	}
	w, l, ti, nj := TallyPairs([]PairRecord{
		{Status: "ok", Winner: "a"},
		{Status: "ok", Winner: "b"},
		{Status: "ok", Winner: "tie"},
		{Status: "error"},
	})
	if w != 1 || l != 1 || ti != 1 || nj != 1 {
		t.Fatalf("TallyPairs=(%d,%d,%d,%d), want 1,1,1,1", w, l, ti, nj)
	}
}

func TestRuleC11_JudgePairsWorkspaceAndErrors(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	work := t.TempDir()
	initTinyRepo(t, root)
	s := Suite{
		Target: "demo",
		Grader: Grader{Target: "demo", Questions: []Question{{ID: "Q1", Text: "Good?"}}},
	}
	judge := guardutil.Spec{CLI: "claude", Runtime: "claude-cli", Model: "claude-fable-5-2", Effort: "high"}
	driveJSON := func(answer string) modelstep.Driven {
		b, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"id": "m1", "content": []any{map[string]any{"type": "text", "text": answer}}}})
		r, _ := json.Marshal(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": answer})
		return modelstep.Driven{Outcome: "ok", Prose: string(b) + "\n" + string(r) + "\n", Attempts: []modelstep.Attempt{{Tokens: 10}}}
	}
	var gotCwd string
	r := &Runner{
		RepoRoot: root,
		WorkRoot: work,
		Parallel: 1,
		Drive: func(_ context.Context, req modelstep.DriveRequest) modelstep.Driven {
			gotCwd = req.Cwd
			if strings.Contains(req.Prompt, "UNPARSED") {
				return driveJSON("no better line")
			}
			return driveJSON("Better: 1 | first wins")
		},
	}
	pairs := []PairInput{
		{Case: Case{ID: "c1", Body: "T", Gold: "G"}, Trial: 1, A: TrialOutput{Answer: "A1"}, B: TrialOutput{Answer: "B1"}},
		{Case: Case{ID: "c2", Body: "UNPARSED", Gold: "G"}, Trial: 1, A: TrialOutput{Answer: "A2"}, B: TrialOutput{Answer: "B2"}},
		{Case: Case{ID: "c3", Body: "T", Gold: "G"}, Trial: 1, A: TrialOutput{Answer: ""}, B: TrialOutput{Answer: "B3"}},
	}
	recs, err := r.JudgePairs(context.Background(), s, pairs, judge, "s1")
	if err != nil {
		t.Fatalf("JudgePairs failed: %v", err)
	}
	if !strings.HasPrefix(gotCwd, work+string(os.PathSeparator)) {
		t.Fatalf("pair workspace %q not under work root %q", gotCwd, work)
	}
	if recs[0].Status != "ok" || recs[0].Winner != recs[0].First {
		t.Fatalf("pair 0=%+v", recs[0])
	}
	if recs[1].Status != "error" || !strings.Contains(recs[1].Error, "Better") {
		t.Fatalf("pair 1=%+v", recs[1])
	}
	if recs[2].Status != "error" || recs[2].Error != "no answer from side a" {
		t.Fatalf("pair 2=%+v", recs[2])
	}
	// Tripwire wraps ErrRepositoryChanged.
	r.Drive = func(_ context.Context, req modelstep.DriveRequest) modelstep.Driven {
		_ = os.WriteFile(filepath.Join(root, "dirty.txt"), []byte("x"), 0o644)
		return driveJSON("Better: 1 | ok")
	}
	_, err = r.JudgePairs(context.Background(), s, pairs[:1], judge, "s1")
	if !errors.Is(err, ErrRepositoryChanged) || !strings.Contains(err.Error(), "pair c1 trial 1") {
		t.Fatalf("expected ErrRepositoryChanged naming pair, got %v", err)
	}
}

func initTinyRepo(t *testing.T, dir string) {
	t.Helper()
	if _, err := runGitOK(context.Background(), dir, os.Environ(), "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGitOK(context.Background(), dir, os.Environ(), "config", "user.name", "t"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGitOK(context.Background(), dir, os.Environ(), "config", "user.email", "t@example.invalid"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runGitOK(context.Background(), dir, os.Environ(), "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGitOK(context.Background(), dir, os.Environ(), "commit", "-q", "-m", "init"); err != nil {
		t.Fatal(err)
	}
}
