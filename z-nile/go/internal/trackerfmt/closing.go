package trackerfmt

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	shaTokenRe         = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	issueIDTokenRe     = regexp.MustCompile(`^[fdc][0-9]{4}$`)
	fenceLineRe        = regexp.MustCompile(`^[ \t]*(` + "`" + `{3,}|~{3,})`)
	solBulletDashRe    = regexp.MustCompile(`^[-*]\s+(.+)$`)
	solBulletNumRe     = regexp.MustCompile(`^\d+\.\s+(.+)$`)
	solListPrefixRe    = regexp.MustCompile(`^(?:[-*+]\s+|\d+\.\s+)`)
	solWSCollapseRe    = regexp.MustCompile(`\s+`)
	knownAbbreviations = map[string]bool{
		"e.g.": true,
		"i.e.": true,
		"vs.":  true,
	}
)

// ParseCloses parses an optional top-level Closes: directive from a raft document (frontmatter or body).
func ParseCloses(docText string) (commits []string, isClosing bool, err error) {
	return parseDirectiveList(docText, "Closes", true, shaTokenRe, strings.ToLower, false)
}

// ParseRead parses an optional top-level Read: directive from a review markdown file's body.
func ParseRead(reviewText string) (commits []string, hasRead bool, err error) {
	return parseDirectiveList(reviewText, "Read", false, shaTokenRe, strings.ToLower, false)
}

// ParseSplit parses an optional top-level Split: directive from an issue document (frontmatter or body).
func ParseSplit(docText string) (others []string, isSplit bool, err error) {
	return parseDirectiveList(docText, "Split", true, issueIDTokenRe, func(s string) string { return s }, true)
}

func parseDirectiveList(text, name string, allowFrontmatter bool, tokenRe *regexp.Regexp, normalize func(string) string, rejectDupTokens bool) ([]string, bool, error) {
	norm := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(norm, "\n")

	fmEnd := -1
	if len(lines) > 0 && lines[0] == "---" {
		for i := 1; i < len(lines); i++ {
			if lines[i] == "---" {
				fmEnd = i
				break
			}
		}
	}

	prefix := name + ":"
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	inComment := false
	found := false
	rawVal := ""

	for i, line := range lines {
		inFM := fmEnd > 0 && i >= 0 && i <= fmEnd
		if inFM {
			if !allowFrontmatter || i == 0 || i == fmEnd {
				continue
			}
			if strings.HasPrefix(line, prefix) {
				if found {
					return nil, true, fmt.Errorf("duplicate %s: line", name)
				}
				found = true
				rawVal = strings.TrimSpace(line[len(prefix):])
			}
			continue
		}

		// Outside YAML frontmatter: skip fenced code blocks and HTML comments.
		if inComment {
			end := strings.Index(line, "-->")
			if end < 0 {
				continue
			}
			line = line[end+3:]
			inComment = false
		}
		if inFence {
			if m := fenceLineRe.FindStringSubmatch(line); m != nil && m[1][0] == fenceChar && len(m[1]) >= fenceLen {
				trimmed := strings.TrimSpace(line)
				if strings.TrimLeft(trimmed, string(fenceChar)) == "" {
					inFence = false
				}
			}
			continue
		}
		cleaned, nextComment := stripHTMLCommentsLine(line, false)
		inComment = nextComment
		if m := fenceLineRe.FindStringSubmatch(cleaned); m != nil {
			inFence = true
			fenceChar = m[1][0]
			fenceLen = len(m[1])
			continue
		}
		if strings.HasPrefix(cleaned, prefix) {
			if found {
				return nil, true, fmt.Errorf("duplicate %s: line", name)
			}
			found = true
			rawVal = strings.TrimSpace(cleaned[len(prefix):])
		}
	}

	if !found {
		return nil, false, nil
	}
	if rawVal == "" {
		return nil, true, fmt.Errorf("%s: value is empty", name)
	}
	tokens, err := splitDirectiveTokens(name, rawVal)
	if err != nil {
		return nil, true, err
	}
	out := make([]string, 0, len(tokens))
	seen := make(map[string]bool, len(tokens))
	for _, tok := range tokens {
		if !tokenRe.MatchString(tok) {
			return nil, true, fmt.Errorf("%s: invalid token %q", name, tok)
		}
		n := normalize(tok)
		if seen[n] {
			if rejectDupTokens {
				return nil, true, fmt.Errorf("%s: duplicate ID %q", name, n)
			}
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, true, fmt.Errorf("%s: value is empty", name)
	}
	return out, true, nil
}

func splitDirectiveTokens(name, raw string) ([]string, error) {
	var tokens []string
	var cur strings.Builder
	expectToken := true
	sawComma := false
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
			expectToken = false
			sawComma = false
		}
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c == ' ' || c == '\t':
			flush()
		case c == ',':
			if cur.Len() == 0 && (len(tokens) == 0 || sawComma) {
				return nil, fmt.Errorf("%s: empty token in %q", name, raw)
			}
			flush()
			expectToken = true
			sawComma = true
		default:
			cur.WriteByte(c)
			expectToken = false
			sawComma = false
		}
	}
	flush()
	if expectToken || sawComma {
		return nil, fmt.Errorf("%s: trailing punctuation in %q", name, raw)
	}
	return tokens, nil
}

