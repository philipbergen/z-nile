// Package land puts a capture on main without a pull request: it merges origin/main, checks that the branch changes only draft backlog
// documents, runs the static gate, and pushes one commit made on top of main.
package land

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/briefs"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/decisions"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

const plainFile = "100644"

// CaptureKeys is what a capture may change in an issue's frontmatter: its title, what it depends on, its tributary, what a defect
// fixes, and what merged work it reworks.
var CaptureKeys = map[string]bool{"title": true, "depends_on": true, "tributary": true, "fixes": true, "reworks": true}

var (
	frontBlockRe   = regexp.MustCompile(`^---\n((?s:.*?))\n---(?:\n|$)`)
	frontKeyRe     = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_-]*):`)
	diffLineRe     = regexp.MustCompile(`^([A-Za-z])\t(.+)$`)
	spendFileRe    = regexp.MustCompile(`^issues/([^/]+)/(?:spend\.md|spend\.d/[A-Za-z0-9._-]+\.tsv)$`)
	ideaFileRe     = regexp.MustCompile(`^issues/([^/]+)/idea-(?:review|refute)-(\d{3})\.md$`)
	guessFileRe    = regexp.MustCompile(`^issues/([^/]+)/guesses\.md$`)
	decisionFileRe = regexp.MustCompile(`^issues/([^/]+)/decisions\.md$`)
	issueFileRe    = regexp.MustCompile(`^issues/([^/]+)/([^/]+)\.md$`)
	issuePathRe    = regexp.MustCompile(`^issues/([^/]+)/`)
)

// ScopeReader is what CaptureScope reads of the repository.
type ScopeReader struct {
	RegistryAt        func(base string) (projects.Registry, error)
	ModeAtHead        func(path string) (mode string, ok bool)
	Show              func(rev, path string) (text string, ok bool)
	ListAtBase        func(base, path string) (stdout string, exitCode int, ok bool)
	HasOpenIdeaRework func(id, root, base string) bool
	// IsQueuedIdea reports whether id at base is an open queued idea awaiting background maturation.
	IsQueuedIdea func(id, root, base string) bool
	// HasFreshHeadIdeaReview reports whether HEAD holds a non-empty idea-review-001.md whose Basis: matches base:<id>.md.
	HasFreshHeadIdeaReview func(id, root, base string) bool
	// IdeaRounds is the [rounds] idea limit of the base's .models.toml (f0618's capture-completion case); nil takes
	// no idea round of a completing capture.
	IdeaRounds func(base string) int
}

// FrontKeys returns the frontmatter keys of text in order; ok is false when one repeats, because two readers of such a document could
// disagree on its value.
func FrontKeys(text string) (keys []string, ok bool) {
	block := frontBlockRe.FindStringSubmatch(text)
	if block == nil {
		return nil, true
	}
	for _, line := range strings.Split(block[1], "\n") {
		m := frontKeyRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if slices.Contains(keys, m[1]) {
			return nil, false
		}
		keys = append(keys, m[1])
	}
	return keys, true
}

// AddedDependencyRefusal is why a capture may not add dep to the depends_on of path, from git's view of depDoc at the base: its listing,
// and its text when it is listed. A read that failed refuses, because it cannot tell a closed issue from an open one.
func AddedDependencyRefusal(path, dep, depDoc string, listOK bool, listCode int, listOut string, showOK bool, showOut string) string {
	switch {
	case !listOK:
		return fmt.Sprintf("not a capture change: cannot list %s at the base to check %s is not closed (exit %d)", depDoc, dep, listCode)
	case strings.TrimSpace(listOut) == "":
		return ""
	case !showOK:
		return fmt.Sprintf("not a capture change: cannot read %s at the base to check %s is not closed", depDoc, dep)
	case stateutil.ClosedDoc(showOut) || strings.HasPrefix(cli.LenientFront(showOut)["status"], "closed-"): // a closed stamp of any length
		return fmt.Sprintf("not a capture change: %s adds %s to depends_on, and %s is closed (won't do): drop it from depends_on", path, dep, dep)
	}
	return ""
}

// scope is one check of a capture's changes.
type scope struct {
	ScopeReader
	base     string
	roots    []string
	captured map[string]bool
	matured  map[string]bool
}

// completing says whether the base has id's stub as zn new issue published it: idea: unchallenged or idea: queued and design:
// draft. A capture completing it may also challenge the idea, set the risk, add its idea rounds and its guesses.
func (s *scope) isQueued(id, root string) bool {
	if s.IsQueuedIdea != nil {
		return s.IsQueuedIdea(id, root, s.base)
	}
	text, ok := s.Show(s.base, root+"/issues/"+id+"/"+id+".md")
	if !ok {
		return false
	}
	fm := cli.LenientFront(text)
	return fm["idea"] == "queued" && fm["design"] == "draft"
}

func (s *scope) completing(id, root string) bool {
	text, ok := s.Show(s.base, root+"/issues/"+id+"/"+id+".md")
	if !ok {
		return false
	}
	fm := cli.LenientFront(text)
	return (fm["idea"] == "unchallenged" || fm["idea"] == "queued") && fm["design"] == "draft"
}

// roundAllowed says whether a completing capture may add idea round n.
func (s *scope) roundAllowed(n string) bool {
	if s.IdeaRounds == nil {
		return false
	}
	num, err := strconv.Atoi(n)
	return err == nil && num >= 1 && num <= s.IdeaRounds(s.base)
}

// CaptureScope is the first reason the changes of diff (`git diff --name-status --no-renames <base> HEAD`) are more than a capture may
// make, "" when there is none. A capture edits backlog issue documents that are `design: draft` on both sides, with the status line
// unchanged; beside one it may bring that issue's spend record and, while an idea rework of it is open, its idea reviews.
func CaptureScope(diff, base string, r ScopeReader) string {
	reg, err := r.RegistryAt(base)
	if err != nil {
		return fmt.Sprintf("cannot read the project roots at %s: %s", base, err)
	}
	s := &scope{ScopeReader: r, base: base, roots: reg.Roots(), captured: make(map[string]bool), matured: make(map[string]bool)}
	type companion struct {
		id, refusal string
		needMatured bool
	}
	var companions []companion
	seen := false
	for _, line := range strings.Split(diff, "\n") {
		if line == "" {
			continue
		}
		seen = true
		m := diffLineRe.FindStringSubmatch(line)
		if m == nil {
			return fmt.Sprintf(`cannot read the diff line "%s"`, line)
		}
		kind, path := m[1], m[2]
		root, rest, _ := projects.RootOf(path, s.roots)
		put := kind == "A" || kind == "M"
		if m := spendFileRe.FindStringSubmatch(rest); m != nil && store.IsIssueID(m[1]) && put {
			if refused := s.notPlain(path); refused != "" {
				return refused
			}
			companions = append(companions, companion{m[1], fmt.Sprintf("not a capture change: %s (a capture's spend record belongs to an issue document this land changes)", path), false})
			continue
		}
		if m := ideaFileRe.FindStringSubmatch(rest); m != nil && store.IsIssueID(m[1]) && kind == "A" && s.completing(m[1], root) && !s.isQueued(m[1], root) && s.roundAllowed(m[2]) {
			if refused := s.notPlain(path); refused != "" {
				return refused
			}
			companions = append(companions, companion{m[1], fmt.Sprintf("not a capture change: %s (a capture's idea round must merge alongside %s.md)", path, m[1]), false})
			continue
		}
		if m := ideaFileRe.FindStringSubmatch(rest); m != nil && store.IsIssueID(m[1]) && s.isQueued(m[1], root) && ((put && s.roundAllowed(m[2])) || kind == "D") {
			if refused := s.notPlain(path); put && refused != "" {
				return refused
			}
			companions = append(companions, companion{m[1], fmt.Sprintf("not a capture change: %s (a queued idea's review/refute file may only change during an idea: queued -> idea: challenged maturation of %s.md)", path, m[1]), true})
			continue
		}
		if m := guessFileRe.FindStringSubmatch(rest); m != nil && store.IsIssueID(m[1]) && put && s.completing(m[1], root) {
			if refused := s.notPlain(path); refused != "" {
				return refused
			}
			if refused := s.guesses(m[1], path, kind); refused != "" {
				return refused
			}
			companions = append(companions, companion{m[1], fmt.Sprintf("not a capture change: %s (a capture's guesses must merge alongside %s.md)", path, m[1]), false})
			continue
		}
		if m := decisionFileRe.FindStringSubmatch(rest); m != nil && store.IsIssueID(m[1]) && put {
			if refused := s.notPlain(path); refused != "" {
				return refused
			}
			if refused := s.decisions(m[1], path, kind); refused != "" {
				return refused
			}
			companions = append(companions, companion{m[1], fmt.Sprintf("not a capture change: %s (a capture's decisions.md must merge alongside %s.md)", path, m[1]), false})
			continue
		}
		if m := ideaFileRe.FindStringSubmatch(rest); m != nil && store.IsIssueID(m[1]) && (put || kind == "D") && r.HasOpenIdeaRework(m[1], root, base) {
			if refused := s.notPlain(path); put && refused != "" {
				return refused
			}
			companions = append(companions, companion{m[1], fmt.Sprintf("not a capture change: %s (an idea rework's review/refute file must merge alongside %s.md)", path, m[1]), false})
			continue
		}
		m = issueFileRe.FindStringSubmatch(rest)
		if kind != "M" || m == nil || m[1] != m[2] || !store.IsIssueID(m[1]) {
			return fmt.Sprintf("not a capture change: %s %s (a capture changes only backlog issue documents; merge that through a pull request)", kind, path)
		}
		s.captured[m[1]] = true
		if refused := s.document(m[1], root, path); refused != "" {
			return refused
		}
	}
	for _, c := range companions {
		if !s.captured[c.id] || (c.needMatured && !s.matured[c.id]) {
			return c.refusal
		}
	}
	if !seen {
		return "nothing to publish: this branch has no change against origin/main"
	}
	return ""
}

// guesses is why a completing capture's guesses.md may not land: it parses, and an edit only appends to the base's.
func (s *scope) guesses(id, path, kind string) string {
	now, ok := s.Show("HEAD", path)
	if !ok {
		return fmt.Sprintf("cannot read %s", path)
	}
	after, err := query.ParseGuesses(now)
	if err != nil {
		return fmt.Sprintf("not a capture change: %s does not parse: %s", path, err)
	}
	if kind != "M" {
		return ""
	}
	was, _ := s.Show(s.base, path)
	before, err := query.ParseGuesses(was)
	if err != nil {
		return fmt.Sprintf("not a capture change: %s does not parse on origin/main: %s", path, err)
	}
	if ok, _ := trackerfmt.GuessesExtend(before, after); !ok {
		return fmt.Sprintf("not a capture change: %s changes %s's recorded guesses (a capture only appends)", path, id)
	}
	return ""
}

// decisions is why a capture's decisions.md may not land: it must parse, and an edit may only append.
func (s *scope) decisions(id, path, kind string) string {
	now, ok := s.Show("HEAD", path)
	if !ok {
		return fmt.Sprintf("cannot read %s", path)
	}
	if _, probs := decisions.Parse(now); len(probs) > 0 {
		return fmt.Sprintf("not a capture change: %s does not parse: %s", path, strings.Join(probs, "; "))
	}
	if kind != "M" {
		return ""
	}
	was, ok := s.Show(s.base, path)
	if !ok {
		return fmt.Sprintf("cannot read %s on origin/main", path)
	}
	if err := decisions.VerifyAppendOnly(was, now); err != nil {
		return fmt.Sprintf("not a capture change: %s violates append-only for %s: %s", path, id, err.Error())
	}
	return ""
}

func (s *scope) notPlain(path string) string {
	if mode, ok := s.ModeAtHead(path); !ok || mode != plainFile {
		return fmt.Sprintf("not a capture change: %s must stay a plain file (mode %s)", path, plainFile)
	}
	return ""
}

// hasMalformedFrontLine reports whether a closed frontmatter block holds a non-empty line that is not a key: value entry.
func hasMalformedFrontLine(text string) bool {
	block := frontBlockRe.FindStringSubmatch(text)
	if block == nil {
		return false
	}
	for _, line := range strings.Split(block[1], "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !frontKeyRe.MatchString(line) {
			return true
		}
	}
	return false
}

// document is why the change to the issue document at path is no capture's.
func (s *scope) document(id, root, path string) string {
	refuse := func(format string, args ...any) string {
		return "not a capture change: " + path + " " + fmt.Sprintf(format, args...)
	}
	theirs, wasRead := s.Show(s.base, path)
	mine, nowRead := s.Show("HEAD", path)
	if !wasRead || !nowRead {
		return fmt.Sprintf("cannot read %s on both sides", path)
	}
	if refused := s.notPlain(path); refused != "" {
		return refused
	}
	if hasMalformedFrontLine(theirs) || hasMalformedFrontLine(mine) {
		return refuse("has a malformed frontmatter line")
	}
	wasKeys, wasOnce := FrontKeys(theirs)
	nowKeys, nowOnce := FrontKeys(mine)
	if !wasOnce || !nowOnce {
		return refuse("repeats a frontmatter key")
	}
	was, now := cli.LenientFront(theirs), cli.LenientFront(mine)
	if now["id"] != id {
		return refuse("must keep id: %s", id)
	}
	completing := (was["idea"] == "unchallenged" || was["idea"] == "queued") && was["design"] == "draft"
	for _, k := range append(wasKeys, nowKeys...) {
		before, had := was[k]
		after, has := now[k]
		if CaptureKeys[k] || had == has && before == after {
			continue
		}
		if k == "idea" && after == "challenged" {
			if s.isQueued(id, root) {
				if s.HasFreshHeadIdeaReview == nil || !s.HasFreshHeadIdeaReview(id, root, s.base) {
					return refuse("cannot transition idea: queued to idea: challenged without a fresh Basis:-matched idea-review-001.md at HEAD")
				}
				s.matured[id] = true
				continue
			}
			if completing || s.HasOpenIdeaRework(id, root, s.base) {
				continue
			}
		}
		if k == "risk" && completing && (after == "easy" || after == "normal" || after == "risky") {
			continue
		}
		return refuse("changes %s: (a capture edits only the title, depends_on, tributary, fixes and the sections)", k)
	}
	if was["design"] != "draft" || now["design"] != "draft" {
		return refuse("is not design: draft on both sides (design moves only through prep)")
	}
	if was["status"] != now["status"] {
		return refuse("changes its status line (zn status moves it)")
	}
	if stateutil.ClosedDoc(theirs) {
		return refuse("is closed (won't do): its document is never published again")
	}
	if now["type"] == "defect" && now["idea"] == "challenged" {
		if prob := trackerfmt.DefectIdeaProblem(mine); prob != "" {
			return refuse("%s", prob)
		}
	}
	before := frontmatter.IDList(was["depends_on"])
	for _, dep := range frontmatter.IDList(now["depends_on"]) {
		if slices.Contains(before, dep) || !store.IsIssueID(dep) {
			continue
		}
		for _, r := range s.roots {
			depDoc := r + "/issues/" + dep + "/" + dep + ".md"
			listed, code, listOK := s.ListAtBase(s.base, depDoc)
			shown, showOK := "", false
			if listOK && strings.TrimSpace(listed) != "" {
				shown, showOK = s.Show(s.base, depDoc)
			}
			if refused := AddedDependencyRefusal(path, dep, depDoc, listOK, code, listed, showOK, shown); refused != "" {
				return refused
			}
		}
	}
	return ""
}

// IdeaReworkSubjectRefusal is why a commit with plannedSubject may not land diff: an issue whose idea rework is open at base lands only
// by a commit that names it as a new capture, which is what later commands read the capture from.
func IdeaReworkSubjectRefusal(diff, base, plannedSubject string, roots []string, hasOpenIdeaRework func(id, root, base string) bool) string {
	named := guardutil.NamedIDs(plannedSubject)
	checked := make(map[string]bool)
	for _, line := range strings.Split(diff, "\n") {
		m := diffLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		root, rest, _ := projects.RootOf(m[2], roots)
		in := issuePathRe.FindStringSubmatch(rest)
		if in == nil || !store.IsIssueID(in[1]) || checked[in[1]] {
			continue
		}
		id := in[1]
		checked[id] = true
		if hasOpenIdeaRework(id, root, base) && !slices.Contains(named, id) {
			return fmt.Sprintf(`%s: has an open idea rework: publish its re-capture with zn publish -m "tracker: new %s <title>" (got "%s")`, id, id, plannedSubject)
		}
	}
	return ""
}

// QueuedIdeaSubjectRefusal refuses landing a queued->challenged transition unless plannedSubject names the issue.
func QueuedIdeaSubjectRefusal(diff, base, plannedSubject string, roots []string, isQueued func(id, root, base string) bool) string {
	named := guardutil.NamedIDs(plannedSubject)
	checked := make(map[string]bool)
	for _, line := range strings.Split(diff, "\n") {
		m := diffLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		root, rest, _ := projects.RootOf(m[2], roots)
		in := issuePathRe.FindStringSubmatch(rest)
		if in == nil || !store.IsIssueID(in[1]) || checked[in[1]] {
			continue
		}
		id := in[1]
		checked[id] = true
		if isQueued(id, root, base) && !slices.Contains(named, id) {
			return fmt.Sprintf(`%s: is a queued idea: land its maturation with zn land -m "tracker: new %s <title>" (got "%s")`, id, id, plannedSubject)
		}
	}
	return ""
}

// SteelmanRefusal is why a capture may not land: for a plannedSubject "tracker: new <ids>", each named issue whose document diff adds
// or modifies, whose risk is not easy and which carries no "## Filed by (agent)" section at base, needs a readable "## Steelman" with
// a Premise that holds. "" when every one has it; otherwise one line per issue, in the subject's order.
func SteelmanRefusal(diff, plannedSubject string, roots []string, show func(rev, path string) (string, bool), base string) string {
	named := guardutil.NamedIDs(plannedSubject)
	if len(named) == 0 {
		return ""
	}
	changed := make(map[string]string)
	for _, line := range strings.Split(diff, "\n") {
		m := diffLineRe.FindStringSubmatch(line)
		if m == nil || (m[1] != "A" && m[1] != "M") {
			continue
		}
		_, rest, _ := projects.RootOf(m[2], roots)
		im := issueFileRe.FindStringSubmatch(rest)
		if im == nil || im[1] != im[2] || !store.IsIssueID(im[1]) {
			continue
		}
		changed[im[1]] = m[2]
	}
	var lines []string
	for _, id := range named {
		path, ok := changed[id]
		if !ok {
			continue
		}
		doc, readOK := show("HEAD", path)
		if !readOK {
			lines = append(lines, fmt.Sprintf("cannot read %s at HEAD", path))
			continue
		}
		if cli.LenientFront(doc)["risk"] == "easy" {
			continue
		}
		if baseDoc, baseOK := show(base, path); baseOK && briefs.AgentFiled(baseDoc) {
			continue
		}
		st := briefs.ReadSteelman(doc)
		if len(st.Problems) > 0 {
			for _, p := range st.Problems {
				lines = append(lines, id+": "+p)
			}
			continue
		}
		if !briefs.PremiseHolds(st.Premise) {
			lines = append(lines, fmt.Sprintf(`%s: a capture whose risk is not easy needs a "Premise:" line under "## Steelman": the premise of the ask that may be missing or wrong, with its evidence (a quoted line or a file in backticks), or "none found" (z-idea step 4)`, id))
		}
	}
	return strings.Join(lines, "\n")
}
