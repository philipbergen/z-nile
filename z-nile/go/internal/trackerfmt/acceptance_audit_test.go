package trackerfmt

import (
	"slices"
	"strings"
	"testing"
)

func TestOverridesOfAndEqual(t *testing.T) {
	t.Parallel()
	makeDoc := func(ov string) string {
		return "## Problem\n- x\n\n## Regression guard\n" + ov + "\n\n## Test plan\n- y\n"
	}

	t.Run("identical single-line none", func(t *testing.T) {
		t.Parallel()
		a := OverridesOf(makeDoc("Overrides: none"))
		b := OverridesOf(makeDoc("Overrides: none"))
		if !a.OK || !a.IsNone || !OverridesEqual(a, b) {
			t.Fatalf("expected equal OK none overrides: a=%+v b=%+v", a, b)
		}
	})

	t.Run("multi-line sub-bullet edit detected", func(t *testing.T) {
		t.Parallel()
		base := OverridesOf(makeDoc("Overrides:\n  - `tests/acceptance/c0001/a.spec.luau` — reason one"))
		tip := OverridesOf(makeDoc("Overrides:\n  - `tests/acceptance/c0001/a.spec.luau` — reason two"))
		if !base.OK || !tip.OK {
			t.Fatalf("expected OK overrides: base=%+v tip=%+v", base, tip)
		}
		if OverridesEqual(base, tip) {
			t.Fatalf("expected sub-bullet change to differ: base=%+v tip=%+v", base, tip)
		}
	})

	t.Run("missing section vs valid fails equal", func(t *testing.T) {
		t.Parallel()
		base := OverridesOf("## Problem\n- x\n")
		tip := OverridesOf(makeDoc("Overrides: none"))
		if base.OK || OverridesEqual(base, tip) {
			t.Fatalf("expected missing Regression guard to be !OK and unequal")
		}
	})
}

func TestParseAcceptanceAudits(t *testing.T) {
	t.Parallel()

	t.Run("ignores fenced backtick and tilde blocks", func(t *testing.T) {
		t.Parallel()
		review := strings.Join([]string{
			"# Review",
			"```",
			"Acceptance audit: c0001 pass — acceptance/a_test.go: fenced1",
			"```",
			"~~~md",
			"Acceptance audit: c0001 fail — acceptance/a_test.go: fenced2",
			"~~~",
			"Verdict: approve",
		}, "\n")
		audits, prob := ParseAcceptanceAudits(review, []string{"c0001"})
		if prob != "" || len(audits) != 0 {
			t.Fatalf("expected fenced lines ignored, got audits=%+v prob=%q", audits, prob)
		}
	})

	t.Run("bare line allowed only for single-member raft", func(t *testing.T) {
		t.Parallel()
		review := "Acceptance audit: pass — acceptance/a_test.go: preserves AC1\n"
		audits, prob := ParseAcceptanceAudits(review, []string{"c0001"})
		if prob != "" || len(audits) != 1 || audits[0].IssueID != "c0001" || audits[0].Status != "pass" {
			t.Fatalf("single-member bare failed: audits=%+v prob=%q", audits, prob)
		}
		_, prob = ParseAcceptanceAudits(review, []string{"c0001", "c0002"})
		if prob == "" || !strings.Contains(prob, "multi-member") {
			t.Fatalf("expected multi-member bare refusal, got %q", prob)
		}
	})

	t.Run("accepts markdown decorations and ascii separators", func(t *testing.T) {
		t.Parallel()
		review := strings.Join([]string{
			"- **Acceptance audit:** c0001 pass - acceptance/a_test.go: ok",
			"> `Acceptance audit: c0002 pass: acceptance/b_test.go ok`",
		}, "\n")
		audits, prob := ParseAcceptanceAudits(review, []string{"c0001", "c0002"})
		if prob != "" || len(audits) != 2 {
			t.Fatalf("expected 2 audits, got audits=%+v prob=%q", audits, prob)
		}
		if audits[0].IssueID != "c0001" || audits[1].IssueID != "c0002" {
			t.Fatalf("unexpected ids: %+v", audits)
		}
	})

	t.Run("rejects unknown id, bad status, empty reason, missing separator", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			line string
		}{
			{"unknown id", "Acceptance audit: c9999 pass — acceptance/a_test.go: nope"},
			{"bad status", "Acceptance audit: c0001 maybe — acceptance/a_test.go: nope"},
			{"empty reason", "Acceptance audit: c0001 pass —   "},
			{"missing separator", "Acceptance audit: c0001 pass acceptance/a_test.go"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				_, prob := ParseAcceptanceAudits(tc.line, []string{"c0001"})
				if prob == "" {
					t.Fatalf("expected parse refusal for %q", tc.line)
				}
			})
		}
	})

	t.Run("rejects conflicting pass and fail entries", func(t *testing.T) {
		t.Parallel()
		review := strings.Join([]string{
			"Acceptance audit: c0001 pass — acceptance/a_test.go: ok",
			"Acceptance audit: c0001 fail — acceptance/b_test.go: weakened",
		}, "\n")
		audits, prob := ParseAcceptanceAudits(review, []string{"c0001"})
		if len(audits) != 2 || prob == "" || !strings.Contains(strings.ToLower(prob), "fail") {
			t.Fatalf("expected conflict refusal mentioning fail, got audits=%+v prob=%q", audits, prob)
		}
	})
}

