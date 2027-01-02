// Package escalation implements the pure parser, validator, stamper, resolution appender,
// and lifecycle planner for escalation.md notes (c0250). Zero I/O, zero git.
package escalation

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"znile/internal/handoff"
)

// FileName is the escalation note filename inside an item's folder.
const FileName = "escalation.md"

// Superseded is the placeholder answer recorded when a waiting questions.md is superseded by a block.
const Superseded = "(no reply: the item was blocked, and its resolution answers in the next message)"

// Reasons is the closed list of allowed block reasons, in canonical order.
var Reasons = []string{
	"review-exhausted",
	"design-gap",
	"needs-decision",
	"red-gate",
	"quota",
	"tripwire",
}

// Decisions is the closed list of allowed resolve decisions, in canonical order.
var Decisions = []string{
	"amend-design",
	"approve",
	"split",
	"retry",
	"abort",
}

// Stages is the closed list of allowed question stages on escalation.md (c0321).
var Stages = []string{
	"design",
	"implementation",
	"verification",
	"merge",
}

// Avoidables is the closed list of allowed avoidable verdicts on design escalations (c0321).
var Avoidables = []string{
	"avoidable",
	"not-avoidable",
}

// Option is one decision option listed under ## Options.
type Option struct {
	Decision    string
	Text        string
	Recommended bool
}

// Header holds the stamped metadata lines at the top of an escalation note.
type Header struct {
	Item            string
	Reason          string
	From            string
	Layer           string
	Stage           string
	Avoidable       string
	AvoidableReason string
	CheckCost       bool
	CheckCostSet    bool
	Actor           string
	Session         string
	Open            []string
	When            string
}

// Resolution holds the parsed ## Resolution section appended by zn resolve.
type Resolution struct {
	Decision string
	Answer   string
	By       string
	Said     string
	Ruled    map[string]string
	When     string
}

// Note is a parsed escalation.md document.
type Note struct {
	Header          Header
	Stage           string
	Avoidable       string
	AvoidableReason string
	CheckCost       bool
	CheckCostSet    bool
	Question        string
	Tried           string
	Findings        string
	Options         []Option
	Resume          []string
	Resolution      *Resolution
	Raw             string
}

// Plan describes the lifecycle transition and document edits for a resolve decision.
type Plan struct {
	Status         string
	SetDesignDraft bool
	Unfold         bool
	WriteDecided   bool
	WriteScope     bool
	Regroup        bool
	Refuse         string
}

var (
	archiveRe     = regexp.MustCompile(`^escalation-(\d{3})\.md$`)
	optionLineRe  = regexp.MustCompile(`^-\s+([a-z-]+):\s*(.+)$`)
	ruledLineRe   = regexp.MustCompile(`^Ruled\s+([^:]+):\s*(.+)$`)
	openBulletRe  = regexp.MustCompile(`^-\s+(?:([A-Za-z0-9._-]+)\s+)?((?:F|JC)\d+):`)
	headerKeyList = map[string]bool{
		"Item":             true,
		"Reason":           true,
		"From":             true,
		"Layer":            true,
		"Stage":            true,
		"Avoidable":        true,
		"Avoidable reason": true,
		"Check cost":       true,
		"Actor":            true,
		"Session":          true,
		"Open":             true,
		"When":             true,
	}
	knownSections = map[string]bool{
		"Question":               true,
		"What was tried":         true,
		"Open findings or error": true,
		"Options":                true,
		"Resume":                 true,
		"Resolution":             true,
		"Decided and why":        true,
		"Done and left":          true,
		"Key files":              true,
		"Tried and failed":       true,
	}
)

// IsReason reports whether s is in the closed Reasons list.
func IsReason(s string) bool {
	return slices.Contains(Reasons, s)
}

// IsDecision reports whether s is in the closed Decisions list.
func IsDecision(s string) bool {
	return slices.Contains(Decisions, s)
}

// IsStage reports whether s is in the closed Stages list.
func IsStage(s string) bool {
	return slices.Contains(Stages, s)
}

// IsAvoidable reports whether s is in the closed Avoidables list.
func IsAvoidable(s string) bool {
	return slices.Contains(Avoidables, s)
}

// IsNoteFile reports whether name is escalation.md or escalation-NNN.md (NNN >= 1).
func IsNoteFile(name string) bool {
	if name == FileName {
		return true
	}
	m := archiveRe.FindStringSubmatch(name)
	if m == nil {
		return false
	}
	n, err := strconv.Atoi(m[1])
	return err == nil && n >= 1
}

