package livefacts

import (
	"regexp"
	"strings"
)

// spaces is what Lua's %s matches: the documents were written against that rule, and a no-break space is text.
const spaces = " \t\n\v\f\r"

func trim(s string) string {
	return strings.Trim(s, spaces)
}

func blank(s string) bool {
	return trim(s) == ""
}

// splitLines splits text at newlines; one newline at the end ends the last line and starts none.
func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

var (
	hrLeadRe     = regexp.MustCompile(`^ ? ? ?([-*_])`)
	quoteRe      = regexp.MustCompile(`^ ? ? ?>(.*)$`)
	fenceOpenRe  = regexp.MustCompile("^ ? ? ?(```+|~~~+)(.*)$")
	listItemRe   = regexp.MustCompile(`^( *)([-*+]|[0-9]+[.)])( +)(.*)$`)
	listBareRe   = regexp.MustCompile(`^( *)([-*+]|[0-9]+[.)])$`)
	longNumberRe = regexp.MustCompile(`^[0-9]{10}`)
	tabsRe       = regexp.MustCompile("^\t+")
)

func leadingSpaces(s string) int {
	return len(s) - len(strings.TrimLeft(s, " "))
}

// isHrLine reports whether s is a horizontal rule: three or more of one of - * _ and spaces only.
func isHrLine(s string) bool {
	m := hrLeadRe.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	return strings.Trim(s, " "+m[1]) == "" && strings.Count(s, m[1]) >= 3
}

// fenceOpenOf returns the character and length of the fence that content opens, or a zero length.
func fenceOpenOf(content string) (ch byte, length int) {
	m := fenceOpenRe.FindStringSubmatch(content)
	if m == nil || (m[1][0] == '`' && strings.Contains(m[2], "`")) {
		return 0, 0
	}
	return m[1][0], len(m[1])
}

// itemOffset returns the content column of the list item that content starts (from base) and what follows its marker.
func itemOffset(content string, base int) (off int, after string, ok bool) {
	m := listItemRe.FindStringSubmatch(content)
	if m == nil {
		bare := listBareRe.FindStringSubmatch(content)
		if bare == nil {
			return base, content, false
		}
		m = []string{content, bare[1], bare[2], " ", ""}
	}
	if len(m[1]) > 3 || longNumberRe.MatchString(m[2]) {
		return base, content, false
	}
	gap := len(m[3])
	if gap >= 5 || m[4] == "" {
		gap = 1
	}
	return base + len(m[1]) + len(m[2]) + gap, m[4], true
}

type openFence struct {
	ch     byte
	length int
	quotes int
	off    int
}

// CodeMap says, per line, whether it is inside a fence (the fence's own lines included) and whether it is indented code. It is the one
// description of "inside code", the same the page's renderer reads (the table of cases is tests/fixtures/inside-code-cases.json):
//   - a fence opens at three or more backticks or tildes after at most three spaces, counted from the container the line is in (a
//     backtick opener's info string holds no backtick); it closes at the same character, at least as long, with only spaces after it;
//   - a list item is the lines indented to the item's content column after a marker line; a fence in an item goes on whatever the
//     indent of its lines, and ends with the item; the opener may be on the marker line itself;
//   - a quote is the lines that start with `>` (not `>=`); a fence in a quote ends with the quote;
//   - indented code is four or more columns, counted from the container, at the start of a block, never inside a paragraph.
func CodeMap(lines []string) (inFence, inIndented []bool) {
	inFence = make([]bool, len(lines))
	inIndented = make([]bool, len(lines))
	var offs []int
	var fence *openFence
	prevBlank, prevIndented := true, false
	for i, raw := range lines {
		rest := tabsRe.ReplaceAllStringFunc(raw, func(tabs string) string { return strings.Repeat("    ", len(tabs)) })
		quotes := 0
		for range 16 { // quote levels: the page reads eight
			m := quoteRe.FindStringSubmatch(rest)
			if m == nil || strings.HasPrefix(m[1], "=") {
				break
			}
			quotes++
			rest = strings.TrimPrefix(m[1], " ")
		}
		if fence != nil && quotes < fence.quotes {
			fence = nil // the quote ended and took its fence with it
		}
		if fence != nil {
			inFence[i] = true
			content := rest[min(fence.off, leadingSpaces(rest)):]
			lead := leadingSpaces(content)
			if lead <= 3 {
				tail := strings.TrimLeft(content[lead:], string(fence.ch))
				run := len(content) - lead - len(tail)
				if run >= fence.length && strings.Trim(tail, " ") == "" {
					fence = nil
				}
			}
			prevBlank, prevIndented = false, false
			continue
		}
		if blank(rest) {
			prevBlank, prevIndented = true, false
			continue
		}
		width := leadingSpaces(rest)
		for len(offs) > 0 && width < offs[len(offs)-1] {
			offs = offs[:len(offs)-1]
		}
		base := 0
		if len(offs) > 0 {
			base = offs[len(offs)-1]
		}
		content := rest[min(base, width):]
		if leadingSpaces(content) <= 3 {
			off, after := base, content
			if !isHrLine(content) {
				var item bool
				if off, after, item = itemOffset(content, base); item {
					offs = append(offs, off)
				}
			}
			if ch, length := fenceOpenOf(after); length > 0 {
				fence = &openFence{ch: ch, length: length, quotes: quotes, off: off}
				inFence[i] = true
			}
		} else if prevBlank || prevIndented {
			inIndented[i] = true
		}
		prevBlank, prevIndented = false, inIndented[i]
	}
	return inFence, inIndented
}
