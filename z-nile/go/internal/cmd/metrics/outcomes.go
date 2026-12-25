package metrics

import (
	"fmt"
	"strings"

	"znile/internal/cmd/outcomefacts"
	"znile/internal/outcomes"
)

// printOutcomes prints the post-merge outcome miss share, per-risk-tier rates, and read-only boundary recommendations.
func printOutcomes(r *report) error {
	e := r.m.e
	fmt.Fprintf(e.Stdout, "\nPost-merge outcomes (%d-day window on PRs/merges touching src/, tests/, or z-nile/go/; tracker-only merges excluded; recommendations never change any risk boundary, approval rule, or reviewer instruction).\n", outcomes.WindowDays)
	recs, roots, err := outcomefacts.LoadAll(e.RepoRoot, r.m.tr)
	if err != nil {
		return err
	}
	if r.history() == nil {
		fmt.Fprintln(e.Stdout, "  no readable git history here: no post-merge outcomes")
		return nil
	}
	changes, err := outcomefacts.CollectChanges(r.m.ctx, e.RepoRoot, e.Environ, r.m.tr, "")
	if err != nil {
		return err
	}
	sc := outcomes.Score(changes, recs)
	if sc.HasOutcomes {
		fmt.Fprintf(e.Stdout, "Reviewer miss share: %d/%d (%.1f%% not flagged by review)\n", sc.Unflagged, sc.Outcomes, sc.UnflaggedShare*100)
	} else {
		fmt.Fprintln(e.Stdout, "Reviewer miss share: n/a (0 outcomes recorded)")
	}
	fmt.Fprintln(e.Stdout, "| risk tier | merged changes | outcomes | unflagged | outcome rate | recommendation |")
	fmt.Fprintln(e.Stdout, "|---|---|---|---|---|---|")
	for _, ts := range outcomes.ByTier(changes, recs) {
		fmt.Fprintf(e.Stdout, "| %s | %d | %d | %d | %.1f%% | %s |\n", ts.Risk, ts.Merged, ts.Outcomes, ts.Unflagged, ts.Rate*100, ts.Recommendation)
	}
	fmt.Fprintf(e.Stdout, "Outcomes read: %d across %d project ledgers (%d qualifying merged changes scanned).\n", len(recs), len(roots), len(changes))
	var skipped []string
	if sc.OutOfWindow > 0 {
		skipped = append(skipped, fmt.Sprintf("%d outside %d-day window", sc.OutOfWindow, outcomes.WindowDays))
	}
	if sc.Orphans > 0 {
		skipped = append(skipped, fmt.Sprintf("%d unmatched merged SHA", sc.Orphans))
	}
	if sc.DuplicateRefs > 0 {
		label := "duplicate outcome row"
		if sc.DuplicateRefs != 1 {
			label += "s"
		}
		skipped = append(skipped, fmt.Sprintf("%d %s", sc.DuplicateRefs, label))
	}
	if len(skipped) > 0 {
		fmt.Fprintf(e.Stdout, "Not counted: %s.\n", strings.Join(skipped, "; "))
	}
	return nil
}