// IsQuestionEscape reports whether note counts as a question escape under c0316/c0321.
func IsQuestionEscape(note Note) bool {
	checkCost := note.CheckCost || note.Header.CheckCost
	if checkCost {
		return true
	}
	stage := note.Stage
	if stage == "" {
		stage = note.Header.Stage
	}
	avoidable := note.Avoidable
	if avoidable == "" {
		avoidable = note.Header.Avoidable
	}
	switch stage {
	case "implementation", "verification", "merge":
		return true
	case "design":
		return avoidable == "avoidable"
	default:
		return false
	}
}

// QuestionNumber returns the stable 1-based question escape number for name among names, or 0 if invalid.
func QuestionNumber(name string, names []string) int {
	if !IsNoteFile(name) {
		return 0
	}
	if m := archiveRe.FindStringSubmatch(name); m != nil {
		n, err := strconv.Atoi(m[1])
		if err == nil && n >= 1 {
			return n
		}
		return 0
	}
	maxN := 0
	for _, other := range names {
		if m := archiveRe.FindStringSubmatch(other); m != nil {
			if v, err := strconv.Atoi(m[1]); err == nil && v > maxN {
				maxN = v
			}
		}
	}
	return maxN + 1
}

func validateStageFields(stage, avoidable, reason string) error {
	if !IsStage(stage) {
		return fmt.Errorf("escalation note requires Stage: (%s), got %q", strings.Join(Stages, ", "), stage)
	}
	if stage == "design" {
		if !IsAvoidable(avoidable) {
			return fmt.Errorf("design escalation note requires Avoidable: (%s), got %q", strings.Join(Avoidables, ", "), avoidable)
		}
		if strings.TrimSpace(reason) == "" {
			return errors.New("design escalation note requires non-empty Avoidable reason:")
		}
		return nil
	}
	if strings.TrimSpace(avoidable) != "" || strings.TrimSpace(reason) != "" {
		return fmt.Errorf("non-design stage %q must not set Avoidable or Avoidable reason", stage)
	}
	return nil
}

// RenderHandoff renders f0627's four handoff parts at the given Markdown heading level.
func RenderHandoff(level int, parts [4]string) string {
	return handoff.Render(level, parts)
}

// Parse parses an escalation.md text into a Note, refusing carriage returns, duplicate or unknown
// header keys, duplicate sections, and malformed options or resolution lines.
func Parse(text string) (Note, error) {
	if strings.Contains(text, "\r") {
		return Note{}, errors.New("escalation note must not contain carriage returns")
	}
	note := Note{Raw: text}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")

	seenHeader := make(map[string]bool)
	seenSection := make(map[string]bool)
	var curSection string
	var secLines []string
	inHeader := true
	fenced := false

	flushSection := func() error {
		if curSection == "" {
			return nil
		}
		body := strings.TrimSpace(strings.Join(secLines, "\n"))
		switch curSection {
		case "Question":
			note.Question = body
		case "What was tried":
			note.Tried = body
		case "Open findings or error":
			note.Findings = body
		case "Options":
			opts, err := parseOptions(secLines)
			if err != nil {
				return err
			}
			note.Options = opts
		case "Resume":
			for _, l := range secLines {
				if t := strings.TrimSpace(l); t != "" {
					note.Resume = append(note.Resume, t)
				}
			}
		case "Resolution":
			res, err := parseResolution(secLines)
			if err != nil {
				return err
			}
			note.Resolution = res
		}
		secLines = nil
		return nil
	}

	for i, line := range lines {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(line, "## ") {
			if err := flushSection(); err != nil {
				return Note{}, err
			}
			inHeader = false
			sec := strings.TrimSpace(strings.TrimPrefix(line, "## "))
			if !knownSections[sec] {
				return Note{}, fmt.Errorf("line %d: unknown section %q", i+1, sec)
			}
			if seenSection[sec] {
				return Note{}, fmt.Errorf("line %d: duplicate section %q", i+1, sec)
			}
			seenSection[sec] = true
			curSection = sec
			continue
		}
		if inHeader {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			if strings.HasPrefix(trimmed, "# Escalation:") {
				continue
			}
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				return Note{}, fmt.Errorf("line %d: malformed header line %q", i+1, line)
			}
			key := strings.TrimSpace(k)
			if !headerKeyList[key] {
				return Note{}, fmt.Errorf("line %d: unknown header key %q", i+1, key)
			}
			if seenHeader[key] {
				return Note{}, fmt.Errorf("line %d: duplicate header key %q", i+1, key)
			}
			seenHeader[key] = true
			val := strings.TrimSpace(v)
			switch key {
			case "Item":
				note.Header.Item = val
			case "Reason":
				note.Header.Reason = val
			case "From":
				note.Header.From = val
			case "Layer":
				note.Header.Layer = val
			case "Stage":
				if !IsStage(val) {
					return Note{}, fmt.Errorf("line %d: invalid Stage %q (allowed: %s)", i+1, val, strings.Join(Stages, ", "))
				}
				note.Header.Stage = val
				note.Stage = val
			case "Avoidable":
				if !IsAvoidable(val) {
					return Note{}, fmt.Errorf("line %d: invalid Avoidable %q (allowed: %s)", i+1, val, strings.Join(Avoidables, ", "))
				}
				note.Header.Avoidable = val
				note.Avoidable = val
			case "Avoidable reason":
				note.Header.AvoidableReason = val
				note.AvoidableReason = val
			case "Check cost":
				switch val {
				case "yes":
					note.Header.CheckCost = true
					note.Header.CheckCostSet = true
					note.CheckCost = true
					note.CheckCostSet = true
				case "no":
					note.Header.CheckCost = false
					note.Header.CheckCostSet = true
					note.CheckCost = false
					note.CheckCostSet = true
				default:
					return Note{}, fmt.Errorf("line %d: invalid Check cost %q (allowed: yes, no)", i+1, val)
				}
			case "Actor":
				note.Header.Actor = val
			case "Session":
				note.Header.Session = val
			case "Open":
				if val != "" {
					for _, part := range strings.Split(val, ",") {
						if p := strings.TrimSpace(part); p != "" {
							note.Header.Open = append(note.Header.Open, p)
						}
					}
				}
			case "When":
				note.Header.When = val
			}
			continue
		}
		secLines = append(secLines, line)
	}
	if err := flushSection(); err != nil {
		return Note{}, err
	}
	return note, nil
}

