package guardutil

import (
	"strings"
	"testing"
)

func TestOfferedForCLI(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		cli    string
		offers []string
		id     string
		model  string
		want   bool
	}{
		{"exact full id on non-effort cli", "agent", []string{"gemini-4-neon-medium"}, "gemini-4-neon-medium", "gemini-4-neon-medium", true},
		{"prefix on non-effort cli", "agy", []string{"gemini-helium-"}, "gemini-helium-low", "gemini-helium-low", true},
		{"base model rejected on non-effort cli", "agent", []string{"gemini-4-neon"}, "gemini-4-neon-medium", "gemini-4-neon", false},
		{"base model accepted on effort-flag cli", "claude", []string{"claude-opus-5-5"}, "claude-opus-5-5-high", "claude-opus-5-5", true},
		{"exact effort id accepted on effort-flag cli", "claude", []string{"claude-opus-5-5-high"}, "claude-opus-5-5-high", "claude-opus-5-5", true},
		{"wrong effort rejected on effort-flag cli", "claude", []string{"claude-opus-5-5-high"}, "claude-opus-5-5-medium", "claude-opus-5-5", false},
		{"case-insensitive match", "grok", []string{"GROK-4.7-HIGH"}, "grok-4.7-high", "grok-4.7", true},
		{"empty offers rejects", "claude", nil, "claude-opus-5-5-high", "claude-opus-5-5", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := offeredForCLI(tc.cli, tc.offers, tc.id, tc.model); got != tc.want {
				t.Fatalf("offeredForCLI(%q, %v, %q, %q) = %v, want %v", tc.cli, tc.offers, tc.id, tc.model, got, tc.want)
			}
		})
	}
}

func TestCatalogLevelEdgeCases(t *testing.T) {
	t.Parallel()
	catalog := map[string][]Setting{
		"light": {
			{Model: "claude-sonnet-5-6-medium", Context: 200000, Family: "claude-sonnet-5-6"},
			{Model: "claude-sonnet-5-6-none"},
			{Model: "claude-sonnet-5-6-minimal"},
			{Model: "gemini-helium-medium"},
			{Model: "claude-haiku-5-5-low"},
		},
	}

	if got := catalogLevel("claude", nil, catalog, "light"); got != nil {
		t.Fatalf("nil def returned %+v", got)
	}
	if got := catalogLevel("claude", &CliDef{}, catalog, "light"); got != nil {
		t.Fatalf("empty offers returned %+v", got)
	}
	if got := catalogLevel("claude", &CliDef{Offers: []string{"claude-"}}, nil, "light"); got != nil {
		t.Fatalf("nil catalog returned %+v", got)
	}
	if got := catalogLevel("claude", &CliDef{Offers: []string{"claude-"}}, catalog, ""); got != nil {
		t.Fatalf("empty alias returned %+v", got)
	}
	if got := catalogLevel("claude", &CliDef{Offers: []string{"claude-"}}, catalog, "ultra"); got != nil {
		t.Fatalf("missing alias returned %+v", got)
	}

	// Effort-flag CLI splits valid efforts, preserves Context/Family, skips unsupported efforts ("none", "minimal"),
	// gates on ofCLI (drops gemini-helium-medium even though offered), and preserves catalog order in Rest.
	def := &CliDef{Offers: []string{"claude-", "gemini-helium-"}}
	got := catalogLevel("claude", def, catalog, "light")
	if got == nil {
		t.Fatalf("catalogLevel(claude, light) = nil, want 2 entries")
	}
	entries := EntriesOf(*got)
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want 2", entries)
	}
	if entries[0].Model != "claude-sonnet-5-6" || entries[0].Effort != "medium" || entries[0].Context != 200000 || entries[0].Family != "claude-sonnet-5-6" || !entries[0].Listed {
		t.Fatalf("entry[0] = %+v, want claude-sonnet-5-6@medium ctx=200000 family=claude-sonnet-5-6 listed=true", entries[0])
	}
	if entries[1].Model != "claude-haiku-5-5" || entries[1].Effort != "low" || !entries[1].Listed {
		t.Fatalf("entry[1] = %+v, want claude-haiku-5-5@low listed=true", entries[1])
	}
}

