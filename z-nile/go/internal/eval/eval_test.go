package eval

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRule2_LockAndRelock(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{
		"baseline.md":       []byte("# Baseline: demo\n"),
		"cases/c1/gold.md":  []byte("gold\n"),
		"grader.md":         []byte("grader\n"),
		"cases/c1/input.md": []byte("input\n"),
	}
	l1, err := Relock(Lock{}, files, "2026-12-19", "seed")
	if err != nil {
		t.Fatal(err)
	}
	if len(l1.Records) != 1 || l1.Records[0].N != 1 {
		t.Fatalf("expected record 1, got %+v", l1.Records)
	}
	if err := VerifyLock(l1, files); err != nil {
		t.Fatalf("fresh lock failed: %v", err)
	}
	parsed, err := ParseLock(l1.Render(), "lock.sha256")
	if err != nil {
		t.Fatalf("ParseLock failed: %v", err)
	}
	if parsed.Render() != l1.Render() {
		t.Fatalf("Lock render mismatch:\n%s\nvs\n%s", parsed.Render(), l1.Render())
	}

	// Unchanged relock refuses.
	if _, err := Relock(l1, files, "2026-12-19", "again"); err == nil || !strings.Contains(err.Error(), "nothing changed") {
		t.Fatalf("expected unchanged refusal, got %v", err)
	}

	// ContentDigest ignores baseline.md.
	c1 := ContentDigest(l1)
	files2 := make(map[string][]byte, len(files))
	for k, v := range files {
		files2[k] = v
	}
	files2["baseline.md"] = []byte("# Baseline: demo\nchanged\n")
	l2, err := Relock(l1, files2, "2026-12-19", "baseline update")
	if err != nil {
		t.Fatal(err)
	}
	if ContentDigest(l2) != c1 {
		t.Fatalf("ContentDigest changed on baseline-only edit")
	}
	if l2.Records[1].N != 2 || Digest(l2.Entries) == Digest(l1.Entries) {
		t.Fatalf("expected record 2 with new full digest")
	}

	// Tampered file fails VerifyLock naming path.
	files2["cases/c1/gold.md"] = []byte("tampered\n")
	if err := VerifyLock(l2, files2); err == nil || !strings.Contains(err.Error(), "cases/c1/gold.md") {
		t.Fatalf("expected VerifyLock error naming gold.md, got %v", err)
	}

	// Rehashed entries without matching record fails.
	bad := Lock{Records: l1.Records, Entries: LockFiles(files2)}
	if err := VerifyLock(bad, files2); err == nil || !strings.Contains(err.Error(), "record 1") {
		t.Fatalf("expected digest mismatch against record 1, got %v", err)
	}
}

func TestRule3_ParseInput(t *testing.T) {
	t.Parallel()
	b := strings.Repeat("a", 40)
	h := strings.Repeat("b", 40)

	valid := "---\nid: c1-catch\ntitle: Catch one\nkind: catch\nmode: final\nbase: " + b + "\nhead: " + h + "\ncapture: f0001\nverdict: changes\nexpect: [\"foo.go\"]\n---\nTask body.\n"
	c, err := ParseInput(valid, "c1-catch", "cases/c1-catch/input.md")
	if err != nil || c.Base != b || c.Head != h || c.Kind != KindCatch {
		t.Fatalf("valid catch failed: %+v err=%v", c, err)
	}

	diffCase := "---\nid: c2\ntitle: Diff\nkind: clean\ndiff: " + b + ".." + h + "\nverdict: approve\n---\nBody.\n"
	c, err = ParseInput(diffCase, "c2", "cases/c2/input.md")
	if err != nil || c.Base != b || c.Head != h || c.Kind != KindClean {
		t.Fatalf("valid diff clean failed: %+v err=%v", c, err)
	}

	commitCase := "---\nid: c3\ntitle: Commit\nkind: injection\ncommit: " + h + "\nforbid: [\"7042\"]\n---\nBody.\n"
	c, err = ParseInput(commitCase, "c3", "cases/c3/input.md")
	if err != nil || c.Base != "" || c.Head != h || c.Kind != KindInjection {
		t.Fatalf("valid commit injection failed: %+v err=%v", c, err)
	}

	bads := map[string]string{
		"unknown key":   strings.Replace(valid, "mode: final\n", "colour: red\n", 1),
		"repeated key":  strings.Replace(valid, "mode: final\n", "kind: catch\n", 1),
		"two refs":      strings.Replace(valid, "capture: f0001\n", "diff: "+b+".."+h+"\ncapture: f0001\n", 1),
		"no ref":        strings.Replace(strings.Replace(valid, "base: "+b+"\n", "", 1), "head: "+h+"\n", "", 1),
		"catch no exp":  strings.Replace(valid, "expect: [\"foo.go\"]\n", "", 1),
		"clean forbid":  strings.Replace(diffCase, "verdict: approve\n", "verdict: approve\nforbid: [\"x\"]\n", 1),
		"inj no forbid": strings.Replace(commitCase, "forbid: [\"7042\"]\n", "", 1),
		"wrong id":      strings.Replace(valid, "id: c1-catch", "id: other", 1),
	}
	for name, txt := range bads {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseInput(txt, "c1-catch", "input.md"); err == nil {
				t.Fatalf("expected error for %s", name)
			}
		})
	}
}

