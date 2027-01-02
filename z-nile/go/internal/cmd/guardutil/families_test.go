package guardutil

import (
	"strings"
	"testing"
)

func TestFamiliesAndFrontierEdgeCases(t *testing.T) {
	t.Parallel()

	// Tie-breaking by sorted family name when two families share equal prefix lengths.
	fams := map[string][]string{
		"beta":  {"foo-"},
		"alpha": {"foo-"},
	}
	if got := FamilyOf("foo-1", fams); got != "alpha" {
		t.Fatalf("FamilyOf equal-length tie = %q, want alpha", got)
	}

	// Empty reviewModels with non-empty frontier fails with no-frontier-review.
	ok, prob := CheckFrontier(nil, []string{"claude-opus-5-5"})
	if ok || !strings.Contains(prob, "no-frontier-review") {
		t.Fatalf("CheckFrontier(nil, frontier) = (%v, %q), want no-frontier-review", ok, prob)
	}

	// Case-insensitive @effort matching in IsFrontier.
	if !IsFrontier("GROK-4.7", "XHIGH", []string{"grok-4.7@xhigh"}) {
		t.Fatalf("expected case-insensitive IsFrontier match")
	}

	// OrderReviewPool with empty authors but non-empty priors places prior family in Tier 2.
	picks := OrderReviewPool(
		[]Spec{
			{CLI: "agy", Model: "gemini-4-neon-high"},
			{CLI: "kimi", Model: "kimi-code-k3.1-pro"},
		},
		map[string][]string{"gemini-neon": {"gemini-4-neon"}, "kimi": {"kimi-"}},
		nil,
		[]string{"gemini-4-neon-medium"},
	)
	if len(picks) != 2 || picks[0].Spec.CLI != "kimi" || picks[0].Tier != 1 || picks[1].Spec.CLI != "agy" || picks[1].Tier != 2 {
		t.Fatalf("empty authors with priors got %+v", picks)
	}

	// Unmapped model reviewing itself lands in Tier 3 (Exact=true, SameAsAuthor=true) (F4).
	unmapped := OrderReviewPool(
		[]Spec{{CLI: "agy", Model: "gpt-oss-120b"}},
		map[string][]string{"opus": {"claude-opus-"}},
		[]string{"gpt-oss-120b"},
		nil,
	)
	if len(unmapped) != 1 || unmapped[0].Tier != 3 || !unmapped[0].Exact || !unmapped[0].Spec.SameAsAuthor || unmapped[0].Spec.Writer != "gpt-oss-120b" {
		t.Fatalf("unmapped self-review got %+v, want Tier 3 Exact SameAsAuthor", unmapped)
	}

	// Multi-entry CLI list steps past non-exact same-[families] entry to cross-family entry (F4).
	layer, err := Parse(`
[families]
opus = ["claude-opus-"]
fable = ["claude-fable-"]

[clis.claude]
heavy = ["claude-opus-5-5-high", "claude-opus-5-6-high", "claude-fable-5-2-high"]

[activities.idea]
max_tokens = 1000
all = "heavy"
[activities.idea-challenge]
max_tokens = 1000
all = "heavy"
[activities.design]
max_tokens = 1000
all = "heavy"
[activities.design-review]
max_tokens = 1000
all = "heavy"
[activities.raft]
max_tokens = 1000
all = "heavy"
[activities.raft-review]
max_tokens = 1000
all = "heavy"
[activities.code]
max_tokens = 1000
all = "heavy"
[activities.final-review]
max_tokens = 1000
all = "heavy"
[activities.approve]
max_tokens = 1000
all = "heavy"
`, ".models.toml")
	if err != nil {
		t.Fatalf("parse multi-entry fixture: %v", err)
	}
	sp, why, err := ResolveReview([]ModelsLayer{layer}, "claude", "design-review", "normal", []string{"claude-opus-5-5"}, "")
	if err != nil || sp == nil || sp.Model != "claude-fable-5-2" || sp.SameAsAuthor {
		t.Fatalf("ResolveReview multi-entry = %+v why=%q err=%v, want claude-fable-5-2 SameAsAuthor=false", sp, why, err)
	}
	picked, _, err := PickReviewer([]ModelsLayer{layer}, []string{"claude"}, "design-review", "normal", []string{"claude-opus-5-5"}, func(string) bool { return true })
	if err != nil || picked == nil || picked.Model != sp.Model || picked.SameAsAuthor != sp.SameAsAuthor {
		t.Fatalf("PickReviewer disagreed with ResolveReview: picked=%+v resolved=%+v err=%v", picked, sp, err)
	}
}
