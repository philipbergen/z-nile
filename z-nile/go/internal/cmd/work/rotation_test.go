package work

import (
	"strings"
	"testing"

	"znile/internal/cmd/board"
	g "znile/internal/cmd/guardutil"
)

func TestTurnInAndCapabilityByTurn(t *testing.T) {
	t.Parallel()
	in := Input{
		Rafts:  []RaftFact{{ID: "R0010", Issues: []string{"f0042", "c0007"}}},
		Issues: []IssueFact{{ID: "f0042", Raft: "R0010"}},
	}
	if got := TurnIn(in, Decision{Raft: "R0010", Ticket: "f0042"}, "code"); got != 7 {
		t.Errorf("TurnIn raft step = %d, want 7", got)
	}
	if got := TurnIn(in, Decision{Raft: "R0010", Ticket: "f0042"}, "design"); got != 42 {
		t.Errorf("TurnIn design rework = %d, want 42", got)
	}
	const tbl = `
[clis.agy]
xlight = ["gemini-4-hydrogen-medium", "claude-sonnet-5-5-low"]
light = ["claude-sonnet-5-5-medium", "gemini-helium-high"]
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
all = "light"
[activities.final-review]
max_tokens = 3000000
all = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`
	l, err := g.Parse(tbl, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	on := CapabilityOf([]g.ModelsLayer{l}, "agy", "gemini-4-neon-medium")
	if lack := on.Lacks("idea-challenge", "normal", 1); !strings.Contains(lack, "claude-sonnet-5-5-medium") {
		t.Errorf("turn 1 picks sonnet-medium (entry 1), got lack=%q", lack)
	}
	if lack := on.Lacks("idea-challenge", "normal", 0); !strings.Contains(lack, "claude-sonnet-5-5-medium") {
		t.Errorf("turn 0 picks sonnet-medium, got lack=%q", lack)
	}
	var gotTurn int
	lines := WaitingFor(
		[]RaftFact{{ID: "R0020", Where: "active", DesignReady: true, DepsMet: true, Issues: []string{"f0031", "c0013"}}},
		[]board.LiveWorker{{Can: []string{"none/normal"}}},
		func(act, lvl string, turn int) string {
			gotTurn = turn
			return act + "/" + lvl
		},
	)
	if len(lines) != 1 || gotTurn != 13 {
		t.Errorf("WaitingFor lines=%v gotTurn=%d, want 1 line turn 13", lines, gotTurn)
	}
}
