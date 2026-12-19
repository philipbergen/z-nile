// Package taste reads and writes the owner's taste files (f0531): it counts taste.md's lines against its cap. (E3 prototype of the cap only.)
package taste

import (
	"fmt"
	"strings"
)

// File is taste.md's name at the checkout's top.
const File = "taste.md"

// MaxLines is taste.md's cap.
const MaxLines = 60

// Lines counts text's lines: its line breaks, and one more for a last line with none.
func Lines(text string) int {
	n := strings.Count(text, "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		n++
	}
	return n
}

// CapProblem is why text may not be taste.md, "" when it may.
func CapProblem(text string) string {
	if n := Lines(text); n > MaxLines {
		return fmt.Sprintf("taste.md has %d lines; the cap is %d: merge two rules or move one out (z-nile/README.md, Owner taste)", n, MaxLines)
	}
	return ""
}
