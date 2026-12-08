package query

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"znile/internal/projects"
)

// Tributary constants name the tributaries definition file and the two implicit tributaries.
const (
	TributariesFile   = "tributaries.toml"
	TributaryUnsorted = "unsorted"
	TributaryEarlier  = "earlier-work"
)

// Tributary describes one named tributary definition from tributaries.toml.
type Tributary struct {
	Name    string
	Purpose string
}

// ParseTributaries parses a project root's tributaries.toml text and validates its schema.
func ParseTributaries(text string) ([]Tributary, error) {
	doc, err := parseTOML(text)
	if err != nil {
		first := err.Error()
		if nl := strings.IndexByte(first, '\n'); nl >= 0 {
			first = first[:nl]
		}
		return nil, fmt.Errorf("%s is not valid TOML: %s", TributariesFile, first)
	}
	keys := sortedMapKeys(doc)
	for _, k := range keys {
		if k != "tributary" {
			return nil, fmt.Errorf("%s: unknown key %s", TributariesFile, k)
		}
	}
	rawList, exists := doc["tributary"]
	if !exists {
		return []Tributary{}, nil
	}
	list, ok := rawList.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: tributary must be a list of [[tributary]] tables", TributariesFile)
	}
	out := make([]Tributary, 0, len(list))
	for i, rawEntry := range list {
		idx := i + 1
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: tributary %d is not a table", TributariesFile, idx)
		}
		ekeys := sortedMapKeys(entry)
		for _, k := range ekeys {
			if k == "units" {
				return nil, fmt.Errorf("%s: tributary %d has a units key: membership is the unit's own tributary: line, not a list here", TributariesFile, idx)
			}
			if k != "name" && k != "purpose" {
				return nil, fmt.Errorf("%s: tributary %d has an unknown key %s", TributariesFile, idx, k)
			}
		}
		nameVal, hasName := entry["name"]
		name, okName := nameVal.(string)
		if !hasName || !okName {
			return nil, fmt.Errorf("%s: tributary %d needs a name (a string)", TributariesFile, idx)
		}
		purpose := ""
		if pVal, hasPurpose := entry["purpose"]; hasPurpose {
			pStr, okPurpose := pVal.(string)
			if !okPurpose {
				return nil, fmt.Errorf("%s: tributary %s has a purpose that is not a string", TributariesFile, name)
			}
			purpose = pStr
		}
		out = append(out, Tributary{Name: name, Purpose: purpose})
	}
	return out, nil
}

// TributaryNameOf returns declared when non-empty, else "earlier-work" when done or "unsorted" when open.
func TributaryNameOf(declared string, done bool) string {
	if declared != "" {
		return declared
	}
	if done {
		return TributaryEarlier
	}
	return TributaryUnsorted
}

// TributaryThemesOf returns the deduplicated non-implicit tributary names for a raft from own and memberLines.
func TributaryThemesOf(own string, memberLines []string) []string {
	all := make([]string, 0, 1+len(memberLines))
	all = append(all, own)
	all = append(all, memberLines...)
	out := make([]string, 0, len(all))
	for _, line := range all {
		if line != "" && line != TributaryUnsorted && line != TributaryEarlier && !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return []string{own}
	}
	return out
}

