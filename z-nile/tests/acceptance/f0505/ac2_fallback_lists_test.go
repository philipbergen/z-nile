// f0505 AC2: [dispatch].fallbacks and [activities.<act>].fallbacks validate CLI lists,
// stack cleanly across layers, replace (never merge) parent/global lists, support empty [],
// preserve exact-alias non-downgrade, strict preference order (c0801 override), review non-same-model ordering, and
// leave legacy [roles.*].fallbacks unchanged.
// SEQUESTERED: check.sh overlays this into internal/cmd/guardutil.
package guardutil_test

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

const f0505ListsBase = `
[dispatch]
stall_seconds = 120
tool_seconds = 240
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = ["claude-opus-5-5", "claude-sonnet-5-5"]
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "gemini-4-neon" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 5000
all = "heavy"
[activities.raft-review]
max_tokens = 5000
all = "heavy"
[activities.code]
max_tokens = 5000
all = "light"
[activities.final-review]
max_tokens = 5000
all = "heavy"
[activities.approve]
max_tokens = 5000
all = "heavy"
`

func f0505CLIs(specs []guardutil.Spec) []string {
	out := make([]string, len(specs))
	for i, s := range specs {
		out[i] = s.CLI
	}
	return out
}

func TestF0505AC2_FallbackLists(t *testing.T) {
	t.Parallel()

	// Global [dispatch].fallbacks overrides default CLIs order and omits unlisted CLIs.
	globalText := strings.Replace(f0505ListsBase, "[dispatch]\n", "[dispatch]\nfallbacks = [\"kimi\", \"grok\", \"claude\", \"agy\"]\n", 1)
	globalLayer, err := guardutil.Parse(globalText, ".models.toml")
	if err != nil {
		t.Fatalf("Parse global: %v", err)
	}
	got, err := guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{globalLayer}, "agy", "design", "normal", nil, 1)
	if err != nil {
		t.Fatalf("FallbackSpecsAt global: %v", err)
	}
	// agy is primary (skipped); grok lacks heavy (skipped without downgrade); agent is unlisted (omitted).
	if !slices.Equal(f0505CLIs(got), []string{"kimi", "claude"}) {
		t.Fatalf("global order = %v, want [kimi claude]", f0505CLIs(got))
	}
	// c0801 override: strict preference order resolves entry 1 (claude-opus-5-5) regardless of turn.
	if got[1].Model != "claude-opus-5-5" {
		t.Fatalf("claude preferred model = %q, want claude-opus-5-5", got[1].Model)
	}

	// Activity list replaces global list (and writer-backed design-answer inherits design).
	actText := strings.Replace(globalText, "[activities.design]\nmax_tokens = 5000\n", "[activities.design]\nmax_tokens = 5000\nfallbacks = [\"agent\", \"claude\"]\n", 1)
	actLayer, err := guardutil.Parse(actText, ".models.toml")
	if err != nil {
		t.Fatalf("Parse activity: %v", err)
	}
	got, err = guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{actLayer}, "agy", "design", "normal", nil, 0)
	if err != nil || !slices.Equal(f0505CLIs(got), []string{"agent", "claude"}) {
		t.Fatalf("activity override = %v, err=%v, want [agent claude]", f0505CLIs(got), err)
	}
	gotAns, err := guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{actLayer}, "agy", "design-answer", "normal", nil, 0)
	if err != nil || !slices.Equal(f0505CLIs(gotAns), []string{"agent", "claude"}) {
		t.Fatalf("writer-backed design-answer = %v, err=%v, want [agent claude]", f0505CLIs(gotAns), err)
	}

	// Review non-same-model preference holds within configured activity order.
	revText := strings.Replace(globalText, "[activities.design-review]\nmax_tokens = 5000\n", "[activities.design-review]\nmax_tokens = 5000\nfallbacks = [\"agent\", \"agy\", \"kimi\"]\n", 1)
	revLayer, err := guardutil.Parse(revText, ".models.toml")
	if err != nil {
		t.Fatalf("Parse review: %v", err)
	}
	rev, err := guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{revLayer}, "claude", "design-review", "normal", []string{"gemini-4-neon-high"}, 0)
	if err != nil || !slices.Equal(f0505CLIs(rev), []string{"agy", "kimi", "agent"}) || !rev[2].SameAsAuthor {
		t.Fatalf("review order = %+v, err=%v, want [agy, kimi, agent(same)]", rev, err)
	}

	// Explicit empty list [] disables fallback at activity level (overriding global) and at global level (unless activity overrides).
	closeEmptyAct, err := guardutil.Parse("[activities.design]\nfallbacks = []\n", "sub/.models.toml")
	if err != nil {
		t.Fatalf("Parse closeEmptyAct: %v", err)
	}
	got, err = guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{globalLayer, closeEmptyAct}, "agy", "design", "normal", nil, 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("closer activity [] = %v, err=%v, want empty", f0505CLIs(got), err)
	}
	// Other activity still inherits global list.
	gotRaft, err := guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{globalLayer, closeEmptyAct}, "agy", "raft", "normal", nil, 0)
	if err != nil || !slices.Equal(f0505CLIs(gotRaft), []string{"kimi", "claude"}) {
		t.Fatalf("other activity after closer design [] = %v, err=%v, want [kimi claude]", f0505CLIs(gotRaft), err)
	}

	emptyGlobalText := strings.Replace(f0505ListsBase, "[dispatch]\n", "[dispatch]\nfallbacks = []\n", 1)
	emptyGlobalText = strings.Replace(emptyGlobalText, "[activities.raft]\nmax_tokens = 5000\n", "[activities.raft]\nmax_tokens = 5000\nfallbacks = [\"claude\"]\n", 1)
	emptyGlobalLayer, err := guardutil.Parse(emptyGlobalText, ".models.toml")
	if err != nil {
		t.Fatalf("Parse emptyGlobal: %v", err)
	}
	got, err = guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{emptyGlobalLayer}, "agy", "design", "normal", nil, 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("global [] design = %v, err=%v, want empty", f0505CLIs(got), err)
	}
	got, err = guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{emptyGlobalLayer}, "agy", "raft", "normal", nil, 0)
	if err != nil || !slices.Equal(f0505CLIs(got), []string{"claude"}) {
		t.Fatalf("activity over global [] = %v, err=%v, want [claude]", f0505CLIs(got), err)
	}

	// Legacy walk ignores [dispatch].fallbacks and keeps roles.<role>.fallbacks.
	const legacy = `
[dispatch]
fallbacks = ["grok"]
[fallback.kimi]
model = "kimi-code-k3.1-pro"
runtime = "kimi-cli"
[fallback.grok]
model = "grok-4.7"
runtime = "grok-cli"
[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "high"
fallbacks = ["kimi"]
`
	legLayer, err := guardutil.Parse(legacy, ".models.toml")
	if err != nil {
		t.Fatalf("Parse legacy: %v", err)
	}
	got, err = guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{legLayer}, "claude", "design", "normal", nil, 0)
	if err != nil || !slices.Equal(f0505CLIs(got), []string{"kimi"}) {
		t.Fatalf("legacy order = %v, err=%v, want [kimi]", f0505CLIs(got), err)
	}

	// Validation: non-list, non-string element, unsupported CLI, and duplicates are refused.
	for _, tc := range []struct {
		name, text, want string
	}{
		{"dispatch non-list", "[dispatch]\nfallbacks = \"claude\"\n", "dispatch.fallbacks"},
		{"dispatch non-string", "[dispatch]\nfallbacks = [1]\n", "dispatch.fallbacks"},
		{"dispatch unknown cli", "[dispatch]\nfallbacks = [\"bogus\"]\n", "dispatch.fallbacks"},
		{"dispatch duplicate", "[dispatch]\nfallbacks = [\"claude\", \"claude\"]\n", "dispatch.fallbacks"},
		{"activity non-list", "[activities.design]\nfallbacks = \"claude\"\n", "activities.design.fallbacks"},
		{"activity unknown cli", "[activities.design]\nfallbacks = [\"bogus\"]\n", "activities.design.fallbacks"},
		{"activity duplicate", "[activities.design]\nfallbacks = [\"agy\", \"agy\"]\n", "activities.design.fallbacks"},
	} {
		_, err := guardutil.Parse(tc.text, "bad/.models.toml")
		if err == nil || !strings.Contains(err.Error(), "bad/.models.toml") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got err=%v, want path and %q", tc.name, err, tc.want)
		}
	}
}
