// Package completion holds the pure rules for stacked raft layer completion, review stamping, landing scopes, and PR bodies.
package completion

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"znile/internal/trackerfmt"
)

// LayerInput holds the pure inputs for checking whether one raft layer is complete.
type LayerInput struct {
	Risk       string                  // "easy", "normal", "" (treated as normal), or "risky"
	FinishSHA  string                  // the layer's finish commit SHA
	PatchID    string                  // git patch-id --stable of FinishSHA
	Review     string                  // newest review-NNN.md text ("" when absent)
	Refute     string                  // matching refute-NNN.md text ("" when absent)
	Doc        string                  // the issue document text (reads ## Open to the human)
	ReviewName string                  // e.g. "review-001.md"
	RefuteName string                  // e.g. "refute-001.md"
	TargetID   string                  // reviewed layer issue ID for high-added validation
	IsBacklog  func(string) bool       // lookup for deferred backlog issue IDs
	Checks     trackerfmt.AnswerChecks // full review answer checks (dropped/added/deferred)
}

// StackRow describes one layer row for PR body rendering.
type StackRow struct {
	Position int
	Issue    string
	Branch   string
	PR       string
	State    string // "landed", "complete", "finished", "claimed", "missing"
}

// PRBodyInput holds the inputs for rendering a layer PR body.
type PRBodyInput struct {
	RaftID string
	Title  string
	Theme  string
	Order  string
	Rows   []StackRow
	Here   int // 1-based position of this PR's layer
}

const stampWindowLines = 12

var (
	commitStampRe = regexp.MustCompile(`^Commit:[ \t]*(\S+)[ \t]*$`)
	patchStampRe  = regexp.MustCompile(`^Patch:[ \t]*(\S+)[ \t]*$`)
	inputsLineRe  = regexp.MustCompile(`^Inputs:[ \t]*(.*)$`)
	hexWordRe     = regexp.MustCompile(`\b[0-9a-fA-F]{7,}\b`)
)

// RequiresReview reports whether risk requires a per-layer code review (true only for "risky").
func RequiresReview(risk string) bool {
	return risk == "risky"
}

// Layer returns "" when the layer is complete, or a named refusal string (fail closed).
func Layer(in LayerInput) string {
	if !RequiresReview(in.Risk) {
		return ""
	}
	revName := in.ReviewName
	if revName == "" {
		revName = "review-NNN.md"
	}
	refName := in.RefuteName
	if refName == "" {
		refName = "refute-NNN.md"
	}
	if strings.TrimSpace(in.Review) == "" {
		return fmt.Sprintf("no %s in the issue folder (run the per-layer code review)", revName)
	}
	verdict := trackerfmt.VerdictOf(in.Review)
	if verdict == "" {
		return fmt.Sprintf("%s has no Verdict: line", revName)
	}
	findings := trackerfmt.ParseFindings(in.Review)
	judgedFails := trackerfmt.ParseJudgedFails(in.Review)
	if !(trackerfmt.VerdictPasses(verdict) && len(findings) == 0 && len(judgedFails) == 0) {
		if problem := trackerfmt.Unanswered(trackerfmt.JudgedReview{
			Review:     in.Review,
			Refute:     in.Refute,
			Doc:        in.Doc,
			ReviewName: revName,
			RefuteName: refName,
			TargetID:   in.TargetID,
			IsBacklog:  in.IsBacklog,
			Checks:     in.Checks,
		}); problem != "" {
			return problem
		}
	}
	if !Current(in.Review, in.Refute, in.FinishSHA, in.PatchID) {
		if !HasStamp(in.Review) {
			return fmt.Sprintf("%s has no Commit:/Patch: stamp (fails closed)", revName)
		}
		short := in.FinishSHA
		if len(short) > 12 {
			short = short[:12]
		}
		return fmt.Sprintf("%s is not current for finish commit %s", revName, short)
	}
	return ""
}

// StampsOf returns the Commit: and Patch: values from the first 12 lines of text.
func StampsOf(text string) (commitSHA, patchID string) {
	lines := strings.Split(text, "\n")
	if len(lines) > stampWindowLines {
		lines = lines[:stampWindowLines]
	}
	for _, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if commitSHA == "" {
			if m := commitStampRe.FindStringSubmatch(line); m != nil {
				commitSHA = m[1]
			}
		}
		if patchID == "" {
			if m := patchStampRe.FindStringSubmatch(line); m != nil {
				patchID = m[1]
			}
		}
	}
	return commitSHA, patchID
}

// HasStamp reports whether text carries a Commit: or Patch: line in its first 12 lines.
func HasStamp(text string) bool {
	c, p := StampsOf(text)
	return c != "" || p != ""
}

// Stamp prepends "Commit: <sha>\nPatch: <patch>\n" when text carries no stamp yet.
func Stamp(text, sha, patch string) string {
	if HasStamp(text) {
		return text
	}
	return fmt.Sprintf("Commit: %s\nPatch: %s\n%s", sha, patch, text)
}

