package guardutil

import (
	"strings"
	"testing"
)

func TestResolveActivityAliasBlocksUnverifiedFinalReview(t *testing.T) {
	t.Parallel()
	tomlText := `
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
[clis.agy]
heavy = { model = "gemini-4-neon-medium" }
[activities.final-review]
max_tokens = 3000000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.idea]
max_tokens = 500000
all = "heavy"
[activities.idea-challenge]
max_tokens = 500000
all = "heavy"
[activities.design]
max_tokens = 3000000
all = "heavy"
[activities.design-review]
max_tokens = 3000000
all = "heavy"
[activities.raft]
max_tokens = 3000000
all = "heavy"
[activities.raft-review]
max_tokens = 3000000
all = "heavy"
[activities.code]
max_tokens = 12000000
all = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`
	layer, err := Parse(tomlText, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	sp, why, err := ResolveActivityAlias([]ModelsLayer{layer}, "kimi", "final-review", "heavy")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sp != nil || !strings.Contains(why, "final-review") {
		t.Fatalf("expected kimi final-review blocked, got sp=%+v why=%q", sp, why)
	}
	agySp, agyWhy, err := ResolveActivityAlias([]ModelsLayer{layer}, "agy", "final-review", "heavy")
	if err != nil || agySp == nil {
		t.Fatalf("expected agy final-review allowed, got sp=%+v why=%q err=%v", agySp, agyWhy, err)
	}
}
