package work_test

// f0661 (sequestered): `./zn work next` filters a session by the entry its unit's ticket picks, in
// z-nile/go/internal/cmd/work. check.sh runs this file overlaid into that package (`go test -overlay`), so it uses only
// exported API. Each test's name starts with the criterion it proves.

import (
	"strings"
	"testing"

	"znile/internal/cmd/board"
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
	cases := []struct {
		d        work.Decision
		activity string
		want     int
	}{
		{work.Decision{Raft: "R0010", Action: "build"}, "code", 7},        // a raft's step: its lowest member's number
		{work.Decision{Raft: "R0010", Ticket: "f0042"}, "code", 7},        // a member's raft step: the raft's
		{work.Decision{Raft: "R0010", Ticket: "f0042"}, "idea", 42},       // a member's rework: its own number
		{work.Decision{Raft: "R0010", Ticket: "f0042"}, "design", 42},     // the same for a design rework
		{work.Decision{Ticket: "f0042"}, "final-answer", 7},               // the raft read from the issue
		{work.Decision{Ticket: "c0005"}, "design", 5},                     // in no raft
		{work.Decision{Ticket: "c0005"}, "code", 5},                       // in no raft, a raft step is still its own
		{work.Decision{Raft: "R0011", Action: "build"}, "code", 0},        // a raft with no members
		{work.Decision{Raft: "R0999", Action: "build"}, "raft-review", 0}, // a raft the facts lack
	}
	for _, c := range cases {
		if got := work.TurnIn(in, c.d, c.activity); got != c.want {
			t.Errorf("TurnIn(%+v, %s) = %d, want %d", c.d, c.activity, got, c.want)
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
	// the waiting line names the turn's pick, not turn 0's
	if lack := on.Lacks("idea-challenge", "normal", 21); !strings.Contains(lack, "agy running claude-sonnet-5-5-medium") {
		t.Errorf("turn 21 waits for %q", lack)
	}
}

// the waiting lines of the board pass each active raft's own turn to the need
func TestF0661AC4WaitingForTakesTheRaftsTurn(t *testing.T) {
	rafts := []work.RaftFact{{ID: "R0020", Where: "active", DesignReady: true, DepsMet: true, Issues: []string{"f0031", "c0013"}}}
	workers := []board.LiveWorker{{Can: []string{"none/normal"}}}
	turns := []int{}
	lines := work.WaitingFor(rafts, workers, func(activity, level string, turn int) string {
		turns = append(turns, turn)
		return activity + "/" + level
	})
	if len(lines) != 1 || len(turns) != 1 || turns[0] != 13 {
		t.Errorf("WaitingFor lines %v with turns %v, want one line with turn 13", lines, turns)
	}
}
