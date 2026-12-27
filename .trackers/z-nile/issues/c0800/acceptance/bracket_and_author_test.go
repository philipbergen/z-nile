package deliveryutil_test

import (
	"testing"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
)

func TestAC1_IdentityOfAndSameModelBracketMarker(t *testing.T) {
	t.Parallel()

	cases := []struct {
		id   string
		want guardutil.Identity
	}{
		{id: "claude-opus-4-6", want: guardutil.Identity{Family: "claude-opus-4-6"}},
		{id: "claude-opus-4-6[1m]", want: guardutil.Identity{Family: "claude-opus-4-6"}},
		{id: "claude-opus-4-6[1M]", want: guardutil.Identity{Family: "claude-opus-4-6"}},
		{id: "claude-opus-4-6-high[1m]", want: guardutil.Identity{Family: "claude-opus-4-6", Effort: "high"}},
		{id: "claude-opus-4-6-fast[200k]", want: guardutil.Identity{Family: "claude-opus-4-6", Fast: true}},
		{id: "claude-opus-4-6-high-fast[1m]", want: guardutil.Identity{Family: "claude-opus-4-6", Effort: "high", Fast: true}},
		{id: "claude-opus-4-6[1m][2m]", want: guardutil.Identity{Family: "claude-opus-4-6[1m]"}},
		{id: "claude-opus-4-6[1m]-high", want: guardutil.Identity{Family: "claude-opus-4-6[1m]", Effort: "high"}},
		{id: "claude-opus-4-6[]", want: guardutil.Identity{Family: "claude-opus-4-6[]"}},
		{id: "[1m]", want: guardutil.Identity{Family: "[1m]"}},
		{id: "claude-opus-4-6[1 m]", want: guardutil.Identity{Family: "claude-opus-4-6[1 m]"}},
	}
	for _, tc := range cases {
		if got := guardutil.IdentityOf(tc.id); got != tc.want {
			t.Errorf("IdentityOf(%q) = %+v, want %+v", tc.id, got, tc.want)
		}
	}

	sameCases := []struct {
		a, b string
		want bool
	}{
		{"claude-opus-4-6[1m]", "claude-opus-4-6-high", true},
		{"claude-opus-4-6[1m][2m]", "claude-opus-4-6", false},
		{"claude-opus-4-6[1m][2m]", "claude-opus-4-6[1m]", false},
		{"claude-opus-4-6[1m]", "claude-sonnet-4-6[1m]", false},
	}
	for _, tc := range sameCases {
		if got := guardutil.SameModel(tc.a, tc.b); got != tc.want {
			t.Errorf("SameModel(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestAC2_IsModelIDSingleTrailingBracket(t *testing.T) {
	t.Parallel()

	cases := []struct {
		id   string
		want bool
	}{
		{"claude-opus-4-6", true},
		{"claude-opus-4-6[1m]", true},
		{"claude-opus-4-6[200k]", true},
		{"claude-opus-4-6-high[1m]", true},
		{"claude-opus-4-6[1.5m]", true},
		{"gpt-5.4[ctx_1m]", true},
		{"", false},
		{"[1m]", false},
		{"claude-opus-4-6[]", false},
		{"claude-opus-4-6[1m][2m]", false},
		{"claude-opus-4-6[1m]-high", false},
		{"claude-opus-4-6[[1m]]", false},
		{"claude-opus-4-6[1m", false},
		{"claude-opus-4-6[1 m]", false},
		{"claude-opus-4-6[1/m]", false},
		{"claude-opus-4-6[1m]]", false},
	}
	for _, tc := range cases {
		if got := guardutil.IsModelID(tc.id); got != tc.want {
			t.Errorf("guardutil.IsModelID(%q) = %v, want %v", tc.id, got, tc.want)
		}
		if got := deliveryutil.IsModelID(tc.id); got != tc.want {
			t.Errorf("deliveryutil.IsModelID(%q) = %v, want %v", tc.id, got, tc.want)
		}
	}
}

func TestAC3_LegacyRolesAuthorMatchesWithoutEffort(t *testing.T) {
	t.Parallel()

	const legacyTOML = `
[fallback.kimi]
model = "kimi-code-k3.1-pro"
runtime = "kimi-cli"

[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "high"

[roles.design-challenge]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "medium"
author = "design"
fallbacks = ["kimi"]

[roles.final-review]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "low"
`
	layer, err := guardutil.Parse(legacyTOML, ".models.toml")
	if err != nil {
		t.Fatalf("Parse legacy: %v", err)
	}
	layers := []guardutil.ModelsLayer{layer}

	sp, why := guardutil.ResolveActivity(layers, "claude", "design-review", "normal", "", "")
	if sp == nil {
		t.Fatalf("design-review on claude returned nil: %s", why)
	}
	if !sp.SameAsAuthor || sp.Writer != "claude-opus-5-5-high" {
		t.Errorf("legacy role author: SameAsAuthor=%v Writer=%q, want true and %q", sp.SameAsAuthor, sp.Writer, "claude-opus-5-5-high")
	}

	fb, why := guardutil.ResolveActivity(layers, "kimi", "design-review", "normal", "", "")
	if fb == nil {
		t.Fatalf("design-review on kimi returned nil: %s", why)
	}
	if fb.SameAsAuthor {
		t.Errorf("legacy fallback kimi: SameAsAuthor=true, want false")
	}

	reviewCases := []struct {
		author   string
		wantSame bool
	}{
		{"claude-opus-5-5-high", true},
		{"claude-opus-5-5-high[1m]", true},
		{"claude-opus-5-5-high[1m][2m]", false},
		{"claude-sonnet-5-5-low", false},
	}
	for _, tc := range reviewCases {
		got, why, rerr := guardutil.ResolveReviewAt(layers, "claude", "final-review", "normal", []string{tc.author}, "", 0)
		if rerr != nil || got == nil {
			t.Fatalf("ResolveReviewAt(%q): got=%+v why=%q err=%v", tc.author, got, why, rerr)
		}
		if got.SameAsAuthor != tc.wantSame {
			t.Errorf("ResolveReviewAt(%q).SameAsAuthor = %v, want %v (Writer=%q)", tc.author, got.SameAsAuthor, tc.wantSame, got.Writer)
		}
		if tc.wantSame && got.Writer != tc.author {
			t.Errorf("ResolveReviewAt(%q).Writer = %q, want %q", tc.author, got.Writer, tc.author)
		}
	}
}
