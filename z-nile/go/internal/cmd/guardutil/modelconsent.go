package guardutil

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ConsentFile and ConsentTitle identify the model consent ledger on main.
const (
	ConsentFile  = ".trackers/z-nile/model-consent.md"
	ConsentTitle = "# model consent"
)

// ConsentHeader lists the tab-separated column names of model-consent.md.
var ConsentHeader = []string{"when", "who", "cli", "kind", "needed", "stand-in", "answer"}

// ConsentRow describes one recorded human consent row from model-consent.md.
type ConsentRow struct {
	When    string
	Who     string
	CLI     string
	Kind    string
	Needed  string
	StandIn []string
	Answer  string
	Line    int
}

var consentTimeRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)

// ParseConsent parses and validates model-consent.md text matching z-nile/engine/modelconsent.luau.
func ParseConsent(text, path string) ([]ConsentRow, error) {
	rows := make([]ConsentRow, 0)
	if text == "" {
		return rows, nil
	}
	lines := strings.Split(text, "\n")
	if lines[0] != ConsentTitle {
		return nil, fmt.Errorf("%s: line 1 is not %s", path, ConsentTitle)
	}
	wantHeader := strings.Join(ConsentHeader, "\t")
	if len(lines) < 2 || lines[1] != wantHeader {
		return nil, fmt.Errorf("%s: line 2 is not the header (%s)", path, strings.Join(ConsentHeader, ", "))
	}
	for i := 2; i < len(lines); i++ {
		line := lines[i]
		if line == "" {
			continue
		}
		lineNo := i + 1
		c := strings.Split(line, "\t")
		if len(c) != len(ConsentHeader) {
			return nil, fmt.Errorf("%s: line %d has %d fields, not %d", path, lineNo, len(c), len(ConsentHeader))
		}
		at := fmt.Sprintf("%s: line %d", path, lineNo)
		if !consentTimeRe.MatchString(c[0]) {
			return nil, fmt.Errorf("%s: when is %s, not a UTC time (2026-11-24T20:00:00Z)", at, c[0])
		}
		if c[1] == "" {
			return nil, fmt.Errorf("%s: who is empty", at)
		}
		if !slices.Contains(CLIs, c[2]) {
			return nil, fmt.Errorf("%s: cli is %s, not a supported CLI (%s)", at, c[2], strings.Join(CLIs, ", "))
		}
		if c[3] != "writing" && c[3] != "review" {
			return nil, fmt.Errorf("%s: kind is %s: writing or review", at, c[3])
		}
		if !slices.Contains(Aliases, c[4]) {
			return nil, fmt.Errorf("%s: needed is %s, not a level (%s)", at, c[4], strings.Join(Aliases, ", "))
		}
		if c[5] == "" {
			return nil, fmt.Errorf("%s: stand-in names no model", at)
		}
		standIn := strings.Split(c[5], ",")
		for _, id := range standIn {
			if !IsModelID(id) {
				return nil, fmt.Errorf("%s: stand-in names %s, which is not a model id", at, id)
			}
		}
		if c[6] != "yes" && c[6] != "no" {
			return nil, fmt.Errorf("%s: answer is %s: yes or no", at, c[6])
		}
		rows = append(rows, ConsentRow{
			When:    c[0],
			Who:     c[1],
			CLI:     c[2],
			Kind:    c[3],
			Needed:  c[4],
			StandIn: standIn,
			Answer:  c[6],
			Line:    lineNo,
		})
	}
	return rows, nil
}

// LatestConsent returns the newest ConsentRow matching cli, kind, and needed, or nil when none matches.
func LatestConsent(rows []ConsentRow, cliName, kind, needed string) *ConsentRow {
	var found *ConsentRow
	for i := range rows {
		r := &rows[i]
		if r.CLI == cliName && r.Kind == kind && r.Needed == needed {
			found = r
		}
	}
	return found
}
