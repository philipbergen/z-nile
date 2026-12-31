package guardutil_test

import (
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestIdeaAndIdeaChallengeAcceptPerRiskAndAllExpansion(t *testing.T) {
	t.Parallel()
	const base = `
[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-low", "gemini-4-neon-medium", "gemini-4-neon-high", "gemini-4-carbon-medium"]
xlight = { model = "gemini-helium-high" }
light  = { model = "gemini-helium-xhigh" }
heavy  = { model = "gemini-4-neon-medium" }
ultra  = { model = "gemini-4-neon-high" }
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
	root, err := guardutil.Parse(base, ".models.toml")
	if err != nil {
		t.Fatalf("Parse base: %v", err)
	}
	for _, tc := range []struct {
		act, lvl, want string
	}{
		{"idea", "easy", "gemini-helium-high"},
		{"idea", "normal", "gemini-helium-xhigh"},
		{"idea", "risky", "gemini-helium-xhigh"},
		{"idea-challenge", "easy", "gemini-4-neon-medium"},
		{"idea-challenge", "normal", "gemini-4-neon-medium"},
		{"idea-challenge", "risky", "gemini-4-neon-high"},
		{"design", "easy", "gemini-helium-xhigh"},
		{"design", "normal", "gemini-4-neon-medium"},
		{"design", "risky", "gemini-4-neon-high"},
		{"code", "easy", "gemini-helium-xhigh"},
		{"code", "normal", "gemini-4-neon-medium"},
		{"code", "risky", "gemini-4-neon-medium"},
	} {
		spec, why, rerr := guardutil.ResolveActivityErr([]guardutil.ModelsLayer{root}, "agy", tc.act, tc.lvl, "", "")
		if rerr != nil || spec == nil || spec.Model != tc.want {
			t.Fatalf("Resolve(%s, %s) = (%+v, %q, %v), want %q", tc.act, tc.lvl, spec, why, rerr, tc.want)
		}
	}

	// Closer file using legacy all = "..." still expands to easy/normal/risky.
	closer, err := guardutil.Parse("[activities.idea]\nall = \"heavy\"\n", "sub/.models.toml")
	if err != nil {
		t.Fatalf("Parse closer: %v", err)
	}
	for _, lvl := range []string{"easy", "normal", "risky"} {
		spec, _, rerr := guardutil.ResolveActivityErr([]guardutil.ModelsLayer{root, closer}, "agy", "idea", lvl, "", "")
		if rerr != nil || spec == nil || spec.Model != "gemini-4-neon-medium" {
			t.Fatalf("closer all expansion (%s) = (%+v, %v), want gemini-4-neon-medium", lvl, spec, rerr)
		}
	}

	// approve stays single-setting.
	if _, err := guardutil.Parse("[activities.approve]\neasy = \"heavy\"\n", "bad/.models.toml"); err == nil || !strings.Contains(err.Error(), "has one setting for every level") {
		t.Fatalf("approve easy error = %v, want single-setting refusal", err)
	}
}
