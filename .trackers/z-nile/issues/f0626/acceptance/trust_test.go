package trust_test

// f0626 AC1 (sequestered): internal/trust, the one definition of the trust streaks. Which category a guess and a ticket belong to,
// when a guess counts as approved unchanged (the function f0446's stats explorer shares), the one total order of the rulings, what an
// approval adds and what a change ruling resets, and the ready mark at 10 in a row. check.sh runs this file from a copy of z-nile/go
// under the home's .cache, placed in internal/trust.

import (
	"testing"

	"znile/internal/trust"
)

func TestF0626CategoriesInPrintOrder(t *testing.T) {
	want := []string{"risk proposals", "design guesses", "raft guesses", "build guesses", "easy tickets", "normal tickets", "risky tickets"}
	if len(trust.Categories) != len(want) {
		t.Fatalf("categories: %v", trust.Categories)
	}
	for i, c := range trust.Categories {
		if int(c) != i || c.String() != want[i] {
			t.Errorf("category %d: %d %q, want %q", i, c, c.String(), want[i])
		}
	}
	if trust.ReadyAt != 10 {
		t.Errorf("ReadyAt %d, want 10", trust.ReadyAt)
	}
}

func TestF0626GuessAndTicketCategories(t *testing.T) {
	for _, c := range []struct {
		g    trust.Guess
		want trust.Category
		ok   bool
	}{
		{trust.Guess{N: 1, Step: "design", Open: "risk of f0001"}, trust.RiskProposals, true},
		{trust.Guess{N: 2, Step: "build", Open: "risk of f0001"}, trust.RiskProposals, true},
		{trust.Guess{N: 3, Step: "design", Open: "where the risk of a stall is kept"}, trust.DesignGuesses, true},
		{trust.Guess{N: 4, Step: "raft", Open: "order"}, trust.RaftGuesses, true},
		{trust.Guess{N: 5, Step: "build", Open: "layout"}, trust.BuildGuesses, true},
		{trust.Guess{N: 6, Step: "review", Open: "x"}, 0, false},
	} {
		got, ok := trust.GuessCategory(c.g)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("GuessCategory(%+v) = %v %v, want %v %v", c.g, got, ok, c.want, c.ok)
		}
	}
	for _, c := range []struct {
		risk string
		want trust.Category
		ok   bool
	}{
		{"easy", trust.EasyTickets, true}, {"normal", trust.NormalTickets, true}, {"", trust.NormalTickets, true},
		{"risky", trust.RiskyTickets, true}, {"high", 0, false}, {"Easy", 0, false},
	} {
		got, ok := trust.TicketCategory(c.risk)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("TicketCategory(%q) = %v %v, want %v %v", c.risk, got, ok, c.want, c.ok)
		}
	}
}

func TestF0626ApprovedUnchanged(t *testing.T) {
	tk := trust.Ticket{
		ID:      "f0001",
		Risk:    "normal",
		Guesses: []trust.Guess{{1, "design", "risk of f0001"}, {2, "design", "a"}, {3, "build", "b"}, {4, "design", "c"}},
		Approvals: []trust.Approval{
			{At: 200, File: "approval.md", Row: 1, Covers: 1},
			{At: 100, File: "approval.md", Row: 2, Covers: 2}, // earlier in time though later in the file
			{At: 100, File: "approval.md", Row: 3, Covers: 3}, // same second: the earlier row wins
			{At: 50, File: "approval.md", Row: 4, Covers: -1}, // matches no version: approves nothing
		},
		Changes: []trust.Change{{At: 150, File: "rework.md", Row: 1, Guess: 3}},
	}
	for _, c := range []struct {
		n   int
		row int
		ok  bool
	}{
		{1, 2, true},  // first approval in time order covering G1 is row 2
		{2, 2, true},  // row 2 covers G1..G2
		{3, 0, false}, // a change names G3, though row 3 covered it
		{4, 0, false}, // no approval covers G4
		{0, 0, false}, {5, 0, false},
	} {
		a, ok := trust.ApprovedUnchanged(tk, c.n)
		if ok != c.ok || (ok && a.Row != c.row) {
			t.Errorf("ApprovedUnchanged(G%d) = row %d %v, want row %d %v", c.n, a.Row, ok, c.row, c.ok)
		}
	}
	if a, ok := trust.ApprovedUnchanged(tk, 1); !ok || a.At != 100 || a.File != "approval.md" || a.Covers != 2 {
		t.Errorf("the approval returned: %+v", a)
	}
	unread := tk
	unread.GuessesUnread = true
	if _, ok := trust.ApprovedUnchanged(unread, 1); ok {
		t.Error("a ticket whose guesses.md does not parse has no guess approved unchanged")
	}
	later := tk
	later.Changes = []trust.Change{{At: 900, File: "rework.md", Row: 1, Guess: 1}}
	if _, ok := trust.ApprovedUnchanged(later, 1); ok {
		t.Error("a change after the approval still makes the guess not unchanged")
	}
	if _, ok := trust.ApprovedUnchanged(later, 2); !ok {
		t.Error("a change naming G1 leaves G2 approved unchanged")
	}
}

