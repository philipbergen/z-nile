package guardutil_test

import (
	"slices"
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
)

const preferTestTOML = `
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

func settingIDs(entries []g.Setting) []string {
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

func TestPreferOrderBucketsAndStability(t *testing.T) {
	t.Parallel()
	entries := []g.Setting{
		{Model: "gemini-helium", Effort: "high"},
		{Model: "gemini-4-neon", Effort: "low"},
		{Model: "claude-opus-5-5", Effort: "high"},
		{Model: "gemini-4-neon"},
		{Model: "gemini-4-neon", Effort: "high"},
	}
	orig := settingIDs(entries)

	if got := settingIDs(g.PreferOrder(entries, "")); !slices.Equal(got, orig) {
		t.Fatalf("empty prefer = %v, want %v", got, orig)
	}
	// Single entry stays untouched.
	single := []g.Setting{{Model: "gemini-helium-low"}}
	if got := settingIDs(g.PreferOrder(single, "gemini-4-neon")); !slices.Equal(got, []string{"gemini-helium-low"}) {
		t.Fatalf("single entry = %v", got)
	}
	// Family prefer: exact ID match ("gemini-4-neon") moves before family-only matches ("gemini-4-neon-low", "gemini-4-neon-high"), then rest.
	gotFam := settingIDs(g.PreferOrder(entries, "gemini-4-neon"))
	wantFam := []string{"gemini-4-neon", "gemini-4-neon-low", "gemini-4-neon-high", "gemini-helium-high", "claude-opus-5-5-high"}
	if !slices.Equal(gotFam, wantFam) {
		t.Fatalf("family prefer = %v, want %v", gotFam, wantFam)
	}
	// Effort-qualified prefer moves only exact case-insensitive match.
	gotExact := settingIDs(g.PreferOrder(entries, "GEMINI-4-NEON-HIGH"))
	wantExact := []string{"gemini-4-neon-high", "gemini-helium-high", "gemini-4-neon-low", "claude-opus-5-5-high", "gemini-4-neon"}
	if !slices.Equal(gotExact, wantExact) {
		t.Fatalf("exact prefer = %v, want %v", gotExact, wantExact)
	}
	// -fast prefer also matches only exact ID.
	fastEntries := []g.Setting{
		{Model: "grok-4.7", Family: "grok-4.7"},
		{Model: "grok-4.7-high-fast", Family: "grok-4.7"},
	}
	gotFast := settingIDs(g.PreferOrder(fastEntries, "grok-4.7-high-fast"))
	if !slices.Equal(gotFast, []string{"grok-4.7-high-fast", "grok-4.7"}) {
		t.Fatalf("fast prefer = %v", gotFast)
	}
	// Original slice not mutated.
	if !slices.Equal(settingIDs(entries), orig) {
		t.Fatalf("input mutated: got %v, want %v", settingIDs(entries), orig)
	}
}

func TestMatchesPreferRules(t *testing.T) {
	t.Parallel()
	cases := []struct {
		model, family, prefer string
		want                  bool
	}{
		{"", "", "gemini-4-neon", false},
		{"gemini-4-neon-high", "", "", false},
		{"gemini-4-neon-high", "", "GEMINI-4-NEON-HIGH", true},
		{"gemini-4-neon-high", "", "gemini-4-neon", true},
		{"gemini-4-neon-low", "", "gemini-4-neon-high", false},
		{"grok-4.7-high-fast", "custom-fam", "custom-fam", true},
		{"grok-4.7-high-fast", "custom-fam", "grok-4.7", false},
		{"grok-4.7-high-fast", "", "grok-4.7", true},
		{"grok-4.7", "", "grok-4.7-fast", false},
		{"grok-4.7-fast", "", "grok-4.7-fast", true},
		{"claude-opus-5-5-high", "", "gemini-4-neon", false},
	}
	for _, tc := range cases {
		if got := g.MatchesPrefer(tc.model, tc.family, tc.prefer); got != tc.want {
			t.Errorf("MatchesPrefer(%q, %q, %q) = %v, want %v", tc.model, tc.family, tc.prefer, got, tc.want)
		}
	}
}

func TestResolvePreferredAndWaiting(t *testing.T) {
	t.Parallel()
	layer, err := g.Parse(preferTestTOML, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	layers := []g.ModelsLayer{layer}

	// Catalog family is copied to Spec.Family.
	spGrok, why, err := g.ResolveActivityPreferred(layers, "grok", "final-review", "risky", "", "", 0, "grok-4.7")
	if err != nil || spGrok == nil || spGrok.Family != "grok-4.7" {
		t.Fatalf("grok ultra spec = (%+v, %q, %v), want Family=grok-4.7", spGrok, why, err)
	}

	// Explicit list does not pull catalog entries.
	spExp, _, err := g.ResolveActivityPreferred(layers, "agy", "code", "normal", "", "", 0, "gemini-4-carbon")
	if err != nil || spExp == nil || spExp.Model != "gemini-helium-medium" || spExp.Entries != 1 {
		t.Fatalf("explicit light = %+v (err=%v)", spExp, err)
	}

	// Review prefers non-author entry when author family is preferred.
	spRev, _, err := g.ResolveReviewPreferred(layers, "agy", "final-review", "normal", []string{"gemini-4-neon-medium"}, "", 0, "gemini-4-neon")
	if err != nil || spRev == nil || spRev.Model != "gemini-helium-high" || spRev.SameAsAuthor {
		t.Fatalf("review non-author = %+v (err=%v)", spRev, err)
	}

	// Non-delegated activity returns nil naming session and preferred model on mismatch.
	spNil, blockWhy, err := g.ResolveActivityPreferred(layers, "agy", "idea", "normal", "", "gemini-helium-low", 0, "gemini-4-neon-low")
	if err != nil || spNil != nil || !strings.Contains(blockWhy, "gemini-helium-low") || !strings.Contains(blockWhy, "gemini-4-neon-low") {
		t.Fatalf("blocked = (%+v, %q, %v)", spNil, blockWhy, err)
	}

	// WaitingPreferred names the reordered pick.
	waitStr, err := g.WaitingPreferred(layers, "idea", "normal", 0, "gemini-4-neon-low")
	if err != nil || !strings.Contains(waitStr, "agy running gemini-4-neon-low") {
		t.Fatalf("WaitingPreferred = %q (err=%v)", waitStr, err)
	}
}
