// Package taste holds the forms of the owner's taste files (f0531): taste.md's cap, the owner-ruling lines of an item document and
// the one taste candidate line, with the one function that appends a candidate.
package taste

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// File is the owner taste file name at the checkout root.
	File = "taste.md"
	// CandidatesFile is the ignored taste candidate file name under <main checkout>/.cache/.
	CandidatesFile = "taste-candidates.md"
	// CandidatesHead is the first line of the candidates file.
	CandidatesHead = "# Taste candidates"
	// MaxLines is taste.md's maximum line count.
	MaxLines = 60
	// DefaultLast is the default number of rulings printed by taste mine.
	DefaultLast = 30
)

var (
	// rulingRe matches an owner-ruling line after optional list/label decoration (T2).
	rulingRe = regexp.MustCompile(`^\s*(?:(?:[-*+]|[0-9]+\.)\s+)?(?:\*\*)?(?:(?:[A-Za-z]{1,2}[0-9]{1,4}|[0-9]{1,3})(?:\*\*)?(?:[.:]\s*(?:\*\*)?:?\s*|\s+\())?(?:\*\*)?(Ruled \(user, |Scope decision \(user, |Decided with the user \()([0-9]{4}-[0-9]{2}-[0-9]{2})([^)]*)\)(.*)$`)
	// idDigitsRe extracts the numeric portion of an item ID for sorting (T5).
	idDigitsRe = regexp.MustCompile(`[0-9]+`)
)

// Ruling is one owner ruling found on origin/main.
type Ruling struct {
	Date string // YYYY-MM-DD
	ID   string // the item's id (f0101, R0101)
	Kind string // "Ruled" | "Scope decision" | "Decided" | "rework"
	Line int    // the document's 1-based line; for a rework entry its W number
	Path string // the file's repository path
	Text string // the owner's words
}

// Ref returns the candidate reference for r.
func (r Ruling) Ref() string {
	if r.Kind == "rework" {
		return fmt.Sprintf("%s rework W%d", r.ID, r.Line)
	}
	return fmt.Sprintf("%s %s line %d", r.ID, r.Kind, r.Line)
}

// Lines counts the line breaks of text, plus one for a trailing line without one ("" is 0).
func Lines(text string) int {
	if text == "" {
		return 0
	}
	n := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		n++
	}
	return n
}

// CapProblem returns "" when Lines(text) <= MaxLines, otherwise the refusal sentence.
func CapProblem(text string) string {
	n := Lines(text)
	if n <= MaxLines {
		return ""
	}
	return fmt.Sprintf("taste.md has %d lines; the cap is %d: merge two rules or move one out (z-nile/README.md, Owner taste)", n, MaxLines)
}

