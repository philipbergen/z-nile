package query

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/trackerfmt"
)

// Purposes of the two implicit tributaries.
const (
	// UnsortedPurpose is the purpose line of the implicit `unsorted` tributary.
	UnsortedPurpose = "Open units that name no tributary yet: give the unit a tributary: line."
	// EarlierPurpose is the purpose line of the implicit `earlier-work` tributary.
	EarlierPurpose = "Done units that name no tributary."
)

var (
	tributaryNameRe   = regexp.MustCompile(`^(?:[a-z]|[a-z][a-z0-9-]*[a-z0-9])$`)
	tributaryReserved = map[string]bool{
		"backlog":      true,
		"active":       true,
		"done":         true,
		"closed":       true,
		"retired":      true,
		"unsorted":     true,
		"earlier-work": true,
		"all":          true,
	}
)

// CheckTributaries returns the problems of the definitions: a duplicate, empty, badly formed or reserved name, and a missing purpose.
func CheckTributaries(list []Tributary) []string {
	problems := make([]string, 0)
	names := make(map[string]bool)
	for _, tr := range list {
		if tr.Name == "" {
			problems = append(problems, "a tributary has an empty name")
		} else if names[tr.Name] {
			problems = append(problems, fmt.Sprintf("tributary %s is named twice", tr.Name))
		} else if tributaryReserved[tr.Name] {
			problems = append(problems, fmt.Sprintf("tributary %s uses a reserved word (backlog, active, done, closed, retired, unsorted, earlier-work, all)", tr.Name))
		} else if !tributaryNameRe.MatchString(tr.Name) || strings.Contains(tr.Name, "--") {
			problems = append(problems, fmt.Sprintf("tributary %s: a name is lowercase words joined by hyphens", tr.Name))
		}
		names[tr.Name] = true
		if strings.TrimSpace(tr.Purpose) == "" {
			problems = append(problems, fmt.Sprintf("tributary %s has no purpose", tr.Name))
		}
		if tr.Deadline != "" {
			if err := trackerfmt.ValidateISODate(tr.Deadline); err != nil {
				problems = append(problems, fmt.Sprintf("tributary %s has an invalid deadline: %s", tr.Name, err.Error()))
			}
		}
		if tr.POC != "" {
			if err := trackerfmt.ValidatePOC(tr.POC); err != nil {
				problems = append(problems, fmt.Sprintf("tributary %s has an invalid poc: %s", tr.Name, err.Error()))
			}
		}
		if len(tr.Assignees) > 0 {
			if _, err := trackerfmt.ValidateAssignees(tr.Assignees); err != nil {
				problems = append(problems, fmt.Sprintf("tributary %s has invalid assignees: %s", tr.Name, err.Error()))
			}
		}
	}
	return problems
}

// CheckTributaryUnit returns the problem of a unit's declared value, or "" when it declares none or a defined one; what names the unit.
func CheckTributaryUnit(list []Tributary, what, declared string) string {
	if declared == "" {
		return ""
	}
	for _, tr := range list {
		if tr.Name == declared {
			return ""
		}
	}
	return fmt.Sprintf("%s has tributary: %s, which %s does not define", what, declared, TributariesFile)
}

// CommonTributary returns the tributary every one of declared names, or "" when one has none or two differ.
func CommonTributary(declared []string) string {
	found := ""
	for _, d := range declared {
		if d == "" || (found != "" && found != d) {
			return ""
		}
		found = d
	}
	return found
}

// Standing says where a unit stands, by the one rule the board's counts and the themes facts share.
type Standing string

// The standings, in the order ClassifyUnit decides them.
const (
	// StandingDone is a landed unit.
	StandingDone Standing = "done"
	// StandingOwner is a unit waiting on the owner for something other than approval (a question, a blocked idea).
	StandingOwner Standing = "owner"
	// StandingApproval is a unit waiting for the owner's approval.
	StandingApproval Standing = "approval"
	// StandingFlight is a unit being designed, bundled, coded or reviewed.
	StandingFlight Standing = "flight"
	// StandingOpen is a unit nobody has started.
	StandingOpen Standing = "open"
)

// UnitFact is what ClassifyUnit reads of a unit: Active is being in active/, Asks it or a member holding questions.md, Holders the
// live workers that hold it or a member. A stored claim with no live holder is no input at all.
type UnitFact struct {
	Done     bool
	Active   bool
	Asks     bool
	Holders  int
	Approval bool
}

// InFlight reports whether a unit is being worked on: it is in active/ or a live worker holds it.
func (u UnitFact) InFlight() bool {
	return u.Active || u.Holders > 0
}

// ClassifyUnit returns where a unit stands; the first that holds decides: done, owner, approval, flight, else open.
func ClassifyUnit(u UnitFact) Standing {
	switch {
	case u.Done:
		return StandingDone
	case u.Asks:
		return StandingOwner
	case u.Approval:
		return StandingApproval
	case u.InFlight():
		return StandingFlight
	}
	return StandingOpen
}

// TributaryRow is one tributary with the four counts of its units.
type TributaryRow struct {
	Name       string   `json:"name"`
	Purpose    string   `json:"purpose"`
	Deadline   string   `json:"deadline,omitempty"`
	POC        string   `json:"poc,omitempty"`
	Assignees  []string `json:"assignees,omitempty"`
	Implicit   bool     `json:"implicit"`
	Done       int      `json:"done"`
	InFlight   int      `json:"inFlight"`
	Waiting    int      `json:"waiting"`
	NotStarted int      `json:"notStarted"`
}

// TributaryMember is one unit counted under a tributary.
type TributaryMember struct {
	Tributary string
	Standing  Standing
}

// CountTributaries returns each defined tributary in file order with its counts, then `unsorted` and `earlier-work` when they have
// units; a member whose name no definition has is counted under `unsorted`.
func CountTributaries(list []Tributary, members []TributaryMember) []TributaryRow {
	rows := make([]TributaryRow, 0, len(list)+2)
	at := make(map[string]int, len(list)+2)
	add := func(name, purpose string, implicit bool) {
		at[name] = len(rows)
		rows = append(rows, TributaryRow{Name: name, Purpose: purpose, Implicit: implicit})
	}
	for _, tr := range list {
		if _, ok := at[tr.Name]; !ok {
			at[tr.Name] = len(rows)
			rows = append(rows, TributaryRow{
				Name:      tr.Name,
				Purpose:   tr.Purpose,
				Deadline:  tr.Deadline,
				POC:       tr.POC,
				Assignees: slices.Clone(tr.Assignees),
				Implicit:  false,
			})
		}
	}
	if slices.ContainsFunc(members, func(m TributaryMember) bool {
		_, ok := at[m.Tributary]
		return !ok && m.Tributary != TributaryEarlier
	}) {
		add(TributaryUnsorted, UnsortedPurpose, true)
	}
	if slices.ContainsFunc(members, func(m TributaryMember) bool { return m.Tributary == TributaryEarlier }) {
		add(TributaryEarlier, EarlierPurpose, true)
	}
	for _, m := range members {
		i, ok := at[m.Tributary]
		if !ok {
			i = at[TributaryUnsorted]
		}
		r := &rows[i]
		switch m.Standing {
		case StandingDone:
			r.Done++
		case StandingFlight:
			r.InFlight++
		case StandingOwner, StandingApproval:
			r.Waiting++
		default:
			r.NotStarted++
		}
	}
	return rows
}
