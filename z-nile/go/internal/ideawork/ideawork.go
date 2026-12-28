// Package ideawork implements pure rules for backlog idea classification, owner edits, re-challenge queueing, basis digests, and publish validation.
package ideawork

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// MaxTitleBytes caps single-line idea titles accepted by owner edit and capture flows.
const MaxTitleBytes = 120

// MaxEditBytes caps each Markdown section body accepted by POST /api/ideas/edit.
const MaxEditBytes = 16 << 10

// MaxScopeDecisionBytes caps a single-line owner Scope decision quote.
const MaxScopeDecisionBytes = 500

// ErrStateConflict marks owner edit/challenge rejections caused by closed, active/done, or non-draft issue state (HTTP 409).
var ErrStateConflict = errors.New("idea state conflict")

// IdeaState classifies a backlog issue's maturation stage for Grand Plan Backlog badges.
type IdeaState string

// Idea maturation state values emitted in /api/units and /api/item/<id>.
const (
	StateQueued       IdeaState = "queued"
	StateUnchallenged IdeaState = "unchallenged"
	StateNeedsRuling  IdeaState = "needs-ruling"
	StateChallenged   IdeaState = "challenged"
	StateInDesign     IdeaState = "in-design"
)

// EditInput carries validated owner edits to an open draft backlog idea document.
type EditInput struct {
	Title, Problem, Solution, NonGoals, Tributary                string
	HasTitle, HasProblem, HasSolution, HasNonGoals, HasTributary bool
	ScopeDecision, Today                                         string
}

// EditResult holds the rewritten ticket document and whether captured scope changed.
type EditResult struct {
	Content      string
	ScopeChanged bool
	ScopeLine    string
}

var (
	idTokenRe    = regexp.MustCompile(`[fdcR][0-9]{4}`)
	hex64Re      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	tribNameRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	frontKeyRe   = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_-]*):[ \t]*(.*?)[ \t]*$`)
	scopeLineRe  = regexp.MustCompile(`^(?:[-*+][ \t]+)?(?:\*\*)?(?:Scope\s+decision\s*\(user,|Decided\s+with\s+the\s+user\s*\()`)
	h1LineRe     = regexp.MustCompile(`^#\s+([fdc][0-9]{4}):\s*.*$`)
	closedStRe   = regexp.MustCompile(`^closed(?:-|$)`)
	allowedFront = map[string]bool{"title": true, "tributary": true, "idea": true}
	allowedSec   = map[string]bool{"Problem": true, "Solution": true, "Non-goals": true}
)

// ClassifyIdeaState maps a backlog issue's status, design field, idea key, and unruled open count to an IdeaState.
func ClassifyIdeaState(status, design, ideaKey string, pendingOpenCount int) IdeaState {
	base, _, _ := strings.Cut(strings.TrimSpace(status), "-")
	if base == "closed" || base == "done" || base == "active" {
		return ""
	}
	if design == "ready" || design == "reviewed" || base == "preparing" || base == "prepared" {
		return StateInDesign
	}
	key := strings.TrimSpace(ideaKey)
	if key == "queued" {
		return StateQueued
	}
	if pendingOpenCount > 0 {
		return StateNeedsRuling
	}
	switch key {
	case "unchallenged":
		return StateUnchallenged
	case "challenged":
		return StateChallenged
	default:
		return ""
	}
}

// IsCaptured reports whether a backlog issue is already captured (including pre-idea: tickets with empty ideaKey).
func IsCaptured(ideaKey string, hasReview bool) bool {
	key := strings.TrimSpace(ideaKey)
	return key == "challenged" || key == "" || hasReview
}

// BasisDigest returns the 64-hex SHA-256 of doc after masking [fdcR][0-9]{4} IDs to "ID".
func BasisDigest(doc string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(doc, "\r\n", "\n"), "\r", "\n")
	masked := idTokenRe.ReplaceAllString(norm, "ID")
	sum := sha256.Sum256([]byte(masked))
	return hex.EncodeToString(sum[:])
}

