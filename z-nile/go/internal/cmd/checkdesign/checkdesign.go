// Package checkdesign implements the native Go handler for `./zn check-design <id|R-id>`.
package checkdesign

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"znile/internal/boundcmd"
	"znile/internal/briefs"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/plumbing"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// Input supplies the ticket texts and base/pending acceptance paths for pure design linting.
type Input struct {
	ID             string
	Doc            string
	CheckSh        string
	Acceptance     map[string]string
	BasePaths      []string
	Pending        []string
	Home           string
	Homes          []string
	OriginApproval string
	PreCodeOff     bool
	DesignReviews  []string
}

// Overrides holds the parsed Regression guard Overrides: entry matching light.overridesOf.
type Overrides struct {
	OK       bool
	Problem  string
	None     bool
	Template bool
	Paths    []string
	Rest     string
}

var (
	headingLineRe     = regexp.MustCompile(`^(#+)\s+(.*?)\s*$`)
	listItemRe        = regexp.MustCompile(`^\s*[-*+]\s+(.*)$`)
	acBold1Re         = regexp.MustCompile(`^\*\*(AC\d+)\*\*\s*:`)
	acBold2Re         = regexp.MustCompile(`^\*\*(AC\d+):\*\*`)
	acPlainRe         = regexp.MustCompile(`^(AC\d+)\s*:`)
	checkShACRe       = regexp.MustCompile(`^\s*check\s+"(AC\d+):`)
	backtickSpanRe    = regexp.MustCompile("`([^`]+)`")
	backtickAnySpanRe = regexp.MustCompile("`([^`]*)`")
	itCallRe          = regexp.MustCompile(`(?:^|[^A-Za-z0-9_])it\s*\(\s*"`)
	choreIDWordRe     = regexp.MustCompile(`(?:^|[^A-Za-z0-9])c\d{4}(?:$|[^A-Za-z0-9])`)
	thisChoreWordRe   = regexp.MustCompile(`(?:^|[^A-Za-z0-9])this\s+chore(?:$|[^A-Za-z0-9])`)
	znRunBoundedRe    = regexp.MustCompile(`^(?:\./)?zn\s+run\s+--time\s+\d+\s+--`)
	znRunPrefixRe     = regexp.MustCompile(`^(?:\./)?zn\s+run(?:$|[^A-Za-z0-9-])`)
	luneRunTargetRe   = regexp.MustCompile(`^lune\s+run\s+(\S+)`)
	expBoldRe         = regexp.MustCompile(`^\s*[-*+]\s+\*\*(E\d+)(?:$|[^A-Za-z0-9])`)
	expPlainRe        = regexp.MustCompile(`^\s*[-*+]\s+(E\d+)(?:$|[^A-Za-z0-9])`)
	overridesLineRe   = regexp.MustCompile(`^Overrides\s*:\s*(.*?)\s*$`)
	listLineRe        = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s`)
	trailingLineNumRe = regexp.MustCompile(`:\d+$`)
)

func isFence(line string) bool {
	s := strings.TrimLeft(line, " \t\r\n")
	return strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~")
}

func frontField(doc, key string) string {
	if !strings.HasPrefix(doc, "---\n") {
		return ""
	}
	rest := doc[len("---\n"):]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return ""
	}
	block := "\n" + rest[:idx] + "\n"
	prefix := "\n" + key + ":"
	pos := strings.Index(block, prefix)
	if pos < 0 {
		return ""
	}
	after := block[pos+len(prefix):]
	nl := strings.IndexByte(after, '\n')
	if nl >= 0 {
		after = after[:nl]
	}
	return strings.Trim(after, " ")
}

func stripCommentsFromLine(line string, inComment bool) (string, bool) {
	var b strings.Builder
	i := 0
	n := len(line)
	for i < n {
		if inComment {
			closeAt := strings.Index(line[i:], "-->")
			if closeAt < 0 {
				break
			}
			inComment = false
			i += closeAt + 3
		} else {
			openAt := strings.Index(line[i:], "<!--")
			if openAt < 0 {
				b.WriteString(line[i:])
				break
			}
			b.WriteString(line[i : i+openAt])
			inComment = true
			i += openAt + 4
		}
	}
	return b.String(), inComment
}

type docSections struct {
	checked  []string
	acTop    []string
	plan     []string
	unknowns []string
}

func extractSections(doc string) docSections {
	var s docSections
	checkedState, checkedLevel := "before", 0
	acState := "before"
	planState, planLevel := "before", 0
	unknownsState, unknownsLevel := "before", 0
	inFence := false
	inComment := false

	for _, raw := range strings.Split(doc, "\n") {
		if inFence {
			if isFence(raw) {
				inFence = false
			}
			continue
		}
		if !inComment && isFence(raw) {
			inFence = true
			continue
		}
		line, nextComment := stripCommentsFromLine(raw, inComment)
		inComment = nextComment
		if !inComment && isFence(line) {
			inFence = true
			continue
		}
		m := headingLineRe.FindStringSubmatch(line)
		if m != nil {
			lvl := len(m[1])
			title := strings.ToLower(strings.TrimSpace(m[2]))
			if checkedState == "in" && lvl <= checkedLevel {
				checkedState = "done"
			}
			if acState == "in" {
				acState = "done"
			}
			if planState == "in" && lvl <= planLevel {
				planState = "done"
			}
			if unknownsState == "in" && lvl <= unknownsLevel {
				unknownsState = "done"
			}
			if checkedState == "before" && title == "checked" {
				checkedState = "in"
				checkedLevel = lvl
				s.checked = []string{}
			} else if acState == "before" && lvl == 2 && title == "acceptance criteria" {
				acState = "in"
				s.acTop = []string{}
			} else if planState == "before" && lvl == 2 && title == "test plan" {
				planState = "in"
				planLevel = lvl
				s.plan = []string{}
			} else if unknownsState == "before" && lvl == 2 && title == "unknowns & experiments" {
				unknownsState = "in"
				unknownsLevel = lvl
				s.unknowns = []string{}
			}
		} else {
			if checkedState == "in" {
				s.checked = append(s.checked, line)
			}
			if acState == "in" {
				s.acTop = append(s.acTop, line)
			}
			if planState == "in" {
				s.plan = append(s.plan, line)
			}
		}
		if unknownsState == "in" {
			if m == nil || len(m[1]) > unknownsLevel {
				s.unknowns = append(s.unknowns, line)
			}
		}
	}
	return s
}

func checkA(lines []string, checkSh string, out *[]string) {
	acOrder := make([]string, 0)
	acSeen := make(map[string]bool)
	for _, line := range lines {
		m := listItemRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		rest := m[1]
		ac := ""
		if mm := acBold1Re.FindStringSubmatch(rest); mm != nil {
			ac = mm[1]
		} else if mm := acBold2Re.FindStringSubmatch(rest); mm != nil {
			ac = mm[1]
		} else if mm := acPlainRe.FindStringSubmatch(rest); mm != nil {
			ac = mm[1]
		}
		if ac != "" && !acSeen[ac] {
			acSeen[ac] = true
			acOrder = append(acOrder, ac)
		}
	}
	shOrder := make([]string, 0)
	shSeen := make(map[string]bool)
	for _, line := range strings.Split(checkSh, "\n") {
		if mm := checkShACRe.FindStringSubmatch(line); mm != nil {
			ac := mm[1]
			if !shSeen[ac] {
				shSeen[ac] = true
				shOrder = append(shOrder, ac)
			}
		}
	}
	for _, ac := range acOrder {
		if !shSeen[ac] {
			*out = append(*out, fmt.Sprintf(`(a) %s is under ### Checked but check.sh has no check "%s: ..." line`, ac, ac))
		}
	}
	for _, ac := range shOrder {
		if !acSeen[ac] {
			*out = append(*out, fmt.Sprintf(`(a) check.sh has check "%s: ..." but ### Checked has no %s`, ac, ac))
		}
	}
}

