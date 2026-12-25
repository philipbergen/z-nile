package guardutil

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/projects"
)

// An item's trail (c0111, c0119): the commits that touched an item's files under its current id, read with
// --no-renames so a similar file of another item never stands in for it. Identity is never inferred, and an id change
// is never followed (the user's decision on R0042 design review 013):
//   - an item's life starts the last time its document went from absent in all of the id's folders to present (a reused
//     number is a new life; a move or a rename in one folder is not);
//   - a commit that changed the compaction map (tracker/compaction.txt, z-nile/compaction.txt since c0114) and the
//     item's document also starts its life when the map as that commit leaves it names the item's id on either side of a
//     pair whose sides differ (or does not parse or can't be read), or when the item first appears there, and ReadTrail
//     returns the cut so capture marks that the history before it is not followed. A compaction that keeps an id and
//     only rewrites its document in place (compact rewrites every kept document that names a renumbered id) starts
//     nothing (c0138). Moving the map (c0114) is not a compaction.
//
// ReadTrail's life is the item's commits on head under its id, newest first: its last life, where a life starts at the
// item's last appearance (Life) or at a later commit that changed a compaction map and its document and renamed its id,
// or whose map does not parse or can't be read (`Since`; Renamed, Resets). An item's folders are its three state
// folders under every project root that ever held items (c0114). Everything here is pure over texts except the
// functions that take a context.Context, which run git and only read.

// TrailFormat is the git log --format argument used by every trail reader.
const TrailFormat = "--format=@@%H %ct %s%n@A%an%n@E%ae%n@P%P%n@T%(trailers:key=Co-Authored-By,valueonly,unfold,separator=%x1f)"

// Cut records a compaction-map commit that started an item's current life.
type Cut struct {
	SHA  string
	File string
}

// Commit describes one file change entry along an item's git history trail.
type Commit struct {
	SHA          string
	Time         int64
	Subject      string
	Status       string
	Path         string
	Order        int
	Doc          bool
	ID           string
	Author       string
	Email        string
	Trailers     []string
	SideTrailers []string
	Parents      []string
}

var (
	trailFolders  = []string{"", "active/", "done/"}
	trailHeaderRe = regexp.MustCompile(`^@@([0-9a-fA-F]+) ([0-9]+) ?(.*)$`)
	trailHexRe    = regexp.MustCompile(`[0-9a-fA-F]+`)
	trailChangeRe = regexp.MustCompile(`^([A-Z])[0-9]*\t([^\t]+)$`)
	trailNamedRe  = regexp.MustCompile(`^([fdcR][0-9]{4})[,;]?$`)
	trailCutSHARe = regexp.MustCompile(`^@@([0-9a-fA-F]+)$`)
	nonDocNames   = map[string]bool{
		"spend.md":      true,
		"harvest.md":    true,
		"prompt.md":     true,
		"trace.md":      true,
		"approval.md":   true,
		"guesses.md":    true,
		"decisions.md":  true,
		"rework.md":     true,
		"provenance.md": true,
		"staged.md":     true,
	}
	nonDocPatterns = []*regexp.Regexp{
		regexp.MustCompile(`^design-review-[0-9]+\.md$`),
		regexp.MustCompile(`^review-[0-9]+\.md$`),
		regexp.MustCompile(`^final-review-[0-9]+\.md$`),
		regexp.MustCompile(`^design-refute-[0-9]+\.md$`),
		regexp.MustCompile(`^refute-[0-9]+\.md$`),
		regexp.MustCompile(`^final-refute-[0-9]+\.md$`),
		regexp.MustCompile(`^idea-review-[0-9]+\.md$`),
		regexp.MustCompile(`^idea-refute-[0-9]+\.md$`),
		regexp.MustCompile(`^focused-review-[0-9]+\.md$`),
	}
)

// Dirs returns the three lifecycle folder paths for kind and id under every root in roots.
func Dirs(kind, id string, roots []string) []string {
	out := make([]string, 0, len(roots)*len(trailFolders))
	for _, r := range roots {
		for _, f := range trailFolders {
			out = append(out, r+"/"+kind+"/"+f+id)
		}
	}
	return out
}

// IsDoc reports whether filename name is an item's main markdown document (excluding reviews, refutes, and metadata).
func IsDoc(name string) bool {
	if !strings.HasSuffix(name, ".md") || strings.Contains(name, "/") {
		return false
	}
	if nonDocNames[name] {
		return false
	}
	for _, re := range nonDocPatterns {
		if re.MatchString(name) {
			return false
		}
	}
	return !strings.HasPrefix(name, "stream-")
}