// ReviewBasis extracts the 64-hex Basis: header value from an idea-review-NNN.md document.
func ReviewBasis(reviewDoc string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(reviewDoc, "\r\n", "\n"), "\r", "\n")
	for _, line := range strings.Split(norm, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			break
		}
		if rest, ok := strings.CutPrefix(trimmed, "Basis:"); ok {
			val := strings.TrimSpace(rest)
			if hex64Re.MatchString(val) {
				return val
			}
			return ""
		}
	}
	return ""
}

func hasBadSingleLineControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// SanitizeMarkdownLines normalizes line endings, rejects control bytes, and indents leading "## " or "---" lines.
func SanitizeMarkdownLines(raw string) (string, error) {
	norm := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	for i := 0; i < len(norm); i++ {
		c := norm[i]
		if c == 0 || c == 0x7f || (c < 0x20 && c != '\n' && c != '\t') {
			return "", fmt.Errorf("invalid control byte 0x%02x in markdown text", c)
		}
	}
	lines := strings.Split(norm, "\n")
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "## ") || trimmed == "---" || strings.HasPrefix(trimmed, "--- ") {
			lines[i] = "  " + line
		}
	}
	return strings.Join(lines, "\n"), nil
}

type parsedDoc struct {
	frontLines []string
	frontMap   map[string]string
	frontOrder []string
	body       string
}

func parseDoc(doc string) (parsedDoc, error) {
	if !strings.HasPrefix(doc, "---\n") {
		return parsedDoc{}, errors.New("document has no YAML frontmatter")
	}
	rest := doc[len("---\n"):]
	idx := strings.Index(rest, "\n---\n")
	bodyStart := 5
	if idx < 0 {
		if strings.HasSuffix(rest, "\n---") {
			idx = len(rest) - 4
			bodyStart = 4
		} else {
			return parsedDoc{}, errors.New("document frontmatter is not closed")
		}
	}
	block := rest[:idx]
	body := rest[idx+bodyStart:]
	lines := strings.Split(block, "\n")
	fm := make(map[string]string, len(lines))
	order := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		m := frontKeyRe.FindStringSubmatch(line)
		if m == nil {
			return parsedDoc{}, fmt.Errorf("malformed frontmatter line %q", line)
		}
		if _, dup := fm[m[1]]; dup {
			return parsedDoc{}, fmt.Errorf("duplicate frontmatter key %q", m[1])
		}
		fm[m[1]] = m[2]
		order = append(order, m[1])
	}
	return parsedDoc{frontLines: lines, frontMap: fm, frontOrder: order, body: body}, nil
}

func formatDoc(p parsedDoc) string {
	return "---\n" + strings.Join(p.frontLines, "\n") + "\n---\n" + p.body
}

func setFrontLine(p *parsedDoc, key, value string) {
	prefix := key + ":"
	for i, line := range p.frontLines {
		if strings.HasPrefix(line, prefix) {
			if value == "" {
				p.frontLines[i] = key + ":"
			} else {
				p.frontLines[i] = key + ": " + value
			}
			p.frontMap[key] = value
			return
		}
	}
	line := key + ":"
	if value != "" {
		line = key + ": " + value
	}
	// Insert before status: when present to match tracker conventions.
	inserted := false
	for i, existing := range p.frontLines {
		if strings.HasPrefix(existing, "status:") {
			next := make([]string, 0, len(p.frontLines)+1)
			next = append(next, p.frontLines[:i]...)
			next = append(next, line)
			next = append(next, p.frontLines[i:]...)
			p.frontLines = next
			inserted = true
			break
		}
	}
	if !inserted {
		p.frontLines = append(p.frontLines, line)
	}
	p.frontMap[key] = value
	p.frontOrder = append(p.frontOrder, key)
}

func isClosedFront(fm map[string]string) bool {
	if closedStRe.MatchString(strings.TrimSpace(fm["status"])) {
		return true
	}
	_, hasWontDo := fm["wont_do"]
	return hasWontDo
}

func isActiveOrDoneStatus(st string) bool {
	base, _, _ := strings.Cut(strings.TrimSpace(st), "-")
	return base == "active" || base == "done" || base == "closed"
}

func walkUnfenced(body string, fn func(line string)) {
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			fence = "```"
			continue
		}
		if strings.HasPrefix(trimmed, "~~~") {
			fence = "~~~"
			continue
		}
		fn(line)
	}
}

