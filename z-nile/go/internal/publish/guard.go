// Package publish enforces tracker-only publish guards and runs the origin/main CAS push/retry loop.
package publish

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/approvalrules"
	"znile/internal/escalation"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/questions"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/tributaryplan"
)

// CounterFile and publisher default constants.
const (
	CounterFile          = ".trackers/next"
	DefaultMaxTries      = 5
	DefaultRemote        = "origin"
	DefaultBranch        = "main"
	DefaultBrokerTimeout = 600 * time.Second
	// Tombstone is what a move of the counter leaves at its old place, so an engine from before the move refuses to number.
	Tombstone = "moved to .trackers/next (c0489): this file never parses, so a tracker engine from before the move refuses to number\n"
)

// LegacyCounters returns the places the counter had before .trackers/next, newest first.
func LegacyCounters() []string { return []string{"z-nile/next", "tracker/next"} }

// Change describes one file write or whole-directory move entry in a tracker publish.
type Change struct {
	Path    string
	Content string
	Mode    string
	From    string
	Delete  bool
}

// Snapshot is the read-only view of origin/main at Base passed to a BuildFunc.
type Snapshot struct {
	Base    string
	Roots   []string
	Counter string
	Paths   []string
	Read    func(path string) (string, bool, error)
}

// BuildFunc constructs the set of tracker changes to publish on top of snap.
type BuildFunc func(snap Snapshot) ([]Change, error)

// GuardOptions supplies optional domain validators for metadata files and custom moved-doc edits.
type GuardOptions struct {
	ValidateProvenance func(path, id, existing string, hasExisting bool, content string, active bool) error
	ValidateSpend      func(path, id, existing string, hasExisting bool, content string) error
	ValidateRework     func(path, id, existing string, hasExisting bool, content string, active bool) (stage string, err error)
	ValidateReworkDoc  func(path, id, stage, existing, content string) error
	ValidateMovedDoc   func(change Change, old string, all []Change, onOrigin map[string]string, read func(string) (string, bool, error)) (handled bool, err error)
	// ValidateDocEdit decides an edit to an existing item document that is not a rework's, when its caller allows
	// one more edit than a status: line (unfold from a dead raft clears raft:); handled false leaves it to the rule
	// for every other edit (R0340 final-review-001 F2).
	ValidateDocEdit func(path, id, existing, content string) (handled bool, err error)
	// ValidateIdeaDoc decides an owner idea edit or re-challenge on an open backlog issue document (fails closed when nil).
	ValidateIdeaDoc func(path, id, existing, content string) (handled bool, err error)
	// ValidateOpenRule decides a single added Ruled (user, YYYY-MM-DD): line on an open backlog issue document (fails closed when nil).
	ValidateOpenRule func(path, id, existing, content string) (handled bool, err error)
	// ValidatePlan validates a write to <root>/plans/<tributary>.toml (fails closed when nil).
	ValidatePlan func(path, root, tributary, existing string, hasExisting bool, content string) error
	// AllowDelete authorizes removing an existing item file in one publish (fails closed when nil).
	AllowDelete func(path string) bool
	// AllowDoneRaft authorizes moving an emptied active raft to done/ in one publish (fails closed when nil).
	AllowDoneRaft func(src, dst string) bool
	// ValidateApprovalRules validates a write to <root>/approval-rules.toml (fails closed when nil).
	ValidateApprovalRules func(path, root, existing string, hasExisting bool, content string) error
	// ValidateConsent validates a write to .trackers/z-nile/model-consent.md (fails closed when nil).
	ValidateConsent func(path, existing string, hasExisting bool, content string) error
	// Escalation enables c0250's role-based escalation.md, document, coherence review, and emptied-raft publish rules.
	Escalation bool
}

