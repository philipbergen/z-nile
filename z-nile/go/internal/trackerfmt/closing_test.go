package trackerfmt_test

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/trackerfmt"
)

func TestParseClosesAndRead(t *testing.T) {
	t.Parallel()

	// Normal non-closing raft.
	commits, isClosing, err := trackerfmt.ParseCloses("---\nid: R0010\n---\n\n# R0010\n\n## Theme\nPlain raft.\n")
	if err != nil || isClosing || len(commits) != 0 {
		t.Fatalf("plain raft ParseCloses = (%v, %v, %v), want (nil, false, nil)", commits, isClosing, err)
	}

	// Frontmatter and body Closes:, mixed case and dedup preserving order.
	for name, doc := range map[string]string{
		"frontmatter": "---\nid: R0010\nCloses: 680C79AB5, 8e5fbbbe9 680c79ab5\n---\n\n# R0010\n",
		"body":        "---\nid: R0010\n---\n\n# R0010\nCloses: 680C79AB5, 8e5fbbbe9 680c79ab5\n\n## Theme\n",
		"commented":   "---\nid: R0010\n---\n\n<!--\nCloses: deadbeef\n-->\n```\nCloses: cafebabe\n```\n~~~\nCloses: 01234567\n~~~\nCloses: 680c79ab5, 8e5fbbbe9\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok, perr := trackerfmt.ParseCloses(doc)
			if perr != nil || !ok || !slices.Equal(got, []string{"680c79ab5", "8e5fbbbe9"}) {
				t.Fatalf("%s: ParseCloses = (%v, %v, %v)", name, got, ok, perr)
			}
		})
	}

	// Errors: empty, trailing comma, short sha, non-hex, duplicate line, indented ignored.
	for name, doc := range map[string]string{
		"empty":          "Closes: \n",
		"trailing_comma": "Closes: 680c79ab5,\n",
		"short_sha":      "Closes: 123456\n",
		"too_long_sha":   "Closes: " + strings.Repeat("a", 41) + "\n",
		"non_hex":        "Closes: notasha\n",
		"duplicate_line": "Closes: deadbeef\nCloses: cafebabe\n",
		"fm_and_body":    "---\nCloses: deadbeef\n---\nCloses: cafebabe\n",
	} {
		t.Run("err_"+name, func(t *testing.T) {
			t.Parallel()
			if _, _, perr := trackerfmt.ParseCloses(doc); perr == nil {
				t.Fatalf("%s: expected ParseCloses error for %q", name, doc)
			}
		})
	}

	// ParseRead
	reads, hasRead, err := trackerfmt.ParseRead("# Review 001\nRead: AABBCCD, 11223344 aabbccd\nVerdict: approve\n")
	if err != nil || !hasRead || !slices.Equal(reads, []string{"aabbccd", "11223344"}) {
		t.Fatalf("ParseRead = (%v, %v, %v)", reads, hasRead, err)
	}
	if _, has, perr := trackerfmt.ParseRead("# Review 001\nVerdict: approve\n"); perr != nil || has {
		t.Fatalf("ParseRead absent = (%v, %v)", has, perr)
	}
	if _, _, perr := trackerfmt.ParseRead("Read: \n"); perr == nil {
		t.Fatalf("expected ParseRead error on empty value")
	}
	if _, _, perr := trackerfmt.ParseRead("Read: deadbeef\nRead: cafebabe\n"); perr == nil {
		t.Fatalf("expected ParseRead error on duplicate line")
	}
	// Frontmatter Read: is not accepted for review files (top level of body).
	if _, has, perr := trackerfmt.ParseRead("---\nRead: deadbeef\n---\nVerdict: approve\n"); perr != nil || has {
		t.Fatalf("expected ParseRead to ignore YAML frontmatter, got has=%v err=%v", has, perr)
	}
}