// ListTributaries returns the defined tributary names for onlyRoot (or all registry roots) plus unsorted and earlier-work.
func ListTributaries(dir string, reg projects.Registry, onlyRoot string) ([]string, error) {
	roots := reg.Roots()
	if onlyRoot != "" {
		roots = []string{onlyRoot}
	}
	names := make([]string, 0)
	for _, root := range roots {
		relPath := root + "/" + TributariesFile
		fullPath := filepath.Join(dir, filepath.FromSlash(relPath))
		if isFile(fullPath) {
			raw, err := os.ReadFile(fullPath)
			if err != nil {
				return nil, fmt.Errorf("list: %s: %w", relPath, err)
			}
			list, err := ParseTributaries(string(raw))
			if err != nil {
				return nil, fmt.Errorf("list: %s: %s", relPath, err.Error())
			}
			for _, tr := range list {
				if !slices.Contains(names, tr.Name) {
					names = append(names, tr.Name)
				}
			}
		}
	}
	names = append(names, TributaryUnsorted, TributaryEarlier)
	return names, nil
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Stdlib TOML parser shared by ParseTributaries and ParseModelsRounds.
type tomlDocParser struct {
	src            string
	pos            int
	line           int
	explicitTables map[string]bool
	arrayTables    map[string]bool
	inlineTables   map[string]bool
}

func parseTOML(src string) (map[string]any, error) {
	p := &tomlDocParser{
		src:            src,
		line:           1,
		explicitTables: make(map[string]bool),
		arrayTables:    make(map[string]bool),
		inlineTables:   make(map[string]bool),
	}
	root := make(map[string]any)
	cur := root
	curPrefix := ""

	for {
		p.skipWSAndComments()
		if p.eof() {
			break
		}
		if p.src[p.pos] == '[' {
			isArray := p.pos+1 < len(p.src) && p.src[p.pos+1] == '['
			if isArray {
				p.pos += 2
			} else {
				p.pos++
			}
			p.skipHoriz()
			parts, err := p.parseDottedKey()
			if err != nil {
				return nil, err
			}
			p.skipHoriz()
			if isArray {
				if p.pos+1 >= len(p.src) || p.src[p.pos] != ']' || p.src[p.pos+1] != ']' {
					return nil, fmt.Errorf("line %d: expected ']]'", p.line)
				}
				p.pos += 2
			} else {
				if p.eof() || p.src[p.pos] != ']' {
					return nil, fmt.Errorf("line %d: expected ']'", p.line)
				}
				p.pos++
			}
			if err := p.expectLineEnd(); err != nil {
				return nil, err
			}
			var tbl map[string]any
			if isArray {
				tbl, curPrefix, err = p.openArrayTable(root, parts)
			} else {
				tbl, curPrefix, err = p.openTable(root, parts)
			}
			if err != nil {
				return nil, err
			}
			cur = tbl
			continue
		}

		parts, err := p.parseDottedKey()
		if err != nil {
			return nil, err
		}
		p.skipHoriz()
		if p.eof() || p.src[p.pos] != '=' {
			return nil, fmt.Errorf("line %d: expected '='", p.line)
		}
		p.pos++
		p.skipHoriz()
		val, isInline, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		if err := p.expectLineEnd(); err != nil {
			return nil, err
		}
		if err := p.assignKey(cur, curPrefix, parts, val, isInline); err != nil {
			return nil, err
		}
	}
	return root, nil
}

func (p *tomlDocParser) eof() bool { return p.pos >= len(p.src) }

func (p *tomlDocParser) skipHoriz() {
	for !p.eof() && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

func (p *tomlDocParser) skipCommentToEOL() {
	for !p.eof() && p.src[p.pos] != '\n' {
		p.pos++
	}
}

func (p *tomlDocParser) skipWSAndComments() {
	for !p.eof() {
		switch p.src[p.pos] {
		case ' ', '\t':
			p.pos++
		case '\r':
			if p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
				p.pos += 2
				p.line++
				continue
			}
			return
		case '\n':
			p.pos++
			p.line++
		case '#':
			p.skipCommentToEOL()
		default:
			return
		}
	}
}

func (p *tomlDocParser) expectLineEnd() error {
	p.skipHoriz()
	if p.eof() {
		return nil
	}
	if p.src[p.pos] == '#' {
		p.skipCommentToEOL()
	}
	if p.eof() {
		return nil
	}
	if p.src[p.pos] == '\r' {
		if p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
			p.pos += 2
			p.line++
			return nil
		}
		return fmt.Errorf("line %d: stray carriage return", p.line)
	}
	if p.src[p.pos] == '\n' {
		p.pos++
		p.line++
		return nil
	}
	return fmt.Errorf("line %d: unexpected trailing token %q", p.line, p.src[p.pos])
}

func isTOMLBareKeyChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func (p *tomlDocParser) parseKeyPart() (string, error) {
	if p.eof() {
		return "", fmt.Errorf("line %d: expected key", p.line)
	}
	switch p.src[p.pos] {
	case '"':
		return p.parseBasicString()
	case '\'':
		return p.parseLiteralString()
	default:
		start := p.pos
		for !p.eof() && isTOMLBareKeyChar(p.src[p.pos]) {
			p.pos++
		}
		if p.pos == start {
			return "", fmt.Errorf("line %d: expected key", p.line)
		}
		return p.src[start:p.pos], nil
	}
}

func (p *tomlDocParser) parseDottedKey() ([]string, error) {
	part, err := p.parseKeyPart()
	if err != nil {
		return nil, err
	}
	parts := []string{part}
	for {
		p.skipHoriz()
		if !p.eof() && p.src[p.pos] == '.' {
			p.pos++
			p.skipHoriz()
			next, err := p.parseKeyPart()
			if err != nil {
				return nil, err
			}
			parts = append(parts, next)
			continue
		}
		break
	}
	return parts, nil
}

func joinKeyPath(prefix string, seg string) string {
	quoted := strconv.Quote(seg)
	if prefix == "" {
		return quoted
	}
	return prefix + "." + quoted
}

func (p *tomlDocParser) openTable(root map[string]any, parts []string) (map[string]any, string, error) {
	cur := root
	prefix := ""
	for i, seg := range parts {
		nextPrefix := joinKeyPath(prefix, seg)
		isLast := i == len(parts)-1
		existing, exists := cur[seg]
		if !exists {
			child := make(map[string]any)
			cur[seg] = child
			cur = child
			prefix = nextPrefix
			if isLast {
				p.explicitTables[prefix] = true
			}
			continue
		}
		if isLast {
			if p.explicitTables[nextPrefix] || p.inlineTables[nextPrefix] || p.arrayTables[nextPrefix] {
				return nil, "", fmt.Errorf("line %d: duplicate table %s", p.line, strings.Join(parts, "."))
			}
			child, ok := existing.(map[string]any)
			if !ok {
				return nil, "", fmt.Errorf("line %d: key %s is already defined as non-table", p.line, strings.Join(parts, "."))
			}
			p.explicitTables[nextPrefix] = true
			return child, nextPrefix, nil
		}
		switch v := existing.(type) {
		case map[string]any:
			if p.inlineTables[nextPrefix] {
				return nil, "", fmt.Errorf("line %d: cannot extend inline table %s", p.line, seg)
			}
			cur = v
			prefix = nextPrefix
		case []any:
			if !p.arrayTables[nextPrefix] || len(v) == 0 {
				return nil, "", fmt.Errorf("line %d: cannot index into non-table array %s", p.line, seg)
			}
			lastTbl, ok := v[len(v)-1].(map[string]any)
			if !ok {
				return nil, "", fmt.Errorf("line %d: array entry %s is not a table", p.line, seg)
			}
			cur = lastTbl
			prefix = fmt.Sprintf("%s[%d]", nextPrefix, len(v)-1)
		default:
			return nil, "", fmt.Errorf("line %d: key %s is not a table", p.line, seg)
		}
	}
	return cur, prefix, nil
}

