package guardutil

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestC0251AC6_RootSeed(t *testing.T) {
	t.Parallel()

	// affected: local (reads repository root .models.toml directly from z-nile/go/internal/cmd/guardutil)
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatalf("abs root: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ModelsFile))
	if err != nil {
		t.Fatalf("read root %s: %v", ModelsFile, err)
	}
	layer, err := Parse(string(raw), ModelsFile)
	if err != nil {
		t.Fatalf("parse root %s: %v", ModelsFile, err)
	}

	fams := FamiliesOf([]ModelsLayer{layer})
	for _, want := range []struct{ model, family string }{
		{"claude-opus-5-5-high", "opus"},
		{"claude-fable-5-2-high", "fable"},
		{"claude-sonnet-5-6-medium", "sonnet"},
		{"claude-haiku-5-5-low", "haiku"},
		{"kimi-code-k3.1-pro", "kimi"},
		{"grok-4.7-xhigh", "grok"},
		{"gemini-helium-xhigh", "gemini-helium"},
		{"gemini-4-neon-high", "gemini-neon"},
		{"gemini-4-carbon-medium", "gemini-carbon"},
	} {
		if got := FamilyOf(want.model, fams); got != want.family {
			t.Fatalf("root [families]: FamilyOf(%q) = %q, want %q", want.model, got, want.family)
		}
	}

	frontier := FrontierOf([]ModelsLayer{layer})
	wantFrontier := []string{
		"claude-opus-5-5",
		"claude-fable-5-2",
		"gemini-4-neon",
		"gemini-4-carbon",
		"kimi-code-k3.1-pro",
		"grok-4.7@xhigh",
	}
	for _, m := range wantFrontier {
		if !slices.Contains(frontier, m) {
			t.Fatalf("root [review] frontier missing %q (got %v)", m, frontier)
		}
	}
}