func ownSpecKey(span string) string {
	if !strings.HasSuffix(span, ".spec.luau") {
		return ""
	}
	if rest, ok := strings.CutPrefix(span, "acceptance/"); ok {
		return rest
	}
	if !strings.Contains(span, "/") {
		return span
	}
	return ""
}

func extractItCases(src string) map[string]bool {
	out := make(map[string]bool)
	pos := 0
	for pos < len(src) {
		loc := itCallRe.FindStringIndex(src[pos:])
		if loc == nil {
			break
		}
		j := pos + loc[1]
		var b strings.Builder
		closed := false
		for j < len(src) {
			ch := src[j]
			if ch == '\\' && j+1 < len(src) {
				nxt := src[j+1]
				switch nxt {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				default:
					b.WriteByte(nxt)
				}
				j += 2
			} else if ch == '"' {
				closed = true
				j++
				break
			} else {
				b.WriteByte(ch)
				j++
			}
		}
		if closed {
			out[b.String()] = true
		}
		if j <= pos {
			pos++
		} else {
			pos = j
		}
	}
	return out
}

func checkB(lines []string, acceptance map[string]string, out *[]string) {
	caseCache := make(map[string]map[string]bool)
	casesOf := func(key string) map[string]bool {
		if c, ok := caseCache[key]; ok {
			return c
		}
		c := extractItCases(acceptance[key])
		caseCache[key] = c
		return c
	}
	type specRef struct{ span, key string }
	for _, line := range lines {
		m := listItemRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		entry := m[1]
		sep := strings.Index(entry, " :: ")
		if sep < 0 {
			continue
		}
		before := entry[:sep]
		after := entry[sep+4:]
		lastArrow := -1
		for _, arrow := range []string{" -> ", " → "} {
			if idx := strings.LastIndex(after, arrow); idx > lastArrow {
				lastArrow = idx
			}
		}
		caseText := strings.TrimSpace(after)
		if lastArrow >= 0 {
			caseText = strings.TrimSpace(after[:lastArrow])
		}
		existing := make([]specRef, 0)
		missingCount := 0
		for _, sm := range backtickSpanRe.FindAllStringSubmatch(before, -1) {
			span := sm[1]
			key := ownSpecKey(span)
			if key == "" {
				continue
			}
			if _, ok := acceptance[key]; !ok {
				missingCount++
				*out = append(*out, fmt.Sprintf("(b) Test plan: %s is not in the ticket's acceptance/ folder", span))
			} else {
				existing = append(existing, specRef{span: span, key: key})
			}
		}
		if missingCount == 0 && len(existing) > 0 && caseText != "" {
			for _, rawPart := range strings.Split(caseText, ";") {
				part := strings.TrimSpace(rawPart)
				if part == "" {
					continue
				}
				matched := false
				for _, spec := range existing {
					if casesOf(spec.key)[part] {
						matched = true
						break
					}
				}
				if !matched {
					*out = append(*out, fmt.Sprintf(`(b) Test plan: %s has no case "%s"`, existing[0].span, part))
				}
			}
		}
	}
}

