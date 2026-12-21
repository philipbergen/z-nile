// Package znguards implements z-nile's six native Go guard and meta checks (c0720), reading the retained
// z-nile/tests/lib/*.luau rule files directly as the single source of truth with zero Lune invocations.
package znguards

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// renamedMapFiles lists the compaction map locations checked by z-nile/tests/lib/renamed.luau.
var renamedMapFiles = []string{
	".trackers/compaction.txt",
	"z-nile/compaction.txt",
	"tracker/compaction.txt",
}

var compactionLineRe = regexp.MustCompile(`^([fdcR]\d{4}) ([fdcR]\d{4})$`)

// ParseRenamedMap parses a compaction.txt text into oldID -> newID, failing closed on malformed entries.
func ParseRenamedMap(file, text string) (map[string]string, error) {
	out := make(map[string]string)
	seenNew := make(map[string]bool)
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := compactionLineRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("%s:%d: malformed compaction map line %q", file, i+1, line)
		}
		oldID, newID := m[1], m[2]
		if oldID[0] != newID[0] {
			return nil, fmt.Errorf("%s:%d: compaction map kind mismatch %s -> %s", file, i+1, oldID, newID)
		}
		if _, dup := out[oldID]; dup {
			return nil, fmt.Errorf("%s:%d: duplicate old id %s in compaction map", file, i+1, oldID)
		}
		if seenNew[newID] {
			return nil, fmt.Errorf("%s:%d: duplicate new id %s in compaction map", file, i+1, newID)
		}
		out[oldID] = newID
		seenNew[newID] = true
	}
	return out, nil
}