func TestCatalogLevelFastEntrySafety(t *testing.T) {
	t.Parallel()
	catalog := map[string][]Setting{
		"light": {
			{Model: "grok-4.7-high-fast", Family: "grok-4.7"},
		},
	}

	// Non-agent CLI with prefix/base offer skips -fast entry.
	if got := catalogLevel("grok", &CliDef{Offers: []string{"grok-4.7"}}, catalog, "light"); got != nil {
		t.Fatalf("grok base offer derived -fast: %+v", got)
	}
	if got := catalogLevel("grok", &CliDef{Offers: []string{"grok-4.7-"}}, catalog, "light"); got != nil {
		t.Fatalf("grok prefix offer derived -fast: %+v", got)
	}

	// Non-agent CLI with exact case-insensitive offer accepts -fast without double-effort split.
	exact := catalogLevel("grok", &CliDef{Offers: []string{"GROK-4.7-HIGH-FAST"}}, catalog, "light")
	if exact == nil {
		t.Fatalf("grok exact -fast offer returned nil")
	}
	if exact.Model != "grok-4.7-high-fast" || exact.Effort != "" || exact.Family != "grok-4.7" {
		t.Fatalf("grok exact -fast = %+v, want model=grok-4.7-high-fast effort=\"\" family=grok-4.7", exact)
	}

	// Agent CLI derives -fast entry with matching offer without needing exact non-agent guard.
	agent := catalogLevel("agent", &CliDef{Offers: []string{"grok-4.7-"}}, catalog, "light")
	if agent == nil || agent.Model != "grok-4.7-high-fast" || agent.Effort != "" {
		t.Fatalf("agent prefix -fast = %+v, want grok-4.7-high-fast", agent)
	}
}

func TestCatalogAndParseEntryBracketContextSafety(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		cli    string
		offers []string
		id     string
	}{
		{"claude high bracket", "claude", []string{"claude-"}, "claude-opus-4-6-high[1m]"},
		{"claude low bracket", "claude", []string{"claude-"}, "claude-haiku-5-5-low[1m]"},
		{"grok high bracket", "grok", []string{"grok-4.7-"}, "grok-4.7-high[1m]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cat := map[string][]Setting{"heavy": {{Model: tc.id}}}
			if got := catalogLevel(tc.cli, &CliDef{Offers: tc.offers}, cat, "heavy"); got != nil {
				t.Fatalf("catalogLevel(%q, %q) = %+v, want nil (fail closed)", tc.cli, tc.id, got)
			}
		})
	}

	// Explicit CLI list entry carrying a trailing bracket marker must be rejected by ofCLI, not truncated.
	raw := `
[clis.claude]
heavy = ["claude-opus-4-6-high[1m]"]

[activities.idea]
max_tokens = 500000
all = "heavy"
[activities.idea-challenge]
max_tokens = 500000
all = "heavy"
[activities.design]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.raft]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.code]
max_tokens = 12000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`
	layer, err := Parse(raw, ".models.toml")
	if err != nil {
		t.Fatalf("Parse explicit bracketed entry: %v", err)
	}
	if _, err := Config([]ModelsLayer{layer}); err == nil || !strings.Contains(err.Error(), "claude-opus-4-6-high[1m]") || !strings.Contains(err.Error(), "not a model of cli claude") {
		t.Fatalf("Config explicit bracketed entry err = %v, want ofCLI rejection naming claude-opus-4-6-high[1m]", err)
	}
}

