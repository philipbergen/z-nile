package guardutil_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
)

const rotationFixture = `
[clis.claude]
xlight = "claude-haiku-5-5-low"
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = ["claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"]
ultra = ["claude-fable-5-2"]
[clis.grok]
xlight = ["grok-4.7", "gemini-4-hydrogen"]
light = ["grok-4.7-high", "gemini-4-neon"]
heavy = ["claude-opus-5-5", "gemini-4-neon"]
ultra = ["claude-fable-5-2", "gemini-4-carbon"]
[clis.agent]
xlight = ["grok-4.7", "gemini-4-hydrogen"]
light = ["claude-sonnet-5-5", "gemini-4-neon"]
heavy = ["gemini-4-neon", "claude-opus-5-5", "claude-opus-5-5", "gemini-4-neon"]
ultra = ["claude-fable-5-2", "gemini-4-carbon"]
max_calls = 200
max_minutes = 240
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

func parseRotationFixture(t *testing.T, text string) []g.ModelsLayer {
	t.Helper()
	l, err := g.Parse(text, ".models.toml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	layers := []g.ModelsLayer{l}
	if _, err := g.Config(layers); err != nil {
		t.Fatalf("Config: %v", err)
	}
	return layers
}

func TestRotationHelpers(t *testing.T) {
	t.Parallel()
	if got := g.Ordinal("design-answer"); got != g.Ordinal("design") {
		t.Errorf("Ordinal(design-answer) = %d, want %d", got, g.Ordinal("design"))
	}
	if got := g.Ordinal("final-answer"); got != g.Ordinal("code") {
		t.Errorf("Ordinal(final-answer) = %d, want %d", got, g.Ordinal("code"))
	}
	if got := g.Ordinal("trace"); got != g.Ordinal("code") {
		t.Errorf("Ordinal(trace) = %d, want %d", got, g.Ordinal("code"))
	}
	if got := g.Ordinal("fix"); got != g.Ordinal("code") {
		t.Errorf("Ordinal(fix) = %d, want %d", got, g.Ordinal("code"))
	}
	if got := g.Ordinal("nope"); got != -1 {
		t.Errorf("Ordinal(nope) = %d, want -1", got)
	}
	if got := g.TurnOf("R0336", []string{"f0700", "c0617", "d0650"}); got != 617 {
		t.Errorf("TurnOf raft = %d, want 617", got)
	}
	if got := g.TurnOf("R0001", nil); got != 0 {
		t.Errorf("TurnOf empty raft = %d, want 0", got)
	}
	if got := g.TurnOf("f0661", nil); got != 661 {
		t.Errorf("TurnOf issue = %d, want 661", got)
	}
	if got := g.PickIndex("design", 661, 3); got != 0 {
		t.Errorf("PickIndex = %d, want 0", got)
	}
	if got := g.PickIndex("", 661, 3); got != 0 {
		t.Errorf("PickIndex bare alias = %d, want 0", got)
	}
	if got := g.TicketTurn("f0700", "R0336", []string{"f0700", "c0617"}, "code"); got != 617 {
		t.Errorf("TicketTurn raft step = %d, want 617", got)
	}
	if got := g.TicketTurn("f0700", "R0336", []string{"f0700", "c0617"}, "design"); got != 700 {
		t.Errorf("TicketTurn design = %d, want 700", got)
	}
}

func TestRotationResolutionAndAvoidance(t *testing.T) {
	t.Parallel()
	layers := parseRotationFixture(t, rotationFixture)
	// Plain id splits effort on claude.
	sp, why, err := g.ResolveActivityAt(layers, "claude", "idea", "normal", "", "", 5)
	if err != nil || sp == nil || sp.Model != "claude-haiku-5-5" || sp.Effort != "low" || sp.Entries != 1 {
		t.Fatalf("claude plain id: sp=%+v why=%q err=%v", sp, why, err)
	}
	// Repeat entries allowed on agent.heavy (neon:opus:opus:neon); strict preference order picks entry 1.
	sp, why, err = g.ResolveActivityAt(layers, "agent", "design", "normal", "", "", 0)
	if err != nil || sp == nil || sp.Entries != 4 || sp.Model != "gemini-4-neon" || sp.Entry != 1 {
		t.Fatalf("agent design turn 0: sp=%+v why=%q err=%v", sp, why, err)
	}
	// Review scans past writer model when indexed entry matches.
	rv, why, err := g.ResolveReviewAt(layers, "agent", "design-review", "normal", []string{"gemini-4-neon"}, "", 1)
	if err != nil || rv == nil || rv.SameAsAuthor || rv.Model != "claude-opus-5-5" {
		t.Fatalf("agent review turn 1 avoiding neon: rv=%+v why=%q err=%v", rv, why, err)
	}
	// All authors match: keep entry 1 and mark SameAsAuthor.
	allAuthors := []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"}
	rv, _, err = g.ResolveReviewAt(layers, "claude", "design-review", "normal", allAuthors, "", 1)
	if err != nil || rv == nil || !rv.SameAsAuthor || rv.Model != "claude-opus-5-5" || rv.Entry != 1 {
		t.Fatalf("claude review all match: rv=%+v err=%v", rv, err)
	}
	// Direct model setting matches non-first entry in a list.
	directText := strings.Replace(rotationFixture, "normal = \"heavy\"", "normal = { model = \"gemini-4-neon\" }", 1)
	directLayers := parseRotationFixture(t, directText)
	ds, dwhy, derr := g.ResolveActivityAt(directLayers, "grok", "design", "normal", "", "", 0)
	if derr != nil || ds == nil || ds.Model != "gemini-4-neon" {
		t.Fatalf("direct model in list: ds=%+v why=%q err=%v", ds, dwhy, derr)
	}
}

func TestRotationValidationAndGrok(t *testing.T) {
	t.Parallel()
	bad := strings.Replace(rotationFixture, `heavy = ["claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"]`,
		`heavy = ["claude-opus-5-5", { id = "claude-sonnet-5-5" }]`, 1)
	if _, err := g.Parse(bad, "f.toml"); err == nil || !strings.Contains(err.Error(), "clis.claude.heavy[2]") {
		t.Errorf("expected refusal for { id } in CLI list, got %v", err)
	}
	empty := strings.Replace(rotationFixture, `heavy = ["claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"]`, `heavy = []`, 1)
	if _, err := g.Parse(empty, "f.toml"); err == nil || !strings.Contains(err.Error(), "clis.claude.heavy is empty") {
		t.Errorf("expected refusal for empty list, got %v", err)
	}
	layers := parseRotationFixture(t, rotationFixture)
	models, err := g.ModelsOf(layers, "grok")
	if err != nil || !slices.Contains(models, "claude-opus-5-5") || !slices.Contains(models, "gemini-4-carbon") {
		t.Errorf("ModelsOf(grok) = %v err=%v", models, err)
	}
	if !g.Delegated("grok", "code") || g.Delegated("grok", "idea-challenge") {
		t.Errorf("unexpected grok delegation flags")
	}
	if !g.DelegatingSession(map[string]string{"GROK_SESSION_ID": "s1"}) {
		t.Errorf("GROK_SESSION_ID should be a delegating session")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".grok", "agent-host", "sessions", "s1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "grok-session-model"), []byte("gemini-4-neon\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, why := g.GrokModel(map[string]string{"HOME": home, "GROK_SESSION_ID": "s1"}); m != "gemini-4-neon" || why != "" {
		t.Errorf("GrokModel = %q %q", m, why)
	}
}
