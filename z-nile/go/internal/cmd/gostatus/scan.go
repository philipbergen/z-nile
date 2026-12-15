package gostatus

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// StringTok is one string literal outside comments; positions are 0-based byte offsets, EndPos the last byte's.
type StringTok struct {
	Text, Quote            string
	StartPos, EndPos, Line int
}

// RequireRef is one require call; Dynamic means its argument is not a plain literal.
type RequireRef struct {
	Spec    string
	Dynamic bool
	Line    int
}

// enginePrefixes are the aliases that name engine Luau.
var enginePrefixes = []string{"@znile/engine/", "@znile/lib/", "@scripts/"}

const engineMain = "z-nile/engine/main"

func isSpace(c byte) bool { return c == ' ' || (c >= '\t' && c <= '\r') }

func isWord(c byte) bool { return c == '_' || isAlnum(c) }

func isAlnum(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// at is the byte at i, or 0 past either end.
func at(s string, i int) byte {
	if i < 0 || i >= len(s) {
		return 0
	}
	return s[i]
}

func skipWs(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	return i
}

// longBracket reads a long bracket opening at i. end is its last byte (the text's last when it never closes), and
// [from, to) its inner text.
func longBracket(s string, i int) (from, to, end int, quote string, ok bool) {
	if at(s, i) != '[' {
		return 0, 0, 0, "", false
	}
	j := i + 1
	for at(s, j) == '=' {
		j++
	}
	if at(s, j) != '[' {
		return 0, 0, 0, "", false
	}
	closer := "]" + s[i+1:j] + "]"
	from = j + 1
	if k := strings.Index(s[from:], closer); k >= 0 {
		return from, from + k, from + k + len(closer) - 1, s[i:from], true
	}
	return from, len(s), len(s) - 1, s[i:from], true
}

// quoted reads the literal opening at i with quote s[i]. end is its last byte: the closing quote, the byte before the
// newline an unclosed ' or " stops at, or the text's last.
func quoted(s string, i int) (inner string, end int) {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		switch {
		case s[j] == '\\':
			j++
		case s[j] == q:
			return s[i+1 : j], j
		case s[j] == '\n' && q != '`':
			return s[i+1 : j], j - 1
		}
	}
	return s[i+1:], len(s) - 1
}

// segment is one piece of a Luau text: a comment, a string literal or one byte of code.
type segment struct {
	kind       byte // '-' comment, 's' string, 'c' code
	start, end int  // end is the last byte
	text       string
	quote      string
}

// next reads the segment that starts at i.
func next(s string, i int) segment {
	c := s[i]
	if c == '-' && at(s, i+1) == '-' {
		if _, _, end, _, ok := longBracket(s, i+2); ok {
			return segment{kind: '-', start: i, end: end}
		}
		if nl := strings.IndexByte(s[i:], '\n'); nl >= 0 {
			return segment{kind: '-', start: i, end: i + nl - 1}
		}
		return segment{kind: '-', start: i, end: len(s) - 1}
	}
	if c == '"' || c == '\'' || c == '`' {
		inner, end := quoted(s, i)
		return segment{kind: 's', start: i, end: end, text: inner, quote: string(c)}
	}
	if from, to, end, quote, ok := longBracket(s, i); ok {
		return segment{kind: 's', start: i, end: end, text: s[from:to], quote: quote}
	}
	return segment{kind: 'c', start: i, end: i}
}

// lineAt is the 1-based line of byte i.
func lineAt(s string, i int) int { return strings.Count(s[:i], "\n") + 1 }

// ScanStrings returns every string literal of a Luau text, skipping comments.
func ScanStrings(source string) []StringTok {
	out := []StringTok{}
	line := 1
	for i := 0; i < len(source); {
		g := next(source, i)
		if g.kind == 's' {
			out = append(out, StringTok{Text: g.text, Quote: g.quote, StartPos: g.start, EndPos: g.end, Line: line})
		}
		line += strings.Count(source[i:g.end+1], "\n")
		i = g.end + 1
	}
	return out
}

// closingParen finds the `)` of the `(` at open, skipping comments and strings; the text's last byte when it never closes.
func closingParen(s string, open int) int {
	depth := 1
	for i := open + 1; i < len(s); {
		g := next(s, i)
		if g.kind == 'c' {
			switch s[i] {
			case '(':
				depth++
			case ')':
				if depth--; depth == 0 {
					return i
				}
			}
		}
		i = g.end + 1
	}
	return len(s) - 1
}

