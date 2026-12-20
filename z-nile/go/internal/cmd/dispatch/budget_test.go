package dispatch

import (
	"testing"

	"znile/internal/budget"
	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
)

func TestHardCapForSpecFailClosed(t *testing.T) {
	t.Parallel()
	r := &modelRun{
		budgetCfg: budget.Config{
			Present: true,
			Pricing: map[string]budget.Pricing{
				"claude-heavy-high": {InputPerMTok: 10, OutputPerMTok: 50},
			},
			Tributaries: map[string]budget.TributaryConfig{
				"pipeline": {Name: "pipeline", Period: "monthly", EnvelopeUSD: 100, HardCapUSD: 2.0, WarnPct: 85, BoardWarning: true},
			},
		},
		budgetThemes: []string{"pipeline"},
	}

	// Unmetered runtime refused.
	kimi, _ := modelstep.Get("kimi-cli")
	if _, _, why := r.hardCapForSpec(guardutil.Spec{CLI: "kimi", Runtime: "kimi-cli", Model: "kimi-code-k3.1-pro"}, kimi); why == "" {
		t.Fatalf("expected refusal for kimi-cli under hard_cap_usd > 0")
	}
	agent, _ := modelstep.Get("cursor-cli")
	if _, _, why := r.hardCapForSpec(guardutil.Spec{CLI: "agent", Runtime: "cursor-cli", Model: "gemini-4-neon"}, agent); why == "" {
		t.Fatalf("expected refusal for cursor-cli under hard_cap_usd > 0")
	}

	// Unpriced model refused.
	claude, _ := modelstep.Get("claude-cli")
	if _, _, why := r.hardCapForSpec(guardutil.Spec{CLI: "claude", Runtime: "claude-cli", Model: "unknown-model", Effort: "high"}, claude); why == "" {
		t.Fatalf("expected refusal for unpriced model under hard_cap_usd > 0")
	}

	// Priced request-metered runtime accepted.
	capUSD, p, why := r.hardCapForSpec(guardutil.Spec{CLI: "claude", Runtime: "claude-cli", Model: "claude-heavy", Effort: "high"}, claude)
	if why != "" || capUSD != 2.0 || p == nil || p.InputPerMTok != 10 {
		t.Fatalf("expected priced claude-cli accepted, got cap=%g p=%+v why=%q", capUSD, p, why)
	}
}
