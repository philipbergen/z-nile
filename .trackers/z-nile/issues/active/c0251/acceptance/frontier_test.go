package guardutil

import (
	"strings"
	"testing"
)

func TestC0251AC3_Frontier(t *testing.T) {
	t.Parallel()

	rootText := `
[review]
frontier = ["claude-opus-5-5", "claude-fable-5-2", "gemini-4-neon", "gemini-4-carbon", "kimi-code-k3.1-pro", "grok-4.7@xhigh"]
`
	rootLayer, err := Parse(rootText, ".models.toml")
	if err != nil {
		t.Fatalf("parse [review] frontier: %v", err)
	}
	frontier := FrontierOf([]ModelsLayer{rootLayer})
	if len(frontier) != 6 {
		t.Fatalf("FrontierOf len = %d, want 6", len(frontier))
	}

	// Bare model matches any effort; <id>@<effort> matches only that effort.
	if !IsFrontier("claude-opus-5-5-high", "", frontier) {
		t.Fatalf("expected claude-opus-5-5-high to satisfy frontier")
	}
	if !IsFrontier("gemini-4-neon-medium", "", frontier) {
		t.Fatalf("expected gemini-4-neon-medium to satisfy frontier")
	}
	if !IsFrontier("grok-4.7", "xhigh", frontier) || !IsFrontier("grok-4.7-xhigh", "", frontier) {
		t.Fatalf("expected grok-4.7@xhigh to satisfy frontier")
	}
	if IsFrontier("grok-4.7", "high", frontier) || IsFrontier("grok-4.7", "", frontier) {
		t.Fatalf("grok-4.7 below xhigh must not satisfy grok-4.7@xhigh")
	}
	if IsFrontier("claude-haiku-5-5-low", "", frontier) {
		t.Fatalf("claude-haiku-5-5 must not satisfy frontier")
	}

	// Closer file replaces frontier whole (including empty list clearing root).
	childLayer, err := Parse("[review]\nfrontier = [\"claude-fable-5-2\"]\n", "pickman/.models.toml")
	if err != nil {
		t.Fatalf("parse child [review]: %v", err)
	}
	childFrontier := FrontierOf([]ModelsLayer{rootLayer, childLayer})
	if len(childFrontier) != 1 || childFrontier[0] != "claude-fable-5-2" {
		t.Fatalf("child FrontierOf = %v, want [claude-fable-5-2]", childFrontier)
	}
	clearLayer, err := Parse("[review]\nfrontier = []\n", "pickman/.models.toml")
	if err != nil {
		t.Fatalf("parse clearing [review]: %v", err)
	}
	if got := FrontierOf([]ModelsLayer{rootLayer, clearLayer}); len(got) != 0 {
		t.Fatalf("clearing FrontierOf = %v, want empty", got)
	}

	// CheckFrontier returns no-frontier-review when none matches, ok when one matches or frontier is empty.
	ok, prob := CheckFrontier([]string{"claude-haiku-5-5-low", "grok-4.7-high"}, frontier)
	if ok || !strings.Contains(prob, "no-frontier-review") {
		t.Fatalf("CheckFrontier(weak) = (%v, %q), want (false, containing no-frontier-review)", ok, prob)
	}
	if ok, prob = CheckFrontier([]string{"claude-haiku-5-5-low", "gemini-4-neon-high"}, frontier); !ok || prob != "" {
		t.Fatalf("CheckFrontier(with frontier) = (%v, %q), want (true, \"\")", ok, prob)
	}
	if ok, prob = CheckFrontier([]string{"claude-haiku-5-5-low"}, nil); !ok || prob != "" {
		t.Fatalf("CheckFrontier(no frontier configured) = (%v, %q), want (true, \"\")", ok, prob)
	}

	// Invalid and ambiguous [review] shapes fail closed.
	for _, bad := range []string{
		"[review]\nunknown = 1\n",
		"[review]\nfrontier = \"claude-opus-5-5\"\n",
		"[review]\nfrontier = [\"\"]\n",
		"[review]\nfrontier = [\"@xhigh\"]\n",
		"[review]\nfrontier = [\"grok-4.7@bogus\"]\n",
		"[review]\nfrontier = [\"grok-4.7@high@xhigh\"]\n",
		"[review]\nfrontier = [\"grok-4.7-high@xhigh\"]\n",
		"[review]\nfrontier = [\"bad model@high\"]\n",
	} {
		if _, err := Parse(bad, ".models.toml"); err == nil {
			t.Fatalf("expected parse error for %q, got nil", bad)
		}
	}
}
