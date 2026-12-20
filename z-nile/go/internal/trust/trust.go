// Package trust is the one definition of the owner's trust streaks: which category a guess or a ticket belongs to, when a guess
// counts as approved unchanged (shared with f0446's stats explorer), and how approvals and change rulings, put in one total order,
// make each category's current and longest streak. It reads nothing: the reading edge is internal/cmd/trustfacts.
package trust

import (
	"slices"
	"strings"
)

// Category is a group of owner rulings that keeps its own streak.
type Category int

// The categories, in print order.
const (
	RiskProposals Category = iota
	DesignGuesses
	RaftGuesses
	BuildGuesses
	EasyTickets
	NormalTickets
	RiskyTickets
)

// Categories lists every category in print order.
var Categories = [...]Category{RiskProposals, DesignGuesses, RaftGuesses, BuildGuesses, EasyTickets, NormalTickets, RiskyTickets}

// String names the category as the report prints it.
func (c Category) String() string {
	switch c {
	case RiskProposals:
		return "risk proposals"
	case DesignGuesses:
		return "design guesses"
	case RaftGuesses:
		return "raft guesses"
	case BuildGuesses:
		return "build guesses"
	case EasyTickets:
		return "easy tickets"
	case NormalTickets:
		return "normal tickets"
	case RiskyTickets:
		return "risky tickets"
	}
	return "unknown"
}

// ReadyAt is the current streak at which a category is marked ready for lighter-touch review.
const ReadyAt = 10

// RiskPrefix opens the Open text of a guess that proposes a ticket's risk (`./zn guess <id> --open "risk of <id>"`).
const RiskPrefix = "risk of "

// Guess is one guess of a ticket's guesses.md: its number (G<N>), step and what was open.
type Guess struct {
	N    int
	Step string
	Open string
}

// GuessCategory is the category of a guess: risk proposals when its Open text starts with RiskPrefix, else its step's.
func GuessCategory(g Guess) (Category, bool) {
	if strings.HasPrefix(g.Open, RiskPrefix) {
		return RiskProposals, true
	}
	switch g.Step {
	case "design":
		return DesignGuesses, true
	case "raft":
		return RaftGuesses, true
	case "build":
		return BuildGuesses, true
	}
	return 0, false
}

// TicketCategory is the whole-ticket category of a ticket's risk; an empty risk is normal, the default.
func TicketCategory(risk string) (Category, bool) {
	switch risk {
	case "easy":
		return EasyTickets, true
	case "", "normal":
		return NormalTickets, true
	case "risky":
		return RiskyTickets, true
	}
	return 0, false
}

// Approval is one approval.md row: when, its file and row, and how many guesses it approved (G1..Covers; -1 when its guesses
// hash matches no version of the ticket's guesses.md).
type Approval struct {
	At     int64
	File   string
	Row    int
	Covers int
}

// Change is one rework.md entry: when, its file and entry number, and the guess it names (0 for a rework of the whole ticket).
type Change struct {
	At    int64
	File  string
	Row   int
	Guess int
}

// Ticket is what one issue's committed rulings say: its id and risk, its guesses (none when GuessesUnread), its approvals and its
// changes.
type Ticket struct {
	ID            string
	Risk          string
	Guesses       []Guess
	GuessesUnread bool
	Approvals     []Approval
	Changes       []Change
}

