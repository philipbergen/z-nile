package questions

import (
	"slices"
	"strings"
	"testing"
)

func TestParseDispatchQuestionsEmptyAndWhitespace(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"", "   ", "\n\t\n"} {
		got := ParseDispatchQuestions(RawDispatchFile{
			ItemID: "f0010",
			Path:   ".cache/dispatch/f0010/questions.md",
			Text:   text,
		})
		if len(got) != 0 {
			t.Errorf("Text=%q: got %d entries, want 0: %+v", text, len(got), got)
		}
	}
}

func TestParseDispatchQuestionsHeadingsOptionsRecommendation(t *testing.T) {
	t.Parallel()
	text := strings.Join([]string{
		"## Q1: Choose storage format?",
		"",
		"### Options",
		"- **A.** Keep plain TSV (recommended)",
		"  - Simple and readable",
		"  - Zero dependencies",
		"- **B.** Switch to JSON",
		"  - Easier to parse",
		"",
		"### Recommendation",
		"Option A: keep plain TSV.",
		"",
		"## Q2 — Include fallback flag?",
		"- (a) Yes",
		"- (b) No",
		"",
		"## Q3. Pick retry policy",
		"### Alternatives",
		"1. Fixed backoff",
		"2. Exponential backoff (Recommended)",
		"",
		"## Q4 - Keep extra log?",
		"**Options:**",
		"- **Option A** Keep it",
		"- **Option B** Drop it",
		"**Recommendation:** Option A keeps triage fast.",
	}, "\n")

	got := ParseDispatchQuestions(RawDispatchFile{
		ItemID:  "f0010",
		Project: "alpha",
		Title:   "First",
		Path:    ".cache/dispatch/f0010/questions.md",
		Text:    text,
	})
	if len(got) != 4 {
		t.Fatalf("got %d entries, want 4: %+v", len(got), got)
	}

	q1 := got[0]
	if q1.Ref != "Q1" || q1.Summary != "Choose storage format?" || q1.Source != SourceDispatch {
		t.Errorf("Q1 header mismatch: %+v", q1)
	}
	if len(q1.Options) != 2 {
		t.Fatalf("Q1 got %d options, want 2: %+v", len(q1.Options), q1.Options)
	}
	if q1.Options[0].Label != "A" || !strings.Contains(q1.Options[0].Summary, "Keep plain TSV") {
		t.Errorf("Q1 option 0 mismatch: %+v", q1.Options[0])
	}
	if !slices.Equal(q1.Options[0].Details, []string{"Simple and readable", "Zero dependencies"}) {
		t.Errorf("Q1 option 0 details mismatch: %+v", q1.Options[0].Details)
	}
	if q1.Recommendation != "Option A: keep plain TSV." {
		t.Errorf("Q1 recommendation mismatch: %q", q1.Recommendation)
	}

	q2 := got[1]
	if q2.Ref != "Q2" || q2.Summary != "Include fallback flag?" {
		t.Errorf("Q2 mismatch: %+v", q2)
	}
	if len(q2.Options) != 2 || q2.Options[0].Label != "a" || q2.Options[1].Label != "b" {
		t.Errorf("Q2 options mismatch: %+v", q2.Options)
	}
	if q2.Recommendation != "" {
		t.Errorf("Q2 expected empty recommendation, got %q", q2.Recommendation)
	}

	q3 := got[2]
	if q3.Ref != "Q3" || q3.Summary != "Pick retry policy" {
		t.Errorf("Q3 mismatch: %+v", q3)
	}
	if len(q3.Options) != 2 || q3.Options[0].Label != "1" || q3.Options[1].Label != "2" {
		t.Errorf("Q3 options mismatch: %+v", q3.Options)
	}
	if !strings.Contains(strings.ToLower(q3.Recommendation), "exponential backoff") {
		t.Errorf("Q3 expected recommended option inferred, got %q", q3.Recommendation)
	}

	q4 := got[3]
	if q4.Ref != "Q4" || q4.Summary != "Keep extra log?" {
		t.Errorf("Q4 mismatch: %+v", q4)
	}
	if len(q4.Options) != 2 || q4.Options[0].Label != "A" || q4.Options[1].Label != "B" {
		t.Errorf("Q4 options mismatch: %+v", q4.Options)
	}
	if q4.Recommendation != "Option A keeps triage fast." {
		t.Errorf("Q4 recommendation mismatch: %q", q4.Recommendation)
	}
}

