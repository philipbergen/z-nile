// Package explainer validates self-contained HTML explainer pages for z-nile tickets.
// It is pure over strings and performs no filesystem or subprocess I/O.
package explainer

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// File is the explainer page filename inside an issue directory.
const File = "explainer.html"

// FillClass is the placeholder CSS class that must be removed before approval.
const FillClass = "zn-fill"

// Sections lists the required section ids in canonical order.
var Sections = []string{"idea", "before", "changes", "after", "choices"}

// Diagrams lists the section ids that must contain an inline SVG diagram.
var Diagrams = []string{"before", "after"}

// FetchAttrs lists HTML attributes that can fetch external or relative resources.
var FetchAttrs = []string{
	"src",
	"href",
	"srcset",
	"poster",
	"action",
	"formaction",
	"data",
	"background",
	"xlink:href",
}

var (
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	cssCommentRe  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	sha256Re      = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	styleBlockRe  = regexp.MustCompile(`(?is)<style\b[^>]*>(.*?)</style\s*>`)
	svgBlockRe    = regexp.MustCompile(`(?is)<svg\b[^>]*>(.*?)</svg\s*>`)
	wsRe          = regexp.MustCompile(`\s+`)
	urlBackstopRe = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s"'<>]+`)
	xmlnsAttrRe   = regexp.MustCompile(`(?i)\bxmlns(?::[a-z0-9_-]+)?\s*=\s*(?:"[^"]*"|'[^']*')`)
	cssURLArgRe   = regexp.MustCompile(`(?is)\burl\s*\(([^)]*)\)`)
	cssImgSetRe   = regexp.MustCompile(`(?is)\bimage-set\s*\(([^)]*)\)`)
	cssImportRe   = regexp.MustCompile(`(?i)@import\b`)
)

// PagePath returns the explainer page path for an issue directory.
func PagePath(dir string) string {
	return strings.TrimRight(dir, "/") + "/" + File
}

// MissingProblem returns the standard diagnostic for a missing explainer page.
func MissingProblem(page, hash string) string {
	return fmt.Sprintf("%s: has no explainer page; copy z-nile/templates/explainer.html there and explain contract %s", page, hash)
}

// Accepts reports whether a user's trimmed answer accepts the approval prompt.
// Only case-insensitive "y" or "yes" returns true when ok is true.
func Accepts(answer string, ok bool) bool {
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	default:
		return false
	}
}

type htmlAttr struct {
	name  string // lowercased
	value string
}

type htmlTag struct {
	name        string // lowercased
	closing     bool
	selfClosing bool
	attrs       []htmlAttr
	start       int
	end         int
}

