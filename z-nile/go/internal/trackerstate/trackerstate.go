// Package trackerstate says what counts as tracker state: the one definition behind every guard that lets a change reach main without a
// person, which are the publish broker, the dispatcher's tripwire and its merge gates. It is pure: git is a function the caller passes.
// It catches honest mistakes and casual misbehaviour, not a determined agent of the same operating-system user.
//
// The diff is read raw with renames off, so a rename's source is a deletion it sees, with each side's file mode. A path is tracker state when
//   - it lies under a project root of the registry, or is the id counter;
//   - it is plain ASCII with no component that is empty, ".", ".." or ".git" in any case;
//   - it is a regular file;
//   - it is not git's configuration nor a setting that grants authority;
//   - added, no other path of the resulting tree differs from it only in case, because macOS would overwrite that one.
//
// With Sequestered, an item's check.sh and acceptance/ are judged per item: the same files with the same content before and after, except a
// check.sh whose folder moved, which holds what the move's own rewrite gives. Only an item the base does not have may add them.
package trackerstate

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"znile/internal/publish"
)

const (
	// Counter is the file the id counters live in.
	Counter = ".trackers/next"
	// EmptyTree is git's empty tree: the base of a branch that shares no history with main.
	EmptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

	watchPassed    = ".trackers/watch-passed"
	oldWatchPassed = "z-nile/watch-passed"
	noMode         = "000000"
)

// Tombstone is what a move of the counter leaves at its old places, so an engine from before the move refuses to number.
const Tombstone = publish.Tombstone

var (
	// git's settings and the ones that grant authority, a gate or a limit: never tracker state, in any case
	configNames = map[string]bool{".gitattributes": true, ".gitmodules": true, ".models.toml": true, ".luaurc": true, ".config.luau": true, "approval-rules.toml": true, "model-consent.md": true}
	regular     = map[string]bool{"100644": true, "100755": true}

	rawLine  = regexp.MustCompile(`^:([0-9]+) ([0-9]+) ([0-9a-f]+) ([0-9a-f]+) ([A-Z])[0-9]*\t(.+)$`)
	treeLine = regexp.MustCompile(`^[0-9]+ [a-z]+ ([0-9a-f]+)\t(.+)$`)
	odd      = regexp.MustCompile(`[^A-Za-z0-9._/-]`)
	itemPath = regexp.MustCompile(`^(?:issues/((?:active|done|retired)/)?([fdc][0-9]{4})|rafts/((?:active|done|retired)/)?(R[0-9]{4}))/(.+)$`)
	shaWord  = regexp.MustCompile(`[0-9a-f]+`)
)

// LegacyCounters returns the places the counter had before.
func LegacyCounters() []string { return publish.LegacyCounters() }

// Entry is one path of a raw diff.
type Entry struct {
	OldMode string
	NewMode string
	OldBlob string
	NewBlob string
	Status  string
	Path    string
}

// Tree is a git tree: path -> blob.
type Tree map[string]string

// Options narrow or widen what Judge accepts.
type Options struct {
	Sequestered bool
	Own         map[string]bool          // the items whose sequestered files may change: a gate's own
	Allow       func(path string) bool   // paths accepted beyond the roots
	Only        func(path string) string // why a path is not this caller's, "" when it is
	Base        Tree                     // the tree before; nil for what the entries show
	Result      Tree                     // the tree after
	Read        func(blob string) (string, bool)
}

// Item is the item a path belongs to.
type Item struct {
	ID  string
	Dir string // its folder, with the lifecycle folder it lies in
	Rel string // the path inside it
}

// Git runs git in the repository and returns its output without trailing white space, and whether it succeeded.
type Git func(args ...string) (string, bool)

// ParseRaw reads `git diff-tree -r --raw --no-renames`.
func ParseRaw(text string) ([]Entry, error) {
	var out []Entry
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, ":") {
			continue
		}
		m := rawLine.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("not a raw diff line: %s", line)
		}
		out = append(out, Entry{OldMode: m[1], NewMode: m[2], OldBlob: m[3], NewBlob: m[4], Status: m[5], Path: m[6]})
	}
	return out, nil
}

// ParseTree reads `git ls-tree -r --full-tree`.
func ParseTree(text string) Tree {
	out := Tree{}
	for _, line := range strings.Split(text, "\n") {
		if m := treeLine.FindStringSubmatch(line); m != nil {
			out[m[2]] = m[1]
		}
	}
	return out
}

// IsWatchPassed says whether path is the watch net's pass marker. Judge does not accept it by itself, so an agent's push of one is refused.
func IsWatchPassed(path string) bool { return path == watchPassed || path == oldWatchPassed }

