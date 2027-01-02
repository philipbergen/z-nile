package guardutil

import (
	"fmt"
	"slices"
	"strings"
)

func parseReviewTable(path string, raw any) ([]string, bool, error) {
	tbl, ok := raw.(map[string]any)
	if !ok {
		return nil, false, fmt.Errorf("%s: [review] is a table", path)
	}
	var frontier []string
	hasFrontier := false
	for _, k := range SortedKeys(tbl) {
		switch k {
		case "frontier":
			arr, ok := tbl[k].([]any)
			if !ok {
				return nil, false, fmt.Errorf("%s: review.frontier is a list of model specs (<id> or <id>@<effort>)", path)
			}
			hasFrontier = true
			frontier = make([]string, 0, len(arr))
			for _, item := range arr {
				s, ok := item.(string)
				if !ok || s == "" {
					return nil, false, fmt.Errorf("%s: review.frontier entries must be non-empty model specs", path)
				}
				bare, eff, hasAt := strings.Cut(s, "@")
				if strings.Contains(eff, "@") {
					return nil, false, fmt.Errorf("%s: review.frontier entry %q has more than one '@'", path, s)
				}
				if !IsModelID(bare) {
					return nil, false, fmt.Errorf("%s: review.frontier entry %q has invalid model id %q", path, s, bare)
				}
				if hasAt {
					if IdentityOf(bare).Effort != "" {
						return nil, false, fmt.Errorf("%s: review.frontier entry %q names effort both in id and after '@'", path, s)
					}
					if !slices.Contains(efforts, eff) {
						return nil, false, fmt.Errorf("%s: review.frontier entry %q has unknown effort %q (%s)", path, s, eff, strings.Join(efforts, ", "))
					}
				}
				frontier = append(frontier, s)
			}
		default:
			return nil, false, fmt.Errorf("%s: review.%s is not a setting (frontier)", path, k)
		}
	}
	return frontier, hasFrontier, nil
}

// FrontierOf merges [review] frontier across layers by whole-list replacement whenever a closer layer sets frontier.
func FrontierOf(layers []ModelsLayer) []string {
	var out []string
	for _, l := range layers {
		if l.HasReviewFrontier {
			out = make([]string, len(l.ReviewFrontier))
			copy(out, l.ReviewFrontier)
		}
	}
	return out
}

// IsFrontier reports whether modelID (with optional explicit effort) matches any entry in frontier.
func IsFrontier(modelID, effort string, frontier []string) bool {
	if modelID == "" || len(frontier) == 0 {
		return false
	}
	candIdent := IdentityOf(modelID)
	candEff := effort
	if candEff == "" {
		candEff = candIdent.Effort
	}
	for _, entry := range frontier {
		bare, reqEff, hasAt := strings.Cut(entry, "@")
		entryIdent := IdentityOf(bare)
		if !strings.EqualFold(candIdent.Family, entryIdent.Family) {
			continue
		}
		if hasAt {
			if strings.EqualFold(candEff, reqEff) {
				return true
			}
			continue
		}
		return true
	}
	return false
}

// CheckFrontier reports whether reviewModels satisfies frontier (passing when frontier is empty) or returns a no-frontier-review refusal.
func CheckFrontier(reviewModels, frontier []string) (bool, string) {
	if len(frontier) == 0 {
		return true, ""
	}
	for _, m := range reviewModels {
		if IsFrontier(m, "", frontier) {
			return true, ""
		}
	}
	if len(reviewModels) == 0 {
		return false, fmt.Sprintf("no-frontier-review: no completed review model matched [review] frontier (%s)", strings.Join(frontier, ", "))
	}
	return false, fmt.Sprintf("no-frontier-review: none of [%s] matched [review] frontier (%s)", strings.Join(reviewModels, ", "), strings.Join(frontier, ", "))
}
