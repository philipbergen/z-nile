package guardutil_test

// c0801 (sequestered): strict preference order replaces f0661 ticket-index rotation in guardutil.
// check.sh overlays this file into internal/cmd/guardutil (`go test -overlay`); it uses only exported API.

import (
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
)

const c0801Table = `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = ["claude-sonnet-5-5", "claude-haiku-5-5"]
heavy = ["claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"]
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.agent]
xlight = ["grok-4.7", "gemini-4-hydrogen"]
light = ["claude-sonnet-5-5", "gemini-4-neon"]
heavy = ["gemini-4-neon", "claude-opus-5-5", "claude-opus-5-5", "gemini-4-neon"]
ultra = ["claude-fable-5-2", "gemini-4-carbon"]
max_calls = 200
max_minutes = 240
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

func TestC0801AC1_StrictPreferenceOrder(t *testing.T) {
	t.Parallel()
	layer, err := g.Parse(c0801Table, ".models.toml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	layers := []g.ModelsLayer{layer}
	if _, err := g.Config(layers); err != nil {
		t.Fatalf("Config: %v", err)
	}

	// PickIndex always selects the first entry (index 0) regardless of activity, turn, or list length.
	for _, act := range []string{"", "idea", "idea-challenge", "design", "design-review", "raft", "code", "final-review", "approve", "design-answer", "final-answer"} {
		for _, turn := range []int{0, 1, 2, 3, 7, 13, 21, 661} {
			for _, n := range []int{0, 1, 2, 3, 4} {
				if got := g.PickIndex(act, turn, n); got != 0 {
					t.Errorf("PickIndex(%q, %d, %d) = %d, want 0", act, turn, n, got)
				}
			}
		}
	}

	// Writers and bare aliases always resolve entry 1 on every turn.
	for _, turn := range []int{0, 1, 2, 3, 13, 21, 661} {
		sp, why, err := g.ResolveActivityAt(layers, "claude", "design", "normal", "", "", turn)
		if err != nil || sp == nil || sp.Model != "claude-opus-5-5" || sp.Entry != 1 || sp.Entries != 3 {
			t.Errorf("claude design/normal turn %d = %+v why=%q err=%v, want claude-opus-5-5 entry 1/3", turn, sp, why, err)
		}
		ag, why, err := g.ResolveActivityAt(layers, "agent", "design", "normal", "", "", turn)
		if err != nil || ag == nil || ag.Model != "gemini-4-neon" || ag.Entry != 1 || ag.Entries != 4 {
			t.Errorf("agent design/normal turn %d = %+v why=%q err=%v, want gemini-4-neon entry 1/4", turn, ag, why, err)
		}
		cd, why, err := g.ResolveActivityAt(layers, "claude", "code", "normal", "", "", turn)
		if err != nil || cd == nil || cd.Model != "claude-sonnet-5-5" || cd.Entry != 1 || cd.Entries != 2 {
			t.Errorf("claude code/normal turn %d = %+v why=%q err=%v, want claude-sonnet-5-5 entry 1/2", turn, cd, why, err)
		}
	}
	aliasSpec, why, err := g.ResolveAlias(layers, "claude", "heavy")
	if err != nil || aliasSpec == nil || aliasSpec.Model != "claude-opus-5-5" || aliasSpec.Entry != 1 || aliasSpec.Entries != 3 {
		t.Errorf("claude alias heavy = %+v why=%q err=%v, want claude-opus-5-5 entry 1/3", aliasSpec, why, err)
	}

	// Reviews pick entry 1 when no author matches, the first non-author entry otherwise,
	// or entry 1 marked SameAsAuthor when every entry matches an author.
	for _, turn := range []int{0, 1, 2, 13, 661} {
		rv, why, err := g.ResolveReviewAt(layers, "claude", "design-review", "normal", nil, "", turn)
		if err != nil || rv == nil || rv.Model != "claude-opus-5-5" || rv.Entry != 1 || rv.SameAsAuthor {
			t.Errorf("turn %d review no author = %+v why=%q err=%v, want opus entry 1", turn, rv, why, err)
		}
		rv, why, err = g.ResolveReviewAt(layers, "claude", "design-review", "normal", []string{"claude-opus-5-5-high"}, "", turn)
		if err != nil || rv == nil || rv.Model != "claude-sonnet-5-5" || rv.Entry != 2 || rv.SameAsAuthor {
			t.Errorf("turn %d review author opus = %+v why=%q err=%v, want sonnet entry 2", turn, rv, why, err)
		}
		rv, why, err = g.ResolveReviewAt(layers, "claude", "design-review", "normal", []string{"claude-opus-5-5", "claude-sonnet-5-5"}, "", turn)
		if err != nil || rv == nil || rv.Model != "claude-haiku-5-5" || rv.Entry != 3 || rv.SameAsAuthor {
			t.Errorf("turn %d review authors opus+sonnet = %+v why=%q err=%v, want haiku entry 3", turn, rv, why, err)
		}
		rv, why, err = g.ResolveReviewAt(layers, "claude", "design-review", "normal", []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"}, "", turn)
		if err != nil || rv == nil || rv.Model != "claude-opus-5-5" || rv.Entry != 1 || !rv.SameAsAuthor {
			t.Errorf("turn %d review all authors = %+v why=%q err=%v, want opus entry 1 same-model", turn, rv, why, err)
		}
	}

	// FallbackSpecsAt and WaitingAt stay on entry 1 across turns.
	for _, turn := range []int{0, 1, 2, 7} {
		fbs, err := g.FallbackSpecsAt(layers, "agent", "design", "normal", nil, turn)
		if err != nil || len(fbs) != 1 || fbs[0].CLI != "claude" || fbs[0].Model != "claude-opus-5-5" {
			t.Errorf("turn %d FallbackSpecsAt = %+v err=%v, want [claude opus]", turn, fbs, err)
		}
		wait, err := g.WaitingAt(layers, "idea-challenge", "normal", turn)
		if err != nil || !strings.Contains(wait, "agent running claude-sonnet-5-5") {
			t.Errorf("turn %d WaitingAt = %q err=%v, want agent running claude-sonnet-5-5", turn, wait, err)
		}
	}
}
