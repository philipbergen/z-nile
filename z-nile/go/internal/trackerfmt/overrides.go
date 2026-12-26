package trackerfmt

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Overrides holds the parsed Regression guard Overrides: entry from a ticket document.
type Overrides struct {
	OK       bool
	Value    string
	SubLines []string
	Paths    []string
	Rest     string
	IsNone   bool
	Problem  string
	Template bool
}

var (
	ovHeadingLineRe     = regexp.MustCompile(`^(#+)\s+(.*?)\s*$`)
	ovListItemRe        = regexp.MustCompile(`^\s*[-*+]\s+(.*)$`)
	ovListLineRe        = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s`)
	ovOverridesLineRe   = regexp.MustCompile(`^Overrides\s*:\s*(.*?)\s*$`)
	ovBacktickSpanRe    = regexp.MustCompile("`([^`]+)`")
	ovBacktickAnySpanRe = regexp.MustCompile("`([^`]*)`")
	ovTrailingLineNumRe = regexp.MustCompile(`:\d+$`)
)

func ovIsFence(line string) bool {
	s := strings.TrimLeft(line, " \t\r\n")
	return strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~")
}

func ovGuardLines(doc string) ([]string, string) {
	out := make([]string, 0)
	level := 0
	sections := 0
	done := false
	fenced := false
	for _, line := range strings.Split(doc, "\n") {
		fence := ovIsFence(line)
		if fence {
			fenced = !fenced
		}
		m := ovHeadingLineRe.FindStringSubmatch(line)
		if !fenced && m != nil && strings.ToLower(strings.TrimSpace(m[2])) == "regression guard" {
			sections++
		}
		if level == 0 {
			if !fenced && m != nil && strings.ToLower(strings.TrimSpace(m[2])) == "regression guard" {
				level = len(m[1])
			}
		} else {
			if !fenced && !fence && m != nil && len(m[1]) <= level {
				done = true
			}
			if !done {
				out = append(out, line)
			}
		}
	}
	if level == 0 {
		return nil, "has no Regression guard section"
	}
	if sections > 1 {
		return nil, fmt.Sprintf("Regression guard appears %d times", sections)
	}
	return out, ""
}

func ovEntryOf(line string) (string, bool) {
	plain := strings.TrimSpace(line)
	if m := ovListItemRe.FindStringSubmatch(plain); m != nil {
		plain = m[1]
	}
	plain = strings.ReplaceAll(plain, "**", "")
	plain = strings.ReplaceAll(plain, "__", "")
	if m := ovOverridesLineRe.FindStringSubmatch(plain); m != nil {
		return m[1], true
	}
	return "", false
}

func ovIndentOf(line string) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return n
}

func ovEntrySubLines(lines []string, at int) []string {
	out := make([]string, 0)
	entryLine := lines[at]
	entryIsList := ovListItemRe.MatchString(entryLine)
	for i := at + 1; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			break
		}
		if entryIsList {
			if ovIndentOf(line) > ovIndentOf(entryLine) {
				out = append(out, line)
			} else {
				break
			}
		} else if ovListLineRe.MatchString(line) || ovIndentOf(line) > 0 {
			out = append(out, line)
		} else {
			break
		}
	}
	return out
}

// OverridesOf reads the canonical Regression guard Overrides: entry from doc.
func OverridesOf(doc string) Overrides {
	lines, secProblem := ovGuardLines(doc)
	if secProblem != "" {
		return Overrides{OK: false, Problem: secProblem}
	}
	entries := 0
	value := ""
	at := -1
	for i, line := range lines {
		if v, ok := ovEntryOf(line); ok {
			entries++
			value = v
			at = i
		}
	}
	if entries == 0 {
		return Overrides{OK: false, Problem: "no Overrides: line"}
	}
	if entries > 1 {
		return Overrides{OK: false, Problem: fmt.Sprintf("Overrides: appears %d times", entries)}
	}
	subs := ovEntrySubLines(lines, at)
	effective := value
	if value == "" && len(subs) > 0 {
		effective = strings.Join(subs, "\n")
	}
	paths := make([]string, 0)
	for _, sm := range ovBacktickSpanRe.FindAllStringSubmatch(effective, -1) {
		span := sm[1]
		if !strings.ContainsAny(span, " \t\r\n") && strings.Contains(span, "tests/acceptance/") {
			paths = append(paths, ovTrailingLineNumRe.ReplaceAllString(span, ""))
		}
	}
	rest := ovBacktickAnySpanRe.ReplaceAllStringFunc(effective, func(full string) string {
		span := full[1 : len(full)-1]
		if strings.Contains(span, "/") || strings.ContainsAny(span, " \t\r\n") {
			return ""
		}
		return full
	})
	bare := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
	isNone := bare == "none" || strings.HasPrefix(bare, "none (")
	return Overrides{
		OK:       true,
		Value:    value,
		SubLines: subs,
		Paths:    paths,
		Rest:     rest,
		IsNone:   isNone,
		Template: strings.Contains(effective, "<promoted specs"),
	}
}

// Effective returns the Overrides entry value joined with its sub-lines.
func (o Overrides) Effective() string {
	if len(o.SubLines) == 0 {
		return o.Value
	}
	if o.Value == "" {
		return strings.Join(o.SubLines, "\n")
	}
	return o.Value + "\n" + strings.Join(o.SubLines, "\n")
}

// HasPathToken reports whether target appears as a bounded path token inside the Overrides entry.
func (o Overrides) HasPathToken(target string) bool {
	if !o.OK || o.IsNone || o.Template || target == "" {
		return false
	}
	return containsPathToken(o.Effective(), target)
}

// OverridesEqual reports whether base and tip have identical canonical Overrides entries.
func OverridesEqual(base, tip Overrides) bool {
	return base.OK == tip.OK &&
		base.Problem == tip.Problem &&
		base.Value == tip.Value &&
		slices.Equal(base.SubLines, tip.SubLines) &&
		slices.Equal(base.Paths, tip.Paths)
}