func parseOptions(lines []string) ([]Option, error) {
	var opts []Option
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		m := optionLineRe.FindStringSubmatch(trimmed)
		if m == nil {
			return nil, fmt.Errorf("malformed option line %q (expected '- <decision>: <text>')", trimmed)
		}
		dec := strings.TrimSpace(m[1])
		txt := strings.TrimSpace(m[2])
		rec := false
		if strings.HasSuffix(txt, "(recommended)") {
			rec = true
			txt = strings.TrimSpace(strings.TrimSuffix(txt, "(recommended)"))
		}
		opts = append(opts, Option{Decision: dec, Text: txt, Recommended: rec})
	}
	return opts, nil
}

func parseResolution(lines []string) (*Resolution, error) {
	res := &Resolution{Ruled: make(map[string]string)}
	seen := make(map[string]bool)
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if m := ruledLineRe.FindStringSubmatch(trimmed); m != nil {
			id := strings.TrimSpace(m[1])
			val := unquoteOrRaw(strings.TrimSpace(m[2]))
			if _, dup := res.Ruled[id]; dup {
				return nil, fmt.Errorf("duplicate Ruled entry for %s", id)
			}
			res.Ruled[id] = val
			continue
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok {
			return nil, fmt.Errorf("malformed resolution line %q", trimmed)
		}
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if seen[key] {
			return nil, fmt.Errorf("duplicate resolution key %q", key)
		}
		seen[key] = true
		switch key {
		case "Decision":
			res.Decision = val
		case "Answer":
			res.Answer = unquoteOrRaw(val)
		case "By":
			res.By = val
		case "Said":
			res.Said = unquoteOrRaw(val)
		case "When":
			res.When = val
		default:
			return nil, fmt.Errorf("unknown resolution key %q", key)
		}
	}
	if !IsDecision(res.Decision) {
		return nil, fmt.Errorf("invalid resolution decision %q", res.Decision)
	}
	if res.By == "" {
		return nil, errors.New("resolution missing By:")
	}
	if res.When == "" {
		return nil, errors.New("resolution missing When:")
	}
	return res, nil
}

