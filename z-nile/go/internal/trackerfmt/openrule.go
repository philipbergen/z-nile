package trackerfmt

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	strictRuledLineRe = regexp.MustCompile(`^  Ruled \(user, ([0-9]{4}-[0-9]{2}-[0-9]{2})\): (.+)$`)
	isoDateRe         = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

func validCalendarDate(date string) bool {
	if !isoDateRe.MatchString(date) {
		return false
	}
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		return false
	}
	return parsed.Format("2006-01-02") == date
}

func openSectionLineRange(lines []string) (start, end int, ok bool) {
	start = -1
	for i, line := range lines {
		if start < 0 {
			if strings.TrimSpace(line) == "## Open to the human" && strings.HasPrefix(line, "## ") {
				start = i + 1
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			return start, i, true
		}
	}
	if start >= 0 {
		return start, len(lines), true
	}
	return 0, 0, false
}

// ApplyOpenRule inserts one Ruled (user, YYYY-MM-DD): <note> line under the unique matching unruled bullet in ## Open to the human.
func ApplyOpenRule(doc, findingRef, date, note string) (string, error) {
	if strings.Contains(doc, "\r") {
		return "", fmt.Errorf("document contains carriage return")
	}
	if strings.Contains(note, "\r") || strings.Contains(note, "\n") {
		return "", fmt.Errorf("ruling note must be a single line")
	}
	trimmedNote := strings.TrimSpace(note)
	if trimmedNote == "" {
		return "", fmt.Errorf("ruling note must not be empty")
	}
	if !validCalendarDate(date) {
		return "", fmt.Errorf("invalid ruling date %q: want YYYY-MM-DD", date)
	}
	if findingRef == "" || bulletID("- "+findingRef+":") != findingRef {
		return "", fmt.Errorf("invalid finding ref %q", findingRef)
	}

	lines := strings.Split(doc, "\n")
	secStart, secEnd, ok := openSectionLineRange(lines)
	if !ok {
		return "", fmt.Errorf("missing ## Open to the human section")
	}

	matchIdx := -1
	matchCount := 0
	for i := secStart; i < secEnd; i++ {
		if id := bulletID(lines[i]); id == findingRef {
			matchIdx = i
			matchCount++
		}
	}
	if matchCount == 0 {
		return "", fmt.Errorf("missing bullet %q under ## Open to the human", findingRef)
	}
	if matchCount > 1 {
		return "", fmt.Errorf("duplicate bullet %q under ## Open to the human", findingRef)
	}

	if ruledRe.MatchString(lines[matchIdx]) {
		return "", fmt.Errorf("bullet %q is already ruled", findingRef)
	}
	insertAt := matchIdx + 1
	for i := matchIdx + 1; i < secEnd; i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" || bulletID(line) != "" {
			break
		}
		if ruledRe.MatchString(line) {
			return "", fmt.Errorf("bullet %q is already ruled", findingRef)
		}
		insertAt = i + 1
	}

	ruledLine := fmt.Sprintf("  Ruled (user, %s): %s", date, trimmedNote)
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:insertAt]...)
	out = append(out, ruledLine)
	out = append(out, lines[insertAt:]...)
	return strings.Join(out, "\n"), nil
}

// ValidateOpenRuleEdit verifies that content differs from existing only by a single valid Ruled (user, YYYY-MM-DD): <note> line attached to an unruled bullet under ## Open to the human.
func ValidateOpenRuleEdit(existing, content string) (bool, error) {
	if existing == content {
		return false, nil
	}
	if strings.Contains(existing, "\r") || strings.Contains(content, "\r") {
		return false, nil
	}
	before := strings.Split(existing, "\n")
	after := strings.Split(content, "\n")
	if len(after) != len(before)+1 {
		return false, nil
	}

	prefix := 0
	for prefix < len(before) && before[prefix] == after[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(before)-prefix && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	if prefix+suffix != len(before) {
		return false, nil
	}

	inserted := after[prefix]
	m := strictRuledLineRe.FindStringSubmatch(inserted)
	if m == nil {
		return false, nil
	}
	date, note := m[1], strings.TrimSpace(m[2])
	if !validCalendarDate(date) {
		return true, fmt.Errorf("invalid ruling date %q: want YYYY-MM-DD", date)
	}
	if note == "" {
		return true, fmt.Errorf("ruling note must not be empty")
	}

	secStart, secEnd, ok := openSectionLineRange(after)
	if !ok || prefix < secStart || prefix >= secEnd {
		return true, fmt.Errorf("Ruled line must be inside ## Open to the human")
	}

	// Walk backward from the inserted line to find its owning bullet without crossing a blank line.
	ownerIdx := -1
	for i := prefix - 1; i >= secStart; i-- {
		line := after[i]
		if strings.TrimSpace(line) == "" {
			return true, fmt.Errorf("Ruled line follows a blank line and is detached from any bullet")
		}
		if bulletID(line) != "" {
			ownerIdx = i
			break
		}
	}
	if ownerIdx < 0 {
		return true, fmt.Errorf("Ruled line has no owning bullet under ## Open to the human")
	}

	if ruledRe.MatchString(after[ownerIdx]) {
		return true, fmt.Errorf("bullet %q is already ruled", bulletID(after[ownerIdx]))
	}
	for i := ownerIdx + 1; i < secEnd; i++ {
		if i == prefix {
			continue
		}
		line := after[i]
		if strings.TrimSpace(line) == "" || bulletID(line) != "" {
			break
		}
		if ruledRe.MatchString(line) {
			return true, fmt.Errorf("bullet %q is already ruled", bulletID(after[ownerIdx]))
		}
	}
	return true, nil
}