func TestParseDispatchQuestionsFallbackWithoutHeadings(t *testing.T) {
	t.Parallel()
	got := ParseDispatchQuestions(RawDispatchFile{
		ItemID: "c0020",
		Path:   ".cache/dispatch/c0020/questions.md",
		Text:   "Missing credential for staging upload; please provide the token before retry.\nMore context line.\n",
	})
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1: %+v", len(got), got)
	}
	if got[0].Ref != "Q1" {
		t.Errorf("Ref=%q, want Q1", got[0].Ref)
	}
	if !strings.Contains(got[0].Summary, "Missing credential for staging upload") {
		t.Errorf("Summary=%q missing prose", got[0].Summary)
	}

	onlyHeading := ParseDispatchQuestions(RawDispatchFile{
		ItemID: "c0021",
		Path:   ".cache/dispatch/c0021/questions.md",
		Text:   "# Need owner input\n",
	})
	if len(onlyHeading) != 1 || onlyHeading[0].Ref != "Q1" || onlyHeading[0].Summary != "Need owner input" {
		t.Errorf("onlyHeading mismatch: %+v", onlyHeading)
	}
}

func TestParseDispatchQuestionsNeverClipsLongText(t *testing.T) {
	t.Parallel()
	longOpt := strings.Repeat("word ", 120) + "TAILMARKER"
	longRec := strings.Repeat("reason ", 80) + "RECTAIL"
	longDetail := strings.Repeat("detail ", 80) + "DETAILTAIL"
	text := "## Q1: Long text check?\n### Options\n- **A.** " + longOpt + "\n  - " + longDetail + "\n### Recommendation\n" + longRec + "\n"
	got := ParseDispatchQuestions(RawDispatchFile{
		ItemID: "f0099",
		Path:   ".cache/dispatch/f0099/questions.md",
		Text:   text,
	})
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1", len(got))
	}
	if !strings.Contains(got[0].Options[0].Summary, "TAILMARKER") {
		t.Errorf("option summary was clipped: len=%d", len(got[0].Options[0].Summary))
	}
	if len(got[0].Options[0].Details) == 0 || !strings.Contains(got[0].Options[0].Details[0], "DETAILTAIL") {
		t.Errorf("option detail was clipped: %+v", got[0].Options[0].Details)
	}
	if !strings.Contains(got[0].Recommendation, "RECTAIL") {
		t.Errorf("recommendation was clipped: len=%d", len(got[0].Recommendation))
	}
}

func TestParseOpenHuman(t *testing.T) {
	t.Parallel()
	doc := strings.Join([]string{
		"---",
		"id: d0060",
		"title: Review finding",
		"---",
		"",
		"# d0060: Review finding",
		"",
		"## Open to the human",
		"- F1: Retry count diverges from spec. Answer: keep 3. Decision: (a) keep 3 (recommended); (b) revert to 1.",
		"- F2: Settled finding. Ruled (user, 2026-12-20): keep.",
		"- Q1 (RULED 2026-12-28): Inline ruled finding.",
		"- S3 (ruled 2026-11-22: accepted as built): Lowercase inline ruled finding.",
		"- F3: Guess-mode finding.",
		"  Guessed (agent, 2026-12-20): G1",
		"- idea-review-001 F3: Legacy non-F ref bullet. Decision: keep or drop.",
		"- Prose bullet without a ref prefix at all.",
		"",
		"## Verification log",
		"- F9: Not part of Open to the human.",
	}, "\n")

	got := ParseOpenHuman(RawTrackerDoc{
		ItemID:  "d0060",
		Project: "beta",
		Title:   "Review finding",
		Path:    ".trackers/beta/issues/d0060/d0060.md",
		Text:    doc,
	})
	if len(got) != 3 {
		t.Fatalf("got %d entries, want 3: %+v", len(got), got)
	}
	if got[0].Ref != "F1" || !strings.Contains(got[0].Summary, "Retry count diverges from spec") {
		t.Errorf("entry 0 mismatch: %+v", got[0])
	}
	if len(got[0].Options) != 2 || got[0].Options[0].Label != "a" || got[0].Options[1].Label != "b" {
		t.Errorf("entry 0 options mismatch: %+v", got[0].Options)
	}
	if !strings.Contains(got[0].Recommendation, "keep 3") {
		t.Errorf("entry 0 recommendation mismatch: %q", got[0].Recommendation)
	}
	if got[1].Ref != "idea-review-001 F3" {
		t.Errorf("entry 1 Ref=%q, want idea-review-001 F3", got[1].Ref)
	}
	if !strings.Contains(got[2].Summary, "Prose bullet without a ref prefix") {
		t.Errorf("entry 2 Summary=%q", got[2].Summary)
	}

	noneDoc := RawTrackerDoc{ItemID: "f0001", Path: "f0001.md", Text: "## Open to the human\nnone.\n"}
	if gotNone := ParseOpenHuman(noneDoc); len(gotNone) != 0 {
		t.Errorf("expected nil/empty for none., got %+v", gotNone)
	}
	missingDoc := RawTrackerDoc{ItemID: "f0002", Path: "f0002.md", Text: "# No open section\n"}
	if gotMissing := ParseOpenHuman(missingDoc); len(gotMissing) != 0 {
		t.Errorf("expected nil/empty for missing section, got %+v", gotMissing)
	}
}