func unquoteOrRaw(s string) string {
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// Check validates that a parsed Note is complete and unresolved; for rafts it also enforces f0627 handoff parts.
func Check(note Note, isRaft bool) error {
	stage := note.Stage
	if stage == "" {
		stage = note.Header.Stage
	}
	avoidable := note.Avoidable
	if avoidable == "" {
		avoidable = note.Header.Avoidable
	}
	reason := note.AvoidableReason
	if reason == "" {
		reason = note.Header.AvoidableReason
	}
	if err := validateStageFields(stage, avoidable, reason); err != nil {
		return err
	}
	if strings.TrimSpace(note.Question) == "" {
		return errors.New("escalation note missing ## Question")
	}
	if strings.TrimSpace(note.Tried) == "" {
		return errors.New("escalation note missing ## What was tried")
	}
	if strings.TrimSpace(note.Findings) == "" {
		return errors.New("escalation note missing ## Open findings or error")
	}
	if len(note.Options) == 0 {
		return errors.New("escalation note missing ## Options")
	}
	recCount := 0
	for _, opt := range note.Options {
		if !IsDecision(opt.Decision) {
			return fmt.Errorf("option names unknown decision %q (allowed: %s)", opt.Decision, strings.Join(Decisions, ", "))
		}
		if strings.TrimSpace(opt.Text) == "" {
			return fmt.Errorf("option %q has empty description", opt.Decision)
		}
		if opt.Recommended {
			recCount++
		}
	}
	if recCount != 1 {
		return fmt.Errorf("escalation note must mark exactly one option (recommended), found %d", recCount)
	}
	if note.Resolution != nil {
		return errors.New("escalation note already holds ## Resolution")
	}
	if isRaft {
		if probs := handoff.NoteProblems(note.Raw); len(probs) > 0 {
			return errors.New(strings.Join(probs, "; "))
		}
	}
	return nil
}

// Stamp prepends the stamped header and appends ## Resume commands to an escalation note.
func Stamp(text string, h Header) (string, error) {
	if !IsReason(h.Reason) {
		return "", fmt.Errorf("unknown block reason %q (allowed: %s)", h.Reason, strings.Join(Reasons, ", "))
	}
	if h.Item == "" {
		return "", errors.New("escalation header missing Item")
	}
	if err := validateStageFields(h.Stage, h.Avoidable, h.AvoidableReason); err != nil {
		return "", err
	}
	note, err := Parse(text)
	if err != nil {
		return "", err
	}
	if note.Resolution != nil {
		return "", errors.New("cannot stamp an already-resolved escalation note")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Escalation: %s\n", h.Item)
	fmt.Fprintf(&b, "Item: %s\n", h.Item)
	fmt.Fprintf(&b, "Reason: %s\n", h.Reason)
	fmt.Fprintf(&b, "From: %s\n", h.From)
	if h.From == "active" && h.Layer != "" {
		fmt.Fprintf(&b, "Layer: %s\n", h.Layer)
	}
	fmt.Fprintf(&b, "Stage: %s\n", h.Stage)
	if h.Stage == "design" {
		fmt.Fprintf(&b, "Avoidable: %s\n", h.Avoidable)
		fmt.Fprintf(&b, "Avoidable reason: %s\n", strings.TrimSpace(h.AvoidableReason))
	}
	if h.CheckCost {
		fmt.Fprintf(&b, "Check cost: yes\n")
	}
	fmt.Fprintf(&b, "Actor: %s\n", h.Actor)
	if h.Session != "" {
		fmt.Fprintf(&b, "Session: %s\n", h.Session)
	}
	if len(h.Open) > 0 {
		fmt.Fprintf(&b, "Open: %s\n", strings.Join(h.Open, ", "))
	}
	fmt.Fprintf(&b, "When: %s\n\n", h.When)

	body := stripHeaderAndResume(text)
	b.WriteString(strings.TrimSpace(body))
	b.WriteString("\n\n## Resume\n")

	seen := make(map[string]bool)
	for _, opt := range note.Options {
		if seen[opt.Decision] {
			continue
		}
		seen[opt.Decision] = true
		cmd := fmt.Sprintf(`./zn resolve %s %s --answer "<your answer>"`, h.Item, opt.Decision)
		if opt.Decision == "split" {
			cmd += ` --title "<the new issue's title>"`
		}
		if h.Reason == "review-exhausted" {
			for _, oid := range h.Open {
				if strings.ContainsAny(oid, " \t") {
					cmd += fmt.Sprintf(` --rule "%s=<your ruling>"`, oid)
				} else {
					cmd += fmt.Sprintf(` --rule %s="<your ruling>"`, oid)
				}
			}
		}
		b.WriteString(cmd + "\n")
	}
	b.WriteString("In an agent session, pass --said \"<the user's exact words>\".\n")
	return b.String(), nil
}

func stripHeaderAndResume(text string) string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	var out []string
	started := false
	skipResume := false
	fenced := false
	for _, line := range lines {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(line, "## ") {
			sec := strings.TrimSpace(strings.TrimPrefix(line, "## "))
			if sec == "Resume" {
				skipResume = true
				continue
			}
			skipResume = false
			started = true
		}
		if started && !skipResume {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// AppendResolution appends a ## Resolution section to an unresolved escalation note.
func AppendResolution(text string, r Resolution) (string, error) {
	if !IsDecision(r.Decision) {
		return "", fmt.Errorf("unknown resolve decision %q (allowed: %s)", r.Decision, strings.Join(Decisions, ", "))
	}
	note, err := Parse(text)
	if err != nil {
		return "", err
	}
	if note.Resolution != nil {
		return "", errors.New("escalation note already holds ## Resolution")
	}
	ans := strings.TrimSpace(r.Answer)
	if ans == "" {
		ans = "none"
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(text, "\n"))
	b.WriteString("\n\n## Resolution\n")
	fmt.Fprintf(&b, "Decision: %s\n", r.Decision)
	if strings.ContainsAny(ans, "\n\r") {
		fmt.Fprintf(&b, "Answer: %s\n", strconv.Quote(ans))
	} else {
		fmt.Fprintf(&b, "Answer: %s\n", ans)
	}
	fmt.Fprintf(&b, "By: %s\n", r.By)
	if r.Said != "" {
		fmt.Fprintf(&b, "Said: %q\n", r.Said)
	}
	if len(r.Ruled) > 0 {
		keys := make([]string, 0, len(r.Ruled))
		for k := range r.Ruled {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "Ruled %s: %q\n", k, r.Ruled[k])
		}
	}
	fmt.Fprintf(&b, "When: %s\n", r.When)
	return b.String(), nil
}

// PlanOf returns the lifecycle transition and document edits for resolving an item blocked from state from.
func PlanOf(from string, isRaft bool, decision string) (Plan, error) {
	if !IsDecision(decision) {
		return Plan{}, fmt.Errorf("unknown resolve decision %q (allowed: %s)", decision, strings.Join(Decisions, ", "))
	}
	if from == "active" && !isRaft {
		return Plan{}, errors.New("an issue in an active raft cannot be resolved directly; resolve its raft instead")
	}
	switch from {
	case "preparing":
		if isRaft {
			if decision == "split" {
				return Plan{Refuse: "split is not supported on a draft raft; resolve with retry, approve, amend-design, or abort"}, nil
			}
			return Plan{Status: "new"}, nil
		}
		switch decision {
		case "retry", "abort":
			return Plan{Status: "new"}, nil
		case "approve":
			return Plan{Status: "new", WriteDecided: true}, nil
		case "amend-design":
			return Plan{Status: "new", SetDesignDraft: true}, nil
		case "split":
			return Plan{Status: "new", SetDesignDraft: true, WriteScope: true}, nil
		}
	case "active":
		switch decision {
		case "retry", "abort":
			return Plan{Status: "prepared"}, nil
		case "approve":
			return Plan{Status: "prepared", WriteDecided: true, Regroup: true}, nil
		case "amend-design":
			return Plan{Status: "prepared", Unfold: true, SetDesignDraft: true}, nil
		case "split":
			return Plan{Status: "prepared", Unfold: true, SetDesignDraft: true, WriteScope: true}, nil
		}
	}
	return Plan{}, fmt.Errorf("unsupported resolve source state %q", from)
}

// Rulings returns a copy of the rulings recorded in note's ## Resolution, or an empty map.
func Rulings(note Note) map[string]string {
	out := make(map[string]string)
	if note.Resolution == nil {
		return out
	}
	for k, v := range note.Resolution.Ruled {
		out[k] = v
	}
	return out
}

// ApplyRulings inserts Ruled (user, <date>): <words> lines under unruled ## Open to the human bullets.
func ApplyRulings(doc string, note Note, date string) (string, error) {
	rulings := Rulings(note)
	lines := strings.Split(strings.TrimSuffix(doc, "\n"), "\n")
	var out []string
	inOpen := false
	fenced := false
	foundOpen := false

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(line, "## ") {
			sec := strings.TrimSpace(strings.TrimPrefix(line, "## "))
			inOpen = sec == "Open to the human"
			if inOpen {
				foundOpen = true
			}
		}
		out = append(out, line)
		if !inOpen || fenced {
			continue
		}
		m := openBulletRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if strings.Contains(line, "Ruled (user,") {
			continue
		}
		// Check if already ruled on a following indented line before the next bullet or heading.
		alreadyRuled := false
		for j := i + 1; j < len(lines); j++ {
			next := lines[j]
			if strings.HasPrefix(next, "## ") || strings.HasPrefix(next, "- ") {
				break
			}
			if strings.Contains(next, "Ruled (user,") {
				alreadyRuled = true
				break
			}
		}
		if alreadyRuled {
			continue
		}
		prefix, fid := m[1], m[2]
		targetID := fid
		if prefix != "" {
			targetID = prefix + " " + fid
		}
		val, ok := rulings[targetID]
		if !ok && prefix == "" {
			val, ok = rulings[fid]
		}
		if !ok {
			return "", fmt.Errorf("no ruling recorded in %s for open finding %s", FileName, targetID)
		}
		out = append(out, fmt.Sprintf("  Ruled (user, %s): %s", date, val))
	}
	if !foundOpen {
		return "", errors.New("document has no ## Open to the human section")
	}
	return strings.Join(out, "\n") + "\n", nil
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// DecidedLine formats the Decided with the user line inserted into ## Problem on resolve approve.
func DecidedLine(date, answer, said string) string {
	ans := oneLine(answer)
	if said != "" {
		return fmt.Sprintf("Decided with the user (%s), resolve approve: %q (the option: %s)", date, oneLine(said), ans)
	}
	return fmt.Sprintf("Decided with the user (%s), resolve approve: %q", date, ans)
}

// ScopeLine formats the Scope decision line inserted into ## Problem on resolve split.
func ScopeLine(date, words, newID string) string {
	return fmt.Sprintf("Scope decision (user, %s): %q (split into %s)", date, oneLine(words), newID)
}

// InsertIntoProblem appends line at the end of the ## Problem section in doc.
func InsertIntoProblem(doc, line string) (string, error) {
	lines := strings.Split(strings.TrimSuffix(doc, "\n"), "\n")
	probStart := -1
	inFront := false
	fenced := false
	for i, l := range lines {
		if i == 0 && l == "---" {
			inFront = true
			continue
		}
		if inFront {
			if l == "---" {
				inFront = false
			}
			continue
		}
		if strings.HasPrefix(l, "```") {
			fenced = !fenced
		}
		if !fenced && strings.TrimSpace(l) == "## Problem" {
			probStart = i
			break
		}
	}
	if probStart < 0 {
		return "", errors.New("document has no ## Problem section")
	}
	insertAt := len(lines)
	fenced = false
	for i := probStart + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "```") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(lines[i], "## ") {
			insertAt = i
			break
		}
	}
	// Back up past trailing blank lines inside ## Problem so line sits cleanly at the end of the section.
	pos := insertAt
	for pos > probStart+1 && strings.TrimSpace(lines[pos-1]) == "" {
		pos--
	}
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:pos]...)
	out = append(out, line)
	out = append(out, lines[pos:]...)
	return strings.Join(out, "\n") + "\n", nil
}

