package explainer

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	stdhtml "html"
	"io"
	"regexp"
	"strings"
)

// MaxSVGBytes caps each sanitized inline SVG diagram embedded into approvals.json.
const MaxSVGBytes = 64 << 10

// Choice is one extracted choice block (title, pros, cons) from <section id="choices">.
type Choice struct {
	Title string   `json:"title"`
	Pros  []string `json:"pros"`
	Cons  []string `json:"cons"`
}

// View is the validated, script-free summary of <issue-dir>/explainer.html for approvals.json and web views.
type View struct {
	Valid     bool     `json:"valid"`
	Problems  []string `json:"problems,omitempty"`
	Contract  string   `json:"contract,omitempty"`
	Idea      string   `json:"idea,omitempty"`
	BeforeSVG string   `json:"beforeSvg,omitempty"`
	AfterSVG  string   `json:"afterSvg,omitempty"`
	Changes   []string `json:"changes,omitempty"`
	Choices   []Choice `json:"choices,omitempty"`
}

const (
	svgNS   = "http://www.w3.org/2000/svg"
	xlinkNS = "http://www.w3.org/1999/xlink"
)

var allowedSVGTags = map[string]bool{
	"svg":            true,
	"g":              true,
	"defs":           true,
	"title":          true,
	"desc":           true,
	"rect":           true,
	"circle":         true,
	"ellipse":        true,
	"line":           true,
	"polyline":       true,
	"polygon":        true,
	"path":           true,
	"text":           true,
	"tspan":          true,
	"marker":         true,
	"linearGradient": true,
	"radialGradient": true,
	"stop":           true,
	"clipPath":       true,
	"pattern":        true,
	"symbol":         true,
	"use":            true,
}

var allowedSVGAttrs = map[string]bool{
	"xmlns":               true,
	"xmlns:xlink":         true,
	"viewBox":             true,
	"width":               true,
	"height":              true,
	"preserveAspectRatio": true,
	"id":                  true,
	"class":               true,
	"role":                true,
	"aria-label":          true,
	"aria-hidden":         true,
	"x":                   true,
	"y":                   true,
	"x1":                  true,
	"y1":                  true,
	"x2":                  true,
	"y2":                  true,
	"cx":                  true,
	"cy":                  true,
	"r":                   true,
	"rx":                  true,
	"ry":                  true,
	"d":                   true,
	"points":              true,
	"transform":           true,
	"fill":                true,
	"fill-opacity":        true,
	"fill-rule":           true,
	"stroke":              true,
	"stroke-width":        true,
	"stroke-opacity":      true,
	"stroke-dasharray":    true,
	"stroke-dashoffset":   true,
	"stroke-linecap":      true,
	"stroke-linejoin":     true,
	"opacity":             true,
	"font-family":         true,
	"font-size":           true,
	"font-weight":         true,
	"font-style":          true,
	"text-anchor":         true,
	"dominant-baseline":   true,
	"dx":                  true,
	"dy":                  true,
	"letter-spacing":      true,
	"marker-start":        true,
	"marker-mid":          true,
	"marker-end":          true,
	"markerWidth":         true,
	"markerHeight":        true,
	"refX":                true,
	"refY":                true,
	"orient":              true,
	"markerUnits":         true,
	"offset":              true,
	"stop-color":          true,
	"stop-opacity":        true,
	"gradientUnits":       true,
	"gradientTransform":   true,
	"clip-path":           true,
	"clip-rule":           true,
	"href":                true,
	"xlink:href":          true,
}

var svgEntities = map[string]string{
	"rarr":   "\u2192",
	"larr":   "\u2190",
	"uarr":   "\u2191",
	"darr":   "\u2193",
	"nbsp":   "\u00a0",
	"mdash":  "\u2014",
	"ndash":  "\u2013",
	"middot": "\u00b7",
	"bull":   "\u2022",
	"times":  "\u00d7",
	"check":  "\u2713",
}

var (
	svgFragRefRe  = regexp.MustCompile(`^#[A-Za-z_][A-Za-z0-9_-]*$`)
	svgURLCallRe  = regexp.MustCompile(`(?i)url\s*\([^)]*\)`)
	svgSafeURLRe  = regexp.MustCompile(`^url\(#[-A-Za-z0-9_]+\)$`)
	svgFullRe     = regexp.MustCompile(`(?is)<svg\b[^>]*>.*?</svg\s*>`)
	blockBreakRe  = regexp.MustCompile(`(?i)</?(?:p|div|li|br|h[1-6]|tr|ul|ol|figure|figcaption)\b[^>]*>`)
	anyTagRe      = regexp.MustCompile(`(?s)<[^>]+>`)
	leadingH2Re   = regexp.MustCompile(`(?is)^\s*<h2\b[^>]*>.*?</h2\s*>`)
	multiSpaceRe  = regexp.MustCompile(`[ \t\f\r]+`)
	multiLineRe   = regexp.MustCompile(`\n[ \t]*\n+`)
	unsafeSchemeR = regexp.MustCompile(`(?i)(://|javascript:|vbscript:|data:)`)
)