// literalAt reads the string literal that starts at i; interpolated is a backtick literal with a `{`.
func literalAt(s string, i int) (text string, end int, interpolated, ok bool) {
	if i >= len(s) {
		return "", i, false, false
	}
	g := next(s, i)
	if g.kind != 's' {
		return "", i, false, false
	}
	return g.text, g.end, g.quote == "`" && strings.Contains(g.text, "{"), true
}

// ScanRequires returns every require call of a Luau text, `pcall(require, ...)` included, outside comments and strings.
func ScanRequires(source string) []RequireRef {
	out := []RequireRef{}
	line := 1
	for i := 0; i < len(source); {
		g := next(source, i)
		end := g.end
		if c := source[i]; g.kind == 'c' && isWord(c) && (c < '0' || c > '9') {
			for isWord(at(source, end+1)) {
				end++
			}
			field := at(source, i-1) == '.' || at(source, i-1) == ':'
			if !field {
				if ref, stop, ok := requireAt(source, source[i:end+1], end+1); ok {
					ref.Line = line
					out = append(out, ref)
					end = stop
				}
			}
		}
		line += strings.Count(source[i:end+1], "\n")
		i = end + 1
	}
	return out
}

// requireAt reads the require call whose first word is word, with after the byte past it. stop is the call's last byte.
func requireAt(s, word string, after int) (ref RequireRef, stop int, ok bool) {
	p := skipWs(s, after)
	switch {
	case word == "pcall" && at(s, p) == '(':
		q := skipWs(s, p+1)
		if !strings.HasPrefix(s[q:], "require") || isWord(at(s, q+7)) {
			return ref, 0, false
		}
		comma := skipWs(s, q+7)
		if at(s, comma) != ',' {
			return ref, 0, false
		}
		stop = closingParen(s, p)
		text, end, interpolated, lit := literalAt(s, skipWs(s, comma+1))
		rest := skipWs(s, end+1)
		if lit && !interpolated && (rest == stop || at(s, rest) == ',') {
			return RequireRef{Spec: text}, stop, true
		}
		return RequireRef{Dynamic: true}, stop, true
	case word == "require" && at(s, p) == '(':
		stop = closingParen(s, p)
		text, end, interpolated, lit := literalAt(s, skipWs(s, p+1))
		if lit && !interpolated && skipWs(s, end+1) == stop {
			return RequireRef{Spec: text}, stop, true
		}
		return RequireRef{Dynamic: true}, stop, true
	case word == "require":
		text, end, interpolated, lit := literalAt(s, p)
		if !lit {
			return ref, 0, false
		}
		if interpolated {
			return RequireRef{Dynamic: true}, end, true
		}
		return RequireRef{Spec: text}, end, true
	}
	return ref, 0, false
}

// blank replaces every byte but newlines with a space.
func blank(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] != '\n' {
			b[i] = ' '
		}
	}
	return string(b)
}

// MaskCode blanks comments and the insides of string literals, so a pattern sees only code, at its own offsets.
func MaskCode(source string) string {
	var out strings.Builder
	for i := 0; i < len(source); {
		g := next(source, i)
		seg := source[i : g.end+1]
		switch {
		case g.kind == 'c':
			out.WriteString(seg)
		case g.kind == '-':
			out.WriteString(blank(seg))
		case len(g.quote) > 1:
			out.WriteString(`"` + blank(seg[1:len(seg)-1]) + `"`)
		case len(seg) >= 2 && strings.HasSuffix(seg, g.quote):
			out.WriteString(g.quote + blank(seg[1:len(seg)-1]) + g.quote)
		default:
			out.WriteString(blank(seg))
		}
		i = g.end + 1
	}
	return out.String()
}

var (
	formatBefore = regexp.MustCompile(`string\.format[\s\v]*\([\s\v]*$`)
	formatAfter  = regexp.MustCompile(`^[\s\v]*\)?[\s\v]*:format[\s\v]*\(`)
	hostileWord  = regexp.MustCompile(`\bhostile\b`)
	moduleField  = regexp.MustCompile(`\bmodule[\s\v]*=`)
	afterLocal   = regexp.MustCompile(`\blocal[\s\v]+$`)
	afterDot     = regexp.MustCompile(`\.[\s\v]*$`)
)

