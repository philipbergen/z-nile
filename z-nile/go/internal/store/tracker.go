package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"znile/internal/frontmatter"
	"znile/internal/fsx"
	"znile/internal/projects"
)

// Kind distinguishes issue items from raft items.
type Kind string

// Kind constants identify tracker item kinds.
const (
	KindIssue Kind = "issue"
	KindRaft  Kind = "raft"
)

// State represents the lifecycle directory of a tracker item.
type State string

// State constants identify tracker lifecycle directories.
const (
	StateBacklog State = "backlog"
	StateActive  State = "active"
	StateDone    State = "done"
)

var (
	stateOrder = []State{StateBacklog, StateActive, StateDone}
	stateDirs  = map[State]string{
		StateBacklog: "",
		StateActive:  "active/",
		StateDone:    "done/",
	}
	typeForPrefix = map[string]string{
		"f": "feature",
		"d": "defect",
		"c": "chore",
	}
	prefixForType = map[string]string{
		"feature": "f",
		"defect":  "d",
		"chore":   "c",
	}
)

// Item describes one located tracker issue or raft on disk.
type Item struct {
	ID    string
	Kind  Kind
	State State
	Dir   string
	Doc   string
	Slug  string
	Root  string
}

// Snapshot is an immutable single-pass in-memory view of a tracker's issues and rafts.
type Snapshot struct {
	BaseDir       string
	Issues        []Item
	Rafts         []Item
	Docs          map[string]string
	Front         map[string]map[string]string
	MembersByRaft map[string][]Item
	ByID          map[string]Item
}

type snapshotCtxKey struct{}

// WithSnapshot attaches snap to ctx so downstream tracker callers can reuse it without rescanning disk.
func WithSnapshot(ctx context.Context, snap *Snapshot) context.Context {
	if snap == nil {
		return ctx
	}
	return context.WithValue(ctx, snapshotCtxKey{}, snap)
}

// SnapshotFrom returns the Snapshot attached to ctx, or nil when none is present.
func SnapshotFrom(ctx context.Context) *Snapshot {
	if ctx == nil {
		return nil
	}
	snap, _ := ctx.Value(snapshotCtxKey{}).(*Snapshot)
	return snap
}

// Tracker locates and reads tracker items across all project roots under BaseDir.
type Tracker struct {
	BaseDir  string
	Registry projects.Registry
	snap     *Snapshot
}

// WithSnapshot returns a shallow copy of t that serves reads from snap when its BaseDir matches.
func (t *Tracker) WithSnapshot(snap *Snapshot) *Tracker {
	cp := *t
	if snap != nil && filepath.Clean(snap.BaseDir) == filepath.Clean(t.baseDir()) {
		cp.snap = snap
	} else {
		cp.snap = nil
	}
	return &cp
}

func (t *Tracker) activeSnap() *Snapshot {
	if t == nil || t.snap == nil {
		return nil
	}
	if filepath.Clean(t.snap.BaseDir) == filepath.Clean(t.baseDir()) {
		return t.snap
	}
	return nil
}

