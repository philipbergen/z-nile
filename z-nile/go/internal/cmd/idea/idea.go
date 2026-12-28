// Package idea is the idea stage (`./zn idea`): it rewrites a ticket's Problem, Solution and Non-goals as checkable
// outcomes, has them challenged in rounds, and writes the review files. idea.go is pure: texts in, the ticket's body and
// the files out; cmd.go starts the models and writes.
package idea

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
)

// Draft is a model's draft: each line of Problem and Solution is one sentence a later claim can check.
type Draft struct {
	Problem, Solution, NonGoals []string
	ProblemLines                []string // optional verbatim lines for ## Problem
}

// Finding is one point a challenger disputes.
type Finding struct{ ID, Text string }

const space = " \t\n\v\f\r"

func trim(s string) string { return strings.Trim(s, space) }

var (
	bulletRe        = regexp.MustCompile(`^[-*][ \t\n\v\f\r]+`)
	fenceRe         = regexp.MustCompile("(?s)```[^\n]*\n(.*?)\n```")
	findingRe       = regexp.MustCompile(`(?s)^(F[0-9]+):[ \t\n\v\f\r]*(.+)$`)
	keyRe           = regexp.MustCompile(`\nidea:[ \t\n\v\f\r]*([A-Za-z0-9-]+)`)
	preservedLineRe = regexp.MustCompile(`^(?:[-*+][ \t]+)?(?:\*\*)?(?:Decided(?:\s+with\s+the\s+user\b|\s*\(|\s*:)|Scope\s+decision\b|(?i:carried[\s-]+from\b)|(?:Reproduction|Root\s+cause)(?:\*\*)?:)`)
)

func walkUnfencedLines(body string, fn func(line string)) {
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			fence = "```"
			continue
		}
		if strings.HasPrefix(trimmed, "~~~") {
			fence = "~~~"
			continue
		}
		fn(line)
	}
}

// PreservedProblemLines extracts unique Decided, Scope decision, and carried-from lines from ## Problem outside fenced code blocks.
func PreservedProblemLines(doc string) []string {
	body, ok := section(led(doc), "Problem")
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	walkUnfencedLines(body, func(line string) {
		raw := trim(line)
		if raw == "" || seen[raw] || !preservedLineRe.MatchString(raw) {
			return
		}
		seen[raw] = true
		out = append(out, raw)
	})
	return out
}

// MissingPreservedLines returns each required line (in order) that does not appear verbatim in problemBody outside fenced code blocks.
func MissingPreservedLines(required []string, problemBody string) []string {
	if len(required) == 0 {
		return nil
	}
	present := map[string]bool{}
	walkUnfencedLines(problemBody, func(line string) {
		if raw := trim(line); raw != "" {
			present[raw] = true
		}
	})
	var missing []string
	for _, want := range required {
		if !present[want] {
			missing = append(missing, want)
		}
	}
	return missing
}

func unbullet(line string) string { return trim(bulletRe.ReplaceAllString(trim(line), "")) }

func isNone(s string) bool { return s == "" || s == "none" || s == "None" }

// sentence is the line as one sentence, or "" when it is not one.
func sentence(line string) string {
	text := unbullet(line)
	if isNone(text) || !strings.ContainsAny(text[len(text)-1:], ".!?") || !strings.Contains(text, " ") {
		return ""
	}
	return text
}

// section is the body under a `## ` heading of a text that starts with a newline.
func section(md, heading string) (string, bool) {
	_, rest, ok := strings.Cut(md, "\n## "+heading+"\n")
	if !ok {
		return "", false
	}
	if at := strings.Index(rest, "\n## "); at >= 0 {
		rest = rest[:at]
	}
	return rest, true
}

func led(text string) string {
	if strings.HasPrefix(text, "\n") {
		return text
	}
	return "\n" + text
}

func bullets(md, heading string) (items []string, bad string) {
	body, _ := section(md, heading)
	for _, line := range strings.Split(body, "\n") {
		if raw := trim(line); isNone(raw) {
			continue
		} else if s := sentence(raw); s != "" {
			items = append(items, s)
		} else if bad == "" {
			bad = raw
		}
	}
	return items, bad
}

