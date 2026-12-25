// Package decisions parses, validates, renders, and checks append-only didactic decision walkthroughs (decisions.md).
package decisions

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// FileName is the canonical sibling file name inside an issue directory.
const FileName = "decisions.md"

// Header is the required first line of every decisions.md file.
const Header = "# decisions"

// NoneLine is the exact sentinel line recorded when a ticket has no interesting choices.
const NoneLine = "No interesting choices."

// WriteRule is the canonical instruction sentence referenced by pipeline skills.
const WriteRule = "Record an entry for each choice, guess, or assumption whose alternatives would change behaviour, cost or scope; if none exist, record `No interesting choices.`."

// FieldsRule is the canonical one-line summary of the six required fields.
const FieldsRule = "Trigger, Choice, Alternatives, Pros, Cons, Ref"

// Stages lists the valid walkthrough stages in pipeline order.
var Stages = [3]string{"idea", "design", "implementation"}

// Triggers lists the valid decision triggers.
var Triggers = [3]string{"choice", "guess", "assumption"}

// Fields lists the six required single-line fields in exact order.
var Fields = [6]string{"Trigger", "Choice", "Alternatives", "Pros", "Cons", "Ref"}

var (
	headingRe  = regexp.MustCompile(`^## (D[1-9][0-9]*) \| (idea|design|implementation) \| (\d{4}-\d{2}-\d{2}) \| (.+)$`)
	guessRefRe = regexp.MustCompile(`^G[1-9][0-9]*$`)
	fenceRe    = regexp.MustCompile("^(`{3,}|~{3,})")
	fieldRe    = regexp.MustCompile(`^- ([A-Za-z]+): ?(.*)$`)
)

// Entry represents one parsed decision walkthrough entry (D1, D2, ...).
type Entry struct {
	ID           string `json:"id"`
	Line         int    `json:"-"`
	Stage        string `json:"stage"`
	Date         string `json:"date"`
	Title        string `json:"title"`
	Trigger      string `json:"trigger"`
	Choice       string `json:"choice"`
	Alternatives string `json:"alternatives"`
	Pros         string `json:"pros"`
	Cons         string `json:"cons"`
	Ref          string `json:"ref"`
}

// Document represents a parsed decisions.md file.
type Document struct {
	None    bool    `json:"none"`
	Entries []Entry `json:"entries"`
}

// ParseRefList parses and validates a Ref field value ("none" or comma-separated unique G<n> IDs).
func ParseRefList(raw string) ([]string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, fmt.Errorf("Ref must be \"none\" or comma-separated G<n> IDs")
	}
	if v == "none" {
		return nil, nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if !guessRefRe.MatchString(tok) {
			return nil, fmt.Errorf("Ref %q is invalid (expected \"none\" or G<n> IDs without leading zeros)", tok)
		}
		if seen[tok] {
			return nil, fmt.Errorf("Ref %q is duplicated", tok)
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out, nil
}

func isPlaceholderAlternative(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none", "n/a", "na", "-":
		return true
	}
	return false
}

func validateSingleLine(name, v string) error {
	if strings.ContainsAny(v, "\r\n") {
		return fmt.Errorf("%s must be a single line", name)
	}
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("%s must be non-empty", name)
	}
	return nil
}

func validateTitle(title string) error {
	if err := validateSingleLine("title", title); err != nil {
		return err
	}
	if strings.Contains(title, "|") {
		return fmt.Errorf("title must not contain '|'")
	}
	return nil
}

func validateDate(d string) error {
	if _, err := time.Parse("2006-01-02", d); err != nil {
		return fmt.Errorf("date %q must be a valid YYYY-MM-DD calendar date", d)
	}
	return nil
}

func normalizeRef(raw string) (string, error) {
	refs, err := ParseRefList(raw)
	if err != nil {
		return "", err
	}
	if len(refs) == 0 {
		return "none", nil
	}
	return strings.Join(refs, ", "), nil
}

func setField(e *Entry, key, val string) {
	switch key {
	case "Trigger":
		e.Trigger = val
	case "Choice":
		e.Choice = val
	case "Alternatives":
		e.Alternatives = val
	case "Pros":
		e.Pros = val
	case "Cons":
		e.Cons = val
	case "Ref":
		e.Ref = val
	}
}