// Question returns the trimmed question text from note.
func Question(note Note) string {
	return strings.TrimSpace(note.Question)
}

// CardQuestion returns the first 200 runes of note's question for board cards.
func CardQuestion(note Note) string {
	q := strings.Join(strings.Fields(Question(note)), " ")
	runes := []rune(q)
	if len(runes) > 200 {
		return string(runes[:200])
	}
	return q
}

// AnswerText returns the resolution answer text, or empty string when "none".
func AnswerText(r Resolution) string {
	s := strings.TrimSpace(r.Answer)
	if s == "none" {
		return ""
	}
	return s
}

// NextArchive returns the next unused escalation-NNN.md archive filename from names.
func NextArchive(names []string) string {
	maxN := 0
	for _, n := range names {
		if m := archiveRe.FindStringSubmatch(n); m != nil {
			if v, err := strconv.Atoi(m[1]); err == nil && v > maxN {
				maxN = v
			}
		}
	}
	return fmt.Sprintf("escalation-%03d.md", maxN+1)
}

// RerecordGrouped replaces id@oldHash with id@newHash on grouped:/Grouped: lines in text.
func RerecordGrouped(text, id, oldHash, newHash string) string {
	if oldHash == "" || newHash == "" || oldHash == newHash {
		return text
	}
	oldTok := id + "@" + oldHash
	newTok := id + "@" + newHash
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "grouped:") || strings.HasPrefix(l, "Grouped:") {
			lines[i] = strings.ReplaceAll(l, oldTok, newTok)
		}
	}
	return strings.Join(lines, "\n")
}