// the scenario of the Design's rules: four tickets, three changes, a tie at one second.
func f0626Scenario() []trust.Ticket {
	return []trust.Ticket{
		{
			ID: "c0001", Risk: "easy",
			Guesses:   []trust.Guess{{1, "design", "risk of c0001"}, {2, "design", "a"}, {3, "build", "b"}},
			Approvals: []trust.Approval{{At: 100, File: "approval.md", Row: 1, Covers: 2}, {At: 300, File: "approval.md", Row: 2, Covers: 3}},
			Changes:   []trust.Change{{At: 200, File: "rework.md", Row: 1, Guess: 2}},
		},
		{
			ID: "c0002", Risk: "",
			Guesses:   []trust.Guess{{1, "design", "a"}, {2, "raft", "b"}},
			Approvals: []trust.Approval{{At: 100, File: "approval.md", Row: 1, Covers: 2}, {At: 500, File: "approval.md", Row: 2, Covers: 2}},
			Changes:   []trust.Change{{At: 400, File: "rework.md", Row: 1, Guess: 0}},
		},
		{
			ID: "c0003", Risk: "risky",
			Approvals: []trust.Approval{{At: 100, File: "approval.md", Row: 1, Covers: 0}, {At: 150, File: "approval.md", Row: 2, Covers: 0}},
			Changes:   []trust.Change{{At: 150, File: "rework.md", Row: 1, Guess: 5}},
		},
		{
			ID: "c0004", Risk: "high",
			Guesses:   []trust.Guess{{1, "build", "a"}},
			Approvals: []trust.Approval{{At: 600, File: "approval.md", Row: 1, Covers: 1}},
		},
	}
}

func TestF0626EventsAndStreaks(t *testing.T) {
	ev := trust.Events(f0626Scenario())
	for i := 1; i < len(ev); i++ {
		a, b := ev[i-1], ev[i]
		if a.At > b.At || (a.At == b.At && a.File > b.File) || (a.At == b.At && a.File == b.File && a.Row > b.Row) {
			t.Errorf("events out of (time, file, row) order at %d: %+v then %+v", i, a, b)
		}
	}
	// at second 150 the approval.md row comes before the rework.md entry of the same ticket
	var at150 []trust.Event
	for _, e := range ev {
		if e.At == 150 {
			at150 = append(at150, e)
		}
	}
	want150 := []trust.Event{
		{At: 150, File: "c0003/approval.md", Row: 2, Kind: trust.Approved, Category: trust.RiskyTickets},
		{At: 150, File: "c0003/rework.md", Row: 1, Kind: trust.Reset, Category: trust.RiskyTickets},
	}
	if len(at150) != len(want150) || at150[0] != want150[0] || at150[1] != want150[1] {
		t.Errorf("events at 150: %+v, want %+v", at150, want150)
	}
	// a change naming a guess resets that guess's category and the ticket's, never its other guess categories
	for _, e := range ev {
		if e.At == 200 && e.Kind == trust.Reset && e.Category != trust.DesignGuesses && e.Category != trust.EasyTickets {
			t.Errorf("the change of c0001's G2 reset %s", e.Category)
		}
	}
	got := trust.Streaks(ev)
	want := []trust.Streak{
		{Category: trust.RiskProposals, Current: 1, Longest: 1},
		{Category: trust.DesignGuesses, Current: 0, Longest: 1, LastReset: 400, HasReset: true},
		{Category: trust.RaftGuesses, Current: 0, Longest: 1, LastReset: 400, HasReset: true},
		{Category: trust.BuildGuesses, Current: 2, Longest: 2},
		{Category: trust.EasyTickets, Current: 1, Longest: 1, LastReset: 200, HasReset: true},
		{Category: trust.NormalTickets, Current: 1, Longest: 1, LastReset: 400, HasReset: true},
		{Category: trust.RiskyTickets, Current: 0, Longest: 2, LastReset: 150, HasReset: true},
	}
	if len(got) != len(want) {
		t.Fatalf("streaks: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s: %+v, want %+v", want[i].Category, got[i], want[i])
		}
	}
}

