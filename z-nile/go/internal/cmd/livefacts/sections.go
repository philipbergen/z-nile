package livefacts

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"znile/internal/cmd/query"
)

const (
	// TextCap is the clip, in bytes, of the facts' short texts.
	TextCap = 1500
	// HardCap is the most characters of one section the approval facts carry, far above the largest real section; a cut says so in place.
	HardCap = 400000
	// noticeRoom is what a cut section keeps free for its notice.
	noticeRoom = 200
)

// DesignPart is one part of a document's Design section: the text under one `###` heading.
type DesignPart struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
}

// FencedHeading is a section the contract reads short, because it ends at a heading inside a code block: Lines are outside the contract.
type FencedHeading struct {
	Heading string `json:"heading"`
	Lines   int    `json:"lines"`
}

// ExtractedSections is a document's five contract sections, whole, without the template comments (Comments counts those dropped).
type ExtractedSections struct {
	Problem    string
	Solution   string
	Design     []DesignPart
	Acceptance string
	TestPlan   string
	Comments   int
	Fenced     []FencedHeading
}

var (
	commentRe   = regexp.MustCompile(`(?s)<!--.*?-->`)
	spacesRe    = regexp.MustCompile(`[ \t\n\v\f\r]+`)
	ticksRe     = regexp.MustCompile("`+")
	partHeadRe  = regexp.MustCompile(`^###[ \t\n\v\f\r]+(.*?)[ \t\n\v\f\r]*$`)
	sectionMark = "## "
)

// ClipAt cuts text at capBytes bytes, never inside a UTF-8 character, and ends a cut text with "...".
func ClipAt(text string, capBytes int) string {
	if len(text) <= capBytes {
		return text
	}
	cut := capBytes
	for cut > 0 && text[cut] >= 0x80 && text[cut] < 0xC0 {
		cut--
	}
	return text[:cut] + "..."
}

// CapAt cuts text over capRunes characters on a character boundary and says so in place; the notice is inside the cap.
func CapAt(text string, capRunes int) string {
	keep := capRunes - noticeRoom
	notice := func(shown string, total int) string {
		return fmt.Sprintf("%s\n\n[first %d of %d characters shown; the full text is in the ticket file]", shown, keep, total)
	}
	if !utf8.ValidString(text) { // counted and cut in bytes
		if len(text) <= capRunes {
			return text
		}
		return notice(text[:keep], len(text))
	}
	total := utf8.RuneCountInString(text)
	if total <= capRunes {
		return text
	}
	return notice(string([]rune(text)[:keep]), total)
}

func hardClip(text string) string {
	return CapAt(text, HardCap)
}

// ThemeOf returns the theme a ticket is shown under: its raft's tributary when the raft names one, else its own.
func ThemeOf(raft, own string) string {
	if raft != "" {
		return raft
	}
	return own
}

func fold(s string) string {
	return trim(spacesRe.ReplaceAllString(s, " "))
}

// TemplateComments returns the comments of the issue and raft templates that hold no {{PLACEHOLDER}}, white space folded: only a
// comment that is exactly one of these is dropped from a section; every other comment is the document's own text.
func TemplateComments(texts []string) map[string]bool {
	out := make(map[string]bool)
	for _, text := range texts {
		for _, c := range commentRe.FindAllString(text, -1) {
			if !strings.Contains(c, "{{") {
				out[fold(c)] = true
			}
		}
	}
	return out
}

// dropFrom removes the template comments of a run of lines that are not code; a comment inside a code span is code.
func dropFrom(part string, templates map[string]bool) (string, int) {
	var out strings.Builder
	at, dropped := 0, 0
	for _, loc := range commentRe.FindAllStringIndex(part, -1) {
		lineStart := strings.LastIndexByte(part[:loc[0]], '\n') + 1
		runs := len(ticksRe.FindAllString(part[lineStart:loc[0]], -1))
		out.WriteString(part[at:loc[0]])
		if runs%2 == 0 && templates[fold(part[loc[0]:loc[1]])] {
			dropped++
		} else {
			out.WriteString(part[loc[0]:loc[1]])
		}
		at = loc[1]
	}
	out.WriteString(part[at:])
	return out.String(), dropped
}

// DropTemplates returns text without its template comments and how many were dropped; code is left as it is.
func DropTemplates(text string, templates map[string]bool) (string, int) {
	lines := splitLines(text)
	inFence, inIndented := CodeMap(lines)
	var out, run []string
	dropped := 0
	flush := func() {
		if len(run) > 0 {
			part, n := dropFrom(strings.Join(run, "\n"), templates)
			out = append(out, part)
			dropped += n
			run = nil
		}
	}
	for i, line := range lines {
		if inFence[i] || inIndented[i] {
			flush()
			out = append(out, line)
		} else {
			run = append(run, line)
		}
	}
	flush()
	return strings.Join(out, "\n"), dropped
}

// DesignParts splits the body of a Design section: the text before its first `###` under the heading "Design", then one part per
// `###` heading outside code; a part with no text is dropped.
func DesignParts(body string) []DesignPart {
	out := []DesignPart{}
	heading := "Design"
	var part []string
	flush := func() {
		if text := trim(strings.Join(part, "\n")); text != "" {
			out = append(out, DesignPart{Heading: heading, Text: text})
		}
		part = nil
	}
	lines := splitLines(body)
	inFence, _ := CodeMap(lines)
	for i, line := range lines {
		if m := partHeadRe.FindStringSubmatch(line); m != nil && !inFence[i] {
			flush()
			heading = m[1]
		} else {
			part = append(part, line)
		}
	}
	flush()
	return out
}

// FencedEnds finds the contract sections that end at a `## ` line inside a code block, with the number of lines after that heading
// that the contract leaves out (trailing blank lines not counted).
func FencedEnds(doc string) []FencedHeading {
	lines := splitLines(query.NormalizeContractText(doc))
	inFence, _ := CodeMap(lines)
	out := []FencedHeading{}
	for _, heading := range query.ContractHeads() {
		start := -1
		for i, line := range lines {
			if line == sectionMark+heading {
				start = i
				break
			}
		}
		if start < 0 {
			continue
		}
		contractEnd, realEnd := -1, len(lines)
		for i := start + 1; i < len(lines); i++ {
			if strings.HasPrefix(lines[i], sectionMark) {
				if contractEnd < 0 {
					contractEnd = i
				}
				if !inFence[i] {
					realEnd = i
					break
				}
			}
		}
		if contractEnd < 0 || contractEnd >= realEnd {
			continue
		}
		last := realEnd - 1
		for last > contractEnd && blank(lines[last]) {
			last--
		}
		if last > contractEnd {
			out = append(out, FencedHeading{Heading: heading, Lines: last - contractEnd})
		}
	}
	return out
}

// Sections reads a document's five contract sections by the contract's own section rule, each whole under HardCap, with the template
// comments dropped and counted.
func Sections(doc string, templates map[string]bool) ExtractedSections {
	out := ExtractedSections{Fenced: FencedEnds(doc)}
	read := func(heading string) string {
		body, n := DropTemplates(query.ContractSection(doc, heading), templates)
		out.Comments += n
		return body
	}
	out.Problem = hardClip(trim(read("Problem")))
	out.Solution = hardClip(trim(read("Solution")))
	out.Design = DesignParts(read("Design"))
	for i := range out.Design {
		out.Design[i].Text = hardClip(out.Design[i].Text)
	}
	out.Acceptance = hardClip(trim(read("Acceptance criteria")))
	out.TestPlan = hardClip(trim(read("Test plan")))
	return out
}
