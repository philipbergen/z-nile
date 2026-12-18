package livefacts

import "znile/internal/trackerfmt"

// CodeMap delegates to trackerfmt.CodeMap (single reader per format).
func CodeMap(lines []string) (inFence, inIndented []bool) {
	return trackerfmt.CodeMap(lines)
}