func isFourDigits(s string) bool {
	if len(s) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// IsIssueID reports whether id matches [fdc]NNNN.
func IsIssueID(id string) bool {
	if len(id) != 5 {
		return false
	}
	switch id[0] {
	case 'f', 'd', 'c':
		return isFourDigits(id[1:])
	default:
		return false
	}
}

// IsRaftID reports whether id matches RNNNN.
func IsRaftID(id string) bool {
	return len(id) == 5 && id[0] == 'R' && isFourDigits(id[1:])
}

// KindOf returns KindIssue or KindRaft for a valid tracker ID, or an error.
func KindOf(id string) (Kind, error) {
	if IsRaftID(id) {
		return KindRaft, nil
	}
	if IsIssueID(id) {
		return KindIssue, nil
	}
	return "", fmt.Errorf("not a tracker id: %s (expected f0010, d0020, c0030 or R0010)", id)
}

// TypeForPrefix maps an issue ID prefix ("f", "d", "c") to its issue type name.
func TypeForPrefix(prefix string) (string, bool) {
	t, ok := typeForPrefix[prefix]
	return t, ok
}

// PrefixForType maps an issue type name ("feature", "defect", "chore") to its ID prefix.
func PrefixForType(typ string) (string, bool) {
	p, ok := prefixForType[typ]
	return p, ok
}

// CanRaftContain reports whether a raft of raftType may contain an issue of issueType.
// Supporting chores may join feature or defect rafts; chore rafts reject features/defects,
// and feature and defect rafts never mix.
func CanRaftContain(raftType, issueType string) bool {
	if raftType == issueType {
		return true
	}
	return (raftType == "feature" || raftType == "defect") && issueType == "chore"
}

// FormatID formats a prefix and integer number as a 4-digit zero-padded tracker ID.
func FormatID(prefix string, n int) string {
	return fmt.Sprintf("%s%04d", prefix, n)
}

// KindDir returns the issues or rafts folder under root for kind.
func KindDir(kind Kind, root string) string {
	if kind == KindRaft {
		return root + "/rafts"
	}
	return root + "/issues"
}

// DirFor returns the repo-relative item directory for kind, state, id, and root.
func DirFor(kind Kind, state State, id, root string) string {
	return KindDir(kind, root) + "/" + stateDirs[state] + id
}

// OpenTracker loads z-nile/projects.toml from baseDir and returns a Tracker for it.
func OpenTracker(baseDir string) (*Tracker, error) {
	if baseDir == "" {
		baseDir = "."
	}
	reg, err := projects.Load(baseDir)
	if err != nil {
		return nil, err
	}
	return NewTracker(baseDir, reg), nil
}

// NewTracker constructs a Tracker for baseDir with the provided project registry.
func NewTracker(baseDir string, reg projects.Registry) *Tracker {
	if baseDir == "" {
		baseDir = "."
	}
	return &Tracker{BaseDir: baseDir, Registry: reg}
}

// Roots returns the active tracker roots in registry order.
func (t *Tracker) Roots() []string {
	return t.Registry.Roots()
}

func (t *Tracker) baseDir() string {
	if t.BaseDir == "" {
		return "."
	}
	return t.BaseDir
}

func (t *Tracker) resolveRel(relPath string) (string, error) {
	if relPath == "" {
		return "", errors.New("tracker path is empty")
	}
	if strings.HasPrefix(relPath, "/") || strings.HasPrefix(relPath, "\\") || filepath.IsAbs(relPath) {
		return "", fmt.Errorf("tracker path must be relative: %s", relPath)
	}
	for _, seg := range strings.Split(filepath.ToSlash(relPath), "/") {
		if seg == ".." {
			return "", fmt.Errorf("tracker path escapes base directory: %s", relPath)
		}
	}
	absBase, err := filepath.Abs(t.baseDir())
	if err != nil {
		return "", fmt.Errorf("resolve base directory %s: %w", t.baseDir(), err)
	}
	absTarget, err := filepath.Abs(filepath.Join(absBase, filepath.FromSlash(relPath)))
	if err != nil {
		return "", fmt.Errorf("resolve tracker path %s: %w", relPath, err)
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("tracker path escapes base directory: %s", relPath)
	}
	return absTarget, nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func (t *Tracker) docIn(relDir, id string) (string, error) {
	relDoc := relDir + "/" + id + ".md"
	absDoc, err := t.resolveRel(relDoc)
	if err != nil {
		return "", err
	}
	if isFile(absDoc) {
		return relDoc, nil
	}
	absDir, err := t.resolveRel(relDir)
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", relDir, err)
	}
	prefix := id + "-"
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".md") && len(name) > len(prefix)+len(".md") {
			return "", fmt.Errorf("%s: %s uses the legacy document name; run zn migrate", relDir, name)
		}
	}
	return "", fmt.Errorf("%s has no %s.md", relDir, id)
}

