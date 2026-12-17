// Package frontmatter parses and serializes --- delimited tracker YAML frontmatter losslessly.
package frontmatter

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	keyRe     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)
	idListRe  = regexp.MustCompile(`[fdcR][0-9]{4}`)
	idExactRe = regexp.MustCompile(`^[fdcR][0-9]{4}$`)
)

type rawLine struct {
	key string // empty for comment lines
	raw string
}

// Document represents a tracker document with lossless frontmatter lines and body text.
type Document struct {
	Fields  map[string]string
	Order   []string
	Body    string
	lines   []rawLine
	closing string
}

// Parse parses a --- delimited frontmatter block and trailing body from text.
func Parse(text string) (*Document, error) {
	if strings.HasPrefix(text, "---\r") {
		return nil, errors.New("frontmatter contains carriage return in opening fence")
	}
	if !strings.HasPrefix(text, "---\n") {
		return nil, errors.New("document does not start with --- frontmatter fence")
	}
	rest := text[len("---\n"):]

	doc := &Document{
		Fields: make(map[string]string),
		Order:  make([]string, 0),
		lines:  make([]rawLine, 0),
	}

	pos := 0
	foundClose := false
	lineNo := 1
	for pos < len(rest) {
		nl := strings.IndexByte(rest[pos:], '\n')
		var line string
		hasNL := nl >= 0
		if hasNL {
			line = rest[pos : pos+nl]
			pos += nl + 1
		} else {
			line = rest[pos:]
			pos = len(rest)
		}
		lineNo++
		if strings.IndexByte(line, '\r') >= 0 {
			return nil, fmt.Errorf("frontmatter line %d contains carriage return", lineNo)
		}
		if line == "---" {
			foundClose = true
			if hasNL {
				doc.closing = "---\n"
				doc.Body = rest[pos:]
			} else {
				doc.closing = "---"
				doc.Body = ""
			}
			break
		}
		if strings.TrimSpace(line) == "" {
			return nil, fmt.Errorf("frontmatter line %d is blank", lineNo)
		}
		if strings.HasPrefix(line, "#") {
			doc.lines = append(doc.lines, rawLine{raw: line})
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			return nil, fmt.Errorf("frontmatter line %d is not a valid key: value line", lineNo)
		}
		key := line[:colon]
		if !keyRe.MatchString(key) {
			return nil, fmt.Errorf("frontmatter line %d has invalid key %q", lineNo, key)
		}
		if _, dup := doc.Fields[key]; dup {
			return nil, fmt.Errorf("frontmatter line %d repeats key %q", lineNo, key)
		}
		val := strings.TrimSpace(line[colon+1:])
		doc.Fields[key] = val
		doc.Order = append(doc.Order, key)
		doc.lines = append(doc.lines, rawLine{key: key, raw: line})
	}

	if !foundClose {
		return nil, errors.New("frontmatter is missing closing --- fence")
	}
	if len(doc.lines) == 0 {
		return nil, errors.New("frontmatter block is empty")
	}
	return doc, nil
}

// Get returns the trimmed value for key and whether key is present in the frontmatter.
func (d *Document) Get(key string) (string, bool) {
	if d == nil || d.Fields == nil {
		return "", false
	}
	v, ok := d.Fields[key]
	return v, ok
}

// Set updates key in place or appends it to the frontmatter block without altering other lines.
func (d *Document) Set(key, value string) error {
	if !keyRe.MatchString(key) {
		return fmt.Errorf("invalid frontmatter key %q", key)
	}
	if strings.ContainsAny(value, "\n\r") {
		return fmt.Errorf("frontmatter value for %q must be a single line without CR or LF", key)
	}
	if d.Fields == nil {
		d.Fields = make(map[string]string)
	}
	if d.closing == "" {
		d.closing = "---\n"
	}
	formatted := key + ": " + value
	trimmed := strings.TrimSpace(value)
	if _, exists := d.Fields[key]; exists {
		for i := range d.lines {
			if d.lines[i].key == key {
				d.lines[i].raw = formatted
				break
			}
		}
		d.Fields[key] = trimmed
		return nil
	}
	d.Fields[key] = trimmed
	d.Order = append(d.Order, key)
	d.lines = append(d.lines, rawLine{key: key, raw: formatted})
	return nil
}

// Delete removes key from the frontmatter and reports whether it was present.
func (d *Document) Delete(key string) bool {
	if d == nil || d.Fields == nil {
		return false
	}
	if _, exists := d.Fields[key]; !exists {
		return false
	}
	delete(d.Fields, key)
	for i, k := range d.Order {
		if k == key {
			d.Order = append(d.Order[:i], d.Order[i+1:]...)
			break
		}
	}
	for i, l := range d.lines {
		if l.key == key {
			d.lines = append(d.lines[:i], d.lines[i+1:]...)
			break
		}
	}
	return true
}

// Format serializes the document back into its full text representation.
func (d *Document) Format() string {
	var b strings.Builder
	b.WriteString("---\n")
	for _, l := range d.lines {
		b.WriteString(l.raw)
		b.WriteByte('\n')
	}
	closing := d.closing
	if closing == "" {
		closing = "---\n"
	}
	b.WriteString(closing)
	b.WriteString(d.Body)
	return b.String()
}

// Bytes returns Format as a byte slice.
func (d *Document) Bytes() []byte {
	return []byte(d.Format())
}

// SetField parses text, sets key to value in its frontmatter, and returns the updated document text.
func SetField(text, key, value string) (string, error) {
	doc, err := Parse(text)
	if err != nil {
		return "", err
	}
	if err := doc.Set(key, value); err != nil {
		return "", err
	}
	return doc.Format(), nil
}

// IDList extracts tracker item IDs ([fdcR]NNNN) from value in order.
func IDList(value string) []string {
	matches := idListRe.FindAllString(value, -1)
	if matches == nil {
		return []string{}
	}
	return matches
}

// ParseIDList parses a bracketed list of exact tracker item IDs ([fdcR]NNNN), refusing unbracketed values, empty items, malformed tokens, and duplicate IDs.
func ParseIDList(value string) ([]string, error) {
	trimmed := strings.TrimSpace(value)
	if !strings.HasPrefix(trimmed, "[") || !strings.HasSuffix(trimmed, "]") {
		return nil, fmt.Errorf("expected bracketed ID list [...], got %q", value)
	}
	inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	if inner == "" {
		return []string{}, nil
	}
	parts := strings.Split(inner, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		tok := strings.TrimSpace(part)
		if !idExactRe.MatchString(tok) {
			return nil, fmt.Errorf("invalid tracker ID %q in list %q", tok, value)
		}
		if seen[tok] {
			return nil, fmt.Errorf("duplicate tracker ID %q in list %q", tok, value)
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out, nil
}

// FormatIDList formats ids as a bracketed comma-separated list.
func FormatIDList(ids []string) string {
	return "[" + strings.Join(ids, ", ") + "]"
}