func TestParseSplit(t *testing.T) {
	t.Parallel()

	others, ok, err := trackerfmt.ParseSplit("---\nid: f0427\n---\n\n# f0427\nSplit: f0500, f0501\n")
	if err != nil || !ok || !slices.Equal(others, []string{"f0500", "f0501"}) {
		t.Fatalf("ParseSplit = (%v, %v, %v)", others, ok, err)
	}
	others, ok, err = trackerfmt.ParseSplit("---\nid: f0427\nSplit: c0010 d0020\n---\n")
	if err != nil || !ok || !slices.Equal(others, []string{"c0010", "d0020"}) {
		t.Fatalf("ParseSplit frontmatter = (%v, %v, %v)", others, ok, err)
	}
	for name, doc := range map[string]string{
		"empty":     "Split:\n",
		"dup_id":    "Split: f0500, f0500\n",
		"bad_id":    "Split: R0010\n",
		"bad_short": "Split: f050\n",
		"dup_line":  "Split: f0500\nSplit: f0501\n",
	} {
		t.Run("err_"+name, func(t *testing.T) {
			t.Parallel()
			if _, _, perr := trackerfmt.ParseSplit(doc); perr == nil {
				t.Fatalf("%s: expected ParseSplit error for %q", name, doc)
			}
		})
	}
}

func TestSubjectMatchesMemberAndMissingSHAs(t *testing.T) {
	t.Parallel()

	members := []string{"f0420", "c0178"}
	for _, tc := range []struct {
		subj string
		want string
		ok   bool
	}{
		{"f0420: first slice", "f0420", true},
		{"f0420 second slice", "f0420", true},
		{"c0178: docs", "c0178", true},
		{"f04200: longer id", "", false},
		{"tracker: mentions f0420:", "", false},
		{"f0420", "", false},
		{"f0420-something", "", false},
	} {
		got, ok := trackerfmt.SubjectMatchesMember(tc.subj, members)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("SubjectMatchesMember(%q) = (%q, %v), want (%q, %v)", tc.subj, got, ok, tc.want, tc.ok)
		}
	}

	miss := trackerfmt.MissingCommitSHAs([]string{"aaa", "bbb", "ccc"}, []string{"bbb", "ddd"})
	if !slices.Equal(miss, []string{"aaa", "ccc"}) {
		t.Fatalf("MissingCommitSHAs = %v, want [aaa ccc]", miss)
	}
}

