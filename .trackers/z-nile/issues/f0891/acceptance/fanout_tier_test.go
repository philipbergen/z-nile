package work_test

// f0891 AC4 (sequestered): `zn work fanout` (`PlanFanout` with `CapabilityOf`) accepts
// higher-tier and equal-tier sessions (including `gemini-helium-high` at `[clis.agy].xlight`
// and `[catalog].heavy`) and skips strictly lower-tier or unrankable sessions.
// Overlaid into z-nile/go/internal/cmd/work.

import (
	"testing"

	g "znile/internal/cmd/guardutil"
	"znile/internal/cmd/work"
)

const f0891FanoutModelsTOML = `
[catalog]
xlight = ["gemini-helium-low"]
light = ["gemini-helium-medium"]
heavy = ["gemini-helium-high", "gemini-4-neon-medium"]
ultra = ["gemini-helium-xhigh", "gemini-4-neon-high"]

[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-"]
xlight = { model = "gemini-helium-high" }
light = { model = "gemini-helium-xhigh" }
heavy = { model = "gemini-4-neon-medium" }
ultra = { model = "gemini-4-neon-high" }

[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }

[activities.idea]
max_tokens = 500000
easy = "xlight"
normal = "xlight"
risky = "light"
[activities.idea-challenge]
max_tokens = 500000
easy = "light"
normal = "light"
risky = "heavy"
[activities.design]
max_tokens = 3000000
all = "heavy"
[activities.design-review]
max_tokens = 3000000
all = "heavy"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "heavy"
[activities.code]
max_tokens = 12000000
all = "heavy"
[activities.final-review]
max_tokens = 3000000
all = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

func TestF0891AC4_WorkFanoutTierCapability(t *testing.T) {
	t.Parallel()
	layer, err := g.Parse(f0891FanoutModelsTOML, ".models.toml")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	layers := []g.ModelsLayer{layer}
	if _, err := g.Config(layers); err != nil {
		t.Fatalf("config: %v", err)
	}

	makeInput := func(session string) work.Input {
		return work.Input{
			Capable: work.CapabilityOf(layers, "agy", session),
			Issues: []work.IssueFact{
				{
					ID:         "f0010",
					Root:       ".trackers/z-nile",
					Status:     "new",
					Level:      "normal",
					DraftBlock: "no idea-review-001.md",
				},
			},
		}
	}

	// Higher-tier ultra session (gemini-4-neon-high) satisfies idea (heavy) and idea-challenge (heavy).
	planHigh := work.PlanFanout(makeInput("gemini-4-neon-high"), work.FanoutOpts{MaxConcurrency: 2})
	if len(planHigh.Tasks) != 1 || planHigh.Tasks[0].ID != "f0010" {
		t.Fatalf("higher-tier session skipped f0010: tasks=%+v skips=%+v", planHigh.Tasks, planHigh.Skips)
	}

	// Equal catalog heavy session (gemini-helium-high at [clis.agy].xlight vs [catalog].heavy) satisfies both.
	planEqual := work.PlanFanout(makeInput("gemini-helium-high"), work.FanoutOpts{MaxConcurrency: 2})
	if len(planEqual.Tasks) != 1 || planEqual.Tasks[0].ID != "f0010" {
		t.Fatalf("equal catalog-heavy session (gemini-helium-high) skipped f0010: tasks=%+v skips=%+v", planEqual.Tasks, planEqual.Skips)
	}

	// Strictly lower-tier session (gemini-helium-low, catalog xlight=1 < heavy=3) skips f0010.
	planLow := work.PlanFanout(makeInput("gemini-helium-low"), work.FanoutOpts{MaxConcurrency: 2})
	if len(planLow.Tasks) != 0 || len(planLow.Skips) == 0 {
		t.Fatalf("lower-tier session must skip f0010: tasks=%+v skips=%+v", planLow.Tasks, planLow.Skips)
	}

	// Unrankable session skips f0010.
	planUnk := work.PlanFanout(makeInput("gemini-unranked"), work.FanoutOpts{MaxConcurrency: 2})
	if len(planUnk.Tasks) != 0 || len(planUnk.Skips) == 0 {
		t.Fatalf("unrankable session must skip f0010: tasks=%+v skips=%+v", planUnk.Tasks, planUnk.Skips)
	}
}