func TestF0626UnreadGuessesAndUnknownGuessResetTheWholeTicket(t *testing.T) {
	tk := trust.Ticket{
		ID: "c0009", Risk: "normal", GuessesUnread: true,
		Approvals: []trust.Approval{{At: 10, File: "approval.md", Row: 1, Covers: 0}},
		Changes:   []trust.Change{{At: 20, File: "rework.md", Row: 1, Guess: 1}},
	}
	ev := trust.Events([]trust.Ticket{tk})
	want := []trust.Event{
		{At: 10, File: "c0009/approval.md", Row: 1, Kind: trust.Approved, Category: trust.NormalTickets},
		{At: 20, File: "c0009/rework.md", Row: 1, Kind: trust.Reset, Category: trust.NormalTickets},
	}
	if len(ev) != len(want) || ev[0] != want[0] || ev[1] != want[1] {
		t.Errorf("events: %+v, want %+v", ev, want)
	}
	// a change naming a guess guesses.md does not hold resets every category of the ticket's guesses, each once
	tk = trust.Ticket{
		ID: "c0010", Risk: "easy",
		Guesses: []trust.Guess{{1, "design", "a"}, {2, "design", "b"}, {3, "raft", "c"}},
		Changes: []trust.Change{{At: 30, File: "rework.md", Row: 1, Guess: 9}},
	}
	ev = trust.Events([]trust.Ticket{tk})
	cats := map[trust.Category]int{}
	for _, e := range ev {
		if e.Kind != trust.Reset {
			t.Errorf("unexpected %+v", e)
		}
		cats[e.Category]++
	}
	if len(cats) != 3 || cats[trust.EasyTickets] != 1 || cats[trust.DesignGuesses] != 1 || cats[trust.RaftGuesses] != 1 {
		t.Errorf("resets %v, want easy tickets, design guesses and raft guesses once each", cats)
	}
}

func TestF0626ReadyAtTenInARow(t *testing.T) {
	approvals := func(n int, from int64) []trust.Approval {
		var out []trust.Approval
		for i := 0; i < n; i++ {
			out = append(out, trust.Approval{At: from + int64(i), File: "approval.md", Row: i + 1})
		}
		return out
	}
	nine := trust.Streaks(trust.Events([]trust.Ticket{{ID: "c0011", Risk: "easy", Approvals: approvals(9, 1)}}))
	if s := nine[trust.EasyTickets]; s.Current != 9 || s.Ready() {
		t.Errorf("9 in a row: %+v ready=%v", s, s.Ready())
	}
	ten := trust.Streaks(trust.Events([]trust.Ticket{{ID: "c0011", Risk: "easy", Approvals: approvals(10, 1)}}))
	if s := ten[trust.EasyTickets]; s.Current != 10 || !s.Ready() {
		t.Errorf("10 in a row: %+v ready=%v", s, s.Ready())
	}
	// 12 approvals, a reset, then 3: not ready, though the longest is 12
	tk := trust.Ticket{ID: "c0012", Risk: "risky", Approvals: append(approvals(12, 1), approvals(3, 100)...),
		Changes: []trust.Change{{At: 50, File: "rework.md", Row: 1}}}
	for i := range tk.Approvals {
		tk.Approvals[i].Row = i + 1
	}
	s := trust.Streaks(trust.Events([]trust.Ticket{tk}))[trust.RiskyTickets]
	if s.Current != 3 || s.Longest != 12 || s.Ready() || s.LastReset != 50 || !s.HasReset {
		t.Errorf("after a reset: %+v ready=%v", s, s.Ready())
	}
	if !(trust.Streak{Current: 11}).Ready() {
		t.Error("11 in a row is ready")
	}
}

func TestF0626Count(t *testing.T) {
	ts := append(f0626Scenario(),
		trust.Ticket{ID: "c0005", Risk: "normal", GuessesUnread: true, Approvals: []trust.Approval{{At: 1, File: "approval.md", Row: 1}}},
		trust.Ticket{ID: "c0006", Risk: "normal", Guesses: []trust.Guess{{1, "design", "a"}},
			Approvals: []trust.Approval{{At: 1, File: "approval.md", Row: 1, Covers: -1}, {At: 2, File: "approval.md", Row: 2, Covers: -1}}},
		trust.Ticket{ID: "c0007", Risk: "normal", Guesses: []trust.Guess{{1, "design", "a"}}}, // no ruling: not a ticket counted
	)
	got := trust.Count(ts)
	want := trust.Counts{Tickets: 6, Approvals: 10, Changes: 3, GuessChanges: 2, GuessesUnread: 1, Unmatched: 2, UnknownRisk: 1, UnknownGuess: 1}
	if got != want {
		t.Errorf("Count = %+v, want %+v", got, want)
	}
	if got := trust.Count(nil); got != (trust.Counts{}) {
		t.Errorf("Count(nil) = %+v", got)
	}
	if s := trust.Streaks(trust.Events(nil)); len(s) != 7 || s[0] != (trust.Streak{Category: trust.RiskProposals}) {
		t.Errorf("no rulings: %+v", s)
	}
}
