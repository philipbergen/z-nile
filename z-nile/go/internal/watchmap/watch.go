// Package watchmap is the watch map: which paths each spec watches, which specs and static stages a change reaches, and
// the rules of the watch net around them. It ports z-nile/lib/{watch,select,context,changed,cpulimit,procstart,
// watchrewrite}.luau and the pure rules of z-nile/tests/lib/vacuous.luau.
package watchmap

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"znile/internal/projects"
)

const (
	specSuffix  = ".spec.luau"
	watchSuffix = ".watch.txt"

	// Already is the line a net prints, and the kick passes on as its own, when another net holds the lock.
	Already = "watch-net: already running"
	// NoPassLimitSeconds is how long main may have source commits with no passing net run.
	NoPassLimitSeconds = 24 * 3600
	// RoundMarginSeconds is the time a further round must have to spare beyond the longest round so far.
	RoundMarginSeconds = 300
)

// Binding is one spec, the watch file that covers it, and the paths that file names.
type Binding struct {
	Spec, Watch string
	Paths       []string
}

// Commit is one commit's message and the files it changed.
type Commit struct {
	Message string
	Files   []string
}

// Reader is the file tree Collect walks.
type Reader struct {
	IsDir, IsFile func(string) bool
	ReadDir       func(string) ([]string, error)
	ReadFile      func(string) (string, error)
}

// KickFiles are one kick's files, named by its id so no kick reads or truncates another's.
type KickFiles struct{ ID, Log, Ready, Exit string }

// LockInfo is the net lock's holder: its pid and its start id.
type LockInfo struct {
	PID   int
	Start string
}

// IsWatch reports whether path is a watch file.
func IsWatch(path string) bool {
	return path == "watch.txt" || strings.HasSuffix(path, watchSuffix) || strings.HasSuffix(path, "/watch.txt")
}

var acceptanceSpec = regexp.MustCompile(`^((?:.*?/)?tests/acceptance/[^/]+)/\S+\.spec\.luau$`)

// FileFor is the watch file that covers spec, a repository-relative *.spec.luau path.
func FileFor(spec string) string {
	if m := acceptanceSpec.FindStringSubmatch(spec); m != nil {
		return m[1] + "/watch.txt"
	}
	return strings.TrimSuffix(spec, specSuffix) + watchSuffix
}

var agentDoc = regexp.MustCompile(`^\.agents/agents/[^/]+\.md$`)

var stateFiles = map[string]bool{
	"z-nile/next": true, "z-nile/compaction.txt": true, "z-nile/watch-passed": true,
	".trackers/next": true, ".trackers/compaction.txt": true, ".trackers/watch-passed": true,
}

// IsSource reports whether a watch list may name path: tracker documents, documentation, skills, lessons, specs and
// watch files are not sources; every other file, helpers and fixtures included, is.
func IsSource(path string) bool {
	if path == "" || path[0] == '/' {
		return false
	}
	for _, dir := range []string{".tracker/", ".trackers/", "skills/", "lessons/"} {
		if strings.HasPrefix(path, dir) || strings.Contains(path, "/"+dir) {
			return false
		}
	}
	if strings.HasSuffix(path, ".md") && !agentDoc.MatchString(path) {
		return false
	}
	return !strings.HasSuffix(path, specSuffix) && !IsWatch(path) && !stateFiles[path]
}

// SharedPins are the files every run depends on and no spec requires: a spec whose text names one watches it.
func SharedPins() []string {
	return []string{"z-nile/tests/run.luau", "z-nile/check.sh", "zn", "rokit.toml", "stylua.toml", "selene.toml"}
}

var gameHome = map[string]bool{"arcade": true, "pickman": true, "portal": true, "snake": true, "invaders": true, "asteroids": true, "artillery": true}

var sharedRoot = map[string]bool{"zn": true, ".luaurc": true, "rokit.toml": true, "selene.toml": true, "stylua.toml": true}

var toolingHome = map[string]bool{"": true, "z-nile": true, "scripts": true, ".agents": true, ".claude": true, ".github": true}