func svgAttrName(a xml.Attr) (string, error) {
	if a.Name.Space == "" {
		return a.Name.Local, nil
	}
	if a.Name.Space == "xmlns" {
		return "xmlns:" + a.Name.Local, nil
	}
	if a.Name.Space == "xlink" || a.Name.Space == xlinkNS {
		return "xlink:" + a.Name.Local, nil
	}
	if a.Name.Space == svgNS {
		return a.Name.Local, nil
	}
	return "", fmt.Errorf("disallowed SVG attribute namespace %q on %q", a.Name.Space, a.Name.Local)
}

func validateSVGAttr(tag, name, val string) error {
	low := strings.ToLower(name)
	if strings.HasPrefix(low, "on") && len(low) > 2 {
		return fmt.Errorf("disallowed SVG event handler attribute %q", name)
	}
	if low == "style" {
		return fmt.Errorf("disallowed SVG attribute %q", name)
	}
	if !allowedSVGAttrs[name] {
		return fmt.Errorf("disallowed SVG attribute %q", name)
	}
	switch name {
	case "xmlns":
		if tag != "svg" || val != svgNS {
			return fmt.Errorf("disallowed SVG xmlns %q on <%s>", val, tag)
		}
		return nil
	case "xmlns:xlink":
		if tag != "svg" || val != xlinkNS {
			return fmt.Errorf("disallowed SVG xmlns:xlink %q on <%s>", val, tag)
		}
		return nil
	case "href", "xlink:href":
		if !svgFragRefRe.MatchString(strings.TrimSpace(val)) {
			return fmt.Errorf("disallowed SVG %s value %q", name, val)
		}
		return nil
	}
	if unsafeSchemeR.MatchString(val) {
		return fmt.Errorf("disallowed URL scheme in SVG attribute %q", name)
	}
	if matches := svgURLCallRe.FindAllString(val, -1); len(matches) > 0 {
		for _, m := range matches {
			if !svgSafeURLRe.MatchString(strings.TrimSpace(m)) {
				return fmt.Errorf("disallowed url() reference in SVG attribute %q: %q", name, m)
			}
		}
	}
	return nil
}

// SanitizeSVG validates and canonically re-serializes one inline <svg> element under a strict tag/attribute allowlist.
func SanitizeSVG(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("SVG is empty")
	}
	if len(trimmed) > MaxSVGBytes {
		return "", fmt.Errorf("SVG exceeds %d bytes", MaxSVGBytes)
	}
	dec := xml.NewDecoder(strings.NewReader(trimmed))
	dec.Strict = true
	dec.Entity = svgEntities

	var out bytes.Buffer
	var stack []string
	sawRoot := false
	rootClosed := false

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("invalid SVG XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return "", errors.New("disallowed SVG XML directive")
		case xml.ProcInst:
			return "", errors.New("disallowed SVG processing instruction")
		case xml.Comment:
			continue
		case xml.CharData:
			if len(stack) == 0 {
				if len(bytes.TrimSpace(t)) > 0 {
					return "", errors.New("unexpected text outside <svg>")
				}
				continue
			}
			if err := xml.EscapeText(&out, t); err != nil {
				return "", fmt.Errorf("escape SVG text: %w", err)
			}
		case xml.StartElement:
			tag := t.Name.Local
			if !allowedSVGTags[tag] {
				return "", fmt.Errorf("disallowed SVG tag <%s>", tag)
			}
			if len(stack) == 0 {
				if sawRoot || tag != "svg" {
					return "", fmt.Errorf("SVG root element must be a single <svg>, got <%s>", tag)
				}
				sawRoot = true
			}
			if rootClosed {
				return "", errors.New("unexpected element after closing </svg>")
			}
			out.WriteByte('<')
			out.WriteString(tag)
			for _, a := range t.Attr {
				name, nerr := svgAttrName(a)
				if nerr != nil {
					return "", nerr
				}
				if verr := validateSVGAttr(tag, name, a.Value); verr != nil {
					return "", verr
				}
				out.WriteByte(' ')
				out.WriteString(name)
				out.WriteString(`="`)
				if err := xml.EscapeText(&out, []byte(a.Value)); err != nil {
					return "", fmt.Errorf("escape SVG attribute %q: %w", name, err)
				}
				out.WriteByte('"')
			}
			out.WriteByte('>')
			stack = append(stack, tag)
		case xml.EndElement:
			tag := t.Name.Local
			if len(stack) == 0 || stack[len(stack)-1] != tag {
				return "", fmt.Errorf("mismatched SVG closing tag </%s>", tag)
			}
			stack = stack[:len(stack)-1]
			out.WriteString("</")
			out.WriteString(tag)
			out.WriteByte('>')
			if len(stack) == 0 {
				rootClosed = true
			}
		}
		if out.Len() > MaxSVGBytes {
			return "", fmt.Errorf("sanitized SVG exceeds %d bytes", MaxSVGBytes)
		}
	}
	if !sawRoot || !rootClosed || len(stack) != 0 {
		return "", errors.New("incomplete <svg> element")
	}
	return out.String(), nil
}