func guardLines(doc string) ([]string, string) {
	out := make([]string, 0)
	level := 0
	sections := 0
	done := false
	fenced := false
	for _, line := range strings.Split(doc, "\n") {
		fence := isFence(line)
		if fence {
			fenced = !fenced
		}
		m := headingLineRe.FindStringSubmatch(line)
		if !fenced && m != nil && strings.ToLower(strings.TrimSpace(m[2])) == "regression guard" {
			sections++
		}
		if level == 0 {
			if !fenced && m != nil && strings.ToLower(strings.TrimSpace(m[2])) == "regression guard" {
				level = len(m[1])
			}
		} else {
			if !fenced && !fence && m != nil && len(m[1]) <= level {
				done = true
			}
			if !done {
				out = append(out, line)
			}
		}
	}
	if level == 0 {
		return nil, "has no Regression guard section"
	}
	if sections > 1 {
		return nil, fmt.Sprintf("Regression guard appears %d times", sections)
	}
	return out, ""
}

func overridesEntryOf(line string) (string, bool) {
	plain := strings.TrimSpace(line)
	if m := listItemRe.FindStringSubmatch(plain); m != nil {
		plain = m[1]
	}
	plain = strings.ReplaceAll(plain, "**", "")
	plain = strings.ReplaceAll(plain, "__", "")
	if m := overridesLineRe.FindStringSubmatch(plain); m != nil {
		return m[1], true
	}
	return "", false
}

func indentOf(line string) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return n
}

func entrySubLines(lines []string, at int) []string {
	out := make([]string, 0)
	entryLine := lines[at]
	entryIsList := listItemRe.MatchString(entryLine)
	for i := at + 1; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			break
		}
		if entryIsList {
			if indentOf(line) > indentOf(entryLine) {
				out = append(out, line)
			} else {
				break
			}
		} else if listLineRe.MatchString(line) || indentOf(line) > 0 {
			out = append(out, line)
		} else {
			break
		}
	}
	return out
}

