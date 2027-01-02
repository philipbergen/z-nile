// Package approvallessons reads owner approval and rejection history from origin/main and matches relevant patterns.
package approvallessons

import (
	"fmt"
	"strings"

	"znile/internal/trackerfmt"
)

// Matching, grouping, and formatting limits for owner approval and rejection patterns.
const (
	KindRejection     = "rejection"
	KindApproval      = "approval"
	DefaultLimit      = 5
	MaxExamples       = 3
	MaxExampleBytes   = 160
	MinMatchScore     = 4
	MinApprovalCohort = 2
)

// Rejection describes one recorded owner rework entry from rework.md.
type Rejection struct {
	N      int
	Stage  string
	When   string
	Guess  string
	Owner  string
	Lesson string
	Ask    string
}

// TicketHistory holds the parsed metadata, human approval status, and rejections for one historical issue.
type TicketHistory struct {
	ID           string
	Title        string
	Type         string
	Risk         string
	Tributary    string
	TouchedPaths []string
	Approved     bool
	Rejections   []Rejection
}

// Target describes the issue being designed or walked for pattern matching.
type Target struct {
	ID           string
	Type         string
	Risk         string
	Tributary    string
	TouchedPaths []string
}

// Example is one concrete historical citation shown under a matched pattern.
type Example struct {
	ID    string
	Stage string
	When  string
	Text  string
}

// Pattern is one grouped owner rejection or approval baseline pattern.
type Pattern struct {
	Key           string
	Kind          string
	Stage         string
	Score         int
	ApprovedCount int
	RejectCount   int
	RejectTickets int
	Examples      []Example
	Summary       string
	Why           string
}

// MatchOptions configures optional word-query filtering and maximum returned patterns.
type MatchOptions struct {
	QueryWords []string
	Limit      int
}

// IsHumanApprovalWho reports whether an approval.md who cell represents a human owner.
func IsHumanApprovalWho(who string) bool {
	w := strings.TrimSpace(who)
	return w != "" && !strings.HasPrefix(w, "agent:") && !strings.HasPrefix(w, "dispatch:")
}

// IsHumanProvenanceApproval reports whether a provenance.md row records a human owner approval.
func IsHumanProvenanceApproval(event, actor string) bool {
	return event == "approved" && strings.HasPrefix(strings.TrimSpace(actor), "human:")
}

func trimOuterQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

// TargetFromDoc builds a Match Target from an issue ID and its markdown document text.
func TargetFromDoc(id, doc string) Target {
	front := trackerfmt.LenientFront(doc)
	return Target{
		ID:           id,
		Type:         front["type"],
		Risk:         front["risk"],
		Tributary:    front["tributary"],
		TouchedPaths: trackerfmt.TouchedModules(doc),
	}
}

// RecordFromTexts parses an issue's document, approval.md, provenance.md, and rework.md into a TicketHistory.
func RecordFromTexts(id, doc, approvalText, provText, reworkText string) (TicketHistory, []string) {
	front := trackerfmt.LenientFront(doc)
	rec := TicketHistory{
		ID:           id,
		Title:        trimOuterQuotes(front["title"]),
		Type:         front["type"],
		Risk:         front["risk"],
		Tributary:    front["tributary"],
		TouchedPaths: trackerfmt.TouchedModules(doc),
	}
	var warnings []string

	if approvalText != "" {
		rows, err := trackerfmt.ParseApproval(approvalText)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s/approval.md: %v", id, err))
		} else {
			for _, row := range rows {
				if IsHumanApprovalWho(row.Who) {
					rec.Approved = true
					break
				}
			}
		}
	}

	if provText != "" {
		rows, err := trackerfmt.ParseProvenance(provText)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s/provenance.md: %v", id, err))
		} else {
			for _, row := range rows {
				if IsHumanProvenanceApproval(row.Event, row.Actor) {
					rec.Approved = true
					break
				}
			}
		}
	}

	if reworkText != "" {
		entries, err := trackerfmt.ParseRework(reworkText)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s/rework.md: %v", id, err))
		} else {
			for _, e := range entries {
				rec.Rejections = append(rec.Rejections, Rejection{
					N:      e.N,
					Stage:  e.Stage,
					When:   e.When,
					Guess:  e.Guess,
					Owner:  e.Owner,
					Lesson: e.Lesson,
					Ask:    e.Ask,
				})
			}
		}
	}

	return rec, warnings
}