func stripHTMLCommentsLine(line string, inComment bool) (string, bool) {
	var b strings.Builder
	rest := line
	for len(rest) > 0 {
		if inComment {
			end := strings.Index(rest, "-->")
			if end < 0 {
				return b.String(), true
			}
			rest = rest[end+3:]
			inComment = false
			continue
		}
		start := strings.Index(rest, "<!--")
		if start < 0 {
			b.WriteString(rest)
			return b.String(), false
		}
		b.WriteString(rest[:start])
		rest = rest[start+4:]
		inComment = true
	}
	return b.String(), inComment
}

// SubjectMatchesMember reports whether commitSubject begins with any member ID followed by ':' or ' '.
func SubjectMatchesMember(subject string, memberIDs []string) (matchedID string, ok bool) {
	for _, id := range memberIDs {
		if id == "" {
			continue
		}
		if strings.HasPrefix(subject, id+":") || strings.HasPrefix(subject, id+" ") {
			return id, true
		}
	}
	return "", false
}

// MissingCommitSHAs returns expected SHAs not present in seen (both slices of resolved full lowercase hex SHAs).
func MissingCommitSHAs(expected, seen []string) []string {
	seenSet := make(map[string]bool, len(seen))
	for _, s := range seen {
		seenSet[strings.ToLower(s)] = true
	}
	var missing []string
	added := make(map[string]bool, len(expected))
	for _, e := range expected {
		low := strings.ToLower(e)
		if !seenSet[low] && !added[low] {
			added[low] = true
			missing = append(missing, low)
		}
	}
	return missing
}

func isAnnotationLine(trimmed string) bool {
	s := solListPrefixRe.ReplaceAllString(trimmed, "")
	s = strings.TrimLeft(s, " \t")
	s = strings.TrimPrefix(s, "**")
	return strings.HasPrefix(s, "(Added in prep") ||
		strings.HasPrefix(s, "Decided with the user") ||
		strings.HasPrefix(s, "Scope decision (user,")
}

