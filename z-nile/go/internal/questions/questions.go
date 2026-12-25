// Package questions parses, validates, discovers, and answers blocking questions.md files.
package questions

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// SectionOption is one selectable choice inside a questions.md section.
type SectionOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Cost  string `json:"cost"`
}

// Section is one ## Q<n> heading (or free-text fallback) inside a questions.md file.
type Section struct {
	Key     string          `json:"key"`
	Heading string          `json:"heading"`
	Prompt  string          `json:"prompt"`
	Options []SectionOption `json:"options"`
	Answer  string          `json:"answer,omitempty"`
}

// ParsedDoc is the parsed view of a questions.md file, including its raw SHA-256 digest.
type ParsedDoc struct {
	SHA256   string    `json:"sha256"`
	Sections []Section `json:"sections"`
	Answered bool      `json:"answered"`
}

// AnswerInput is one owner answer targeting a question section key (or positional section when Key is empty).
type AnswerInput struct {
	Key    string `json:"key,omitempty"`
	Choice string `json:"choice,omitempty"`
	Note   string `json:"note,omitempty"`
}

var (
	reH2Heading   = regexp.MustCompile(`^##\s+(.*?)\s*$`)
	reQKey        = regexp.MustCompile(`^(Q\d+)`)
	reH1Heading   = regexp.MustCompile(`^#\s+`)
	reBoldAnswer1 = regexp.MustCompile(`^\*\*Answer:\*\*\s*(.*)$`)
	reBoldAnswer2 = regexp.MustCompile(`^\*\*Answer\*\*:\s*(.*)$`)
	rePlainAnswer = regexp.MustCompile(`^Answer:\s*(.*)$`)
	reOptBoldPar  = regexp.MustCompile(`^\s*[-*]\s+\*\*([^*]+)\*\*\s*\(([^)]*)\)\s*:?\s*(.*)$`)
	reOptBold     = regexp.MustCompile(`^\s*[-*]\s+\*\*([^*]+)\*\*\s*:?\s*(.*)$`)
	reOptKeyPar   = regexp.MustCompile(`^\s*[-*]\s+Option\s+([A-Za-z0-9-]+)\s*\(([^)]*)\)`)
	reOptKey      = regexp.MustCompile(`^\s*[-*]\s+Option\s+([A-Za-z0-9-]+)\s*:`)
	reCostPrefix  = regexp.MustCompile(`^[Cc]ost:\s*`)
)

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func splitLines(norm string) []string {
	lines := strings.Split(norm, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" && strings.HasSuffix(norm, "\n") {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func answerLineStart(line string) (string, bool) {
	s := strings.TrimSpace(line)
	if m := reBoldAnswer1.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	if m := reBoldAnswer2.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	if m := rePlainAnswer.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	return "", false
}

func parseOption(line string) (SectionOption, bool) {
	if m := reOptBoldPar.FindStringSubmatch(line); m != nil {
		lbl := strings.TrimSpace(m[1])
		cost := strings.TrimSpace(reCostPrefix.ReplaceAllString(strings.TrimSpace(m[2]), ""))
		if lbl != "" {
			return SectionOption{Key: lbl, Label: lbl, Cost: cost}, true
		}
	}
	if m := reOptBold.FindStringSubmatch(line); m != nil {
		lbl := strings.TrimSpace(m[1])
		if lbl != "" {
			return SectionOption{Key: lbl, Label: lbl, Cost: ""}, true
		}
	}
	if m := reOptKeyPar.FindStringSubmatch(line); m != nil {
		lbl := "Option " + m[1]
		cost := strings.TrimSpace(reCostPrefix.ReplaceAllString(strings.TrimSpace(m[2]), ""))
		return SectionOption{Key: lbl, Label: lbl, Cost: cost}, true
	}
	if m := reOptKey.FindStringSubmatch(line); m != nil {
		lbl := "Option " + m[1]
		return SectionOption{Key: lbl, Label: lbl, Cost: ""}, true
	}
	return SectionOption{}, false
}

func parseBody(key, heading string, bodyLines []string) Section {
	var promptLines []string
	options := []SectionOption{}
	var answerLines []string
	inAnswer := false
	for _, line := range bodyLines {
		if !inAnswer {
			if first, ok := answerLineStart(line); ok {
				inAnswer = true
				if first != "" {
					answerLines = append(answerLines, first)
				}
			} else if opt, ok := parseOption(line); ok {
				options = append(options, opt)
			} else {
				promptLines = append(promptLines, line)
			}
		} else {
			answerLines = append(answerLines, line)
		}
	}
	ansText := strings.TrimSpace(strings.Join(answerLines, "\n"))
	return Section{
		Key:     key,
		Heading: heading,
		Prompt:  strings.TrimSpace(strings.Join(promptLines, "\n")),
		Options: options,
		Answer:  ansText,
	}
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Parse parses raw questions.md text into structured sections and fails closed on empty, heading-only, or duplicate-key docs.
func Parse(raw string) ParsedDoc {
	hash := sha256Hex(raw)
	norm := normalizeNewlines(raw)
	lines := splitLines(norm)
	type rawSection struct {
		key     string
		heading string
		lines   []string
	}
	var rawSections []rawSection
	curIdx := -1
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			if m := reH2Heading.FindStringSubmatch(line); m != nil {
				idx := len(rawSections) + 1
				qKey := fmt.Sprintf("Q%d", idx)
				if km := reQKey.FindStringSubmatch(m[1]); km != nil {
					qKey = km[1]
				}
				rawSections = append(rawSections, rawSection{key: qKey, heading: m[1]})
				curIdx = len(rawSections) - 1
				continue
			}
		}
		if curIdx >= 0 {
			rawSections[curIdx].lines = append(rawSections[curIdx].lines, line)
		}
	}
	sections := []Section{}
	hasDupKey := false
	if len(rawSections) > 0 {
		seen := make(map[string]bool, len(rawSections))
		for _, rs := range rawSections {
			low := strings.ToLower(rs.key)
			if seen[low] {
				hasDupKey = true
			}
			seen[low] = true
			sections = append(sections, parseBody(rs.key, rs.heading, rs.lines))
		}
	} else {
		var bodyLines []string
		hasNonHeading := false
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && !reH1Heading.MatchString(trimmed) && trimmed != "#" {
				hasNonHeading = true
				bodyLines = append(bodyLines, line)
			}
		}
		if hasNonHeading {
			sections = append(sections, parseBody("Q1", "Question", bodyLines))
		}
	}
	answered := len(sections) > 0 && !hasDupKey
	for _, sec := range sections {
		if sec.Answer == "" {
			answered = false
			break
		}
	}
	return ParsedDoc{
		SHA256:   hash,
		Sections: sections,
		Answered: answered,
	}
}