// stripComments removes HTML comments from one line, updating inComment across lines (T1).
func stripComments(line string, inComment bool) (string, bool) {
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

// ScanDoc extracts owner-ruling lines from one markdown document (T1 to T3).
func ScanDoc(id, path, text string) []Ruling {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var out []Ruling
	inFence := false
	inComment := false
	for i, raw := range lines {
		lineNo := i + 1
		if strings.HasPrefix(strings.TrimLeft(raw, " \t"), "```") {
			if !inComment {
				inFence = !inFence
			}
			continue
		}
		if inFence {
			continue
		}
		clean, nextComment := stripComments(raw, inComment)
		inComment = nextComment
		if strings.TrimSpace(clean) == "" {
			continue
		}
		m := rulingRe.FindStringSubmatch(clean)
		if m == nil {
			continue
		}
		marker, date, inside, after := m[1], m[2], m[3], m[4]
		if _, err := time.Parse("2006-01-02", date); err != nil {
			continue
		}
		kind := "Ruled"
		switch {
		case strings.HasPrefix(marker, "Scope decision"):
			kind = "Scope decision"
		case strings.HasPrefix(marker, "Decided"):
			kind = "Decided"
		}
		// Check whether the decoration before marker ended with "(" (T3).
		prefix := clean[:strings.Index(clean, marker)]
		parenWrapped := strings.HasSuffix(prefix, "(")
		body := rulingText(inside, after, parenWrapped)
		if body == "" {
			continue
		}
		out = append(out, Ruling{
			Date: date,
			ID:   id,
			Kind: kind,
			Line: lineNo,
			Path: path,
			Text: body,
		})
	}
	return out
}

func rulingText(inside, after string, parenWrapped bool) string {
	inside = strings.TrimLeft(inside, ",; ")
	inside = strings.TrimSpace(inside)
	after = strings.TrimLeft(after, ":, ")
	after = strings.TrimSpace(after)
	if parenWrapped {
		after = strings.TrimSuffix(after, ")")
		after = strings.TrimSpace(after)
	}
	var joined string
	switch {
	case inside != "" && after != "":
		joined = inside + ": " + after
	case inside != "":
		joined = inside
	default:
		joined = after
	}
	joined = strings.ReplaceAll(joined, "**", "")
	return strings.TrimSpace(joined)
}

func idNumber(id string) int {
	m := idDigitsRe.FindString(id)
	if m == "" {
		return 0
	}
	n, _ := strconv.Atoi(m)
	return n
}

// Latest sorts all newest date first, higher item ID digits first, path ascending, line ascending;
// keeps the first of every (Date, Text) pair; returns the first n and total after deduplication (T5).
func Latest(all []Ruling, n int) (kept []Ruling, total int) {
	sorted := make([]Ruling, len(all))
	copy(sorted, all)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		na, nb := idNumber(a.ID), idNumber(b.ID)
		if na != nb {
			return na > nb
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	type key struct{ date, text string }
	seen := make(map[key]bool, len(sorted))
	deduped := make([]Ruling, 0, len(sorted))
	for _, r := range sorted {
		k := key{date: r.Date, text: r.Text}
		if seen[k] {
			continue
		}
		seen[k] = true
		deduped = append(deduped, r)
	}
	total = len(deduped)
	if n < 0 {
		n = 0
	}
	if n > total {
		n = total
	}
	return deduped[:n], total
}

// CandidateLine formats one taste candidate line.
func CandidateLine(date, ref, text string) string {
	return fmt.Sprintf("- %s, %s: %s", date, ref, text)
}

// RulingRef builds the candidate ref for an approve --ruling --taste line (C3).
func RulingRef(ticket, guess, run string) string {
	if guess == "" || guess == "-" {
		return fmt.Sprintf("%s run %s", ticket, run)
	}
	return fmt.Sprintf("%s %s run %s", ticket, guess, run)
}

// CandidatesPath returns <mainRoot>/.cache/taste-candidates.md.
func CandidatesPath(mainRoot string) string {
	return filepath.Join(mainRoot, ".cache", CandidatesFile)
}

// CheckCandidatesPath returns nil when path does not exist or is a regular file (C2).
func CheckCandidatesPath(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	return nil
}

// AppendCandidate ensures path exists with CandidatesHead, restores a missing trailing newline,
// and appends line in a single O_APPEND write (C4).
func AppendCandidate(path, line string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err == nil {
		_, werr := io.WriteString(f, CandidatesHead+"\n"+line+"\n")
		cerr := f.Close()
		if werr != nil {
			return werr
		}
		return cerr
	}
	if !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := CheckCandidatesPath(path); err != nil {
		return err
	}
	// Check whether the existing file ends with a newline.
	rf, err := os.Open(path)
	if err != nil {
		return err
	}
	needsNL := false
	if st, serr := rf.Stat(); serr == nil && st.Size() > 0 {
		buf := make([]byte, 1)
		if _, rerr := rf.ReadAt(buf, st.Size()-1); rerr == nil && buf[0] != '\n' {
			needsNL = true
		}
	}
	_ = rf.Close()

	af, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	payload := line + "\n"
	if needsNL {
		payload = "\n" + payload
	}
	_, werr := io.WriteString(af, payload)
	cerr := af.Close()
	if werr != nil {
		return werr
	}
	return cerr
}