// Under says whether path is tracker state by its place alone.
func Under(path string, roots []string) bool {
	return path == Counter || slices.ContainsFunc(roots, func(r string) bool { return strings.HasPrefix(path, r+"/") })
}

// ItemOf returns the item a path belongs to.
func ItemOf(path string, roots []string) (Item, bool) {
	for _, r := range roots {
		rest, ok := strings.CutPrefix(path, r+"/")
		if !ok {
			continue
		}
		if m := itemPath.FindStringSubmatch(rest); m != nil {
			id, rel := m[2]+m[4], m[5]
			return Item{ID: id, Dir: strings.TrimSuffix(path, "/"+rel), Rel: rel}, true
		}
	}
	return Item{}, false
}

// IsConfig says whether path names git's configuration or a file that grants authority (.models.toml, .luaurc, ...):
// never tracker state.
func IsConfig(path string) bool {
	return configNames[strings.ToLower(path[strings.LastIndex(path, "/")+1:])]
}

// NotPlain says why path is not plain, "" when it is.
func NotPlain(path string) string { return notPlain(path) }

// notPlain says why path is not plain, "" when it is.
func notPlain(path string) string {
	if odd.MatchString(path) {
		return "a character outside ASCII letters, digits, `.`, `_`, `-` and `/`"
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return fmt.Sprintf("a path component %q", part)
		}
	}
	return ""
}

func sequestered(rel string) bool { return rel == "check.sh" || strings.HasPrefix(rel, "acceptance/") }

type held struct{ blob, dir string }

// itemTree is what a tree holds of one item: its sequestered files by their place in it, and the folders it lies in.
type itemTree struct {
	files map[string]held
	dirs  map[string]bool
}

func itemsOf(tree Tree, roots []string) map[string]itemTree {
	out := map[string]itemTree{}
	for path, blob := range tree {
		item, ok := ItemOf(path, roots)
		if !ok {
			continue
		}
		t, known := out[item.ID]
		if !known {
			t = itemTree{files: map[string]held{}, dirs: map[string]bool{}}
			out[item.ID] = t
		}
		t.dirs[item.Dir] = true
		if sequestered(item.Rel) {
			t.files[item.Rel] = held{blob: blob, dir: item.Dir}
		}
	}
	return out
}

// shownTree is the side of a diff the entries show, enough for the per-item rule: files they do not touch are equal.
func shownTree(entries []Entry, after bool) Tree {
	out := Tree{}
	for _, e := range entries {
		mode, blob := e.OldMode, e.OldBlob
		if after {
			mode, blob = e.NewMode, e.NewBlob
		}
		if mode != noMode {
			out[e.Path] = blob
		}
	}
	return out
}