func sectionRange(body, heading string) (start, end int, found bool) {
	fence := ""
	off := 0
	for off <= len(body) {
		nl := strings.IndexByte(body[off:], '\n')
		var line string
		var nextOff int
		hasNL := nl >= 0
		if hasNL {
			line = body[off : off+nl]
			nextOff = off + nl + 1
		} else {
			line = body[off:]
			nextOff = len(body) + 1
		}
		trimmed := strings.TrimLeft(line, " \t")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			off = nextOff
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			fence = "```"
			off = nextOff
			continue
		}
		if strings.HasPrefix(trimmed, "~~~") {
			fence = "~~~"
			off = nextOff
			continue
		}
		if found {
			if strings.HasPrefix(line, "## ") {
				return start, off, true
			}
		} else if hasNL && strings.HasPrefix(line, "## ") && strings.TrimSpace(strings.TrimPrefix(line, "## ")) == heading {
			found = true
			start = nextOff
		}
		off = nextOff
	}
	if found {
		return start, len(body), true
	}
	return 0, 0, false
}

func sectionBodyText(body, heading string) (string, bool) {
	s, e, ok := sectionRange(body, heading)
	if !ok {
		return "", false
	}
	return body[s:e], true
}

func replaceSectionBody(body, heading, content string) string {
	norm := strings.TrimRight(content, "\n") + "\n"
	if strings.TrimSpace(content) == "" {
		norm = "none\n"
	}
	s, e, ok := sectionRange(body, heading)
	if !ok {
		out := body
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		if out != "" && !strings.HasSuffix(out, "\n\n") {
			out += "\n"
		}
		return out + "## " + heading + "\n" + norm
	}
	suffix := body[e:]
	if suffix != "" && !strings.HasPrefix(suffix, "\n") {
		norm += "\n"
	}
	return body[:s] + norm + suffix
}