func hasTopLevelH2(docText string) bool {
	norm := strings.ReplaceAll(strings.ReplaceAll(docText, "\r\n", "\n"), "\r", "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	inComment := false
	for _, line := range strings.Split(norm, "\n") {
		if inComment {
			end := strings.Index(line, "-->")
			if end < 0 {
				continue
			}
			line = line[end+3:]
			inComment = false
		}
		if inFence {
			if m := fenceLineRe.FindStringSubmatch(line); m != nil && m[1][0] == fenceChar && len(m[1]) >= fenceLen {
				trimmed := strings.TrimSpace(line)
				if strings.TrimLeft(trimmed, string(fenceChar)) == "" {
					inFence = false
				}
			}
			continue
		}
		cleaned, nextComment := stripHTMLCommentsLine(line, false)
		inComment = nextComment
		if m := fenceLineRe.FindStringSubmatch(cleaned); m != nil {
			inFence = true
			fenceChar = m[1][0]
			fenceLen = len(m[1])
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(cleaned), "## ") {
			return true
		}
	}
	return false
}

func solutionBodyText(docText string) (string, bool) {
	norm := strings.ReplaceAll(strings.ReplaceAll(docText, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(norm, "\n")
	collecting := false
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	inComment := false
	var buf []string
	for _, line := range lines {
		raw := line
		if inComment {
			end := strings.Index(line, "-->")
			if end < 0 {
				if collecting {
					buf = append(buf, raw)
				}
				continue
			}
			line = line[end+3:]
			inComment = false
		}
		if inFence {
			if m := fenceLineRe.FindStringSubmatch(line); m != nil && m[1][0] == fenceChar && len(m[1]) >= fenceLen {
				trimmed := strings.TrimSpace(line)
				if strings.TrimLeft(trimmed, string(fenceChar)) == "" {
					inFence = false
				}
			}
			if collecting {
				buf = append(buf, raw)
			}
			continue
		}
		cleaned, nextComment := stripHTMLCommentsLine(line, false)
		inComment = nextComment
		if m := fenceLineRe.FindStringSubmatch(cleaned); m != nil {
			inFence = true
			fenceChar = m[1][0]
			fenceLen = len(m[1])
			if collecting {
				buf = append(buf, raw)
			}
			continue
		}
		trimmed := strings.TrimSpace(cleaned)
		if strings.HasPrefix(trimmed, "## ") {
			if collecting {
				break
			}
			if strings.EqualFold(trimmed, "## solution") {
				collecting = true
			}
			continue
		}
		if collecting {
			buf = append(buf, raw)
		}
	}
	if !collecting {
		return "", false
	}
	return strings.Join(buf, "\n"), true
}

func solutionBlocks(body string) []string {
	var blocks []string
	var cur []string
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	inComment := false
	flush := func() {
		if len(cur) > 0 {
			joined := strings.TrimSpace(solWSCollapseRe.ReplaceAllString(strings.Join(cur, " "), " "))
			if joined != "" && joined != "-" {
				blocks = append(blocks, joined)
			}
			cur = cur[:0]
		}
	}
	for _, raw := range strings.Split(body, "\n") {
		line := raw
		if inComment {
			end := strings.Index(line, "-->")
			if end < 0 {
				continue
			}
			line = line[end+3:]
			inComment = false
		}
		if inFence {
			if m := fenceLineRe.FindStringSubmatch(line); m != nil && m[1][0] == fenceChar && len(m[1]) >= fenceLen {
				trimmed := strings.TrimSpace(line)
				if strings.TrimLeft(trimmed, string(fenceChar)) == "" {
					inFence = false
				}
			}
			continue
		}
		cleaned, nextComment := stripHTMLCommentsLine(line, false)
		inComment = nextComment
		if m := fenceLineRe.FindStringSubmatch(cleaned); m != nil {
			flush()
			inFence = true
			fenceChar = m[1][0]
			fenceLen = len(m[1])
			continue
		}
		trimmed := strings.TrimSpace(cleaned)
		if trimmed == "" || strings.HasPrefix(trimmed, "###") {
			flush()
			continue
		}
		if isAnnotationLine(trimmed) {
			flush()
			continue
		}
		if m := solBulletDashRe.FindStringSubmatch(trimmed); m != nil {
			flush()
			cur = append(cur, m[1])
			continue
		}
		if m := solBulletNumRe.FindStringSubmatch(trimmed); m != nil {
			flush()
			cur = append(cur, m[1])
			continue
		}
		cur = append(cur, trimmed)
	}
	flush()
	return blocks
}

func isSentenceStartChar(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '"' || b == '\'' || b == '`' || b == '('
}

func lastWordLower(s string) string {
	idx := strings.LastIndexAny(s, " \t")
	tok := s[idx+1:]
	tok = strings.TrimLeft(tok, `("'`)
	return strings.ToLower(tok)
}

func splitSentences(block string) []string {
	var out []string
	start := 0
	for i := 0; i < len(block); i++ {
		c := block[i]
		if (c != '.' && c != '!' && c != '?') || i+1 >= len(block) || block[i+1] != ' ' {
			continue
		}
		if c == '.' && knownAbbreviations[lastWordLower(block[start:i+1])] {
			continue
		}
		j := i + 1
		for j < len(block) && (block[j] == ' ' || block[j] == '\t') {
			j++
		}
		if j < len(block) && isSentenceStartChar(block[j]) {
			if seg := strings.TrimSpace(block[start : i+1]); seg != "" {
				out = append(out, seg)
			}
			start = j
			i = j - 1
		}
	}
	if tail := strings.TrimSpace(block[start:]); tail != "" {
		out = append(out, tail)
	}
	return out
}

// SolutionSentences extracts normalized sentences from a document's ## Solution section.
func SolutionSentences(docText string) []string {
	body, ok := solutionBodyText(docText)
	if !ok || body == "" {
		return nil
	}
	var out []string
	for _, blk := range solutionBlocks(body) {
		out = append(out, splitSentences(blk)...)
	}
	return out
}

func normalizeSentenceForMatch(s string) string {
	s = strings.TrimSpace(solWSCollapseRe.ReplaceAllString(s, " "))
	s = strings.Trim(s, `"'`)
	return strings.TrimSpace(s)
}

// CheckSplitGroup checks that every pre-split Solution sentence appears on exactly one ticket or on several with quoting Scope decision lines.
func CheckSplitGroup(group []string, currentSolutions map[string]string, preSplitSolutions map[string]string, rulingsByID map[string][]string) []string {
	normCur := make(map[string]string, len(group))
	for _, id := range group {
		raw := currentSolutions[id]
		if body, found := solutionBodyText(raw); found {
			raw = body
		} else if hasTopLevelH2(raw) {
			raw = ""
		}
		normCur[id] = strings.Join(solutionBlocks(raw), " ")
	}

	var problems []string
	seen := make(map[string]bool)
	for _, srcID := range group {
		preDoc, ok := preSplitSolutions[srcID]
		if !ok || strings.TrimSpace(preDoc) == "" {
			continue
		}
		sents := SolutionSentences(preDoc)
		for _, sent := range sents {
			ns := normalizeSentenceForMatch(sent)
			if ns == "" || seen[ns] {
				continue
			}
			seen[ns] = true
			var matched []string
			for _, id := range group {
				if strings.Contains(normCur[id], ns) {
					matched = append(matched, id)
				}
			}
			switch len(matched) {
			case 0:
				problems = append(problems, fmt.Sprintf("split group %s: Solution sentence %q from %s is missing from all tickets", strings.Join(group, ", "), sent, srcID))
			case 1:
				// Placed cleanly on one ticket.
			default:
				nsLow := strings.ToLower(ns)
				for _, id := range matched {
					quoted := false
					for _, r := range rulingsByID[id] {
						if strings.Contains(strings.ToLower(normalizeSentenceForMatch(r)), nsLow) {
							quoted = true
							break
						}
					}
					if !quoted {
						problems = append(problems, fmt.Sprintf("split group %s: shared Solution sentence %q appears on %s without a Scope decision (user, ...) line quoting it", strings.Join(group, ", "), sent, id))
					}
				}
			}
		}
	}
	return problems
}

func containsWholeToken(text, token string) bool {
	if token == "" {
		return false
	}
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	runes := []rune(text)
	tok := []rune(token)
	for i := 0; i+len(tok) <= len(runes); i++ {
		if !slices.Equal(runes[i:i+len(tok)], tok) {
			continue
		}
		leftOK := i == 0 || !isWord(runes[i-1])
		rightOK := i+len(tok) == len(runes) || !isWord(runes[i+len(tok)])
		if leftOK && rightOK {
			return true
		}
	}
	return false
}

// HasScopeDecisionForIDs reports whether any single Scope decision ruling text contains every ID in peerIDs as a whole token.
func HasScopeDecisionForIDs(rulingTexts []string, peerIDs []string) bool {
	if len(peerIDs) == 0 {
		return true
	}
	for _, r := range rulingTexts {
		all := true
		for _, id := range peerIDs {
			if !containsWholeToken(r, id) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// ActiveGuesses returns only guesses whose MovedTo field is empty.
func ActiveGuesses(list []Guess) []Guess {
	out := make([]Guess, 0, len(list))
	for _, g := range list {
		if g.MovedTo == "" {
			out = append(out, g)
		}
	}
	return out
}

// CountActiveGuesses returns the number of guesses whose MovedTo field is empty.
func CountActiveGuesses(list []Guess) int {
	n := 0
	for _, g := range list {
		if g.MovedTo == "" {
			n++
		}
	}
	return n
}

// GuessesExtend reports whether after preserves every guess in before unchanged (allowing MovedTo "" -> target only).
func GuessesExtend(before, after []Guess) (ok bool, lostID string) {
	if len(after) < len(before) {
		return false, before[len(after)].ID
	}
	for i, b := range before {
		a := after[i]
		if a.ID != b.ID || a.Step != b.Step || a.When != b.When || a.Open != b.Open || a.Chose != b.Chose || a.Why != b.Why {
			return false, b.ID
		}
		if b.MovedTo != "" && a.MovedTo != b.MovedTo {
			return false, b.ID
		}
	}
	return true, ""
}