func TestIsRecommendedClose(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		rec     string
		options []Option
		summary string
		want    bool
	}{
		{"close this ticket in rec", "Close this ticket as duplicate", nil, "", true},
		{"close this raft in rec", "Close this raft after split", nil, "", true},
		{"drop item id in rec", "Option A: drop c0100 as moot", nil, "", true},
		{"wont-do in rec", "Mark as won't-do", nil, "", true},
		{"retire id in rec", "retire R0010", nil, "", true},
		{"recommended option close it", "", []Option{{Label: "A", Summary: "Close it (recommended)"}, {Label: "B", Summary: "Keep"}}, "", true},
		{"non-close rec overrides close summary", "Keep the ticket open and fix later", nil, "Should we close this ticket?", false},
		{"close the gap", "Keep the guard to close the gap", nil, "Keep guard?", false},
		{"close the loop", "Close the loop once checks pass", nil, "How to finish?", false},
		{"close the PR", "Close the PR after merge", nil, "Merge step?", false},
		{"close a race", "Fix lock to close a race", nil, "Locking?", false},
		{"drop the stale stage", "Drop the stale stage from the pipeline", nil, "", false},
		{"drop the unused prep stage", "Drop the unused prep stage", nil, "", false},
		{"retire the old helper", "Retire the old helper after cutover", nil, "", false},
	} {
		if got := IsRecommendedClose(tc.rec, tc.options, tc.summary); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestParseDispatchQuestionsBoldSectionsAndNumberedContext(t *testing.T) {
	t.Parallel()
	text := strings.Join([]string{
		"## Q1: Pick retry behavior?",
		"",
		"**Context.**",
		"1. Background fact one.",
		"2. Background fact two.",
		"",
		"**Options.**",
		"1. Keep current retry (recommended)",
		"2. Drop c0075 and retire R0039",
		"",
		"**Recommendation.**",
		"**Option 1.** Keep current retry.",
		"",
		"**Next steps.**",
		"- If Option 2: close c0075 and retire R0039.",
	}, "\n")

	got := ParseDispatchQuestions(RawDispatchFile{
		ItemID: "R0039",
		Path:   ".cache/dispatch/R0039/questions.md",
		Text:   text,
	})
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1", len(got))
	}
	if len(got[0].Options) != 2 || got[0].Options[0].Label != "1" || got[0].Options[1].Label != "2" {
		t.Fatalf("numbered context leaked into options: %+v", got[0].Options)
	}
	if got[0].Recommendation != "**Option 1.** Keep current retry." {
		t.Fatalf("next steps leaked into recommendation: %q", got[0].Recommendation)
	}
	if IsRecommendedClose(got[0].Recommendation, got[0].Options, got[0].Summary) {
		t.Fatalf("recommendation falsely classified as close: %q", got[0].Recommendation)
	}
}

