package termstyle

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	ansiCSIPattern = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	ansiOSCPattern = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	githubSSHRe    = regexp.MustCompile(`^git@github\.com:([^/\s]+)/([^/\s]+?)(?:\.git)?$`)
	githubHTTPSRe  = regexp.MustCompile(`^https?://github\.com/([^/\s]+)/([^/\s]+?)(?:\.git)?/?$`)
	digitsRe       = regexp.MustCompile(`^\d+$`)
	prRefRe        = regexp.MustCompile(`#(\d+)`)
)

// VisibleWidth returns the terminal column count of s excluding ANSI CSI and OSC sequences.
func VisibleWidth(s string) int {
	plain := ansiOSCPattern.ReplaceAllString(s, "")
	plain = ansiCSIPattern.ReplaceAllString(plain, "")
	return utf8.RuneCountInString(plain)
}

// PadRight pads s on the right with ASCII spaces to reach visible width.
func PadRight(s string, width int) string {
	w := VisibleWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// PadLeft pads s on the left with ASCII spaces to reach visible width.
func PadLeft(s string, width int) string {
	w := VisibleWidth(s)
	if w >= width {
		return s
	}
	return strings.Repeat(" ", width-w) + s
}

// Truncate shortens plain text s to at most maxWidth runes using an ellipsis without splitting UTF-8 runes.
func Truncate(s string, maxWidth int, unicode bool) string {
	if maxWidth <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxWidth {
		return s
	}
	ell := "..."
	if unicode {
		ell = "…"
	}
	ellRunes := utf8.RuneCountInString(ell)
	if maxWidth <= ellRunes {
		return string([]rune(ell)[:maxWidth])
	}
	return string(runes[:maxWidth-ellRunes]) + ell
}

func sanitizeURL(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c < 0x20 || c == 0x7f {
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Hyperlink wraps label in an OSC 8 hyperlink when p.Hyperlinks is true and url is non-empty.
func (p Profile) Hyperlink(rawURL, label string) string {
	if !p.Hyperlinks || rawURL == "" || label == "" {
		return label
	}
	clean := sanitizeURL(rawURL)
	if clean == "" {
		return label
	}
	return "\x1b]8;;" + clean + "\x07" + label + "\x1b]8;;\x07"
}

// FileURL converts an absolute filesystem path into an RFC 3986 path-escaped file:// URL.
func FileURL(absPath string) string {
	if absPath == "" {
		return ""
	}
	slashed := strings.ReplaceAll(absPath, "\\", "/")
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	parts := strings.Split(slashed, "/")
	for i, seg := range parts {
		parts[i] = url.PathEscape(seg)
	}
	return "file://" + strings.Join(parts, "/")
}

// PRURL converts a local GitHub SSH or HTTPS remote URL and PR number into a pull-request URL, or "" otherwise.
func PRURL(remoteURL, prNum string) string {
	r := strings.TrimSpace(remoteURL)
	n := strings.TrimPrefix(strings.TrimSpace(prNum), "#")
	if r == "" || !digitsRe.MatchString(n) {
		return ""
	}
	if m := githubSSHRe.FindStringSubmatch(r); m != nil {
		return "https://github.com/" + m[1] + "/" + m[2] + "/pull/" + n
	}
	if m := githubHTTPSRe.FindStringSubmatch(r); m != nil {
		return "https://github.com/" + m[1] + "/" + m[2] + "/pull/" + n
	}
	return ""
}

// truncateVisible shortens ANSI-styled text to at most maxWidth visible runes,
// closing any open OSC 8 hyperlink or SGR sequence before appending the ellipsis.
func truncateVisible(s string, maxWidth int, unicode bool) string {
	if maxWidth <= 0 {
		return ""
	}
	if VisibleWidth(s) <= maxWidth {
		return s
	}
	ell := "..."
	if unicode {
		ell = "…"
	}
	ellRunes := utf8.RuneCountInString(ell)
	if maxWidth <= ellRunes {
		return string([]rune(ell)[:maxWidth])
	}
	limit := maxWidth - ellRunes
	var b strings.Builder
	b.Grow(len(s))
	vis := 0
	sgrOpen := false
	oscOpen := false
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) {
			if s[i+1] == ']' {
				end := i + 2
				for end < len(s) {
					if s[end] == '\x07' {
						end++
						break
					}
					if s[end] == '\x1b' && end+1 < len(s) && s[end+1] == '\\' {
						end += 2
						break
					}
					end++
				}
				seq := s[i:end]
				b.WriteString(seq)
				if strings.HasPrefix(seq, "\x1b]8;;") {
					body := strings.TrimPrefix(seq, "\x1b]8;;")
					body = strings.TrimSuffix(body, "\x07")
					body = strings.TrimSuffix(body, "\x1b\\")
					oscOpen = body != ""
				}
				i = end
				continue
			}
			if s[i+1] == '[' {
				end := i + 2
				for end < len(s) {
					c := s[end]
					end++
					if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
						break
					}
				}
				seq := s[i:end]
				b.WriteString(seq)
				if strings.HasSuffix(seq, "m") {
					sgrOpen = seq != "\x1b[0m" && seq != "\x1b[m"
				}
				i = end
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if vis >= limit {
			break
		}
		b.WriteRune(r)
		vis++
		i += size
	}
	if oscOpen {
		b.WriteString("\x1b]8;;\x07")
	}
	if sgrOpen {
		b.WriteString("\x1b[0m")
	}
	b.WriteString(ell)
	return b.String()
}

func isPRPrefixChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '/'
}

// LinkPRs wraps #N pull-request references in text with OSC 8 GitHub PR hyperlinks
// derived offline from remoteURL when p.Hyperlinks is enabled.
func (p Profile) LinkPRs(text, remoteURL string) string {
	if !p.Hyperlinks || remoteURL == "" || !strings.Contains(text, "#") {
		return text
	}
	matches := prRefRe.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	last := 0
	for _, m := range matches {
		start, end := m[0], m[1]
		num := text[m[2]:m[3]]
		b.WriteString(text[last:start])
		if start > 0 && isPRPrefixChar(text[start-1]) {
			b.WriteString(text[start:end])
		} else if prURL := PRURL(remoteURL, num); prURL != "" {
			b.WriteString(p.Hyperlink(prURL, text[start:end]))
		} else {
			b.WriteString(text[start:end])
		}
		last = end
	}
	b.WriteString(text[last:])
	return b.String()
}

// Bar renders a clamped horizontal progress bar of width characters.
func (p Profile) Bar(filled, total, width int) string {
	if width <= 0 {
		return ""
	}
	if total <= 0 {
		total = 1
	}
	if filled < 0 {
		filled = 0
	}
	if filled > total {
		filled = total
	}
	nFilled := (filled*width + total/2) / total
	if filled > 0 && nFilled == 0 {
		nFilled = 1
	}
	if nFilled > width {
		nFilled = width
	}
	fillGlyph, emptyGlyph := "#", "-"
	if p.Unicode {
		fillGlyph, emptyGlyph = "█", "░"
	}
	left := strings.Repeat(fillGlyph, nFilled)
	right := strings.Repeat(emptyGlyph, width-nFilled)
	if !p.Color {
		return left + right
	}
	var b strings.Builder
	if left != "" {
		b.WriteString(p.Green(left))
	}
	if right != "" {
		b.WriteString(p.Dim(right))
	}
	return b.String()
}

// Rule renders a horizontal divider line of width characters.
func (p Profile) Rule(width int) string {
	if width <= 0 {
		return ""
	}
	glyph := "-"
	if p.Unicode {
		glyph = "─"
	}
	return p.Dim(strings.Repeat(glyph, width))
}

// Ellipsis returns the Unicode or ASCII ellipsis glyph.
func (p Profile) Ellipsis() string {
	if p.Unicode {
		return "…"
	}
	return "..."
}

// Bullet returns the Unicode or ASCII bullet separator glyph.
func (p Profile) Bullet() string {
	if p.Unicode {
		return "•"
	}
	return "*"
}

// Dash returns the Unicode or ASCII placeholder dash glyph.
func (p Profile) Dash() string {
	if p.Unicode {
		return "—"
	}
	return "-"
}

// Column configures one column of RenderTable.
type Column struct {
	Header     string
	AlignRight bool
	MinWidth   int
	MaxWidth   int
	Flex       bool
}

// RenderTable lays out cols and rows within p.Width, shrinking and truncating the Flex column if needed.
func (p Profile) RenderTable(cols []Column, rows [][]string) string {
	if len(cols) == 0 {
		return ""
	}
	widths := make([]int, len(cols))
	flexIdx := -1
	for i, c := range cols {
		w := VisibleWidth(c.Header)
		if c.MinWidth > w {
			w = c.MinWidth
		}
		for _, r := range rows {
			if i < len(r) {
				if rw := VisibleWidth(r[i]); rw > w {
					w = rw
				}
			}
		}
		if c.MaxWidth > 0 && w > c.MaxWidth {
			w = c.MaxWidth
		}
		widths[i] = w
		if c.Flex {
			flexIdx = i
		}
	}
	sepWidth := 2 * (len(cols) - 1)
	totalWidth := sepWidth
	for _, w := range widths {
		totalWidth += w
	}
	if flexIdx >= 0 && p.Width > 0 && totalWidth > p.Width {
		excess := totalWidth - p.Width
		target := widths[flexIdx] - excess
		minW := cols[flexIdx].MinWidth
		if minW < 4 {
			minW = 4
		}
		if target < minW {
			target = minW
		}
		widths[flexIdx] = target
	}

	var b strings.Builder
	// Header row
	for i, c := range cols {
		if i > 0 {
			b.WriteString("  ")
		}
		cell := c.Header
		if c.AlignRight {
			cell = PadLeft(cell, widths[i])
		} else {
			cell = PadRight(cell, widths[i])
		}
		b.WriteString(p.Dim(cell))
	}
	b.WriteByte('\n')

	for _, r := range rows {
		for i, c := range cols {
			if i > 0 {
				b.WriteString("  ")
			}
			cell := ""
			if i < len(r) {
				cell = r[i]
			}
			if VisibleWidth(cell) > widths[i] && i == flexIdx {
				cell = truncateVisible(cell, widths[i], p.Unicode)
			}
			if c.AlignRight {
				cell = PadLeft(cell, widths[i])
			} else {
				cell = PadRight(cell, widths[i])
			}
			b.WriteString(cell)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