func (t htmlTag) attr(name string) (string, bool) {
	for _, a := range t.attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

func (t htmlTag) hasClass(class string) bool {
	raw, ok := t.attr("class")
	if !ok {
		return false
	}
	for _, tok := range strings.Fields(raw) {
		if strings.EqualFold(tok, class) {
			return true
		}
	}
	return false
}

func isTagNameStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isTagNameChar(b byte) bool {
	return isTagNameStart(b) || (b >= '0' && b <= '9') || b == '-' || b == ':' || b == '_'
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

// scanTags parses HTML start and end tags from comment-stripped markup.
func scanTags(s string) []htmlTag {
	var tags []htmlTag
	n := len(s)
	i := 0
	for i < n {
		lt := strings.IndexByte(s[i:], '<')
		if lt < 0 {
			break
		}
		start := i + lt
		j := start + 1
		if j >= n {
			break
		}
		closing := false
		if s[j] == '/' {
			closing = true
			j++
		}
		if j >= n || !isTagNameStart(s[j]) {
			i = start + 1
			continue
		}
		nameStart := j
		for j < n && isTagNameChar(s[j]) {
			j++
		}
		name := strings.ToLower(s[nameStart:j])
		var attrs []htmlAttr
		selfClosing := false
		for j < n {
			for j < n && isSpace(s[j]) {
				j++
			}
			if j >= n {
				break
			}
			if s[j] == '>' {
				j++
				break
			}
			if s[j] == '/' && j+1 < n && s[j+1] == '>' {
				selfClosing = true
				j += 2
				break
			}
			aStart := j
			for j < n && !isSpace(s[j]) && s[j] != '=' && s[j] != '>' && s[j] != '/' {
				j++
			}
			if j == aStart {
				j++
				continue
			}
			aName := strings.ToLower(s[aStart:j])
			for j < n && isSpace(s[j]) {
				j++
			}
			aVal := ""
			if j < n && s[j] == '=' {
				j++
				for j < n && isSpace(s[j]) {
					j++
				}
				if j < n && (s[j] == '"' || s[j] == '\'') {
					quote := s[j]
					j++
					vStart := j
					for j < n && s[j] != quote {
						j++
					}
					aVal = s[vStart:j]
					if j < n {
						j++
					}
				} else {
					vStart := j
					for j < n && !isSpace(s[j]) && s[j] != '>' {
						j++
					}
					aVal = s[vStart:j]
				}
			}
			attrs = append(attrs, htmlAttr{name: aName, value: aVal})
		}
		tags = append(tags, htmlTag{
			name:        name,
			closing:     closing,
			selfClosing: selfClosing,
			attrs:       attrs,
			start:       start,
			end:         j,
		})
		i = j
	}
	return tags
}

// elementBody returns the inner markup of the balanced element starting at tags[idx].
func elementBody(s string, tags []htmlTag, idx int) string {
	open := tags[idx]
	if open.selfClosing {
		return ""
	}
	depth := 1
	for k := idx + 1; k < len(tags); k++ {
		t := tags[k]
		if t.name != open.name {
			continue
		}
		if t.closing {
			depth--
			if depth == 0 {
				return s[open.end:t.start]
			}
		} else if !t.selfClosing {
			depth++
		}
	}
	return s[open.end:]
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func isSelfContainedRef(val string) bool {
	v := strings.TrimSpace(val)
	if v == "" || strings.HasPrefix(v, "#") {
		return true
	}
	return strings.HasPrefix(strings.ToLower(v), "data:")
}

func splitCSSArgs(raw string) []string {
	var parts []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if quote != 0 {
			cur.WriteByte(c)
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			cur.WriteByte(c)
			continue
		}
		if c == ',' {
			parts = append(parts, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

func checkCSS(css string, page string, add func(string)) {
	clean := cssCommentRe.ReplaceAllString(css, "")
	for _, m := range cssURLArgRe.FindAllStringSubmatch(clean, -1) {
		arg := strings.Trim(strings.TrimSpace(m[1]), `"'`)
		if !isSelfContainedRef(arg) {
			add(fmt.Sprintf("%s: fetches url(", page))
		}
	}
	for _, m := range cssImgSetRe.FindAllStringSubmatch(clean, -1) {
		for _, part := range splitCSSArgs(strings.TrimSpace(m[1])) {
			tok := strings.TrimSpace(part)
			if tok == "" {
				continue
			}
			first := tok
			if idx := strings.IndexAny(tok, " \t\n\r"); idx >= 0 {
				first = tok[:idx]
			}
			first = strings.Trim(first, `"'`)
			if !isSelfContainedRef(first) {
				add(fmt.Sprintf("%s: fetches image-set(", page))
			}
		}
	}
	if cssImportRe.MatchString(clean) {
		add(fmt.Sprintf("%s: fetches @import", page))
	}
}

func hasUnsafeByte(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] <= 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func isLocalMockupForm(s string) bool {
	const prefix = "mockup/"
	if len(s) <= len(prefix) || !strings.HasPrefix(strings.ToLower(s), prefix) {
		return false
	}
	if strings.ContainsAny(s, `:\`) || strings.Contains(s, "//") || strings.Contains(s, "..") || hasUnsafeByte(s) {
		return false
	}
	pathPart := s
	if idx := strings.IndexAny(s, "?#"); idx >= 0 {
		pathPart = s[:idx]
	}
	return len(pathPart) > len(prefix)
}

func isLocalMockupHref(raw string) bool {
	v := strings.TrimSpace(raw)
	if v == "" || hasUnsafeByte(v) || !isLocalMockupForm(v) {
		return false
	}
	h := html.UnescapeString(v)
	if !isLocalMockupForm(h) {
		return false
	}
	u, err := url.PathUnescape(h)
	if err != nil || !isLocalMockupForm(u) {
		return false
	}
	if u != h && strings.Contains(u, "%") {
		return false
	}
	return true
}

func checkSelfContainedTags(stripped string, tags []htmlTag, page string, add func(string)) {
	for _, t := range tags {
		if t.closing {
			continue
		}
		if t.name == "meta" {
			if he, ok := t.attr("http-equiv"); ok && strings.EqualFold(strings.TrimSpace(he), "refresh") {
				add(fmt.Sprintf("%s: refreshes to another page", page))
			}
		}
		if t.name == "script" {
			add(fmt.Sprintf("%s: runs a <script>", page))
		}
		if t.name == "iframe" {
			add(fmt.Sprintf("%s: embeds an <iframe>", page))
		}
		for _, a := range t.attrs {
			if strings.HasPrefix(a.name, "on") && len(a.name) > 2 {
				add(fmt.Sprintf("%s: runs an event handler (%s)", page, a.name))
			}
			if a.name == "style" {
				checkCSS(a.value, page, add)
			}
			if slices.Contains(FetchAttrs, a.name) {
				val := strings.TrimSpace(a.value)
				if isSelfContainedRef(val) {
					continue
				}
				if t.name == "a" && a.name == "href" && isLocalMockupHref(val) {
					continue
				}
				add(fmt.Sprintf("%s: fetches %s=%q", page, a.name, val))
			}
		}
	}

	for _, m := range styleBlockRe.FindAllStringSubmatch(stripped, -1) {
		checkCSS(m[1], page, add)
	}

	// Strip xmlns/xmlns:* only inside tags, reject any remaining "://".
	var withoutXMLNS strings.Builder
	cursor := 0
	for _, t := range tags {
		withoutXMLNS.WriteString(stripped[cursor:t.start])
		withoutXMLNS.WriteString(xmlnsAttrRe.ReplaceAllString(stripped[t.start:t.end], ""))
		cursor = t.end
	}
	withoutXMLNS.WriteString(stripped[cursor:])
	for _, match := range urlBackstopRe.FindAllString(withoutXMLNS.String(), -1) {
		add(fmt.Sprintf("%s: names a web address (%s)", page, match))
	}
}

// CheckSelfContained validates that htmlSrc fetches no external or disallowed local resources, returning "<page>: <reason>" problems.
func CheckSelfContained(htmlSrc, page string) []string {
	stripped := htmlCommentRe.ReplaceAllString(htmlSrc, "")
	tags := scanTags(stripped)
	var problems []string
	seen := map[string]bool{}
	add := func(msg string) {
		if !seen[msg] {
			seen[msg] = true
			problems = append(problems, msg)
		}
	}
	checkSelfContainedTags(stripped, tags, page, add)
	return problems
}

// Check validates html against the contract hash and touched module paths,
// returning one "<page>: <reason>" line per problem.
func Check(html, page, hash string, touched []string) []string {
	stripped := htmlCommentRe.ReplaceAllString(html, "")
	tags := scanTags(stripped)

	var problems []string
	seen := map[string]bool{}
	add := func(msg string) {
		if !seen[msg] {
			seen[msg] = true
			problems = append(problems, msg)
		}
	}

	// 1. zn-contract meta tag
	var metaVals []string
	for _, t := range tags {
		if t.closing || t.name != "meta" {
			continue
		}
		if name, ok := t.attr("name"); ok && strings.EqualFold(strings.TrimSpace(name), "zn-contract") {
			val, _ := t.attr("content")
			metaVals = append(metaVals, strings.TrimSpace(val))
		}
	}
	switch len(metaVals) {
	case 0:
		add(fmt.Sprintf(`%s: has no <meta name="zn-contract" content="..."> tag`, page))
	case 1:
		got := metaVals[0]
		if !sha256Re.MatchString(got) {
			add(fmt.Sprintf("%s: zn-contract content %q is not a sha256", page, got))
		} else if !strings.EqualFold(got, hash) {
			add(fmt.Sprintf("%s: explains contract %s, not %s", page, strings.ToLower(shortHash(got)), strings.ToLower(shortHash(hash))))
		}
	default:
		add(fmt.Sprintf("%s: has %d zn-contract meta tags", page, len(metaVals)))
	}

	// 2. Required sections, multiplicity, and order
	type secHit struct {
		idx  int
		body string
	}
	secHits := map[string][]secHit{}
	for i, t := range tags {
		if t.closing || t.name != "section" {
			continue
		}
		id, ok := t.attr("id")
		if !ok {
			continue
		}
		lid := strings.ToLower(strings.TrimSpace(id))
		if slices.Contains(Sections, lid) {
			secHits[lid] = append(secHits[lid], secHit{idx: i, body: elementBody(stripped, tags, i)})
		}
	}
	allSingle := true
	for _, id := range Sections {
		hits := secHits[id]
		switch len(hits) {
		case 0:
			allSingle = false
			add(fmt.Sprintf(`%s: has no <section id="%s">`, page, id))
		case 1:
		default:
			allSingle = false
			add(fmt.Sprintf(`%s: has %d <section id="%s"> blocks`, page, len(hits), id))
		}
	}
	if allSingle {
		prev := -1
		for _, id := range Sections {
			cur := secHits[id][0].idx
			if cur < prev {
				add(fmt.Sprintf("%s: its sections are out of order", page))
				break
			}
			prev = cur
		}
	}

	// 3. Inline SVG diagrams in before/after and distinctness
	diagramNorm := map[string]string{}
	for _, id := range Diagrams {
		hits := secHits[id]
		if len(hits) == 0 {
			continue
		}
		m := svgBlockRe.FindStringSubmatch(hits[0].body)
		if m == nil {
			add(fmt.Sprintf(`%s: <section id="%s"> has no inline <svg> diagram`, page, id))
			continue
		}
		norm := strings.ToLower(wsRe.ReplaceAllString(m[1], ""))
		diagramNorm[id] = norm
	}
	if len(diagramNorm) == len(Diagrams) && diagramNorm["before"] == diagramNorm["after"] {
		add(fmt.Sprintf("%s: the before and after diagrams are the same picture", page))
	}

	// 4. Touched modules in <section id="changes">
	if hits := secHits["changes"]; len(hits) > 0 {
		lowBody := strings.ToLower(hits[0].body)
		for _, mod := range touched {
			if mod == "" {
				continue
			}
			if !strings.Contains(lowBody, strings.ToLower(mod)) {
				add(fmt.Sprintf(`%s: <section id="changes"> does not name %s`, page, mod))
			}
		}
	}

	// 5. Choices with pros and cons in <section id="choices">
	if hits := secHits["choices"]; len(hits) > 0 {
		cBody := hits[0].body
		cTags := scanTags(cBody)
		var choiceBodies []string
		for i, t := range cTags {
			if t.closing {
				continue
			}
			if t.hasClass("choice") {
				choiceBodies = append(choiceBodies, elementBody(cBody, cTags, i))
			}
		}
		if len(choiceBodies) == 0 {
			add(fmt.Sprintf(`%s: <section id="choices"> has no class="choice" block`, page))
		} else {
			for n, cb := range choiceBodies {
				innerTags := scanTags(cb)
				hasPros, hasCons := false, false
				for _, it := range innerTags {
					if it.closing {
						continue
					}
					if it.hasClass("pros") {
						hasPros = true
					}
					if it.hasClass("cons") {
						hasCons = true
					}
				}
				if !hasPros {
					add(fmt.Sprintf(`%s: choice %d in <section id="choices"> has no class="pros" list`, page, n+1))
				}
				if !hasCons {
					add(fmt.Sprintf(`%s: choice %d in <section id="choices"> has no class="cons" list`, page, n+1))
				}
			}
		}
	}

	// 6. Placeholder & self-containment scan across all tags
	for _, t := range tags {
		if t.closing {
			continue
		}
		if t.hasClass(FillClass) {
			add(fmt.Sprintf(`%s: still has a class="%s" placeholder`, page, FillClass))
		}
	}
	checkSelfContainedTags(stripped, tags, page, add)

	return problems
}
