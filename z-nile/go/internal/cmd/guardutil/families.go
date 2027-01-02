package guardutil

import (
	"fmt"
	"slices"
	"strings"
)

func parseFamiliesTable(path string, raw any) (map[string][]string, error) {
	tbl, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: [families] is a table", path)
	}
	out := make(map[string][]string, len(tbl))
	seen := make(map[string]string)
	for _, fam := range SortedKeys(tbl) {
		arr, ok := tbl[fam].([]any)
		if !ok {
			return nil, fmt.Errorf("%s: families.%s is a list of model id prefixes", path, fam)
		}
		if len(arr) == 0 {
			return nil, fmt.Errorf("%s: families.%s is empty: name at least one prefix", path, fam)
		}
		prefixes := make([]string, 0, len(arr))
		for _, item := range arr {
			p, ok := item.(string)
			if !ok || p == "" {
				return nil, fmt.Errorf("%s: families.%s must contain non-empty prefix strings", path, fam)
			}
			low := strings.ToLower(p)
			if prev, dup := seen[low]; dup {
				return nil, fmt.Errorf("%s: families.%s duplicates prefix %q already listed under families.%s", path, fam, p, prev)
			}
			seen[low] = fam
			prefixes = append(prefixes, p)
		}
		out[fam] = prefixes
	}
	return out, nil
}

// FamiliesOf merges [families] prefix tables across layers; a closer layer replaces its keys and evicts any lowercased prefix it introduces from other inherited families.
func FamiliesOf(layers []ModelsLayer) map[string][]string {
	merged := make(map[string][]string)
	for _, l := range layers {
		if len(l.Families) == 0 {
			continue
		}
		for _, fam := range SortedKeys(l.Families) {
			prefixes := l.Families[fam]
			introduced := make(map[string]bool, len(prefixes))
			for _, p := range prefixes {
				introduced[strings.ToLower(p)] = true
			}
			for other, existing := range merged {
				if other == fam {
					continue
				}
				kept := make([]string, 0, len(existing))
				for _, ep := range existing {
					if !introduced[strings.ToLower(ep)] {
						kept = append(kept, ep)
					}
				}
				if len(kept) == 0 {
					delete(merged, other)
				} else {
					merged[other] = kept
				}
			}
			cp := make([]string, len(prefixes))
			copy(cp, prefixes)
			merged[fam] = cp
		}
	}
	return merged
}

// FamilyOf returns the family in families with the longest case-insensitive prefix match for id (after stripping at most one trailing bracket context marker), or "".
func FamilyOf(id string, families map[string][]string) string {
	if id == "" || len(families) == 0 {
		return ""
	}
	norm := strings.ToLower(id)
	if loc := trailingBracketRe.FindStringIndex(norm); loc != nil && loc[0] > 0 {
		norm = norm[:loc[0]]
	}
	bestFam := ""
	bestLen := 0
	names := make([]string, 0, len(families))
	for fam := range families {
		names = append(names, fam)
	}
	slices.Sort(names)
	for _, fam := range names {
		for _, prefix := range families[fam] {
			low := strings.ToLower(prefix)
			if low != "" && strings.HasPrefix(norm, low) && len(low) > bestLen {
				bestLen = len(low)
				bestFam = fam
			}
		}
	}
	return bestFam
}

// SameFamily reports whether a and b belong to the same non-empty family in families, falling back to SameModel when families is empty.
func SameFamily(a, b string, families map[string][]string) bool {
	if len(families) == 0 {
		return SameModel(a, b)
	}
	fa := FamilyOf(a, families)
	if fa == "" {
		return false
	}
	return fa == FamilyOf(b, families)
}