func extractScopeLines(body string) []string {
	prob, ok := sectionBodyText(body, "Problem")
	if !ok {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	walkUnfenced(prob, func(line string) {
		raw := strings.TrimSpace(line)
		if raw == "" || seen[raw] || !scopeLineRe.MatchString(raw) {
			return
		}
		seen[raw] = true
		out = append(out, raw)
	})
	return out
}

func stripScopeLines(s string) string {
	var kept []string
	for _, line := range strings.Split(s, "\n") {
		if scopeLineRe.MatchString(strings.TrimSpace(line)) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

func normSectionCompare(s string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.TrimSpace(norm)
}

// ScopeChanged reports whether title, Problem, Solution, or Non-goals differs from existingDoc (ignoring Scope decision lines).
func ScopeChanged(existingDoc string, in EditInput) bool {
	p, err := parseDoc(existingDoc)
	if err != nil {
		return true
	}
	if in.HasTitle && strings.TrimSpace(in.Title) != strings.TrimSpace(p.frontMap["title"]) {
		return true
	}
	if in.HasProblem {
		cur, _ := sectionBodyText(p.body, "Problem")
		next, serr := SanitizeMarkdownLines(in.Problem)
		if serr != nil || stripScopeLines(next) != stripScopeLines(cur) {
			return true
		}
	}
	if in.HasSolution {
		cur, _ := sectionBodyText(p.body, "Solution")
		next, serr := SanitizeMarkdownLines(in.Solution)
		if serr != nil || normSectionCompare(next) != normSectionCompare(cur) {
			return true
		}
	}
	if in.HasNonGoals {
		cur, _ := sectionBodyText(p.body, "Non-goals")
		next, serr := SanitizeMarkdownLines(in.NonGoals)
		if serr != nil || normSectionCompare(next) != normSectionCompare(cur) {
			return true
		}
	}
	return false
}

// ApplyIdeaEdit applies owner text/tributary updates to a draft backlog issue and appends a Scope decision line when captured scope changes.
func ApplyIdeaEdit(existingDoc string, isCaptured bool, in EditInput) (EditResult, error) {
	if strings.Contains(existingDoc, "\r") {
		return EditResult{}, errors.New("existing document contains carriage returns")
	}
	p, err := parseDoc(existingDoc)
	if err != nil {
		return EditResult{}, err
	}
	if isClosedFront(p.frontMap) {
		return EditResult{}, fmt.Errorf("%w: cannot edit a closed issue", ErrStateConflict)
	}
	if isActiveOrDoneStatus(p.frontMap["status"]) {
		return EditResult{}, fmt.Errorf("%w: cannot edit an active or done issue", ErrStateConflict)
	}
	if p.frontMap["design"] != "draft" {
		return EditResult{}, fmt.Errorf("%w: idea edit requires design: draft, got %q", ErrStateConflict, p.frontMap["design"])
	}

	var nextTitle, nextProb, nextSol, nextNG, nextTrib string
	if in.HasTitle {
		nextTitle = strings.TrimSpace(in.Title)
		if nextTitle == "" || len(nextTitle) > MaxTitleBytes || hasBadSingleLineControl(nextTitle) {
			return EditResult{}, fmt.Errorf("title must be non-empty single-line printable text within %d bytes", MaxTitleBytes)
		}
	}
	if in.HasProblem {
		var serr error
		nextProb, serr = SanitizeMarkdownLines(in.Problem)
		if serr != nil {
			return EditResult{}, fmt.Errorf("problem: %w", serr)
		}
		if len(nextProb) > MaxEditBytes {
			return EditResult{}, fmt.Errorf("problem exceeds %d bytes", MaxEditBytes)
		}
	}
	if in.HasSolution {
		var serr error
		nextSol, serr = SanitizeMarkdownLines(in.Solution)
		if serr != nil {
			return EditResult{}, fmt.Errorf("solution: %w", serr)
		}
		if len(nextSol) > MaxEditBytes {
			return EditResult{}, fmt.Errorf("solution exceeds %d bytes", MaxEditBytes)
		}
	}
	if in.HasNonGoals {
		var serr error
		nextNG, serr = SanitizeMarkdownLines(in.NonGoals)
		if serr != nil {
			return EditResult{}, fmt.Errorf("non-goals: %w", serr)
		}
		if len(nextNG) > MaxEditBytes {
			return EditResult{}, fmt.Errorf("non-goals exceeds %d bytes", MaxEditBytes)
		}
	}
	if in.HasTributary {
		nextTrib = strings.TrimSpace(in.Tributary)
		if nextTrib != "" && !tribNameRe.MatchString(nextTrib) {
			return EditResult{}, fmt.Errorf("invalid tributary %q", nextTrib)
		}
	}

	scopeChanged := ScopeChanged(existingDoc, in)
	scopeQuote := strings.TrimSpace(in.ScopeDecision)
	if len(scopeQuote) > MaxScopeDecisionBytes || hasBadSingleLineControl(scopeQuote) {
		return EditResult{}, fmt.Errorf("scope decision must be single-line printable text within %d bytes", MaxScopeDecisionBytes)
	}
	if isCaptured && scopeChanged && scopeQuote == "" {
		return EditResult{}, errors.New("editing scope of a captured idea requires a non-empty scope decision note")
	}

	if in.HasTitle && nextTitle != strings.TrimSpace(p.frontMap["title"]) {
		setFrontLine(&p, "title", nextTitle)
		lines := strings.Split(p.body, "\n")
		for i, line := range lines {
			if m := h1LineRe.FindStringSubmatch(line); m != nil {
				lines[i] = "# " + m[1] + ": " + nextTitle
				break
			}
		}
		p.body = strings.Join(lines, "\n")
	}
	if in.HasTributary {
		setFrontLine(&p, "tributary", nextTrib)
	}

	priorScope := extractScopeLines(p.body)
	if in.HasProblem {
		p.body = replaceSectionBody(p.body, "Problem", nextProb)
	}
	if in.HasSolution {
		p.body = replaceSectionBody(p.body, "Solution", nextSol)
	}
	if in.HasNonGoals {
		p.body = replaceSectionBody(p.body, "Non-goals", nextNG)
	}

	scopeLine := ""
	if scopeChanged && scopeQuote != "" {
		safeQuote := strings.ReplaceAll(scopeQuote, `"`, `'`)
		day := strings.TrimSpace(in.Today)
		if day == "" {
			day = "unknown-date"
		}
		scopeLine = fmt.Sprintf(`Scope decision (user, %s): "%s"`, day, safeQuote)
		curProb, _ := sectionBodyText(p.body, "Problem")
		curProb = strings.TrimRight(curProb, "\n")
		if curProb != "" {
			curProb += "\n\n" + scopeLine
		} else {
			curProb = scopeLine
		}
		p.body = replaceSectionBody(p.body, "Problem", curProb)
	}

	out := formatDoc(p)
	if len(priorScope) > 0 {
		out = PreserveScopeDecisions(existingDoc, out)
	}
	return EditResult{
		Content:      out,
		ScopeChanged: scopeChanged,
		ScopeLine:    scopeLine,
	}, nil
}

// ApplyIdeaChallenge transitions an open draft backlog issue document's frontmatter to idea: queued without altering any other line.
func ApplyIdeaChallenge(existingDoc string) (string, error) {
	if strings.Contains(existingDoc, "\r") {
		return "", errors.New("existing document contains carriage returns")
	}
	p, err := parseDoc(existingDoc)
	if err != nil {
		return "", err
	}
	if isClosedFront(p.frontMap) {
		return "", fmt.Errorf("%w: cannot re-challenge a closed issue", ErrStateConflict)
	}
	if isActiveOrDoneStatus(p.frontMap["status"]) {
		return "", fmt.Errorf("%w: cannot re-challenge an active or done issue", ErrStateConflict)
	}
	if p.frontMap["design"] != "draft" {
		return "", fmt.Errorf("%w: re-challenge requires design: draft, got %q", ErrStateConflict, p.frontMap["design"])
	}
	setFrontLine(&p, "idea", "queued")
	return formatDoc(p), nil
}

type guardSection struct {
	name string
	body string
}

func splitSectionsForGuard(body string) (head string, sections []guardSection, dup string) {
	lines := strings.Split(body, "\n")
	seen := map[string]bool{}
	curName := ""
	fence := ""
	var buf []string
	flush := func() {
		if curName == "" {
			head = strings.Join(buf, "\n")
		} else {
			sections = append(sections, guardSection{name: curName, body: strings.Join(buf, "\n")})
		}
		buf = nil
	}
	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			buf = append(buf, line)
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			fence = "```"
			buf = append(buf, line)
			continue
		}
		if strings.HasPrefix(trimmed, "~~~") {
			fence = "~~~"
			buf = append(buf, line)
			continue
		}
		if strings.HasPrefix(line, "## ") {
			flush()
			curName = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			if seen[curName] && dup == "" {
				dup = curName
			}
			seen[curName] = true
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return head, sections, dup
}

func stripH1(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if h1LineRe.MatchString(line) {
			lines[i] = "# H1"
			break
		}
	}
	return strings.Join(lines, "\n")
}

// ValidatePublishIdeaDoc fails closed if a published idea edit/challenge alters closed/non-draft state, non-idea frontmatter, prior Scope decisions, or non-idea sections.
func ValidatePublishIdeaDoc(existing, content string) error {
	if strings.Contains(content, "\r") || strings.Contains(existing, "\r") {
		return errors.New("carriage returns are not allowed in a published idea document")
	}
	before, err := parseDoc(existing)
	if err != nil {
		return fmt.Errorf("existing idea doc: %w", err)
	}
	after, err := parseDoc(content)
	if err != nil {
		return fmt.Errorf("updated idea doc: %w", err)
	}
	if isClosedFront(before.frontMap) {
		return errors.New("cannot edit a closed issue")
	}
	if isClosedFront(after.frontMap) {
		return errors.New("an idea edit or challenge cannot close an issue")
	}
	if isActiveOrDoneStatus(before.frontMap["status"]) || isActiveOrDoneStatus(after.frontMap["status"]) {
		return errors.New("an idea edit or challenge applies only to backlog issues")
	}
	if before.frontMap["design"] != "draft" || after.frontMap["design"] != "draft" {
		return errors.New("an idea edit or challenge requires design: draft on both sides")
	}
	keysSeen := map[string]bool{}
	for _, k := range append(append([]string(nil), before.frontOrder...), after.frontOrder...) {
		if keysSeen[k] {
			continue
		}
		keysSeen[k] = true
		bv, hadB := before.frontMap[k]
		av, hadA := after.frontMap[k]
		if hadB == hadA && bv == av {
			continue
		}
		if !allowedFront[k] {
			return fmt.Errorf("idea edit cannot change frontmatter key %q", k)
		}
		if k == "idea" && av != "queued" {
			return fmt.Errorf("idea edit may only set idea: queued, got %q", av)
		}
	}
	bHead, bSecs, _ := splitSectionsForGuard(before.body)
	aHead, aSecs, aDup := splitSectionsForGuard(after.body)
	if aDup != "" {
		return fmt.Errorf("idea edit created duplicate section ## %s", aDup)
	}
	titleChanged := before.frontMap["title"] != after.frontMap["title"]
	if titleChanged {
		if stripH1(bHead) != stripH1(aHead) {
			return errors.New("idea edit altered unexpected text before the first section")
		}
	} else if bHead != aHead {
		return errors.New("idea edit altered header text without changing title")
	}
	// Check non-idea sections are preserved verbatim in order (including empty sections).
	var bNonIdea, aNonIdea []guardSection
	for _, s := range bSecs {
		if !allowedSec[s.name] {
			bNonIdea = append(bNonIdea, s)
		}
	}
	for _, s := range aSecs {
		if !allowedSec[s.name] {
			aNonIdea = append(aNonIdea, s)
		}
	}
	if len(bNonIdea) != len(aNonIdea) {
		for _, bs := range bNonIdea {
			found := false
			for _, as := range aNonIdea {
				if as.name == bs.name {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("idea edit cannot remove section ## %s", bs.name)
			}
		}
		for _, as := range aNonIdea {
			found := false
			for _, bs := range bNonIdea {
				if bs.name == as.name {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("idea edit cannot add section ## %s", as.name)
			}
		}
		return errors.New("idea edit changed non-idea section layout")
	}
	for i := range bNonIdea {
		if bNonIdea[i].name != aNonIdea[i].name {
			return fmt.Errorf("idea edit changed section order: ## %s vs ## %s", bNonIdea[i].name, aNonIdea[i].name)
		}
		if bNonIdea[i].body != aNonIdea[i].body {
			return fmt.Errorf("idea edit cannot change section ## %s", bNonIdea[i].name)
		}
	}
	// Ensure every prior Scope decision line remains present verbatim in ## Problem.
	priorScope := extractScopeLines(before.body)
	if len(priorScope) > 0 {
		present := map[string]bool{}
		if prob, ok := sectionBodyText(after.body, "Problem"); ok {
			walkUnfenced(prob, func(line string) {
				if raw := strings.TrimSpace(line); raw != "" {
					present[raw] = true
				}
			})
		}
		for _, want := range priorScope {
			if !present[want] {
				return fmt.Errorf("idea edit dropped prior scope decision: %s", want)
			}
		}
	}
	return nil
}

// PreserveScopeDecisions re-appends any Scope decision (user, ...) or Decided with the user (...) lines from existingDoc into updatedDoc's ## Problem section if missing.
func PreserveScopeDecisions(existingDoc, updatedDoc string) string {
	pBefore, err := parseDoc(existingDoc)
	if err != nil {
		return updatedDoc
	}
	prior := extractScopeLines(pBefore.body)
	if len(prior) == 0 {
		return updatedDoc
	}
	pAfter, err := parseDoc(updatedDoc)
	if err != nil {
		return updatedDoc
	}
	prob, _ := sectionBodyText(pAfter.body, "Problem")
	present := map[string]bool{}
	walkUnfenced(prob, func(line string) {
		if raw := strings.TrimSpace(line); raw != "" {
			present[raw] = true
		}
	})
	var missing []string
	for _, want := range prior {
		if !present[want] {
			missing = append(missing, want)
		}
	}
	if len(missing) == 0 {
		return updatedDoc
	}
	merged := strings.TrimRight(prob, "\n")
	if merged != "" {
		merged += "\n\n"
	}
	merged += strings.Join(missing, "\n")
	pAfter.body = replaceSectionBody(pAfter.body, "Problem", merged)
	return formatDoc(pAfter)
}