// OverridesOf reads the Regression guard Overrides: entry from doc matching light.overridesOf.
func OverridesOf(doc string) Overrides {
	lines, secProblem := guardLines(doc)
	if secProblem != "" {
		return Overrides{OK: false, Problem: secProblem}
	}
	entries := 0
	value := ""
	at := -1
	for i, line := range lines {
		if v, ok := overridesEntryOf(line); ok {
			entries++
			value = v
			at = i
		}
	}
	if entries == 0 {
		return Overrides{OK: false, Problem: "no Overrides: line"}
	}
	if entries > 1 {
		return Overrides{OK: false, Problem: fmt.Sprintf("Overrides: appears %d times", entries)}
	}
	subs := entrySubLines(lines, at)
	effective := value
	if value == "" && len(subs) > 0 {
		effective = strings.Join(subs, "\n")
	}
	paths := make([]string, 0)
	for _, sm := range backtickSpanRe.FindAllStringSubmatch(effective, -1) {
		span := sm[1]
		if !strings.ContainsAny(span, " \t\r\n") && strings.Contains(span, "tests/acceptance/") {
			paths = append(paths, trailingLineNumRe.ReplaceAllString(span, ""))
		}
	}
	rest := backtickAnySpanRe.ReplaceAllStringFunc(effective, func(full string) string {
		span := full[1 : len(full)-1]
		if strings.Contains(span, "/") || strings.ContainsAny(span, " \t\r\n") {
			return ""
		}
		return full
	})
	bare := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
	isNone := bare == "none" || strings.HasPrefix(bare, "none (")
	return Overrides{
		OK:       true,
		None:     isNone,
		Template: strings.Contains(effective, "<promoted specs"),
		Paths:    paths,
		Rest:     rest,
	}
}

func pathExists(p, home string, basePaths, pending []string) bool {
	candidates := []string{p}
	if home != "" && home != "." && !strings.HasPrefix(p, home+"/") {
		candidates = append(candidates, home+"/"+p)
	}
	isPrefix := strings.HasSuffix(p, "/")
	for _, list := range [][]string{basePaths, pending} {
		for _, entry := range list {
			for _, cand := range candidates {
				if isPrefix {
					if strings.HasPrefix(entry, cand) {
						return true
					}
				} else if entry == cand {
					return true
				}
			}
		}
	}
	return false
}

func checkC(input Input, out *[]string) {
	ov := OverridesOf(input.Doc)
	if !ov.OK {
		*out = append(*out, "(c) Regression guard: "+ov.Problem)
		return
	}
	if ov.Template {
		*out = append(*out, "(c) Regression guard: `Overrides:` still holds the template text `<promoted specs`")
		return
	}
	if ov.None {
		return
	}
	for _, p := range ov.Paths {
		if !pathExists(p, input.Home, input.BasePaths, input.Pending) {
			*out = append(*out, fmt.Sprintf("(c) Regression guard: Overrides names %s, which does not exist at the base", p))
		}
	}
	hasChore := choreIDWordRe.MatchString(ov.Rest)
	isChore := frontField(input.Doc, "type") == "chore"
	hasThisChore := isChore && thisChoreWordRe.MatchString(strings.ToLower(ov.Rest))
	if !hasChore && !hasThisChore {
		*out = append(*out, "(c) Regression guard: Overrides names no chore id")
	}
}

// StatesOf extracts distinct experiment state words from an E<n> entry's first parenthesis outside backticks.
func StatesOf(entry string) []string {
	firstLine := entry
	if nl := strings.IndexByte(entry, '\n'); nl >= 0 {
		firstLine = entry[:nl]
	}
	outside := backtickAnySpanRe.ReplaceAllString(firstLine, "")
	open := strings.IndexByte(outside, '(')
	if open < 0 {
		return nil
	}
	close := strings.IndexByte(outside[open+1:], ')')
	if close < 0 {
		return nil
	}
	paren := outside[open+1 : open+1+close]
	out := make([]string, 0)
	seen := make(map[string]bool)
	for _, rawPart := range strings.FieldsFunc(paren, func(r rune) bool { return r == ',' || r == ':' }) {
		low := strings.ToLower(strings.TrimSpace(rawPart))
		st := ""
		switch {
		case low == "not run":
			st = "not run"
		case low == "read":
			st = "read"
		case low == "reasoned":
			st = "reasoned"
		case low == "phase 1" || strings.HasSuffix(low, " phase 1"):
			st = "Phase 1"
		case low == "run" || strings.HasPrefix(low, "run "):
			st = "run"
		}
		if st != "" && !seen[st] {
			seen[st] = true
			out = append(out, st)
		}
	}
	return out
}

