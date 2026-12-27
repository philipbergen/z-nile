package dispatch

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// ExchangeMaxMessages is the most numbered messages one run's exchange directory may hold.
	ExchangeMaxMessages = 999
	// ExchangeMaxBytes is the maximum byte length of a single question or answer body.
	ExchangeMaxBytes = 64 * 1024
	// ExchangeNoReply is stored when the user runs retry without editing questions.md or passing an answer flag.
	ExchangeNoReply = "(no reply: the user ran retry without an answer)"
	// ExchangeUnknownReply is stored when retry copies a waiting questions.md whose answer state is unknown.
	ExchangeUnknownReply = "(reply unknown: the question was copied by retry; read the question file for any answer)"
	// ExchangeWithdrawn is stored when questions.md was removed before the next step started.
	ExchangeWithdrawn = "(no reply: questions.md was removed without an answer)"
)

var (
	exchangeNameRe = regexp.MustCompile(`^([0-9]{3})-(ask|question|answer)\.md$`)
	exchangeDateRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	exchangeStepRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// ExchangeEntry is one parsed message from a run's exchange/ directory.
type ExchangeEntry struct {
	N    int
	Kind string
	Date string
	Step string
	Body string
}

// ExchangeInfo describes the ordered exchange messages passed to Prompt.
type ExchangeInfo struct {
	Dir       string
	Files     []string
	AskStep   string
	LastStep  string
	ReplyKind string
	Parent    *ExchangeInfo
}

func validExchangeKind(kind string) bool {
	return kind == "ask" || kind == "question" || kind == "answer"
}

func validExchangeDate(date string) bool {
	if !exchangeDateRe.MatchString(date) {
		return false
	}
	_, err := time.Parse("2006-01-02T15:04:05Z", date)
	return err == nil
}

// ExchangeName formats the canonical filename NNN-<kind>.md for a message number and kind.
func ExchangeName(n int, kind string) (string, error) {
	if n < 1 || n > ExchangeMaxMessages {
		return "", fmt.Errorf("exchange message number %d is outside 1..%d", n, ExchangeMaxMessages)
	}
	if !validExchangeKind(kind) {
		return "", fmt.Errorf("exchange kind %q must be ask, question, or answer", kind)
	}
	return fmt.Sprintf("%03d-%s.md", n, kind), nil
}

// ParseExchangeName parses a filename matching strictly NNN-<kind>.md (001..999).
func ParseExchangeName(name string) (int, string, error) {
	m := exchangeNameRe.FindStringSubmatch(name)
	if m == nil {
		return 0, "", fmt.Errorf("exchange file %q does not match NNN-(ask|question|answer).md", name)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n < 1 || n > ExchangeMaxMessages {
		return 0, "", fmt.Errorf("exchange file %q has number outside 001..%03d", name, ExchangeMaxMessages)
	}
	return n, m[2], nil
}

// RenderExchange formats one exchange message with strict headers and exact unmodified body bytes.
func RenderExchange(kind, date, step, body string) (string, error) {
	if !validExchangeKind(kind) {
		return "", fmt.Errorf("exchange kind %q must be ask, question, or answer", kind)
	}
	if !validExchangeDate(date) {
		return "", fmt.Errorf("exchange date %q is not strict UTC RFC3339 seconds (YYYY-MM-DDTHH:MM:SSZ)", date)
	}
	var b strings.Builder
	b.WriteString("date: ")
	b.WriteString(date)
	b.WriteByte('\n')
	if kind == "question" {
		if step == "" || !exchangeStepRe.MatchString(step) {
			return "", fmt.Errorf("exchange question step %q must be a single step name", step)
		}
		b.WriteString("step: ")
		b.WriteString(step)
		b.WriteByte('\n')
	} else if step != "" {
		return "", fmt.Errorf("exchange %s must not carry a step header (got %q)", kind, step)
	}
	b.WriteByte('\n')
	b.WriteString(body)
	return b.String(), nil
}

// ParseExchangeEntry parses one exchange message file and validates its header rules.
func ParseExchangeEntry(name, text string) (ExchangeEntry, error) {
	n, kind, err := ParseExchangeName(name)
	if err != nil {
		return ExchangeEntry{}, err
	}
	dateLine, rest, ok := strings.Cut(text, "\n")
	if !ok {
		return ExchangeEntry{}, fmt.Errorf("exchange file %s is missing date header newline", name)
	}
	date, ok := strings.CutPrefix(dateLine, "date: ")
	if !ok || !validExchangeDate(date) {
		return ExchangeEntry{}, fmt.Errorf("exchange file %s has invalid date header %q", name, dateLine)
	}
	step := ""
	nextLine, afterNext, ok := strings.Cut(rest, "\n")
	if !ok {
		return ExchangeEntry{}, fmt.Errorf("exchange file %s is missing blank line after headers", name)
	}
	if kind == "question" {
		s, hasStep := strings.CutPrefix(nextLine, "step: ")
		if !hasStep || !exchangeStepRe.MatchString(s) {
			return ExchangeEntry{}, fmt.Errorf("exchange file %s is missing a valid step header", name)
		}
		step = s
		blank, body, ok := strings.Cut(afterNext, "\n")
		if !ok || blank != "" {
			return ExchangeEntry{}, fmt.Errorf("exchange file %s is missing blank line after step header", name)
		}
		return ExchangeEntry{N: n, Kind: kind, Date: date, Step: step, Body: body}, nil
	}
	if strings.HasPrefix(nextLine, "step:") {
		return ExchangeEntry{}, fmt.Errorf("exchange file %s (%s) must not carry a step header", name, kind)
	}
	if nextLine != "" {
		return ExchangeEntry{}, fmt.Errorf("exchange file %s is missing blank line after date header", name)
	}
	return ExchangeEntry{N: n, Kind: kind, Date: date, Step: "", Body: afterNext}, nil
}

func checkAlternation(prevKind, nextKind, file string, pos int) error {
	switch nextKind {
	case "ask":
		if pos != 1 {
			return fmt.Errorf("exchange file %s: ask is only allowed as 001-ask.md", file)
		}
	case "question":
		if prevKind != "" && prevKind != "ask" && prevKind != "answer" {
			return fmt.Errorf("exchange file %s: question cannot follow %s", file, prevKind)
		}
	case "answer":
		if prevKind != "question" {
			if prevKind == "" {
				return fmt.Errorf("exchange file %s: answer cannot be the first message", file)
			}
			return fmt.Errorf("exchange file %s: answer can only follow question (got %s)", file, prevKind)
		}
	default:
		return fmt.Errorf("exchange file %s: unknown kind %q", file, nextKind)
	}
	return nil
}

// OrderExchangeNames validates, skips dotfiles, sorts, and enforces contiguous numbering and alternation.
func OrderExchangeNames(names []string) ([]string, error) {
	type parsed struct {
		n    int
		kind string
		name string
	}
	items := make([]parsed, 0, len(names))
	seen := make(map[int]string, len(names))
	for _, name := range names {
		if strings.HasPrefix(name, ".") {
			continue
		}
		n, kind, err := ParseExchangeName(name)
		if err != nil {
			return nil, err
		}
		if prev, dup := seen[n]; dup {
			return nil, fmt.Errorf("exchange files %s and %s repeat message number %03d", prev, name, n)
		}
		seen[n] = name
		items = append(items, parsed{n: n, kind: kind, name: name})
	}
	slices.SortFunc(items, func(a, b parsed) int { return a.n - b.n })
	ordered := make([]string, 0, len(items))
	prevKind := ""
	for i, it := range items {
		want := i + 1
		if it.n != want {
			return nil, fmt.Errorf("exchange file %s breaks contiguous numbering (expected %03d)", it.name, want)
		}
		if err := checkAlternation(prevKind, it.kind, it.name, want); err != nil {
			return nil, err
		}
		prevKind = it.kind
		ordered = append(ordered, it.name)
	}
	return ordered, nil
}

// NextExchangeNumber returns the next sequential message number for kind after validating alternation and the 999 cap.
func NextExchangeNumber(names []string, kind string) (int, error) {
	if !validExchangeKind(kind) {
		return 0, fmt.Errorf("exchange kind %q must be ask, question, or answer", kind)
	}
	ordered, err := OrderExchangeNames(names)
	if err != nil {
		return 0, err
	}
	next := len(ordered) + 1
	if next > ExchangeMaxMessages {
		return 0, fmt.Errorf("exchange already holds the maximum of %d messages", ExchangeMaxMessages)
	}
	prevKind := ""
	if len(ordered) > 0 {
		_, prevKind, _ = ParseExchangeName(ordered[len(ordered)-1])
	}
	target, _ := ExchangeName(next, kind)
	if err := checkAlternation(prevKind, kind, target, next); err != nil {
		return 0, err
	}
	return next, nil
}

func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// SealExchange returns the SHA-256 hex digest of each exchange file text.
func SealExchange(texts map[string]string) map[string]string {
	out := make(map[string]string, len(texts))
	for name, text := range texts {
		out[name] = sha256Hex(text)
	}
	return out
}

// ExchangeDiff compares texts against a sealed digest map and returns the first sorted mismatch, or "".
func ExchangeDiff(sealed, texts map[string]string) string {
	seen := make(map[string]struct{}, len(sealed)+len(texts))
	keys := make([]string, 0, len(sealed)+len(texts))
	for k := range sealed {
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}
	for k := range texts {
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		want, inSealed := sealed[k]
		text, inTexts := texts[k]
		switch {
		case !inSealed && inTexts:
			return "added " + k
		case inSealed && !inTexts:
			return "removed " + k
		case sha256Hex(text) != want:
			return "changed " + k
		}
	}
	return ""
}

// AnswerRefusal returns why an answer text cannot be stored, or "" when valid.
func AnswerRefusal(text string) string {
	if strings.IndexByte(text, 0) >= 0 {
		return "answer contains a NUL byte (binary text is refused)"
	}
	if len(text) > ExchangeMaxBytes {
		return fmt.Sprintf("answer is %d bytes, exceeding the %d-byte limit", len(text), ExchangeMaxBytes)
	}
	if strings.TrimSpace(text) == "" {
		return "answer is blank"
	}
	return ""
}

// QuestionRefusal returns why a questions.md text cannot be copied into exchange/, or "" when valid.
func QuestionRefusal(text string) string {
	if strings.IndexByte(text, 0) >= 0 {
		return "question contains a NUL byte (binary text is refused)"
	}
	if len(text) > ExchangeMaxBytes {
		return fmt.Sprintf("question is %d bytes, exceeding the %d-byte limit", len(text), ExchangeMaxBytes)
	}
	if strings.TrimSpace(text) == "" {
		return "question is blank"
	}
	return ""
}

// NormalizeForCompare normalizes line endings and trims trailing horizontal space and blank lines for diff detection only.
func NormalizeForCompare(text string) string {
	s := strings.ReplaceAll(text, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
