package guardutil_test

// f0802 (sequestered): session-level PreferOrder, MatchesPrefer, and preferred resolution
// in z-nile/go/internal/cmd/guardutil. check.sh runs this file overlaid into that package
// (`go test -overlay`), so it uses only exported API.

import (
	"slices"
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
)

const f0802CatalogTable = `
[catalog]
xlight = ["claude-haiku-5-5-low", "gemini-helium-low", "gemini-4-neon-low"]
light = ["gemini-helium-medium", "gemini-4-carbon", "claude-sonnet-5-6-medium"]
heavy = ["claude-opus-5-5-high", "gemini-helium-high", "gemini-4-neon-high", "gemini-4-neon-medium"]
ultra = [{ id = "grok-4.7-high-fast", family = "grok-4.7" }, "gemini-helium-xhigh"]

[clis.claude]
offers = ["claude-"]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }

[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-", "gemini-4-carbon"]
light = ["gemini-helium-medium"]

[clis.agy.review]
heavy = ["gemini-helium-high", "gemini-4-neon-medium", "gemini-4-neon-high"]

[clis.grok]
offers = ["grok-4.7", "GROK-4.7-HIGH-FAST"]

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

func f0802IDs(entries []g.Setting) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Effort != "" {
			out = append(out, e.Model+"-"+e.Effort)
		} else {
			out = append(out, e.Model)
		}
	}
	return out
}

func TestF0802AC1_PreferOrderAndCatalogResolution(t *testing.T) {
	base := []g.Setting{
		{Model: "gemini-helium", Effort: "high"},
		{Model: "gemini-4-neon", Effort: "low"},
		{Model: "claude-opus-5-5", Effort: "high"},
		{Model: "gemini-4-neon", Effort: "high"},
	}
	orig := f0802IDs(base)

	// Empty prefer preserves original order without mutating input.
	gotEmpty := g.PreferOrder(base, "")
	if !slices.Equal(f0802IDs(gotEmpty), orig) {
		t.Fatalf("PreferOrder(empty) = %v, want %v", f0802IDs(gotEmpty), orig)
	}

	// Family prefer moves matching family entries ahead while keeping relative order within buckets.
	gotFam := g.PreferOrder(base, "gemini-4-neon")
	wantFam := []string{"gemini-4-neon-low", "gemini-4-neon-high", "gemini-helium-high", "claude-opus-5-5-high"}
	if !slices.Equal(f0802IDs(gotFam), wantFam) {
		t.Fatalf("PreferOrder(family) = %v, want %v", f0802IDs(gotFam), wantFam)
	}

	// Exact effort prefer moves only the exact ID match (case-insensitive) to the front.
	gotExact := g.PreferOrder(base, "GEMINI-4-NEON-HIGH")
	wantExact := []string{"gemini-4-neon-high", "gemini-helium-high", "gemini-4-neon-low", "claude-opus-5-5-high"}
	if !slices.Equal(f0802IDs(gotExact), wantExact) {
		t.Fatalf("PreferOrder(exact) = %v, want %v", f0802IDs(gotExact), wantExact)
	}

	// Input slice must not be mutated.
	if !slices.Equal(f0802IDs(base), orig) {
		t.Fatalf("PreferOrder mutated input: got %v, want %v", f0802IDs(base), orig)
	}

	// Explicit catalog Family override is honored by PreferOrder and MatchesPrefer.
	withFamily := []g.Setting{
		{Model: "gemini-helium-xhigh"},
		{Model: "grok-4.7-high-fast", Family: "custom-fam"},
	}
	reordered := g.PreferOrder(withFamily, "custom-fam")
	if got := f0802IDs(reordered); !slices.Equal(got, []string{"grok-4.7-high-fast", "gemini-helium-xhigh"}) {
		t.Fatalf("PreferOrder(explicit family) = %v", got)
	}

	// MatchesPrefer contract.
	if g.MatchesPrefer("", "", "gemini-4-neon") || g.MatchesPrefer("gemini-4-neon-high", "", "") {
		t.Fatal("MatchesPrefer must return false on empty model or prefer")
	}
	if !g.MatchesPrefer("gemini-4-neon-high", "", "gemini-4-neon") {
		t.Fatal("MatchesPrefer must match family")
	}
	if g.MatchesPrefer("gemini-4-neon-low", "", "gemini-4-neon-high") {
		t.Fatal("MatchesPrefer must require exact ID when prefer specifies effort")
	}
	if !g.MatchesPrefer("grok-4.7-high-fast", "custom-fam", "custom-fam") {
		t.Fatal("MatchesPrefer must honor explicit catalog family")
	}
	if !g.MatchesPrefer("grok-4.7-high-fast", "", "grok-4.7") {
		t.Fatal("MatchesPrefer must match grok-4.7-high-fast via IdentityOf family grok-4.7")
	}
}

func TestF0802AC2_PreferredResolutionAndReviewSafety(t *testing.T) {
	layer, err := g.Parse(f0802CatalogTable, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	layers := []g.ModelsLayer{layer}

	// Empty prefer matches ResolveActivityAt strictly (c0801).
	baseSpec, baseWhy, err := g.ResolveActivityAt(layers, "agy", "design", "normal", "", "", 3)
	if err != nil || baseSpec == nil {
		t.Fatalf("ResolveActivityAt failed: sp=%v why=%q err=%v", baseSpec, baseWhy, err)
	}
	prefEmpty, prefWhy, err := g.ResolveActivityPreferred(layers, "agy", "design", "normal", "", "", 3, "")
	if err != nil || prefEmpty == nil || prefEmpty.Model != baseSpec.Model || prefEmpty.Entry != baseSpec.Entry || prefEmpty.Entries != baseSpec.Entries {
		t.Fatalf("ResolveActivityPreferred(empty) = (%+v, %q, %v), want %+v", prefEmpty, prefWhy, err, baseSpec)
	}

	// Catalog-derived agy heavy [gemini-helium-high, gemini-4-neon-high, gemini-4-neon-medium] reorders on prefer.
	spCat, why, err := g.ResolveActivityPreferred(layers, "agy", "design", "normal", "", "", 0, "gemini-4-neon-medium")
	if err != nil || spCat == nil || spCat.Model != "gemini-4-neon-medium" || spCat.Entry != 1 || spCat.Entries != 3 {
		t.Fatalf("catalog prefer gemini-4-neon-medium = (%+v, %q, %v), want gemini-4-neon-medium 1/3", spCat, why, err)
	}

	// Explicit agy light [gemini-helium-medium] must not leak gemini-4-carbon from [catalog].light.
	spExp, why, err := g.ResolveActivityPreferred(layers, "agy", "code", "normal", "", "", 0, "gemini-4-carbon")
	if err != nil || spExp == nil || spExp.Model != "gemini-helium-medium" || spExp.Entries != 1 {
		t.Fatalf("explicit light leaked catalog entry: (%+v, %q, %v)", spExp, why, err)
	}

	// Cross-family review safety: even when author's family is preferred, ResolveReviewPreferred skips it.
	spRev, why, err := g.ResolveReviewPreferred(layers, "agy", "final-review", "normal", []string{"gemini-4-neon-medium"}, "", 0, "gemini-4-neon")
	if err != nil || spRev == nil || spRev.Model != "gemini-helium-high" || spRev.SameAsAuthor {
		t.Fatalf("review prefer author family = (%+v, %q, %v), want gemini-helium-high SameAsAuthor=false", spRev, why, err)
	}

	// When every review entry matches the author's family, falls back to reordered entry 1 marked SameAsAuthor.
	spSame, why, err := g.ResolveReviewPreferred(layers, "agy", "final-review", "normal", []string{"gemini-helium-high", "gemini-4-neon-medium"}, "", 0, "gemini-4-neon-high")
	if err != nil || spSame == nil || spSame.Model != "gemini-4-neon-high" || !spSame.SameAsAuthor || spSame.Entry != 1 {
		t.Fatalf("all-same review = (%+v, %q, %v), want gemini-4-neon-high SameAsAuthor=true 1/3", spSame, why, err)
	}

	// Non-delegated activity (idea on agy xlight [gemini-helium-low, gemini-4-neon-low]) blocks mismatched session.
	spBlocked, blockWhy, err := g.ResolveActivityPreferred(layers, "agy", "idea", "normal", "", "gemini-helium-low", 0, "gemini-4-neon-low")
	if err != nil || spBlocked != nil || !strings.Contains(blockWhy, "gemini-helium-low") || !strings.Contains(blockWhy, "gemini-4-neon-low") {
		t.Fatalf("non-delegated mismatch = (%+v, %q, %v), want nil naming both models", spBlocked, blockWhy, err)
	}

	// WaitingPreferred names the reordered preferred pick for multi-model session CLI.
	waitStr, err := g.WaitingPreferred(layers, "idea", "normal", 0, "gemini-4-neon-low")
	if err != nil || !strings.Contains(waitStr, "agy running gemini-4-neon-low") {
		t.Fatalf("WaitingPreferred = %q (err=%v), want 'agy running gemini-4-neon-low'", waitStr, err)
	}
}