func TestCatalogDirectModelAndConfiguredEntriesAndCloserOffers(t *testing.T) {
	t.Parallel()
	rootText := `
[catalog]
xlight = ["grok-4.7", "gemini-helium-low"]
light = ["grok-4.7-high", "gemini-helium-medium", "gemini-4-neon-low"]
heavy = ["gemini-4-neon-medium", "gemini-4-carbon-medium"]

[clis.grok]
offers = ["grok-4.7"]

[clis.agent]
offers = ["gemini-4-neon-low", "gemini-4-neon-medium", "gemini-4-carbon-medium"]
light = ["gemini-4-neon-low"]
max_calls = 200
max_minutes = 240

[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-"]
light = ["gemini-helium-medium"]
[clis.agy.review]
heavy = ["gemini-4-neon-medium"]

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = { model = "gemini-4-carbon-medium" }
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "heavy"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "heavy"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`
	rootLayer, err := Parse(rootText, ".models.toml")
	if err != nil {
		t.Fatalf("Parse root: %v", err)
	}
	layers := []ModelsLayer{rootLayer}

	// Direct model setting resolves through catalog-derived heavy list on agent and preserves heavy rank (3).
	sp, why, err := ResolveActivityAt(layers, "agent", "design", "normal", "", "", 0)
	if err != nil || sp == nil || sp.Model != "gemini-4-carbon-medium" || sp.Rank != 3 {
		t.Fatalf("direct model on agent = %+v why=%q err=%v, want gemini-4-carbon-medium rank 3", sp, why, err)
	}

	// Explicit agent light list must NOT leak gemini-helium-medium from [catalog].light.
	entries, err := ConfiguredEntries(layers, "agent")
	if err != nil {
		t.Fatalf("ConfiguredEntries(agent): %v", err)
	}
	gotKeys := make(map[string]string)
	for _, e := range entries {
		gotKeys[e.Key] = e.Model
	}
	if gotKeys["[clis.agent].light"] != "gemini-4-neon-low" {
		t.Fatalf("explicit light = %q, want gemini-4-neon-low", gotKeys["[clis.agent].light"])
	}
	if gotKeys["[clis.agent].heavy"] != "gemini-4-neon-medium" || gotKeys["[clis.agent].heavy[2]"] != "gemini-4-carbon-medium" {
		t.Fatalf("catalog heavy entries missing: %v", gotKeys)
	}
	for _, e := range entries {
		if strings.Contains(e.Model, "helium") {
			t.Fatalf("explicit list leaked catalog entry: %+v", e)
		}
	}

	// Closer file narrowing offers restricts catalog-derived entries while keeping root [catalog].
	closer, err := Parse("[clis.agent]\noffers = [\"gemini-4-neon-low\", \"gemini-4-carbon-medium\"]\n", "sub/.models.toml")
	if err != nil {
		t.Fatalf("Parse closer: %v", err)
	}
	narrowed := []ModelsLayer{rootLayer, closer}
	heavy, why, err := ResolveActivityAt(narrowed, "agent", "code", "risky", "", "", 0)
	if err != nil || heavy == nil || heavy.Model != "gemini-4-carbon-medium" || heavy.Entry != 1 || heavy.Entries != 1 {
		t.Fatalf("closer offers narrowed agent heavy = %+v why=%q err=%v, want carbon 1/1", heavy, why, err)
	}
	// Explicit review list on agy takes precedence over catalog.
	agyRev, why, err := ResolveActivityAt(layers, "agy", "design-review", "normal", "", "", 0)
	if err != nil || agyRev == nil || agyRev.Model != "gemini-4-neon-medium" {
		t.Fatalf("agy review heavy = %+v why=%q err=%v", agyRev, why, err)
	}
	// Non-matching closer offers rejects explicit light list that still names gemini-4-neon-low? Confirm error.
	badCloser, err := Parse("[clis.agent]\noffers = [\"gemini-4-carbon-medium\"]\n", "bad/.models.toml")
	if err != nil {
		t.Fatalf("Parse badCloser: %v", err)
	}
	if _, err := Config([]ModelsLayer{rootLayer, badCloser}); err == nil || !strings.Contains(err.Error(), "offers") {
		t.Fatalf("badCloser err = %v, want offers refusal", err)
	}
}
