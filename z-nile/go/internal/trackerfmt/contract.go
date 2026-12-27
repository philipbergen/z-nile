// Package trackerfmt holds the single pure format reader for tracker documents,
// approval contracts, guesses, rework logs, markdown sections, review rounds,
// and spend ledgers, shared by both CLI commands and znlive's hot tracker index.
package trackerfmt

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"znile/internal/fsx"
)

// GuessesFile and ApprovalFile are the canonical filenames for guesses and approval records.
const (
	GuessesFile    = "guesses.md"
	ApprovalFile   = "approval.md"
	ApprovalHeader = "# approval\nwhen\twho\thash\tparts\n"
)

// Guess describes one recorded entry in an issue's guesses.md file.
type Guess struct {
	ID      string
	Step    string
	When    string
	Open    string
	Chose   string
	Why     string
	MovedTo string
}

// ApprovalRow describes one recorded approval row in approval.md.
type ApprovalRow struct {
	When  string
	Who   string
	Hash  string
	Parts map[string]string
}

// ApprovalVerdict summarizes whether an issue's latest approval.md row still matches its contract.
type ApprovalVerdict struct {
	State   string
	Changed []string
	Row     *ApprovalRow
	Err     string
}

// OrderMember describes a raft member and its depends_on IDs for stack ordering.
type OrderMember struct {
	ID        string
	DependsOn []string
}

var (
	guessSteps      = []string{"design", "raft", "build"}
	guessLineRe     = regexp.MustCompile(`^- G([0-9]+) \(([A-Za-z]+), ([0-9-]+)\): (.*)$`)
	guessMovedRe    = regexp.MustCompile(`^G([0-9]+) moved to ([fdc][0-9]{4})$`)
	guessDateRe     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	contractHeads   = []string{"Problem", "Solution", "Acceptance criteria"}
	displayHeads    = []string{"Problem", "Solution", "Design", "Acceptance criteria", "Test plan"}
	approvalHexRe   = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	approvalWhenRe  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	orderIssueIDRe  = regexp.MustCompile(`[fdc][0-9]{4}`)
	lenientKeyRe    = regexp.MustCompile(`^[a-z_]+$`)
	execCheckLineRe = regexp.MustCompile(`^[ \t]*check[ \t]+`)
	guessChoseMark  = " Chose: "
	guessWhyMark    = " Why: "
	guessHeaderLine = "# guesses"
)

// FrontBlock splits a markdown document into its raw YAML frontmatter block, body, and whether frontmatter was found.
func FrontBlock(text string) (block string, body string, found bool) {
	norm := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", norm, false
	}
	rest := norm[4:]
	if rest == "---" || strings.HasPrefix(rest, "---\n") {
		if rest == "---" {
			return "", "", true
		}
		return "", rest[4:], true
	}
	idx := strings.Index(rest, "\n---\n")
	if idx >= 0 {
		return rest[:idx], rest[idx+5:], true
	}
	if strings.HasSuffix(rest, "\n---") {
		return rest[:len(rest)-4], "", true
	}
	return "", norm, false
}

// LenientFront extracts simple key: value pairs from a document's frontmatter block without failing on malformed lines.
func LenientFront(text string) map[string]string {
	out := make(map[string]string)
	block, _, found := FrontBlock(text)
	if !found || block == "" {
		return out
	}
	for _, line := range strings.Split(block, "\n") {
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := line[:colon]
		if !lenientKeyRe.MatchString(key) {
			continue
		}
		out[key] = strings.Trim(line[colon+1:], " \t")
	}
	return out
}

func guessFieldProblem(name, value string) string {
	if strings.TrimSpace(value) == "" {
		return name + " is empty"
	}
	if strings.ContainsAny(value, "\r\n") {
		return name + " has a line break"
	}
	if strings.Contains(value, guessChoseMark) || strings.Contains(value, guessWhyMark) {
		return fmt.Sprintf(`%s holds a mark (%q or %q)`, name, guessChoseMark, guessWhyMark)
	}
	return ""
}