func TestParseDispatchQuestionsHeadinglessAndWholeBoldOption(t *testing.T) {
	t.Parallel()
	text := strings.Join([]string{
		"Which format should we use?",
		"",
		"### Options",
		"- **Option A: Keep plain TSV (recommended)**",
		"- **Option B: Switch to JSON**",
		"",
		"### Recommendation",
		"Option A: keep plain TSV.",
	}, "\n")

	got := ParseDispatchQuestions(RawDispatchFile{
		ItemID: "f0077",
		Path:   ".cache/dispatch/f0077/questions.md",
		Text:   text,
	})
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1", len(got))
	}
	if len(got[0].Options) != 2 || got[0].Options[0].Label != "A" || got[0].Options[1].Label != "B" {
		t.Fatalf("headingless / whole-bold options mismatch: %+v", got[0].Options)
	}
	if got[0].Recommendation != "Option A: keep plain TSV." {
		t.Fatalf("headingless recommendation mismatch: %q", got[0].Recommendation)
	}
}

func TestParseDispatchQuestionsBoldQuestionLineInBodyMode(t *testing.T) {
	t.Parallel()
	text := strings.Join([]string{
		"## Q1",
		"",
		"**Should I release the leftover preparing claim on R0061?**",
		"",
		"**Context:**",
		"- Background detail here.",
		"",
		"**Options:**",
		"- **Option A** Release claim (recommended)",
		"- **Option B** Keep claim",
		"",
		"**Recommendation:** Option A keeps the queue moving.",
		"",
		"**Next steps:**",
		"- Run retry after recording your answer.",
	}, "\n")

	got := ParseDispatchQuestions(RawDispatchFile{
		ItemID: "R0061",
		Path:   ".cache/dispatch/R0061/questions.md",
		Text:   text,
	})
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1", len(got))
	}
	wantSummary := "**Should I release the leftover preparing claim on R0061?**"
	if got[0].Summary != wantSummary {
		t.Fatalf("Summary=%q, want %q", got[0].Summary, wantSummary)
	}
	if len(got[0].Options) != 2 {
		t.Fatalf("got %d options, want 2: %+v", len(got[0].Options), got[0].Options)
	}
	if got[0].Recommendation != "Option A keeps the queue moving." {
		t.Fatalf("Recommendation=%q", got[0].Recommendation)
	}
}

func TestBuildAndRenderMarkdownDeterministic(t *testing.T) {
	t.Parallel()
	dispatchA := RawDispatchFile{ItemID: "f0200", Path: "p2", Text: "## Q1: Second?\n"}
	dispatchB := RawDispatchFile{ItemID: "c0100", Path: "p1", Text: "## Q1: Drop c0100?\n### Recommendation\nDrop c0100 as moot.\n"}
	docC := RawTrackerDoc{ItemID: "c0100", Path: "d1", Text: "## Open to the human\n- F1: Check.\n"}

	m1 := Build([]RawDispatchFile{dispatchA, dispatchB}, []RawTrackerDoc{docC}, 2)
	m2 := Build([]RawDispatchFile{dispatchB, dispatchA}, []RawTrackerDoc{docC}, 2)

	if len(m1.Entries) != 3 || len(m2.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %d and %d", len(m1.Entries), len(m2.Entries))
	}
	for i := range m1.Entries {
		if m1.Entries[i].Number != i+1 || m1.Entries[i].ItemID != m2.Entries[i].ItemID || m1.Entries[i].Source != m2.Entries[i].Source {
			t.Errorf("ordering not deterministic at %d: %+v vs %+v", i, m1.Entries[i], m2.Entries[i])
		}
	}
	if m1.Entries[0].ItemID != "c0100" || m1.Entries[0].Source != SourceDispatch {
		t.Errorf("dispatch should precede open-human for same item: %+v", m1.Entries[0])
	}
	if m1.Entries[1].ItemID != "c0100" || m1.Entries[1].Source != SourceOpenHuman {
		t.Errorf("expected c0100 open-human second: %+v", m1.Entries[1])
	}
	if m1.DispatchCount != 2 || m1.OpenHumanCount != 1 || m1.CloseCount != 1 || m1.SkippedStale != 2 {
		t.Errorf("counts mismatch: %+v", m1)
	}

	md := RenderMarkdown(m1)
	for _, want := range []string{
		"# Question map\n",
		"Open: 3 (dispatch: 2, open-to-human: 1, recommended closes: 1, skipped stale: 2)",
		"## Recommended closes\n",
		"- Q1 — c0100: Drop c0100? (recommended: Drop c0100 as moot.)",
		"### Q1 — c0100 (dispatch: Q1) [recommended close]",
		"- Recommendation: none stated",
		"- Reply: `Q2: <decision>`",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}

	emptyMD := RenderMarkdown(Build(nil, nil, 0))
	if !strings.Contains(emptyMD, "Open: 0") || !strings.Contains(emptyMD, "No open questions.") {
		t.Errorf("empty markdown unexpected:\n%s", emptyMD)
	}
}