// ParseDraft reads a model's draft, or says why it is not one.
func ParseDraft(text string) (*Draft, string) {
	return ParseDraftPreserving(text, nil)
}

// ParseDraftPreserving reads a model's draft while accepting verbatim preserved lines in ## Problem and rejecting any draft that drops one.
func ParseDraftPreserving(text string, preserved []string) (*Draft, string) {
	body := text
	if fenced := fenceRe.FindStringSubmatch(text); fenced != nil {
		body = fenced[1]
	}
	body = led(body)
	required := map[string]bool{}
	for _, line := range preserved {
		required[line] = true
	}
	problemBody, _ := section(body, "Problem")
	var problem, problemLines []string
	var badP string
	walkUnfencedLines(problemBody, func(line string) {
		raw := trim(line)
		if isNone(raw) {
			return
		}
		if required[raw] {
			problemLines = append(problemLines, raw)
			return
		}
		if s := sentence(raw); s != "" {
			problem = append(problem, s)
			problemLines = append(problemLines, "- "+s)
		} else if badP == "" {
			badP = raw
		}
	})
	solution, badS := bullets(body, "Solution")
	nonGoals, badN := bullets(body, "Non-goals")
	if len(problem) == 0 {
		return nil, "the draft has no checkable ## Problem sentence"
	}
	if len(solution) == 0 {
		return nil, "the draft has no checkable ## Solution sentence"
	}
	for _, bad := range []string{badP, badS, badN} {
		if bad != "" {
			return nil, "a line is not one checkable sentence: " + bad
		}
	}
	if missing := MissingPreservedLines(preserved, problemBody); len(missing) > 0 {
		return nil, "the draft's ## Problem dropped preserved line(s): " + strings.Join(missing, " | ")
	}
	return &Draft{Problem: problem, Solution: solution, NonGoals: nonGoals, ProblemLines: problemLines}, ""
}

// ParseReview reads a challenge: its findings and its verdict, "" when the verdict is neither approve nor revise or a
// finding has no id.
func ParseReview(text string) ([]Finding, string) {
	body := led(text)
	var found []Finding
	raw, _ := section(body, "Findings")
	for _, line := range strings.Split(raw, "\n") {
		item := unbullet(line)
		if isNone(item) {
			continue
		}
		m := findingRe.FindStringSubmatch(item)
		if m == nil || trim(m[2]) == "" {
			return nil, ""
		}
		found = append(found, Finding{ID: m[1], Text: trim(m[2])})
	}
	raw, _ = section(body, "Verdict")
	first, _, _ := strings.Cut(strings.TrimLeft(raw, "\n"), "\n")
	verdict := strings.ToLower(trim(first))
	if !query.VerdictApproves(verdict) && verdict != "revise" {
		verdict = ""
	}
	return found, verdict
}

// ParseAnswers reads the words after each finding's id: `revised`, or `disputed: ...`.
func ParseAnswers(text string) map[string]string {
	out := map[string]string{}
	raw, _ := section(led(text), "Answers")
	for _, line := range strings.Split(raw, "\n") {
		if m := findingRe.FindStringSubmatch(unbullet(line)); m != nil && trim(m[2]) != "" {
			out[m[1]] = trim(m[2])
		}
	}
	return out
}

// OpenLines are the findings still open: one answered `revised` is closed, one disputed or not answered is not. label is
// the review file's stem, because finding ids restart at F1 in every round.
func OpenLines(findings []Finding, answers map[string]string, label string) []string {
	var lines []string
	for _, f := range findings {
		name := f.ID
		if label != "" {
			name = label + " " + f.ID
		}
		answer, answered := answers[f.ID]
		if !answered {
			lines = append(lines, fmt.Sprintf("- %s: %s", name, f.Text))
		} else if answer != "revised" {
			lines = append(lines, fmt.Sprintf("- %s: %s Answer: %s", name, f.Text, answer))
		}
	}
	return lines
}

func bulletLines(items []string) string {
	if len(items) == 0 {
		return "none\n"
	}
	return "- " + strings.Join(items, "\n- ") + "\n"
}