// ParseGuesses parses and validates an issue's guesses.md text matching guesses.luau.
func ParseGuesses(text string) ([]Guess, error) {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 || lines[0] != guessHeaderLine {
		return nil, fmt.Errorf(`the first line must be %q`, guessHeaderLine)
	}
	out := make([]Guess, 0, len(lines)-1)
	idxByID := make(map[string]int, len(lines)-1)
	for i := 1; i < len(lines); i++ {
		lineNo := i + 1
		line := lines[i]
		if mm := guessMovedRe.FindStringSubmatch(line); mm != nil {
			gid := "G" + mm[1]
			idx, ok := idxByID[gid]
			if !ok {
				return nil, fmt.Errorf("line %d moves undeclared guess %s", lineNo, gid)
			}
			if out[idx].MovedTo != "" {
				return nil, fmt.Errorf("line %d moves %s again (already moved to %s)", lineNo, gid, out[idx].MovedTo)
			}
			out[idx].MovedTo = mm[2]
			continue
		}
		m := guessLineRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf(`line %d is not a guess: %q`, lineNo, line)
		}
		nStr, step, when, body := m[1], m[2], m[3], m[4]
		want := strconv.Itoa(len(out) + 1)
		if nStr != want {
			return nil, fmt.Errorf("line %d is G%s, expected G%s", lineNo, nStr, want)
		}
		if !slices.Contains(guessSteps, step) {
			return nil, fmt.Errorf(`G%s has an unknown step %q`, nStr, step)
		}
		if !guessDateRe.MatchString(when) {
			return nil, fmt.Errorf("G%s's date is not YYYY-MM-DD", nStr)
		}
		c := strings.Index(body, guessChoseMark)
		w := -1
		if c >= 0 {
			if rel := strings.Index(body[c+len(guessChoseMark):], guessWhyMark); rel >= 0 {
				w = c + len(guessChoseMark) + rel
			}
		}
		if c < 0 || w < 0 {
			return nil, fmt.Errorf(`G%s needs %q and then %q`, nStr, guessChoseMark, guessWhyMark)
		}
		openVal := body[:c]
		choseVal := body[c+len(guessChoseMark) : w]
		whyVal := body[w+len(guessWhyMark):]
		for _, field := range []struct{ name, val string }{
			{"open", openVal},
			{"chose", choseVal},
			{"why", whyVal},
		} {
			if prob := guessFieldProblem(field.name, field.val); prob != "" {
				return nil, fmt.Errorf("G%s: %s", nStr, prob)
			}
		}
		idxByID["G"+nStr] = len(out)
		out = append(out, Guess{
			ID:    "G" + nStr,
			Step:  step,
			When:  when,
			Open:  openVal,
			Chose: choseVal,
			Why:   whyVal,
		})
	}
	return out, nil
}

