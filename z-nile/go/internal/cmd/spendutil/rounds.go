package spendutil

import (
	"regexp"
	"strings"
)

var (
	roundDesignRe = regexp.MustCompile(`^design-review-\d+\.md$`)
	roundCodeRe   = regexp.MustCompile(`^review-\d+\.md$`)
)

// CountReviewRounds counts unique design-review-NNN.md and review-NNN.md paths matching boardview.rounds.
func CountReviewRounds(paths []string) (design, code int) {
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		name := p
		if sl := strings.LastIndexByte(p, '/'); sl >= 0 {
			name = p[sl+1:]
		}
		if roundDesignRe.MatchString(name) {
			design++
		} else if roundCodeRe.MatchString(name) {
			code++
		}
	}
	return design, code
}
