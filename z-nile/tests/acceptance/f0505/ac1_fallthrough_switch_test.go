// f0505 AC1: [dispatch].fallthrough defaults to true when unset, disables all fallback in
// FallbackSpecsAt when false (including legacy walks and non-empty fallback lists), stacks
// across layers, and refuses non-boolean values and per-activity overrides.
// SEQUESTERED: check.sh overlays this into internal/cmd/guardutil.
package guardutil_test

import (
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

const f0505SwitchBase = `
[dispatch]
stall_seconds = 120
tool_seconds = 240
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 5000
all = "heavy"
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

func TestF0505AC1_FallthroughSwitch(t *testing.T) {
	t.Parallel()

	// Unset fallthrough defaults to true (even with a fallback list configured).
	baseLayer, err := guardutil.Parse(f0505SwitchBase, ".models.toml")
	if err != nil {
		t.Fatalf("Parse base: %v", err)
	}
	got, err := guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{baseLayer}, "agy", "design", "normal", nil, 0)
	if err != nil {
		t.Fatalf("FallbackSpecsAt default on: %v", err)
	}
	if len(got) != 1 || got[0].CLI != "claude" {
		t.Fatalf("unset fallthrough = %+v, want [claude]", got)
	}

	// Explicit fallthrough = false disables fallback even with non-empty global and activity lists.
	offText := strings.Replace(f0505SwitchBase, "[dispatch]\n", "[dispatch]\nfallthrough = false\nfallbacks = [\"claude\"]\n", 1)
	offText = strings.Replace(offText, "[activities.design]\nmax_tokens = 5000\n", "[activities.design]\nmax_tokens = 5000\nfallbacks = [\"claude\"]\n", 1)
	offLayer, err := guardutil.Parse(offText, ".models.toml")
	if err != nil {
		t.Fatalf("Parse off: %v", err)
	}
	got, err = guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{offLayer}, "agy", "design", "normal", nil, 0)
	if err != nil {
		t.Fatalf("FallbackSpecsAt off: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("fallthrough=false returned %+v, want empty", got)
	}

	// Layer stacking: closer false overrides root true, closer true overrides root false.
	closeFalse, err := guardutil.Parse("[dispatch]\nfallthrough = false\n", "sub/.models.toml")
	if err != nil {
		t.Fatalf("Parse closeFalse: %v", err)
	}
	got, err = guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{baseLayer, closeFalse}, "agy", "design", "normal", nil, 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("closer false over root default = %+v, err=%v, want empty", got, err)
	}
	closeTrue, err := guardutil.Parse("[dispatch]\nfallthrough = true\n", "sub/.models.toml")
	if err != nil {
		t.Fatalf("Parse closeTrue: %v", err)
	}
	got, err = guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{offLayer, closeTrue}, "agy", "design", "normal", nil, 0)
	if err != nil || len(got) != 1 || got[0].CLI != "claude" {
		t.Fatalf("closer true over root false = %+v, err=%v, want [claude]", got, err)
	}

	// Legacy [roles.*] walk also stops on dispatch.fallthrough = false.
	const legacyOff = `
[dispatch]
fallthrough = false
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
fallbacks = ["kimi"]
`
	legLayer, err := guardutil.Parse(legacyOff, ".models.toml")
	if err != nil {
		t.Fatalf("Parse legacyOff: %v", err)
	}
	got, err = guardutil.FallbackSpecsAt([]guardutil.ModelsLayer{legLayer}, "claude", "design", "normal", nil, 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("legacy fallthrough=false = %+v, err=%v, want empty", got, err)
	}

	// Validation: non-boolean dispatch.fallthrough and per-activity fallthrough are refused.
	for _, tc := range []struct {
		name, text, want string
	}{
		{"string", "[dispatch]\nfallthrough = \"true\"\n", "dispatch.fallthrough"},
		{"int", "[dispatch]\nfallthrough = 1\n", "dispatch.fallthrough"},
		{"per-activity", "[activities.design]\nfallthrough = false\n", "activities.design.fallthrough"},
	} {
		_, err := guardutil.Parse(tc.text, "bad/.models.toml")
		if err == nil || !strings.Contains(err.Error(), "bad/.models.toml") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got err=%v, want path and %q", tc.name, err, tc.want)
		}
	}
}