// RenderGuesses serializes list into the canonical guesses.md format.
func RenderGuesses(list []Guess) string {
	lines := make([]string, 0, len(list)+1)
	lines = append(lines, guessHeaderLine)
	for _, g := range list {
		lines = append(lines, fmt.Sprintf("- %s (%s, %s): %s%s%s%s%s", g.ID, g.Step, g.When, g.Open, guessChoseMark, g.Chose, guessWhyMark, g.Why))
		if g.MovedTo != "" {
			lines = append(lines, fmt.Sprintf("%s moved to %s", g.ID, g.MovedTo))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// AppendGuess validates and appends one guess entry to existing guesses.md text, returning the updated file and assigned ID.
func AppendGuess(existing, step, when, open, chose, why string) (text string, id string, err error) {
	list := make([]Guess, 0)
	if existing != "" {
		parsed, perr := ParseGuesses(existing)
		if perr != nil {
			return "", "", fmt.Errorf("%s does not parse: %s", GuessesFile, perr.Error())
		}
		list = parsed
	}
	if !slices.Contains(guessSteps, step) {
		return "", "", fmt.Errorf("unknown step %q (%s)", step, strings.Join(guessSteps, ", "))
	}
	if !guessDateRe.MatchString(when) {
		return "", "", fmt.Errorf("the date is not YYYY-MM-DD")
	}
	for _, pair := range []struct{ name, val string }{
		{"--open", open},
		{"--chose", chose},
		{"--why", why},
	} {
		if prob := guessFieldProblem(pair.name, pair.val); prob != "" {
			return "", "", fmt.Errorf("%s", prob)
		}
	}
	newID := fmt.Sprintf("G%d", len(list)+1)
	prefix := guessHeaderLine + "\n"
	if existing != "" {
		prefix = strings.TrimRight(NormalizeContractText(existing), "\n") + "\n"
	}
	line := fmt.Sprintf("- %s (%s, %s): %s%s%s%s%s\n", newID, step, when, open, guessChoseMark, chose, guessWhyMark, why)
	return prefix + line, newID, nil
}

// NormalizeContractText normalizes CR/CRLF line endings to LF and ensures a trailing LF on non-empty text.
func NormalizeContractText(text string) string {
	n := strings.ReplaceAll(text, "\r\n", "\n")
	n = strings.ReplaceAll(n, "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

// CanonCheckSh normalizes check.sh text and strips lifecycle state segments from tracker paths.
func CanonCheckSh(text string) string {
	n := NormalizeContractText(text)
	n = strings.ReplaceAll(n, "/issues/active/", "/issues/")
	n = strings.ReplaceAll(n, "/issues/done/", "/issues/")
	n = strings.ReplaceAll(n, "/rafts/active/", "/rafts/")
	n = strings.ReplaceAll(n, "/rafts/done/", "/rafts/")
	return n
}

// CheckShHasExecutableCheck reports whether a check.sh script contains at least one executable `check ...` line.
func CheckShHasExecutableCheck(text string) bool {
	norm := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	for _, line := range strings.Split(norm, "\n") {
		if execCheckLineRe.MatchString(line) {
			return true
		}
	}
	return false
}

func contractLinesOf(text string) []string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func contractBodyOf(lines []string, heading string) string {
	target := "## " + heading
	start := -1
	for i, line := range lines {
		if line == target {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	acc := make([]string, 0)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		acc = append(acc, lines[i])
	}
	return strings.Join(acc, "\n")
}

func contractDesignText(heads []string, doc string) string {
	norm := NormalizeContractText(doc)
	lines := contractLinesOf(norm)
	chunks := make([]string, 0, len(heads))
	for _, h := range heads {
		chunks = append(chunks, "## "+h+"\n"+contractBodyOf(lines, h))
	}
	return NormalizeContractText(strings.Join(chunks, "\n"))
}

func contractPartRank(name string) int {
	switch name {
	case "design":
		return 0
	case "check.sh":
		return 1
	case "guesses":
		return 2
	case "risk":
		return 3
	default:
		return 4
	}
}

// SortContractNames sorts contract part names in canonical approval order.
func SortContractNames(names []string) {
	sort.Slice(names, func(i, j int) bool {
		ri, rj := contractPartRank(names[i]), contractPartRank(names[j])
		if ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
}

// ContractHeads lists the three document sections the approval contract hashes, in order.
func ContractHeads() []string {
	return append([]string(nil), contractHeads...)
}

// DisplayHeads lists the five displayed document sections used for UI rendering, fenced-heading checks, and design-rework detection.
func DisplayHeads() []string {
	return append([]string(nil), displayHeads...)
}

// ContractSection returns the body of the `## heading` section of doc (normalized), by the contract's own rule: up to the next line that starts with `## `.
func ContractSection(doc, heading string) string {
	return contractBodyOf(contractLinesOf(NormalizeContractText(doc)), heading)
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func buildContract(heads []string, doc, checkSh string, specs map[string]string, guessesText string) (map[string]string, error) {
	parts := map[string]string{
		"design":   contractDesignText(heads, doc),
		"check.sh": CanonCheckSh(checkSh),
	}
	for _, name := range sortedMapKeys(specs) {
		if name == "" || name == "design" || name == "check.sh" || name == "guesses" || name == "risk" || strings.ContainsAny(name, "=;\r\n") {
			return nil, fmt.Errorf(`a spec path cannot be hashed: %q`, name)
		}
		parts[name] = NormalizeContractText(specs[name])
	}
	normDoc := NormalizeContractText(doc)
	fm := LenientFront(normDoc)
	if risk := fm["risk"]; risk != "" && risk != "normal" {
		parts["risk"] = risk
	}
	if ng := NormalizeContractText(guessesText); ng != "" {
		parts["guesses"] = ng
	}
	return parts, nil
}

// BuildContract constructs the canonical approval contract parts map using the three hashed sections (Problem, Solution, Acceptance criteria).
// specs must be keyed by relative path under acceptance/ (without the "acceptance/" prefix).
func BuildContract(doc, checkSh string, specs map[string]string, guessesText string) (map[string]string, error) {
	return buildContract(contractHeads, doc, checkSh, specs, guessesText)
}

// BuildDesignReworkContract constructs the 5-section parts map (DisplayHeads) used only for --stage design rework detection.
func BuildDesignReworkContract(doc, checkSh string, specs map[string]string, guessesText string) (map[string]string, error) {
	return buildContract(displayHeads, doc, checkSh, specs, guessesText)
}

// HashContract computes the canonical SHA-256 hex digest over all contract parts.
func HashContract(parts map[string]string) string {
	names := make([]string, 0, len(parts))
	for name := range parts {
		names = append(names, name)
	}
	SortContractNames(names)
	chunks := make([]string, 0, len(names))
	for _, name := range names {
		text := parts[name]
		chunks = append(chunks, fmt.Sprintf("%s\n%d\n%s", name, len(text), text))
	}
	return fsx.SHA256Bytes([]byte(strings.Join(chunks, "\n")))
}

// PartHashes returns the SHA-256 hex digest of each individual part in parts.
func PartHashes(parts map[string]string) map[string]string {
	out := make(map[string]string, len(parts))
	for name, text := range parts {
		out[name] = fsx.SHA256Bytes([]byte(text))
	}
	return out
}

// DifferentParts returns the sorted contract part names whose hashes differ between was and now.
func DifferentParts(was, now map[string]string) []string {
	diff := make([]string, 0)
	for name, hash := range now {
		if was[name] != hash {
			diff = append(diff, name)
		}
	}
	for name := range was {
		if _, ok := now[name]; !ok {
			diff = append(diff, name)
		}
	}
	SortContractNames(diff)
	return diff
}

func decodeApprovalParts(cell string) (map[string]string, error) {
	if cell == "" {
		return nil, errors.New("parts is empty")
	}
	out := make(map[string]string)
	for _, bit := range strings.Split(cell, ";") {
		if bit == "" {
			continue
		}
		eq := strings.IndexByte(bit, '=')
		if eq <= 0 {
			return nil, fmt.Errorf(`parts has a bad entry %q`, bit)
		}
		name := bit[:eq]
		hash := bit[eq+1:]
		if !approvalHexRe.MatchString(hash) {
			return nil, fmt.Errorf(`parts has a bad entry %q`, bit)
		}
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("parts repeats %s", name)
		}
		out[name] = hash
	}
	if len(out) == 0 {
		return nil, errors.New("parts is empty")
	}
	return out, nil
}

// ParseApproval parses a 4-column TSV approval.md file into its ordered approval rows.
func ParseApproval(text string) ([]ApprovalRow, error) {
	norm := NormalizeContractText(text)
	if !strings.HasPrefix(norm, ApprovalHeader) {
		return nil, errors.New("the first lines must be the approval header")
	}
	rest := norm[len(ApprovalHeader):]
	if rest == "" {
		return nil, errors.New("approval has no row")
	}
	rows := make([]ApprovalRow, 0)
	for _, line := range strings.Split(rest, "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			return nil, fmt.Errorf(`a row is not four tab-separated fields: %q`, line)
		}
		when, who, hash, cell := fields[0], fields[1], fields[2], fields[3]
		if !approvalWhenRe.MatchString(when) {
			return nil, fmt.Errorf(`when is not UTC: %q`, when)
		}
		if who == "" {
			return nil, errors.New("who is empty")
		}
		if !approvalHexRe.MatchString(hash) {
			return nil, errors.New("hash is not a sha256")
		}
		parts, err := decodeApprovalParts(cell)
		if err != nil {
			return nil, err
		}
		rows = append(rows, ApprovalRow{
			When:  when,
			Who:   who,
			Hash:  hash,
			Parts: parts,
		})
	}
	if len(rows) == 0 {
		return nil, errors.New("approval has no row")
	}
	return rows, nil
}

// ChangedParts returns the part names whose hashes differ from row, in canonical contract order.
func ChangedParts(row ApprovalRow, parts map[string]string) []string {
	if row.Hash == HashContract(parts) {
		return []string{}
	}
	diff := DifferentParts(row.Parts, PartHashes(parts))
	if len(diff) == 0 {
		diff = append(diff, "contract")
	}
	return diff
}

// EvalApproval evaluates an approval.md text against contract parts, returning the canonical ApprovalVerdict.
func EvalApproval(approvalText string, hasApproval bool, parts map[string]string) ApprovalVerdict {
	if !hasApproval {
		return ApprovalVerdict{State: "none", Changed: []string{}}
	}
	rows, perr := ParseApproval(approvalText)
	if perr != nil {
		return ApprovalVerdict{State: "bad", Changed: []string{}, Err: perr.Error()}
	}
	last := rows[len(rows)-1]
	changed := ChangedParts(last, parts)
	if len(changed) == 0 {
		return ApprovalVerdict{State: "holds", Changed: []string{}, Row: &last}
	}
	return ApprovalVerdict{State: "changed", Changed: changed, Row: &last}
}

// OrderSection returns the trimmed body of the `## Order & dependencies` section of doc (`""` when absent, preserving `### ` subheadings and stopping at the next `## `).
func OrderSection(doc string) string {
	return strings.TrimSpace(ContractSection(doc, "Order & dependencies"))
}

func orderInRaftDeps(set map[string]OrderMember, id string) []string {
	m, ok := set[id]
	if !ok {
		return nil
	}
	out := make([]string, 0, len(m.DependsOn))
	for _, dep := range m.DependsOn {
		if _, exists := set[dep]; exists {
			out = append(out, dep)
		}
	}
	return out
}

// OrderProblem validates a raft's Order & dependencies text for non-member IDs, repeated IDs, and dependents listed before their in-raft depends_on.
func OrderProblem(raftID, orderSection string, members []OrderMember) error {
	set := make(map[string]OrderMember, len(members))
	for _, m := range members {
		set[m.ID] = m
	}

	named := orderIssueIDRe.FindAllString(orderSection, -1)
	seen := make(map[string]bool, len(named))
	for _, id := range named {
		if seen[id] {
			return fmt.Errorf("%s is listed twice in %s's Order", id, raftID)
		}
		seen[id] = true
		if _, ok := set[id]; !ok {
			return fmt.Errorf("%s is in %s's Order and is not a member", id, raftID)
		}
	}
	index := make(map[string]int, len(named))
	for i, id := range named {
		index[id] = i + 1
	}
	for _, id := range named {
		for _, dep := range orderInRaftDeps(set, id) {
			at := index[dep]
			if at == 0 || at > index[id] {
				return fmt.Errorf("%s is listed before %s, which it depends on", id, dep)
			}
		}
	}
	return nil
}

// OrderMembers validates a raft's Order section and orders all members matching stack.luau:order.
func OrderMembers(raftID, orderSection string, members []OrderMember) ([]string, error) {
	if err := OrderProblem(raftID, orderSection, members); err != nil {
		return nil, err
	}
	set := make(map[string]OrderMember, len(members))
	for _, m := range members {
		set[m.ID] = m
	}
	named := orderIssueIDRe.FindAllString(orderSection, -1)
	seen := make(map[string]bool, len(named))
	placed := make(map[string]bool, len(members))
	for _, id := range named {
		seen[id] = true
		placed[id] = true
	}
	left := make([]string, 0, len(members))
	for _, m := range members {
		if !seen[m.ID] {
			left = append(left, m.ID)
		}
	}

	suffix := make([]string, 0, len(left))
	for len(left) > 0 {
		ready := make([]string, 0, len(left))
		for _, id := range left {
			ok := true
			for _, dep := range orderInRaftDeps(set, id) {
				if !placed[dep] {
					ok = false
					break
				}
			}
			if ok {
				ready = append(ready, id)
			}
		}
		if len(ready) == 0 {
			sort.Strings(left)
			return nil, fmt.Errorf("dependency cycle among: %s", strings.Join(left, ", "))
		}
		sort.Strings(ready)
		pick := ready[0]
		placed[pick] = true
		nextLeft := make([]string, 0, len(left)-1)
		for _, id := range left {
			if id != pick {
				nextLeft = append(nextLeft, id)
			}
		}
		left = nextLeft
		suffix = append(suffix, pick)
	}

	out := make([]string, 0, len(named)+len(suffix))
	out = append(out, named...)
	out = append(out, suffix...)
	return out, nil
}
