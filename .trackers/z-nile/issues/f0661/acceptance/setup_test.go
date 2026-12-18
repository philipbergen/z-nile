package setup_test

// f0661 (sequestered): the setup page keeps a rotating models file and takes grok's other families, in
// z-nile/go/internal/setup. check.sh runs this file overlaid into that package (`go test -overlay`), so it uses only
// exported API. Each test's name starts with the criterion it proves.

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/setup"
)

const rotatingFile = `
[clis.claude]
heavy = { model = "claude-opus-5-5", effort = "high" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
heavy = ["claude-opus-5-5-high", "gemini-4-neon-high"]
[clis.agy.review]
light = ["claude-sonnet-5-5-medium", "claude-sonnet-5-5-medium", "gemini-4-neon-medium"]
heavy = ["claude-opus-5-5-high"]
`

func TestF0661AC9RotatingLevels(t *testing.T) {
	got := setup.RotatingLevels(rotatingFile)
	want := []string{"clis.agy.heavy", "clis.agy.review.light"}
	if !slices.Equal(got, want) {
		t.Errorf("RotatingLevels = %v, want %v", got, want)
	}
	if got := setup.RotatingLevels(strings.ReplaceAll(rotatingFile, `heavy = ["claude-opus-5-5-high", "gemini-4-neon-high"]`, `heavy = ["claude-opus-5-5-high"]`)); !slices.Equal(got, []string{"clis.agy.review.light"}) {
		t.Errorf("a one-entry list rotates: %v", got)
	}
}

func TestF0661AC9SaveKeepsRotation(t *testing.T) {
	cur := setup.State{Root: t.TempDir(), HasModelsTOML: true, ExistingModels: rotatingFile}
	for _, preset := range []string{"custom", "claude", "agy"} {
		upd := setup.Update{ModelsOnly: true, Preset: preset}
		if preset == "custom" {
			upd.Bindings = setup.PresetBindings("claude")
		}
		plan, err := setup.PlanApply(cur, upd)
		if err == nil || !strings.Contains(err.Error(), "clis.agy.heavy") || !strings.Contains(err.Error(), "clis.agy.review.light") {
			t.Errorf("preset %s over a rotating file: %v", preset, err)
		}
		for _, w := range plan.Writes {
			if w.RelPath == ".models.toml" {
				t.Errorf("preset %s writes .models.toml over the rotation", preset)
			}
		}
	}
	plan, err := setup.PlanApply(cur, setup.Update{ModelsOnly: true, Preset: "keep"})
	if err != nil {
		t.Errorf("keep over a rotating file: %v", err)
	}
	for _, w := range plan.Writes {
		if w.RelPath == ".models.toml" {
			t.Errorf("keep writes .models.toml")
		}
	}
	// a file with no rotation is saved as before
	plain := setup.State{Root: t.TempDir(), HasModelsTOML: true, ExistingModels: "[clis.claude]\nheavy = { model = \"claude-opus-5-5\", effort = \"high\" }\n"}
	if _, err := setup.PlanApply(plain, setup.Update{ModelsOnly: true, Preset: "claude"}); err != nil {
		t.Errorf("a preset over a plain file: %v", err)
	}
}

func TestF0661AC6SetupTakesGrokFamilies(t *testing.T) {
	for _, m := range []string{"grok-4.7", "claude-opus-5-5", "gemini-4-neon", "claude-fable-5-2"} {
		b := setup.ActivityBinding{Activity: "code", Level: "normal", CLI: "grok", Model: m}
		if err := setup.ValidateBinding(b); err != nil {
			t.Errorf("grok on %s: %v", m, err)
		}
	}
}
