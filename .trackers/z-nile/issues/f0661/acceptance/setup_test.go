package setup_test

// f0661 (sequestered): the setup page keeps a rotating models file and takes grok's other families, in
// z-nile/go/internal/setup. check.sh runs this file overlaid into that package (`go test -overlay`), so it uses only
// exported API. Each test's name starts with the criterion it proves.

import (
	"os"
	"path/filepath"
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
ultra = [{ model = "gemini-4-carbon-high" }]
light = [
  "claude-sonnet-5-5-medium",
  "gemini-4-hydrogen-high",
]
[clis.agy.review]
light = ["claude-sonnet-5-5-medium", "claude-sonnet-5-5-medium", "gemini-4-neon-medium"]
heavy = ["claude-opus-5-5-high"]
`

func TestF0661AC9RotatingLevels(t *testing.T) {
	// a multi-line list counts; a list of one inline table (its commas inside the table) does not; nor does a list of one
	got := setup.RotatingLevels(rotatingFile)
	want := []string{"clis.agy.heavy", "clis.agy.light", "clis.agy.review.light"}
	if !slices.Equal(got, want) {
		t.Errorf("RotatingLevels = %v, want %v", got, want)
	}
	one := `[clis.agy]
heavy = [{ model = "claude-opus-5-5-high", effort = "high", context = 1000000 }]
light = ["claude-sonnet-5-5-medium"]
`
	if got := setup.RotatingLevels(one); len(got) != 0 {
		t.Errorf("lists of one rotate: %v", got)
	}
	if got := setup.RotatingLevels("[clis.agy\nheavy = ["); len(got) != 0 {
		t.Errorf("a file the TOML reader refuses names levels: %v", got)
	}
}

func TestF0661AC9SaveKeepsRotation(t *testing.T) {
	cur := setup.State{Root: t.TempDir(), HasModelsTOML: true, ExistingModels: rotatingFile}
	for _, c := range []struct {
		preset   string
		bindings []setup.ActivityBinding
	}{
		{"custom", setup.PresetBindings("claude")},
		{"custom", nil}, // refused for the rotation, before "needs at least one binding"
		{"claude", nil},
		{"agy", nil},
	} {
		plan, err := setup.PlanApply(cur, setup.Update{ModelsOnly: true, Preset: c.preset, Bindings: c.bindings})
		if err == nil || !strings.Contains(err.Error(), "clis.agy.heavy") || !strings.Contains(err.Error(), "clis.agy.review.light") {
			t.Errorf("preset %s (%d bindings) over a rotating file: %v", c.preset, len(c.bindings), err)
		}
		for _, w := range plan.Writes {
			if w.RelPath == ".models.toml" {
				t.Errorf("preset %s writes .models.toml over the rotation", c.preset)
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

// the page opens on Keep for a rotating file, so saving another field never meets the refusal
func TestF0661AC9PageOpensOnKeep(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".models.toml"), []byte(rotatingFile), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := setup.LoadState(root, t.TempDir(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Preset != "keep" {
		t.Errorf("a rotating file opens on preset %q, want keep", st.Preset)
	}
	if _, err := setup.PlanApply(st, setup.Update{ModelsOnly: true, Preset: st.Preset}); err != nil {
		t.Errorf("saving with the preset the page opened on: %v", err)
	}
}

func TestF0661AC6SetupTakesGrokFamilies(t *testing.T) {
	for _, m := range []string{"grok-4.7", "claude-opus-5-5", "gemini-4-neon", "claude-fable-5-2"} {
		b := setup.ActivityBinding{Activity: "code", Level: "normal", CLI: "grok", Model: m}
		if err := setup.ValidateBinding(b); err != nil {
			t.Errorf("grok on %s: %v", m, err)
		}
	}
	// a plain id is read as a level of one model
	got := setup.ParseModelsBindings("[clis.claude]\nheavy = \"claude-opus-5-5-high\"\n[activities.design]\nnormal = \"heavy\"\n")
	if !slices.ContainsFunc(got, func(b setup.ActivityBinding) bool { return b.Model == "claude-opus-5-5-high" }) {
		t.Errorf("a plain-id level is dropped: %+v", got)
	}
}