// ScanRuntimeLoads reports the loads of a spec or helper that no reader can trace to a module: a computed require, an
// engine alias built while it runs, and a computed `module` field given to the hostile-module helper.
func ScanRuntimeLoads(source string, isHostileHelper bool) []string {
	out := []string{}
	for _, ref := range ScanRequires(source) {
		if ref.Dynamic {
			out = append(out, fmt.Sprintf("line %d: untraceable dynamic require", ref.Line))
		}
	}
	built := func(line int, how string) {
		out = append(out, fmt.Sprintf("line %d: runtime-constructed engine alias via %s", line, how))
	}
	for _, tok := range ScanStrings(source) {
		for _, pref := range enginePrefixes {
			if strings.HasSuffix(tok.Text, pref) && strings.HasPrefix(source[skipWs(source, tok.EndPos+1):], "..") {
				built(tok.Line, "concatenation ("+tok.Text+")")
			}
			if tok.Quote == "`" && strings.Contains(tok.Text, pref+"{") {
				built(tok.Line, "interpolation ("+pref+")")
			}
			if strings.Contains(tok.Text, pref+"%") {
				before := source[max(0, tok.StartPos-120):tok.StartPos]
				after := source[tok.EndPos+1 : min(len(source), tok.EndPos+41)]
				if formatBefore.MatchString(before) || formatAfter.MatchString(after) {
					built(tok.Line, "string.format ("+pref+")")
				}
			}
		}
	}
	if isHostileHelper {
		return out
	}
	masked := MaskCode(source)
	if !hostileWord.MatchString(masked) {
		return out
	}
	for _, m := range moduleField.FindAllStringIndex(masked, -1) {
		before := masked[max(0, m[0]-32):m[0]]
		if at(masked, m[1]) == '=' || afterLocal.MatchString(before) || afterDot.MatchString(before) {
			continue // a comparison, a local, or a field set on something else
		}
		if !plainValue(masked, skipWs(masked, m[1])) {
			out = append(out, fmt.Sprintf("line %d: untraceable non-literal module field in hostile caller", lineAt(masked, m[0])))
		}
	}
	return out
}

// plainValue is true for nil and for a string literal nothing is joined to.
func plainValue(masked string, i int) bool {
	if strings.HasPrefix(masked[i:], "nil") && !isWord(at(masked, i+3)) {
		return true
	}
	if c := at(masked, i); c != '"' && c != '\'' {
		return false
	}
	_, end := quoted(masked, i)
	return !strings.HasPrefix(masked[skipWs(masked, end+1):], "..")
}

func isAliasByte(c byte) bool { return isWord(c) || c == '/' || c == '-' }

// NamedAliases returns, sorted, the engine modules named in any string literal: the three aliases' and the engine's main.
func NamedAliases(source string) []string {
	out := []string{}
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, tok := range ScanStrings(source) {
		for _, pref := range enginePrefixes {
			for pos := 0; ; {
				k := strings.Index(tok.Text[pos:], pref)
				if k < 0 {
					break
				}
				var name string
				name, pos = aliasAt(tok.Text, pos+k, pref)
				if name != "" {
					add(name)
				}
			}
		}
		for pos := 0; ; {
			k := strings.Index(tok.Text[pos:], engineMain)
			if k < 0 {
				break
			}
			start, stop := pos+k, pos+k+len(engineMain)
			if strings.HasPrefix(tok.Text[stop:], ".luau") {
				stop += len(".luau")
			}
			after := at(tok.Text, stop)
			beforeOK := start == 0 || strings.IndexByte(" \t\r\n\"'`/", tok.Text[start-1]) >= 0
			if beforeOK && !isWord(after) && after != '.' && after != '-' {
				add(engineMain)
			}
			pos = stop
		}
	}
	slices.Sort(out)
	return out
}

// aliasAt reads the alias that starts at i with pref; the name is "" when it names no Luau module. resume is where the
// search goes on.
func aliasAt(text string, i int, pref string) (name string, resume int) {
	body := i + len(pref)
	stop := body
	for stop < len(text) && isAliasByte(text[stop]) {
		stop++
	}
	if stop == body || isWord(at(text, i-1)) {
		return "", body
	}
	name = text[i:stop]
	if at(text, stop) == '.' {
		after := at(text, stop+5)
		if strings.HasPrefix(text[stop:], ".luau") && !isWord(after) && after != '.' && after != '-' {
			name += ".luau"
			stop += len(".luau")
		} else if isAlnum(at(text, stop+1)) {
			return "", stop // another kind of file
		}
	}
	if name = strings.TrimRight(name, "/"); len(name) <= len(pref) {
		return "", stop
	}
	return name, stop
}