func TestSolutionSentencesAndSplitChecks(t *testing.T) {
	t.Parallel()

	doc := `## Problem
Ignore this.

## Solution
- First outcome uses audit-C.md and trace.go. Second sentence e.g. ` + "`f0420`" + ` stays intact!
  Continued on next line.
- **Scope decision (user, 2026-12-21):** Quoted line ignored.
- Decided with the user (2026-12-21): Also ignored.
- (Added in prep) Also ignored.
<!-- Hidden sentence. -->
` + "```" + `
Hidden fenced sentence.
` + "```" + `

## Design
Ignore design.
`
	sents := trackerfmt.SolutionSentences(doc)
	want := []string{
		"First outcome uses audit-C.md and trace.go.",
		"Second sentence e.g. `f0420` stays intact!",
		"Continued on next line.",
	}
	if !slices.Equal(sents, want) {
		t.Fatalf("SolutionSentences =\n%q\nwant\n%q", sents, want)
	}

	pre := map[string]string{
		"f0010": "## Solution\n- Alpha runs. Beta runs. Gamma runs.\n",
	}
	cur := map[string]string{
		"f0010": "## Solution\n- Alpha runs. Gamma runs.\n",
		"f0011": "## Solution\n- Gamma runs.\n",
		"f0012": "## Solution\n- Beta runs.\n",
	}
	rulings := map[string][]string{
		"f0010": {`"Gamma runs."`},
		"f0011": {`"Gamma runs."`},
	}
	if probs := trackerfmt.CheckSplitGroup([]string{"f0010", "f0011", "f0012"}, cur, pre, rulings); len(probs) != 0 {
		t.Fatalf("expected valid split group, got %v", probs)
	}

	// Missing ruling on f0011.
	badRulings := map[string][]string{"f0010": {`"Gamma runs."`}}
	if probs := trackerfmt.CheckSplitGroup([]string{"f0010", "f0011", "f0012"}, cur, pre, badRulings); len(probs) == 0 || !strings.Contains(strings.Join(probs, " "), "f0011") {
		t.Fatalf("expected missing Scope decision on f0011, got %v", probs)
	}

	// F1: empty ## Solution with dropped sentence still in ## Problem/## Design must fail.
	emptySolCur := map[string]string{
		"f0010": "## Problem\nAlpha runs.\n\n## Solution\n\n## Design\nBeta runs.\n",
		"f0011": "## Solution\n- Gamma runs.\n",
		"f0012": "## Solution\n- Other.\n",
	}
	if probs := trackerfmt.CheckSplitGroup([]string{"f0010", "f0011", "f0012"}, emptySolCur, pre, rulings); len(probs) < 2 ||
		!strings.Contains(strings.Join(probs, " "), "Alpha runs.") ||
		!strings.Contains(strings.Join(probs, " "), "Beta runs.") {
		t.Fatalf("expected empty ## Solution to catch dropped Alpha/Beta, got %v", probs)
	}

	// F1: document missing ## Solution heading entirely must not fall back to scanning ## Problem/## Design.
	missingSolCur := map[string]string{
		"f0010": "## Problem\nAlpha runs.\n\n## Design\nBeta runs.\n",
		"f0011": "## Solution\n- Gamma runs.\n",
		"f0012": "## Solution\n- Beta runs.\n",
	}
	if probs := trackerfmt.CheckSplitGroup([]string{"f0010", "f0011", "f0012"}, missingSolCur, pre, rulings); len(probs) == 0 ||
		!strings.Contains(strings.Join(probs, " "), "Alpha runs.") {
		t.Fatalf("expected missing ## Solution to catch dropped Alpha runs., got %v", probs)
	}

	// F1: fenced ## Example heading inside ## Solution must not truncate the section early.
	fencedSolDoc := "## Solution\n- First sentence.\n```markdown\n## Example\nNot a heading.\n```\n- After fence.\n\n## Design\nIgnore.\n"
	gotFenced := trackerfmt.SolutionSentences(fencedSolDoc)
	wantFenced := []string{"First sentence.", "After fence."}
	if !slices.Equal(gotFenced, wantFenced) {
		t.Fatalf("fenced SolutionSentences = %q, want %q", gotFenced, wantFenced)
	}

	// Dropped sentence.
	curDrop := map[string]string{
		"f0010": "## Solution\n- Alpha runs.\n",
		"f0011": "## Solution\n- Gamma runs.\n",
		"f0012": "## Solution\n- Other.\n",
	}
	if probs := trackerfmt.CheckSplitGroup([]string{"f0010", "f0011", "f0012"}, curDrop, pre, rulings); len(probs) == 0 || !strings.Contains(strings.Join(probs, " "), "Beta runs.") {
		t.Fatalf("expected dropped Beta runs., got %v", probs)
	}

	// HasScopeDecisionForIDs whole-token matching.
	if !trackerfmt.HasScopeDecisionForIDs([]string{"Split into f0011 and f0012."}, []string{"f0011", "f0012"}) {
		t.Fatalf("expected HasScopeDecisionForIDs true")
	}
	if trackerfmt.HasScopeDecisionForIDs([]string{"Split into f00110 and f0012."}, []string{"f0011", "f0012"}) {
		t.Fatalf("expected HasScopeDecisionForIDs false for longer token f00110")
	}
	if trackerfmt.HasScopeDecisionForIDs([]string{"Only f0011.", "Only f0012."}, []string{"f0011", "f0012"}) {
		t.Fatalf("expected HasScopeDecisionForIDs false when peer IDs are split across separate lines")
	}
}