func (p *tomlDocParser) openArrayTable(root map[string]any, parts []string) (map[string]any, string, error) {
	cur := root
	prefix := ""
	for i, seg := range parts {
		nextPrefix := joinKeyPath(prefix, seg)
		isLast := i == len(parts)-1
		if isLast {
			existing, exists := cur[seg]
			if !exists {
				elem := make(map[string]any)
				cur[seg] = []any{elem}
				p.arrayTables[nextPrefix] = true
				return elem, fmt.Sprintf("%s[0]", nextPrefix), nil
			}
			if !p.arrayTables[nextPrefix] {
				return nil, "", fmt.Errorf("line %d: cannot redefine %s as array of tables", p.line, strings.Join(parts, "."))
			}
			arr, ok := existing.([]any)
			if !ok {
				return nil, "", fmt.Errorf("line %d: %s is not an array of tables", p.line, strings.Join(parts, "."))
			}
			elem := make(map[string]any)
			arr = append(arr, elem)
			cur[seg] = arr
			return elem, fmt.Sprintf("%s[%d]", nextPrefix, len(arr)-1), nil
		}
		existing, exists := cur[seg]
		if !exists {
			child := make(map[string]any)
			cur[seg] = child
			cur = child
			prefix = nextPrefix
			continue
		}
		switch v := existing.(type) {
		case map[string]any:
			if p.inlineTables[nextPrefix] {
				return nil, "", fmt.Errorf("line %d: cannot extend inline table %s", p.line, seg)
			}
			cur = v
			prefix = nextPrefix
		case []any:
			if !p.arrayTables[nextPrefix] || len(v) == 0 {
				return nil, "", fmt.Errorf("line %d: cannot index into non-table array %s", p.line, seg)
			}
			lastTbl, ok := v[len(v)-1].(map[string]any)
			if !ok {
				return nil, "", fmt.Errorf("line %d: array entry %s is not a table", p.line, seg)
			}
			cur = lastTbl
			prefix = fmt.Sprintf("%s[%d]", nextPrefix, len(v)-1)
		default:
			return nil, "", fmt.Errorf("line %d: key %s is not a table", p.line, seg)
		}
	}
	return cur, prefix, nil
}

func (p *tomlDocParser) assignKey(tbl map[string]any, prefix string, parts []string, val any, isInline bool) error {
	cur := tbl
	curP := prefix
	for i := 0; i < len(parts)-1; i++ {
		seg := parts[i]
		nextP := joinKeyPath(curP, seg)
		existing, exists := cur[seg]
		if !exists {
			child := make(map[string]any)
			cur[seg] = child
			cur = child
			curP = nextP
			continue
		}
		if p.inlineTables[nextP] {
			return fmt.Errorf("line %d: cannot extend inline table %s", p.line, seg)
		}
		child, ok := existing.(map[string]any)
		if !ok {
			return fmt.Errorf("line %d: key %s is not a table", p.line, seg)
		}
		cur = child
		curP = nextP
	}
	leaf := parts[len(parts)-1]
	leafP := joinKeyPath(curP, leaf)
	if _, exists := cur[leaf]; exists {
		return fmt.Errorf("line %d: duplicate key %s", p.line, strings.Join(parts, "."))
	}
	cur[leaf] = val
	if isInline {
		p.inlineTables[leafP] = true
	}
	return nil
}

func (p *tomlDocParser) parseValue() (any, bool, error) {
	if p.eof() {
		return nil, false, fmt.Errorf("line %d: expected value", p.line)
	}
	switch p.src[p.pos] {
	case '"':
		if strings.HasPrefix(p.src[p.pos:], `"""`) {
			s, err := p.parseMultiBasicString()
			return s, false, err
		}
		s, err := p.parseBasicString()
		return s, false, err
	case '\'':
		if strings.HasPrefix(p.src[p.pos:], `'''`) {
			s, err := p.parseMultiLiteralString()
			return s, false, err
		}
		s, err := p.parseLiteralString()
		return s, false, err
	case '[':
		arr, err := p.parseArray()
		return arr, false, err
	case '{':
		tbl, err := p.parseInlineTable()
		return tbl, true, err
	default:
		v, err := p.parseScalar()
		return v, false, err
	}
}