func replaceSection(md, heading, body string) string {
	needle := "## " + heading + "\n"
	at := strings.Index(md, needle)
	if at < 0 {
		if !strings.HasSuffix(md, "\n") {
			md += "\n"
		}
		return md + "\n" + needle + body
	}
	at += len(needle)
	rest := ""
	if next := strings.Index(md[at:], "\n## "); next >= 0 {
		rest = md[at+next:]
	}
	return md[:at] + body + rest
}

// Apply puts the draft and the findings still open into the ticket.
func Apply(doc string, draft Draft, openLines []string) string {
	open := "none\n"
	if len(openLines) > 0 {
		open = strings.Join(openLines, "\n") + "\n"
	}
	problemSection := bulletLines(draft.Problem)
	if len(draft.ProblemLines) > 0 {
		problemSection = strings.Join(draft.ProblemLines, "\n") + "\n"
	}
	doc = replaceSection(doc, "Problem", problemSection)
	doc = replaceSection(doc, "Solution", bulletLines(draft.Solution))
	doc = replaceSection(doc, "Non-goals", bulletLines(draft.NonGoals))
	return replaceSection(doc, "Open to the human", open)
}

// ReviewText is a round's idea-review file.
func ReviewText(findings []Finding, verdict string, round int) string {
	return ReviewTextWithBasis(findings, verdict, round, "")
}

// ReviewTextWithBasis renders a round's idea-review file, inserting a Basis: header line when basis is non-empty.
func ReviewTextWithBasis(findings []Finding, verdict string, round int, basis string) string {
	lines := []string{fmt.Sprintf("# Idea review %03d", round)}
	if basis != "" {
		lines = append(lines, "Basis: "+basis)
	}
	lines = append(lines, "", "## Findings", "")
	if len(findings) == 0 {
		lines = append(lines, "none")
	}
	for _, f := range findings {
		lines = append(lines, fmt.Sprintf("- %s: %s", f.ID, f.Text))
	}
	return strings.Join(append(lines, "", "## Verdict", "", verdict, ""), "\n")
}

// RefuteText is a round's idea-refute file: the author's answer to each finding it answered.
func RefuteText(findings []Finding, answers map[string]string, round int) string {
	lines := []string{fmt.Sprintf("# Idea refute %03d", round), ""}
	for _, f := range findings {
		if answer, ok := answers[f.ID]; ok {
			lines = append(lines, fmt.Sprintf("- %s: %s", f.ID, answer))
		}
	}
	return strings.Join(append(lines, ""), "\n")
}

// AuthorPrompt asks the author for the first draft.
func AuthorPrompt(rough string) string {
	return `Write the idea as checkable outcomes. Each bullet is one sentence a test or a reader could later find true or false. No design, no file names, no tasks.
Reply in exactly this shape:

## Problem
- <what is wrong or missing, as one sentence.>

## Solution
- <the smallest change that would make that sentence false, as one sentence.>

## Non-goals
- <what this idea will not do, as one sentence.>

Rough idea:
` + rough
}

func preservedPromptSuffix(preserved []string) string {
	if len(preserved) == 0 {
		return ""
	}
	return "\n\nKeep every line below word for word inside ## Problem, on its own line (do not reword, drop, add/remove bullet markers, or move them to ## Solution or ## Non-goals):\n" + strings.Join(preserved, "\n")
}

func defectPromptSuffix(isDefect bool) string {
	if !isDefect {
		return ""
	}
	return "\n\nBecause this is a defect, include both lines inside ## Problem:\n- **Reproduction**: `<failing test path or command>` showing the defect fails today.\n- **Root cause**: <at least two words stating the root cause, naming the introducing change when known or why it cannot be named>."
}

// AuthorPromptWithPreserved asks the author for the first draft while keeping required ## Problem lines verbatim.
func AuthorPromptWithPreserved(rough string, preserved []string) string {
	return AuthorPrompt(rough) + preservedPromptSuffix(preserved)
}

// AuthorPromptFor asks the author for the first draft with preserved lines and defect guidance when isDefect is true.
func AuthorPromptFor(rough string, preserved []string, isDefect bool) string {
	return AuthorPromptWithPreserved(rough, preserved) + defectPromptSuffix(isDefect)
}

