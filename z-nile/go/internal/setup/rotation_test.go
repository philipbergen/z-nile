package setup

import (
	"slices"
	"strings"
	"testing"
)

func TestRotationGuardsAndGrokFamilies(t *testing.T) {
	t.Parallel()
	const text = `
[clis.agy]
heavy = ["claude-opus-5-5-high", "gemini-4-neon-high"]
models = ["a", "b"]
[clis.agy.review]
light = ["claude-sonnet-5-5-medium", "gemini-4-neon-medium"]
`
	if got := RotatingLevels(text); !slices.Equal(got, []string{"clis.agy.heavy", "clis.agy.review.light"}) {
		t.Errorf("RotatingLevels = %v", got)
	}
	if got := detectPresetName(text); got != "keep" {
		t.Errorf("detectPresetName = %q, want keep", got)
	}
	cur := State{Root: t.TempDir(), HasModelsTOML: true, ExistingModels: text}
	if _, err := PlanApply(cur, Update{ModelsOnly: true, Preset: "custom"}); err == nil || !strings.Contains(err.Error(), "clis.agy.heavy") {
		t.Errorf("PlanApply should refuse overwriting rotating file, got %v", err)
	}
	if _, err := PlanApply(cur, Update{ModelsOnly: true, Preset: "keep"}); err != nil {
		t.Errorf("PlanApply keep should succeed, got %v", err)
	}
	if err := ValidateBinding(ActivityBinding{Activity: "code", Level: "normal", CLI: "grok", Model: "claude-opus-5-5"}); err != nil {
		t.Errorf("grok should accept other families: %v", err)
	}
	if m, eff := parseInlineModel(`"claude-opus-5-5-high"`); m != "claude-opus-5-5-high" || eff != "" {
		t.Errorf("parseInlineModel plain id = %q %q", m, eff)
	}
}