func TestHasAdaptationGuessAndTokenBounds(t *testing.T) {
	t.Parallel()
	guesses := []Guess{
		{ID: "G1", Step: "design", Open: "acceptance/foo.go", Chose: "keep"},
		{ID: "G2", Step: "build", Open: "acceptance/foo.go.bak", Chose: "ignore backup"},
		{ID: "G3", Step: "build", Open: "sandbox quirk", Chose: "adapt acceptance/foo.go minimally"},
	}
	g, ok := HasAdaptationGuess(guesses, "acceptance/foo.go")
	if !ok || g.ID != "G3" {
		t.Fatalf("expected G3 (skipping design G1 and prefix-collision G2), got %+v ok=%v", g, ok)
	}
	if _, ok := HasAdaptationGuess(guesses[:2], "acceptance/foo.go"); ok {
		t.Fatalf("expected prefix collision acceptance/foo.go.bak not to match acceptance/foo.go")
	}
}

func TestCheckAcceptanceAdaptations(t *testing.T) {
	t.Parallel()
	baseOv := OverridesOf("## Regression guard\nOverrides: none\n")
	baseChange := AcceptanceChange{
		IssueID: "c0001",
		RelPath: "acceptance/a_test.go",
		Status:  "M",
		OldMode: "100644",
		NewMode: "100644",
		OldBlob: "aaa",
		NewBlob: "bbb",
	}

	t.Run("all-member validation allows sibling audit during through landing", func(t *testing.T) {
		t.Parallel()
		res := CheckAcceptanceAdaptations(AcceptanceGateInput{
			Changes:        []AcceptanceChange{baseChange},
			GuessesByIssue: map[string][]Guess{"c0001": {{ID: "G1", Step: "build", Open: "acceptance/a_test.go", Chose: "minimal"}}},
			AllMemberIDs:   []string{"c0001", "c0002"},
			TargetIDs:      []string{"c0001"},
			ReviewText:     "Acceptance audit: c0001 pass — acceptance/a_test.go: ok\nAcceptance audit: c0002 pass — acceptance/b_test.go: ok\n",
			ReviewName:     "final-review-001.md",
			BaseOverrides:  map[string]Overrides{"c0001": baseOv},
			TipOverrides:   map[string]Overrides{"c0001": baseOv},
		})
		if len(res.Problems) != 0 || len(res.ApprovalProblems) != 0 {
			t.Fatalf("expected clean pass, got problems=%v approval=%v", res.Problems, res.ApprovalProblems)
		}
		if len(res.Reports) != 1 || res.Reports[0].GuessID != "G1" || res.Reports[0].AuditStatus != "pass" {
			t.Fatalf("unexpected report: %+v", res.Reports)
		}
	})

	t.Run("non-target change, symlink mode swap, and case variant refused", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			ch   AcceptanceChange
			want string
		}{
			{"outside target", AcceptanceChange{IssueID: "c0002", RelPath: "acceptance/b_test.go", Status: "M", OldMode: "100644", NewMode: "100644"}, "outside"},
			{"symlink mode swap", AcceptanceChange{IssueID: "c0001", RelPath: "acceptance/a_test.go", Status: "M", OldMode: "100644", NewMode: "120000"}, "non-regular"},
			{"case variant", AcceptanceChange{IssueID: "c0001", RelPath: "Acceptance/a_test.go", Status: "M", OldMode: "100644", NewMode: "100644"}, "case variant"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				res := CheckAcceptanceAdaptations(AcceptanceGateInput{
					Changes:      []AcceptanceChange{tc.ch},
					AllMemberIDs: []string{"c0001", "c0002"},
					TargetIDs:    []string{"c0001"},
				})
				if len(res.Problems) == 0 || !strings.Contains(strings.ToLower(strings.Join(res.Problems, "\n")), tc.want) {
					t.Fatalf("expected problem containing %q, got %v", tc.want, res.Problems)
				}
			})
		}
	})

	t.Run("post-approval edit goes strictly to ApprovalProblems not Problems", func(t *testing.T) {
		t.Parallel()
		res := CheckAcceptanceAdaptations(AcceptanceGateInput{
			Changes:           []AcceptanceChange{baseChange},
			GuessesByIssue:    map[string][]Guess{"c0001": {{ID: "G1", Step: "build", Open: "acceptance/a_test.go", Chose: "minimal"}}},
			AllMemberIDs:      []string{"c0001"},
			TargetIDs:         []string{"c0001"},
			ReviewText:        "Acceptance audit: c0001 pass — acceptance/a_test.go: ok\n",
			ReviewName:        "final-review-001.md",
			BaseOverrides:     map[string]Overrides{"c0001": baseOv},
			TipOverrides:      map[string]Overrides{"c0001": baseOv},
			PostApprovalEdits: map[string][]string{"c0001": {"acceptance/a_test.go"}},
		})
		if len(res.Problems) != 0 {
			t.Fatalf("expected empty Problems, got %v", res.Problems)
		}
		if !slices.ContainsFunc(res.ApprovalProblems, func(s string) bool { return strings.Contains(s, "acceptance/a_test.go") }) {
			t.Fatalf("expected ApprovalProblems naming acceptance/a_test.go, got %v", res.ApprovalProblems)
		}
		if !res.Reports[0].NeedsReapproval {
			t.Fatalf("expected NeedsReapproval=true")
		}
	})

	t.Run("fail audit blocks even with zero changes", func(t *testing.T) {
		t.Parallel()
		res := CheckAcceptanceAdaptations(AcceptanceGateInput{
			AllMemberIDs: []string{"c0001"},
			TargetIDs:    []string{"c0001"},
			ReviewText:   "Acceptance audit: c0001 fail — acceptance/a_test.go: weakened\n",
			ReviewName:   "final-review-001.md",
		})
		if len(res.Problems) == 0 || !strings.Contains(strings.ToLower(res.Problems[0]), "fail") {
			t.Fatalf("expected fail problem with zero changes, got %v", res.Problems)
		}
		lines := FormatAcceptanceSummary(res, "final-review-001.md")
		if len(lines) != 1 || !strings.Contains(lines[0], "fail") {
			t.Fatalf("expected summary line for orphan fail audit, got %v", lines)
		}
	})

	t.Run("empty result formats nil", func(t *testing.T) {
		t.Parallel()
		if got := FormatAcceptanceSummary(AcceptanceGateResult{}, "final-review-001.md"); got != nil {
			t.Fatalf("expected nil summary when empty, got %v", got)
		}
	})
}