// ParseLog parses git log --no-renames TrailFormat --name-status output for files directly inside dirs accepted by want.
func ParseLog(logText string, dirs []string, want func(name string) bool) []Commit {
	inDir := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		inDir[d] = true
	}
	out := make([]Commit, 0)
	var (
		sha      string
		ts       int64
		subject  string
		author   string
		email    string
		trailers []string
		parents  []string
		order    int
	)
	for _, line := range strings.Split(logText, "\n") {
		if line == "" {
			continue
		}
		if m := trailHeaderRe.FindStringSubmatch(line); m != nil {
			sha = m[1]
			ts, _ = strconv.ParseInt(m[2], 10, 64)
			subject = m[3]
			author = ""
			email = ""
			trailers = nil
			parents = nil
			continue
		}
		if strings.HasPrefix(line, "@A") {
			author = line[2:]
			continue
		}
		if strings.HasPrefix(line, "@E") {
			email = line[2:]
			continue
		}
		if strings.HasPrefix(line, "@P") {
			parents = trailHexRe.FindAllString(line[2:], -1)
			continue
		}
		if strings.HasPrefix(line, "@T") {
			raw := line[2:]
			if raw == "" {
				trailers = []string{}
			} else {
				vals := make([]string, 0)
				for _, part := range strings.Split(raw, "\x1f") {
					if part != "" {
						vals = append(vals, part)
					}
				}
				trailers = vals
			}
			continue
		}
		if m := trailChangeRe.FindStringSubmatch(line); m != nil {
			status, path := m[1], m[2]
			slash := strings.LastIndexByte(path, '/')
			if slash <= 0 {
				continue
			}
			dir, name := path[:slash], path[slash+1:]
			if inDir[dir] && want(name) {
				order++
				out = append(out, Commit{
					SHA:      sha,
					Time:     ts,
					Subject:  subject,
					Status:   status,
					Path:     path,
					Order:    order,
					Doc:      IsDoc(name),
					Author:   author,
					Email:    email,
					Trailers: trailers,
					Parents:  parents,
				})
			}
		}
	}
	return out
}

func newestFirst(commits []Commit) []Commit {
	sorted := make([]Commit, len(commits))
	copy(sorted, commits)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Time != sorted[j].Time {
			return sorted[i].Time > sorted[j].Time
		}
		return sorted[i].Order < sorted[j].Order
	})
	return sorted
}

func walkCommits(commits []Commit, step func(group []Commit, before, after, dirs int)) {
	sorted := newestFirst(commits)
	present := make(map[string]map[string]bool)
	i := len(sorted) - 1
	for i >= 0 {
		sha := sorted[i].SHA
		group := make([]Commit, 0, 2)
		for i >= 0 && sorted[i].SHA == sha {
			group = append(group, sorted[i])
			i--
		}
		before := make(map[string]int)
		beforeKeys := make([]string, 0)
		for _, pass := range []string{"D", "A"} {
			for _, c := range group {
				if c.Doc && c.Status == pass {
					key := c.ID
					set := present[key]
					if set == nil {
						set = make(map[string]bool)
						present[key] = set
					}
					if _, exists := before[key]; !exists {
						before[key] = len(set)
						beforeKeys = append(beforeKeys, key)
					}
					if pass == "A" {
						set[c.Path] = true
					} else {
						delete(set, c.Path)
					}
				}
			}
		}
		for _, key := range beforeKeys {
			b := before[key]
			set := present[key]
			folders := make(map[string]bool)
			for p := range set {
				if slash := strings.LastIndexByte(p, '/'); slash > 0 {
					folders[p[:slash]] = true
				}
			}
			step(group, b, len(set), len(folders))
		}
	}
}

// Life returns the last life of commits (newest first) starting from the last 0->1 document transition and its start commit.
func Life(commits []Commit) ([]Commit, *Commit) {
	var start *Commit
	walkCommits(commits, func(group []Commit, before, after, _ int) {
		if before == 0 && after > 0 {
			c := group[0]
			start = &c
		}
	})
	sorted := newestFirst(commits)
	if start == nil {
		return sorted, nil
	}
	out := make([]Commit, 0, len(sorted))
	added := make(map[int]bool)
	for idx, c := range sorted {
		out = append(out, c)
		added[idx] = true
		if c.SHA == start.SHA {
			for j, d := range sorted {
				if d.SHA == start.SHA && !added[j] {
					out = append(out, d)
					added[j] = true
				}
			}
			break
		}
	}
	return out, start
}