// AnswerPromptWithPreserved asks the author to revise the idea and answer each finding while keeping required ## Problem lines verbatim.
func AnswerPromptWithPreserved(rough string, findings []Finding, preserved []string) string {
	return AnswerPrompt(rough, findings) + preservedPromptSuffix(preserved)
}

// AnswerPromptFor asks the author to revise the idea and answer each finding with preserved lines and defect guidance when isDefect is true.
func AnswerPromptFor(rough string, findings []Finding, preserved []string, isDefect bool) string {
	return AnswerPromptWithPreserved(rough, findings, preserved) + defectPromptSuffix(isDefect)
}

// AnswerPrompt asks the author to revise the idea and answer each finding.
func AnswerPrompt(rough string, findings []Finding) string {
	list := ""
	for _, f := range findings {
		list += fmt.Sprintf("- %s: %s\n", f.ID, f.Text)
	}
	return `Revise the idea and answer each finding by id. Reply in exactly this shape:

## Problem
- <one checkable sentence.>

## Solution
- <one checkable sentence.>

## Non-goals
- <one checkable sentence.>

## Answers
- F1: revised
- F2: disputed: <why the finding is wrong, one sentence.>

A line "revised" means the outcomes now meet that finding. A line "disputed:" means they do not. A finding with no line stays open for the human.

Findings:
` + list + "\nRough idea:\n" + rough
}

// ChallengePrompt asks a challenger for one review of the idea.
func ChallengePrompt(doc string) string {
	return ChallengePromptFor(doc, "")
}

// ChallengePromptFor asks a challenger for one review of the idea, adding the z-nile first-incident rule when applicable.
func ChallengePromptFor(doc, project string) string {
	extra := ""
	if project == "z-nile" && FrontKey(doc) != "finding" {
		extra = "\nFor z-nile issues not created from a finding: if ## Problem neither quotes a user ask nor cites two incidents, raise a finding saying not a ticket: a first incident is a lesson (zz-rules, Findings).\n"
	}
	return `Challenge this idea once. Is each Problem and Solution sentence something a reader could find true or false? Is the solution the smallest that solves the problem? Are non-goals real fences? Should the issue's approval: mode be escalated (never downgraded)?` + extra + ` Reply in exactly this shape:

## Findings
- F1: <one disputed point, or the single word none>

## Verdict
approve

Use verdict approve when nothing is disputed. Use revise when a finding remains. Do not rewrite the idea.

` + doc
}

// DesignRefusal says why the ticket may not be designed yet, or "". review is its idea-review-001.md, "" when it has none.
func DesignRefusal(doc, review, id string) string {
	return stateutil.IdeaDesignRefusal(doc, review, review != "", id)
}

// FrontKey is the ticket's `idea:` key, or "".
func FrontKey(doc string) string {
	if m := keyRe.FindStringSubmatch(doc); m != nil {
		return m[1]
	}
	return ""
}

// Prose is the model's words out of a CLI's stream: plain lines, a claude result, assistant text blocks and an agy
// response. Usage lines stay out.
func Prose(stdout string) string {
	var parts []string
	keep := func(v any) {
		if text, ok := v.(string); ok && trim(text) != "" {
			parts = append(parts, text)
		}
	}
	for _, line := range strings.Split(stdout, "\n") {
		if !strings.HasPrefix(line, "{") {
			keep(line)
			continue
		}
		var j map[string]any
		if json.Unmarshal([]byte(line), &j) != nil {
			continue
		}
		message, isMessage := j["message"].(map[string]any)
		result, isString := j["result"].(string)
		switch {
		case j["type"] == "result" && isString && j["is_error"] != true:
			keep(result)
		case j["type"] == "assistant" && isMessage:
			keep(message["content"])
			blocks, _ := message["content"].([]any)
			for _, raw := range blocks {
				if block, _ := raw.(map[string]any); block["type"] == "text" {
					keep(block["text"])
				}
			}
		case j["event"] == "result":
			if r, _ := j["result"].(map[string]any); r["status"] == "SUCCESS" {
				keep(r["response"])
			}
		}
	}
	return strings.Join(parts, "\n")
}
