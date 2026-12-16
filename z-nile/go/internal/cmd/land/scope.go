// Package land puts a capture on main without a pull request: it merges origin/main, checks that the branch changes only draft backlog
// documents, runs the static gate, and pushes one commit made on top of main.
package land

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/projects"
	"znile/internal/store"
)

const plainFile = "100644"

// CaptureKeys is what a capture may change in an issue's frontmatter: its title, what it depends on, its tributary, and what a defect
// fixes.
var CaptureKeys = map[string]bool{"title": true, "depends_on": true, "tributary": true, "fixes": true}

var (
	frontBlockRe = regexp.MustCompile(`^---\n((?s:.*?))\n---(?:\n|$)`)
	frontKeyRe   = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_-]*):`)
	diffLineRe   = regexp.MustCompile(`^([A-Za-z])\t(.+)$`)
	spendFileRe  = regexp.MustCompile(`^issues/([^/]+)/(?:spend\.md|spend\.d/[A-Za-z0-9._-]+\.tsv)$`)
	ideaFileRe   = regexp.MustCompile(`^issues/([^/]+)/idea-(?:review|refute)-\d{3}\.md$`)
	issueFileRe  = regexp.MustCompile(`^issues/([^/]+)/([^/]+)\.md$`)
	issuePathRe  = regexp.MustCompile(`^issues/([^/]+)/`)
)

// ScopeReader is what CaptureScope reads of the repository.
type ScopeReader struct {
	RegistryAt        func(base string) (projects.Registry, error)
	ModeAtHead        func(path string) (mode string, ok bool)
	Show              func(rev, path string) (text string, ok bool)
	ListAtBase        func(base, path string) (stdout string, exitCode int, ok bool)
	HasOpenIdeaRework func(id, root, base string) bool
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
}

// CaptureScope is the first reason the changes of diff (`git diff --name-status --no-renames <base> HEAD`) are more than a capture may
// make, "" when there is none. A capture edits backlog issue documents that are `design: draft` on both sides, with the status line
// unchanged; beside one it may bring that issue's spend record and, while an idea rework of it is open, its idea reviews.
func CaptureScope(diff, base string, r ScopeReader) string {
	reg, err := r.RegistryAt(base)
	if err != nil {
		return fmt.Sprintf("cannot read the project roots at %s: %s", base, err)
	}
	s := &scope{ScopeReader: r, base: base, roots: reg.Roots(), captured: make(map[string]bool)}
	type companion struct{ id, refusal string }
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
			companions = append(companions, companion{m[1], fmt.Sprintf("not a capture change: %s (a capture's spend record belongs to an issue document this land changes)", path)})
			continue
		}
		if m := ideaFileRe.FindStringSubmatch(rest); m != nil && store.IsIssueID(m[1]) && (put || kind == "D") && r.HasOpenIdeaRework(m[1], root, base) {
			if refused := s.notPlain(path); put && refused != "" {
				return refused
			}
			companions = append(companions, companion{m[1], fmt.Sprintf("not a capture change: %s (an idea rework's review/refute file must land alongside %s.md)", path, m[1])})
			continue
		}
		m = issueFileRe.FindStringSubmatch(rest)
		if kind != "M" || m == nil || m[1] != m[2] || !store.IsIssueID(m[1]) {
			return fmt.Sprintf("not a capture change: %s %s (a capture changes only backlog issue documents; land that through a pull request)", kind, path)
		}
		s.captured[m[1]] = true
		if refused := s.document(m[1], root, path); refused != "" {
			return refused
		}
	}
	for _, c := range companions {
		if !s.captured[c.id] {
			return c.refusal
		}
	}
	if !seen {
		return "nothing to land: this branch has no change against origin/main"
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
	for _, k := range append(wasKeys, nowKeys...) {
		before, had := was[k]
		after, has := now[k]
		if CaptureKeys[k] || had == has && before == after {
			continue
		}
		if k == "idea" && after == "challenged" && s.HasOpenIdeaRework(id, root, s.base) {
			continue
		}
		return refuse("changes %s: (a capture edits only the title, depends_on, tributary, fixes and the sections)", k)
	}
	if was["design"] != "draft" || now["design"] != "draft" {
		return refuse("is not design: draft on both sides (design moves only through prep)")
	}
	if was["status"] != now["status"] {
		return refuse("changes its status line (./zn status moves it)")
	}
	if stateutil.ClosedDoc(theirs) {
		return refuse("is closed (won't do): its document is never published again")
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
			return fmt.Sprintf(`%s: has an open idea rework: land its re-capture with ./zn land -m "tracker: new %s <title>" (got "%s")`, id, id, plannedSubject)
		}
	}
	return ""
}
