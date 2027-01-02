package guardutil

import (
	"fmt"
)

// ReviewPick is one ranked candidate in a 3-tier cross-family review pool.
type ReviewPick struct {
	Spec   Spec
	Tier   int    // 1 = differs from author & prior, 2 = differs from author only (or unknown family), 3 = author family fallback
	Exact  bool   // true when Spec.Model matches an author's bare model
	Family string // resolved family from [families] (or "" when unknown)
}

func reviewFamilyFor(id string, families map[string][]string) string {
	if len(families) > 0 {
		return FamilyOf(id, families)
	}
	return IdentityOf(id).Family
}

// OrderReviewPool stably partitions candidates into Tier 1 (differs from author and prior), Tier 2 (differs from author only or unknown family), and Tier 3 (author family, non-exact before exact) without dropping any candidate.
func OrderReviewPool(candidates []Spec, families map[string][]string, authors, priors []string) []ReviewPick {
	priorFams := make(map[string]bool, len(priors))
	for _, p := range priors {
		if f := reviewFamilyFor(p, families); f != "" {
			priorFams[f] = true
		}
	}

	matchesPrior := func(candID, fam string) bool {
		if fam != "" && priorFams[fam] {
			return true
		}
		for _, p := range priors {
			if p != "" && SameModel(candID, p) {
				return true
			}
		}
		return false
	}

	var tier1, tier2, tier3NonExact, tier3Exact []ReviewPick
	for _, c := range candidates {
		candID := SpecID(c)
		fam := reviewFamilyFor(candID, families)
		sp := c
		if len(authors) == 0 {
			sp.SameAsAuthor = false
			sp.Writer = ""
			pick := ReviewPick{Spec: sp, Family: fam}
			if matchesPrior(candID, fam) {
				pick.Tier = 2
				tier2 = append(tier2, pick)
			} else {
				pick.Tier = 1
				tier1 = append(tier1, pick)
			}
			continue
		}

		matchedAuthor := ""
		exact := false
		for _, a := range authors {
			if a == "" {
				continue
			}
			sameFam := SameFamily(candID, a, families)
			sameMod := SameModel(candID, a)
			if sameFam || sameMod {
				if matchedAuthor == "" {
					matchedAuthor = a
				}
				if sameMod {
					exact = true
				}
			}
		}
		if matchedAuthor != "" {
			sp.SameAsAuthor = true
			sp.Writer = matchedAuthor
			pick := ReviewPick{Spec: sp, Tier: 3, Exact: exact, Family: fam}
			if exact {
				tier3Exact = append(tier3Exact, pick)
			} else {
				tier3NonExact = append(tier3NonExact, pick)
			}
			continue
		}

		sp.SameAsAuthor = false
		sp.Writer = ""
		pick := ReviewPick{Spec: sp, Family: fam}
		if (len(families) > 0 && fam == "") || matchesPrior(candID, fam) {
			pick.Tier = 2
			tier2 = append(tier2, pick)
		} else {
			pick.Tier = 1
			tier1 = append(tier1, pick)
		}
	}

	out := make([]ReviewPick, 0, len(candidates))
	out = append(out, tier1...)
	out = append(out, tier2...)
	out = append(out, tier3NonExact...)
	out = append(out, tier3Exact...)
	return out
}

// PickReviewerWithPriors selects the highest-priority review candidate across pool, rotating away from authors and prior reviewers.
func PickReviewerWithPriors(layers []ModelsLayer, pool []string, activity, level string, authors, priors []string, usable func(cli string) bool) (*ReviewPick, []string, error) {
	var (
		reasons    []string
		candidates []Spec
	)
	for _, cliName := range pool {
		if usable != nil && !usable(cliName) {
			reasons = append(reasons, fmt.Sprintf("%s: not usable", cliName))
			continue
		}
		sp, why, err := ResolveReview(layers, cliName, activity, level, authors, "")
		if err != nil {
			return nil, nil, err
		}
		if sp == nil {
			if why == "" {
				why = "cannot deliver " + activity
			}
			reasons = append(reasons, fmt.Sprintf("%s: %s", cliName, why))
			continue
		}
		candidates = append(candidates, *sp)
	}
	if len(candidates) == 0 {
		if len(reasons) == 0 {
			reasons = append(reasons, "no CLI in pool")
		}
		return nil, reasons, nil
	}
	ordered := OrderReviewPool(candidates, FamiliesOf(layers), authors, priors)
	best := ordered[0]
	return &best, reasons, nil
}