func TestMovedGuessesParsingRenderingAndExtend(t *testing.T) {
	t.Parallel()

	text := "# guesses\n" +
		"- G1 (design, 2026-12-21): Keep? Chose: A. Why: Here.\n" +
		"- G2 (design, 2026-12-21): Move? Chose: B. Why: There.\n" +
		"G2 moved to f0500\n"
	gs, err := trackerfmt.ParseGuesses(text)
	if err != nil {
		t.Fatalf("ParseGuesses: %v", err)
	}
	if len(gs) != 2 || gs[0].MovedTo != "" || gs[1].MovedTo != "f0500" {
		t.Fatalf("unexpected parsed guesses: %+v", gs)
	}
	if got := trackerfmt.ActiveGuesses(gs); len(got) != 1 || got[0].ID != "G1" {
		t.Fatalf("ActiveGuesses = %+v", got)
	}
	if got := trackerfmt.CountActiveGuesses(gs); got != 1 {
		t.Fatalf("CountActiveGuesses = %d, want 1", got)
	}
	if rendered := trackerfmt.RenderGuesses(gs); rendered != text {
		t.Fatalf("RenderGuesses mismatch:\ngot:\n%s\nwant:\n%s", rendered, text)
	}

	// AppendGuess preserves existing lines verbatim (including moved line even if placed later).
	appended, id, err := trackerfmt.AppendGuess(text, "build", "2026-12-22", "Third?", "C.", "Why C.")
	if err != nil || id != "G3" {
		t.Fatalf("AppendGuess = (%q, %v)", id, err)
	}
	if !strings.HasPrefix(appended, text) || !strings.Contains(appended, "- G3 (build, 2026-12-22): Third? Chose: C. Why: Why C.\n") {
		t.Fatalf("AppendGuess lost prefix:\n%s", appended)
	}

	// F3: trailing blank lines in existing guesses.md with an out-of-order moved line must not create an interior blank line.
	withTrailing := "# guesses\n" +
		"- G1 (design, 2026-12-21): Keep? Chose: A. Why: Here.\n" +
		"- G2 (design, 2026-12-21): Also? Chose: B. Why: Here.\n" +
		"G1 moved to f0500\n\n"
	appendedTrim, idTrim, err := trackerfmt.AppendGuess(withTrailing, "build", "2026-12-22", "Third?", "C.", "Why C.")
	if err != nil || idTrim != "G3" {
		t.Fatalf("AppendGuess trailing blanks = (%q, %v)", idTrim, err)
	}
	if strings.Contains(appendedTrim, "\n\n") {
		t.Fatalf("AppendGuess inserted interior blank line:\n%q", appendedTrim)
	}
	parsedTrim, err := trackerfmt.ParseGuesses(appendedTrim)
	if err != nil || len(parsedTrim) != 3 || parsedTrim[0].MovedTo != "f0500" || parsedTrim[2].ID != "G3" {
		t.Fatalf("ParseGuesses after trailing-blank AppendGuess = (%+v, %v)", parsedTrim, err)
	}
	if !strings.HasPrefix(appendedTrim, strings.TrimRight(withTrailing, "\n")+"\n") {
		t.Fatalf("AppendGuess reordered prior lines:\n%q", appendedTrim)
	}

	// Undeclared or duplicate move lines rejected.
	if _, err := trackerfmt.ParseGuesses("# guesses\nG1 moved to f0500\n"); err == nil {
		t.Fatalf("expected error for move before declaration")
	}
	if _, err := trackerfmt.ParseGuesses(text + "G2 moved to f0501\n"); err == nil {
		t.Fatalf("expected error for duplicate move line")
	}

	// GuessesExtend allows "" -> "f0500", forbids clearing or changing MovedTo or fields.
	before, _ := trackerfmt.ParseGuesses("# guesses\n- G1 (design, 2026-12-21): Keep? Chose: A. Why: Here.\n")
	moved := []trackerfmt.Guess{{ID: "G1", Step: "design", When: "2026-12-21", Open: "Keep?", Chose: "A.", Why: "Here.", MovedTo: "f0500"}}
	if ok, lost := trackerfmt.GuessesExtend(before, moved); !ok || lost != "" {
		t.Fatalf(`expected "" -> f0500 allowed, got (%v, %q)`, ok, lost)
	}
	changedTarget := []trackerfmt.Guess{{ID: "G1", Step: "design", When: "2026-12-21", Open: "Keep?", Chose: "A.", Why: "Here.", MovedTo: "f0501"}}
	if ok, lost := trackerfmt.GuessesExtend(moved, changedTarget); ok || lost != "G1" {
		t.Fatalf("expected f0500 -> f0501 refused, got (%v, %q)", ok, lost)
	}
	if ok, lost := trackerfmt.GuessesExtend(moved, before); ok || lost != "G1" {
		t.Fatalf("expected clearing MovedTo refused, got (%v, %q)", ok, lost)
	}
}