// topFolder is path's first folder, "" for a file at the repository's root.
func topFolder(path string) string {
	if i := strings.IndexByte(path, '/'); i > 0 {
		return path[:i]
	}
	return ""
}

// ForSuite keeps the paths a spec of that suite may watch: tooling specs the tooling's and the shared ones, a catch-all
// project's specs the root's own, a named project's its home and the arcade's. reg may be nil.
func ForSuite(spec string, paths []string, reg *projects.Registry) []string {
	tooling := strings.HasPrefix(spec, "z-nile/") || strings.HasPrefix(spec, ".trackers/z-nile/")
	catchAll := strings.HasPrefix(spec, "tests/") || strings.HasPrefix(spec, projects.RootTracker+"/")
	named := gameHome
	hasArcade := false
	if reg != nil {
		named = map[string]bool{}
		for _, p := range reg.Projects {
			if p.Home != "." {
				named[p.Home] = true
			}
			hasArcade = hasArcade || p.Name == "arcade"
		}
	}
	project := topFolder(strings.TrimPrefix(spec, ".trackers/"))
	if project == "" {
		project = topFolder(spec)
	}
	custom := !tooling && !catchAll && reg != nil && project != "" && !gameHome[project]
	out := []string{}
	for _, p := range paths {
		home := topFolder(p)
		var keep bool
		switch {
		case tooling:
			keep = toolingHome[home]
		case catchAll:
			keep = !sharedRoot[p] && p != ".trackers" && p != ".tracker" && home != ".trackers" && home != ".tracker" &&
				(home == "" || !toolingHome[home]) && !named[home]
		case custom:
			keep = home == project || hasArcade && home == "arcade"
		default:
			keep = gameHome[home]
		}
		if keep {
			out = append(out, p)
		}
	}
	return Unique(out)
}

// SourceOf is the sorted source files among paths.
func SourceOf(paths []string) []string {
	out := []string{}
	for _, p := range paths {
		if IsSource(p) {
			out = append(out, p)
		}
	}
	return Unique(out)
}

// Unique is paths sorted, each once.
func Unique(paths []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// Render is the text of a watch file that names paths.
func Render(paths []string) string {
	list := Unique(paths)
	if len(list) == 0 {
		return ""
	}
	return strings.Join(list, "\n") + "\n"
}

// Parse reads a watch file's text; the second value says why the text is not one ("" when it is).
func Parse(text string) ([]string, string) {
	out := []string{}
	prev := ""
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		if line == "" {
			continue
		}
		if strings.ContainsAny(line, " \t\r\v\f") {
			return nil, fmt.Sprintf("line %d: a path has whitespace", n)
		}
		if line[0] == '#' || line[0] == '/' {
			return nil, fmt.Sprintf("line %d: %s is not a repository-relative path", n, line)
		}
		for _, comp := range strings.Split(line, "/") {
			if comp == ".." || comp == "." {
				return nil, fmt.Sprintf("line %d: %s contains %s", n, line, comp)
			}
		}
		switch {
		case strings.HasSuffix(line, "/"):
			return nil, fmt.Sprintf("line %d: %s is a directory", n, line)
		case prev != "" && line == prev:
			return nil, fmt.Sprintf("line %d: %s is duplicated", n, line)
		case prev != "" && line < prev:
			return nil, fmt.Sprintf("line %d: %s is out of order", n, line)
		}
		prev = line
		out = append(out, line)
	}
	return out, ""
}

// Select is the specs whose watch file names a changed path, the specs the change adds or edits, and current.
func Select(bindings []Binding, changed, current []string) []string {
	set := map[string]bool{}
	for _, p := range changed {
		set[p] = true
	}
	out := []string{}
	for _, b := range bindings {
		hit := set[b.Spec] || set[b.Watch]
		for i := 0; i < len(b.Paths) && !hit; i++ {
			hit = set[b.Paths[i]]
		}
		if hit {
			out = append(out, b.Spec)
		}
	}
	for _, p := range changed {
		if strings.HasSuffix(p, specSuffix) {
			out = append(out, p)
		}
	}
	return Unique(append(out, current...))
}