func validateFields(e Entry, lineFor func(string) int) []string {
	var probs []string
	add := func(field, msg string) {
		probs = append(probs, fmt.Sprintf("line %d: %s", lineFor(field), msg))
	}
	if !slices.Contains(Triggers[:], e.Trigger) {
		add("Trigger", fmt.Sprintf("invalid Trigger %q (expected choice, guess, or assumption)", e.Trigger))
	}
	if err := validateSingleLine("Choice", e.Choice); err != nil {
		add("Choice", err.Error())
	}
	if err := validateSingleLine("Alternatives", e.Alternatives); err != nil {
		add("Alternatives", err.Error())
	} else if isPlaceholderAlternative(e.Alternatives) {
		add("Alternatives", fmt.Sprintf("Alternatives %q is a placeholder (must name concrete alternatives)", e.Alternatives))
	}
	if err := validateSingleLine("Pros", e.Pros); err != nil {
		add("Pros", err.Error())
	}
	if err := validateSingleLine("Cons", e.Cons); err != nil {
		add("Cons", err.Error())
	}
	if _, err := ParseRefList(e.Ref); err != nil {
		add("Ref", err.Error())
	}
	return probs
}

// Parse parses and validates decisions.md text, returning the document and every rule violation with line numbers.
func Parse(text string) (Document, []string) {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if strings.Contains(norm, "\r") {
		return Document{}, []string{"line 1: stray carriage return in decisions.md"}
	}
	if strings.TrimSpace(norm) == "" {
		return Document{}, []string{fmt.Sprintf("line 1: missing header %q", Header)}
	}
	lines := strings.Split(norm, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var probs []string
	if lines[0] != Header {
		probs = append(probs, fmt.Sprintf("line 1: first line must be %q (got %q)", Header, lines[0]))
		return Document{}, probs
	}

	var doc Document
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	fenceStart := 0
	sawNone := false
	noneLine := 0
	var cur *Entry
	fieldIdx := 0
	fieldLines := map[string]int{}
	prevDate := ""

	flushEntry := func() {
		if cur == nil {
			return
		}
		if fieldIdx < len(Fields) {
			for _, f := range Fields[fieldIdx:] {
				probs = append(probs, fmt.Sprintf("line %d: %s missing required field %s", cur.Line, cur.ID, f))
			}
		} else {
			lineFor := func(f string) int {
				if l, ok := fieldLines[f]; ok {
					return l
				}
				return cur.Line
			}
			probs = append(probs, validateFields(*cur, lineFor)...)
		}
		doc.Entries = append(doc.Entries, *cur)
		cur = nil
		fieldIdx = 0
		fieldLines = map[string]int{}
	}

	for i := 1; i < len(lines); i++ {
		lineNo := i + 1
		line := lines[i]
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			tok := m[1]
			if !inFence {
				inFence = true
				fenceChar = tok[0]
				fenceLen = len(tok)
				fenceStart = lineNo
				probs = append(probs, fmt.Sprintf("line %d: fenced code block is not allowed in decisions.md", lineNo))
			} else if tok[0] == fenceChar && len(tok) >= fenceLen && strings.TrimSpace(line[len(tok):]) == "" {
				inFence = false
			}
			continue
		}
		if inFence {
			continue
		}
		if strings.TrimSpace(line) == "" {
			if cur != nil && fieldIdx < len(Fields) {
				// allow blank line only after all 6 fields
				probs = append(probs, fmt.Sprintf("line %d: blank line inside %s before all six fields", lineNo, cur.ID))
			}
			continue
		}
		if line == NoneLine {
			if cur != nil {
				flushEntry()
			}
			if sawNone {
				probs = append(probs, fmt.Sprintf("line %d: duplicate sentinel %q", lineNo, NoneLine))
			} else {
				sawNone = true
				noneLine = lineNo
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			flushEntry()
			m := headingRe.FindStringSubmatch(line)
			if m == nil {
				probs = append(probs, fmt.Sprintf("line %d: invalid entry heading %q (expected \"## D<n> | idea|design|implementation | YYYY-MM-DD | <title>\")", lineNo, line))
				continue
			}
			id, stage, date, title := m[1], m[2], m[3], m[4]
			wantID := fmt.Sprintf("D%d", len(doc.Entries)+1)
			if id != wantID {
				probs = append(probs, fmt.Sprintf("line %d: entry ID %s out of sequence (expected %s)", lineNo, id, wantID))
			}
			if err := validateDate(date); err != nil {
				probs = append(probs, fmt.Sprintf("line %d: %s", lineNo, err.Error()))
			} else if prevDate != "" && date < prevDate {
				probs = append(probs, fmt.Sprintf("line %d: date %s precedes previous entry date %s", lineNo, date, prevDate))
			} else {
				prevDate = date
			}
			if err := validateTitle(title); err != nil {
				probs = append(probs, fmt.Sprintf("line %d: %s", lineNo, err.Error()))
			}
			cur = &Entry{
				ID:    id,
				Line:  lineNo,
				Stage: stage,
				Date:  date,
				Title: title,
			}
			fieldIdx = 0
			fieldLines = map[string]int{}
			continue
		}
		if cur != nil {
			fm := fieldRe.FindStringSubmatch(line)
			if fm == nil {
				probs = append(probs, fmt.Sprintf("line %d: stray line %q in %s (expected \"- <Field>: <value>\")", lineNo, line, cur.ID))
				continue
			}
			key, val := fm[1], strings.TrimSpace(fm[2])
			if !slices.Contains(Fields[:], key) {
				probs = append(probs, fmt.Sprintf("line %d: unknown field %q in %s", lineNo, key, cur.ID))
				continue
			}
			if _, dup := fieldLines[key]; dup {
				probs = append(probs, fmt.Sprintf("line %d: duplicate field %q in %s", lineNo, key, cur.ID))
				continue
			}
			if fieldIdx >= len(Fields) {
				probs = append(probs, fmt.Sprintf("line %d: unexpected extra field %q in %s", lineNo, key, cur.ID))
				continue
			}
			if key != Fields[fieldIdx] {
				probs = append(probs, fmt.Sprintf("line %d: field %q out of order in %s (expected %q)", lineNo, key, cur.ID, Fields[fieldIdx]))
				fieldLines[key] = lineNo
				setField(cur, key, val)
				continue
			}
			fieldLines[key] = lineNo
			setField(cur, key, val)
			fieldIdx++
			continue
		}
		probs = append(probs, fmt.Sprintf("line %d: stray text %q outside any entry", lineNo, line))
	}
	if inFence {
		probs = append(probs, fmt.Sprintf("line %d: unclosed fenced code block", fenceStart))
	}
	flushEntry()
	if sawNone && len(doc.Entries) > 0 {
		probs = append(probs, fmt.Sprintf("line %d: cannot mix %q with decision entries", noneLine, NoneLine))
	}
	if !sawNone && len(doc.Entries) == 0 && len(probs) == 0 {
		probs = append(probs, fmt.Sprintf("line 1: decisions.md must contain either %q or at least one D<n> entry", NoneLine))
	}
	if sawNone && len(doc.Entries) == 0 {
		doc.None = true
		doc.Entries = []Entry{}
	}
	return doc, probs
}

// Render formats a Document into canonical decisions.md text.
func Render(doc Document) string {
	var b strings.Builder
	b.WriteString(Header)
	b.WriteString("\n")
	if doc.None || len(doc.Entries) == 0 {
		b.WriteString("\n")
		b.WriteString(NoneLine)
		b.WriteString("\n")
		return b.String()
	}
	for _, e := range doc.Entries {
		ref := strings.TrimSpace(e.Ref)
		if ref == "" {
			ref = "none"
		}
		fmt.Fprintf(&b, "\n## %s | %s | %s | %s\n", e.ID, e.Stage, e.Date, e.Title)
		fmt.Fprintf(&b, "- Trigger: %s\n", e.Trigger)
		fmt.Fprintf(&b, "- Choice: %s\n", e.Choice)
		fmt.Fprintf(&b, "- Alternatives: %s\n", e.Alternatives)
		fmt.Fprintf(&b, "- Pros: %s\n", e.Pros)
		fmt.Fprintf(&b, "- Cons: %s\n", e.Cons)
		fmt.Fprintf(&b, "- Ref: %s\n", ref)
	}
	return b.String()
}

// Append validates existing text and the new entry, upgrades empty or sentinel text to D1, and returns rendered text and ID.
func Append(existing, stage, date, title, trigger, choice, alternatives, pros, cons, ref string) (string, string, error) {
	var doc Document
	if strings.TrimSpace(existing) != "" {
		parsed, probs := Parse(existing)
		if len(probs) > 0 {
			return "", "", fmt.Errorf("existing decisions.md is invalid: %s", strings.Join(probs, "; "))
		}
		doc = parsed
	}
	stage = strings.TrimSpace(stage)
	date = strings.TrimSpace(date)
	title = strings.TrimSpace(title)
	trigger = strings.TrimSpace(trigger)
	choice = strings.TrimSpace(choice)
	alternatives = strings.TrimSpace(alternatives)
	pros = strings.TrimSpace(pros)
	cons = strings.TrimSpace(cons)
	if strings.TrimSpace(ref) == "" {
		ref = "none"
	}
	if !slices.Contains(Stages[:], stage) {
		return "", "", fmt.Errorf("invalid stage %q (expected idea, design, or implementation)", stage)
	}
	if err := validateDate(date); err != nil {
		return "", "", err
	}
	if err := validateTitle(title); err != nil {
		return "", "", err
	}
	if !doc.None && len(doc.Entries) > 0 {
		prev := doc.Entries[len(doc.Entries)-1].Date
		if date < prev {
			return "", "", fmt.Errorf("date %s precedes previous entry date %s", date, prev)
		}
	}
	normRef, err := normalizeRef(ref)
	if err != nil {
		return "", "", err
	}
	entry := Entry{
		ID:           fmt.Sprintf("D%d", len(doc.Entries)+1),
		Stage:        stage,
		Date:         date,
		Title:        title,
		Trigger:      trigger,
		Choice:       choice,
		Alternatives: alternatives,
		Pros:         pros,
		Cons:         cons,
		Ref:          normRef,
	}
	if probs := validateFields(entry, func(string) int { return 1 }); len(probs) > 0 {
		return "", "", fmt.Errorf("%s", strings.TrimPrefix(probs[0], "line 1: "))
	}
	if doc.None {
		doc.None = false
		doc.Entries = nil
	}
	doc.Entries = append(doc.Entries, entry)
	return Render(doc), entry.ID, nil
}

// MarkNone writes the sentinel form when existing text is empty or already the sentinel, refusing to overwrite D<n> entries.
func MarkNone(existing string) (string, error) {
	if strings.TrimSpace(existing) != "" {
		doc, probs := Parse(existing)
		if len(probs) > 0 {
			return "", fmt.Errorf("existing decisions.md is invalid: %s", strings.Join(probs, "; "))
		}
		if len(doc.Entries) > 0 {
			return "", fmt.Errorf("cannot mark %q: decisions.md already has %d entries", NoneLine, len(doc.Entries))
		}
	}
	return Render(Document{None: true, Entries: []Entry{}}), nil
}

// VerifyAppendOnly verifies both texts parse and that after preserves every earlier entry in before verbatim.
func VerifyAppendOnly(before, after string) error {
	beforeDoc, bProbs := Parse(before)
	if len(bProbs) > 0 {
		return fmt.Errorf("before decisions.md is invalid: %s", strings.Join(bProbs, "; "))
	}
	afterDoc, aProbs := Parse(after)
	if len(aProbs) > 0 {
		return fmt.Errorf("after decisions.md is invalid: %s", strings.Join(aProbs, "; "))
	}
	if beforeDoc.None {
		// Upgrading sentinel -> sentinel or sentinel -> entries is allowed.
		return nil
	}
	if afterDoc.None {
		return fmt.Errorf("decisions.md cannot revert from %d entries to %q", len(beforeDoc.Entries), NoneLine)
	}
	if len(afterDoc.Entries) < len(beforeDoc.Entries) {
		return fmt.Errorf("decisions.md shrank from %d entries to %d (append-only)", len(beforeDoc.Entries), len(afterDoc.Entries))
	}
	for i := range beforeDoc.Entries {
		a := beforeDoc.Entries[i]
		b := afterDoc.Entries[i]
		a.Line, b.Line = 0, 0
		if a != b {
			return fmt.Errorf("decisions.md modified earlier entry %s (append-only)", a.ID)
		}
	}
	return nil
}
