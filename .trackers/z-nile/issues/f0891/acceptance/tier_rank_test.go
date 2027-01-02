package guardutil_test

// f0891 AC1 (sequestered): ModelTierRank, SessionSatisfies, ResolveActivityWithConsent,
// ResolveActivityPreferredWithConsent, ResolveReviewWithConsent, and CanListWithConsent.
// Overlaid into z-nile/go/internal/cmd/guardutil.

import (
	"slices"
	"testing"

	g "znile/internal/cmd/guardutil"
)

const f0891CatalogModelsTOML = `
[catalog]
xlight = ["gemini-helium-low", "grok-4.7"]
light = ["gemini-helium-medium", "gemini-4-neon-low", "grok-4.7-high"]
heavy = ["gemini-helium-high", "gemini-4-neon-medium"]
ultra = ["gemini-helium-xhigh", "gemini-4-neon-high", "gemini-4-carbon-medium"]

[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-", "gemini-4-carbon-medium"]
xlight = { model = "gemini-helium-high" }
light = { model = "gemini-helium-xhigh" }
heavy = { model = "gemini-4-neon-medium" }
ultra = { model = "gemini-4-neon-high" }

[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-medium" }

[activities.idea]
max_tokens = 500000
easy = "xlight"
normal = "light"
risky = "light"
[activities.idea-challenge]
max_tokens = 500000
easy = "light"
normal = "light"
risky = "heavy"
[activities.design]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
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
easy = "light"
normal = "heavy"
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

const f0891FallbackModelsTOML = `
[clis.agy]
xlight = ["gemini-helium-low"]
light = ["gemini-helium-medium", "gemini-4-neon-low"]
heavy = ["gemini-4-neon-low", "gemini-4-neon-medium"]
ultra = ["gemini-4-neon-high"]