// Judge says why entries are not tracker state against roots, "" when they are. It names the first path it refuses.
func Judge(entries []Entry, roots []string, opts Options) string {
	if opts.Base == nil {
		opts.Base = shownTree(entries, false)
	}
	if opts.Result == nil {
		opts.Result = shownTree(entries, true)
	}
	folded := map[string]int{}
	for path := range opts.Result {
		folded[strings.ToLower(path)]++
	}
	touched := map[string]bool{}
	for _, e := range entries {
		if why := judgeEntry(e, roots, opts, folded); why != "" {
			return why
		}
		item, ok := ItemOf(e.Path, roots)
		if !opts.Sequestered || !ok {
			continue
		}
		if sequestered(strings.ToLower(item.Rel)) && !sequestered(item.Rel) {
			return e.Path + " is a sequestered name in another case"
		}
		if sequestered(item.Rel) && !opts.Own[item.ID] {
			touched[item.ID] = true
		}
	}
	if len(touched) == 0 {
		return ""
	}
	before, after := itemsOf(opts.Base, roots), itemsOf(opts.Result, roots)
	moved := map[string]string{} // where each item of the change went, as the move's own rewrite of check.sh reads it
	for _, e := range entries {
		item, ok := ItemOf(e.Path, roots)
		if !ok || len(after[item.ID].dirs) != 1 {
			continue
		}
		for dir := range after[item.ID].dirs {
			if !before[item.ID].dirs[dir] {
				moved[item.ID] = dir
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(touched)) {
		if was, existed := before[id]; existed {
			if why := judgeItem(id, was, after[id], moved, opts.Read); why != "" {
				return why
			}
		}
	}
	return ""
}

func judgeEntry(e Entry, roots []string, opts Options, folded map[string]int) string {
	if bad := notPlain(e.Path); bad != "" {
		return fmt.Sprintf("%s is not tracker state (%s)", e.Path, bad)
	}
	if !Under(e.Path, roots) && !oldCounterMoves(e, opts) && (opts.Allow == nil || !opts.Allow(e.Path)) {
		return fmt.Sprintf("%s is not tracker state (not under a project root's folder or %s)", e.Path, Counter)
	}
	if configNames[strings.ToLower(e.Path[strings.LastIndex(e.Path, "/")+1:])] {
		return e.Path + " is not tracker state (configuration: git's, or a setting that grants authority)"
	}
	for _, mode := range []string{e.OldMode, e.NewMode} {
		if mode != noMode && !regular[mode] {
			return fmt.Sprintf("%s is not tracker state (mode %s: a link or a submodule)", e.Path, mode)
		}
	}
	if e.Status == "A" && folded[strings.ToLower(e.Path)] > 1 {
		return e.Path + " is not tracker state (another path differs from it only in case)"
	}
	if opts.Only != nil {
		return opts.Only(e.Path)
	}
	return ""
}

// oldCounterMoves says whether e writes a counter at one of its old places in a tree that has not moved it, or leaves the mark of the move.
func oldCounterMoves(e Entry, opts Options) bool {
	if _, newBefore := opts.Base[Counter]; newBefore || e.Status == "D" || !slices.Contains(LegacyCounters(), e.Path) {
		return false
	}
	if _, newAfter := opts.Result[Counter]; !newAfter {
		return true
	}
	blob, ok := opts.Result[e.Path]
	if !ok || opts.Read == nil {
		return false
	}
	text, read := opts.Read(blob)
	return read && (text == Tombstone || text == strings.TrimSuffix(Tombstone, "\n"))
}

func judgeItem(id string, before, after itemTree, moved map[string]string, read func(string) (string, bool)) string {
	if len(after.dirs) > 1 {
		return id + "'s files lie in two folders after the change (its sequestered files may only move with it)"
	}
	for _, rel := range slices.Sorted(maps.Keys(before.files)) {
		was := before.files[rel]
		now, kept := after.files[rel]
		if !kept {
			return fmt.Sprintf("%s/%s is sequestered: a step may move it with its item, never remove it", was.dir, rel)
		}
		if now.blob != was.blob && !(rel == "check.sh" && now.dir != was.dir && rewritten(was.blob, now.blob, moved, read)) {
			return fmt.Sprintf("%s/%s is sequestered: a step may move it with its item, never change it", now.dir, rel)
		}
	}
	for _, rel := range slices.Sorted(maps.Keys(after.files)) {
		if _, known := before.files[rel]; !known {
			return fmt.Sprintf("%s/%s is sequestered: a step may not add one to an item that exists", after.files[rel].dir, rel)
		}
	}
	return ""
}

func rewritten(oldBlob, newBlob string, moved map[string]string, read func(string) (string, bool)) bool {
	if read == nil {
		return false
	}
	was, okOld := read(oldBlob)
	now, okNew := read(newBlob)
	return okOld && okNew && publish.RewriteCheckPaths(was, moved) == now
}

// Check judges the change base..sha with both trees. It says why the change is not tracker state, "" when it is; what git cannot read is
// refused.
func Check(git Git, base, sha string, roots []string, opts Options) string {
	raw, ok := git("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", base, sha)
	if !ok {
		return fmt.Sprintf("could not read the change %s..%s", base, sha)
	}
	entries, err := ParseRaw(raw)
	if err != nil {
		return err.Error()
	}
	before, okBefore := git("ls-tree", "-r", "--full-tree", base)
	after, okAfter := git("ls-tree", "-r", "--full-tree", sha)
	if !okBefore || !okAfter {
		return fmt.Sprintf("could not read the trees of %s..%s", base, sha)
	}
	opts.Base, opts.Result = ParseTree(before), ParseTree(after)
	opts.Read = func(blob string) (string, bool) { return git("cat-file", "blob", blob) }
	return Judge(entries, roots, opts)
}

// CheckEach judges each first-parent commit of from..to against its own parent, by its parent's registry. pass may accept a commit that is
// not tracker state, as a pull request's merge. It says why the first refused commit is refused, "" for none.
func CheckEach(git Git, from, to string, rootsAt func(ref string) ([]string, bool), opts Options, pass func(sha string) bool) string {
	list, ok := git("rev-list", "--reverse", "--first-parent", from+".."+to)
	if !ok {
		return fmt.Sprintf("could not list %s..%s", from, to)
	}
	for _, sha := range shaWord.FindAllString(list, -1) {
		base, registry := EmptyTree, sha
		if parent, has := git("rev-parse", "--verify", "-q", sha+"^1"); has {
			base, registry = parent, parent
		}
		why := "the registry could not be read"
		if roots, read := rootsAt(registry); read {
			why = Check(git, base, sha, roots, opts)
		}
		if why != "" && (pass == nil || !pass(sha)) {
			return sha + ": " + why
		}
	}
	return ""
}
