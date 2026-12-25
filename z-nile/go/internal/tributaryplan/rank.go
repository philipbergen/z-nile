package tributaryplan

import (
	"slices"
	"strings"
)

// Candidate describes one open unit considered during tributary ranking.
type Candidate struct {
	ID       string
	Band     int
	Unblocks int
	Eligible bool
}

// Rank filters candidates to Eligible == true, emits listed eligible IDs in planIDs order first, and appends unlisted eligible IDs sorted by (Band asc, Unblocks desc, ID asc).
func Rank(candidates []Candidate, planIDs []string) []string {
	eligible := make(map[string]Candidate, len(candidates))
	for _, c := range candidates {
		if !c.Eligible || c.ID == "" {
			continue
		}
		if _, dup := eligible[c.ID]; !dup {
			eligible[c.ID] = c
		}
	}
	out := make([]string, 0, len(eligible))
	emitted := make(map[string]bool, len(eligible))
	for _, id := range planIDs {
		if _, ok := eligible[id]; ok && !emitted[id] {
			out = append(out, id)
			emitted[id] = true
		}
	}
	rest := make([]Candidate, 0, len(eligible)-len(emitted))
	for id, c := range eligible {
		if !emitted[id] {
			rest = append(rest, c)
		}
	}
	slices.SortFunc(rest, func(a, b Candidate) int {
		if a.Band != b.Band {
			return a.Band - b.Band
		}
		if a.Unblocks != b.Unblocks {
			return b.Unblocks - a.Unblocks
		}
		return strings.Compare(a.ID, b.ID)
	})
	for _, c := range rest {
		out = append(out, c.ID)
	}
	return out
}
