package trackerfmt

import (
	"fmt"
	"strings"
	"time"
)

func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// ValidateISODate accepts only exact 10-character ASCII YYYY-MM-DD calendar dates.
func ValidateISODate(s string) error {
	if len(s) != 10 {
		return fmt.Errorf("must be YYYY-MM-DD calendar date, got %q", s)
	}
	for i := 0; i < 10; i++ {
		c := s[i]
		if i == 4 || i == 7 {
			if c != '-' {
				return fmt.Errorf("must be YYYY-MM-DD calendar date, got %q", s)
			}
			continue
		}
		if c < '0' || c > '9' {
			return fmt.Errorf("must be YYYY-MM-DD calendar date, got %q", s)
		}
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return fmt.Errorf("invalid calendar date %q", s)
	}
	return nil
}

// ValidatePOC rejects blank strings and strings containing control characters.
func ValidatePOC(s string) error {
	if strings.TrimSpace(s) == "" {
		return fmt.Errorf("must not be empty or blank")
	}
	if hasControlChar(s) {
		return fmt.Errorf("must not contain control characters")
	}
	return nil
}

// ValidateAssignees trims each entry, rejects empty entries, control characters, and exact-match duplicates after trimming.
// It returns (nil, nil) for empty input and otherwise returns a new slice in input order.
func ValidateAssignees(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, raw := range in {
		if hasControlChar(raw) {
			return nil, fmt.Errorf("control character in assignee %q", raw)
		}
		a := strings.TrimSpace(raw)
		if a == "" {
			return nil, fmt.Errorf("empty assignee entry")
		}
		if seen[a] {
			return nil, fmt.Errorf("duplicate assignee %q", a)
		}
		seen[a] = true
		out = append(out, a)
	}
	return out, nil
}

// SanitizeAssignees trims each entry and skips and counts empty entries, control-char entries, and exact-match duplicates.
// It returns nil when no entries remain.
func SanitizeAssignees(in []string) ([]string, int) {
	if len(in) == 0 {
		return nil, 0
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	dropped := 0
	for _, raw := range in {
		if hasControlChar(raw) {
			dropped++
			continue
		}
		a := strings.TrimSpace(raw)
		if a == "" || seen[a] {
			dropped++
			continue
		}
		seen[a] = true
		out = append(out, a)
	}
	if len(out) == 0 {
		return nil, dropped
	}
	return out, dropped
}

// ParseAssignees parses a ticket frontmatter assignees: value.
func ParseAssignees(raw string) ([]string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") {
		return nil, fmt.Errorf("must be a bracketed list [...], got %q", raw)
	}
	inner := strings.Trim(s[1:len(s)-1], " ")
	if inner == "" {
		return nil, nil
	}
	parts := strings.Split(inner, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		if hasControlChar(strings.Trim(part, " ")) {
			return nil, fmt.Errorf("control character in assignee %q", part)
		}
		tok := strings.TrimSpace(part)
		if tok == "" {
			return nil, fmt.Errorf("empty assignee entry")
		}
		if tok[0] == '"' || tok[0] == '\'' {
			quote := tok[0]
			if len(tok) < 2 || tok[len(tok)-1] != quote {
				return nil, fmt.Errorf("unterminated quote in assignee %q", tok)
			}
			innerTok := tok[1 : len(tok)-1]
			if hasControlChar(innerTok) {
				return nil, fmt.Errorf("control character in assignee %q", tok)
			}
			tok = strings.TrimSpace(innerTok)
		}
		if tok == "" {
			return nil, fmt.Errorf("empty assignee entry")
		}
		if strings.ContainsAny(tok, "[]") {
			return nil, fmt.Errorf("bracket in assignee %q", tok)
		}
		if hasControlChar(tok) {
			return nil, fmt.Errorf("control character in assignee %q", tok)
		}
		if seen[tok] {
			return nil, fmt.Errorf("duplicate assignee %q", tok)
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out, nil
}