func TestIsInlineRuled(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"empty", "", true},
		{"whitespace", "  \n\t\n", true},
		{"heading only fails closed", "# Questions\n", false},
		{"answered single section", "## Q1: Proceed?\n**Answer:** yes\n", true},
		{"inline RULED marker", "## Q1: Proceed?\nRULED 2026-12-28: yes.\n", true},
		{"inline Ruled user marker", "## Q1: Proceed?\nRuled (user, 2026-12-28): Option A.\n", true},
		{"unanswered single section", "## Q1: Proceed?\nPick A or B.\n", false},
		{"multi-section all resolved mixed", "## Q1: First?\n**Answer:** A\n## Q2: Second?\nRULED 2026-12-28: B\n", true},
		{"multi-section one unresolved fails closed", "## Q1: First?\nRULED 2026-12-28: A\n## Q2: Second?\nStill open.\n", false},
		{"headingless inline ruled", "Should we ship?\nRULED 2026-12-28: yes.\n", true},
		{"headingless unanswered", "Should we ship?\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := IsInlineRuled(tc.raw); got != tc.want {
				t.Fatalf("IsInlineRuled(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestAllOpenHumanRuled(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		doc  string
		want bool
	}{
		{"absent section", "# f0010\n\n## Problem\nTest.\n", false},
		{"none section", "# f0010\n\n## Open to the human\nnone\n", false},
		{"empty section", "# f0010\n\n## Open to the human\n\n## Verification log\n", false},
		{"all ruled", "# f0010\n\n## Open to the human\n- F1: Pick A or B.\n  Ruled (user, 2026-12-28): A.\n- F2: Inline.\n  RULED 2026-12-28: B.\n", true},
		{"one unruled remains", "# f0010\n\n## Open to the human\n- F1: Pick A or B.\n  Ruled (user, 2026-12-28): A.\n- F2: Still open.\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := AllOpenHumanRuled(tc.doc); got != tc.want {
				t.Fatalf("AllOpenHumanRuled(%s) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestLatestRulingCommitUnix(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		patch string
		want  int64
	}{
		{"empty", "", 0},
		{"no ruling lines", "ZN_COMMIT 1700000200\n+++ b/f0010.md\n+Just a normal line\n", 0},
		{"removed ruling line ignored", "ZN_COMMIT 1700000200\n-Ruled (user, 2026-12-28): old\n", 0},
		{"plus-plus-plus header ignored", "ZN_COMMIT 1700000200\n+++ Ruled (user, 2026-12-28): fake\n", 0},
		{"scope decision newest wins", "ZN_COMMIT 1700000300\n+Unrelated edit\nZN_COMMIT 1700000200\n+Scope decision (user, 2026-12-28): proceed\nZN_COMMIT 1700000100\n+Ruled (user, 2026-12-27): older\n", 1700000200},
		{"decided with user", "ZN_COMMIT 1700000400\n+Decided with the user (2026-12-28): yes\n", 1700000400},
		{"approval decision", "ZN_COMMIT 1700000500\n+Approval decision (user, 2026-12-28): approved\n", 1700000500},
		{"avoid override", "ZN_COMMIT 1700000600\n+Avoid override (user, 2026-12-28): allowed\n", 1700000600},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := LatestRulingCommitUnix(tc.patch); got != tc.want {
				t.Fatalf("LatestRulingCommitUnix(%s) = %d, want %d", tc.name, got, tc.want)
			}
		})
	}
}
