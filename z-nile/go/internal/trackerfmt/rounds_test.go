package trackerfmt

import "testing"

func TestMaxDesignN(t *testing.T) {
	t.Parallel()
	if n, ok := MaxDesignN(nil); ok || n != 0 {
		t.Fatalf("nil: got (%d, %v), want (0, false)", n, ok)
	}
	entries := []ReworkEntry{
		{N: 1, Stage: "idea"},
		{N: 2, Stage: "code"},
	}
	if n, ok := MaxDesignN(entries); ok || n != 0 {
		t.Fatalf("no design entries: got (%d, %v), want (0, false)", n, ok)
	}
	entries = append(entries,
		ReworkEntry{N: 3, Stage: "design"},
		ReworkEntry{N: 4, Stage: "idea"},
		ReworkEntry{N: 5, Stage: "design"},
	)
	if n, ok := MaxDesignN(entries); !ok || n != 5 {
		t.Fatalf("multiple design entries: got (%d, %v), want (5, true)", n, ok)
	}
}

func TestReadyToDraftCommit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		history []DocDesignCommit
		want    string
	}{
		{"empty", nil, ""},
		{"single draft", []DocDesignCommit{{SHA: "a", Design: "draft"}}, ""},
		{"single ready", []DocDesignCommit{{SHA: "a", Design: "ready"}}, ""},
		{"never ready", []DocDesignCommit{
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "draft"},
			{SHA: "a", Design: ""},
		}, ""},
		{"currently ready", []DocDesignCommit{
			{SHA: "d", Design: "ready"},
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "ready"},
			{SHA: "a", Design: "draft"},
		}, ""},
		{"single reopen", []DocDesignCommit{
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "ready"},
			{SHA: "a", Design: "draft"},
		}, "c"},
		{"doc edit after reopen", []DocDesignCommit{
			{SHA: "d", Design: "draft"},
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "ready"},
			{SHA: "a", Design: "draft"},
		}, "c"},
		{"second reopen picks newest", []DocDesignCommit{
			{SHA: "f", Design: "draft"},
			{SHA: "e", Design: "draft"},
			{SHA: "d", Design: "ready"},
			{SHA: "c", Design: "draft"},
			{SHA: "b", Design: "ready"},
			{SHA: "a", Design: "draft"},
		}, "e"},
		{"non-draft after ready ignored", []DocDesignCommit{
			{SHA: "d", Design: "draft"},
			{SHA: "c", Design: "preparing"},
			{SHA: "b", Design: "ready"},
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ReadyToDraftCommit(tc.history); got != tc.want {
				t.Errorf("ReadyToDraftCommit() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEligibleCapVerification(t *testing.T) {
	t.Parallel()
	rev := "# Review 002\n\n### F1 [high] Fix me\n### F2 [medium] Fix me too\n\nVerdict: changes\n"
	refAllFixed := "- F1: fixed abc; consequences: none\n- F2: fixed def; consequences: none\n"
	docClean := "## Open to the human\nnone\n"
	base := &RoundInfo{
		Number:    2,
		File:      "design-review-002.md",
		Verdict:   "changes",
		Responded: true,
		Answered:  true,
		Serious:   true,
	}

	cases := []struct {
		name   string
		latest *RoundInfo
		cap    int
		review string
		refute string
		doc    string
		want   bool
	}{
		{"eligible exact cap all fixed", base, 2, rev, refAllFixed, docClean, true},
		{"nil latest", nil, 2, rev, refAllFixed, docClean, false},
		{"cap zero", &RoundInfo{Number: 0, Verdict: "changes", Responded: true, Answered: true}, 0, rev, refAllFixed, docClean, false},
		{"below cap", &RoundInfo{Number: 1, Verdict: "changes", Responded: true, Answered: true}, 2, rev, refAllFixed, docClean, false},
		{"above cap N+1 rejected", &RoundInfo{Number: 3, Verdict: "changes", Responded: true, Answered: true}, 2, rev, refAllFixed, docClean, false},
		{"malformed", &RoundInfo{Number: 2, Verdict: "changes", Responded: true, Answered: true, Malformed: "bad"}, 2, rev, refAllFixed, docClean, false},
		{"approve verdict", &RoundInfo{Number: 2, Verdict: "approve", Responded: true, Answered: true}, 2, rev, refAllFixed, docClean, false},
		{"revise verdict", &RoundInfo{Number: 2, Verdict: "revise", Responded: true, Answered: true}, 2, rev, refAllFixed, docClean, false},
		{"not responded", &RoundInfo{Number: 2, Verdict: "changes", Responded: false, Answered: true}, 2, rev, refAllFixed, docClean, false},
		{"not answered", &RoundInfo{Number: 2, Verdict: "changes", Responded: true, Answered: false}, 2, rev, refAllFixed, docClean, false},
		{"zero findings", base, 2, "# Review 002\n\nVerdict: changes\n", refAllFixed, docClean, false},
		{"refuted finding", base, 2, rev, "- F1: fixed abc; consequences: none\n- F2: refuted: no\n", docClean, false},
		{"deferred finding", base, 2, rev, "- F1: fixed abc; consequences: none\n- F2: deferred c0099: later\n", docClean, false},
		{"dropped finding", base, 2, rev, "- F1: fixed abc; consequences: none\n- F2: dropped l0001: nwd\n", docClean, false},
		{"added finding", base, 2, rev, "- F1: fixed abc; consequences: none\n- F2: added c0099: later\n", docClean, false},
		{"other finding", base, 2, rev, "- F1: fixed abc; consequences: none\n- F2: something else\n", docClean, false},
		{"unanswered finding", base, 2, rev, "- F1: fixed abc; consequences: none\n", docClean, false},
		{"judged fail", base, 2, rev + "\n- JC1: fail\n", refAllFixed, docClean, false},
		{"open human bullet", base, 2, rev, refAllFixed, "## Open to the human\n- F9: unruled\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := EligibleCapVerification(tc.latest, tc.cap, tc.review, tc.refute, tc.doc); got != tc.want {
				t.Errorf("EligibleCapVerification() = %v, want %v", got, tc.want)
			}
		})
	}
}