// CommandPasses reports whether a backticked command span is bounded or exempt for check (d).
func CommandPasses(span string, homes []string) bool {
	s := strings.TrimSpace(span)
	if znRunBoundedRe.MatchString(s) {
		return true
	}
	if (strings.HasPrefix(s, "./zn ") || strings.HasPrefix(s, "zn ")) && !znRunPrefixRe.MatchString(s) {
		return true
	}
	if strings.HasSuffix(s, "check.sh") {
		return true
	}
	if m := luneRunTargetRe.FindStringSubmatch(s); m != nil {
		return boundcmd.IsTooling(m[1], homes)
	}
	return false
}

func checkD(lines []string, homes []string, out *[]string) {
	type expEntry struct {
		id    string
		lines []string
	}
	entries := make([]*expEntry, 0)
	var current *expEntry
	for _, line := range lines {
		if headingLineRe.MatchString(line) {
			current = nil
			continue
		}
		eid := ""
		if m := expBoldRe.FindStringSubmatch(line); m != nil {
			eid = m[1]
		} else if m := expPlainRe.FindStringSubmatch(line); m != nil {
			eid = m[1]
		}
		if eid != "" {
			current = &expEntry{id: eid, lines: []string{line}}
			entries = append(entries, current)
		} else if current != nil {
			current.lines = append(current.lines, line)
		}
	}
	for _, entry := range entries {
		states := StatesOf(entry.lines[0])
		if len(states) == 0 {
			*out = append(*out, fmt.Sprintf("(d) %s: no state, open it with (run), (not run), (read), (reasoned) or (Phase 1)", entry.id))
		} else if len(states) > 1 {
			*out = append(*out, fmt.Sprintf("(d) %s: states %s, open it with (run), (not run), (read), (reasoned) or (Phase 1)", entry.id, strings.Join(states, " and ")))
		} else if states[0] == "run" {
			full := strings.Join(entry.lines, "\n")
			passes := false
			for _, sm := range backtickSpanRe.FindAllStringSubmatch(full, -1) {
				if CommandPasses(sm[1], homes) {
					passes = true
					break
				}
			}
			if !passes {
				*out = append(*out, fmt.Sprintf("(d) %s: run, but no backticked command that is bounded or exempt", entry.id))
			}
		}
	}
}

// HasEasyShortNote reports whether doc contains a "### Short note" subheading under "## Design" outside fenced code blocks.
func HasEasyShortNote(doc string) bool {
	inDesign := false
	fenced := false
	for _, line := range strings.Split(doc, "\n") {
		if isFence(line) {
			fenced = !fenced
		}
		if fenced {
			continue
		}
		if m := headingLineRe.FindStringSubmatch(line); m != nil {
			h := len(m[1])
			title := strings.ToLower(strings.TrimSpace(m[2]))
			if h == 2 {
				inDesign = title == "design"
			}
			if inDesign && h > 2 && title == "short note" {
				return true
			}
		}
	}
	return false
}