func (p *tomlDocParser) parseBasicString() (string, error) {
	p.pos++ // skip opening '"'
	var b strings.Builder
	for !p.eof() {
		c := p.src[p.pos]
		if c == '"' {
			p.pos++
			return b.String(), nil
		}
		if c == '\n' || c == '\r' {
			return "", fmt.Errorf("line %d: unterminated basic string", p.line)
		}
		if (c < 0x20 && c != '\t') || c == 0x7f {
			return "", fmt.Errorf("line %d: unescaped control character in string", p.line)
		}
		if c != '\\' {
			b.WriteByte(c)
			p.pos++
			continue
		}
		if err := p.writeEscape(&b); err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("line %d: unterminated basic string", p.line)
}

func (p *tomlDocParser) parseMultiBasicString() (string, error) {
	p.pos += 3
	if !p.eof() && p.src[p.pos] == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
		p.pos += 2
		p.line++
	} else if !p.eof() && p.src[p.pos] == '\n' {
		p.pos++
		p.line++
	}
	var b strings.Builder
	for !p.eof() {
		if strings.HasPrefix(p.src[p.pos:], `"""`) {
			p.pos += 3
			return b.String(), nil
		}
		c := p.src[p.pos]
		if c == '\\' {
			if p.pos+1 < len(p.src) && (p.src[p.pos+1] == '\n' || p.src[p.pos+1] == '\r' || p.src[p.pos+1] == ' ' || p.src[p.pos+1] == '\t') {
				p.pos++
				for !p.eof() && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t' || p.src[p.pos] == '\r' || p.src[p.pos] == '\n') {
					if p.src[p.pos] == '\n' {
						p.line++
					}
					p.pos++
				}
				continue
			}
			if err := p.writeEscape(&b); err != nil {
				return "", err
			}
			continue
		}
		if c == '\n' {
			p.line++
		}
		b.WriteByte(c)
		p.pos++
	}
	return "", fmt.Errorf("line %d: unterminated multi-line basic string", p.line)
}

func (p *tomlDocParser) writeEscape(b *strings.Builder) error {
	p.pos++ // skip '\'
	if p.eof() {
		return fmt.Errorf("line %d: unterminated escape sequence", p.line)
	}
	esc := p.src[p.pos]
	p.pos++
	switch esc {
	case 'b':
		b.WriteByte('\b')
	case 't':
		b.WriteByte('\t')
	case 'n':
		b.WriteByte('\n')
	case 'f':
		b.WriteByte('\f')
	case 'r':
		b.WriteByte('\r')
	case '"':
		b.WriteByte('"')
	case '\\':
		b.WriteByte('\\')
	case 'u', 'U':
		n := 4
		if esc == 'U' {
			n = 8
		}
		if p.pos+n > len(p.src) {
			return fmt.Errorf("line %d: truncated unicode escape", p.line)
		}
		hexStr := p.src[p.pos : p.pos+n]
		p.pos += n
		val, err := strconv.ParseUint(hexStr, 16, 32)
		if err != nil {
			return fmt.Errorf("line %d: invalid unicode escape \\%c%s", p.line, esc, hexStr)
		}
		r := rune(val)
		if !utf8.ValidRune(r) {
			return fmt.Errorf("line %d: invalid unicode scalar \\%c%s", p.line, esc, hexStr)
		}
		b.WriteRune(r)
	default:
		return fmt.Errorf("line %d: invalid escape sequence \\%c", p.line, esc)
	}
	return nil
}

func (p *tomlDocParser) parseLiteralString() (string, error) {
	p.pos++ // skip opening '\''
	start := p.pos
	for !p.eof() {
		c := p.src[p.pos]
		if c == '\'' {
			s := p.src[start:p.pos]
			p.pos++
			return s, nil
		}
		if c == '\n' || c == '\r' {
			return "", fmt.Errorf("line %d: unterminated literal string", p.line)
		}
		if (c < 0x20 && c != '\t') || c == 0x7f {
			return "", fmt.Errorf("line %d: control character in literal string", p.line)
		}
		p.pos++
	}
	return "", fmt.Errorf("line %d: unterminated literal string", p.line)
}

func (p *tomlDocParser) parseMultiLiteralString() (string, error) {
	p.pos += 3
	if !p.eof() && p.src[p.pos] == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
		p.pos += 2
		p.line++
	} else if !p.eof() && p.src[p.pos] == '\n' {
		p.pos++
		p.line++
	}
	start := p.pos
	for !p.eof() {
		if strings.HasPrefix(p.src[p.pos:], `'''`) {
			s := p.src[start:p.pos]
			p.pos += 3
			return s, nil
		}
		if p.src[p.pos] == '\n' {
			p.line++
		}
		p.pos++
	}
	return "", fmt.Errorf("line %d: unterminated multi-line literal string", p.line)
}

