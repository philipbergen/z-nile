package query

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/frontmatter"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/store"
)

// Guesses and approval file name constants.
const (
	GuessesFile  = "guesses.md"
	ApprovalFile = "approval.md"
)

// Guess describes one recorded entry in an issue's guesses.md file.
type Guess struct {
	ID    string
	Step  string
	When  string
	Open  string
	Chose string
	Why   string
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
	guessDateRe     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	contractHeads   = []string{"Problem", "Solution", "Design", "Acceptance criteria", "Test plan"}
	approvalHexRe   = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	approvalWhenRe  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	orderIssueIDRe  = regexp.MustCompile(`[fdc][0-9]{4}`)
	approvalHeader  = "# approval\nwhen\twho\thash\tparts\n"
	guessChoseMark  = " Chose: "
	guessWhyMark    = " Why: "
	guessHeaderLine = "# guesses"
)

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
	for i := 1; i < len(lines); i++ {
		lineNo := i + 1
		line := lines[i]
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
	list = append(list, Guess{
		ID:    newID,
		Step:  step,
		When:  when,
		Open:  open,
		Chose: chose,
		Why:   why,
	})
	return RenderGuesses(list), newID, nil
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

func contractDesignText(doc string) string {
	norm := NormalizeContractText(doc)
	lines := contractLinesOf(norm)
	chunks := make([]string, 0, len(contractHeads))
	for _, h := range contractHeads {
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

func sortContractNames(names []string) {
	sort.Slice(names, func(i, j int) bool {
		ri, rj := contractPartRank(names[i]), contractPartRank(names[j])
		if ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
}

// ContractHeads lists the five document sections the approval contract hashes, in order.
func ContractHeads() []string {
	return append([]string(nil), contractHeads...)
}

// ContractSection returns the body of the `## heading` section of doc (normalized), by the contract's own rule: up to the next line that starts with `## `.
func ContractSection(doc, heading string) string {
	return contractBodyOf(contractLinesOf(NormalizeContractText(doc)), heading)
}

// BuildContract constructs the canonical approval contract parts map matching contract.luau:build.
func BuildContract(doc, checkSh string, specs map[string]string, guessesText string) (map[string]string, error) {
	parts := map[string]string{
		"design":   contractDesignText(doc),
		"check.sh": CanonCheckSh(checkSh),
	}
	for _, name := range sortedMapKeys(specs) {
		if name == "" || name == "design" || name == "check.sh" || name == "guesses" || name == "risk" || strings.ContainsAny(name, "=;\r\n") {
			return nil, fmt.Errorf(`a spec path cannot be hashed: %q`, name)
		}
		parts[name] = NormalizeContractText(specs[name])
	}
	normDoc := NormalizeContractText(doc)
	fm := cli.LenientFront(normDoc)
	if risk := fm["risk"]; risk != "" && risk != "normal" {
		parts["risk"] = risk
	}
	if ng := NormalizeContractText(guessesText); ng != "" {
		parts["guesses"] = ng
	}
	return parts, nil
}

// HashContract computes the canonical SHA-256 hex digest over all contract parts.
func HashContract(parts map[string]string) string {
	names := make([]string, 0, len(parts))
	for name := range parts {
		names = append(names, name)
	}
	sortContractNames(names)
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

// ParseApproval parses an approval.md file into its ordered approval rows.
func ParseApproval(text string) ([]ApprovalRow, error) {
	norm := NormalizeContractText(text)
	if !strings.HasPrefix(norm, approvalHeader) {
		return nil, errors.New("the first lines must be the approval header")
	}
	rest := norm[len(approvalHeader):]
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

// walkSpecs reads every *.spec.luau under dir/rel into out, keyed by its path under rel, and returns their paths under dir, sorted.
func walkSpecs(dir, rel string, out map[string]string) ([]string, error) {
	base := filepath.Join(dir, filepath.FromSlash(rel))
	if !isDir(base) {
		return nil, nil
	}
	var paths []string
	var walk func(prefix string) error
	walk = func(prefix string) error {
		entries, err := os.ReadDir(filepath.Join(base, filepath.FromSlash(prefix)))
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := path.Join(prefix, e.Name())
			full := filepath.Join(base, filepath.FromSlash(name))
			switch {
			case isDir(full):
				if err := walk(name); err != nil {
					return err
				}
			case isFile(full) && strings.HasSuffix(e.Name(), specSuffix):
				raw, err := os.ReadFile(full)
				if err != nil {
					return err
				}
				out[name] = string(raw)
				paths = append(paths, rel+"/"+name)
			}
		}
		return nil
	}
	err := walk("")
	return paths, err
}

func readIfFile(path string) (text string, ok bool, err error) {
	if !isFile(path) {
		return "", false, nil
	}
	raw, err := os.ReadFile(path)
	return string(raw), err == nil, err
}

// CollectContract reads item's contract from the checkout at dir: its parts, and the repo-relative paths of the files that make
// them, which are returned also when the parts cannot be built.
func CollectContract(dir string, reg projects.Registry, item store.Item) (parts map[string]string, paths []string, err error) {
	at := func(rel string) string { return filepath.Join(dir, filepath.FromSlash(rel)) }
	paths = []string{item.Doc}
	doc, _, err := readIfFile(at(item.Doc))
	if err != nil {
		return nil, paths, err
	}
	checkRel := item.Dir + "/check.sh"
	checkSh, ok, err := readIfFile(at(checkRel))
	if err != nil {
		return nil, paths, err
	}
	if ok {
		paths = append(paths, checkRel)
	}
	specs := make(map[string]string)
	found, err := walkSpecs(dir, item.Dir+"/acceptance", specs)
	if err == nil && len(specs) == 0 {
		found, err = walkSpecs(dir, reg.PromotedDir(item.Root, item.ID), specs)
	}
	paths = append(paths, found...)
	if err != nil {
		return nil, paths, err
	}
	guessRel := item.Dir + "/" + GuessesFile
	guessText, ok, err := readIfFile(at(guessRel))
	if err != nil {
		return nil, paths, err
	}
	if ok {
		paths = append(paths, guessRel)
		if _, err := ParseGuesses(guessText); err != nil {
			return nil, paths, fmt.Errorf("%s: %w", guessRel, err)
		}
	}
	parts, err = BuildContract(doc, checkSh, specs, guessText)
	return parts, paths, err
}

// CheckApproval evaluates item's approval.md against its on-disk contract parts.
func CheckApproval(dir string, reg projects.Registry, item store.Item) (*ApprovalVerdict, error) {
	parts, _, err := CollectContract(dir, reg, item)
	if err != nil {
		return nil, err
	}
	rawApproval, ok, err := readIfFile(filepath.Join(dir, filepath.FromSlash(item.Dir), ApprovalFile))
	if err != nil {
		return nil, err
	}
	if !ok {
		return &ApprovalVerdict{State: "none", Changed: []string{}}, nil
	}
	rows, perr := ParseApproval(rawApproval)
	if perr != nil {
		return &ApprovalVerdict{State: "bad", Changed: []string{}, Err: perr.Error()}, nil
	}
	last := rows[len(rows)-1]
	changed := ChangedParts(last, parts)
	if len(changed) == 0 {
		return &ApprovalVerdict{State: "holds", Changed: []string{}, Row: &last}, nil
	}
	return &ApprovalVerdict{State: "changed", Changed: changed, Row: &last}, nil
}

// OrderMembers validates a raft's Order section and orders all members matching stack.luau:order.
func OrderMembers(raftID, orderSection string, members []OrderMember) ([]string, error) {
	set := make(map[string]OrderMember, len(members))
	for _, m := range members {
		set[m.ID] = m
	}
	inRaftDeps := func(id string) []string {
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

	named := orderIssueIDRe.FindAllString(orderSection, -1)
	seen := make(map[string]bool, len(named))
	for _, id := range named {
		if seen[id] {
			return nil, fmt.Errorf("%s is listed twice in %s's Order", id, raftID)
		}
		seen[id] = true
		if _, ok := set[id]; !ok {
			return nil, fmt.Errorf("%s is in %s's Order and is not a member", id, raftID)
		}
	}
	index := make(map[string]int, len(named))
	for i, id := range named {
		index[id] = i + 1
	}
	for _, id := range named {
		for _, dep := range inRaftDeps(id) {
			at := index[dep]
			if at == 0 || at > index[id] {
				return nil, fmt.Errorf("%s is listed before %s, which it depends on", id, dep)
			}
		}
	}

	placed := make(map[string]bool, len(members))
	for _, id := range named {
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
			for _, dep := range inRaftDeps(id) {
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

func extractMarkdownSection(text, heading string) string {
	hay := "\n" + text
	mark := "\n## " + heading
	s := strings.Index(hay, mark)
	if s < 0 {
		return "(no ## " + heading + " section)"
	}
	body := s + len(mark)
	nxt := strings.Index(hay[body:], "\n## ")
	var chunk string
	if nxt >= 0 {
		chunk = hay[body : body+nxt]
	} else {
		chunk = hay[body:]
	}
	return strings.TrimSpace(chunk)
}

// RunGuesses prints each target issue's guesses and approval state, or validates guesses.md syntax with --check.
func RunGuesses(_ context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	opts = opts.normalized()
	for _, k := range sortedMapKeys(flagOpts) {
		if k != "--check" {
			return cliFail(fmt.Sprintf("usage: guesses <issue-id|R-id> [--check] (unknown option %s)", k))
		}
	}
	if len(pos) != 1 {
		return cliFail("usage: guesses <issue-id|R-id> [--check]")
	}
	tracker, err := store.OpenTracker(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	target, err := tracker.Get(pos[0])
	if err != nil {
		return engineErr(err)
	}

	var issues []store.Item
	if target.Kind == store.KindRaft {
		members, err := tracker.Members(target.ID)
		if err != nil {
			return engineErr(err)
		}
		byID := make(map[string]store.Item, len(members))
		specs := make([]OrderMember, 0, len(members))
		for _, m := range members {
			byID[m.ID] = m
			raw, rerr := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(m.Doc)))
			if rerr != nil {
				return engineErr(rerr)
			}
			fm := cli.LenientFront(string(raw))
			specs = append(specs, OrderMember{
				ID:        m.ID,
				DependsOn: frontmatter.IDList(fm["depends_on"]),
			})
		}
		raftRaw, err := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(target.Doc)))
		if err != nil {
			return engineErr(err)
		}
		orderSec := extractMarkdownSection(string(raftRaw), "Order & dependencies")
		orderedIDs, oerr := OrderMembers(target.ID, orderSec, specs)
		if oerr != nil {
			return cliFail(oerr.Error())
		}
		issues = make([]store.Item, 0, len(orderedIDs))
		for _, id := range orderedIDs {
			if it, ok := byID[id]; ok {
				issues = append(issues, it)
			}
		}
	} else {
		issues = []store.Item{*target}
	}

	checkOnly := len(flagOpts["--check"]) > 0
	absPaths := cli.EnvLookup(opts.Env, "ZN_ABSOLUTE_PATHS") == "1"
	bad := false

	for _, issue := range issues {
		relPath := issue.Dir + "/" + GuessesFile
		fullPath := filepath.Join(opts.Dir, filepath.FromSlash(relPath))
		var text string
		hasFile := isFile(fullPath)
		var list []Guess
		var problem string
		if hasFile {
			raw, err := os.ReadFile(fullPath)
			if err != nil {
				return engineErr(err)
			}
			text = string(raw)
			parsed, perr := ParseGuesses(text)
			if perr != nil {
				problem = perr.Error()
			} else {
				list = parsed
			}
		}
		if checkOnly {
			if problem != "" {
				shown := relPath
				if absPaths {
					shown = cli.CallerPath(opts.Dir, opts.Env, relPath)
				}
				fmt.Fprintf(opts.Stderr, "%s: %s\n", shown, problem)
				bad = true
			}
			continue
		}

		state := "not approved"
		if problem != "" {
			state = fmt.Sprintf("unreadable (%s)", problem)
		} else {
			verdict, _ := CheckApproval(opts.Dir, tracker.Registry, issue)
			if verdict != nil {
				switch verdict.State {
				case "holds":
					state = "approved"
				case "changed":
					state = fmt.Sprintf("changed since approval (%s)", strings.Join(verdict.Changed, ", "))
				}
			}
		}
		fmt.Fprintf(opts.Stdout, "%s: %d guesses, %s\n", issue.ID, len(list), state)
		if hasFile && problem == "" {
			for _, line := range strings.Split(text, "\n") {
				if strings.HasPrefix(line, "- ") {
					fmt.Fprintln(opts.Stdout, line)
				}
			}
		}
	}

	if bad {
		return silentFailError{}
	}
	return nil
}