// LoadRenamedMap loads compaction.txt from repoRoot using the same search order as renamed.luau.
func LoadRenamedMap(repoRoot string) (map[string]string, error) {
	for _, rel := range renamedMapFiles {
		p := filepath.Join(repoRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(p)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		return ParseRenamedMap(rel, string(raw))
	}
	return map[string]string{}, nil
}

// --- Lexer ---

type tokKind int

const (
	tokEOF tokKind = iota
	tokIdent
	tokString
	tokInterp // backtick string containing optional {ident} placeholders
	tokBool
	tokNil
	tokLParen
	tokRParen
	tokLBrace
	tokRBrace
	tokLBracket
	tokRBracket
	tokEq
	tokNeq
	tokComma
	tokSemi
	tokDot
	tokDotDot
	tokColon
	tokColonColon
	tokOther
)

type luaToken struct {
	kind tokKind
	val  string
	line int
}

func lexLuau(file, src string) ([]luaToken, error) {
	var toks []luaToken
	line := 1
	i := 0
	n := len(src)

	readLongBracket := func(start int) (string, int, bool, error) {
		j := start + 1
		eqCount := 0
		for j < n && src[j] == '=' {
			eqCount++
			j++
		}
		if j >= n || src[j] != '[' {
			return "", 0, false, nil
		}
		j++ // skip second '['
		startLine := line
		if j < n && src[j] == '\n' {
			line++
			j++
		}
		closing := "]" + strings.Repeat("=", eqCount) + "]"
		idx := strings.Index(src[j:], closing)
		if idx < 0 {
			return "", 0, true, fmt.Errorf("%s:%d: unclosed long bracket", file, startLine)
		}
		content := src[j : j+idx]
		line += strings.Count(content, "\n")
		return content, j + idx + len(closing), true, nil
	}

	readQuoted := func(quote byte) (string, error) {
		startLine := line
		i++ // skip opening quote
		var b strings.Builder
		for i < n {
			c := src[i]
			if c == '\\' {
				i++
				if i >= n {
					return "", fmt.Errorf("%s:%d: unclosed escape in string literal", file, startLine)
				}
				switch src[i] {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				case 'r':
					b.WriteByte('\r')
				case '\\':
					b.WriteByte('\\')
				case '"':
					b.WriteByte('"')
				case '\'':
					b.WriteByte('\'')
				case '`':
					b.WriteByte('`')
				case '{':
					b.WriteByte('{')
				case '0':
					b.WriteByte(0)
				case 'a':
					b.WriteByte('\a')
				case 'b':
					b.WriteByte('\b')
				case 'f':
					b.WriteByte('\f')
				case 'v':
					b.WriteByte('\v')
				case '\n':
					b.WriteByte('\n')
					line++
				default:
					return "", fmt.Errorf("%s:%d: unsupported string escape \\%c", file, line, src[i])
				}
				i++
				continue
			}
			if c == quote {
				i++
				return b.String(), nil
			}
			if c == '\n' {
				return "", fmt.Errorf("%s:%d: unclosed string literal", file, startLine)
			}
			b.WriteByte(c)
			i++
		}
		return "", fmt.Errorf("%s:%d: unclosed string literal", file, startLine)
	}

	for i < n {
		c := src[i]
		if c == '\n' {
			line++
			i++
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v' {
			i++
			continue
		}
		// Comments
		if c == '-' && i+1 < n && src[i+1] == '-' {
			i += 2
			if i < n && src[i] == '[' {
				if _, next, ok, err := readLongBracket(i); err != nil {
					return nil, err
				} else if ok {
					i = next
					continue
				}
			}
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		// Long bracket strings
		if c == '[' {
			if content, next, ok, err := readLongBracket(i); err != nil {
				return nil, err
			} else if ok {
				toks = append(toks, luaToken{kind: tokString, val: content, line: line})
				i = next
				continue
			}
		}
		// Quoted strings
		if c == '"' || c == '\'' {
			ln := line
			s, err := readQuoted(c)
			if err != nil {
				return nil, err
			}
			toks = append(toks, luaToken{kind: tokString, val: s, line: ln})
			continue
		}
		// Backtick interpolated strings
		if c == '`' {
			ln := line
			i++
			var b strings.Builder
			closed := false
			for i < n {
				ch := src[i]
				if ch == '\\' {
					i++
					if i >= n {
						return nil, fmt.Errorf("%s:%d: unclosed escape in interpolated string", file, ln)
					}
					switch src[i] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					case '\\':
						b.WriteByte('\\')
					case '`':
						b.WriteByte('`')
					case '{':
						b.WriteByte('\\')
						b.WriteByte('{')
					default:
						b.WriteByte(src[i])
					}
					i++
					continue
				}
				if ch == '`' {
					i++
					closed = true
					break
				}
				if ch == '\n' {
					return nil, fmt.Errorf("%s:%d: unclosed interpolated string", file, ln)
				}
				b.WriteByte(ch)
				i++
			}
			if !closed {
				return nil, fmt.Errorf("%s:%d: unclosed interpolated string", file, ln)
			}
			toks = append(toks, luaToken{kind: tokInterp, val: b.String(), line: ln})
			continue
		}
		// Two-char punctuation
		if i+1 < n {
			two := src[i : i+2]
			switch two {
			case "..":
				toks = append(toks, luaToken{kind: tokDotDot, val: "..", line: line})
				i += 2
				continue
			case "::":
				toks = append(toks, luaToken{kind: tokColonColon, val: "::", line: line})
				i += 2
				continue
			case "~=":
				toks = append(toks, luaToken{kind: tokNeq, val: "~=", line: line})
				i += 2
				continue
			}
		}
		switch c {
		case '(':
			toks = append(toks, luaToken{kind: tokLParen, val: "(", line: line})
			i++
		case ')':
			toks = append(toks, luaToken{kind: tokRParen, val: ")", line: line})
			i++
		case '{':
			toks = append(toks, luaToken{kind: tokLBrace, val: "{", line: line})
			i++
		case '}':
			toks = append(toks, luaToken{kind: tokRBrace, val: "}", line: line})
			i++
		case '[':
			toks = append(toks, luaToken{kind: tokLBracket, val: "[", line: line})
			i++
		case ']':
			toks = append(toks, luaToken{kind: tokRBracket, val: "]", line: line})
			i++
		case '=':
			if i+1 < n && src[i+1] == '=' {
				toks = append(toks, luaToken{kind: tokOther, val: "==", line: line})
				i += 2
			} else {
				toks = append(toks, luaToken{kind: tokEq, val: "=", line: line})
				i++
			}
		case ',':
			toks = append(toks, luaToken{kind: tokComma, val: ",", line: line})
			i++
		case ';':
			toks = append(toks, luaToken{kind: tokSemi, val: ";", line: line})
			i++
		case '.':
			toks = append(toks, luaToken{kind: tokDot, val: ".", line: line})
			i++
		case ':':
			toks = append(toks, luaToken{kind: tokColon, val: ":", line: line})
			i++
		default:
			if isIdentStart(c) {
				start := i
				for i < n && isIdentPart(src[i]) {
					i++
				}
				w := src[start:i]
				switch w {
				case "true", "false":
					toks = append(toks, luaToken{kind: tokBool, val: w, line: line})
				case "nil":
					toks = append(toks, luaToken{kind: tokNil, val: w, line: line})
				default:
					toks = append(toks, luaToken{kind: tokIdent, val: w, line: line})
				}
			} else if c >= '0' && c <= '9' {
				start := i
				for i < n && ((src[i] >= '0' && src[i] <= '9') || src[i] == '.') {
					i++
				}
				toks = append(toks, luaToken{kind: tokOther, val: src[start:i], line: line})
			} else {
				toks = append(toks, luaToken{kind: tokOther, val: string(c), line: line})
				i++
			}
		}
	}
	toks = append(toks, luaToken{kind: tokEOF, line: line})
	return toks, nil
}

func isIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

// --- Value model & parser ---

type luaVal struct {
	kind    string // "string", "bool", "nil", "list", "map"
	str     string
	b       bool
	list    []luaVal
	entries map[string]luaVal
	keys    []string
}

type luaParser struct {
	file    string
	toks    []luaToken
	pos     int
	renamed map[string]string
	locals  map[string]luaVal
	fields  map[string]luaVal // "<mod>.<FIELD>" -> value
	modName string
}

func newLuaParser(file, src string, renamed map[string]string) (*luaParser, error) {
	toks, err := lexLuau(file, src)
	if err != nil {
		return nil, err
	}
	if renamed == nil {
		renamed = map[string]string{}
	}
	return &luaParser{
		file:    file,
		toks:    toks,
		renamed: renamed,
		locals:  make(map[string]luaVal),
		fields:  make(map[string]luaVal),
	}, nil
}

func (p *luaParser) peek() luaToken {
	if p.pos >= len(p.toks) {
		return luaToken{kind: tokEOF}
	}
	return p.toks[p.pos]
}

func (p *luaParser) peekAt(offset int) luaToken {
	idx := p.pos + offset
	if idx < 0 || idx >= len(p.toks) {
		return luaToken{kind: tokEOF}
	}
	return p.toks[idx]
}

func (p *luaParser) next() luaToken {
	t := p.peek()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return t
}

func (p *luaParser) errf(line int, format string, args ...any) error {
	return fmt.Errorf("%s:%d: %s", p.file, line, fmt.Sprintf(format, args...))
}

func (p *luaParser) skipTypeCast() error {
	if p.peek().kind != tokColonColon {
		return nil
	}
	p.next() // skip ::
	return p.skipTypeExpr()
}

func (p *luaParser) skipTypeExpr() error {
	tok := p.peek()
	depthBrace, depthParen, depthBracket := 0, 0, 0
	for p.peek().kind != tokEOF {
		t := p.peek()
		if depthBrace == 0 && depthParen == 0 && depthBracket == 0 {
			if t.kind == tokEq || t.kind == tokComma || t.kind == tokSemi ||
				t.kind == tokRBrace || t.kind == tokRBracket || t.kind == tokRParen {
				break
			}
			if t.kind == tokIdent && (t.val == "local" || t.val == "return" || t.val == "function" ||
				t.val == "for" || t.val == "if" || t.val == "end" || t.val == "export" || t.val == "do") {
				break
			}
			// Another module field assignment after a type cast.
			if p.modName != "" && t.kind == tokIdent && t.val == p.modName && p.peekAt(1).kind == tokDot {
				break
			}
			// Next top-level variable assignment or indexed assignment (e.g., ALLOWED[...]=).
			if t.kind == tokIdent && (p.peekAt(1).kind == tokEq || p.peekAt(1).kind == tokLBracket || p.peekAt(1).kind == tokDot) {
				if p.peekAt(1).kind != tokDot || (p.peekAt(2).kind == tokIdent && p.peekAt(3).kind == tokEq) {
					break
				}
			}
		}
		switch t.kind {
		case tokLBrace:
			depthBrace++
		case tokRBrace:
			depthBrace--
		case tokLParen:
			depthParen++
		case tokRParen:
			depthParen--
		case tokLBracket:
			depthBracket++
		case tokRBracket:
			depthBracket--
		}
		p.next()
	}
	if depthBrace != 0 || depthParen != 0 || depthBracket != 0 {
		return p.errf(tok.line, "unclosed delimiter in type annotation")
	}
	return nil
}

func (p *luaParser) interpolate(line int, tmpl string) (string, error) {
	var b strings.Builder
	i := 0
	for i < len(tmpl) {
		if tmpl[i] == '\\' && i+1 < len(tmpl) && tmpl[i+1] == '{' {
			b.WriteByte('{')
			i += 2
			continue
		}
		if tmpl[i] == '{' {
			end := strings.IndexByte(tmpl[i+1:], '}')
			if end < 0 {
				return "", p.errf(line, "unclosed { in interpolated string")
			}
			name := strings.TrimSpace(tmpl[i+1 : i+1+end])
			v, ok := p.locals[name]
			if !ok || v.kind != "string" {
				return "", p.errf(line, "unknown or non-string interpolation variable %q", name)
			}
			b.WriteString(v.str)
			i = i + 1 + end + 1
			continue
		}
		b.WriteByte(tmpl[i])
		i++
	}
	return b.String(), nil
}

func (p *luaParser) parseExpr() (luaVal, error) {
	val, err := p.parseAtom()
	if err != nil {
		return luaVal{}, err
	}
	for p.peek().kind == tokDotDot {
		op := p.next()
		rhs, err := p.parseAtom()
		if err != nil {
			return luaVal{}, err
		}
		if val.kind != "string" || rhs.kind != "string" {
			return luaVal{}, p.errf(op.line, "concatenation requires strings, got %s and %s", val.kind, rhs.kind)
		}
		val = luaVal{kind: "string", str: val.str + rhs.str}
	}
	if err := p.skipTypeCast(); err != nil {
		return luaVal{}, err
	}
	return val, nil
}

func (p *luaParser) parseAtom() (luaVal, error) {
	t := p.peek()
	switch t.kind {
	case tokString:
		p.next()
		return luaVal{kind: "string", str: t.val}, nil
	case tokInterp:
		p.next()
		s, err := p.interpolate(t.line, t.val)
		if err != nil {
			return luaVal{}, err
		}
		return luaVal{kind: "string", str: s}, nil
	case tokBool:
		p.next()
		return luaVal{kind: "bool", b: t.val == "true"}, nil
	case tokNil:
		p.next()
		return luaVal{kind: "nil"}, nil
	case tokLBrace:
		return p.parseTable()
	case tokIdent:
		// renamed.id("<id>")
		if t.val == "renamed" && p.peekAt(1).kind == tokDot && p.peekAt(2).kind == tokIdent && p.peekAt(2).val == "id" {
			p.next() // renamed
			p.next() // .
			p.next() // id
			if p.peek().kind != tokLParen {
				return luaVal{}, p.errf(t.line, "expected '(' after renamed.id")
			}
			p.next()
			arg, err := p.parseExpr()
			if err != nil {
				return luaVal{}, err
			}
			if arg.kind != "string" {
				return luaVal{}, p.errf(t.line, "renamed.id expects string argument")
			}
			if p.peek().kind != tokRParen {
				return luaVal{}, p.errf(t.line, "expected ')' after renamed.id argument")
			}
			p.next()
			mapped := arg.str
			if m, ok := p.renamed[arg.str]; ok {
				mapped = m
			}
			return luaVal{kind: "string", str: mapped}, nil
		}
		p.next()
		if v, ok := p.locals[t.val]; ok {
			return v, nil
		}
		return luaVal{}, p.errf(t.line, "unrecognized identifier or expression %q", t.val)
	default:
		return luaVal{}, p.errf(t.line, "unexpected token %q in expression", t.val)
	}
}

func (p *luaParser) parseTable() (luaVal, error) {
	open := p.next() // {
	if open.kind != tokLBrace {
		return luaVal{}, p.errf(open.line, "expected '{', got %q", open.val)
	}
	res := luaVal{
		kind:    "map",
		entries: make(map[string]luaVal),
	}
	hasMap := false
	hasList := false

	for p.peek().kind != tokRBrace {
		if p.peek().kind == tokEOF {
			return luaVal{}, p.errf(open.line, "unclosed table literal")
		}
		tok := p.peek()
		if tok.kind == tokLBracket {
			// [expr] = val
			hasMap = true
			if hasList {
				return luaVal{}, p.errf(tok.line, "cannot mix list and map entries in table literal")
			}
			p.next() // [
			keyVal, err := p.parseExpr()
			if err != nil {
				return luaVal{}, err
			}
			if keyVal.kind != "string" {
				return luaVal{}, p.errf(tok.line, "table key expression must be a string, got %s", keyVal.kind)
			}
			if p.peek().kind != tokRBracket {
				return luaVal{}, p.errf(p.peek().line, "expected ']' after table key")
			}
			p.next() // ]
			if p.peek().kind != tokEq {
				return luaVal{}, p.errf(p.peek().line, "expected '=' after table key")
			}
			p.next() // =
			v, err := p.parseExpr()
			if err != nil {
				return luaVal{}, err
			}
			if _, dup := res.entries[keyVal.str]; dup {
				return luaVal{}, p.errf(tok.line, "duplicate table key %q", keyVal.str)
			}
			res.entries[keyVal.str] = v
			res.keys = append(res.keys, keyVal.str)
		} else if tok.kind == tokIdent && p.peekAt(1).kind == tokEq {
			// key = val
			hasMap = true
			if hasList {
				return luaVal{}, p.errf(tok.line, "cannot mix list and map entries in table literal")
			}
			key := p.next().val
			p.next() // =
			v, err := p.parseExpr()
			if err != nil {
				return luaVal{}, err
			}
			if _, dup := res.entries[key]; dup {
				return luaVal{}, p.errf(tok.line, "duplicate table key %q", key)
			}
			res.entries[key] = v
			res.keys = append(res.keys, key)
		} else {
			// positional list value
			hasList = true
			if hasMap {
				return luaVal{}, p.errf(tok.line, "cannot mix map and list entries in table literal")
			}
			v, err := p.parseExpr()
			if err != nil {
				return luaVal{}, err
			}
			res.list = append(res.list, v)
		}
		if p.peek().kind == tokComma || p.peek().kind == tokSemi {
			p.next()
		} else if p.peek().kind != tokRBrace {
			return luaVal{}, p.errf(p.peek().line, "expected ',' or '}' in table literal, got %q", p.peek().val)
		}
	}
	p.next() // }
	if hasList && !hasMap {
		res.kind = "list"
	}
	return res, nil
}

func (p *luaParser) skipBlockExact() error {
	start := p.peek()
	var stack []string
	// Push opening keyword
	switch start.val {
	case "function", "if", "for", "while", "do", "repeat":
		stack = append(stack, start.val)
		p.next()
	default:
		return p.errf(start.line, "expected block keyword, got %q", start.val)
	}
	for len(stack) > 0 {
		if p.peek().kind == tokEOF {
			return p.errf(start.line, "unclosed %s block", stack[len(stack)-1])
		}
		t := p.next()
		if t.kind != tokIdent {
			continue
		}
		switch t.val {
		case "function":
			stack = append(stack, "function")
		case "if":
			// Luau if-expressions (`if cond then a else b`) do not have a matching `end`.
			// At statement level inside a skipped block, distinguish by checking whether it's preceded
			// by an operator/delimiter that introduces an expression.
			prev := p.peekAt(-2)
			if isExprIntroducer(prev) {
				continue
			}
			stack = append(stack, "if")
		case "for", "while":
			stack = append(stack, t.val)
		case "repeat":
			stack = append(stack, "repeat")
		case "do":
			top := stack[len(stack)-1]
			if top == "for" || top == "while" {
				// pairs with that for/while
			} else {
				stack = append(stack, "do")
			}
		case "until":
			if stack[len(stack)-1] == "repeat" {
				stack = stack[:len(stack)-1]
			}
		case "end":
			stack = stack[:len(stack)-1]
		}
	}
	return nil
}

func isExprIntroducer(t luaToken) bool {
	switch t.kind {
	case tokEq, tokLParen, tokComma, tokLBrace, tokLBracket, tokColon, tokDotDot:
		return true
	case tokIdent:
		return t.val == "return" || t.val == "and" || t.val == "or" || t.val == "not"
	default:
		return false
	}
}

// parseForLoop parses:
//  1. `for _, var in { ... } do <body of ALLOWED[k] = v or nested for> end`
//  2. `for k in table.clone(ALLOWED) do if k ~= '...' and ... then ALLOWED[k] = nil end end`
func (p *luaParser) parseForLoop(ruleTables map[string]bool) error {
	forTok := p.next() // for
	if p.peek().kind == tokIdent && p.peekAt(1).kind == tokIdent && p.peekAt(1).val == "in" &&
		p.peekAt(2).kind == tokIdent && p.peekAt(2).val == "table" &&
		p.peekAt(3).kind == tokDot && p.peekAt(4).kind == tokIdent && p.peekAt(4).val == "clone" {
		return p.parseCloneFilterLoop(forTok.line, ruleTables)
	}
	// Check if this is `for _, var in { ... } do`
	if p.peek().kind == tokIdent && p.peek().val == "_" && p.peekAt(1).kind == tokComma && p.peekAt(2).kind == tokIdent && p.peekAt(3).kind == tokIdent && p.peekAt(3).val == "in" {
		p.next() // _
		p.next() // ,
		varName := p.next().val
		p.next() // in
		if p.peek().kind != tokLBrace {
			// Allow only the explicit `for _, r in projects.roots(...) do <mod>.SKIP[r] = true end` helper loop.
			if p.isProjectsRootsSkipLoop(varName) {
				return p.skipToMatchingEnd(forTok.line)
			}
			return p.skipUnrecognizedForLoop(forTok.line, ruleTables)
		}
		listVal, err := p.parseTable()
		if err != nil {
			return err
		}
		if listVal.kind != "list" && !(listVal.kind == "map" && len(listVal.entries) == 0) {
			return p.errf(forTok.line, "for loop expects list literal")
		}
		if p.peek().kind != tokIdent || p.peek().val != "do" {
			return p.errf(p.peek().line, "expected 'do' in for loop")
		}
		p.next() // do
		// Non-rule helper loop (e.g., scanners.luau populating scanners.ALPHABET with table.insert).
		if p.peek().kind == tokIdent && p.peek().val == "table" &&
			p.peekAt(1).kind == tokDot && p.peekAt(2).kind == tokIdent && p.peekAt(2).val == "insert" &&
			p.peekAt(3).kind == tokLParen {
			target := p.peekAt(4)
			if target.kind == tokIdent && target.val == p.modName &&
				p.peekAt(5).kind == tokDot && p.peekAt(6).kind == tokIdent && !ruleTables[p.peekAt(6).val] {
				return p.skipToMatchingEnd(forTok.line)
			}
		}
		bodyStart := p.pos
		for _, item := range listVal.list {
			p.pos = bodyStart
			prev, hadPrev := p.locals[varName]
			p.locals[varName] = item
			if err := p.parseForBody(ruleTables); err != nil {
				return err
			}
			if hadPrev {
				p.locals[varName] = prev
			} else {
				delete(p.locals, varName)
			}
		}
		if len(listVal.list) == 0 {
			p.pos = bodyStart
			if err := p.skipToMatchingEnd(forTok.line); err != nil {
				return err
			}
		}
		return nil
	}
	return p.skipUnrecognizedForLoop(forTok.line, ruleTables)
}

var knownRuleTableNames = map[string]bool{
	"ALLOWED":       true,
	"NAMES":         true,
	"EXEMPT":        true,
	"EXEMPT_DIRS":   true,
	"EXTERNAL_DIRS": true,
	"TOP_FILES":     true,
	"ROOTS":         true,
	"SKIP":          true,
	"CASES":         true,
	"ALIASES":       true,
}

func (p *luaParser) isProjectsRootsSkipLoop(varName string) bool {
	save := p.pos
	defer func() { p.pos = save }()
	if p.peek().kind != tokIdent || p.peek().val != "projects" ||
		p.peekAt(1).kind != tokDot || p.peekAt(2).kind != tokIdent || p.peekAt(2).val != "roots" ||
		p.peekAt(3).kind != tokLParen {
		return false
	}
	p.pos += 3
	// Skip matched parentheses of projects.roots(...).
	depth := 0
	for p.peek().kind != tokEOF {
		t := p.next()
		if t.kind == tokLParen {
			depth++
		} else if t.kind == tokRParen {
			depth--
			if depth == 0 {
				break
			}
		}
	}
	if depth != 0 || p.peek().kind != tokIdent || p.peek().val != "do" {
		return false
	}
	p.next() // do
	// Match `<mod>.SKIP[<varName>] = true end`
	return p.peek().kind == tokIdent && p.peek().val == p.modName &&
		p.peekAt(1).kind == tokDot &&
		p.peekAt(2).kind == tokIdent && p.peekAt(2).val == "SKIP" &&
		p.peekAt(3).kind == tokLBracket &&
		p.peekAt(4).kind == tokIdent && p.peekAt(4).val == varName &&
		p.peekAt(5).kind == tokRBracket &&
		p.peekAt(6).kind == tokEq &&
		p.peekAt(7).kind == tokBool && p.peekAt(7).val == "true" &&
		p.peekAt(8).kind == tokIdent && p.peekAt(8).val == "end"
}

func (p *luaParser) skipUnrecognizedForLoop(startLine int, ruleTables map[string]bool) error {
	start := p.pos
	if err := p.skipToMatchingEnd(startLine); err != nil {
		return err
	}
	for i := start; i < p.pos; i++ {
		tok := p.toks[i]
		if tok.kind == tokIdent && (ruleTables[tok.val] || knownRuleTableNames[tok.val]) {
			return p.errf(startLine, "unsupported for loop references rule table %q", tok.val)
		}
	}
	return nil
}

func (p *luaParser) skipToMatchingEnd(startLine int) error {
	var stack []string
	stack = append(stack, "for")
	for len(stack) > 0 {
		if p.peek().kind == tokEOF {
			return p.errf(startLine, "unclosed for loop")
		}
		t := p.next()
		if t.kind != tokIdent {
			continue
		}
		switch t.val {
		case "function", "for", "while", "repeat":
			stack = append(stack, t.val)
		case "if":
			if !isExprIntroducer(p.peekAt(-2)) {
				stack = append(stack, "if")
			}
		case "do":
			top := stack[len(stack)-1]
			if top != "for" && top != "while" {
				stack = append(stack, "do")
			}
		case "until":
			if stack[len(stack)-1] == "repeat" {
				stack = stack[:len(stack)-1]
			}
		case "end":
			stack = stack[:len(stack)-1]
		}
	}
	return nil
}

func (p *luaParser) parseForBody(ruleTables map[string]bool) error {
	for p.peek().kind != tokEOF {
		if p.peek().kind == tokIdent && p.peek().val == "end" {
			p.next()
			return nil
		}
		if p.peek().kind == tokIdent && p.peek().val == "for" {
			if err := p.parseForLoop(ruleTables); err != nil {
				return err
			}
			continue
		}
		if p.peek().kind == tokIdent && ruleTables[p.peek().val] && p.peekAt(1).kind == tokLBracket {
			if err := p.parseIndexedAssign(ruleTables); err != nil {
				return err
			}
			continue
		}
		return p.errf(p.peek().line, "unexpected token %q in for loop body", p.peek().val)
	}
	return p.errf(p.peek().line, "unclosed for loop body")
}

// parseCloneFilterLoop supports c0613's exact fixture filter:
// `for k in table.clone(ALLOWED) do if k ~= 'a' and k ~= 'b' then ALLOWED[k] = nil end end`
func (p *luaParser) parseCloneFilterLoop(line int, ruleTables map[string]bool) error {
	keyVar := p.next().val // k
	p.next()               // in
	p.next()               // table
	p.next()               // .
	p.next()               // clone
	if p.peek().kind != tokLParen {
		return p.errf(line, "expected '(' after table.clone")
	}
	p.next()
	tblTok := p.next()
	if tblTok.kind != tokIdent || !ruleTables[tblTok.val] {
		return p.errf(tblTok.line, "table.clone filter expects a rule table")
	}
	if p.peek().kind != tokRParen {
		return p.errf(p.peek().line, "expected ')' after table.clone(%s)", tblTok.val)
	}
	p.next()
	if p.peek().kind != tokIdent || p.peek().val != "do" {
		return p.errf(p.peek().line, "expected 'do' in table.clone loop")
	}
	p.next()
	if p.peek().kind != tokIdent || p.peek().val != "if" {
		return p.errf(p.peek().line, "expected 'if' in table.clone loop")
	}
	p.next()
	keep := make(map[string]bool)
	for {
		if p.peek().kind != tokIdent || p.peek().val != keyVar {
			return p.errf(p.peek().line, "expected %s in table.clone filter condition", keyVar)
		}
		p.next()
		if p.peek().kind != tokNeq {
			return p.errf(p.peek().line, "expected '~=' in table.clone filter condition")
		}
		p.next()
		val, err := p.parseExpr()
		if err != nil || val.kind != "string" {
			return p.errf(line, "expected string literal in table.clone filter")
		}
		keep[val.str] = true
		if p.peek().kind == tokIdent && p.peek().val == "and" {
			p.next()
			continue
		}
		break
	}
	if p.peek().kind != tokIdent || p.peek().val != "then" {
		return p.errf(p.peek().line, "expected 'then' in table.clone filter")
	}
	p.next()
	// Expect `<tbl>[<keyVar>] = nil end end`
	target := p.next()
	if target.kind != tokIdent || target.val != tblTok.val || p.peek().kind != tokLBracket {
		return p.errf(target.line, "expected %s[%s] = nil in table.clone filter", tblTok.val, keyVar)
	}
	p.next()
	idx := p.next()
	if idx.kind != tokIdent || idx.val != keyVar || p.peek().kind != tokRBracket {
		return p.errf(idx.line, "expected %s[%s] = nil in table.clone filter", tblTok.val, keyVar)
	}
	p.next()
	if p.peek().kind != tokEq {
		return p.errf(p.peek().line, "expected '=' in table.clone filter")
	}
	p.next()
	if p.peek().kind != tokNil {
		return p.errf(p.peek().line, "expected 'nil' in table.clone filter")
	}
	p.next()
	for _, want := range []string{"end", "end"} {
		if p.peek().kind != tokIdent || p.peek().val != want {
			return p.errf(p.peek().line, "expected %q closing table.clone filter", want)
		}
		p.next()
	}
	tbl := p.locals[tblTok.val]
	if tbl.kind == "map" {
		filtered := make(map[string]luaVal)
		var keys []string
		for _, k := range tbl.keys {
			if keep[k] {
				filtered[k] = tbl.entries[k]
				keys = append(keys, k)
			}
		}
		tbl.entries = filtered
		tbl.keys = keys
		p.locals[tblTok.val] = tbl
		if p.modName != "" {
			if _, ok := p.fields[p.modName+"."+tblTok.val]; ok {
				p.fields[p.modName+"."+tblTok.val] = tbl
			}
		}
	}
	return nil
}

func (p *luaParser) parseIndexedAssign(ruleTables map[string]bool) error {
	nameTok := p.next()
	if p.peek().kind != tokLBracket {
		return p.errf(nameTok.line, "expected '[' after %s", nameTok.val)
	}
	p.next()
	keyVal, err := p.parseExpr()
	if err != nil {
		return err
	}
	if keyVal.kind != "string" {
		return p.errf(nameTok.line, "index key for %s must be a string", nameTok.val)
	}
	if p.peek().kind != tokRBracket {
		return p.errf(p.peek().line, "expected ']' after index key")
	}
	p.next()
	if p.peek().kind != tokEq {
		return p.errf(p.peek().line, "expected '=' after %s[%q]", nameTok.val, keyVal.str)
	}
	p.next()
	val, err := p.parseExpr()
	if err != nil {
		return err
	}
	if !ruleTables[nameTok.val] {
		return nil
	}
	tbl, ok := p.locals[nameTok.val]
	if !ok || tbl.kind != "map" {
		return p.errf(nameTok.line, "rule table %s is not initialized as a map", nameTok.val)
	}
	if val.kind == "nil" {
		delete(tbl.entries, keyVal.str)
		p.locals[nameTok.val] = tbl
		return nil
	}
	if _, dup := tbl.entries[keyVal.str]; dup {
		return p.errf(nameTok.line, "duplicate key %q assigned to %s", keyVal.str, nameTok.val)
	}
	tbl.entries[keyVal.str] = val
	tbl.keys = append(tbl.keys, keyVal.str)
	p.locals[nameTok.val] = tbl
	return nil
}

// skipUnknownLocalRHS skips the RHS of a non-rule local (like `require(...)`, `projects.load(...)`, `string.match(...)`).
func (p *luaParser) isSkippableHelperExpr() bool {
	t := p.peek()
	if t.kind != tokIdent {
		return false
	}
	if t.val == "require" || t.val == "projects" || t.val == "string" || t.val == "debug" ||
		t.val == "cachepaths" || t.val == "loops" || t.val == "fencerules" || t.val == "scanners" ||
		t.val == "hostile" || t.val == "table" || t.val == "fs" {
		return true
	}
	return false
}

func (p *luaParser) skipSimpleStmt() {
	startLine := p.peek().line
	depth := 0
	for p.peek().kind != tokEOF {
		t := p.peek()
		if depth == 0 && t.line > startLine {
			// Stop at a new statement starter on a later line.
			if t.kind == tokIdent && (t.val == "local" || t.val == "function" || t.val == "export" ||
				t.val == "for" || t.val == "return" || t.val == p.modName) {
				break
			}
			if t.kind == tokIdent && (p.peekAt(1).kind == tokEq || p.peekAt(1).kind == tokLBracket) {
				break
			}
		}
		if t.kind == tokLParen || t.kind == tokLBrace || t.kind == tokLBracket {
			depth++
		} else if t.kind == tokRParen || t.kind == tokRBrace || t.kind == tokRBracket {
			depth--
		}
		p.next()
	}
}

func (p *luaParser) parseTopLevel(ruleVars map[string]bool, ruleFields map[string]bool) error {
	for p.peek().kind != tokEOF {
		t := p.peek()
		if t.kind == tokSemi {
			p.next()
			continue
		}
		if t.kind == tokIdent && t.val == "export" {
			p.next()
			if p.peek().kind == tokIdent && p.peek().val == "type" {
				p.next() // type
				p.next() // TypeName
				if p.peek().kind == tokEq {
					p.next()
					if err := p.skipTypeExpr(); err != nil {
						return err
					}
				}
				continue
			}
			return p.errf(t.line, "unexpected token after export")
		}
		if t.kind == tokIdent && t.val == "local" {
			p.next()
			if p.peek().kind == tokIdent && p.peek().val == "function" {
				if err := p.skipBlockExact(); err != nil {
					return err
				}
				continue
			}
			nameTok := p.next()
			if nameTok.kind != tokIdent {
				return p.errf(nameTok.line, "expected identifier after local, got %q", nameTok.val)
			}
			if p.peek().kind == tokColon {
				p.next()
				if err := p.skipTypeExpr(); err != nil {
					return err
				}
			}
			if p.peek().kind != tokEq {
				return p.errf(p.peek().line, "expected '=' in local %s", nameTok.val)
			}
			p.next()
			// Module table creation: `local fencerules = {}`
			if p.modName == "" && p.peek().kind == tokLBrace && p.peekAt(1).kind == tokRBrace && !ruleVars[nameTok.val] {
				p.modName = nameTok.val
				p.next()
				p.next()
				continue
			}
			if ruleVars[nameTok.val] {
				v, err := p.parseExpr()
				if err != nil {
					return err
				}
				p.locals[nameTok.val] = v
				continue
			}
			// Helper local variable: parse if it's a literal/renamed.id expression, otherwise skip call.
			if p.isSkippableHelperExpr() {
				p.skipSimpleStmt()
				continue
			}
			v, err := p.parseExpr()
			if err != nil {
				return err
			}
			p.locals[nameTok.val] = v
			continue
		}
		if t.kind == tokIdent && t.val == "function" {
			if err := p.skipBlockExact(); err != nil {
				return err
			}
			continue
		}
		if t.kind == tokIdent && t.val == "for" {
			if err := p.parseForLoop(ruleVars); err != nil {
				return err
			}
			continue
		}
		if t.kind == tokIdent && t.val == "return" {
			p.next()
			if p.peek().kind == tokIdent {
				p.next()
			}
			if p.peek().kind != tokEOF {
				return p.errf(p.peek().line, "unexpected token %q after return", p.peek().val)
			}
			return nil
		}
		if t.kind == tokIdent && ruleVars[t.val] && p.peekAt(1).kind == tokLBracket {
			if err := p.parseIndexedAssign(ruleVars); err != nil {
				return err
			}
			continue
		}
		if t.kind == tokIdent && p.modName != "" && t.val == p.modName && p.peekAt(1).kind == tokDot && p.peekAt(2).kind == tokIdent && p.peekAt(3).kind == tokEq {
			p.next() // mod
			p.next() // .
			field := p.next().val
			p.next() // =
			if ruleFields[field] {
				v, err := p.parseExpr()
				if err != nil {
					return err
				}
				p.fields[p.modName+"."+field] = v
				// Also mirror into locals if it's a rule var (e.g. fencerules.ALLOWED = { ... }).
				if ruleVars[field] {
					if _, exists := p.locals[field]; !exists {
						p.locals[field] = v
					}
				}
				continue
			}
			// Non-rule module field (e.g. TOP, ROOTS, SKIP, SHARED_BY_DESIGN)
			if p.isSkippableHelperExpr() {
				p.skipSimpleStmt()
				continue
			}
			if _, err := p.parseExpr(); err != nil {
				return err
			}
			continue
		}
		return p.errf(t.line, "unexpected top-level token %q", t.val)
	}
	return nil
}

func (p *luaParser) lookup(name string) (luaVal, bool) {
	if p.modName != "" {
		if v, ok := p.fields[p.modName+"."+name]; ok {
			return v, true
		}
	}
	if v, ok := p.locals[name]; ok {
		return v, true
	}
	return luaVal{}, false
}

func asStringList(file, name string, v luaVal) ([]string, error) {
	if v.kind == "map" && len(v.entries) == 0 {
		return []string{}, nil
	}
	if v.kind != "list" {
		return nil, fmt.Errorf("%s: %s must be a list of strings, got %s", file, name, v.kind)
	}
	out := make([]string, 0, len(v.list))
	for i, item := range v.list {
		if item.kind != "string" {
			return nil, fmt.Errorf("%s: %s[%d] must be a string, got %s", file, name, i+1, item.kind)
		}
		out = append(out, item.str)
	}
	return out, nil
}

func asBoolMap(file, name string, v luaVal) (map[string]bool, error) {
	if v.kind == "list" && len(v.list) == 0 {
		return map[string]bool{}, nil
	}
	if v.kind != "map" {
		return nil, fmt.Errorf("%s: %s must be a map of booleans, got %s", file, name, v.kind)
	}
	out := make(map[string]bool, len(v.entries))
	for k, item := range v.entries {
		if item.kind != "bool" {
			return nil, fmt.Errorf("%s: %s[%q] must be a boolean, got %s", file, name, k, item.kind)
		}
		if item.b {
			out[k] = true
		}
	}
	return out, nil
}

func asNestedStringMap(file, name string, v luaVal) (map[string]map[string]string, error) {
	if v.kind == "list" && len(v.list) == 0 {
		return map[string]map[string]string{}, nil
	}
	if v.kind != "map" {
		return nil, fmt.Errorf("%s: %s must be a map of maps, got %s", file, name, v.kind)
	}
	out := make(map[string]map[string]string, len(v.entries))
	for k, inner := range v.entries {
		if inner.kind == "list" && len(inner.list) == 0 {
			out[k] = map[string]string{}
			continue
		}
		if inner.kind != "map" {
			return nil, fmt.Errorf("%s: %s[%q] must be a map of strings, got %s", file, name, k, inner.kind)
		}
		m := make(map[string]string, len(inner.entries))
		for ik, iv := range inner.entries {
			if iv.kind != "string" {
				return nil, fmt.Errorf("%s: %s[%q][%q] must be a string, got %s", file, name, k, ik, iv.kind)
			}
			m[ik] = iv.str
		}
		out[k] = m
	}
	return out, nil
}

// ParseFenceRules parses z-nile/tests/lib/fencerules.luau fail-closed.
func ParseFenceRules(file, src string, renamed map[string]string) (FenceRules, error) {
	p, err := newLuaParser(file, src, renamed)
	if err != nil {
		return FenceRules{}, err
	}
	ruleVars := map[string]bool{"ALLOWED": true, "NAMES": true, "EXEMPT": true, "EXEMPT_DIRS": true}
	ruleFields := map[string]bool{"ALLOWED": true, "NAMES": true, "EXEMPT": true, "EXEMPT_DIRS": true}
	if err := p.parseTopLevel(ruleVars, ruleFields); err != nil {
		return FenceRules{}, err
	}
	rules := FenceRules{
		Allowed: map[string]map[string]string{},
		Exempt:  map[string]bool{},
	}
	nv, ok := p.lookup("NAMES")
	if !ok {
		return FenceRules{}, fmt.Errorf("%s: missing NAMES table", file)
	}
	if rules.Names, err = asStringList(file, "NAMES", nv); err != nil {
		return FenceRules{}, err
	}
	av, ok := p.lookup("ALLOWED")
	if !ok {
		return FenceRules{}, fmt.Errorf("%s: missing ALLOWED table", file)
	}
	if rules.Allowed, err = asNestedStringMap(file, "ALLOWED", av); err != nil {
		return FenceRules{}, err
	}
	if ev, ok := p.lookup("EXEMPT"); ok {
		if rules.Exempt, err = asBoolMap(file, "EXEMPT", ev); err != nil {
			return FenceRules{}, err
		}
	}
	if dv, ok := p.lookup("EXEMPT_DIRS"); ok {
		if rules.ExemptDirs, err = asStringList(file, "EXEMPT_DIRS", dv); err != nil {
			return FenceRules{}, err
		}
	}
	return rules, nil
}

// ParseCachePathsRules parses z-nile/tests/lib/cachepaths.luau fail-closed.
func ParseCachePathsRules(file, src string) (CachePathsRules, error) {
	p, err := newLuaParser(file, src, nil)
	if err != nil {
		return CachePathsRules{}, err
	}
	ruleVars := map[string]bool{"ALLOWED": true, "EXTERNAL_DIRS": true, "TOP_FILES": true}
	ruleFields := map[string]bool{"ALLOWED": true, "EXTERNAL_DIRS": true, "TOP_FILES": true}
	if err := p.parseTopLevel(ruleVars, ruleFields); err != nil {
		return CachePathsRules{}, err
	}
	rules := CachePathsRules{
		Allowed:      map[string]map[string]string{},
		ExternalDirs: map[string]string{},
		TopFiles:     map[string]bool{},
	}
	av, ok := p.lookup("ALLOWED")
	if !ok {
		return CachePathsRules{}, fmt.Errorf("%s: missing ALLOWED table", file)
	}
	if rules.Allowed, err = asNestedStringMap(file, "ALLOWED", av); err != nil {
		return CachePathsRules{}, err
	}
	if ev, ok := p.lookup("EXTERNAL_DIRS"); ok {
		if ev.kind != "map" && !(ev.kind == "list" && len(ev.list) == 0) {
			return CachePathsRules{}, fmt.Errorf("%s: EXTERNAL_DIRS must be a map", file)
		}
		for dir, entry := range ev.entries {
			if entry.kind != "map" {
				return CachePathsRules{}, fmt.Errorf("%s: EXTERNAL_DIRS[%q] must be a map", file, dir)
			}
			fVal := entry.entries["file"]
			if fVal.kind != "string" {
				return CachePathsRules{}, fmt.Errorf("%s: EXTERNAL_DIRS[%q].file must be a string", file, dir)
			}
			rules.ExternalDirs[dir] = fVal.str
		}
	}
	if tv, ok := p.lookup("TOP_FILES"); ok {
		if rules.TopFiles, err = asBoolMap(file, "TOP_FILES", tv); err != nil {
			return CachePathsRules{}, err
		}
	}
	rules.SharedByDesign = SharedDirsFromRules(rules.Allowed, rules.ExternalDirs, rules.TopFiles)
	return rules, nil
}

// ParseLoopsRules parses z-nile/tests/lib/loops.luau fail-closed.
func ParseLoopsRules(file, src string) (LoopsRules, error) {
	p, err := newLuaParser(file, src, nil)
	if err != nil {
		return LoopsRules{}, err
	}
	ruleVars := map[string]bool{"ALLOWED": true, "ROOTS": true, "SKIP": true}
	ruleFields := map[string]bool{"ALLOWED": true, "ROOTS": true, "SKIP": true}
	if err := p.parseTopLevel(ruleVars, ruleFields); err != nil {
		return LoopsRules{}, err
	}
	rules := LoopsRules{
		Roots:   []string{"z-nile", "pickman/scripts"},
		Skip:    map[string]bool{"z-nile/tests/acceptance": true, "z-nile/tests/fixtures": true, "z-nile/vendor": true},
		Allowed: map[string][]AllowedLoop{},
	}
	if rv, ok := p.lookup("ROOTS"); ok {
		if rules.Roots, err = asStringList(file, "ROOTS", rv); err != nil {
			return LoopsRules{}, err
		}
	}
	if sv, ok := p.lookup("SKIP"); ok {
		if rules.Skip, err = asBoolMap(file, "SKIP", sv); err != nil {
			return LoopsRules{}, err
		}
	}
	av, ok := p.lookup("ALLOWED")
	if !ok {
		return LoopsRules{}, fmt.Errorf("%s: missing ALLOWED table", file)
	}
	if av.kind == "list" && len(av.list) == 0 {
		return rules, nil
	}
	if av.kind != "map" {
		return LoopsRules{}, fmt.Errorf("%s: ALLOWED must be a map", file)
	}
	for path, listVal := range av.entries {
		if listVal.kind == "map" && len(listVal.entries) == 0 {
			rules.Allowed[path] = nil
			continue
		}
		if listVal.kind != "list" {
			return LoopsRules{}, fmt.Errorf("%s: ALLOWED[%q] must be a list", file, path)
		}
		var items []AllowedLoop
		for i, entry := range listVal.list {
			if entry.kind != "map" {
				return LoopsRules{}, fmt.Errorf("%s: ALLOWED[%q][%d] must be a table", file, path, i+1)
			}
			loopStr, okL := entry.entries["loop"]
			whyStr, okW := entry.entries["why"]
			if !okL || loopStr.kind != "string" {
				return LoopsRules{}, fmt.Errorf("%s: ALLOWED[%q][%d].loop must be a string", file, path, i+1)
			}
			if !okW || whyStr.kind != "string" {
				return LoopsRules{}, fmt.Errorf("%s: ALLOWED[%q][%d].why must be a string", file, path, i+1)
			}
			al := AllowedLoop{Loop: loopStr.str, Why: whyStr.str}
			if sw, hasSw := entry.entries["sweep"]; hasSw {
				switch sw.kind {
				case "string":
					al.HasSweep = true
					al.SweepName = sw.str
				case "bool":
					al.HasSweep = true
					al.SweepBool = sw.b
					al.IsSweepBool = true
				case "nil":
					// absent
				default:
					return LoopsRules{}, fmt.Errorf("%s: ALLOWED[%q][%d].sweep must be string or bool", file, path, i+1)
				}
			}
			items = append(items, al)
		}
		rules.Allowed[path] = items
	}
	return rules, nil
}

// ParseScannersRules parses z-nile/tests/lib/scanners.luau fail-closed.
func ParseScannersRules(file, src string) (map[string]string, error) {
	p, err := newLuaParser(file, src, nil)
	if err != nil {
		return nil, err
	}
	ruleVars := map[string]bool{"CASES": true, "ALIASES": true}
	ruleFields := map[string]bool{"CASES": true, "ALIASES": true}
	if err := p.parseTopLevel(ruleVars, ruleFields); err != nil {
		return nil, err
	}
	aliases := map[string]string{"@znile/": "z-nile/", "@tests/": "z-nile/tests/"}
	if av, ok := p.lookup("ALIASES"); ok && av.kind == "map" {
		aliases = make(map[string]string, len(av.entries))
		for k, v := range av.entries {
			if v.kind != "string" {
				return nil, fmt.Errorf("%s: ALIASES[%q] must be a string", file, k)
			}
			aliases[k] = v.str
		}
	}
	cv, ok := p.lookup("CASES")
	if !ok {
		return nil, fmt.Errorf("%s: missing CASES table", file)
	}
	if cv.kind == "map" && len(cv.entries) == 0 {
		return map[string]string{}, nil
	}
	if cv.kind != "list" {
		return nil, fmt.Errorf("%s: CASES must be a list", file)
	}
	out := make(map[string]string, len(cv.list))
	for i, entry := range cv.list {
		if entry.kind != "map" {
			return nil, fmt.Errorf("%s: CASES[%d] must be a table", file, i+1)
		}
		nv, okN := entry.entries["name"]
		mv, okM := entry.entries["module"]
		if !okN || nv.kind != "string" {
			return nil, fmt.Errorf("%s: CASES[%d].name must be a string", file, i+1)
		}
		if !okM || mv.kind != "string" {
			return nil, fmt.Errorf("%s: CASES[%d].module must be a string", file, i+1)
		}
		if _, dup := out[nv.str]; dup {
			return nil, fmt.Errorf("%s: duplicate scanner case %q", file, nv.str)
		}
		mapped := "?"
		for alias, root := range aliases {
			if strings.HasPrefix(mv.str, alias) {
				mapped = root + strings.TrimPrefix(mv.str, alias) + ".luau"
			}
		}
		out[nv.str] = mapped
	}
	return out, nil
}