// Find locates item id across all registered roots and states, returning (nil, nil) when absent.
func (t *Tracker) Find(id string) (*Item, error) {
	kind, err := KindOf(id)
	if err != nil {
		return nil, err
	}
	if snap := t.activeSnap(); snap != nil {
		if it, ok := snap.ByID[id]; ok {
			cp := it
			return &cp, nil
		}
		return nil, nil
	}
	type hit struct {
		dir   string
		state State
		root  string
	}
	var found []hit
	for _, root := range t.Roots() {
		for _, state := range stateOrder {
			relDir := DirFor(kind, state, id, root)
			absDir, rerr := t.resolveRel(relDir)
			if rerr != nil {
				return nil, rerr
			}
			if isDir(absDir) {
				found = append(found, hit{dir: relDir, state: state, root: root})
			}
		}
	}
	if len(found) > 1 {
		dirs := make([]string, len(found))
		for i, f := range found {
			dirs[i] = f.dir
		}
		return nil, fmt.Errorf("duplicate id %s: %s", id, strings.Join(dirs, ", "))
	}
	if len(found) == 0 {
		return nil, nil
	}
	f := found[0]
	doc, err := t.docIn(f.dir, id)
	if err != nil {
		return nil, err
	}
	fm, err := t.ReadFront(doc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", doc, err)
	}
	slug, ok := fm.Get("slug")
	if !ok || slug == "" {
		return nil, fmt.Errorf("%s has no slug: in its frontmatter; add slug: <kebab-case-words>", doc)
	}
	return &Item{
		ID:    id,
		Kind:  kind,
		State: f.state,
		Dir:   f.dir,
		Doc:   doc,
		Slug:  slug,
		Root:  f.root,
	}, nil
}

// Get locates item id or returns an error if it does not exist.
func (t *Tracker) Get(id string) (*Item, error) {
	item, err := t.Find(id)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, fmt.Errorf("no such tracker item: %s", id)
	}
	return item, nil
}

func (t *Tracker) scanItem(relDir, name string, kind Kind, state State, root string) (Item, string, *frontmatter.Document, error) {
	doc, err := t.docIn(relDir, name)
	if err != nil {
		return Item{}, "", nil, err
	}
	absPath, err := t.resolveRel(doc)
	if err != nil {
		return Item{}, "", nil, err
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return Item{}, "", nil, fmt.Errorf("%s: read %s: %w", doc, doc, err)
	}
	raw := string(data)
	fm, err := frontmatter.Parse(raw)
	if err != nil {
		return Item{}, "", nil, fmt.Errorf("%s: %w", doc, err)
	}
	slug, ok := fm.Get("slug")
	if !ok || slug == "" {
		return Item{}, "", nil, fmt.Errorf("%s has no slug: in its frontmatter; add slug: <kebab-case-words>", doc)
	}
	return Item{
		ID:    name,
		Kind:  kind,
		State: state,
		Dir:   relDir,
		Doc:   doc,
		Slug:  slug,
		Root:  root,
	}, raw, fm, nil
}