// Since narrows a newest-first life to begin at its newest commit accepted by starts when newer than start.
func Since(lived []Commit, start *Commit, starts func(Commit) bool) ([]Commit, *Commit) {
	for i, c := range lived {
		if starts(c) {
			if start != nil && c.SHA == start.SHA {
				return lived, start
			}
			out := make([]Commit, 0, i+1)
			for j := 0; j < len(lived); j++ {
				if j <= i || lived[j].SHA == c.SHA {
					out = append(out, lived[j])
				}
			}
			chosen := c
			return out, &chosen
		}
	}
	return lived, start
}

// Ambiguous reports whether two folders held a document for the same ID simultaneously after any commit.
func Ambiguous(commits []Commit) bool {
	found := false
	walkCommits(commits, func(_ []Commit, _, _, dirs int) {
		if dirs > 1 {
			found = true
		}
	})
	return found
}

// OldestAdd returns the earliest commit in commits with status "A", or nil when none exists.
func OldestAdd(commits []Commit) *Commit {
	sorted := newestFirst(commits)
	for i := len(sorted) - 1; i >= 0; i-- {
		if sorted[i].Status == "A" {
			c := sorted[i]
			return &c
		}
	}
	return nil
}

// NamedIDs returns the leading run of tracker IDs named after "tracker: new " in subject.
func NamedIDs(subject string) []string {
	rest, ok := strings.CutPrefix(subject, "tracker: new ")
	if !ok {
		return []string{}
	}
	out := make([]string, 0)
	for _, word := range strings.Fields(rest) {
		m := trailNamedRe.FindStringSubmatch(word)
		if m == nil {
			break
		}
		out = append(out, m[1])
	}
	return out
}

// Capture finds the newest non-deletion "tracker: new" commit naming the commit's ID, or falls back to oldest add / earliest commit.
func Capture(commits []Commit) (*Commit, bool) {
	sorted := newestFirst(commits)
	for _, c := range sorted {
		if c.Status != "D" && c.ID != "" {
			for _, nid := range NamedIDs(c.Subject) {
				if nid == c.ID {
					chosen := c
					return &chosen, true
				}
			}
		}
	}
	if oldest := OldestAdd(commits); oldest != nil {
		return oldest, false
	}
	if len(sorted) > 0 {
		last := sorted[len(sorted)-1]
		return &last, false
	}
	return nil, false
}

// Renamed parses every compaction map text and returns the union of renamed IDs, or (nil, false) if any map fails to parse.
func Renamed(maps []string) (map[string]bool, bool) {
	out := make(map[string]bool)
	for _, text := range maps {
		m, ok := ParseMap(text)
		if !ok {
			return nil, false
		}
		for id := range RenamedIn(m) {
			out[id] = true
		}
	}
	return out, true
}

// Resets reports whether a compaction commit starts a new life for id (true if renamed map is unreadable or names id).
func Resets(renamed map[string]bool, ok bool, id string) bool {
	return !ok || renamed[id]
}

// CutFiles finds commits on head that added or modified (not merely moved) any compaction map file.
func CutFiles(ctx context.Context, dir string, env []string, head string) (map[string]string, map[string][]string) {
	args := []string{"log", "-M", "--diff-filter=AM", "--format=@@%H", "--name-only", head, "--"}
	args = append(args, MapFiles...)
	out, _, code, err := cli.GitRun(ctx, dir, env, args...)
	cuts := make(map[string]string)
	files := make(map[string][]string)
	if err != nil || code != 0 {
		return cuts, files
	}
	sha := ""
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		if m := trailCutSHARe.FindStringSubmatch(line); m != nil {
			sha = m[1]
			continue
		}
		if sha != "" {
			if _, exists := cuts[sha]; !exists {
				cuts[sha] = line
			}
			files[sha] = append(files[sha], line)
		}
	}
	return cuts, files
}

// CutTrail cuts commits to the item's last life, optionally resetting on compaction commits accepted by resets.
func CutTrail(commits []Commit, cuts map[string]string, resets func(sha string) bool) ([]Commit, []Cut) {
	lived, start := Life(commits)
	lived, start = Since(lived, start, func(c Commit) bool {
		if !c.Doc {
			return false
		}
		if _, isCut := cuts[c.SHA]; !isCut {
			return false
		}
		return resets == nil || resets(c.SHA)
	})
	notes := make([]Cut, 0, 1)
	if start != nil {
		if f, isCut := cuts[start.SHA]; isCut {
			short := start.SHA
			if len(short) > 7 {
				short = short[:7]
			}
			notes = append(notes, Cut{SHA: short, File: f})
		}
	}
	return lived, notes
}

