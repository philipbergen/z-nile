package setup_test

import (
	"testing"

	"znile/internal/setup"
)

// TestC0645FinalReviewCarbon pins c0645: final review resolves to agy's Gemini 4 Carbon ids at every risk level,
// on the agy preset and on the claude preset's rows, and to no other model or CLI.
func TestC0645FinalReviewCarbon(t *testing.T) {
	t.Parallel()
	want := map[string]struct{ cli, model string }{
		"easy":   {"agy", "gemini-4-carbon-medium"},
		"normal": {"agy", "gemini-4-carbon-medium"},
		"risky":  {"agy", "gemini-4-carbon-high"},
	}
	for _, preset := range []string{"agy", "claude"} {
		got := map[string]setup.ActivityBinding{}
		for _, b := range setup.PresetBindings(preset) {
			if b.Activity == "final-review" {
				got[b.Level] = b
			}
		}
		for level, w := range want {
			b, ok := got[level]
			if !ok {
				t.Fatalf("%s preset: no final-review row for %s", preset, level)
			}
			if b.CLI != w.cli || b.Model != w.model {
				t.Errorf("%s preset: final-review %s = (%q, %q), want (%q, %q)", preset, level, b.CLI, b.Model, w.cli, w.model)
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s preset: final-review rows for %d levels, want %d", preset, len(got), len(want))
		}
	}
}