func htmlPlainText(fragment string) string {
	s := blockBreakRe.ReplaceAllString(fragment, "\n")
	s = anyTagRe.ReplaceAllString(s, "")
	s = stdhtml.UnescapeString(s)
	lines := strings.Split(s, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(multiSpaceRe.ReplaceAllString(line, " "))
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	res := strings.Join(cleaned, "\n")
	res = multiLineRe.ReplaceAllString(res, "\n")
	return strings.TrimSpace(res)
}

func extractListItems(fragment string) []string {
	tags := scanTags(fragment)
	items := []string{}
	for i, t := range tags {
		if t.closing || t.name != "li" {
			continue
		}
		txt := htmlPlainText(elementBody(fragment, tags, i))
		if txt != "" {
			items = append(items, txt)
		}
	}
	return items
}

func extractChanges(body string) []string {
	items := extractListItems(body)
	if len(items) > 0 {
		return items
	}
	noH2 := leadingH2Re.ReplaceAllString(body, "")
	plain := htmlPlainText(noH2)
	out := []string{}
	for _, line := range strings.Split(plain, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func extractChoiceTitle(body string, index int) string {
	tags := scanTags(body)
	for i, t := range tags {
		if t.closing {
			continue
		}
		if t.hasClass("pros") || t.hasClass("cons") {
			break
		}
		if t.name == "h3" || t.name == "h4" || t.name == "strong" {
			txt := htmlPlainText(elementBody(body, tags, i))
			if txt != "" {
				return txt
			}
		}
	}
	return fmt.Sprintf("Choice %d", index+1)
}

func extractChoices(body string) []Choice {
	tags := scanTags(body)
	out := []Choice{}
	for i, t := range tags {
		if t.closing || !t.hasClass("choice") {
			continue
		}
		cb := elementBody(body, tags, i)
		inner := scanTags(cb)
		pros := []string{}
		cons := []string{}
		for j, it := range inner {
			if it.closing {
				continue
			}
			if it.hasClass("pros") {
				ib := elementBody(cb, inner, j)
				if li := extractListItems(ib); len(li) > 0 {
					pros = append(pros, li...)
				} else if txt := htmlPlainText(ib); txt != "" {
					pros = append(pros, txt)
				}
			}
			if it.hasClass("cons") {
				ib := elementBody(cb, inner, j)
				if li := extractListItems(ib); len(li) > 0 {
					cons = append(cons, li...)
				} else if txt := htmlPlainText(ib); txt != "" {
					cons = append(cons, txt)
				}
			}
		}
		out = append(out, Choice{
			Title: extractChoiceTitle(cb, len(out)),
			Pros:  pros,
			Cons:  cons,
		})
	}
	return out
}

// Extract validates html via Check and extracts the five structured sections when valid, failing closed otherwise.
func Extract(path, html, hash string, touched []string) View {
	if problems := Check(html, path, hash, touched); len(problems) > 0 {
		return View{Valid: false, Problems: problems}
	}
	stripped := htmlCommentRe.ReplaceAllString(html, "")
	tags := scanTags(stripped)
	secBodies := map[string]string{}
	for i, t := range tags {
		if t.closing || t.name != "section" {
			continue
		}
		if id, ok := t.attr("id"); ok {
			lid := strings.ToLower(strings.TrimSpace(id))
			if _, exists := secBodies[lid]; !exists {
				secBodies[lid] = elementBody(stripped, tags, i)
			}
		}
	}
	beforeRaw := svgFullRe.FindString(secBodies["before"])
	beforeSVG, err := SanitizeSVG(beforeRaw)
	if err != nil {
		return View{Valid: false, Problems: []string{fmt.Sprintf("%s: %s", path, err.Error())}}
	}
	afterRaw := svgFullRe.FindString(secBodies["after"])
	afterSVG, err := SanitizeSVG(afterRaw)
	if err != nil {
		return View{Valid: false, Problems: []string{fmt.Sprintf("%s: %s", path, err.Error())}}
	}
	ideaBody := leadingH2Re.ReplaceAllString(secBodies["idea"], "")
	return View{
		Valid:     true,
		Contract:  strings.ToLower(strings.TrimSpace(hash)),
		Idea:      htmlPlainText(ideaBody),
		BeforeSVG: beforeSVG,
		AfterSVG:  afterSVG,
		Changes:   extractChanges(secBodies["changes"]),
		Choices:   extractChoices(secBodies["choices"]),
	}
}