func byOrder(at1 int64, f1 string, r1 int, at2 int64, f2 string, r2 int) int {
	switch {
	case at1 != at2:
		return cmpInt64(at1, at2)
	case f1 != f2:
		return strings.Compare(f1, f2)
	}
	return r1 - r2
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// ApprovedUnchanged says whether guess G<n> of t was approved unchanged, and by which approval: it is the first approval in time,
// file and row order whose Covers is at least n, and no change of t names G<n>. A guess of a ticket whose guesses.md does not
// parse, or that t does not hold, never is. f0446's stats explorer counts unchanged guesses with this function.
func ApprovedUnchanged(t Ticket, n int) (Approval, bool) {
	if t.GuessesUnread || n < 1 || n > len(t.Guesses) {
		return Approval{}, false
	}
	for _, c := range t.Changes {
		if c.Guess == n {
			return Approval{}, false
		}
	}
	var first *Approval
	for i := range t.Approvals {
		a := &t.Approvals[i]
		if a.Covers < n {
			continue
		}
		if first == nil || byOrder(a.At, a.File, a.Row, first.At, first.File, first.Row) < 0 {
			first = a
		}
	}
	if first == nil {
		return Approval{}, false
	}
	return *first, true
}

// Kind is what an event does to its category's streak.
type Kind int

// The event kinds.
const (
	Approved Kind = iota
	Reset
)

// Event is one step of one category's streak, at a ruling's time, file (<id>/<name>) and row.
type Event struct {
	At       int64
	File     string
	Row      int
	Kind     Kind
	Category Category
}

// Events turns the tickets' rulings into one stream in time, file (<id>/<name>) and row order. Each approval is one Approved event
// in its ticket's whole-ticket category, and each guess approved unchanged one in the guess's category, at the approval that
// approved it. A change naming a guess the ticket holds resets that guess's category and the ticket's whole-ticket category; any
// other change (one naming no guess, a guess guesses.md does not hold, or on a ticket whose guesses.md does not parse) resets
// the whole-ticket category and the category of each of the ticket's guesses, each once. A ticket whose risk is not easy, normal
// or risky has no whole-ticket events.
func Events(ts []Ticket) []Event {
	var out []Event
	for _, t := range ts {
		tc, tok := TicketCategory(t.Risk)
		file := func(name string) string { return t.ID + "/" + name }
		for _, a := range t.Approvals {
			if tok {
				out = append(out, Event{At: a.At, File: file(a.File), Row: a.Row, Kind: Approved, Category: tc})
			}
		}
		for _, g := range t.Guesses {
			gc, gok := GuessCategory(g)
			if !gok {
				continue
			}
			if a, ok := ApprovedUnchanged(t, g.N); ok {
				out = append(out, Event{At: a.At, File: file(a.File), Row: a.Row, Kind: Approved, Category: gc})
			}
		}
		for _, c := range t.Changes {
			reset := map[Category]bool{}
			if tok {
				reset[tc] = true
			}
			if !t.GuessesUnread && c.Guess >= 1 && c.Guess <= len(t.Guesses) {
				if gc, ok := GuessCategory(t.Guesses[c.Guess-1]); ok {
					reset[gc] = true
				}
			} else {
				for _, g := range t.Guesses {
					if gc, ok := GuessCategory(g); ok {
						reset[gc] = true
					}
				}
			}
			for _, cat := range Categories {
				if reset[cat] {
					out = append(out, Event{At: c.At, File: file(c.File), Row: c.Row, Kind: Reset, Category: cat})
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Event) int {
		if d := byOrder(a.At, a.File, a.Row, b.At, b.File, b.Row); d != 0 {
			return d
		}
		return int(a.Category) - int(b.Category)
	})
	return out
}

// Streak is one category's record: its current and longest run of Approved events with no Reset between them, and the time of
// its last reset (HasReset false when it never had one).
type Streak struct {
	Category  Category
	Current   int
	Longest   int
	LastReset int64
	HasReset  bool
}

// Ready says whether the category's current streak reaches ReadyAt.
func (s Streak) Ready() bool { return s.Current >= ReadyAt }

// Streaks walks events in their order and returns one Streak per category, in Categories' order: an Approved event adds one to the
// current streak (and raises the longest to it), a Reset sets the current streak to 0 and the last reset to its time.
func Streaks(events []Event) []Streak {
	out := make([]Streak, len(Categories))
	for i, c := range Categories {
		out[i].Category = c
	}
	for _, e := range events {
		if int(e.Category) < 0 || int(e.Category) >= len(out) {
			continue
		}
		s := &out[e.Category]
		switch e.Kind {
		case Approved:
			s.Current++
			if s.Current > s.Longest {
				s.Longest = s.Current
			}
		case Reset:
			s.Current, s.LastReset, s.HasReset = 0, e.At, true
		}
	}
	return out
}

// Counts are what the report says it read and what it could not count.
type Counts struct {
	Tickets       int // tickets with at least one ruling
	Approvals     int // approval rows
	Changes       int // rework entries
	GuessChanges  int // rework entries that name a guess
	GuessesUnread int // tickets whose guesses.md does not parse: their guesses are not counted
	Unmatched     int // approvals whose guesses hash matches no version of guesses.md: the guesses they approved are not counted
	UnknownRisk   int // tickets whose risk is not easy, normal or risky: their whole-ticket events are not counted
	UnknownGuess  int // changes naming a guess guesses.md does not hold (or on a ticket whose guesses.md does not parse): read as reworks of the whole ticket
}

// Count adds up ts for the report's closing lines.
func Count(ts []Ticket) Counts {
	var c Counts
	for _, t := range ts {
		if len(t.Approvals) == 0 && len(t.Changes) == 0 {
			continue
		}
		c.Tickets++
		c.Approvals += len(t.Approvals)
		c.Changes += len(t.Changes)
		if t.GuessesUnread {
			c.GuessesUnread++
		}
		if _, ok := TicketCategory(t.Risk); !ok {
			c.UnknownRisk++
		}
		for _, a := range t.Approvals {
			if a.Covers < 0 {
				c.Unmatched++
			}
		}
		for _, ch := range t.Changes {
			if ch.Guess == 0 {
				continue
			}
			c.GuessChanges++
			if t.GuessesUnread || ch.Guess > len(t.Guesses) {
				c.UnknownGuess++
			}
		}
	}
	return c
}
