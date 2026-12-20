package metrics

import (
	"fmt"
	"strings"
	"time"

	"znile/internal/cmd/trustfacts"
	"znile/internal/trust"
)

// printTrustStreaks prints, for each trust category, the current and longest streak of owner approvals with no change ruling, the
// date of the last reset and whether the category reached trust.ReadyAt; it reads only committed approval.md, guesses.md and
// rework.md files and changes no trust setting.
func printTrustStreaks(r *report) error {
	e := r.m.e
	ts, err := trustfacts.Collect(e.RepoRoot, r.issues)
	if err != nil {
		return err
	}
	fmt.Fprintf(e.Stdout, "\nTrust streaks (owner rulings in time order: a streak counts approvals with no change ruling since the category's last reset; %d in a row marks it ready for lighter-touch review; no trust setting is changed).\n", trust.ReadyAt)
	fmt.Fprintln(e.Stdout, "| category | current streak | longest streak | last reset | lighter-touch review |")
	fmt.Fprintln(e.Stdout, "|---|---|---|---|---|")
	for _, s := range trust.Streaks(trust.Events(ts)) {
		last := "never"
		if s.HasReset {
			last = time.Unix(s.LastReset, 0).UTC().Format("2006-01-02")
		}
		ready := "-"
		if s.Ready() {
			ready = "ready"
		}
		fmt.Fprintf(e.Stdout, "| %s | %d | %d | %s | %s |\n", s.Category, s.Current, s.Longest, last, ready)
	}
	c := trust.Count(ts)
	fmt.Fprintf(e.Stdout, "Rulings read: %d approvals and %d reworks (%d naming a guess) on %d tickets.\n", c.Approvals, c.Changes, c.GuessChanges, c.Tickets)
	var parts []string
	for _, p := range []struct {
		n    int
		what string
	}{
		{c.GuessesUnread, "tickets whose guesses.md does not parse (their guesses)"},
		{c.Unmatched, "approvals whose guesses hash matches no version of guesses.md (the guesses they approved)"},
		{c.UnknownRisk, "tickets whose risk is not easy, normal or risky (their whole-ticket streak)"},
	} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.what))
		}
	}
	if len(parts) > 0 {
		fmt.Fprintf(e.Stdout, "Not counted: %s.\n", strings.Join(parts, "; "))
	}
	if c.UnknownGuess > 0 {
		fmt.Fprintf(e.Stdout, "Read as reworks of the whole ticket: %d changes naming a guess its guesses.md does not hold.\n", c.UnknownGuess)
	}
	return nil
}