// Snapshot scans every registered root and state once for both issues and rafts, reading each document once.
func (t *Tracker) Snapshot() (*Snapshot, error) {
	snap := &Snapshot{
		BaseDir:       t.baseDir(),
		Issues:        make([]Item, 0),
		Rafts:         make([]Item, 0),
		Docs:          make(map[string]string),
		Front:         make(map[string]map[string]string),
		MembersByRaft: make(map[string][]Item),
		ByID:          make(map[string]Item),
	}
	seen := make(map[string]string)
	for _, kind := range []Kind{KindIssue, KindRaft} {
		for _, root := range t.Roots() {
			for _, state := range stateOrder {
				relBase := KindDir(kind, root) + "/" + stateDirs[state]
				absBase, err := t.resolveRel(strings.TrimSuffix(relBase, "/"))
				if err != nil {
					return nil, err
				}
				if !isDir(absBase) {
					continue
				}
				entries, err := os.ReadDir(absBase)
				if err != nil {
					return nil, fmt.Errorf("read %s: %w", relBase, err)
				}
				for _, e := range entries {
					name := e.Name()
					var valid bool
					if kind == KindRaft {
						valid = IsRaftID(name)
					} else {
						valid = IsIssueID(name)
					}
					if !valid {
						continue
					}
					if !e.IsDir() && !isDir(filepath.Join(absBase, name)) {
						continue
					}
					relDir := relBase + name
					if prev, dup := seen[name]; dup {
						return nil, fmt.Errorf("duplicate id %s: %s, %s", name, prev, relDir)
					}
					seen[name] = relDir
					item, raw, fm, err := t.scanItem(relDir, name, kind, state, root)
					if err != nil {
						return nil, err
					}
					snap.ByID[name] = item
					snap.Docs[item.Doc] = raw
					snap.Front[name] = fm.Fields
					if kind == KindRaft {
						snap.Rafts = append(snap.Rafts, item)
					} else {
						snap.Issues = append(snap.Issues, item)
						if r, ok := fm.Get("raft"); ok && r != "" {
							snap.MembersByRaft[r] = append(snap.MembersByRaft[r], item)
						}
					}
				}
			}
		}
	}
	sort.Slice(snap.Issues, func(i, j int) bool { return snap.Issues[i].ID < snap.Issues[j].ID })
	sort.Slice(snap.Rafts, func(i, j int) bool { return snap.Rafts[i].ID < snap.Rafts[j].ID })
	for r := range snap.MembersByRaft {
		list := snap.MembersByRaft[r]
		sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	}
	return snap, nil
}