// LifeOf extracts one item's life from commits, setting ID to id, applying compaction cuts, and filtering by want.
func LifeOf(commits []Commit, id string, cuts map[string]string, want func(name string) bool, resets func(sha string) bool) ([]Commit, []Cut) {
	mine := make([]Commit, len(commits))
	for i, c := range commits {
		c.ID = id
		mine[i] = c
	}
	lived, notes := CutTrail(mine, cuts, resets)
	out := make([]Commit, 0, len(lived))
	for _, c := range lived {
		base := c.Path
		if slash := strings.LastIndexByte(base, '/'); slash >= 0 {
			base = base[slash+1:]
		}
		if want(base) {
			out = append(out, c)
		}
	}
	return out, notes
}

func renamesAtCommit(ctx context.Context, dir string, env []string, sha string) (map[string]bool, bool) {
	args := []string{"diff-tree", "--root", "-r", "--no-renames", "--diff-filter=AM", "--name-only", "--no-commit-id", sha, "--"}
	args = append(args, MapFiles...)
	listed, _, code, err := cli.GitRun(ctx, dir, env, args...)
	if err != nil || code != 0 {
		return nil, false
	}
	maps := make([]string, 0)
	for _, file := range strings.Split(listed, "\n") {
		if file == "" {
			continue
		}
		text, _, showCode, showErr := cli.GitRun(ctx, dir, env, "show", sha+":"+file)
		if showErr != nil || showCode != 0 {
			return nil, false
		}
		maps = append(maps, text)
	}
	if len(maps) == 0 {
		return nil, false
	}
	return Renamed(maps)
}

func projectsAtRev(ctx context.Context, dir string, env []string, rev string) (projects.Registry, bool) {
	lsOut, _, lsCode, lsErr := cli.GitRun(ctx, dir, env, "ls-tree", "--name-only", rev, "--", projects.File)
	if lsErr != nil || lsCode != 0 || strings.TrimSpace(lsOut) == "" {
		return projects.Registry{}, false
	}
	showOut, _, showCode, showErr := cli.GitRun(ctx, dir, env, "show", rev+":"+projects.File)
	if showErr != nil || showCode != 0 {
		return projects.Registry{}, false
	}
	reg, err := projects.Parse(showOut)
	if err != nil {
		return projects.Registry{}, false
	}
	return reg, true
}

// LogArgs builds the git log arguments whose output ParseLog reads: the changes under specs on head.
func LogArgs(head string, specs []string, firstParent bool) []string {
	argv := []string{"log", head}
	if firstParent {
		argv = append(argv, "--first-parent")
	}
	argv = append(argv, "--no-renames", TrailFormat, "--name-status", "--")
	return append(argv, specs...)
}

// ReadTrailEnv reads an item's current life on git revision head using explicit env across all current and retired roots.
func ReadTrailEnv(ctx context.Context, dir string, env []string, kind, id string, want func(name string) bool, head string, roots []string, firstParent bool) ([]Commit, []Cut, bool) {
	return ReadTrail(ctx, dir, env, kind, id, want, head, roots, firstParent)
}

// ReadTrail reads an item's current life on git revision head across all current and retired roots.
func ReadTrail(ctx context.Context, dir string, env []string, kind, id string, want func(name string) bool, head string, roots []string, firstParent bool) ([]Commit, []Cut, bool) {
	if _, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--verify", "-q", head); err != nil || code != 0 {
		return nil, nil, false
	}
	within := roots
	if within == nil {
		reg, ok := projectsAtRev(ctx, dir, env, head)
		if !ok {
			return nil, nil, false
		}
		within = reg.AllRoots()
	}
	cuts, _ := CutFiles(ctx, dir, env, head)
	type renameCache struct {
		names map[string]bool
		ok    bool
	}
	cached := make(map[string]renameCache)
	cutsID := func(sha string) bool {
		if _, isCut := cuts[sha]; !isCut {
			return false
		}
		entry, exists := cached[sha]
		if !exists {
			names, ok := renamesAtCommit(ctx, dir, env, sha)
			entry = renameCache{names: names, ok: ok}
			cached[sha] = entry
		}
		return Resets(entry.names, entry.ok, id)
	}
	dirs := Dirs(kind, id, within)
	logOut, _, _, _ := cli.GitRun(ctx, dir, env, LogArgs(head, dirs, firstParent)...)
	keep := func(name string) bool {
		return IsDoc(name) || want(name)
	}
	all := ParseLog(logOut, dirs, keep)
	out, cutNotes := LifeOf(all, id, cuts, want, cutsID)
	return out, cutNotes, true
}
