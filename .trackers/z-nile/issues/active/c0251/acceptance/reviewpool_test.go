package guardutil

import (
	"testing"
)

func TestC0251AC2_ReviewPool(t *testing.T) {
	t.Parallel()

	fams := map[string][]string{
		"opus":          {"claude-opus-"},
		"fable":         {"claude-fable-"},
		"gemini-neon":   {"gemini-4-neon"},
		"gemini-carbon": {"gemini-4-carbon"},
		"kimi":          {"kimi-"},
	}

	candidates := []Spec{
		{CLI: "claude", Model: "claude-opus-5-5", Effort: "high"},
		{CLI: "claude", Model: "claude-opus-5-6", Effort: "high"},
		{CLI: "agy", Model: "gemini-4-neon-high"},
		{CLI: "kimi", Model: "kimi-code-k3.1-pro"},
		{CLI: "agent", Model: "unknown-vendor-1"},
		{CLI: "claude", Model: "claude-fable-5-2", Effort: "high"},
	}

	// Author: claude-opus-5-5 (opus). Prior reviewer: gemini-4-neon-medium (gemini-neon).
	// Expected tier order:
	//   Tier 1 (differs from author & prior): kimi-code-k3.1-pro, claude-fable-5-2 (stable order)
	//   Tier 2 (differs from author only, or unknown family): gemini-4-neon-high, unknown-vendor-1
	//   Tier 3 (author family, non-exact before exact): claude-opus-5-6, claude-opus-5-5
	picks := OrderReviewPool(candidates, fams, []string{"claude-opus-5-5"}, []string{"gemini-4-neon-medium"})
	if len(picks) != len(candidates) {
		t.Fatalf("OrderReviewPool dropped candidates: got %d, want %d", len(picks), len(candidates))
	}

	wantModels := []string{
		"kimi-code-k3.1-pro",
		"claude-fable-5-2",
		"gemini-4-neon-high",
		"unknown-vendor-1",
		"claude-opus-5-6",
		"claude-opus-5-5",
	}
	wantTiers := []int{1, 1, 2, 2, 3, 3}
	for i := range wantModels {
		if picks[i].Spec.Model != wantModels[i] || picks[i].Tier != wantTiers[i] {
			t.Fatalf("pick[%d] = (%s, tier %d), want (%s, tier %d)",
				i, picks[i].Spec.Model, picks[i].Tier, wantModels[i], wantTiers[i])
		}
	}
	if picks[4].Exact || !picks[4].Spec.SameAsAuthor || picks[4].Spec.Writer != "claude-opus-5-5" {
		t.Fatalf("non-exact Tier 3 pick = %+v, want Exact=false SameAsAuthor=true Writer=claude-opus-5-5", picks[4])
	}
	if !picks[5].Exact || !picks[5].Spec.SameAsAuthor || picks[5].Spec.Writer != "claude-opus-5-5" {
		t.Fatalf("exact Tier 3 pick = %+v, want Exact=true SameAsAuthor=true Writer=claude-opus-5-5", picks[5])
	}

	// Unknown author: every candidate is Tier 1 in original order, none SameAsAuthor.
	noAuthor := OrderReviewPool(candidates[:3], fams, nil, nil)
	for i, p := range noAuthor {
		if p.Tier != 1 || p.Spec.SameAsAuthor {
			t.Fatalf("no-author pick[%d] = (tier %d, same=%v), want (1, false)", i, p.Tier, p.Spec.SameAsAuthor)
		}
	}

	// Empty [families] falls back to IdentityOf(m).Family, preserving Tier 1/2/3 separation.
	noFams := OrderReviewPool(
		[]Spec{
			{CLI: "claude", Model: "claude-opus-5-5", Effort: "high"},
			{CLI: "agy", Model: "gemini-4-neon-high"},
			{CLI: "kimi", Model: "kimi-code-k3.1-pro"},
		},
		nil,
		[]string{"claude-opus-5-5-low"},
		[]string{"gemini-4-neon-medium"},
	)
	if len(noFams) != 3 || noFams[0].Spec.Model != "kimi-code-k3.1-pro" || noFams[0].Tier != 1 ||
		noFams[1].Spec.Model != "gemini-4-neon-high" || noFams[1].Tier != 2 ||
		noFams[2].Spec.Model != "claude-opus-5-5" || noFams[2].Tier != 3 || !noFams[2].Spec.SameAsAuthor {
		t.Fatalf("empty families fallback got %+v", noFams)
	}

	// PickReviewerWithPriors rotates away from prior reviewer family.
	layer, err := Parse(`
[families]
opus = ["claude-opus-"]
gemini-neon = ["gemini-4-neon"]
kimi = ["kimi-"]

[clis.claude]
heavy = { model = "claude-opus-5-5", effort = "high" }
[clis.agy]
heavy = { model = "gemini-4-neon-high" }
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }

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
		t.Fatalf("parse pool fixture: %v", err)
	}
	picked, _, err := PickReviewerWithPriors(
		[]ModelsLayer{layer},
		[]string{"claude", "agy", "kimi"},
		"design-review",
		"normal",
		[]string{"claude-opus-5-5"},
		[]string{"gemini-4-neon-high"},
		func(string) bool { return true },
	)
	if err != nil || picked == nil || picked.Spec.CLI != "kimi" || picked.Tier != 1 {
		t.Fatalf("PickReviewerWithPriors = %+v err=%v, want kimi at tier 1", picked, err)
	}
}