// Problems runs design lint checks (a)-(d) on input and returns all problem lines in order.
func Problems(input Input) []string {
	out := make([]string, 0)
	sec := extractSections(input.Doc)
	easyNote := frontField(input.Doc, "risk") == "easy" && HasEasyShortNote(input.Doc)

	acLines := sec.checked
	if acLines == nil {
		acLines = sec.acTop
	}
	checkA(acLines, input.CheckSh, &out)
	if !easyNote {
		checkB(sec.plan, input.Acceptance, &out)
	}
	checkC(input, &out)
	if !easyNote {
		checkD(sec.unknowns, input.Homes, &out)
	}
	st := briefs.ReadSteelman(input.Doc)
	for _, p := range st.Problems {
		out = append(out, "Steelman: "+p)
	}
	risk := frontField(input.Doc, "risk")
	if risk == "" {
		risk = "normal"
	}
	if risk != "easy" && st.Simpler == "" {
		out = append(out, fmt.Sprintf(`Steelman: a %s design needs a "Simpler:" line under "## Steelman": the simpler architecture you would choose if the project were your own (z-design step 3)`, risk))
	}
	av := briefs.ReadAvoid(input.Doc)
	for _, p := range av.Problems {
		out = append(out, "Avoid: "+p)
	}
	explicitApp := frontField(input.Doc, "approval")
	issueType := frontField(input.Doc, "type")
	newMode, appErr := trackerfmt.ResolveApprovalMode(explicitApp, risk, issueType, input.PreCodeOff)
	if appErr != nil {
		out = append(out, "approval: "+appErr.Error())
	} else {
		if input.OriginApproval != "" {
			if p := trackerfmt.ApprovalDowngradeProblem(input.ID, input.OriginApproval, newMode, input.Doc); p != "" {
				out = append(out, p)
			}
		}
		if len(input.DesignReviews) > 0 {
			raises, prob := trackerfmt.ApprovalRaisedBy(input.DesignReviews, map[string]string{input.ID: newMode})
			if prob != "" {
				out = append(out, prob)
			} else if raised, ok := raises[input.ID]; ok {
				out = append(out, fmt.Sprintf("%s: design review raised Approval: %s; raise approval: %s in frontmatter before preparing", input.ID, raised, raised))
			}
		}
	}
	return out
}

func readTreeFiles(dir string) map[string]string {
	out := make(map[string]string)
	if !guardutil.IsDir(dir) {
		return out
	}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return nil
		}
		if raw, ferr := os.ReadFile(p); ferr == nil {
			out[filepath.ToSlash(rel)] = string(raw)
		}
		return nil
	})
	return out
}

func listTreePaths(dir string) []string {
	out := make([]string, 0)
	if !guardutil.IsDir(dir) {
		return out
	}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if rel, rerr := filepath.Rel(dir, p); rerr == nil {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

type sharedContext struct {
	ctx        context.Context
	dir        string
	env        []string
	tracker    *store.Tracker
	homes      []string
	basePaths  []string
	pending    []string
	preCodeOff bool
}

func loadShared(ctx context.Context, dir string, env []string, tracker *store.Tracker) (*sharedContext, string, error) {
	reg := tracker.Registry
	homes := make([]string, 0, len(reg.Projects))
	for _, p := range reg.Projects {
		homes = append(homes, p.Home)
	}
	accRoots := reg.AcceptanceRoots()
	lsOut, lsErr, lsCode, gerr := cli.GitRun(ctx, dir, env, "ls-tree", "-r", "--name-only", "origin/main")
	if gerr != nil || lsCode != 0 {
		msg := strings.TrimSpace(lsErr)
		if msg == "" {
			msg = "git ls-tree origin/main failed"
		}
		return nil, msg, fmt.Errorf("%s", msg)
	}
	basePaths := make([]string, 0)
	for _, line := range strings.Split(lsOut, "\n") {
		if line == "" {
			continue
		}
		for _, r := range accRoots {
			if strings.HasPrefix(line, r+"/") {
				basePaths = append(basePaths, line)
				break
			}
		}
	}
	pending := make([]string, 0)
	allIssues, err := tracker.All(store.KindIssue)
	if err != nil {
		return nil, "", err
	}
	for _, other := range allIssues {
		if other.State != store.StateDone {
			accDir := filepath.Join(dir, filepath.FromSlash(other.Dir), "acceptance")
			if guardutil.IsDir(accDir) {
				promoted := reg.PromotedDir(other.Root, other.ID)
				for _, rel := range listTreePaths(accDir) {
					pending = append(pending, promoted+"/"+rel)
				}
			}
		}
	}
	preCodeOff := false
	if v := cli.EnvLookup(env, "ZN_PRE_CODE_APPROVAL"); v != "" {
		preCodeOff = strings.EqualFold(v, "off") || v == "0" || strings.EqualFold(v, "false")
	} else {
		sf, _ := host.ReadOriginSettings(ctx, dir, env)
		preCodeOff = sf.PreCodeApproval == host.SwitchOff
	}
	return &sharedContext{
		ctx:        ctx,
		dir:        dir,
		env:        env,
		tracker:    tracker,
		homes:      homes,
		basePaths:  basePaths,
		pending:    pending,
		preCodeOff: preCodeOff,
	}, "", nil
}

func readDesignReviews(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "design-review-") || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		if raw, rerr := os.ReadFile(filepath.Join(dir, e.Name())); rerr == nil {
			out = append(out, string(raw))
		}
	}
	return out
}