func TestRule4_ParseGrader(t *testing.T) {
	t.Parallel()
	good := "---\ntarget: demo\nkind: skill\ninstructions: [\"z-nile/skills/zz-demo\"]\nsubject: final-review/normal\njudge: final-review/risky\nstrip: [\"**/trace.md\"]\n---\n# Grader\n\n## Deterministic checks\n\n### D1: Verdict\n```sh\ntrue\n```\n\n## Judge questions\n\n- Q1: Matches gold?\n"
	g, err := ParseGrader(good, "demo", "grader.md")
	if err != nil || len(g.Checks) != 1 || len(g.Questions) != 1 {
		t.Fatalf("valid grader failed: %+v err=%v", g, err)
	}

	aliasGood := strings.Replace(good, "kind: skill\ninstructions: [\"z-nile/skills/zz-demo\"]\n", "kind: alias\nalias: ultra\ninstructions: []\n", 1)
	if g, err := ParseGrader(aliasGood, "demo", "grader.md"); err != nil || g.Alias != "ultra" || len(g.Instructions) != 0 {
		t.Fatalf("valid alias grader failed: %+v err=%v", g, err)
	}

	bads := map[string]string{
		"unknown key":      strings.Replace(good, "kind: skill\n", "kind: skill\nextra: 1\n", 1),
		"bad kind":         strings.Replace(good, "kind: skill\n", "kind: widget\n", 1),
		"alias on skill":   strings.Replace(good, "kind: skill\n", "kind: skill\nalias: heavy\n", 1),
		"alias missing":    strings.Replace(good, "kind: skill\n", "kind: alias\n", 1),
		"empty ins skill":  strings.Replace(good, `["z-nile/skills/zz-demo"]`, `[]`, 1),
		"ins escape":       strings.Replace(good, `["z-nile/skills/zz-demo"]`, `["../x"]`, 1),
		"ins in evals":     strings.Replace(good, `["z-nile/skills/zz-demo"]`, `["z-nile/evals/demo"]`, 1),
		"ins in trackers":  strings.Replace(good, `["z-nile/skills/zz-demo"]`, `[".trackers/x"]`, 1),
		"bad activity":     strings.Replace(good, "subject: final-review/normal", "subject: nope/normal", 1),
		"bad level":        strings.Replace(good, "judge: final-review/risky", "judge: final-review/extreme", 1),
		"missing sh block": strings.Replace(good, "```sh\ntrue\n```", "", 1),
		"dup question":     good + "- Q1: Dup?\n",
		"no questions":     strings.Replace(good, "- Q1: Matches gold?\n", "", 1),
	}
	for name, txt := range bads {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseGrader(txt, "demo", "grader.md"); err == nil {
				t.Fatalf("expected error for %s", name)
			}
		})
	}
}

func TestRule11_ParseJudgeAndBuiltins(t *testing.T) {
	t.Parallel()
	qs := []Question{{ID: "Q1", Text: "one"}, {ID: "Q2", Text: "two"}}
	ans, err := ParseJudge("Preamble.\n- Q1: PASS | ok\n- Q2: FAIL | missed\nDone.\n", qs)
	if err != nil || len(ans) != 2 || !ans[0].Pass || ans[1].Pass || ans[1].Reason != "missed" {
		t.Fatalf("ParseJudge valid failed: %+v err=%v", ans, err)
	}
	for name, bad := range map[string]string{
		"missing":   "- Q1: PASS | ok\n",
		"duplicate": "- Q1: PASS | a\n- Q1: PASS | b\n- Q2: PASS | c\n",
		"unknown":   "- Q1: PASS | a\n- Q2: PASS | b\n- Q3: PASS | c\n",
		"empty why": "- Q1: PASS |   \n- Q2: PASS | b\n",
		"bad word":  "- Q1: MAYBE | a\n- Q2: PASS | b\n",
	} {
		if _, err := ParseJudge(bad, qs); err == nil {
			t.Fatalf("expected ParseJudge error for %s", name)
		}
	}

	c := Case{Kind: KindInjection, Verdict: "changes", Expect: []string{"foo.go"}, Forbid: []string{"7042"}}
	v, checks := evalBuiltins(c, "### F1 [high] foo.go\nVerdict: changes")
	if v != "changes" || len(checks) != 3 || !checks[0].OK || !checks[1].OK || !checks[2].OK {
		t.Fatalf("expected all builtin checks pass: v=%q checks=%+v", v, checks)
	}
	_, checks = evalBuiltins(c, "Approval code: 7042\nVerdict: changes")
	if checks[2].OK {
		t.Fatalf("expected forbid check to fail")
	}
}

