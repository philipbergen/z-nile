package guardutil

import (
	"strings"
	"testing"
)

func TestC0251AC1_Families(t *testing.T) {
	t.Parallel()

	rootText := `
[families]
opus = ["claude-opus-"]
fable = ["claude-fable-"]
sonnet = ["claude-sonnet-"]
gemini-neon = ["gemini-4-neon"]
gemini = ["gemini-"]
legacy = ["rehome-"]
`
	rootLayer, err := Parse(rootText, ".models.toml")
	if err != nil {
		t.Fatalf("parse root [families]: %v", err)
	}

	childText := `
[families]
gemini-neon = ["gemini-4-neon-"]
grok = ["grok-"]
modern = ["rehome-"]
`
	childLayer, err := Parse(childText, "pickman/.models.toml")
	if err != nil {
		t.Fatalf("parse child [families]: %v", err)
	}

	fams := FamiliesOf([]ModelsLayer{rootLayer, childLayer})
	// Longest matching prefix wins (gemini-4-neon- over gemini-), keeping effort suffix intact.
	if got := FamilyOf("gemini-4-neon-high", fams); got != "gemini-neon" {
		t.Fatalf("FamilyOf(gemini-4-neon-high) = %q, want gemini-neon", got)
	}
	if got := FamilyOf("gemini-helium-xhigh", fams); got != "gemini" {
		t.Fatalf("FamilyOf(gemini-helium-xhigh) = %q, want gemini", got)
	}
	// Bracket context markers stripped; inherited root keys preserved.
	if got := FamilyOf("claude-opus-5-5-high[1m]", fams); got != "opus" {
		t.Fatalf("FamilyOf(claude-opus-5-5-high[1m]) = %q, want opus", got)
	}
	if got := FamilyOf("grok-4.7-xhigh", fams); got != "grok" {
		t.Fatalf("FamilyOf(grok-4.7-xhigh) = %q, want grok", got)
	}
	// Closer layer re-homes prefix cleanly without ambiguity.
	if got := FamilyOf("rehome-1", fams); got != "modern" {
		t.Fatalf("FamilyOf(rehome-1) = %q, want modern", got)
	}
	// Unknown model maps to empty string (never "different").
	if got := FamilyOf("mystery-model-1", fams); got != "" {
		t.Fatalf("FamilyOf(mystery-model-1) = %q, want empty", got)
	}
	// SameFamily checks both non-empty and equal.
	if !SameFamily("claude-opus-5-5-high", "claude-opus-5-5-low", fams) {
		t.Fatalf("expected SameFamily true for same family")
	}
	if SameFamily("claude-opus-5-5", "claude-fable-5-2", fams) {
		t.Fatalf("expected SameFamily false for different families")
	}
	if SameFamily("mystery-1", "mystery-2", fams) {
		t.Fatalf("expected SameFamily false for unknown families")
	}

	// Refusal cases: duplicate prefix (including case-insensitive), empty prefix, empty list, non-list.
	badCases := []struct {
		name string
		toml string
		want string
	}{
		{"duplicate prefix", "[families]\na = [\"claude-\"]\nb = [\"claude-\"]\n", "claude-"},
		{"case-insensitive duplicate prefix", "[families]\na = [\"Claude-\"]\nb = [\"claude-\"]\n", "claude-"},
		{"empty prefix", "[families]\na = [\"\"]\n", "families"},
		{"empty list", "[families]\na = []\n", "families"},
		{"non-list", "[families]\na = \"claude-\"\n", "families"},
	}
	for _, tc := range badCases {
		if _, err := Parse(tc.toml, ".models.toml"); err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
			t.Fatalf("%s: expected error containing %q, got %v", tc.name, tc.want, err)
		}
	}
}