// IsUnanswered reports whether raw questions.md content has any unanswered section, duplicate key, or zero sections.
func IsUnanswered(raw string) bool {
	return !Parse(raw).Answered
}

func formatAnswer(inp AnswerInput) (string, error) {
	choice := strings.TrimSpace(inp.Choice)
	note := strings.TrimSpace(inp.Note)
	if choice == "" && note == "" {
		return "", errors.New("answer is empty")
	}
	if strings.ContainsRune(choice, 0) || strings.ContainsRune(note, 0) {
		return "", errors.New("answer contains NUL byte")
	}
	c := normalizeNewlines(choice)
	n := normalizeNewlines(note)
	text := c
	switch {
	case c != "" && n != "":
		text = c + " — " + n
	case c == "":
		text = n
	}
	return "**Answer:** " + text, nil
}

// ApplyAnswers writes owner answers into raw questions.md while preserving preamble, headings, prompts, and options.
func ApplyAnswers(raw string, inputs []AnswerInput) (string, error) {
	if len(inputs) == 0 {
		return "", errors.New("at least one answer is required")
	}
	norm := normalizeNewlines(raw)
	lines := splitLines(norm)
	type chunk struct {
		key     string
		heading string
		lines   []string
	}
	var preamble []string
	var chunks []chunk
	curIdx := -1
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			if m := reH2Heading.FindStringSubmatch(line); m != nil {
				idx := len(chunks) + 1
				qKey := fmt.Sprintf("Q%d", idx)
				if km := reQKey.FindStringSubmatch(m[1]); km != nil {
					qKey = km[1]
				}
				chunks = append(chunks, chunk{key: qKey, heading: m[1], lines: []string{line}})
				curIdx = len(chunks) - 1
				continue
			}
		}
		if curIdx >= 0 {
			chunks[curIdx].lines = append(chunks[curIdx].lines, line)
		} else {
			preamble = append(preamble, line)
		}
	}
	if len(chunks) == 0 {
		formatted, err := formatAnswer(inputs[0])
		if err != nil {
			return "", err
		}
		var keep []string
		for _, line := range lines {
			if _, ok := answerLineStart(line); ok {
				break
			}
			keep = append(keep, line)
		}
		base := strings.TrimRight(strings.Join(keep, "\n"), " \t\n")
		if base == "" {
			return formatted + "\n", nil
		}
		return base + "\n\n" + formatted + "\n", nil
	}
	seen := make(map[string]bool, len(chunks))
	for _, ch := range chunks {
		low := strings.ToLower(ch.key)
		if seen[low] {
			return "", fmt.Errorf("duplicate question section %q", ch.key)
		}
		seen[low] = true
	}
	applied := 0
	matched := make(map[int]bool, len(chunks))
	for _, inp := range inputs {
		formatted, err := formatAnswer(inp)
		if err != nil {
			if err.Error() == "answer contains NUL byte" {
				return "", err
			}
			continue
		}
		wanted := strings.TrimSpace(inp.Key)
		target := -1
		if wanted != "" {
			wantLow := strings.ToLower(wanted)
			for i, ch := range chunks {
				if strings.ToLower(ch.key) == wantLow || strings.ToLower(ch.heading) == wantLow {
					target = i
					break
				}
			}
			if target < 0 {
				return "", fmt.Errorf("unknown question section %q", wanted)
			}
		} else {
			for i := range chunks {
				if !matched[i] {
					target = i
					break
				}
			}
			if target < 0 {
				target = len(chunks) - 1
			}
		}
		matched[target] = true
		ch := &chunks[target]
		cutAt := -1
		for k := 1; k < len(ch.lines); k++ {
			if _, ok := answerLineStart(ch.lines[k]); ok {
				cutAt = k
				break
			}
		}
		if cutAt >= 0 {
			ch.lines = ch.lines[:cutAt]
		}
		for len(ch.lines) > 1 && strings.TrimSpace(ch.lines[len(ch.lines)-1]) == "" {
			ch.lines = ch.lines[:len(ch.lines)-1]
		}
		ch.lines = append(ch.lines, "", formatted)
		applied++
	}
	if applied == 0 {
		return "", errors.New("at least one non-empty answer is required")
	}
	var outParts []string
	if len(preamble) > 0 {
		if pre := strings.TrimRight(strings.Join(preamble, "\n"), " \t\n"); pre != "" {
			outParts = append(outParts, pre)
		}
	}
	for _, ch := range chunks {
		outParts = append(outParts, strings.Join(ch.lines, "\n"))
	}
	return strings.Join(outParts, "\n\n") + "\n", nil
}

// ValidatePublishEdit refuses carriage returns and ensures every existing ## heading line remains present in content.
func ValidatePublishEdit(existing, content string) error {
	if strings.Contains(content, "\r") {
		return errors.New("carriage returns are not allowed in questions.md")
	}
	present := make(map[string]bool)
	for _, line := range strings.Split(normalizeNewlines(content), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			present[trimmed] = true
		}
	}
	for _, line := range strings.Split(normalizeNewlines(existing), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") && !present[trimmed] {
			return fmt.Errorf("questions.md edit drops existing heading %q", trimmed)
		}
	}
	return nil
}