[clis.agy.review]
light = { model = "gemini-4-carbon-review" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
all = "heavy"
[activities.design-review]
max_tokens = 3000000
all = "heavy"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "heavy"
[activities.code]
max_tokens = 12000000
all = "heavy"
[activities.final-review]
max_tokens = 3000000
all = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

func TestF0891AC1_TierRankAndResolution(t *testing.T) {
	t.Parallel()
	catLayer, err := g.Parse(f0891CatalogModelsTOML, ".models.toml")
	if err != nil {
		t.Fatalf("parse catalog toml: %v", err)
	}
	catLayers := []g.ModelsLayer{catLayer}
	catCfg, err := g.Config(catLayers)
	if err != nil {
		t.Fatalf("config catalog toml: %v", err)
	}

	// [catalog] tier ranking: gemini-helium-high sits at [clis.agy].xlight but [catalog].heavy (3).
	if rank, ok := g.ModelTierRank(catCfg, "agy", "gemini-helium-high"); !ok || rank != 3 {
		t.Fatalf("ModelTierRank(catalog, gemini-helium-high) = (%d, %v), want (3, true)", rank, ok)
	}
	if rank, ok := g.ModelTierRank(catCfg, "agy", "gemini-4-neon-medium"); !ok || rank != 3 {
		t.Fatalf("ModelTierRank(catalog, gemini-4-neon-medium) = (%d, %v), want (3, true)", rank, ok)
	}
	if rank, ok := g.ModelTierRank(catCfg, "agy", "gemini-4-neon-high"); !ok || rank != 4 {
		t.Fatalf("ModelTierRank(catalog, gemini-4-neon-high) = (%d, %v), want (4, true)", rank, ok)
	}
	if rank, ok := g.ModelTierRank(catCfg, "agy", "gemini-unknown"); ok || rank != 0 {
		t.Fatalf("ModelTierRank(catalog, unrankable) = (%d, %v), want (0, false)", rank, ok)
	}

	// Higher-tier and equal-tier allowed; strictly lower and unrankable refused.
	if !g.SessionSatisfies(catCfg, "agy", "gemini-4-neon-high", "gemini-4-neon-medium") {
		t.Fatal("higher-tier ultra must satisfy heavy")
	}
	if !g.SessionSatisfies(catCfg, "agy", "gemini-helium-high", "gemini-4-neon-medium") {
		t.Fatal("equal catalog heavy (gemini-helium-high at [clis.agy].xlight) must satisfy heavy")
	}
	if g.SessionSatisfies(catCfg, "agy", "gemini-helium-high", "gemini-4-neon-high") {
		t.Fatal("lower catalog heavy must not satisfy ultra")
	}
	if g.SessionSatisfies(catCfg, "agy", "gemini-unknown", "gemini-4-neon-medium") {
		t.Fatal("unrankable session must be refused")
	}

	// Non-delegated activity resolution accepts higher-tier (ultra >= heavy) and equal-tier, refuses lower-tier.
	if sp, why, err := g.ResolveActivityWithConsent(catLayers, "agy", "idea-challenge", "normal", "", "gemini-4-neon-high", 0, nil); err != nil || sp == nil {
		t.Fatalf("ultra session for idea-challenge/normal (heavy): sp=%v why=%q err=%v", sp, why, err)
	}
	if sp, why, err := g.ResolveActivityWithConsent(catLayers, "agy", "idea-challenge", "normal", "", "gemini-helium-high", 0, nil); err != nil || sp == nil {
		t.Fatalf("equal catalog heavy session for idea-challenge/normal (heavy): sp=%v why=%q err=%v", sp, why, err)
	}
	if sp, why, err := g.ResolveActivityWithConsent(catLayers, "agy", "approve", "normal", "", "gemini-helium-low", 0, nil); err != nil || sp != nil || why == "" {
		t.Fatalf("lower xlight session for approve/normal (heavy) must be refused: sp=%v why=%q err=%v", sp, why, err)
	}

	// CanListWithConsent includes lower-tier non-delegated pairs for higher-tier sessions.
	can, err := g.CanListWithConsent(catLayers, "agy", "gemini-4-carbon-medium", nil)
	if err != nil {
		t.Fatalf("CanListWithConsent: %v", err)
	}
	for _, want := range []string{"idea/easy", "idea-challenge/normal", "approve/normal"} {
		if !slices.Contains(can, want) {
			t.Fatalf("ultra session CanList missing %q: %v", want, can)
		}
	}

	// Cross-family review preference preserved: review avoids author model.
	rev, why, err := g.ResolveReviewWithConsent(catLayers, "agy", "design-review", "normal", []string{"gemini-4-neon-medium"}, "gemini-4-carbon-medium", 0, nil)
	if err != nil || rev == nil || rev.Model != "gemini-4-neon-high" || rev.SameAsAuthor {
		t.Fatalf("cross-family review selection disturbed: sp=%+v why=%q err=%v", rev, why, err)
	}

	// Explicit --prefer keeps exact-match waiting on non-delegated activities (f0802).
	if sp, why, err := g.ResolveActivityPreferredWithConsent(catLayers, "agy", "idea-challenge", "normal", "", "gemini-helium-high", 0, "gemini-4-neon-medium", nil); err != nil || sp != nil || why == "" {
		t.Fatalf("explicit --prefer mismatch must still wait: sp=%+v why=%q err=%v", sp, why, err)
	}

	// Fallback when [catalog] is absent: lowest matching alias in [clis.<cli>] wins; review table excluded.
	fbLayer, err := g.Parse(f0891FallbackModelsTOML, ".models.toml")
	if err != nil {
		t.Fatalf("parse fallback toml: %v", err)
	}
	fbCfg, err := g.Config([]g.ModelsLayer{fbLayer})
	if err != nil {
		t.Fatalf("config fallback toml: %v", err)
	}
	// gemini-4-neon-low appears in both light (2) and heavy (3) -> lowest alias (2) wins.
	if rank, ok := g.ModelTierRank(fbCfg, "agy", "gemini-4-neon-low"); !ok || rank != 2 {
		t.Fatalf("fallback lowest alias rank = (%d, %v), want (2, true)", rank, ok)
	}
	if g.SessionSatisfies(fbCfg, "agy", "gemini-4-neon-low", "gemini-4-neon-medium") {
		t.Fatal("fallback lowest alias light(2) must not satisfy heavy(3)")
	}
	if !g.SessionSatisfies(fbCfg, "agy", "gemini-4-neon-high", "gemini-4-neon-medium") {
		t.Fatal("fallback ultra(4) must satisfy heavy(3)")
	}
	if rank, ok := g.ModelTierRank(fbCfg, "agy", "gemini-4-carbon-review"); ok || rank != 0 {
		t.Fatalf("review-only model must not rank in [clis.<cli>] fallback: (%d, %v)", rank, ok)
	}
}