var execCall = regexp.MustCompile(`exec[\s\v]*\(`)

// ExecutesZn is true when a spec runs `zn` itself through fixture.exec or process.exec.
func ExecutesZn(source string) bool {
	var zn []StringTok
	for _, tok := range ScanStrings(source) {
		s := tok.Text
		if s == "zn" || strings.HasSuffix(s, "/zn") || s == "scripts/tracker.sh" || strings.HasSuffix(s, "/scripts/tracker.sh") {
			zn = append(zn, tok)
		}
	}
	if len(zn) == 0 {
		return false
	}
	masked := MaskCode(source)
	for _, m := range execCall.FindAllStringIndex(masked, -1) {
		before := masked[:m[0]]
		if !strings.HasSuffix(before, "fixture.") && !strings.HasSuffix(before, "process.") {
			continue
		}
		open := m[1] - 1
		closing := closingParen(source, open)
		if slices.ContainsFunc(zn, func(tok StringTok) bool { return tok.StartPos > open && tok.EndPos < closing }) {
			return true
		}
	}
	return false
}

var (
	cmdFunction = regexp.MustCompile(`function[\s\v]+cmd\.([A-Za-z_][\w-]*)[\s\v]*\(`)
	cmdAssign   = regexp.MustCompile(`cmd\.([A-Za-z_][\w-]*)[\s\v]*=[\s\v]*function`)
	cmdDouble   = regexp.MustCompile(`cmd\[[\s\v]*"[^"]+"[\s\v]*\][\s\v]*=[\s\v]*function`)
	cmdSingle   = regexp.MustCompile(`cmd\[[\s\v]*'[^']+'[\s\v]*\][\s\v]*=[\s\v]*function`)
	keyDouble   = regexp.MustCompile(`"([A-Za-z_][\w-]*)"`)
	keySingle   = regexp.MustCompile(`'([A-Za-z_][\w-]*)'`)
	cmdRequire  = regexp.MustCompile(`^\./cmd/([A-Za-z_][\w-]*)$`)
)

// ParseLuauCommands returns, sorted, the commands the engine's main.luau registers, and `run` when lib/bounded.pl is there.
func ParseLuauCommands(mainSource string, hasBoundedPl bool) []string {
	seen := map[string]bool{}
	masked := MaskCode(mainSource)
	for _, re := range []*regexp.Regexp{cmdFunction, cmdAssign} {
		for _, m := range re.FindAllStringSubmatch(masked, -1) {
			seen[m[1]] = true
		}
	}
	keys := func(shape, key *regexp.Regexp) {
		for _, m := range shape.FindAllStringIndex(masked, -1) {
			if k := key.FindStringSubmatch(mainSource[m[0]:m[1]]); k != nil {
				seen[k[1]] = true
			}
		}
	}
	keys(cmdDouble, keyDouble)
	keys(cmdSingle, keySingle)
	for _, ref := range ScanRequires(mainSource) {
		if m := cmdRequire.FindStringSubmatch(ref.Spec); m != nil && !ref.Dynamic {
			seen[m[1]] = true
		}
	}
	if hasBoundedPl {
		seen["run"] = true
	}
	return sortedSet(seen)
}

var (
	goCommandsHead = regexp.MustCompile(`nativeGoCommands[\s\v]*=[\s\v]*\[\]string[\s\v]*\{`)
	goBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	goLineComment  = regexp.MustCompile(`//[^\n]*`)
	goString       = regexp.MustCompile(`"([^"]+)"`)
)

// ParseGoCommands returns, sorted, the names in the nativeGoCommands list of cmd/zn/commands.go.
func ParseGoCommands(commandsGoSource string) []string {
	seen := map[string]bool{}
	for _, m := range goCommandsHead.FindAllStringIndex(commandsGoSource, -1) {
		depth, stop := 0, -1
		for i := m[1] - 1; i < len(commandsGoSource) && stop < 0; i++ {
			switch commandsGoSource[i] {
			case '{':
				depth++
			case '}':
				if depth--; depth == 0 {
					stop = i
				}
			}
		}
		if stop < 0 {
			continue
		}
		block := goBlockComment.ReplaceAllString(commandsGoSource[m[1]:stop], "")
		for _, name := range goString.FindAllStringSubmatch(goLineComment.ReplaceAllString(block, ""), -1) {
			seen[name[1]] = true
		}
		break
	}
	return sortedSet(seen)
}

func sortedSet(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