// Rewrite applies renames (old to new) and drops deleted paths.
func Rewrite(paths []string, renames map[string]string, deletes map[string]bool) []string {
	out := []string{}
	for _, p := range paths {
		if deletes[p] {
			continue
		}
		if next, ok := renames[p]; ok {
			p = next
		}
		out = append(out, p)
	}
	return Unique(out)
}

// Missing is the paths that do not exist.
func Missing(paths []string, exists func(string) bool) []string {
	out := []string{}
	for _, p := range paths {
		if !exists(p) {
			out = append(out, p)
		}
	}
	return out
}

var issueTrailer = regexp.MustCompile(`(?m)^Issue: ([fdcR]\d{4})(?:$|[ \t\r\v\f])`)

// IssueIDs is the ids on a message's `Issue:` trailers, in order.
func IssueIDs(message string) []string {
	out := []string{}
	for _, m := range issueTrailer.FindAllStringSubmatch(message, -1) {
		out = append(out, m[1])
	}
	return out
}

// Assign gives each member its commits' source files. shared is true when a commit that changed a source file does not
// name exactly one member: every member then gets the whole list.
func Assign(commits []Commit, members []string) (per map[string][]string, shared bool) {
	per = map[string][]string{}
	for _, id := range members {
		per[id] = []string{}
	}
	all := []string{}
	for _, c := range commits {
		sources := SourceOf(c.Files)
		if len(sources) == 0 {
			continue
		}
		all = append(all, sources...)
		ids := IssueIDs(c.Message)
		if len(ids) != 1 {
			shared = true
			continue
		}
		if _, ok := per[ids[0]]; !ok {
			shared = true
			continue
		}
		per[ids[0]] = append(per[ids[0]], sources...)
	}
	for _, id := range members {
		if shared {
			per[id] = Unique(all)
		} else {
			per[id] = Unique(per[id])
		}
	}
	return per, shared
}

// ParseLog reads `git log --name-only --pretty=format:---COMMIT---%n%B%n---FILES---`.
func ParseLog(text string) []Commit {
	out := []Commit{}
	parts := strings.Split(text, "---COMMIT---\n")
	for _, part := range parts[1:] {
		message, rest, ok := strings.Cut(part, "\n---FILES---\n")
		if !ok {
			continue
		}
		files := []string{}
		for _, line := range strings.Split(rest, "\n") {
			// the original's pattern "^---" is one lazy run of dashes and a dash: any line that starts with one
			if line != "" && line[0] != '-' {
				files = append(files, line)
			}
		}
		out = append(out, Commit{Message: message, Files: files})
	}
	return out
}

var requireForms = []*regexp.Regexp{
	regexp.MustCompile(`require\s*\(\s*"([^"]+)"`),
	regexp.MustCompile(`require\s*\(\s*'([^']+)'`),
	regexp.MustCompile("require\\s*\\(\\s*`([^`]+)`"),
}