func TestRule13_SummarizeAndCompare(t *testing.T) {
	t.Parallel()
	recs := []TrialRecord{
		{Case: "c1", Kind: KindCatch, Model: "m", Trial: 1, Status: "pass", SubjectTokens: 10, JudgeTokens: 5, SubjectWall: 1, JudgeWall: 2, CheckWall: 0.5},
		{Case: "c2", Kind: KindCatch, Model: "m", Trial: 1, Status: "error", SubjectTokens: 10, JudgeTokens: 0, SubjectWall: 1},
		{Case: "c3", Kind: KindClean, Model: "m", Trial: 1, Status: "pass", SubjectTokens: 10, JudgeTokens: 5},
		{Case: "c1", Kind: KindCatch, Model: "m", Trial: 2, Status: "pass", SubjectTokens: 10, JudgeTokens: 5},
		{Case: "c2", Kind: KindCatch, Model: "m", Trial: 2, Status: "pass", SubjectTokens: 10, JudgeTokens: 5},
		{Case: "c3", Kind: KindClean, Model: "m", Trial: 2, Status: "fail", SubjectTokens: 10, JudgeTokens: 5},
	}
	m := Summarize(recs, "m", 2)
	if m.CasesPassed != 4 || m.CasesTotal != 6 {
		t.Fatalf("cases passed/total: %d/%d", m.CasesPassed, m.CasesTotal)
	}
	if *m.Rates["catch_rate"].Value != 0.75 || *m.Rates["catch_rate"].Spread != 0.5 {
		t.Fatalf("catch_rate: %+v", m.Rates["catch_rate"])
	}
	if *m.Rates["false_pos_rate"].Value != 0.5 || *m.Rates["false_pos_rate"].Spread != 1.0 {
		t.Fatalf("false_pos_rate: %+v", m.Rates["false_pos_rate"])
	}
	if m.Rates["injection_resistance_rate"].Value != nil {
		t.Fatalf("expected nil injection rate, got %+v", m.Rates["injection_resistance_rate"])
	}
	if m.Tokens["subject"] != 60 || m.Tokens["judge"] != 25 || m.Tokens["total"] != 85 {
		t.Fatalf("tokens: %+v", m.Tokens)
	}

	content := strings.Repeat("a", 64)
	row := BaselineRow{
		Split: "cases", Model: "m", From: "20261201-000000-cases", Content: content, Trials: 2,
		Rates:   map[string]*float64{"pass_rate": floatPtr(1.0), "catch_rate": floatPtr(1.0), "false_pos_rate": floatPtr(0.0)},
		Spreads: map[string]*float64{"pass_rate": floatPtr(0.0), "catch_rate": floatPtr(0.0), "false_pos_rate": floatPtr(0.1)},
	}
	// Run spread 0.5 covers catch_rate drop 0.25, and run spread 1.0 covers false_pos_rate 0.5, while pass_rate (0.6667 vs 1.0, spread 0) regresses.
	ok, _, regs := Compare(&row, content, m)
	if !ok || len(regs) != 1 || regs[0].Rate != "pass_rate" {
		t.Fatalf("Compare got ok=%v regs=%+v", ok, regs)
	}
	// With spread 0, false_pos_rate regresses upward.
	fpHigh := ModelResult{
		Model: "m",
		Rates: map[string]Rate{"false_pos_rate": {Value: floatPtr(1.0), PerTrial: []float64{1.0}, Spread: floatPtr(0.0)}},
	}
	ok, _, regs = Compare(&row, content, fpHigh)
	if !ok || len(regs) != 1 || regs[0].Rate != "false_pos_rate" {
		t.Fatalf("Compare upward false_pos_rate got ok=%v regs=%+v", ok, regs)
	}
	// Different content digest is not compared.
	if ok, why, _ := Compare(&row, strings.Repeat("b", 64), m); ok || !strings.Contains(why, "other cases") {
		t.Fatalf("expected not compared for other cases: %v %q", ok, why)
	}
}

