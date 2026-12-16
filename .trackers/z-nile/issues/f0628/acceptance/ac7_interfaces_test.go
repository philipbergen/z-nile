package f0628_acceptance_test

// AC7: the stable interfaces f0629 and c0534 cite compile with the documented signatures; the calibration record
// round-trips through Render and ParseCalibration and Stale names each change; RemoveSection, WithoutLessons, With and
// RevisionEntries behave as the design says over values; Runner.Keep sees each trial once with its answer, Measure is
// RunCases plus Summarize, a removal entry leaves the file out of the clone, JudgePairs judges blind in PairOrder and
// wraps ErrRepositoryChanged; ReadReport refuses both new schemas. A probe test file is compiled into
// z-nile/go/internal/eval through a go -overlay map in a temporary folder; the repository is never written.

import (
	"os"
	"testing"
)

const interfacesProbe = `package eval_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/eval"
	"znile/internal/modelstep"
)

var (
	_ func(string) string                                                                                 = eval.CalibrationPath
	_ func(string, string, string) (eval.Calibration, error)                                              = eval.ParseCalibration
	_ func(eval.Calibration) string                                                                       = eval.Calibration.Render
	_ func(eval.Calibration) int                                                                          = eval.Calibration.Agreement
	_ func(string, string) (*eval.Calibration, error)                                                     = eval.ReadCalibration
	_ func(eval.Calibration, string, string, eval.Revision) []string                                      = eval.Stale
	_ func(string, *eval.Calibration, error, string, string, eval.Revision) string                        = eval.CalibrationLine
	_ func(string, string, int) string                                                                    = eval.CalibrationOrder
	_ func(eval.Revision) []eval.LockEntry                                                                = eval.RevisionEntries
	_ func(eval.Revision, string, []byte) eval.Revision                                                    = eval.Revision.With
	_ func(eval.Revision, string) (eval.Revision, string, error)                                          = eval.RemoveSection
	_ func(eval.Revision, eval.Grader) (eval.Revision, []string, error)                                   = eval.WithoutLessons
	_ func(*eval.Runner, context.Context, eval.Suite, []eval.Case, eval.Revision, guardutil.Spec, int) (eval.Measured, error) = (*eval.Runner).Measure
	_ func(eval.Measured) *float64                                                                        = eval.Measured.PassRate
	_ func(eval.Measured) *float64                                                                        = eval.Measured.Spread
	_ func(eval.Measured) int                                                                             = eval.Measured.Tokens
	_ func(eval.Measured) int                                                                             = eval.Measured.SubjectTokens
	_ func(eval.Measured) int                                                                             = eval.Measured.JudgeTokens
	_ func(eval.Measured) float64                                                                         = eval.Measured.SubjectWall
	_ func(eval.Measured) float64                                                                         = eval.Measured.JudgeWall
	_ func(eval.Measured) float64                                                                         = eval.Measured.Wall
	_ func(string, string, int) bool                                                                      = eval.PairOrder
	_ func(eval.Grader, eval.Case, string, string, []string, string) string                               = eval.PairPrompt
	_ func(string) (string, string, error)                                                                = eval.ParsePair
	_ func(*eval.Runner, context.Context, eval.Suite, []eval.PairInput, guardutil.Spec, string) ([]eval.PairRecord, error) = (*eval.Runner).JudgePairs
	_ func([]eval.PairRecord) (int, int, int, int)                                                        = eval.TallyPairs
	_ string                                                                                              = eval.CalibrationFormat
)

// the documented fields, by name
var (
	_ = eval.TrialOutput{Record: eval.TrialRecord{}, Answer: "", Changed: []string{}, Diff: ""}
	_ = eval.Measured{Model: "", Trials: 0, Records: []eval.TrialRecord{}, Result: eval.ModelResult{}}
	_ = eval.CalibrationRow{N: 1, Case: "", Trial: 1, Owner: "PASS", Grader: "PASS", Failed: []string{}}
	_ = eval.Calibration{Target: "", Date: "", Stamp: "", Split: "", Seed: "", Subject: "", Judge: "", Grader: "", Revision: []eval.LockEntry{}, Rows: []eval.CalibrationRow{}}
	_ = eval.PairInput{Case: eval.Case{}, Trial: 1, A: eval.TrialOutput{}, B: eval.TrialOutput{}}
	_ = eval.PairRecord{Case: "", Trial: 1, First: "a", Winner: "b", Reason: "", Status: "ok", Error: "", Tokens: 0, Wall: 0}
	_ = eval.Runner{Keep: func(eval.TrialOutput) {}}
)

func line(v any) string { b, _ := json.Marshal(v); return string(b) }

func turn(text string) string {
	return line(map[string]any{"type": "assistant", "message": map[string]any{"id": "m1", "content": []any{map[string]any{"type": "text", "text": text}}}})
}

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func firstByte(s string) byte { h := sha256.Sum256([]byte(s)); return h[0] }

const skill = "# Demo\n\n## Keep\nK\n\x60\x60\x60md\n## Fenced\n\x60\x60\x60\n## Drop\nD\n### Sub\nS\n## After\nA\n"

func TestF0628ProbePure(t *testing.T) {
	if eval.CalibrationPath("zz-review") != "z-nile/evals/zz-review.calibration.md" || eval.CalibrationFormat != "zn-eval-calibration/1" {
		t.Fatalf("CalibrationPath %q", eval.CalibrationPath("zz-review"))
	}
	// RemoveSection: one heading outside fences, to the next heading of the same or a higher level
	rev := eval.Revision{"s/SKILL.md": []byte(skill), "s/lessons/a.md": []byte("## Drop\nL\n"), "s/notes.txt": []byte("x")}
	out, path, err := eval.RemoveSection(rev, "## Drop  ")
	if err != nil || path != "s/SKILL.md" || string(out["s/SKILL.md"]) != strings.Replace(skill, "## Drop\nD\n### Sub\nS\n", "", 1) {
		t.Fatalf("RemoveSection: %q %q %v", out["s/SKILL.md"], path, err)
	}
	if string(rev["s/SKILL.md"]) != skill || string(out["s/lessons/a.md"]) != "## Drop\nL\n" {
		t.Fatal("RemoveSection changed its input or a lesson")
	}
	if _, _, err := eval.RemoveSection(rev, "## Fenced"); err == nil {
		t.Fatal("a heading inside a fence was removed")
	}
	dup := rev.With("s/more.md", []byte("## Keep\nM\n"))
	if _, _, err := eval.RemoveSection(dup, "## Keep"); err == nil || !strings.Contains(err.Error(), "s/SKILL.md:3") || !strings.Contains(err.Error(), "s/more.md:1") {
		t.Fatalf("a repeated heading: %v", err)
	}
	if _, ok := rev["s/more.md"]; ok {
		t.Fatal("With changed its receiver")
	}
	// WithoutLessons: every lesson gone and the folder's removal entry added
	g := eval.Grader{Target: "demo", Kind: "skill", Instructions: []string{"s"}}
	off, removed, err := eval.WithoutLessons(rev, g)
	if err != nil || strings.Join(removed, " ") != "s/lessons/a.md s/lessons/" {
		t.Fatalf("WithoutLessons %v %v", removed, err)
	}
	if v, ok := off["s/lessons/"]; !ok || v != nil {
		t.Fatalf("no removal entry for the lessons folder: %v", off)
	}
	if _, ok := off["s/lessons/a.md"]; ok || string(off["s/SKILL.md"]) != skill {
		t.Fatalf("WithoutLessons kept a lesson or changed SKILL.md: %v", off)
	}
	if _, _, err := eval.WithoutLessons(eval.Revision{"s/SKILL.md": []byte(skill)}, g); err == nil {
		t.Fatal("WithoutLessons of a skill with no lessons")
	}
	// RevisionEntries leaves removal keys (ending in "/") out and sorts
	es := eval.RevisionEntries(off)
	if len(es) != 2 || es[0].Path != "s/SKILL.md" || es[1].Path != "s/notes.txt" || es[0].SHA256 != sum(skill) {
		t.Fatalf("RevisionEntries %+v", es)
	}
	// an empty file is a file, nil or not: only a key ending in "/" removes (review 001 F9)
	emp := eval.RevisionEntries(eval.Revision{"s/a.md": []byte{}, "s/b.md": nil})
	if len(emp) != 2 || emp[0].SHA256 != sum("") || emp[1].SHA256 != sum("") {
		t.Fatalf("empty files in RevisionEntries: %+v", emp)
	}
	// a section that is the whole file leaves the file, empty
	whole, _, err := eval.RemoveSection(eval.Revision{"s/one.md": []byte("# Only\nX\n")}, "# Only")
	if err != nil {
		t.Fatalf("whole-file section: %v", err)
	}
	if _, ok := whole["s/one.md"]; !ok || len(whole["s/one.md"]) != 0 || len(eval.RevisionEntries(whole)) != 1 {
		t.Fatalf("a whole-file section did not leave an empty file: %q", whole)
	}
	// the record: Render and ParseCalibration agree, Agreement counts, Stale names changes in order
	c := eval.Calibration{Target: "demo", Date: "2026-12-20", Stamp: "20261220-101500", Split: "cases", Seed: "s1",
		Subject: "claude-opus-5-5-high", Judge: "claude-fable-5-2-high", Grader: strings.Repeat("a", 64), Revision: eval.RevisionEntries(rev)}
	for i := 1; i <= 10; i++ {
		row := eval.CalibrationRow{N: i, Case: "c1-catch", Trial: i, Owner: "PASS", Grader: "PASS", Failed: nil}
		if i == 3 {
			row.Grader, row.Failed = "FAIL", []string{"D1", "Q2"}
		}
		if i == 4 {
			row.Grader, row.Failed = "FAIL", []string{"verdict", "expect"} // f0529's built-in check ids (review 001 F2)
		}
		c.Rows = append(c.Rows, row)
	}
	text := c.Render()
	if !strings.HasPrefix(text, "# Calibration: demo\n\n- format: zn-eval-calibration/1\n- date: 2026-12-20\n") ||
		!strings.Contains(text, "- agreement: 8/10\n") || !strings.Contains(text, "| 3 | c1-catch | 3 | PASS | FAIL | D1,Q2 |\n") ||
		!strings.Contains(text, "| 4 | c1-catch | 4 | PASS | FAIL | verdict,expect |\n") ||
		!strings.Contains(text, "| 1 | c1-catch | 1 | PASS | PASS | - |\n") {
		t.Fatalf("Render:\n%s", text)
	}
	back, err := eval.ParseCalibration(text, "demo", "z-nile/evals/demo.calibration.md")
	if err != nil || back.Render() != text || back.Agreement() != 8 {
		t.Fatalf("ParseCalibration: %v", err)
	}
	if _, err := eval.ParseCalibration(strings.Replace(text, "- seed: s1\n", "- seed: s1 \n", 1), "demo", "p.md"); err == nil || !strings.Contains(err.Error(), "p.md") {
		t.Fatalf("a trailing space: %v", err)
	}
	if _, err := eval.ParseCalibration(text, "other", "p.md"); err == nil {
		t.Fatal("another target's record parsed")
	}
	if s := eval.Stale(back, strings.Repeat("a", 64), "claude-fable-5-2-high", rev); len(s) != 0 {
		t.Fatalf("Stale of an unchanged record: %v", s)
	}
	now := rev.With("s/SKILL.md", []byte("changed")).With("s/new.md", []byte("n"))
	delete(now, "s/notes.txt")
	got := strings.Join(eval.Stale(back, strings.Repeat("b", 64), "gemini-4-carbon-high", now), "; ")
	if got != "grader.md changed; judge claude-fable-5-2-high -> gemini-4-carbon-high; s/SKILL.md changed; s/new.md added; s/notes.txt removed" {
		t.Fatalf("Stale: %s", got)
	}
	if l := eval.CalibrationLine("m", &back, nil, strings.Repeat("a", 64), "claude-fable-5-2-high", rev); l != "eval: m: judge calibrated: 80% agreement with the owner (8/10, 2026-12-20)" {
		t.Fatalf("CalibrationLine fresh: %q", l)
	}
	if l := eval.CalibrationLine("m", nil, nil, "", "", rev); l != "eval: m: judge not calibrated (no calibration record)" {
		t.Fatalf("CalibrationLine none: %q", l)
	}
	if eval.CalibrationOrder("s1", "c1-catch", 2) != sum("s1\nc1-catch\n2") {
		t.Fatal("CalibrationOrder is not the SHA-256 of seed, case and trial")
	}
	// pairs
	first := 0
	for i := 1; i <= 64; i++ {
		if eval.PairOrder("s1", "c1-catch", i) {
			first++
		}
		if eval.PairOrder("s1", "c1-catch", i) != (firstByte("s1\nc1-catch\n"+strconv.Itoa(i))%2 == 0) {
			t.Fatalf("PairOrder(%d) is not the parity of the first byte", i)
		}
	}
	if first == 0 || first == 64 {
		t.Fatalf("PairOrder put side a first in %d of 64 pairs", first)
	}
	for in, want := range map[string]string{"Better: 1 | clearer\n": "1|clearer", "noise\nBetter: tie | alike": "tie|alike", "Better: 2 | b": "2|b"} {
		p, r, err := eval.ParsePair(in)
		if err != nil || p+"|"+r != want {
			t.Fatalf("ParsePair(%q) = %q %q %v", in, p, r, err)
		}
	}
	for _, in := range []string{"", "Better: 3 | x", "Better: 1 |", "Better: 1 | a\nBetter: 2 | b", "better: 1 | x"} {
		if _, _, err := eval.ParsePair(in); err == nil {
			t.Fatalf("ParsePair(%q) took it", in)
		}
	}
	w, l, ti, nj := eval.TallyPairs([]eval.PairRecord{{Winner: "a", Status: "ok"}, {Winner: "b", Status: "ok"}, {Winner: "b", Status: "ok"},
		{Winner: "tie", Status: "ok"}, {Status: "error"}})
	if w != 1 || l != 2 || ti != 1 || nj != 1 {
		t.Fatalf("TallyPairs %d %d %d %d", w, l, ti, nj)
	}
	gq := eval.Grader{Target: "demo", Questions: []eval.Question{{ID: "Q1", Text: "Is it right?"}}}
	pp := eval.PairPrompt(gq, eval.Case{ID: "c1", Body: "THE TASK", Gold: "THE GOLD"}, "ONE", "TWO", []string{"a.txt"}, strings.Repeat("d", 20000))
	if !strings.HasPrefix(pp, "# zn eval: pairwise judge\n") || !strings.Contains(pp, "THE TASK") || !strings.Contains(pp, "THE GOLD") ||
		!strings.Contains(pp, "Is it right?") || !strings.Contains(pp, "## Output 1\nONE") || !strings.Contains(pp, "## Output 2\nTWO") ||
		!strings.Contains(pp, "Better: tie | ") || strings.Count(pp, "d") > 16384+200 {
		t.Fatalf("PairPrompt:\n%.2000s", pp)
	}
	// the prompt's own words hold no grade word or side name, letter case ignored; copied texts are kept as they are
	// (review 002 F5: real reviews say pass and fail)
	for _, w := range []string{"pass", "fail", "side a", "side b"} {
		if strings.Contains(strings.ToLower(pp), w) {
			t.Fatalf("PairPrompt's own words hold %q:\n%.2000s", w, pp)
		}
	}
	pr := eval.PairPrompt(gq, eval.Case{ID: "c1", Body: "THE TASK", Gold: "THE GOLD"}, "Q1: PASS, side a fails", "Q1: FAIL", []string{"a.txt"}, "")
	if !strings.Contains(pr, "## Output 1\nQ1: PASS, side a fails") || !strings.Contains(pr, "## Output 2\nQ1: FAIL") {
		t.Fatalf("PairPrompt changed an output it copies:\n%.2000s", pr)
	}
	// ReadReport takes neither new schema
	for _, schema := range []string{"zn-eval-ablate/1", "zn-eval-ab/1"} {
		if _, err := eval.ReadReport([]byte("{\"schema\": \"" + schema + "\", \"target\": \"demo\"}")); err == nil {
			t.Fatalf("ReadReport took %s", schema)
		}
	}
}

func TestF0628ProbeMeasureKeepJudgePairs(t *testing.T) {
	root, work := os.Getenv("F0628_FX_ROOT"), os.Getenv("F0628_FX_WORK")
	s, err := eval.LoadSuite(context.Background(), root, "demo", os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	wt, err := eval.WorkingTree(root, s.Grader)
	if err != nil {
		t.Fatal(err)
	}
	wt = wt.With("z-nile/skills/zz-demo/empty.md", nil)
	off, _, err := eval.WithoutLessons(wt, s.Grader)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := guardutil.WalkLayers(root, ".")
	if err != nil {
		t.Fatal(err)
	}
	subject, err := eval.SubjectSpec(ls, "claude", s.Grader, "")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var lessonsSeen []string
	var pairPrompts []string
	drive := func(_ context.Context, req modelstep.DriveRequest) modelstep.Driven {
		answer := "- Q1: PASS | ok\n- Q2: PASS | ok"
		switch {
		case strings.HasPrefix(req.Prompt, "# zn eval: subject\n"):
			if fi, err := os.Stat(filepath.Join(req.Cwd, "z-nile", "skills", "zz-demo", "empty.md")); err != nil || fi.Size() != 0 {
				t.Errorf("an empty instruction file (nil in the revision) is not an empty file in the clone: %v", err)
			}
			ents, _ := os.ReadDir(filepath.Join(req.Cwd, "z-nile", "skills", "zz-demo", "lessons"))
			names := []string{}
			for _, e := range ents {
				names = append(names, e.Name())
			}
			mu.Lock()
			lessonsSeen = append(lessonsSeen, strings.Join(names, ","))
			mu.Unlock()
			answer = "### F1 [high] a.txt gains two ANSWER-" + strconv.Itoa(len(names)) + "\nVerdict: changes"
		case strings.HasPrefix(req.Prompt, "# zn eval: pairwise judge\n"):
			mu.Lock()
			pairPrompts = append(pairPrompts, req.Prompt)
			mu.Unlock()
			if !strings.HasPrefix(req.Cwd, work+"/") {
				t.Errorf("a pair judge ran in %s, outside the work root", req.Cwd)
			}
			o1 := req.Prompt[strings.Index(req.Prompt, "## Output 1\n"):strings.Index(req.Prompt, "## Output 2\n")]
			answer = "Better: 2 | the other"
			if strings.Contains(o1, "ANSWER-0") {
				answer = "Better: 1 | no lessons"
			}
		}
		res := line(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": answer})
		return modelstep.Driven{Outcome: "ok", Model: req.Spec.Model, Prose: turn(answer) + "\n" + res + "\n", Attempts: []modelstep.Attempt{{Tokens: 15}}}
	}
	var kept []eval.TrialOutput
	r := &eval.Runner{RepoRoot: root, WorkRoot: work, Layers: ls, Settings: guardutil.SettingsOf(ls), JudgePool: []string{"claude"},
		Environ: os.Environ(), Parallel: 2, Drive: drive, Usable: func(string) bool { return true },
		Keep: func(o eval.TrialOutput) { kept = append(kept, o) }}
	m, err := r.Measure(context.Background(), s, s.Cases[:1], wt, subject, 2)
	if err != nil {
		t.Fatal(err)
	}
	if m.Model != "claude-opus-5-5-high" || m.Trials != 2 || len(m.Records) != 2 || *m.PassRate() != 1 || *m.Spread() != 0 || m.Tokens() != 60 ||
		m.SubjectTokens() != 30 || m.JudgeTokens() != 30 || m.Wall() < 0 || m.SubjectWall() < 0 || m.JudgeWall() < 0 {
		t.Fatalf("Measure %+v", m)
	}
	want := eval.Summarize(m.Records, "claude-opus-5-5-high", 2)
	a, _ := json.Marshal(want)
	b, _ := json.Marshal(m.Result)
	if string(a) != string(b) {
		t.Fatalf("Measure's result is not Summarize of its records:\n%s\n%s", a, b)
	}
	if len(kept) != 2 || kept[0].Answer == "" || !strings.Contains(kept[0].Answer, "ANSWER-") || len(kept[0].Changed) == 0 || !strings.Contains(kept[0].Diff, "a.txt") ||
		kept[0].Record.Case != "c1-catch" {
		t.Fatalf("Keep saw %+v", kept)
	}
	sideA := kept
	kept = nil
	mo, err := r.Measure(context.Background(), s, s.Cases[:1], off, subject, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 2 || len(mo.Records) != 2 {
		t.Fatalf("Keep on the second side saw %d", len(kept))
	}
	for i, l := range lessonsSeen {
		if i >= 2 && l != "" {
			t.Fatalf("a lessons-off clone held lessons %q", l)
		}
		if i < 2 && l == "" {
			t.Fatal("a working-tree clone held no lessons")
		}
	}
	byTrial := func(outs []eval.TrialOutput, n int) eval.TrialOutput {
		for _, o := range outs {
			if o.Record.Trial == n {
				return o
			}
		}
		t.Fatalf("no trial %d", n)
		return eval.TrialOutput{}
	}
	pairs := []eval.PairInput{{Case: s.Cases[0], Trial: 1, A: byTrial(sideA, 1), B: byTrial(kept, 1)}, {Case: s.Cases[0], Trial: 2, A: byTrial(sideA, 2), B: byTrial(kept, 2)}}
	judge := subject
	recs, err := r.JudgePairs(context.Background(), s, pairs, judge, "s1")
	if err != nil || len(recs) != 2 {
		t.Fatalf("JudgePairs %v %v", recs, err)
	}
	for i, rec := range recs {
		wantFirst := "b"
		if eval.PairOrder("s1", "c1-catch", i+1) {
			wantFirst = "a"
		}
		if rec.Case != "c1-catch" || rec.Trial != i+1 || rec.First != wantFirst || rec.Winner != "b" || rec.Status != "ok" || rec.Tokens != 15 {
			t.Fatalf("pair %d: %+v (the lessons-off side b must win whichever way it was shown)", i, rec)
		}
	}
	for _, p := range pairPrompts {
		if strings.Contains(p, root) || strings.Contains(p, "side a") || strings.Contains(p, "PASS") {
			t.Fatalf("a pair prompt is not blind:\n%s", p)
		}
	}
	if ents, _ := os.ReadDir(work); len(ents) != 1 {
		t.Fatalf("JudgePairs left %d entries in the work root, want the mark only", len(ents))
	}
	// a pair judge that changes the checkout ends JudgePairs with ErrRepositoryChanged
	r.Drive = func(ctx context.Context, req modelstep.DriveRequest) modelstep.Driven {
		_ = os.WriteFile(filepath.Join(root, "tripped-by-probe.txt"), []byte("x\n"), 0o644)
		return drive(ctx, req)
	}
	_, err = r.JudgePairs(context.Background(), s, pairs[:1], judge, "s1")
	_ = os.Remove(filepath.Join(root, "tripped-by-probe.txt"))
	if !errors.Is(err, eval.ErrRepositoryChanged) {
		t.Fatalf("JudgePairs after a checkout change: %v, want ErrRepositoryChanged", err)
	}
}
`

func TestF0628AC7_StableSignaturesAndPureRules(t *testing.T) {
	bin := probeBinary(t, "internal/eval", "zz_f0628_interfaces_probe_test.go", interfacesProbe)
	runProbe(t, bin, t.TempDir(), "^TestF0628ProbePure$")
}

func TestF0628AC7_MeasureKeepJudgePairs(t *testing.T) {
	f := newFixture(t)
	bin := probeBinary(t, "internal/eval", "zz_f0628_interfaces_probe_test.go", interfacesProbe)
	cwd := t.TempDir()
	runProbe(t, bin, cwd, "^TestF0628ProbeMeasureKeepJudgePairs$", "F0628_FX_ROOT="+f.Root, "F0628_FX_WORK="+f.Work)
	if ents, _ := os.ReadDir(cwd); len(ents) != 0 {
		t.Fatalf("the probe wrote %d entries in its working folder", len(ents))
	}
	if st := f.status(f.Root); st != "" {
		t.Fatalf("the probe changed the fixture checkout:\n%s", st)
	}
}