// All returns every item of kind across all registered roots and states, sorted by ID.
func (t *Tracker) All(kind Kind) ([]Item, error) {
	if snap := t.activeSnap(); snap != nil {
		src := snap.Issues
		if kind == KindRaft {
			src = snap.Rafts
		}
		out := make([]Item, len(src))
		copy(out, src)
		return out, nil
	}
	out := make([]Item, 0)
	seen := make(map[string]string)
	for _, root := range t.Roots() {
		for _, state := range stateOrder {
			relBase := KindDir(kind, root) + "/" + stateDirs[state]
			absBase, err := t.resolveRel(strings.TrimSuffix(relBase, "/"))
			if err != nil {
				return nil, err
			}
			if !isDir(absBase) {
				continue
			}
			entries, err := os.ReadDir(absBase)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", relBase, err)
			}
			for _, e := range entries {
				name := e.Name()
				var valid bool
				if kind == KindRaft {
					valid = IsRaftID(name)
				} else {
					valid = IsIssueID(name)
				}
				if !valid {
					continue
				}
				if !e.IsDir() && !isDir(filepath.Join(absBase, name)) {
					continue
				}
				relDir := relBase + name
				if prev, dup := seen[name]; dup {
					return nil, fmt.Errorf("duplicate id %s: %s, %s", name, prev, relDir)
				}
				seen[name] = relDir
				item, _, _, err := t.scanItem(relDir, name, kind, state, root)
				if err != nil {
					return nil, err
				}
				out = append(out, item)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// FrontMap returns the pre-parsed frontmatter map for id when backed by a Snapshot.
func (t *Tracker) FrontMap(id string) (map[string]string, bool) {
	if snap := t.activeSnap(); snap != nil {
		fm, ok := snap.Front[id]
		return fm, ok
	}
	return nil, false
}

// ReadFront reads and parses the frontmatter document at repo-relative relPath.
func (t *Tracker) ReadFront(relPath string) (*frontmatter.Document, error) {
	if snap := t.activeSnap(); snap != nil {
		if raw, ok := snap.Docs[relPath]; ok {
			return frontmatter.Parse(raw)
		}
	}
	absPath, err := t.resolveRel(relPath)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", relPath, err)
	}
	return frontmatter.Parse(string(data))
}

// SetFront updates key to value in the frontmatter of relPath and writes it atomically via fsx.ReplaceFile.
func (t *Tracker) SetFront(relPath, key, value string) error {
	absPath, err := t.resolveRel(relPath)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", relPath, err)
	}
	doc, err := frontmatter.Parse(string(data))
	if err != nil {
		return fmt.Errorf("%s: %w", relPath, err)
	}
	if err := doc.Set(key, value); err != nil {
		return fmt.Errorf("%s: %w", relPath, err)
	}
	return fsx.ReplaceFile(absPath, doc.Bytes(), 0o644)
}

// TypeOf returns the issue type for an issue item or the frontmatter type (default "?") for a raft item.
func (t *Tracker) TypeOf(item Item) (string, error) {
	if item.Kind == KindIssue {
		if len(item.ID) == 0 {
			return "", errors.New("issue item has empty ID")
		}
		typ, ok := TypeForPrefix(item.ID[:1])
		if !ok {
			return "", fmt.Errorf("unknown issue prefix in %s", item.ID)
		}
		return typ, nil
	}
	fm, err := t.ReadFront(item.Doc)
	if err != nil {
		return "", err
	}
	if typ, ok := fm.Get("type"); ok && typ != "" {
		return typ, nil
	}
	return "?", nil
}

// Members returns all issue items whose raft frontmatter field equals raftID, sorted by ID.
func (t *Tracker) Members(raftID string) ([]Item, error) {
	if snap := t.activeSnap(); snap != nil {
		src := snap.MembersByRaft[raftID]
		out := make([]Item, len(src))
		copy(out, src)
		return out, nil
	}
	out := make([]Item, 0)
	seen := make(map[string]string)
	for _, root := range t.Roots() {
		for _, state := range stateOrder {
			relBase := KindDir(KindIssue, root) + "/" + stateDirs[state]
			absBase, err := t.resolveRel(strings.TrimSuffix(relBase, "/"))
			if err != nil {
				return nil, err
			}
			if !isDir(absBase) {
				continue
			}
			entries, err := os.ReadDir(absBase)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", relBase, err)
			}
			for _, e := range entries {
				name := e.Name()
				if !IsIssueID(name) {
					continue
				}
				if !e.IsDir() && !isDir(filepath.Join(absBase, name)) {
					continue
				}
				relDir := relBase + name
				if prev, dup := seen[name]; dup {
					return nil, fmt.Errorf("duplicate id %s: %s, %s", name, prev, relDir)
				}
				seen[name] = relDir
				item, _, fm, err := t.scanItem(relDir, name, KindIssue, state, root)
				if err != nil {
					return nil, err
				}
				if r, ok := fm.Get("raft"); ok && r == raftID {
					out = append(out, item)
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// NextNumber returns the next multiple of 10 above the highest number in All(kind) and extra.
func (t *Tracker) NextNumber(kind Kind, extra []string) (int, error) {
	items, err := t.All(kind)
	if err != nil {
		return 0, err
	}
	maxNum := 0
	for _, it := range items {
		if n, err := strconv.Atoi(it.ID[1:]); err == nil && n > maxNum {
			maxNum = n
		}
	}
	for _, id := range extra {
		if len(id) >= 2 {
			if n, err := strconv.Atoi(id[1:]); err == nil && n > maxNum {
				maxNum = n
			}
		}
	}
	return ((maxNum / 10) + 1) * 10, nil
}

// NextAbove returns one above the highest number of kind in All(kind) and matching otherIDs.
func (t *Tracker) NextAbove(kind Kind, otherIDs []string) (int, error) {
	items, err := t.All(kind)
	if err != nil {
		return 0, err
	}
	maxNum := 0
	for _, it := range items {
		if n, err := strconv.Atoi(it.ID[1:]); err == nil && n > maxNum {
			maxNum = n
		}
	}
	for _, id := range otherIDs {
		var ok bool
		if kind == KindRaft {
			ok = IsRaftID(id)
		} else {
			ok = IsIssueID(id)
		}
		if ok {
			if n, err := strconv.Atoi(id[1:]); err == nil && n > maxNum {
				maxNum = n
			}
		}
	}
	return maxNum + 1, nil
}
