package guardutil

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ProvenanceEvents lists every allowed event name in a provenance.md table.
var ProvenanceEvents = []string{"approved", "unblocked", "confirmed", "ranked", "rafted", "delivered"}

// ProvenancePublishedEvents lists the provenance events that direct origin/main publishes may append.
var ProvenancePublishedEvents = []string{"unblocked", "confirmed", "ranked"}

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
	provDetailNLRe   = regexp.MustCompile(`[\r\n]+`)
)

func stripProvenanceActorSuffix(value string) string {
	if s, ok := strings.CutSuffix(value, " (from git)"); ok {
		return s
	}
	if s, ok := strings.CutSuffix(value, " (from git, first add)"); ok {
		return s
	}
	return value
}

func isLiveProvenanceForm(value string) bool {
	if strings.ContainsAny(value, "\r\n|") {
		return false
	}
	if provHumanActorRe.MatchString(value) {
		return true
	}
	return provAgentActorRe.MatchString(value)
}

// IsLiveProvenanceActor reports whether value is a recordable live actor (no git suffix and not "unknown").
func IsLiveProvenanceActor(value string) bool {
	return isLiveProvenanceForm(value) && stripProvenanceActorSuffix(value) == value
}

// IsValidProvenanceActor reports whether value matches the stored provenance actor grammar.
func IsValidProvenanceActor(value string) bool {
	base := stripProvenanceActorSuffix(value)
	return base == "unknown" || isLiveProvenanceForm(base)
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

// RenderProvenance serializes id and rows into the canonical provenance.md format.
func RenderProvenance(id string, rows []ProvenanceRow) string {
	var b strings.Builder
	b.WriteString("# Provenance: ")
	b.WriteString(id)
	b.WriteString("\n\n| when | event | actor | detail |\n|---|---|---|---|\n")
	for _, r := range rows {
		b.WriteString("| ")
		b.WriteString(r.When)
		b.WriteString(" | ")
		b.WriteString(r.Event)
		b.WriteString(" | ")
		b.WriteString(r.Actor)
		b.WriteString(" | ")
		b.WriteString(r.Detail)
		b.WriteString(" |\n")
	}
	return b.String()
}

func cleanProvenanceDetail(detail string) string {
	piped := strings.ReplaceAll(detail, "|", "/")
	return provDetailNLRe.ReplaceAllString(piped, " ")
}

// RecordProvenance appends one validated row to existing provenance.md text (or starts a new record when hasExisting is false).
func RecordProvenance(existing string, hasExisting bool, id, event, actor, detail, now string) (string, error) {
	if !slices.Contains(ProvenanceEvents, event) {
		return "", fmt.Errorf("unknown event %s", event)
	}
	if !IsLiveProvenanceActor(actor) {
		return "", fmt.Errorf("not a recordable actor: %s", actor)
	}
	var rows []ProvenanceRow
	if hasExisting {
		parsed, err := ParseProvenance(existing)
		if err != nil {
			return "", err
		}
		rows = parsed
	}
	rows = append(rows, ProvenanceRow{
		When:   now,
		Event:  event,
		Actor:  actor,
		Detail: cleanProvenanceDetail(detail),
	})
	return RenderProvenance(id, rows), nil
}
