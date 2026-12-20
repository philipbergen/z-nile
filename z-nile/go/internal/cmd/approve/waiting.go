// Package approve records the owner's approvals: `zn approve <issue>` finds where a design is and records its contract there, and the
// walkthrough forms queue what waits, take the owner's rulings and apply them at a terminal.
package approve

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"znile/internal/cmd/board"
	"znile/internal/trackerfmt"
)

// Fact is what one ticket's verdict is judged on.
type Fact struct {
	Stage            string   // "draft": the design is not ready; "designed"; "built": its layer exists
	Approval         string   // "none" | "bad" | "holds" | "guesses" | "stale"
	Changed          []string // the contract parts that differ from the last approval row
	Guesses          int      // the count in guesses.md
	Lands            bool     // its raft was readied with `Lands: approved`
	ReworkOpen       bool
	ReworkSince      *int   // N of the newest rework entry when it is later than the last approval row
	StackHold        string // non-empty formatted stack hold when this raft is held in the inbox
	PreCode          bool   // its risk asks for an approval before coding, even with no guesses
	Mode             string // resolved/collapsed approval mode; empty preserves legacy PreCode rule
	PostCodeApproved bool   // newest approved row in provenance.md has stage=post-code matching contract hash
}

// Verdict says whether a ticket waits for the owner, and why.
type Verdict struct {
	State string // "waits" | "clear" | "working"
	Why   string
}

// Placed is a ticket's unit (its raft, or itself) and its layer in it.
type Placed struct {
	ID    string
	Unit  string
	Layer int
}

// DepUnit is a raft or a raftless ticket and the units it waits on.
type DepUnit = board.DepUnit

// WaitingOf is the one rule for what waits for the owner: the first case that matches decides.
func WaitingOf(f Fact) Verdict {
	if f.Stage == "draft" {
		return Verdict{"working", "its design is not ready"}
	}
	if f.ReworkOpen {
		return Verdict{"working", "a rework is open"}
	}
	if f.StackHold != "" {
		return Verdict{"waits", "held: " + f.StackHold}
	}
	if f.Mode != "" {
		v := trackerfmt.EvalApprovalWaiting(trackerfmt.ApprovalWaitInput{
			Stage:            f.Stage,
			Mode:             f.Mode,
			Approval:         f.Approval,
			Changed:          f.Changed,
			Guesses:          f.Guesses,
			Lands:            f.Lands,
			ReworkOpen:       f.ReworkOpen,
			ReworkSince:      f.ReworkSince,
			PostCodeApproved: f.PostCodeApproved,
		})
		return Verdict{State: v.State, Why: v.Why}
	}
	switch {
	case f.Stage == "draft":
		return Verdict{"working", "its design is not ready"}
	case f.ReworkOpen:
		return Verdict{"working", "a rework is open"}
	case f.StackHold != "":
		return Verdict{"waits", "held: " + f.StackHold}
	case f.Approval == "bad":
		return Verdict{"waits", "approval.md does not parse"}
	case f.ReworkSince != nil:
		return Verdict{"waits", fmt.Sprintf("reworked since approval (W%d)", *f.ReworkSince)}
	case f.Approval == "guesses" || f.Approval == "stale":
		parts := "design"
		if len(f.Changed) > 0 {
			parts = strings.Join(f.Changed, ", ")
		}
		return Verdict{"waits", "changed: " + parts}
	case f.Approval == "none" && (f.Guesses > 0 || f.Lands || f.PreCode):
		return Verdict{"waits", fmt.Sprintf("no approval (%d guesses)", f.Guesses)}
	}
	return Verdict{"clear", "nothing to approve"}
}

// WaitingUnit is the state of a unit: it waits if any member waits, else is working if any member is, else is clear.
func WaitingUnit(verdicts []Verdict) string {
	state := "clear"
	for _, v := range verdicts {
		switch v.State {
		case "waits":
			return "waits"
		case "working":
			state = "working"
		}
	}
	return state
}

// WaitingOrder returns the ticket ids with the bottom of a stack first: by the band of the unit (0 when bands has none), then by unit,
// layer and id.
func WaitingOrder(tickets []Placed, bands map[string]int) []string {
	sorted := slices.Clone(tickets)
	slices.SortFunc(sorted, func(a, b Placed) int {
		return cmp.Or(
			cmp.Compare(bands[a.Unit], bands[b.Unit]),
			cmp.Compare(a.Unit, b.Unit),
			cmp.Compare(a.Layer, b.Layer),
			cmp.Compare(a.ID, b.ID),
		)
	})
	out := make([]string, 0, len(sorted))
	for _, p := range sorted {
		out = append(out, p.ID)
	}
	return out
}

// DepGraphBands returns each unit's band and the ids on a dependency cycle (board.DepBands).
func DepGraphBands(units []DepUnit) (map[string]int, []string) { return board.DepBands(units) }