func buildInput(dir string, sc *sharedContext, it *store.Item) Input {
	doc := ""
	if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(it.Doc))); rerr == nil {
		doc = string(raw)
	}
	checkSh := ""
	if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(it.Dir), "check.sh")); rerr == nil {
		checkSh = string(raw)
	}
	originApproval := ""
	if orig, _, code, gerr := cli.GitRun(sc.ctx, sc.dir, sc.env, "show", "origin/main:"+it.Doc); gerr == nil && code == 0 {
		ofm := cli.LenientFront(orig)
		if ofm["approval"] != "" || ofm["design"] == "ready" || ofm["risk"] != "" {
			if m, merr := trackerfmt.ResolveApprovalMode(ofm["approval"], ofm["risk"], ofm["type"], sc.preCodeOff); merr == nil {
				originApproval = m
			}
		}
	}
	return Input{
		ID:             it.ID,
		Doc:            doc,
		CheckSh:        checkSh,
		Acceptance:     readTreeFiles(filepath.Join(dir, filepath.FromSlash(it.Dir), "acceptance")),
		BasePaths:      sc.basePaths,
		Pending:        sc.pending,
		Home:           sc.tracker.Registry.HomeOf(it.Doc),
		Homes:          sc.homes,
		OriginApproval: originApproval,
		PreCodeOff:     sc.preCodeOff,
		DesignReviews:  readDesignReviews(filepath.Join(dir, filepath.FromSlash(it.Dir))),
	}
}

// Refusal returns "" for a raft or clean issue, or the formatted check-design refusal lines for status prepared.
func Refusal(ctx context.Context, env guardutil.Env, item *store.Item) (string, error) {
	env = env.Normalized()
	if item == nil || item.Kind == store.KindRaft {
		return "", nil
	}
	tracker, err := store.OpenTracker(env.RepoRoot)
	if err != nil {
		return "", err
	}
	sc, _, err := loadShared(ctx, env.RepoRoot, env.Environ, tracker)
	if err != nil {
		return "", err
	}
	return refusalOf(buildInput(env.RepoRoot, sc, item)), nil
}

// RefusalAt is Refusal of item as viewDir holds it (a staged item, f0618): the item's own files are read from
// viewDir, everything else (origin's paths, the pending acceptance of other items) from env's checkout.
func RefusalAt(ctx context.Context, env guardutil.Env, viewDir string, item *store.Item) (string, error) {
	env = env.Normalized()
	if item == nil || item.Kind == store.KindRaft {
		return "", nil
	}
	tracker, err := store.OpenTracker(env.RepoRoot)
	if err != nil {
		return "", err
	}
	sc, _, err := loadShared(ctx, env.RepoRoot, env.Environ, tracker)
	if err != nil {
		return "", err
	}
	return refusalOf(buildInput(viewDir, sc, item)), nil
}

func refusalOf(in Input) string {
	probs := Problems(in)
	if len(probs) == 0 {
		return ""
	}
	return strings.Join(probs, "\n") + fmt.Sprintf("\nfix them, or run ./zn check-design %s to see them again", in.ID)
}