var (
	closedStampRe   = regexp.MustCompile(`^closed-[A-Za-z]+-[A-Za-z]+-[A-Za-z]+$`)
	counterNumRe    = regexp.MustCompile(`^[1-9][0-9]*$`)
	counterPhraseRe = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	relSegRe        = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	stopIntRe       = regexp.MustCompile(`^[0-9]+$`)
	stopSHARe       = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func splitNonLegacyRoot(p string) (root, under string, ok bool) {
	if strings.HasPrefix(p, ".trackers/") {
		rest := strings.TrimPrefix(p, ".trackers/")
		slash := strings.IndexByte(rest, '/')
		if slash <= 0 || slash == len(rest)-1 {
			return "", "", false
		}
		cand := ".trackers/" + rest[:slash]
		if !projects.ShapeOK(cand) || cand == projects.Legacy {
			return "", "", false
		}
		return cand, rest[slash+1:], true
	}
	idx := strings.Index(p, "/.tracker/")
	if idx > 0 && idx+len("/.tracker/") < len(p) {
		cand := p[:idx+len("/.tracker")]
		if !projects.ShapeOK(cand) || cand == projects.Legacy {
			return "", "", false
		}
		return cand, p[idx+len("/.tracker/"):], true
	}
	return "", "", false
}

// ItemPath parses a tracker item file path into (id, relative path, project root, ok).
func ItemPath(p string) (id, rel, root string, ok bool) {
	if p == "" || strings.HasPrefix(p, "/") {
		return "", "", "", false
	}
	r, under, rok := splitNonLegacyRoot(p)
	if !rok {
		return "", "", "", false
	}
	slash := strings.IndexByte(under, '/')
	if slash <= 0 || slash == len(under)-1 {
		return "", "", "", false
	}
	kind := under[:slash]
	rest := under[slash+1:]
	if kind != "issues" && kind != "rafts" {
		return "", "", "", false
	}
	stripped := rest
	if strings.HasPrefix(rest, "active/") {
		stripped = strings.TrimPrefix(rest, "active/")
	} else if strings.HasPrefix(rest, "done/") {
		stripped = strings.TrimPrefix(rest, "done/")
	} else if kind == "rafts" && strings.HasPrefix(rest, "retired/") {
		stripped = strings.TrimPrefix(rest, "retired/")
	}
	idSlash := strings.IndexByte(stripped, '/')
	if idSlash <= 0 || idSlash == len(stripped)-1 {
		return "", "", "", false
	}
	candID := stripped[:idSlash]
	candRel := stripped[idSlash+1:]
	if kind == "issues" && !store.IsIssueID(candID) {
		return "", "", "", false
	}
	if kind == "rafts" && !store.IsRaftID(candID) {
		return "", "", "", false
	}
	for _, seg := range strings.Split(candRel, "/") {
		if seg == "" || seg == "." || seg == ".." || !relSegRe.MatchString(seg) {
			return "", "", "", false
		}
	}
	return candID, candRel, r, true
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

func approvalRulesRoot(p string, roots []string) (string, bool) {
	for _, root := range roots {
		if p == root+"/"+approvalrules.FileName {
			return root, true
		}
	}
	return "", false
}

// Allowed reports whether p is an allowed tracker publish path under roots or the live counter.
func Allowed(p string, roots []string, counter string) bool {
	if counter == "" {
		counter = CounterFile
	}
	if p == counter {
		return true
	}
	if p == CounterFile || containsStr(LegacyCounters(), p) {
		return false
	}
	if strings.Contains(p, "..") || strings.HasPrefix(p, "/") {
		return false
	}
	if _, _, ok := tributaryplan.ParsePlanPath(p, roots); ok {
		return true
	}
	if _, ok := approvalRulesRoot(p, roots); ok {
		return true
	}
	if p == trackerfmt.ConsentFile && containsStr(roots, ".trackers/z-nile") {
		return true
	}
	id, rel, root, ok := ItemPath(p)
	if !ok || !containsStr(roots, root) {
		return false
	}
	if strings.Contains(rel, "/") {
		return false
	}
	if rel == id+".md" || rel == "check.sh" || rel == "provenance.md" || rel == "questions.md" {
		return true
	}
	return store.IsIssueID(id) && (rel == "spend.md" || rel == "approval.md" || rel == "rework.md")
}

func itemDir(path, rel string) string {
	return path[:len(path)-len(rel)-1]
}

func rootOfDir(dir string) string {
	for _, marker := range []string{"/issues/", "/rafts/"} {
		idx := strings.LastIndex(dir, marker)
		if idx <= 0 {
			continue
		}
		tail := dir[idx+len(marker):]
		if tail == "" {
			continue
		}
		parts := strings.Split(tail, "/")
		if len(parts) == 1 || len(parts) == 2 {
			valid := true
			for _, part := range parts {
				if part == "" {
					valid = false
					break
				}
			}
			if valid {
				return dir[:idx]
			}
		}
	}
	return ""
}

func isBeforePathChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
}

func isAfterIDChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func matchItemAt(s, kind string) (id string, stop int, ok bool) {
	for _, state := range []string{"active/", "done/", ""} {
		if !strings.HasPrefix(s, state) {
			continue
		}
		rest := s[len(state):]
		if len(rest) < 5 {
			continue
		}
		cand := rest[:5]
		var valid bool
		if kind == "issues" {
			valid = store.IsIssueID(cand)
		} else {
			valid = store.IsRaftID(cand)
		}
		if !valid {
			continue
		}
		end := len(state) + 5
		if end < len(s) && isAfterIDChar(s[end]) {
			continue
		}
		return cand, end, true
	}
	return "", 0, false
}

// RewriteCheckPaths rewrites moved item directory paths inside check.sh text on segment boundaries.
func RewriteCheckPaths(text string, dirs map[string]string) string {
	rootSet := make(map[string]bool)
	var roots []string
	for _, d := range dirs {
		r := rootOfDir(d)
		if r != "" && !rootSet[r] {
			rootSet[r] = true
			roots = append(roots, r)
		}
	}
	if len(roots) == 0 {
		return text
	}
	sort.Strings(roots)

	var out strings.Builder
	pos := 0
	for {
		bestS := -1
		bestRoot := ""
		for _, r := range roots {
			needle := r + "/"
			from := pos
			for {
				rel := strings.Index(text[from:], needle)
				if rel < 0 {
					break
				}
				s := from + rel
				if s == 0 || !isBeforePathChar(text[s-1]) {
					if bestS < 0 || s < bestS {
						bestS = s
						bestRoot = r
					}
					break
				}
				from = s + 1
			}
		}
		if bestS < 0 {
			break
		}
		after := bestS + len(bestRoot) + 1
		var kind string
		switch {
		case strings.HasPrefix(text[after:], "issues/"):
			kind = "issues"
		case strings.HasPrefix(text[after:], "rafts/"):
			kind = "rafts"
		}
		var (
			id   string
			stop int
			ok   bool
		)
		if kind != "" {
			id, stop, ok = matchItemAt(text[after+len(kind)+1:], kind)
		}
		target := ""
		if ok {
			target = dirs[id]
		}
		if ok && target != "" && rootOfDir(target) == bestRoot {
			out.WriteString(text[pos:bestS])
			out.WriteString(target)
			pos = after + len(kind) + 1 + stop
		} else {
			out.WriteString(text[pos : bestS+1])
			pos = bestS + 1
		}
	}
	out.WriteString(text[pos:])
	return out.String()
}

// Counters holds the parsed issue and raft counter values from .trackers/next or a legacy counter file.
type Counters struct {
	Issue int
	Raft  int
}

func parseCounterLine(line, name string) (int, bool) {
	fields := strings.Split(line, " ")
	if len(fields) != 3 || fields[0] != name {
		return 0, false
	}
	if !counterNumRe.MatchString(fields[1]) || !counterPhraseRe.MatchString(fields[2]) {
		return 0, false
	}
	n, err := strconv.Atoi(fields[1])
	if err != nil || n < 1 || n > 10000 {
		return 0, false
	}
	return n, true
}

// ParseCounters parses a two-line counter file ("issue <n> <phrase>\nraft <n> <phrase>").
func ParseCounters(text string) (Counters, bool) {
	if strings.Contains(text, "\r") {
		return Counters{}, false
	}
	body := strings.TrimSuffix(text, "\n")
	lines := strings.Split(body, "\n")
	if len(lines) != 2 {
		return Counters{}, false
	}
	issue, okI := parseCounterLine(lines[0], "issue")
	raft, okR := parseCounterLine(lines[1], "raft")
	if !okI || !okR {
		return Counters{}, false
	}
	return Counters{Issue: issue, Raft: raft}, true
}

func parseCounters(text string) (Counters, bool) {
	return ParseCounters(text)
}

// ValidateCounterRaise validates counter syntax and ensures published counters never decrease.
func ValidateCounterRaise(existing string, hasExisting bool, content string) error {
	next, ok := ParseCounters(content)
	if !ok {
		return errors.New("counter is not two valid lines (issue <n> <phrase>, raft <n> <phrase>)")
	}
	if !hasExisting {
		return nil
	}
	prev, ok := ParseCounters(existing)
	if !ok {
		return errors.New("counter on origin/main does not parse; fix it by pull request")
	}
	if next.Issue < prev.Issue || next.Raft < prev.Raft {
		return errors.New("a published counter may only go up")
	}
	return nil
}

func isClosedFront(fm *frontmatter.Document) bool {
	if st, ok := fm.Get("status"); ok && (st == "closed" || strings.HasPrefix(st, "closed-")) {
		return true
	}
	_, hasWontDo := fm.Get("wont_do")
	return hasWontDo
}

func isClosedDoc(text string) bool {
	fm, err := frontmatter.Parse(text)
	if err != nil {
		return false
	}
	return isClosedFront(fm)
}

func withoutStatus(text string) (string, bool) {
	fm, err := frontmatter.Parse(text)
	if err != nil {
		return "", false
	}
	fm.Delete("status")
	return fm.Format(), true
}

func validateClose(existing, content string) error {
	bf, err := frontmatter.Parse(existing)
	if err != nil {
		return errors.New("the document has no valid frontmatter")
	}
	if isClosedFront(bf) {
		return errors.New("the document is already closed or carries wont_do:")
	}
	af, err := frontmatter.Parse(content)
	if err != nil {
		return errors.New("the closed document has no valid frontmatter")
	}
	stamp, ok := af.Get("status")
	if !ok || !closedStampRe.MatchString(stamp) {
		return errors.New("a close stamps status: closed-<three words>")
	}
	reason, ok := af.Get("wont_do")
	if !ok || strings.TrimSpace(reason) == "" {
		return errors.New("close needs a non-empty wont_do: reason")
	}
	if strings.ContainsAny(reason, "\n\r") {
		return errors.New("wont_do: reason must be a single line")
	}
	expected, err := frontmatter.SetField(existing, "status", stamp)
	if err != nil {
		return err
	}
	expected, err = frontmatter.SetField(expected, "wont_do", strings.TrimSpace(reason))
	if err != nil {
		return err
	}
	if expected != content {
		return errors.New("a close changes only the status: line and appends one wont_do: line")
	}
	return nil
}

// ValidateExistingEdit validates that a published edit to an existing item document only changes status: or closes it.
func ValidateExistingEdit(id, existing, content string) error {
	if isClosedDoc(existing) {
		return fmt.Errorf("%s is closed on origin/main: a closed issue's document is never published again", id)
	}
	if isClosedDoc(content) {
		if err := validateClose(existing, content); err != nil {
			return fmt.Errorf("a published change to an existing document may only edit its status: line (or be one close: zn close): %w", err)
		}
		return nil
	}
	before, okB := withoutStatus(existing)
	after, okA := withoutStatus(content)
	if !okB || !okA || before != after {
		return errors.New("a published change to an existing document may only edit its status: line (or be one close: zn close)")
	}
	return nil
}

// ValidateMovedEdit validates that a moved item document is not closed and changes only its status: line (or adds layers: reviewed for a raft).
func ValidateMovedEdit(id, old, content string) error {
	if isClosedDoc(old) {
		return fmt.Errorf("%s is closed on origin/main: a closed issue's document is never published again", id)
	}
	if isClosedDoc(content) {
		return fmt.Errorf("%s: a move never closes an issue (zn close closes it where it is)", id)
	}
	before, okB := withoutStatus(old)
	after, okA := withoutStatus(content)
	if !okB || !okA {
		return errors.New("a moved document may only change its status: line")
	}
	if before == after {
		return nil
	}
	if store.IsRaftID(id) {
		af, aerr := frontmatter.Parse(after)
		bf, berr := frontmatter.Parse(before)
		if aerr == nil && berr == nil {
			if _, had := bf.Get("layers"); !had {
				if val, has := af.Get("layers"); has && val == "reviewed" {
					af.Delete("layers")
					if af.Format() == before {
						return nil
					}
				}
			}
		}
	}
	return errors.New("a moved document may only change its status: line")
}

func validStopRaftEdit(id, old, content string) bool {
	if !store.IsRaftID(id) || isClosedDoc(old) || isClosedDoc(content) {
		return false
	}
	before, okB := withoutStatus(old)
	after, okA := withoutStatus(content)
	if !okB || !okA {
		return false
	}
	bf, berr := frontmatter.Parse(before)
	af, aerr := frontmatter.Parse(after)
	if berr != nil || aerr != nil {
		return false
	}
	rawPrev, hadPrev := bf.Get("stops")
	prev := 0
	if hadPrev && strings.TrimSpace(rawPrev) != "" {
		rawPrev = strings.TrimSpace(rawPrev)
		if !stopIntRe.MatchString(rawPrev) {
			return false
		}
		n, err := strconv.Atoi(rawPrev)
		if err != nil || n < 0 {
			return false
		}
		prev = n
	}
	rawNext, hasNext := af.Get("stops")
	if !hasNext {
		return false
	}
	rawNext = strings.TrimSpace(rawNext)
	if !stopIntRe.MatchString(rawNext) {
		return false
	}
	next, err := strconv.Atoi(rawNext)
	if err != nil || next != prev+1 {
		return false
	}
	prevTip, _ := bf.Get("stopped_tip")
	nextTip, hasTip := af.Get("stopped_tip")
	if !hasTip {
		return false
	}
	nextTip = strings.TrimSpace(nextTip)
	if !stopSHARe.MatchString(nextTip) || nextTip == strings.TrimSpace(prevTip) {
		return false
	}
	bf.Delete("stops")
	bf.Delete("stopped_tip")
	af.Delete("stops")
	af.Delete("stopped_tip")
	return af.Format() == bf.Format()
}

// ValidateChanges enforces all tracker-only path, move, counter, edit, and fail-closed metadata guards.
func ValidateChanges(
	changes []Change,
	onOrigin map[string]string,
	read func(string) (string, bool, error),
	roots []string,
	counter string,
	opts GuardOptions,
) error {
	if counter == "" {
		counter = CounterFile
	}

	var escCtx escalationContext
	if opts.Escalation {
		escCtx = buildEscalationContext(changes, onOrigin, read)
	}

	targets := make(map[string]bool, len(changes))
	froms := make(map[string]bool)
	dirs := make(map[string]string)
	srcOf := make(map[string]string)
	movedSources := make([]string, 0)
	movedSourceSet := make(map[string]bool)

	for _, c := range changes {
		if targets[c.Path] {
			return fmt.Errorf("%s is written twice in one publish", c.Path)
		}
		targets[c.Path] = true
		if c.From == "" {
			continue
		}
		if froms[c.From] {
			return fmt.Errorf("%s is moved twice in one publish", c.From)
		}
		froms[c.From] = true

		fid, frel, froot, fok := ItemPath(c.From)
		pid, prel, proot, pok := ItemPath(c.Path)
		if !fok || !pok {
			return fmt.Errorf("%s -> %s: both sides of a move must be item files", c.From, c.Path)
		}
		if !containsStr(roots, froot) || !containsStr(roots, proot) {
			return fmt.Errorf("%s -> %s: a move stays under a project root that origin/main's registry lists", c.From, c.Path)
		}
		if fid != pid || frel != prel || froot != proot {
			return fmt.Errorf("%s -> %s: a move keeps the id, the root and the relative path", c.From, c.Path)
		}
		if _, exists := onOrigin[c.From]; !exists {
			return fmt.Errorf("%s does not exist on origin/main", c.From)
		}
		src, dst := itemDir(c.From, frel), itemDir(c.Path, prel)
		if src == dst {
			return fmt.Errorf("%s -> %s: a move changes the directory", c.From, c.Path)
		}
		if strings.Contains(src+"/", "/retired/") || strings.Contains(dst+"/", "/retired/") {
			if !opts.Escalation || strings.Contains(src+"/", "/retired/") {
				return fmt.Errorf("%s -> %s: published moves never touch retired/", c.From, c.Path)
			}
			if verr := validateEscalationRaftMove(fid, dst, changes, onOrigin, escCtx); verr != nil {
				return fmt.Errorf("%s -> %s: %w", c.From, c.Path, verr)
			}
		}
		if strings.Contains(src+"/", "/done/") || strings.Contains(dst+"/", "/done/") {
			if opts.AllowDoneRaft != nil && opts.AllowDoneRaft(src, dst) {
				// allowed by caller
			} else if opts.Escalation && !strings.Contains(src+"/", "/done/") {
				if verr := validateEscalationRaftMove(fid, dst, changes, onOrigin, escCtx); verr != nil {
					return fmt.Errorf("%s -> %s: %w", c.From, c.Path, verr)
				}
			} else {
				return fmt.Errorf("%s -> %s: published moves never touch done/", c.From, c.Path)
			}
		}
		if (srcOf[fid] != "" && srcOf[fid] != src) || (dirs[fid] != "" && dirs[fid] != dst) {
			return fmt.Errorf("%s is moved between different directories in one publish", fid)
		}
		srcOf[fid] = src
		dirs[fid] = dst
		if !movedSourceSet[src] {
			movedSourceSet[src] = true
			movedSources = append(movedSources, src)
		}
	}

	if len(movedSources) > 0 {
		for _, c := range changes {
			if c.From == "" {
				continue
			}
			id, rel, _, _ := ItemPath(c.From)
			dir := itemDir(c.Path, rel)
			if movedSourceSet[dir] {
				return fmt.Errorf("%s is inside %s, which this publish moves away", c.Path, dir)
			}
			if _, exists := onOrigin[c.Path]; exists {
				return fmt.Errorf("%s already exists on origin/main", c.Path)
			}
			old, ok, err := read(c.From)
			if err != nil {
				return fmt.Errorf("read %s on origin/main: %w", c.From, err)
			}
			if !ok {
				return fmt.Errorf("cannot read %s on origin/main", c.From)
			}
			want := old
			switch rel {
			case id + ".md":
				if strings.Contains(c.Content, "\r") {
					return fmt.Errorf("%s: carriage returns are not allowed in a published change", c.Path)
				}
				if opts.Escalation {
					if verr := validateEscalationDocEdit(id, old, c.Content, escCtx); verr != nil {
						return fmt.Errorf("%s: %w", c.Path, verr)
					}
				} else {
					stopOK := strings.Contains(c.From, "/active/") && !strings.Contains(c.Path, "/active/") && !strings.Contains(c.Path, "/done/") && validStopRaftEdit(id, old, c.Content)
					if merr := ValidateMovedEdit(id, old, c.Content); merr != nil && !stopOK {
						if opts.ValidateMovedDoc != nil {
							handled, verr := opts.ValidateMovedDoc(c, old, changes, onOrigin, read)
							if verr != nil {
								return fmt.Errorf("%s: %w", c.Path, verr)
							}
							if !handled {
								return fmt.Errorf("%s: %w", c.Path, merr)
							}
						} else {
							return fmt.Errorf("%s: %w", c.Path, merr)
						}
					}
				}
				want = c.Content
			case escalation.FileName:
				if opts.Escalation {
					if verr := validateEscalationNote(c, id, rel, old, true, escCtx, read); verr != nil {
						return verr
					}
					want = c.Content
				}
			case "provenance.md":
				if opts.Escalation {
					if opts.ValidateProvenance == nil {
						return fmt.Errorf("%s: provenance validator is required", c.Path)
					}
					if strings.Contains(c.Content, "\r") {
						return fmt.Errorf("%s: carriage returns are not allowed in a published change", c.Path)
					}
					if verr := opts.ValidateProvenance(c.Path, id, old, true, c.Content, false); verr != nil {
						return verr
					}
					want = c.Content
				}
			case "check.sh":
				if strings.Contains(c.Content, "\r") {
					return fmt.Errorf("%s: carriage returns are not allowed in a published change", c.Path)
				}
				want = RewriteCheckPaths(old, dirs)
			}
			if c.Content != want {
				return fmt.Errorf("%s: a moved file must equal %s on origin/main (check.sh: with its item paths rewritten)", c.Path, c.From)
			}
			origMode := onOrigin[c.From]
			if c.Mode != "" && c.Mode != origMode {
				return fmt.Errorf("%s: a move keeps the mode of %s (%s)", c.Path, c.From, origMode)
			}
		}

		// Whole-directory move check: every file under each source directory must be moved.
		for _, src := range movedSources {
			prefix := src + "/"
			for p := range onOrigin {
				if strings.HasPrefix(p, prefix) && !froms[p] {
					return fmt.Errorf("%s: %s is not moved with it (a move carries the whole directory)", src, p)
				}
			}
		}
		// Destination directory must be completely absent on origin/main.
		for _, dst := range dirs {
			prefix := dst + "/"
			for p := range onOrigin {
				if strings.HasPrefix(p, prefix) {
					return fmt.Errorf("%s already holds %s on origin/main: a move goes to a new directory", dst, p)
				}
			}
		}
	}

	inMovedSource := func(p string) string {
		for _, dir := range movedSources {
			if strings.HasPrefix(p, dir+"/") {
				return dir
			}
		}
		return ""
	}

	// Validate non-move rework.md writes first so companion doc edits can inspect reworkStageByDir.
	reworkStageByDir := make(map[string]string)
	for _, c := range changes {
		if c.From != "" || !strings.HasSuffix(c.Path, "/rework.md") {
			continue
		}
		if !allowedForPublish(c.Path, roots, counter, opts) {
			return fmt.Errorf("%s is not a tracker item file under a project root of origin/main", c.Path)
		}
		if strings.Contains(c.Path, "/retired/") && !opts.Escalation {
			return fmt.Errorf("%s: published writes never touch retired/", c.Path)
		}
		if src := inMovedSource(c.Path); src != "" {
			return fmt.Errorf("%s is inside %s, which this publish moves away", c.Path, src)
		}
		if strings.Contains(c.Content, "\r") {
			return fmt.Errorf("%s: carriage returns are not allowed in a published change", c.Path)
		}
		if strings.Contains(c.Path, "/done/") {
			return fmt.Errorf("%s: a done issue is never reworked", c.Path)
		}
		rid, rrel, _, ok := ItemPath(c.Path)
		if !ok || !store.IsIssueID(rid) || rrel != "rework.md" {
			return fmt.Errorf("%s: rework.md belongs only in an issue folder", c.Path)
		}
		dir := itemDir(c.Path, rrel)
		docPath := dir + "/" + rid + ".md"
		docExisting, hasDoc, err := read(docPath)
		if err != nil {
			return fmt.Errorf("%s: read %s: %w", c.Path, docPath, err)
		}
		if !hasDoc {
			return fmt.Errorf("%s: no %s.md beside it on origin/main", c.Path, rid)
		}
		if isClosedDoc(docExisting) {
			return fmt.Errorf("%s: %s is closed on origin/main: a closed issue is never reworked", c.Path, rid)
		}
		if opts.ValidateRework == nil {
			return fmt.Errorf("%s: rework.md write refused without a configured ValidateRework guard", c.Path)
		}
		existing, hasExisting, err := read(c.Path)
		if err != nil {
			return fmt.Errorf("%s: read existing: %w", c.Path, err)
		}
		active := strings.Contains(c.Path, "/active/")
		stage, err := opts.ValidateRework(c.Path, rid, existing, hasExisting, c.Content, active)
		if err != nil {
			return fmt.Errorf("%s: %w", c.Path, err)
		}
		if (stage == "idea" || stage == "design") && active {
			return fmt.Errorf("%s: %s rework is refused for an active issue (stop its raft first)", c.Path, stage)
		}
		if stage == "code" && !active {
			return fmt.Errorf("%s: code rework is refused for a backlog issue", c.Path)
		}
		reworkStageByDir[dir] = stage
	}

	// Validate all remaining non-move writes.
	for _, c := range changes {
		if c.From != "" || strings.HasSuffix(c.Path, "/rework.md") {
			continue
		}
		if c.Delete {
			if c.Mode != "" || c.Content != "" {
				return fmt.Errorf("%s: a delete carries no content or mode", c.Path)
			}
			if opts.AllowDelete == nil || !opts.AllowDelete(c.Path) {
				return fmt.Errorf("%s: deleting files is not allowed in this publish", c.Path)
			}
			continue
		}
		if !allowedForPublish(c.Path, roots, counter, opts) {
			return fmt.Errorf("%s is not a tracker item file under a project root of origin/main", c.Path)
		}
		if strings.Contains(c.Path, "/retired/") && !opts.Escalation {
			return fmt.Errorf("%s: published writes never touch retired/", c.Path)
		}
		if src := inMovedSource(c.Path); src != "" {
			return fmt.Errorf("%s is inside %s, which this publish moves away", c.Path, src)
		}
		if c.Mode != "" && c.Mode != "100644" && c.Mode != "100755" {
			return fmt.Errorf("%s: unsupported file mode %q", c.Path, c.Mode)
		}
		if strings.Contains(c.Content, "\r") {
			return fmt.Errorf("%s: carriage returns are not allowed in a published change", c.Path)
		}
		existing, hasExisting, err := read(c.Path)
		if err != nil {
			return fmt.Errorf("%s: read existing: %w", c.Path, err)
		}
		if c.Path == counter {
			if err := ValidateCounterRaise(existing, hasExisting, c.Content); err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
			continue
		}
		if planRoot, planTrib, isPlan := tributaryplan.ParsePlanPath(c.Path, roots); isPlan {
			if c.Mode != "" && c.Mode != "100644" {
				return fmt.Errorf("%s: plan files must have mode 100644, got %q", c.Path, c.Mode)
			}
			if opts.ValidatePlan == nil {
				return fmt.Errorf("%s: plan write refused without a configured ValidatePlan guard", c.Path)
			}
			if err := opts.ValidatePlan(c.Path, planRoot, planTrib, existing, hasExisting, c.Content); err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
			continue
		}
		if rulesRoot, isRules := approvalRulesRoot(c.Path, roots); isRules {
			if c.Mode != "" && c.Mode != "100644" {
				return fmt.Errorf("%s: approval-rules.toml must have mode 100644, got %q", c.Path, c.Mode)
			}
			if opts.ValidateApprovalRules == nil {
				return fmt.Errorf("%s: approval-rules.toml write refused without a configured ValidateApprovalRules guard", c.Path)
			}
			if err := opts.ValidateApprovalRules(c.Path, rulesRoot, existing, hasExisting, c.Content); err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
			continue
		}
		if c.Path == trackerfmt.ConsentFile {
			if c.Mode != "" && c.Mode != "100644" {
				return fmt.Errorf("%s: model-consent.md must have mode 100644, got %q", c.Path, c.Mode)
			}
			if opts.ValidateConsent == nil {
				return fmt.Errorf("%s: model-consent.md write refused without a configured ValidateConsent guard", c.Path)
			}
			if err := opts.ValidateConsent(c.Path, existing, hasExisting, c.Content); err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
			continue
		}
		if hasExisting && strings.HasSuffix(c.Path, "/check.sh") {
			return fmt.Errorf("%s already exists on origin/main: check.sh is never rewritten", c.Path)
		}
		if strings.HasSuffix(c.Path, "/provenance.md") {
			pid, prel, _, ok := ItemPath(c.Path)
			if !ok || prel != "provenance.md" {
				return fmt.Errorf("%s: not an item's provenance.md", c.Path)
			}
			docPath := itemDir(c.Path, prel) + "/" + pid + ".md"
			if _, hasDoc := onOrigin[docPath]; !hasDoc && !targets[docPath] {
				return fmt.Errorf("%s: no %s.md beside it on origin/main", c.Path, pid)
			}
			if strings.Contains(c.Path, "/done/") && !opts.Escalation {
				return fmt.Errorf("%s: a done item's record is written in a pull request, never published", c.Path)
			}
			if opts.ValidateProvenance == nil {
				return fmt.Errorf("%s: provenance.md write refused without a configured ValidateProvenance guard", c.Path)
			}
			active := strings.Contains(c.Path, "/active/")
			if err := opts.ValidateProvenance(c.Path, pid, existing, hasExisting, c.Content, active); err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
			continue
		}
		if opts.Escalation {
			if eid, erel, _, ok := ItemPath(c.Path); ok {
				if erel == escalation.FileName || isEscalationArchive(erel) {
					if err := validateEscalationNote(c, eid, erel, existing, hasExisting, escCtx, read); err != nil {
						return err
					}
					continue
				}
				if isDesignReviewFile(erel) {
					if err := validateEscalationReview(c, eid, existing, hasExisting, escCtx); err != nil {
						return err
					}
					continue
				}
			}
		}
		if strings.HasSuffix(c.Path, "/approval.md") {
			aid, arel, _, ok := ItemPath(c.Path)
			if !ok || !store.IsIssueID(aid) || arel != "approval.md" {
				return fmt.Errorf("%s: approval.md belongs only in an issue folder", c.Path)
			}
			docPath := itemDir(c.Path, arel) + "/" + aid + ".md"
			if _, hasDoc := onOrigin[docPath]; !hasDoc {
				return fmt.Errorf("%s: no issue document beside it on origin/main", c.Path)
			}
			continue
		}
		if strings.HasSuffix(c.Path, "/questions.md") {
			qid, qrel, _, ok := ItemPath(c.Path)
			if !ok || qrel != "questions.md" {
				return fmt.Errorf("%s: not an item's questions.md", c.Path)
			}
			if strings.Contains(c.Path, "/done/") {
				return fmt.Errorf("%s: a done item's questions.md is never edited", c.Path)
			}
			docPath := itemDir(c.Path, qrel) + "/" + qid + ".md"
			docExisting, hasDoc, rerr := read(docPath)
			if rerr != nil {
				return fmt.Errorf("%s: read %s: %w", c.Path, docPath, rerr)
			}
			if !hasDoc {
				return fmt.Errorf("%s: no %s.md beside it on origin/main", c.Path, qid)
			}
			if isClosedDoc(docExisting) {
				return fmt.Errorf("%s: %s is closed on origin/main: cannot edit questions.md on a closed item", c.Path, qid)
			}
			if err := questions.ValidatePublishEdit(existing, c.Content); err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
			continue
		}
		if strings.HasSuffix(c.Path, "/spend.md") {
			sid, srel, _, ok := ItemPath(c.Path)
			if !ok || !store.IsIssueID(sid) || srel != "spend.md" || strings.Contains(c.Path, "/active/") {
				return fmt.Errorf("%s: an active item's spend.md is recorded on its raft branch", c.Path)
			}
			docPath := itemDir(c.Path, srel) + "/" + sid + ".md"
			if _, hasDoc := onOrigin[docPath]; !hasDoc {
				return fmt.Errorf("%s: no %s.md beside it on origin/main", c.Path, sid)
			}
			if opts.ValidateSpend == nil {
				return fmt.Errorf("%s: spend.md write refused without a configured ValidateSpend guard", c.Path)
			}
			if err := opts.ValidateSpend(c.Path, sid, existing, hasExisting, c.Content); err != nil {
				return fmt.Errorf("%s: %w", c.Path, err)
			}
			continue
		}
		if hasExisting {
			pid, prel, _, ok := ItemPath(c.Path)
			if !ok || prel != pid+".md" {
				return fmt.Errorf("%s: cannot overwrite existing non-document file", c.Path)
			}
			dir := itemDir(c.Path, prel)
			if rwStage := reworkStageByDir[dir]; rwStage == "idea" || rwStage == "design" {
				if opts.ValidateReworkDoc == nil {
					return fmt.Errorf("%s: rework doc edit refused without a configured ValidateReworkDoc guard", c.Path)
				}
				if err := opts.ValidateReworkDoc(c.Path, pid, rwStage, existing, c.Content); err != nil {
					return fmt.Errorf("%s: %w", c.Path, err)
				}
			} else {
				handled := false
				if opts.ValidateIdeaDoc != nil && store.IsIssueID(pid) && !strings.Contains(c.Path, "/active/") && !strings.Contains(c.Path, "/done/") && !strings.Contains(c.Path, "/retired/") {
					var err error
					if handled, err = opts.ValidateIdeaDoc(c.Path, pid, existing, c.Content); err != nil {
						return fmt.Errorf("%s: %w", c.Path, err)
					}
				}
				if !handled && opts.ValidateOpenRule != nil && !isClosedDoc(existing) && store.IsIssueID(pid) && !strings.Contains(c.Path, "/active/") && !strings.Contains(c.Path, "/done/") && !strings.Contains(c.Path, "/retired/") {
					var err error
					if handled, err = opts.ValidateOpenRule(c.Path, pid, existing, c.Content); err != nil {
						return fmt.Errorf("%s: %w", c.Path, err)
					}
				}
				if !handled && opts.ValidateDocEdit != nil {
					var err error
					if handled, err = opts.ValidateDocEdit(c.Path, pid, existing, c.Content); err != nil {
						return fmt.Errorf("%s: %w", c.Path, err)
					}
				}
				if !handled && opts.Escalation {
					if err := validateEscalationDocEdit(pid, existing, c.Content, escCtx); err != nil {
						return fmt.Errorf("%s: %w", c.Path, err)
					}
					handled = true
				}
				if !handled {
					if err := ValidateExistingEdit(pid, existing, c.Content); err != nil {
						return fmt.Errorf("%s: %w", c.Path, err)
					}
				}
			}
		}
	}

	return nil
}
