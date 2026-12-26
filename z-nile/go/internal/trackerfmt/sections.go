package trackerfmt

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Section and preview size caps shared across approval facts and unit previews.
const (
	TextCap       = 1500
	HardCap       = 400000
	noticeRoom    = 200
	ProblemCap    = 500
	SolutionCap   = 500
	DesignCap     = 1500
	UnitsTitleCap = 200
	SubjectCap    = 300
	WithdrawnMax  = 5000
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

// ExtractedSections is a document's five displayed sections, whole, without template comments (Comments counts those dropped).
type ExtractedSections struct {
	Problem    string
	Solution   string
	Design     []DesignPart
	Acceptance string
	TestPlan   string
	Comments   int
	Fenced     []FencedHeading
}

// SizedPart is a clipped Design part with its full size in bytes.
type SizedPart struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
	Size    int    `json:"size"`
}

// UnitPreview is the clipped idea and design of an open unit.
type UnitPreview struct {
	Problem      string      `json:"problem"`
	Solution     string      `json:"solution"`
	Design       []SizedPart `json:"design"`
	ProblemSize  int         `json:"problem_size"`
	SolutionSize int         `json:"solution_size"`
	Clipped      bool        `json:"clipped"`
}

// Withdrawn is an ID git remembers whose document is gone, with the day and subject of the commit that removed it.
type Withdrawn struct {
	ID      string `json:"-"`
	When    string `json:"when"`
	Subject string `json:"subject"`
	Fate    string `json:"fate"`
	To      string `json:"to,omitempty"`
}

const luaSpaces = " \t\n\v\f\r"

var (
	hrLeadRe     = regexp.MustCompile(`^ ? ? ?([-*_])`)
	quoteRe      = regexp.MustCompile(`^ ? ? ?>(.*)$`)
	fenceOpenRe  = regexp.MustCompile("^ ? ? ?(```+|~~~+)(.*)$")
	listItemRe   = regexp.MustCompile(`^( *)([-*+]|[0-9]+[.)])( +)(.*)$`)
	listBareRe   = regexp.MustCompile(`^( *)([-*+]|[0-9]+[.)])$`)
	longNumberRe = regexp.MustCompile(`^[0-9]{10}`)
	tabsRe       = regexp.MustCompile("^\t+")
	commentRe    = regexp.MustCompile(`(?s)<!--.*?-->`)
	spacesRe     = regexp.MustCompile(`[ \t\n\v\f\r]+`)
	ticksRe      = regexp.MustCompile("`+")
	partHeadRe   = regexp.MustCompile(`^###[ \t\n\v\f\r]+(.*?)[ \t\n\v\f\r]*$`)
	deletedDocRe = regexp.MustCompile(`/([cfdR][0-9]{4})/([cfdR][0-9]{4})\.md$`)
	withdrawRe   = regexp.MustCompile(`(?i)withdraw`)
	mapLineRe    = regexp.MustCompile(`^([cfdR][0-9]{4}) ([cfdR][0-9]{4})$`)
	sectionMark  = "## "
)

func trimLuaSpaces(s string) string {
	return strings.Trim(s, luaSpaces)
}

func blankLuaSpaces(s string) bool {
	return trimLuaSpaces(s) == ""
}

