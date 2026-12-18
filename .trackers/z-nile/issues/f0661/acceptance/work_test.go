package work_test

// f0661 (sequestered): `./zn work next` filters a session by the entry its unit's ticket picks, in
// z-nile/go/internal/cmd/work. check.sh runs this file overlaid into that package (`go test -overlay`), so it uses only
// exported API. Each test's name starts with the criterion it proves.

import (
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
	"znile/internal/cmd/work"
)

const agyTable = `
[clis.agy]
xlight = ["gemini-4-hydrogen-medium", "claude-sonnet-5-5-low", "gemini-4-hydrogen-medium"]
light = ["claude-sonnet-5-5-medium", "gemini-4-hydrogen-high"]
heavy = ["claude-opus-5-5-high", "gemini-4-neon-high"]
ultra = ["claude-opus-5-5-high", "gemini-4-carbon-high"]
[clis.agy.review]
light = ["claude-sonnet-5-5-medium", "claude-sonnet-5-5-medium", "gemini-4-neon-medium"]
heavy = ["claude-opus-5-5-high", "gemini-4-carbon-high"]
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

func TestF0661AC4TurnIn(t *testing.T) {
	in := work.Input{
		Rafts:  []work.RaftFact{{ID: "R0010", Issues: []string{"f0042", "c0007", "d0019"}}, {ID: "R0011"}},
		Issues: []work.IssueFact{{ID: "f0042", Raft: "R0010"}, {ID: "c0005"}},
	}
	for unit, want := range map[string]int{"R0010": 7, "f0042": 42, "c0005": 5, "R0011": 0, "R0999": 0, "": 0} {
		if got := work.TurnIn(in, unit); got != want {
			t.Errorf("TurnIn(%q) = %d, want %d", unit, got, want)
		}
	}
}

// idea-challenge on review.light [sonnet-medium, sonnet-medium, neon-medium] picks (1 + turn) mod 3
func TestF0661AC4LacksByTurn(t *testing.T) {
	l, err := g.Parse(agyTable, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	layers := []g.ModelsLayer{l}
	on := work.CapabilityOf(layers, "agy", "gemini-4-neon-medium")
	for turn := 0; turn < 6; turn++ {
		lack := on.Lacks("idea-challenge", "normal", turn)
		picksNeon := (1+turn)%3 == 2
		if picksNeon && lack != "" {
			t.Errorf("turn %d picks the session's neon-medium and lacks: %s", turn, lack)
		}
		if !picksNeon && !strings.Contains(lack, "idea-challenge/normal") {
			t.Errorf("turn %d picks sonnet-medium and the neon session is not filtered: %q", turn, lack)
		}
		// design is handed on to dispatch whatever the session runs
		if lack := on.Lacks("design", "normal", turn); lack != "" {
			t.Errorf("turn %d: design lacks %s", turn, lack)
		}
	}
}