// RequirePaths is the literal paths a Luau text requires, double-quoted ones first.
func RequirePaths(text string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, re := range requireForms {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	return out
}

var doubleQuoted = regexp.MustCompile(`"([^"\n]+)"`)

// PathLiterals is the double-quoted strings of a text that look like repository paths and are source files.
func PathLiterals(text string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range doubleQuoted.FindAllStringSubmatch(text, -1) {
		if s := m[1]; strings.Contains(s, "/") && IsSource(s) && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

var failLine = regexp.MustCompile(`(?m)^FAIL[ \t\r\v\f]+(\S+\.spec\.luau)`)

// FailingSpecs is the specs a runner's output names on FAIL lines.
func FailingSpecs(text string) []string {
	out := []string{}
	for _, m := range failLine.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return Unique(out)
}

var acceptanceDir = regexp.MustCompile(`(?:^|/)tests/acceptance/[^/]+$`)

type collector struct {
	r        Reader
	watches  map[string][]string
	problems []string
	seen     []string
}

func (c *collector) problem(format string, args ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, args...))
}

func (c *collector) bind(file string, specs []string) {
	text, err := c.r.ReadFile(file)
	if err != nil {
		c.problem("%s: %v", file, err)
		return
	}
	paths, why := Parse(text)
	if why != "" {
		c.problem("%s: %s", file, why)
		return
	}
	if len(paths) == 0 {
		c.problem("%s is empty", file)
	}
	for _, p := range paths {
		if !c.r.IsFile(p) {
			c.problem("%s: %s does not exist", file, p)
		}
	}
	for _, spec := range specs {
		c.watches[spec] = paths
	}
}

func (c *collector) walk(dir string) {
	if !c.r.IsDir(dir) {
		return
	}
	names, err := c.r.ReadDir(dir)
	if err != nil {
		c.problem("%s: %v", dir, err)
		return
	}
	sort.Strings(names)
	if acceptanceDir.MatchString(dir) && c.r.IsFile(dir+"/watch.txt") {
		specs := []string{}
		for _, name := range names {
			if strings.HasSuffix(name, specSuffix) {
				specs = append(specs, dir+"/"+name)
			}
		}
		c.bind(dir+"/watch.txt", specs)
		return
	}
	for _, name := range names {
		child := dir + "/" + name
		switch {
		case c.r.IsDir(child):
			c.walk(child)
		case strings.HasSuffix(name, specSuffix):
			c.seen = append(c.seen, child)
		case strings.HasSuffix(name, watchSuffix):
			if spec := strings.TrimSuffix(child, watchSuffix) + specSuffix; c.r.IsFile(spec) {
				c.bind(child, []string{spec})
			}
		}
	}
}

// Collect is the watch bindings under one home (prefix is "" or "pickman/") and every problem in those files: one that
// does not parse, is empty or names a missing path, and a spec no watch file covers.
func Collect(r Reader, prefix string) (map[string][]string, []string) {
	c := &collector{r: r, watches: map[string][]string{}, problems: []string{}}
	c.walk(prefix + "tests")
	for _, spec := range c.seen {
		if _, ok := c.watches[spec]; !ok {
			c.problem("%s has no watch file", spec)
		}
	}
	return c.watches, c.problems
}

// MainCheckout is the main checkout's root: `git worktree list --porcelain` names it first ("" when it does not).
func MainCheckout(porcelain string) string {
	line, _, _ := strings.Cut(porcelain, "\n")
	if root, ok := strings.CutPrefix(line, "worktree "); ok {
		return root
	}
	return ""
}

// NetDir is where the net runs: one standing worktree in the main checkout.
func NetDir(main string) string { return main + "/.worktree/watch-net" }

// FilesDir is the net's files' folder in the main checkout, so a log outlives the worktree that kicked the net.
func FilesDir(main string) string { return main + "/.cache/watch-net" }

// KickFilesFor names one kick's files in dir.
func KickFilesFor(dir string, epoch int64, pid int) KickFiles {
	id := fmt.Sprintf("%010d-%d", epoch, pid)
	at := dir + "/" + id
	return KickFiles{ID: id, Log: at + ".log", Ready: at + ".ready", Exit: at + ".exit"}
}

var kickFile = regexp.MustCompile(`^(\d+-\d+)\.[A-Za-z]+$`)

// PruneKicks is the files of every kick but the newest keep: ids start with the zero-padded epoch, so they sort by age.
func PruneKicks(names []string, keep int) []string {
	ids := []string{}
	for _, name := range names {
		if m := kickFile.FindStringSubmatch(name); m != nil {
			ids = append(ids, m[1])
		}
	}
	ids = Unique(ids)
	drop := map[string]bool{}
	for i := 0; i < len(ids)-keep; i++ {
		drop[ids[i]] = true
	}
	out := []string{}
	for _, name := range names {
		if m := kickFile.FindStringSubmatch(name); m != nil && drop[m[1]] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

var passLine = regexp.MustCompile(`(?m)^(\d+)\t([0-9A-Fa-f]+)\twatch-net: the suite passed$`)

// LastPass is the committer time and sha of the newest pass commit in log ("<epoch>\t<sha>\t<subject>" lines, newest
// first).
func LastPass(log string) (at int64, sha string, ok bool) {
	m := passLine.FindStringSubmatch(log)
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	return n, m[2], err == nil
}

// NewestSource is the committer time of the newest commit in log that changes something outside the tracker. log is
// `git log --format=%x01%ct --name-only`, newest first; tracker says whether a path is tracker state.
func NewestSource(log string, tracker func(string) bool) (at int64, ok bool) {
	open := false
	for _, line := range strings.Split(log, "\n") {
		if line == "" {
			continue
		}
		if stamp, is := strings.CutPrefix(line, "\x01"); is {
			if n, err := strconv.ParseInt(stamp, 10, 64); err == nil {
				at, open = n, true
				continue
			}
		}
		if open && !tracker(line) {
			return at, true
		}
	}
	return 0, false
}

// NoPassLine says since when no net has passed, when the newest source commit is more than limit seconds newer than the
// last pass commit; "" when it is not, or when either time is unknown (zero).
func NoPassLine(passed, newest, limit int64) string {
	if passed == 0 || newest == 0 || newest-passed <= limit {
		return ""
	}
	return "watch-net: no pass since " + time.Unix(passed, 0).UTC().Format("2006-01-02")
}

// ErrorLine is the last line of a log that is not blank: where the net says why it stopped.
func ErrorLine(log string) string {
	last := ""
	for _, line := range strings.Split(log, "\n") {
		if strings.TrimSpace(line) != "" {
			last = line
		}
	}
	return last
}

// WaitSeconds is a flag's value in seconds; false when it is not a positive whole number, and the caller's default holds.
func WaitSeconds(given string) (int, bool) {
	for _, c := range given {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(given)
	return n, err == nil && n > 0
}

// StartState is what the kick knows of the net it started: "ready" (the net had its worktree), "exited" (its shell wrote
// an exit code), "gone" (it ended with neither: killed) or "waiting".
func StartState(ready bool, code *int, alive bool) string {
	switch {
	case ready:
		return "ready"
	case code != nil:
		return "exited"
	case !alive:
		return "gone"
	}
	return "waiting"
}

// LockText is the net lock's text: the holder's pid and its start id.
func LockText(pid int, start string) string { return fmt.Sprintf("%d %s\n", pid, start) }

var lockForm = regexp.MustCompile(`^(\d+) ([^\n]+)\n?$`)

// ParseLock reads a lock's text; false when it is not one.
func ParseLock(text string) (LockInfo, bool) {
	m := lockForm.FindStringSubmatch(text)
	if m == nil {
		return LockInfo{}, false
	}
	pid, err := strconv.Atoi(m[1])
	return LockInfo{PID: pid, Start: m[2]}, err == nil
}

// LockHeld reports whether the lock still holds: the start id its pid has now ("" when no process has it) is the one it
// names. A torn lock holds nothing, so it is taken over rather than left to block every net.
func LockHeld(text, liveStart string) bool {
	lock, ok := ParseLock(text)
	return ok && liveStart != "" && liveStart == lock.Start
}

// StepKick is the refusal of a kick made inside a dispatched step, whose credential cannot push the net's records; "" for
// any other kick.
func StepKick(env map[string]string) string {
	if env["ZN_DISPATCH"] != "" || env["ZN_PUBLISH_BROKER"] != "" {
		return "watch-net: not started: a dispatched step cannot push the net's records to main; the dispatcher starts the net after its own merge"
	}
	return ""
}

// Again reports whether the net runs another round in this process: one was requested, fewer than maxRounds have run, and
// the left seconds cover the longest round so far and the margin. Nil rounds means no time bound.
func Again(requested bool, round, maxRounds int, rounds []int, left int) bool {
	if !requested || round >= maxRounds {
		return false
	}
	if rounds == nil {
		return true
	}
	longest := 0
	for _, d := range rounds {
		longest = max(longest, d)
	}
	return left >= longest+RoundMarginSeconds
}

// NetLimit is the time the net's rounds may use: given when it is set and lower than bound, else bound.
func NetLimit(given, bound int) int {
	if given > 0 && given < bound {
		return given
	}
	return bound
}