// Current reports whether review (or a refute carrying at least one fixed answer) is current for finishSHA/patchID.
func Current(review, refute, finishSHA, patchID string) bool {
	rCommit, rPatch := StampsOf(review)
	if rCommit == "" && rPatch == "" {
		return false
	}
	if (rCommit != "" && finishSHA != "" && rCommit == finishSHA) ||
		(rPatch != "" && patchID != "" && rPatch == patchID) {
		return true
	}
	findings := trackerfmt.ParseFindings(review)
	if len(findings) == 0 || refute == "" {
		return false
	}
	anyFixed := false
	for _, f := range findings {
		if trackerfmt.AnswerKind(refute, f.ID) == "fixed" {
			anyFixed = true
			break
		}
	}
	if !anyFixed {
		return false
	}
	refCommit, refPatch := StampsOf(refute)
	return (refCommit != "" && finishSHA != "" && refCommit == finishSHA) ||
		(refPatch != "" && patchID != "" && refPatch == patchID)
}

// ReviewedShas extracts every hex word of 7+ digits from Inputs: lines in text.
func ReviewedShas(text string) []string {
	out := make([]string, 0)
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if m := inputsLineRe.FindStringSubmatch(line); m != nil {
			out = append(out, hexWordRe.FindAllString(m[1], -1)...)
		}
	}
	return out
}

// BindMembers returns the contiguous unlanded slice up to through (or all unlanded members when through == "").
func BindMembers(ordered []string, landed map[string]bool, through string) ([]string, error) {
	firstUnlanded := -1
	for i, id := range ordered {
		if !landed[id] {
			firstUnlanded = i
			break
		}
	}
	if through == "" {
		if firstUnlanded < 0 {
			return nil, errors.New("all layers are already landed")
		}
		out := make([]string, 0, len(ordered)-firstUnlanded)
		for i := firstUnlanded; i < len(ordered); i++ {
			if landed[ordered[i]] {
				return nil, fmt.Errorf("%s is already landed inside the unlanded range", ordered[i])
			}
			out = append(out, ordered[i])
		}
		return out, nil
	}
	targetIdx := -1
	for i, id := range ordered {
		if id == through {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return nil, fmt.Errorf("%s is not a member of the raft", through)
	}
	if landed[through] {
		return nil, fmt.Errorf("%s is already landed", through)
	}
	if firstUnlanded < 0 || targetIdx < firstUnlanded {
		return nil, fmt.Errorf("%s is already landed", through)
	}
	out := make([]string, 0, targetIdx-firstUnlanded+1)
	for i := firstUnlanded; i <= targetIdx; i++ {
		if landed[ordered[i]] {
			return nil, fmt.Errorf("%s is already landed between the start of this landing and %s", ordered[i], through)
		}
		out = append(out, ordered[i])
	}
	return out, nil
}

// NextRound returns one more than the highest round number across onMain and local.
func NextRound(onMain, local []int) int {
	best := 0
	for _, n := range onMain {
		if n > best {
			best = n
		}
	}
	for _, n := range local {
		if n > best {
			best = n
		}
	}
	return best + 1
}

// FirstParagraph returns the first non-empty paragraph of a markdown section.
func FirstParagraph(text string) string {
	lines := strings.Split(text, "\n")
	parts := make([]string, 0)
	inComment := false
	for _, raw := range lines {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if inComment {
			if end := strings.Index(line, "-->"); end >= 0 {
				line = strings.TrimSpace(line[end+3:])
				inComment = false
			} else {
				continue
			}
		}
		for strings.HasPrefix(line, "<!--") {
			if end := strings.Index(line, "-->"); end >= 0 {
				line = strings.TrimSpace(line[end+3:])
			} else {
				inComment = true
				line = ""
				break
			}
		}
		if line == "" {
			if len(parts) > 0 {
				break
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			if len(parts) > 0 {
				break
			}
			continue
		}
		parts = append(parts, line)
	}
	return strings.Join(parts, " ")
}

// PRBody renders the stack summary markdown for one layer pull request.
func PRBody(in PRBodyInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Raft **%s**: %s\n", in.RaftID, in.Title)
	if theme := strings.TrimSpace(in.Theme); theme != "" {
		fmt.Fprintf(&b, "\n## Theme\n\n%s\n", theme)
	}
	if order := strings.TrimSpace(in.Order); order != "" {
		fmt.Fprintf(&b, "\n## Order & dependencies\n\n%s\n", order)
	}
	b.WriteString("\n## Stack\n\n")
	b.WriteString("| # | Issue | Branch | PR | State |\n")
	b.WriteString("|---|---|---|---|---|\n")
	for _, row := range in.Rows {
		pr := row.PR
		if pr == "" {
			pr = "-"
		}
		marker := ""
		if row.Position == in.Here {
			marker = " (this PR)"
		}
		fmt.Fprintf(&b, "| %d | %s | `%s` | %s | %s%s |\n", row.Position, row.Issue, row.Branch, pr, row.State, marker)
	}
	b.WriteString("\nDraft until all code is written, every check.sh passes, and the required reviews are resolved.\n")
	return b.String()
}
