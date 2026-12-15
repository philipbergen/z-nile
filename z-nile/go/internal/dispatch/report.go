package dispatch

import (
	"fmt"
	"strings"
)

// trailLines is how much of a step's stream a report shows.
const trailLines = 8

// ModelSpec is the one model a step runs on.
type ModelSpec struct {
	CLI        string
	Runtime    string
	Model      string
	Effort     string
	MaxTokens  int
	MaxCalls   int // 0 for none
	MaxMinutes int // 0 for none
}

// rowState is where an item must stand on origin/main for a row of phase to be written.
func rowState(phase string) string {
	if phase == "deliver" {
		return "done"
	}
	return "backlog"
}

// memberless says whether a row is a raft's that names no members: a raft's row is shared among them, so it can never be written.
func memberless(id string, hasMembers bool) bool { return strings.HasPrefix(id, "R") && !hasMembers }

// RowWritable says whether a pending spend row can be written now. state is where its item stands on origin/main, "" when main does not
// list it.
func RowWritable(id, phase, state string, hasMembers bool) bool {
	return state != "" && !memberless(id, hasMembers) && state == rowState(phase)
}

// PendingFate tells a person when a pending row is written, or that it never is and why.
func PendingFate(id, phase, state string, hasMembers bool) string {
	switch {
	case RowWritable(id, phase, state, hasMembers):
		return "written by the next run of " + id
	case memberless(id, hasMembers):
		return fmt.Sprintf("never written: %s's row was recorded before d0415 and names no members (or its document was not in the step's worktree)", id)
	case state == "":
		return "never written while origin/main does not list " + id
	case phase == "deliver":
		return fmt.Sprintf("written once %s is done on origin/main: a deliver row waits for done", id)
	}
	return fmt.Sprintf("never written: %s is %s on origin/main, and a %s row waits for %s", id, state, phase, rowState(phase))
}

// ModelID is a spec's one spelling of its model: the effort is part of it.
func ModelID(spec ModelSpec) string {
	if spec.Effort == "" {
		return spec.Model
	}
	return spec.Model + "-" + spec.Effort
}

// Describe returns the line --dry-run prints for a model step, or the refusal when spec is nil.
func Describe(spec *ModelSpec, refusal string) []string {
	if spec == nil {
		if refusal == "" {
			refusal = "no model"
		}
		return []string{"refused: " + refusal}
	}
	line := fmt.Sprintf("cli=%s runtime=%s model=%s max_tokens=%d", spec.CLI, spec.Runtime, ModelID(*spec), spec.MaxTokens)
	if spec.MaxCalls > 0 {
		line += fmt.Sprintf(" max_calls=%d", spec.MaxCalls)
	}
	if spec.MaxMinutes > 0 {
		line += fmt.Sprintf(" max_minutes=%d", spec.MaxMinutes)
	}
	return []string{line}
}

// TrailReport returns the last lines of a step's stream and its token count. running is the step's own word.
func TrailReport(text string, tokens int, running bool) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			lines = append(lines, "  "+line)
		}
	}
	out := []string{"trail: none"}
	if len(lines) > 0 {
		last := lines[max(0, len(lines)-trailLines):]
		out = append([]string{fmt.Sprintf("trail: %d lines, last %d", len(lines), len(last))}, last...)
	}
	count := fmt.Sprintf("tokens: %d", tokens)
	if running {
		count += " running"
	}
	return append(out, count)
}