// Run executes `./zn check-design <id|R-id>` and returns its exit code (0 clean, 1 problems/usage, 2 git error).
func Run(ctx context.Context, pos []string, _ map[string][]string, opts query.Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	if len(pos) == 0 || pos[0] == "" {
		fmt.Fprintln(stderr, "usage: ./zn check-design <id|R-id>")
		return 1
	}
	id := pos[0]
	tracker, err := store.OpenTracker(dir)
	if err != nil {
		fmt.Fprintf(stderr, "tracker check-design: %s\n", err.Error())
		return 1
	}
	item, err := tracker.Get(id)
	if err != nil {
		fmt.Fprintf(stderr, "tracker check-design: %s\n", err.Error())
		return 1
	}

	sc, gitMsg, err := loadShared(ctx, dir, opts.Env, tracker)
	if err != nil {
		if gitMsg != "" {
			fmt.Fprintln(stderr, gitMsg)
			return 2
		}
		fmt.Fprintf(stderr, "tracker check-design: %s\n", err.Error())
		return 1
	}

	if item.Kind == store.KindIssue {
		itemDir := dir
		staged, serr := stagedItem(ctx, dir, opts.Env, id, tracker)
		if serr != nil {
			fmt.Fprintf(stderr, "tracker check-design: %s\n", serr.Error())
			return 1
		}
		if staged != nil {
			itemDir, item = staged.dir, staged.item
		}
		probs := Problems(buildInput(itemDir, sc, item))
		if len(probs) > 0 {
			fmt.Fprintln(stdout, strings.Join(probs, "\n"))
			return 1
		}
		return 0
	}

	members := make([]store.Item, 0)
	seen := make(map[string]bool)
	if raw, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(item.Doc))); rerr == nil {
		fm := cli.LenientFront(string(raw))
		for _, mid := range frontmatter.IDList(fm["issues"]) {
			if !seen[mid] {
				seen[mid] = true
				m, merr := tracker.Get(mid)
				if merr != nil {
					fmt.Fprintf(stderr, "tracker check-design: %s\n", merr.Error())
					return 1
				}
				members = append(members, *m)
			}
		}
	}
	mList, err := tracker.Members(item.ID)
	if err != nil {
		fmt.Fprintf(stderr, "tracker check-design: %s\n", err.Error())
		return 1
	}
	for _, m := range mList {
		if !seen[m.ID] {
			seen[m.ID] = true
			members = append(members, m)
		}
	}
	out := make([]string, 0)
	currentModes := make(map[string]string, len(members))
	for i := range members {
		m := &members[i]
		in := buildInput(dir, sc, m)
		for _, p := range Problems(in) {
			out = append(out, fmt.Sprintf("%s: %s", m.ID, p))
		}
		if mode, merr := trackerfmt.ResolveApprovalMode(frontField(in.Doc, "approval"), frontField(in.Doc, "risk"), frontField(in.Doc, "type"), sc.preCodeOff); merr == nil {
			currentModes[m.ID] = mode
		}
	}
	if raftReviews := readDesignReviews(filepath.Join(dir, filepath.FromSlash(item.Dir))); len(raftReviews) > 0 && len(currentModes) > 0 {
		raises, prob := trackerfmt.ApprovalRaisedBy(raftReviews, currentModes)
		if prob != "" {
			out = append(out, fmt.Sprintf("%s: %s", item.ID, prob))
		} else {
			for _, mid := range guardutil.SortedKeys(raises) {
				raised := raises[mid]
				out = append(out, fmt.Sprintf("%s: coherence design review raised %s Approval: %s; raise approval: %s in %s's frontmatter before preparing", item.ID, mid, raised, raised, mid))
			}
		}
	}
	if len(out) > 0 {
		fmt.Fprintln(stdout, strings.Join(out, "\n"))
		return 1
	}
	return 0
}

type stagedHit struct {
	dir  string
	item *store.Item
}

// StagedItem returns issue id's open stage directory and item metadata, or ("", nil, nil) when id has no stage.
func StagedItem(ctx context.Context, dir string, env []string, id string, tracker *store.Tracker) (string, *store.Item, error) {
	hit, err := stagedItem(ctx, dir, env, id, tracker)
	if err != nil || hit == nil {
		return "", nil, err
	}
	return hit.dir, hit.item, nil
}

// stagedItem is issue id as its open stage holds it (f0618): the stage ZN_STAGE_DIR names (refused when it is another
// item's), else <main>/.cache/plumbing/<id>/; nil when id has none.
func stagedItem(ctx context.Context, dir string, env []string, id string, tracker *store.Tracker) (*stagedHit, error) {
	stageDir := cli.EnvLookup(env, plumbing.StageDirEnv)
	if stageDir != "" {
		if _, err := plumbing.StageOf(stageDir, id); err != nil {
			return nil, err
		}
	} else {
		main, err := cli.MainRoot(ctx, dir, env)
		if in, ierr := cli.InMainCheckout(ctx, dir, env); err != nil || ierr != nil || !in {
			return nil, nil // a worktree's command reads its own checkout
		}
		_, found, ok, ferr := plumbing.FindStage(main, id)
		if ferr != nil {
			return nil, ferr
		}
		if !ok {
			return nil, nil
		}
		stageDir = found
	}
	item, err := store.NewTracker(stageDir, tracker.Registry).Get(id)
	if err != nil {
		return nil, err
	}
	return &stagedHit{dir: stageDir, item: item}, nil
}