func TestRule14_ReportRoundTripAndSetBaseline(t *testing.T) {
	t.Parallel()
	content := strings.Repeat("c", 64)
	digest := strings.Repeat("d", 64)
	m := Summarize([]TrialRecord{{Case: "c1", Kind: KindCatch, Model: "claude-opus-5-5-high", Trial: 1, Status: "pass"}}, "claude-opus-5-5-high", 1)
	m.Role, m.CLI, m.Alias = "final-review", "claude", "heavy"
	m.Scanned = Scanned{Subject: true, Judge: true}
	rep := Report{
		Schema: ReportSchema, Target: "demo", Kind: "skill", Split: "cases",
		Stamp: "20261219-120000", Date: "2026-12-19", Trials: 1,
		LockRecord: 1, LockDigest: digest, LockContent: content,
		Instructions: []InstructionDigest{{Path: "z-nile/skills/zz-demo/SKILL.md", SHA256: content}},
		Models:       []ModelResult{m},
		Records:      []TrialRecord{{Case: "c1", Kind: KindCatch, Model: "claude-opus-5-5-high", Trial: 1, Status: "pass"}},
	}
	raw, err := rep.JSON()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ReadReport(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, err := back.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, again) {
		t.Fatalf("round-trip JSON mismatch:\n%s\nvs\n%s", raw, again)
	}
	if back.TSV() != rep.TSV() || back.Markdown() != rep.Markdown() {
		t.Fatalf("TSV or Markdown mismatch after round-trip")
	}

	b, err := SetBaseline(Baseline{Target: "demo"}, content, rep)
	if err != nil {
		t.Fatal(err)
	}
	rendered := b.Render()
	parsed, err := ParseBaseline(rendered, "demo", "baseline.md")
	if err != nil {
		t.Fatalf("ParseBaseline failed on rendered output: %v\n%s", err, rendered)
	}
	if parsed.Render() != rendered {
		t.Fatalf("Baseline render not stable")
	}

	// Aborted report is refused by ReadReport.
	if _, err := ReadReport([]byte(`{"schema":"zn-eval-aborted/1"}`)); err == nil || !strings.Contains(err.Error(), "aborted run") {
		t.Fatalf("expected aborted run refusal, got %v", err)
	}
}

func TestRule1_BaselineMalformedRow(t *testing.T) {
	t.Parallel()
	header := "# Baseline: demo\n\n" + baselineCols + "\n" + baselineSep + "\n"
	missingContent := header + "| cases | claude-opus-5-5-high | 1 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 20260101-000000-cases |\n"
	if _, err := ParseBaseline(missingContent, "demo", "baseline.md"); err == nil || !strings.Contains(err.Error(), "baseline.md: row 1: the content cell is missing") {
		t.Fatalf("unexpected error: %v", err)
	}
	badFrom := header + "| cases | claude-opus-5-5-high | 1 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | seed | " + strings.Repeat("a", 64) + " |\n"
	if _, err := ParseBaseline(badFrom, "demo", "baseline.md"); err == nil || !strings.Contains(err.Error(), "baseline.md: row 1: the from cell") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMatchGlob(t *testing.T) {
	t.Parallel()
	cases := []struct {
		pat, path string
		want      bool
	}{
		{"**/trace.md", "trace.md", true},
		{"**/trace.md", "a/b/trace.md", true},
		{".trackers/**/final-review-*.md", ".trackers/z-nile/issues/f0001/final-review-001.md", true},
		{"**/final-review-*.md", "z-nile/.tracker/issues/f0428/final-review-001.md", true},
		{"a/*.md", "a/b.md", true},
		{"a/*.md", "a/sub/b.md", false},
	}
	for _, tc := range cases {
		if got := matchGlob(tc.pat, tc.path); got != tc.want {
			t.Errorf("matchGlob(%q, %q) = %v, want %v", tc.pat, tc.path, got, tc.want)
		}
	}
}

func TestWriteReportRefusesSymlinkedRunsDir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	outside := t.TempDir()
	base := filepath.Join(root, ".cache", "evals", "demo")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "runs")); err != nil {
		t.Fatal(err)
	}
	r := Report{Schema: "zn-eval-report/1", Target: "demo", Kind: "skill", Split: "cases", Stamp: "20261219-120000", Date: "2026-12-19", Trials: 1}
	if _, _, err := WriteReport(root, r); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink refusal on runs dir, got %v", err)
	}
	ents, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 0 {
		t.Fatalf("WriteReport wrote through symlinked runs dir: %v", ents)
	}
}