func splitDocLines(text string) []string {
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func leadingSpaces(s string) int {
	return len(s) - len(strings.TrimLeft(s, " "))
}

func isHrLine(s string) bool {
	m := hrLeadRe.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	return strings.Trim(s, " "+m[1]) == "" && strings.Count(s, m[1]) >= 3
}

func fenceOpenOf(content string) (ch byte, length int) {
	m := fenceOpenRe.FindStringSubmatch(content)
	if m == nil || (m[1][0] == '`' && strings.Contains(m[2], "`")) {
		return 0, 0
	}
	return m[1][0], len(m[1])
}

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

// CodeMap reports, per line, whether it is inside a fenced code block or indented code block.
func CodeMap(lines []string) (inFence, inIndented []bool) {
	inFence = make([]bool, len(lines))
	inIndented = make([]bool, len(lines))
	var offs []int
	var fence *openFence
	prevBlank, prevIndented := true, false
	for i, raw := range lines {
		rest := tabsRe.ReplaceAllStringFunc(raw, func(tabs string) string { return strings.Repeat("    ", len(tabs)) })
		quotes := 0
		for range 16 {
			m := quoteRe.FindStringSubmatch(rest)
			if m == nil || strings.HasPrefix(m[1], "=") {
				break
			}
			quotes++
			rest = strings.TrimPrefix(m[1], " ")
		}
		if fence != nil && quotes < fence.quotes {
			fence = nil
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
		if blankLuaSpaces(rest) {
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

// CapAt cuts text over capRunes characters on a character boundary and appends an inline notice inside the cap.
func CapAt(text string, capRunes int) string {
	keep := capRunes - noticeRoom
	notice := func(shown string, total int) string {
		return fmt.Sprintf("%s\n\n[first %d of %d characters shown; the full text is in the ticket file]", shown, keep, total)
	}
	if !utf8.ValidString(text) {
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

func foldSpaces(s string) string {
	return trimLuaSpaces(spacesRe.ReplaceAllString(s, " "))
}

// TemplateComments returns the folded comments from template documents that contain no {{PLACEHOLDER}}.
func TemplateComments(texts []string) map[string]bool {
	out := make(map[string]bool)
	for _, text := range texts {
		for _, c := range commentRe.FindAllString(text, -1) {
			if !strings.Contains(c, "{{") {
				out[foldSpaces(c)] = true
			}
		}
	}
	return out
}

func dropFrom(part string, templates map[string]bool) (string, int) {
	var out strings.Builder
	at, dropped := 0, 0
	for _, loc := range commentRe.FindAllStringIndex(part, -1) {
		lineStart := strings.LastIndexByte(part[:loc[0]], '\n') + 1
		runs := len(ticksRe.FindAllString(part[lineStart:loc[0]], -1))
		out.WriteString(part[at:loc[0]])
		if runs%2 == 0 && templates[foldSpaces(part[loc[0]:loc[1]])] {
			dropped++
		} else {
			out.WriteString(part[loc[0]:loc[1]])
		}
		at = loc[1]
	}
	out.WriteString(part[at:])
	return out.String(), dropped
}

// DropTemplates returns text without its template comments and how many were dropped; code is left intact.
func DropTemplates(text string, templates map[string]bool) (string, int) {
	if len(templates) == 0 {
		return text, 0
	}
	lines := splitDocLines(text)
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

// DesignParts splits the body of a Design section on `###` headings outside fenced code blocks.
func DesignParts(body string) []DesignPart {
	out := []DesignPart{}
	heading := "Design"
	var part []string
	flush := func() {
		if text := trimLuaSpaces(strings.Join(part, "\n")); text != "" {
			out = append(out, DesignPart{Heading: heading, Text: text})
		}
		part = nil
	}
	lines := splitDocLines(body)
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

// FencedEnds finds displayed sections terminated early by a `## ` line inside a fenced code block.
func FencedEnds(doc string) []FencedHeading {
	lines := splitDocLines(NormalizeContractText(doc))
	inFence, _ := CodeMap(lines)
	out := []FencedHeading{}
	for _, heading := range DisplayHeads() {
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
		for last > contractEnd && blankLuaSpaces(lines[last]) {
			last--
		}
		if last > contractEnd {
			out = append(out, FencedHeading{Heading: heading, Lines: last - contractEnd})
		}
	}
	return out
}

// Sections reads a document's five displayed sections by the contract's own section rule, dropping and counting template comments.
func Sections(doc string, templates map[string]bool) ExtractedSections {
	out := ExtractedSections{Fenced: FencedEnds(doc)}
	read := func(heading string) string {
		body, n := DropTemplates(ContractSection(doc, heading), templates)
		out.Comments += n
		return body
	}
	out.Problem = CapAt(trimLuaSpaces(read("Problem")), HardCap)
	out.Solution = CapAt(trimLuaSpaces(read("Solution")), HardCap)
	out.Design = DesignParts(read("Design"))
	for i := range out.Design {
		out.Design[i].Text = CapAt(out.Design[i].Text, HardCap)
	}
	out.Acceptance = CapAt(trimLuaSpaces(read("Acceptance criteria")), HardCap)
	out.TestPlan = CapAt(trimLuaSpaces(read("Test plan")), HardCap)
	return out
}

// CloseFence closes any fenced code block left open by clipping so pages never render unclosed code.
func CloseFence(text string) string {
	var ch byte
	length := 0
	for _, line := range strings.Split(text, "\n") {
		lead := leadingSpaces(line)
		rest := line[lead:]
		if lead > 3 || rest == "" || (rest[0] != '`' && rest[0] != '~') {
			continue
		}
		tail := strings.TrimLeft(rest, rest[:1])
		run := len(rest) - len(tail)
		if run < 3 {
			continue
		}
		if length == 0 {
			ch, length = rest[0], run
		} else if rest[0] == ch && run >= length && blankLuaSpaces(tail) {
			length = 0
		}
	}
	if length == 0 {
		return text
	}
	return text + "\n" + strings.Repeat(string(ch), length) + "\n\n(the code continues in the ticket file)"
}

// ClipPreviewText clips text to capBytes using ClipAt and CloseFence, reporting whether it was clipped.
func ClipPreviewText(text string, capBytes int) (string, bool) {
	if len(text) <= capBytes {
		return text, false
	}
	return CloseFence(ClipAt(text, capBytes)), true
}

// PreviewOf builds a UnitPreview from extracted sections using the canonical ProblemCap, SolutionCap, and shared DesignCap budget.
// Design parts past the budget retain their headings and full byte sizes.
func PreviewOf(s ExtractedSections) UnitPreview {
	p := UnitPreview{ProblemSize: len(s.Problem), SolutionSize: len(s.Solution), Design: []SizedPart{}}
	var cutProblem, cutSolution bool
	p.Problem, cutProblem = ClipPreviewText(s.Problem, ProblemCap)
	p.Solution, cutSolution = ClipPreviewText(s.Solution, SolutionCap)
	p.Clipped = cutProblem || cutSolution
	left := DesignCap
	for _, part := range s.Design {
		sized := SizedPart{Heading: part.Heading, Size: len(part.Text)}
		if left > 0 {
			var cut bool
			sized.Text, cut = ClipPreviewText(part.Text, left)
			p.Clipped = p.Clipped || cut
			left -= len(part.Text)
		} else {
			p.Clipped = p.Clipped || part.Text != ""
		}
		p.Design = append(p.Design, sized)
	}
	return p
}

func inTrackerPath(path string) bool {
	return strings.Contains(path, "/.tracker/") || strings.Contains(path, "/.trackers/") ||
		strings.HasPrefix(path, ".trackers/") || strings.HasPrefix(path, "tracker/")
}

// ParseWithdrawn extracts withdrawn/renumbered/removed stubs from a git deletion log, excluding IDs in exists.
func ParseWithdrawn(log string, exists map[string]bool, compactionMap map[string]string) []Withdrawn {
	seen := make(map[string]bool)
	out := []Withdrawn{}
	var when, subject string
	have := false
	for _, line := range strings.Split(log, "\n") {
		if head, ok := strings.CutPrefix(line, "@@\t"); ok {
			if when, subject, have = strings.Cut(head, "\t"); have {
				when, subject = when[:min(len(when), 32)], ClipAt(subject, SubjectCap)
			}
			continue
		}
		m := deletedDocRe.FindStringSubmatch(line)
		if !have || m == nil || m[1] != m[2] || !inTrackerPath(line) || seen[m[1]] {
			continue
		}
		id := m[1]
		seen[id] = true
		if exists[id] {
			continue
		}
		w := Withdrawn{ID: id, When: when, Subject: subject, Fate: "removed", To: compactionMap[id]}
		if w.To != "" {
			w.Fate = "renumbered"
		} else if withdrawRe.MatchString(subject) {
			w.Fate = "withdrawn"
		}
		out = append(out, w)
	}
	slices.SortFunc(out, func(a, b Withdrawn) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// ParseCompactionMap parses a compaction.txt map of "oldID newID" lines, returning ok=false on any invalid entry.
func ParseCompactionMap(text string) (map[string]string, bool) {
	out := make(map[string]string)
	seen := make(map[string]bool)
	for _, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := mapLineRe.FindStringSubmatch(line)
		if m == nil {
			return nil, false
		}
		oldID, newID := m[1], m[2]
		if oldID[0] != newID[0] {
			return nil, false
		}
		if _, dup := out[oldID]; dup || seen[newID] {
			return nil, false
		}
		out[oldID] = newID
		seen[newID] = true
	}
	return out, true
}

var touchedBulletRe = regexp.MustCompile("(?m)^-[ \\t]+`([^`]+)`")

// TouchedModules extracts backticked bullet paths from an issue's "### Touched modules" section, or nil when absent/empty.
func TouchedModules(docText string) []string {
	const header = "\n### Touched modules\n"
	idx := strings.Index(docText, header)
	if idx < 0 {
		return nil
	}
	after := docText[idx+len(header):]
	end := strings.Index(after, "\n##")
	if end < 0 {
		return nil
	}
	section := after[:end]
	matches := touchedBulletRe.FindAllStringSubmatch(section, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, strings.TrimRight(m[1], "/"))
	}
	return out
}
