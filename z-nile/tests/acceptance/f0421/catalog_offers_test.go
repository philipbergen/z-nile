package guardutil_test

// f0421 (sequestered): black-box acceptance tests for root [catalog] and per-CLI offers
// resolution in strict preference order. Standard library only; check.sh overlays this
// file into internal/cmd/guardutil (`go test -overlay`).

import (
	"slices"
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
)

const f0421CatalogFixture = `
[catalog]
xlight = ["claude-haiku-5-5-low", "gemini-helium-low"]
light = ["claude-sonnet-5-6-medium", "grok-4.7-high", "gemini-helium-medium", "gemini-4-neon-low"]
heavy = ["claude-opus-5-5-high", "claude-opus-5-5-none", "gemini-4-neon-medium", "gemini-4-carbon-medium", "kimi-code-k3.1-pro"]
ultra = [{ id = "claude-fable-5-2-high", context = 1000000 }, "gemini-4-carbon-high"]

[clis.claude]
offers = ["claude-"]

[clis.grok]
offers = ["grok-4.7"]

[clis.agent]
offers = ["gemini-4-neon-medium", "gemini-4-carbon-medium"]
max_calls = 200
max_minutes = 240

[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }

[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-"]
light = ["gemini-helium-medium"]
[clis.agy.review]
light = ["gemini-4-neon-low"]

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

func parseF0421(t *testing.T, text string) []g.ModelsLayer {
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

func TestF0421AC1_CatalogOffersPreferenceOrder(t *testing.T) {
	t.Parallel()
	layers := parseF0421(t, f0421CatalogFixture)

	// Effort-flag CLI (claude) derives from [catalog] filtered by offers, splits valid efforts,
	// preserves context, and skips unsupported effort words ("none").
	sp, why, err := g.ResolveActivityAt(layers, "claude", "design", "normal", "", "", 3)
	if err != nil || sp == nil || sp.Model != "claude-opus-5-5" || sp.Effort != "high" || sp.Entry != 1 || sp.Entries != 1 {
		t.Fatalf("claude design/normal = %+v why=%q err=%v, want claude-opus-5-5@high 1/1", sp, why, err)
	}
	ultra, why, err := g.ResolveActivityAt(layers, "claude", "final-review", "risky", "", "", 0)
	if err != nil || ultra == nil || ultra.Model != "claude-fable-5-2" || ultra.Effort != "high" || ultra.Context != 1000000 {
		t.Fatalf("claude final-review/risky = %+v why=%q err=%v, want claude-fable-5-2@high ctx=1000000", ultra, why, err)
	}

	// Effort-flag CLI (grok) matches base offer "grok-4.7" against catalog entry "grok-4.7-high".
	gr, why, err := g.ResolveActivityAt(layers, "grok", "code", "normal", "", "", 2)
	if err != nil || gr == nil || gr.Model != "grok-4.7" || gr.Effort != "high" || gr.Entry != 1 || gr.Entries != 1 {
		t.Fatalf("grok code/normal = %+v why=%q err=%v, want grok-4.7@high 1/1", gr, why, err)
	}

	// Multi-entry catalog-derived list (agent heavy) follows strict preference order across turns:
	// writers pick entry 1; reviews skip matching authors and fall back to entry 1 SameAsAuthor.
	for _, turn := range []int{0, 1, 7} {
		w, wwhy, werr := g.ResolveActivityAt(layers, "agent", "design", "normal", "", "", turn)
		if werr != nil || w == nil || w.Model != "gemini-4-neon-medium" || w.Entry != 1 || w.Entries != 2 {
			t.Fatalf("turn %d agent design/normal = %+v why=%q err=%v, want neon 1/2", turn, w, wwhy, werr)
		}
		rv, rwhy, rerr := g.ResolveReviewAt(layers, "agent", "design-review", "normal", []string{"gemini-4-neon-medium"}, "", turn)
		if rerr != nil || rv == nil || rv.Model != "gemini-4-carbon-medium" || rv.Entry != 2 || rv.Entries != 2 || rv.SameAsAuthor {
			t.Fatalf("turn %d agent review avoiding neon = %+v why=%q err=%v, want carbon 2/2", turn, rv, rwhy, rerr)
		}
		all, awhy, aerr := g.ResolveReviewAt(layers, "agent", "design-review", "normal", []string{"gemini-4-neon-medium", "gemini-4-carbon-medium"}, "", turn)
		if aerr != nil || all == nil || all.Model != "gemini-4-neon-medium" || all.Entry != 1 || !all.SameAsAuthor {
			t.Fatalf("turn %d agent review all match = %+v why=%q err=%v, want neon 1/2 same-model", turn, all, awhy, aerr)
		}
	}

	// Explicit CLI lists remain exclusive: catalog entries never leak into agy plain light or review.light.
	agyPlain, why, err := g.ResolveActivityAt(layers, "agy", "code", "normal", "", "", 0)
	if err != nil || agyPlain == nil || agyPlain.Model != "gemini-helium-medium" || agyPlain.Entries != 1 {
		t.Fatalf("agy code/normal = %+v why=%q err=%v, want helium 1/1", agyPlain, why, err)
	}
	agyRev, why, err := g.ResolveReviewAt(layers, "agy", "idea-challenge", "normal", []string{"gemini-4-neon-low"}, "", 0)
	if err != nil || agyRev == nil || agyRev.Model != "gemini-4-neon-low" || agyRev.Entries != 1 || !agyRev.SameAsAuthor {
		t.Fatalf("agy review light = %+v why=%q err=%v, want neon-low 1/1 same-model", agyRev, why, err)
	}

	// Direct model setting resolves via catalog-derived availability (and retains catalog rank).
	directText := strings.Replace(f0421CatalogFixture, "normal = \"heavy\"", "normal = { model = \"gemini-4-carbon-medium\" }", 1)
	directLayers := parseF0421(t, directText)
	ds, dwhy, derr := g.ResolveActivityAt(directLayers, "agent", "design", "normal", "", "", 0)
	if derr != nil || ds == nil || ds.Model != "gemini-4-carbon-medium" || ds.Rank != 3 {
		t.Fatalf("direct catalog model on agent = %+v why=%q err=%v, want carbon rank 3", ds, dwhy, derr)
	}
}

func TestF0421AC2_SharedCallersAndOfferedForCLI(t *testing.T) {
	t.Parallel()
	layers := parseF0421(t, f0421CatalogFixture)

	// ModelsOf and NeedsSession include catalog-derived entries.
	agentModels, err := g.ModelsOf(layers, "agent")
	if err != nil || !slices.Equal(agentModels, []string{"gemini-4-carbon-medium", "gemini-4-neon-medium"}) {
		t.Fatalf("ModelsOf(agent) = %v err=%v", agentModels, err)
	}
	needs, err := g.NeedsSession(layers, "agent")
	if err != nil || !needs {
		t.Fatalf("NeedsSession(agent) = %v err=%v, want true", needs, err)
	}

	// CanList allows a session on the second catalog-derived entry for a level it covers.
	canCarbon, err := g.CanList(layers, "agent", "gemini-4-carbon-medium")
	if err != nil || !slices.Contains(canCarbon, "approve/normal") || slices.Contains(canCarbon, "idea/normal") {
		t.Fatalf("CanList(agent, carbon) = %v err=%v", canCarbon, err)
	}

	// Deliverers, WaitingAt, FallbackSpecsAt, PickReviewer, BuilderGuessAt all see catalog-derived CLIs.
	deliv, err := g.Deliverers(layers, "design", "normal")
	if err != nil || !slices.Equal(deliv, []string{"claude", "agent", "kimi", "agy"}) {
		t.Fatalf("Deliverers(design/normal) = %v err=%v, want [claude agent kimi agy]", deliv, err)
	}
	wait, err := g.WaitingAt(layers, "approve", "normal", 0)
	if err != nil || !strings.Contains(wait, "agent running gemini-4-neon-medium") {
		t.Fatalf("WaitingAt(approve/normal) = %q err=%v", wait, err)
	}
	fbs, err := g.FallbackSpecsAt(layers, "claude", "design", "normal", nil, 0)
	if err != nil || len(fbs) < 2 || fbs[0].CLI != "agent" || fbs[0].Model != "gemini-4-neon-medium" {
		t.Fatalf("FallbackSpecsAt = %+v err=%v", fbs, err)
	}
	picked, _, err := g.PickReviewer(layers, []string{"agent"}, "design-review", "normal", []string{"gemini-4-neon-medium"}, nil)
	if err != nil || picked == nil || picked.Model != "gemini-4-carbon-medium" || picked.SameAsAuthor {
		t.Fatalf("PickReviewer = %+v err=%v", picked, err)
	}
	guess, err := g.BuilderGuessAt(layers, "claude", "normal", 0)
	if err != nil || guess != "claude-sonnet-5-6" {
		t.Fatalf("BuilderGuessAt(claude/normal) = %q err=%v, want claude-sonnet-5-6", guess, err)
	}

	// ResolveAlias and ResolveActivityAlias both thread cfg.Catalog cleanly (covering ./zn model <alias>).
	aliasAgent, why, err := g.ResolveAlias(layers, "agent", "heavy")
	if err != nil || aliasAgent == nil || aliasAgent.Model != "gemini-4-neon-medium" || aliasAgent.Entry != 1 || aliasAgent.Entries != 2 {
		t.Fatalf("ResolveAlias(agent, heavy) = %+v why=%q err=%v, want neon 1/2", aliasAgent, why, err)
	}
	aliasClaude, why, err := g.ResolveAlias(layers, "claude", "heavy")
	if err != nil || aliasClaude == nil || aliasClaude.Model != "claude-opus-5-5" || aliasClaude.Effort != "high" {
		t.Fatalf("ResolveAlias(claude, heavy) = %+v why=%q err=%v, want claude-opus-5-5@high", aliasClaude, why, err)
	}
	actAliasHeavy, why, err := g.ResolveActivityAlias(layers, "agy", "design-review", "heavy")
	if err != nil || actAliasHeavy == nil || actAliasHeavy.Model != "gemini-4-neon-medium" {
		t.Fatalf("ResolveActivityAlias(agy, design-review, heavy) = %+v why=%q err=%v, want gemini-4-neon-medium", actAliasHeavy, why, err)
	}
	actAliasLight, why, err := g.ResolveActivityAlias(layers, "agy", "design-review", "light")
	if err != nil || actAliasLight == nil || actAliasLight.Model != "gemini-4-neon-low" || actAliasLight.Entries != 1 {
		t.Fatalf("ResolveActivityAlias(agy, design-review, light) = %+v why=%q err=%v, want gemini-4-neon-low 1/1", actAliasLight, why, err)
	}

	// ConfiguredEntries includes catalog-derived models for live preflight/doctor.
	entries, err := g.ConfiguredEntries(layers, "agent")
	if err != nil {
		t.Fatalf("ConfiguredEntries(agent): %v", err)
	}
	foundNeon, foundCarbon := false, false
	for _, e := range entries {
		if e.Model == "gemini-4-neon-medium" {
			foundNeon = true
		}
		if e.Model == "gemini-4-carbon-medium" {
			foundCarbon = true
		}
	}
	if !foundNeon || !foundCarbon {
		t.Fatalf("ConfiguredEntries(agent) missing catalog entries: %+v", entries)
	}

	// Exact effort-carrying offers on an effort-flag CLI are accepted for that effort and reject other efforts.
	exactOK := strings.Replace(f0421CatalogFixture, `offers = ["claude-"]`, `offers = ["claude-haiku-5-5-low", "claude-sonnet-5-6-medium", "claude-opus-5-5-high", "claude-fable-5-2-high"]`+"\n"+`heavy = { model = "claude-opus-5-5", effort = "high" }`, 1)
	if _, err := g.Config(func() []g.ModelsLayer {
		l, perr := g.Parse(exactOK, ".models.toml")
		if perr != nil {
			t.Fatalf("exactOK Parse: %v", perr)
		}
		return []g.ModelsLayer{l}
	}()); err != nil {
		t.Fatalf("exact effort-carrying offer rejected: %v", err)
	}
	exactBad := strings.Replace(exactOK, `heavy = { model = "claude-opus-5-5", effort = "high" }`, `heavy = { model = "claude-opus-5-5", effort = "medium" }`, 1)
	bl, berr := g.Parse(exactBad, ".models.toml")
	if berr == nil {
		_, berr = g.Config([]g.ModelsLayer{bl})
	}
	if berr == nil || !strings.Contains(berr.Error(), "offers") {
		t.Fatalf("unoffered effort unexpectedly accepted: %v", berr)
	}
}

func TestF0421AC3_CatalogGuardrailsFailClosed(t *testing.T) {
	t.Parallel()
	rootLayer, err := g.Parse(f0421CatalogFixture, ".models.toml")
	if err != nil {
		t.Fatalf("Parse root: %v", err)
	}

	// Closer-file [catalog] is refused.
	closer, err := g.Parse("[catalog]\nheavy = [\"claude-opus-5-5-high\"]\n", "sub/.models.toml")
	if err != nil {
		t.Fatalf("Parse closer: %v", err)
	}
	if _, err := g.Config([]g.ModelsLayer{rootLayer, closer}); err == nil || !strings.Contains(err.Error(), "root .models.toml only") {
		t.Fatalf("closer [catalog] err = %v, want root-only refusal", err)
	}

	// Unplaced explicit entry is refused when [catalog] exists (offered by agy, absent from [catalog]).
	unplaced := strings.Replace(f0421CatalogFixture, `light = ["gemini-helium-medium"]`, `light = ["gemini-helium-xhigh"]`, 1)
	ul, uerr := g.Parse(unplaced, ".models.toml")
	if uerr != nil {
		t.Fatalf("Parse unplaced fixture: %v", uerr)
	}
	if _, uerr = g.Config([]g.ModelsLayer{ul}); uerr == nil || !strings.Contains(uerr.Error(), "not placed") {
		t.Fatalf("unplaced entry err = %v, want not placed refusal", uerr)
	}

	// Upward-placed explicit entry is refused (xlight entry placed at light).
	upward := strings.Replace(f0421CatalogFixture, `light = ["gemini-helium-medium"]`, `light = ["gemini-helium-low"]`, 1)
	pl, perr := g.Parse(upward, ".models.toml")
	if perr != nil {
		t.Fatalf("Parse upward fixture: %v", perr)
	}
	if _, perr = g.Config([]g.ModelsLayer{pl}); perr == nil || !strings.Contains(perr.Error(), "never higher") {
		t.Fatalf("upward entry err = %v, want never higher refusal", perr)
	}

	// Duplicate entry across catalog levels and -fast in catalog are refused.
	if _, err := g.Parse("[catalog]\nlight = [\"gemini-helium-medium\"]\nheavy = [\"gemini-helium-medium\"]\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "one level") {
		t.Fatalf("duplicate catalog entry err = %v, want one level refusal", err)
	}
	if _, err := g.Parse("[catalog]\nlight = [\"grok-4.7-high-fast\"]\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "-fast") {
		t.Fatalf("-fast catalog entry err = %v, want -fast refusal", err)
	}

	// A CLI without offers derives zero catalog entries (fail closed).
	layers := []g.ModelsLayer{rootLayer}
	if sp, why, err := g.ResolveActivityAt(layers, "kimi", "code", "normal", "", "", 0); err != nil || sp != nil || !strings.Contains(why, "does not define") {
		t.Fatalf("kimi without offers derived code/normal: sp=%+v why=%q err=%v", sp, why, err)
	}
}
