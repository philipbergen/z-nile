// Package briefs reads an issue document's two short notes: its "## Steelman" section and its "## Avoid / Tried & rejected" list.
package briefs

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// SteelmanHeading is the exact heading line of a document's Steelman section.
const SteelmanHeading = "## Steelman"

// AvoidHeading is the exact heading line of a document's Avoid list section.
const AvoidHeading = "## Avoid / Tried & rejected"

// AgentFiledHeading is c0260's marker section heading for agent-filed issues.
const AgentFiledHeading = "## Filed by (agent)"

var (
	avoidEntryRe = regexp.MustCompile(`^- (\d{4}-\d{2}-\d{2}), ([^:]+): (\S.*)$`)
	backtickSpan = regexp.MustCompile("`[^`]+`")
	doubleQSpan  = regexp.MustCompile(`"[^"]+"`)
)

// Steelman is what a document's "## Steelman" sections say.
type Steelman struct {
	Sections int      // how many "## Steelman" sections the document has
	Premise  string   // the Premise's text, "" when there is none
	Simpler  string   // the Simpler's text, "" when there is none
	Problems []string // what makes the section ambiguous, each a sentence
}

// AvoidEntry is one dated rejection from an Avoid section.
type AvoidEntry struct {
	Line int    // 1-based line number in the document
	Date string // YYYY-MM-DD calendar date
	Ref  string // where the owner said it
	Text string // the rejected approach and optional continuation text
}

// Avoid is what a document's Avoid sections say.
type Avoid struct {
	Sections int          // how many "## Avoid / Tried & rejected" sections the document has
	Entries  []AvoidEntry // parsed dated entries in order
	Problems []string     // format or ambiguity problems, each a sentence
}

type cleanLine struct {
	num  int
	text string
}

// visibleLines strips fenced code blocks and HTML comments (R1), keeping 1-based line numbers.
func visibleLines(doc string) []cleanLine {
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	raw := strings.Split(doc, "\n")
	out := make([]cleanLine, 0, len(raw))
	fenced := false
	inComment := false
	for i, line := range raw {
		if !inComment && strings.HasPrefix(line, "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		cleaned, nextComment := stripComments(line, inComment)
		inComment = nextComment
		out = append(out, cleanLine{num: i + 1, text: cleaned})
	}
	return out
}

func stripComments(line string, inComment bool) (string, bool) {
	var b strings.Builder
	s := line
	for len(s) > 0 {
		if inComment {
			end := strings.Index(s, "-->")
			if end < 0 {
				return b.String(), true
			}
			s = s[end+3:]
			inComment = false
			continue
		}
		start := strings.Index(s, "<!--")
		if start < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:start])
		s = s[start+4:]
		inComment = true
	}
	return b.String(), inComment
}

// sections returns the lines inside every section matching heading (R2).
func sections(doc, heading string) [][]cleanLine {
	lines := visibleLines(doc)
	var out [][]cleanLine
	inSection := false
	var cur []cleanLine
	for _, cl := range lines {
		trimmedRight := strings.TrimRight(cl.text, " \t")
		if trimmedRight == heading {
			if inSection {
				out = append(out, cur)
			}
			inSection = true
			cur = nil
			continue
		}
		if inSection && (strings.HasPrefix(cl.text, "# ") || strings.HasPrefix(cl.text, "## ")) {
			out = append(out, cur)
			inSection = false
			cur = nil
			continue
		}
		if inSection {
			cur = append(cur, cl)
		}
	}
	if inSection {
		out = append(out, cur)
	}
	return out
}

// ReadSteelman reads every "## Steelman" section of doc and returns its labels and problems.
func ReadSteelman(doc string) Steelman {
	secs := sections(doc, SteelmanHeading)
	res := Steelman{Sections: len(secs)}
	if len(secs) > 1 {
		res.Problems = append(res.Problems, fmt.Sprintf(`the document has %d "%s" sections; keep one`, len(secs), SteelmanHeading))
	}
	sawPremise, sawSimpler := false, false
	var active string
	var parts []string
	flush := func() {
		if active == "" {
			return
		}
		joined := strings.TrimSpace(strings.Join(parts, " "))
		switch active {
		case "Premise:":
			if !sawPremise {
				sawPremise = true
				res.Premise = joined
			} else {
				res.Problems = append(res.Problems, `"Premise:" is given twice`)
			}
		case "Simpler:":
			if !sawSimpler {
				sawSimpler = true
				res.Simpler = joined
			} else {
				res.Problems = append(res.Problems, `"Simpler:" is given twice`)
			}
		}
		active = ""
		parts = nil
	}
	for _, sec := range secs {
		for _, cl := range sec {
			trimmed := strings.TrimSpace(cl.text)
			if trimmed == "" {
				flush()
				continue
			}
			if strings.HasPrefix(cl.text, "Premise:") {
				flush()
				active = "Premise:"
				if rest := strings.TrimSpace(strings.TrimPrefix(cl.text, "Premise:")); rest != "" {
					parts = append(parts, rest)
				}
				continue
			}
			if strings.HasPrefix(cl.text, "Simpler:") {
				flush()
				active = "Simpler:"
				if rest := strings.TrimSpace(strings.TrimPrefix(cl.text, "Simpler:")); rest != "" {
					parts = append(parts, rest)
				}
				continue
			}
			if active != "" {
				parts = append(parts, trimmed)
			}
		}
		flush()
	}
	return res
}

// PremiseHolds reports whether text starts with "none found" (any case) or holds a non-empty backticked or double-quoted span.
func PremiseHolds(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	if strings.HasPrefix(strings.ToLower(t), "none found") {
		return true
	}
	return backtickSpan.MatchString(t) || doubleQSpan.MatchString(t)
}

// ReadAvoid reads every "## Avoid / Tried & rejected" section of doc and returns its entries and problems.
func ReadAvoid(doc string) Avoid {
	secs := sections(doc, AvoidHeading)
	res := Avoid{Sections: len(secs)}
	if len(secs) > 1 {
		res.Problems = append(res.Problems, fmt.Sprintf(`the document has %d "%s" sections; keep one`, len(secs), AvoidHeading))
	}
	for _, sec := range secs {
		before := len(res.Entries)
		hasEntry := false
		for _, cl := range sec {
			if strings.TrimSpace(cl.text) == "" {
				continue
			}
			if m := avoidEntryRe.FindStringSubmatch(cl.text); m != nil {
				if _, err := time.Parse("2006-01-02", m[1]); err == nil {
					res.Entries = append(res.Entries, AvoidEntry{
						Line: cl.num,
						Date: m[1],
						Ref:  strings.TrimSpace(m[2]),
						Text: strings.TrimSpace(m[3]),
					})
					hasEntry = true
					continue
				}
			}
			if hasEntry && strings.HasPrefix(cl.text, "  ") {
				idx := len(res.Entries) - 1
				res.Entries[idx].Text += " " + strings.TrimSpace(cl.text)
				continue
			}
			res.Problems = append(res.Problems, fmt.Sprintf(`line %d: %q is not a dated entry (- YYYY-MM-DD, <where the owner said it>: <the approach>)`, cl.num, cl.text))
		}
		if len(res.Entries) == before {
			res.Problems = append(res.Problems, fmt.Sprintf(`the "%s" section has no entry`, AvoidHeading))
		}
	}
	return res
}

// AgentFiled reports whether doc has c0260's "## Filed by (agent)" section outside fences and comments.
func AgentFiled(doc string) bool {
	return len(sections(doc, AgentFiledHeading)) > 0
}
