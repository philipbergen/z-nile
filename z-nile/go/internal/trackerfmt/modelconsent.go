package trackerfmt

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

// ModelCLIs and ModelAliases define the single canonical lists of supported CLIs and tier aliases.
var (
	ModelCLIs     = []string{"claude", "grok", "agent", "kimi", "agy"}
	ModelAliases  = []string{"xlight", "light", "heavy", "ultra"}
	ConsentHeader = []string{"when", "who", "cli", "kind", "needed", "stand-in", "answer"}
)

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

var (
	modelIDRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(\[[A-Za-z0-9._-]+\])?$`)
	consentTimeRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
)

// IsModelID reports whether s matches the ledger model-ID grammar with an optional single trailing bracket context marker.
func IsModelID(s string) bool {
	return modelIDRe.MatchString(s)
}

func validateConsentRow(row ConsentRow, at string) error {
	if !consentTimeRe.MatchString(row.When) {
		return fmt.Errorf("%s: when is %s, not a UTC time (2026-11-24T20:00:00Z)", at, row.When)
	}
	if row.Who == "" {
		return fmt.Errorf("%s: who is empty", at)
	}
	if strings.ContainsAny(row.Who, "\t\r\n") {
		return fmt.Errorf("%s: who must not contain tabs or line breaks", at)
	}
	if !slices.Contains(ModelCLIs, row.CLI) {
		return fmt.Errorf("%s: cli is %s, not a supported CLI (%s)", at, row.CLI, strings.Join(ModelCLIs, ", "))
	}
	if row.Kind != "writing" && row.Kind != "review" {
		return fmt.Errorf("%s: kind is %s: writing or review", at, row.Kind)
	}
	if !slices.Contains(ModelAliases, row.Needed) {
		return fmt.Errorf("%s: needed is %s, not a level (%s)", at, row.Needed, strings.Join(ModelAliases, ", "))
	}
	if len(row.StandIn) == 0 {
		return fmt.Errorf("%s: stand-in names no model", at)
	}
	for _, id := range row.StandIn {
		if !IsModelID(id) {
			return fmt.Errorf("%s: stand-in names %s, which is not a model id", at, id)
		}
	}
	if row.Answer != "yes" && row.Answer != "no" {
		return fmt.Errorf("%s: answer is %s: yes or no", at, row.Answer)
	}
	return nil
}

// ParseConsent parses and validates model-consent.md text against the canonical TSV schema.
func ParseConsent(text, path string) ([]ConsentRow, error) {
	rows := make([]ConsentRow, 0)
	if text == "" {
		return rows, nil
	}
	if strings.Contains(text, "\r") {
		return nil, fmt.Errorf("%s: carriage returns are not allowed", path)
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
		var standIn []string
		if c[5] != "" {
			standIn = strings.Split(c[5], ",")
		}
		row := ConsentRow{
			When:    c[0],
			Who:     c[1],
			CLI:     c[2],
			Kind:    c[3],
			Needed:  c[4],
			StandIn: standIn,
			Answer:  c[6],
			Line:    lineNo,
		}
		if err := validateConsentRow(row, at); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// RenderConsent renders rows into canonical model-consent.md TSV text, rejecting invalid fields.
func RenderConsent(rows []ConsentRow) (string, error) {
	var b strings.Builder
	b.WriteString(ConsentTitle)
	b.WriteByte('\n')
	b.WriteString(strings.Join(ConsentHeader, "\t"))
	b.WriteByte('\n')
	for i, row := range rows {
		at := fmt.Sprintf("%s: row %d", ConsentFile, i+1)
		if err := validateConsentRow(row, at); err != nil {
			return "", err
		}
		b.WriteString(row.When)
		b.WriteByte('\t')
		b.WriteString(row.Who)
		b.WriteByte('\t')
		b.WriteString(row.CLI)
		b.WriteByte('\t')
		b.WriteString(row.Kind)
		b.WriteByte('\t')
		b.WriteString(row.Needed)
		b.WriteByte('\t')
		b.WriteString(strings.Join(row.StandIn, ","))
		b.WriteByte('\t')
		b.WriteString(row.Answer)
		b.WriteByte('\n')
	}
	return b.String(), nil
}

// LatestConsent returns the newest ConsentRow matching cliName, kind, and needed, or nil when none matches.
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

func consentRowsEqual(a, b ConsentRow) bool {
	return a.When == b.When &&
		a.Who == b.Who &&
		a.CLI == b.CLI &&
		a.Kind == b.Kind &&
		a.Needed == b.Needed &&
		slices.Equal(a.StandIn, b.StandIn) &&
		a.Answer == b.Answer
}

// ValidateConsentEdit enforces append-only, non-empty, no-CR, and optional CLI-scoped ledger updates.
func ValidateConsentEdit(oldText string, hasOld bool, newText, path, requireCLI string) error {
	if hasOld && strings.Contains(oldText, "\r") {
		return fmt.Errorf("%s: existing content contains carriage returns", path)
	}
	if strings.Contains(newText, "\r") {
		return fmt.Errorf("%s: carriage returns are not allowed", path)
	}
	var oldRows []ConsentRow
	if hasOld {
		parsed, err := ParseConsent(oldText, path)
		if err != nil {
			return fmt.Errorf("existing %w", err)
		}
		oldRows = parsed
	}
	newRows, err := ParseConsent(newText, path)
	if err != nil {
		return err
	}
	if !hasOld && len(newRows) == 0 {
		return fmt.Errorf("%s: initial consent file must record at least one row", path)
	}
	if len(newRows) < len(oldRows) {
		return fmt.Errorf("%s: rows were removed (%d < %d); consent ledger is append-only", path, len(newRows), len(oldRows))
	}
	for i := range oldRows {
		if !consentRowsEqual(oldRows[i], newRows[i]) {
			return fmt.Errorf("%s: row %d was modified; consent ledger is append-only", path, i+1)
		}
	}
	if len(newRows) == len(oldRows) {
		return fmt.Errorf("%s: no new consent rows appended", path)
	}
	if requireCLI != "" {
		for i := len(oldRows); i < len(newRows); i++ {
			if newRows[i].CLI != requireCLI {
				return fmt.Errorf("%s: row %d is for cli %s, expected %s", path, i+1, newRows[i].CLI, requireCLI)
			}
		}
	}
	return nil
}

// AppendSubstitutionGuess appends a deduplicated model-substitution guess for (step, needed, standInAlias, modelID).
func AppendSubstitutionGuess(existing, step, when, activity, needed, standInAlias, modelID string) (text string, id string, added bool, err error) {
	if existing != "" {
		list, perr := ParseGuesses(existing)
		if perr != nil {
			return "", "", false, fmt.Errorf("%s does not parse: %s", GuessesFile, perr.Error())
		}
		wantChose := fmt.Sprintf("substituted %s via %s (%s)", needed, standInAlias, modelID)
		for _, g := range list {
			if g.MovedTo == "" && g.Step == step && g.Chose == wantChose {
				return existing, g.ID, false, nil
			}
		}
	}
	open := fmt.Sprintf("model substitution for %s: %s tier is unavailable, using consented one-step-down stand-in %s (%s)", activity, needed, standInAlias, modelID)
	chose := fmt.Sprintf("substituted %s via %s (%s)", needed, standInAlias, modelID)
	why := fmt.Sprintf("owner consented one-step-down substitute %s for %s in %s", modelID, needed, ConsentFile)
	text, id, err = AppendGuess(existing, step, when, open, chose, why)
	if err != nil {
		return "", "", false, err
	}
	return text, id, true, nil
}

// ValidateRaftGuessesAppend validates that a raft landing only creates or appends Step=="raft" guesses
// to a member issue's guesses.md, preserving every prior guess identically in order.
// Returns "" when valid, or a short reason describing the violation.
func ValidateRaftGuessesAppend(oldText string, hasOld bool, newText string) string {
	if strings.ContainsRune(newText, '\r') {
		return "contains CR line endings"
	}
	newGuesses, err := ParseGuesses(newText)
	if err != nil {
		return fmt.Sprintf("invalid guesses.md: %s", err.Error())
	}
	var oldGuesses []Guess
	if hasOld {
		oldGuesses, err = ParseGuesses(oldText)
		if err != nil {
			return fmt.Sprintf("existing guesses.md is invalid: %s", err.Error())
		}
	}
	if len(newGuesses) <= len(oldGuesses) {
		return "no new raft guesses appended"
	}
	for i := range oldGuesses {
		if newGuesses[i] != oldGuesses[i] {
			return fmt.Sprintf("existing guess %s was modified or removed; guesses.md is append-only in a raft landing", oldGuesses[i].ID)
		}
	}
	for i := len(oldGuesses); i < len(newGuesses); i++ {
		if newGuesses[i].Step != "raft" {
			return fmt.Sprintf("appended guess %s has step %q, expected \"raft\"", newGuesses[i].ID, newGuesses[i].Step)
		}
		if newGuesses[i].MovedTo != "" {
			return fmt.Sprintf("appended guess %s cannot carry a moved marker", newGuesses[i].ID)
		}
	}
	return ""
}
