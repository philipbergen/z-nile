// Package audit implements the native Go handler for `./zn audit` and its provenance and rework checks.
package audit

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ProvenanceEvents lists the allowed event names in a provenance.md table.
var ProvenanceEvents = []string{"approved", "unblocked", "confirmed", "ranked", "rafted", "delivered"}

// ProvenanceRow holds one parsed four-cell row of a provenance.md record.
type ProvenanceRow struct {
	When   string
	Event  string
	Actor  string
	Detail string
}

var (
	provHeaderRe     = regexp.MustCompile(`^# Provenance: (\S+)$`)
	provRowRe        = regexp.MustCompile(`^\| (\d{4}-\d{2}-\d{2} \d{2}:\d{2}) \| (\S+) \| ([^|]*) \| ([^|]*) \|$`)
	provHumanActorRe = regexp.MustCompile(`^human:\S`)
	provAgentActorRe = regexp.MustCompile(`^agent:[a-z0-9-]+ effort [A-Za-z0-9]+$`)
	provFolderIDRe   = regexp.MustCompile(`/([fdcR]\d{4})/provenance\.md$`)
)

func stripActorSuffix(value string) string {
	if s, ok := strings.CutSuffix(value, " (from git)"); ok {
		return s
	}
	if s, ok := strings.CutSuffix(value, " (from git, first add)"); ok {
		return s
	}
	return value
}

func isLiveActorForm(value string) bool {
	if strings.ContainsAny(value, "\r\n|") {
		return false
	}
	if provHumanActorRe.MatchString(value) {
		return true
	}
	return provAgentActorRe.MatchString(value)
}

// IsValidProvenanceActor reports whether value matches the stored provenance actor grammar.
func IsValidProvenanceActor(value string) bool {
	base := stripActorSuffix(value)
	return base == "unknown" || isLiveActorForm(base)
}

// ParseProvenance validates and parses a provenance.md file strictly according to provenance.luau.
func ParseProvenance(text string) ([]ProvenanceRow, error) {
	if text == "" || !strings.HasSuffix(text, "\n") {
		return nil, fmt.Errorf("record is missing its final newline")
	}
	lines := strings.Split(text[:len(text)-1], "\n")
	for i, line := range lines {
		if strings.ContainsRune(line, '\r') {
			return nil, fmt.Errorf("line %d contains a carriage return", i+1)
		}
	}
	if len(lines) < 1 || !provHeaderRe.MatchString(lines[0]) {
		return nil, fmt.Errorf("line 1 is not `# Provenance: <id>`")
	}
	if len(lines) < 2 || lines[1] != "" {
		return nil, fmt.Errorf("line 2 is not empty")
	}
	if len(lines) < 3 || lines[2] != "| when | event | actor | detail |" {
		return nil, fmt.Errorf("line 3 is not the table header")
	}
	if len(lines) < 4 || lines[3] != "|---|---|---|---|" {
		return nil, fmt.Errorf("line 4 is not the table separator")
	}
	rows := make([]ProvenanceRow, 0, len(lines)-4)
	for i := 4; i < len(lines); i++ {
		line := lines[i]
		m := provRowRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("line %d is not a four-cell row: %s", i+1, line)
		}
		when, event, actor, detail := m[1], m[2], m[3], m[4]
		if !slices.Contains(ProvenanceEvents, event) {
			return nil, fmt.Errorf("line %d: unknown event %s", i+1, event)
		}
		if !IsValidProvenanceActor(actor) {
			return nil, fmt.Errorf("line %d: bad actor %s", i+1, actor)
		}
		rows = append(rows, ProvenanceRow{
			When:   when,
			Event:  event,
			Actor:  actor,
			Detail: detail,
		})
	}
	return rows, nil
}

// ProvenanceProblems returns the audit problem messages for the provenance.md file at path.
func ProvenanceProblems(path, text string) []string {
	if _, err := ParseProvenance(text); err != nil {
		return []string{fmt.Sprintf("%s: %s", path, err.Error())}
	}
	fm := provFolderIDRe.FindStringSubmatch(path)
	if fm == nil {
		return nil
	}
	folderID := fm[1]
	firstLine := text
	if nl := strings.IndexByte(text, '\n'); nl >= 0 {
		firstLine = text[:nl]
	}
	hm := provHeaderRe.FindStringSubmatch(firstLine)
	header := ""
	if hm != nil {
		header = hm[1]
	}
	if header != folderID {
		return []string{fmt.Sprintf("%s: the header names %s, not %s", path, header, folderID)}
	}
	return nil
}