func (p *tomlDocParser) parseArray() ([]any, error) {
	p.pos++ // skip '['
	items := make([]any, 0)
	for {
		p.skipWSAndComments()
		if p.eof() {
			return nil, fmt.Errorf("line %d: unterminated array", p.line)
		}
		if p.src[p.pos] == ']' {
			p.pos++
			return items, nil
		}
		val, _, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		items = append(items, val)
		p.skipWSAndComments()
		if p.eof() {
			return nil, fmt.Errorf("line %d: unterminated array", p.line)
		}
		if p.src[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.src[p.pos] == ']' {
			p.pos++
			return items, nil
		}
		return nil, fmt.Errorf("line %d: expected ',' or ']' in array", p.line)
	}
}

func (p *tomlDocParser) parseInlineTable() (map[string]any, error) {
	p.pos++ // skip '{'
	tbl := make(map[string]any)
	p.skipHoriz()
	if !p.eof() && p.src[p.pos] == '}' {
		p.pos++
		return tbl, nil
	}
	for {
		p.skipHoriz()
		if p.eof() || p.src[p.pos] == '\n' || p.src[p.pos] == '\r' {
			return nil, fmt.Errorf("line %d: unterminated inline table", p.line)
		}
		parts, err := p.parseDottedKey()
		if err != nil {
			return nil, err
		}
		p.skipHoriz()
		if p.eof() || p.src[p.pos] != '=' {
			return nil, fmt.Errorf("line %d: expected '=' in inline table", p.line)
		}
		p.pos++
		p.skipHoriz()
		val, _, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		if err := assignInline(tbl, parts, val, p.line); err != nil {
			return nil, err
		}
		p.skipHoriz()
		if p.eof() {
			return nil, fmt.Errorf("line %d: unterminated inline table", p.line)
		}
		if p.src[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.src[p.pos] == '}' {
			p.pos++
			return tbl, nil
		}
		return nil, fmt.Errorf("line %d: expected ',' or '}' in inline table", p.line)
	}
}

func assignInline(tbl map[string]any, parts []string, val any, line int) error {
	cur := tbl
	for i := 0; i < len(parts)-1; i++ {
		seg := parts[i]
		existing, exists := cur[seg]
		if !exists {
			child := make(map[string]any)
			cur[seg] = child
			cur = child
			continue
		}
		child, ok := existing.(map[string]any)
		if !ok {
			return fmt.Errorf("line %d: duplicate key %s in inline table", line, seg)
		}
		cur = child
	}
	leaf := parts[len(parts)-1]
	if _, exists := cur[leaf]; exists {
		return fmt.Errorf("line %d: duplicate key %s in inline table", line, strings.Join(parts, "."))
	}
	cur[leaf] = val
	return nil
}

func (p *tomlDocParser) parseScalar() (any, error) {
	start := p.pos
	for !p.eof() {
		c := p.src[p.pos]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '#' || c == ',' || c == ']' || c == '}' {
			break
		}
		p.pos++
	}
	tok := p.src[start:p.pos]
	if tok == "" {
		return nil, fmt.Errorf("line %d: expected scalar value", p.line)
	}
	switch tok {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "inf", "+inf":
		return math.Inf(1), nil
	case "-inf":
		return math.Inf(-1), nil
	case "nan", "+nan", "-nan":
		return math.NaN(), nil
	}
	if strings.ContainsAny(tok, ".eE") && !strings.HasPrefix(tok, "0x") && !strings.HasPrefix(tok, "0X") {
		if strings.HasPrefix(tok, "_") || strings.HasSuffix(tok, "_") || strings.Contains(tok, "__") {
			return nil, fmt.Errorf("line %d: invalid float %q", p.line, tok)
		}
		clean := strings.ReplaceAll(tok, "_", "")
		f, err := strconv.ParseFloat(clean, 64)
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid value %q", p.line, tok)
		}
		return f, nil
	}
	if strings.HasPrefix(tok, "_") || strings.HasSuffix(tok, "_") || strings.Contains(tok, "__") {
		return nil, fmt.Errorf("line %d: invalid integer %q", p.line, tok)
	}
	clean := strings.ReplaceAll(tok, "_", "")
	n, err := strconv.ParseInt(clean, 0, 64)
	if err != nil {
		return nil, fmt.Errorf("line %d: invalid value %q", p.line, tok)
	}
	return n, nil
}
