package audit

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/outcomes"
	"znile/internal/projects"
	"znile/internal/trackerfmt"
)

// TreeCache caches git blob bytes by lowercase hex object ID across revisions of one audit comparison.
type TreeCache struct {
	blobs map[string][]byte
}

// NewTreeCache returns an empty TreeCache for reuse across OpenTree calls on the same repository.
func NewTreeCache() *TreeCache {
	return &TreeCache{blobs: make(map[string][]byte)}
}

// GitTree is a read-only in-memory view of one git commit or tree object for audit and membership checks.
type GitTree struct {
	src *gitTreeSource
}

type gitTreeEntry struct {
	mode string
	typ  string
	oid  string
}

type lsTreeRecord struct {
	mode string
	typ  string
	oid  string
	path string
}

type gitTreeSource struct {
	dir         string
	entries     map[string]gitTreeEntry
	dirs        map[string][]DirEntry
	childSeen   map[string]map[string]bool
	allFiles    []string
	blobs       map[string][]byte
	preSplitDoc func(id string) (string, bool)
}

func isRegularMode(mode string) bool { return mode == "100644" || mode == "100755" }

func isHexOID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func parseLSTreeZ(raw string) ([]lsTreeRecord, error) {
	if raw == "" {
		return nil, nil
	}
	if !strings.HasSuffix(raw, "\x00") {
		return nil, fmt.Errorf("ls-tree output is not NUL-terminated")
	}
	recs := strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
	out := make([]lsTreeRecord, 0, len(recs))
	for _, rec := range recs {
		tab := strings.IndexByte(rec, '\t')
		if tab < 0 {
			return nil, fmt.Errorf("ls-tree record missing tab separator: %q", rec)
		}
		head, path := rec[:tab], rec[tab+1:]
		if path == "" {
			return nil, fmt.Errorf("ls-tree record has empty path: %q", rec)
		}
		fields := strings.Split(head, " ")
		if len(fields) != 3 || fields[0] == "" || fields[1] == "" || !isHexOID(fields[2]) {
			return nil, fmt.Errorf("ls-tree record has malformed header: %q", head)
		}
		out = append(out, lsTreeRecord{
			mode: fields[0],
			typ:  fields[1],
			oid:  strings.ToLower(fields[2]),
			path: path,
		})
	}
	return out, nil
}

func newGitTreeSource(dir string) *gitTreeSource {
	if dir == "" {
		dir = "."
	}
	return &gitTreeSource{
		dir:       dir,
		entries:   make(map[string]gitTreeEntry),
		dirs:      make(map[string][]DirEntry),
		childSeen: make(map[string]map[string]bool),
		blobs:     make(map[string][]byte),
	}
}

func (s *gitTreeSource) addChild(parent, child string, isDir bool) {
	seen := s.childSeen[parent]
	if seen == nil {
		seen = make(map[string]bool)
		s.childSeen[parent] = seen
	}
	if seen[child] {
		return
	}
	seen[child] = true
	s.dirs[parent] = append(s.dirs[parent], DirEntry{Name: child, IsDir: isDir})
}

func (s *gitTreeSource) ensureDir(path string) {
	if _, ok := s.dirs[path]; !ok {
		s.dirs[path] = []DirEntry{}
	}
}

func (s *gitTreeSource) recordPath(path string, isDir bool) {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return
	}
	s.addChild("", parts[0], len(parts) > 1 || isDir)
	for i := 0; i < len(parts)-1; i++ {
		parent := strings.Join(parts[:i+1], "/")
		s.ensureDir(parent)
		s.addChild(parent, parts[i+1], i+1 < len(parts)-1 || isDir)
	}
	if isDir {
		s.ensureDir(path)
	}
}

func (s *gitTreeSource) sortDirs() {
	for parent, entries := range s.dirs {
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
		s.dirs[parent] = entries
	}
}

func (s *gitTreeSource) readFile(rel string) ([]byte, bool) {
	rel = strings.TrimSuffix(rel, "/")
	e, ok := s.entries[rel]
	if !ok || !isRegularMode(e.mode) {
		return nil, false
	}
	b, ok := s.blobs[e.oid]
	return b, ok
}

func (s *gitTreeSource) readDir(rel string) ([]DirEntry, bool) {
	rel = strings.TrimSuffix(rel, "/")
	entries, ok := s.dirs[rel]
	return entries, ok
}

func (s *gitTreeSource) isFile(rel string) bool {
	rel = strings.TrimSuffix(rel, "/")
	e, ok := s.entries[rel]
	return ok && isRegularMode(e.mode)
}

func (s *gitTreeSource) isDir(rel string) bool {
	rel = strings.TrimSuffix(rel, "/")
	_, ok := s.dirs[rel]
	return ok
}

func (s *gitTreeSource) filesUnder(dir string) []string {
	dir = strings.TrimSuffix(dir, "/")
	prefix := dir + "/"
	out := make([]string, 0)
	for _, p := range s.allFiles {
		if p == dir || strings.HasPrefix(p, prefix) {
			out = append(out, p)
		}
	}
	return out
}

func (s *gitTreeSource) tree() Tree {
	return Tree{
		Root:        s.dir,
		ReadFile:    s.readFile,
		ReadDir:     s.readDir,
		IsFile:      s.isFile,
		IsDir:       s.isDir,
		FilesUnder:  s.filesUnder,
		PreSplitDoc: s.preSplitDoc,
	}
}

func lsTree(ctx context.Context, dir string, env []string, recursive bool, rev string, paths []string) ([]lsTreeRecord, error) {
	args := []string{"ls-tree"}
	if recursive {
		args = append(args, "-r")
	}
	args = append(args, "-z", "--full-tree", rev, "--")
	args = append(args, paths...)
	stdout, stderr, code, err := cli.GitRun(ctx, dir, env, args...)
	if err != nil || code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" && err != nil {
			msg = err.Error()
		}
		if msg == "" {
			msg = fmt.Sprintf("exit %d", code)
		}
		return nil, fmt.Errorf("git ls-tree %s: %s", rev, msg)
	}
	return parseLSTreeZ(stdout)
}

// OpenTree opens commit or tree object rev in dir without writing to disk and loads all audited blobs using cache.
func OpenTree(ctx context.Context, dir string, env []string, rev string, cache *TreeCache) (*GitTree, error) {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return nil, fmt.Errorf("invalid revision %q", rev)
	}
	if cache == nil {
		cache = NewTreeCache()
	} else if cache.blobs == nil {
		cache.blobs = make(map[string][]byte)
	}
	src := newGitTreeSource(dir)

	metaPaths := make([]string, 0, 2+len(guardutil.LegacyCounters))
	metaPaths = append(metaPaths, projects.File, guardutil.CounterFile)
	metaPaths = append(metaPaths, guardutil.LegacyCounters...)
	metaRecs, err := lsTree(ctx, src.dir, env, true, rev, metaPaths)
	if err != nil {
		return nil, err
	}
	for _, r := range metaRecs {
		src.entries[r.path] = gitTreeEntry{mode: r.mode, typ: r.typ, oid: r.oid}
		src.recordPath(r.path, r.typ == "tree")
	}

	var regRaw []byte
	hasReg := false
	if pf, ok := src.entries[projects.File]; ok && isRegularMode(pf.mode) {
		if b, hit := cache.blobs[pf.oid]; hit {
			regRaw = b
			hasReg = true
		} else {
			fetched, ferr := gitx.BatchReadEnv(ctx, src.dir, env, rev, []string{projects.File})
			if ferr != nil {
				return nil, ferr
			}
			b, ok := fetched[projects.File]
			if !ok {
				return nil, fmt.Errorf("missing blob %s for %s at %s", pf.oid, projects.File, rev)
			}
			cache.blobs[pf.oid] = b
			regRaw = b
			hasReg = true
		}
		src.blobs[pf.oid] = regRaw
	}
	if !hasReg {
		src.sortDirs()
		return &GitTree{src: src}, nil
	}
	reg, regErr := projects.Parse(string(regRaw))
	if regErr != nil {
		src.sortDirs()
		return &GitTree{src: src}, nil
	}

	rootPaths := make([]string, 0, len(reg.Roots())+len(reg.Retired))
	rootPaths = append(rootPaths, reg.Roots()...)
	rootPaths = append(rootPaths, reg.Retired...)
	if len(rootPaths) > 0 {
		rootRecs, rerr := lsTree(ctx, src.dir, env, true, rev, rootPaths)
		if rerr != nil {
			return nil, rerr
		}
		fileSet := make(map[string]bool, len(rootRecs))
		for _, r := range rootRecs {
			src.entries[r.path] = gitTreeEntry{mode: r.mode, typ: r.typ, oid: r.oid}
			src.recordPath(r.path, r.typ == "tree")
			if r.typ != "tree" {
				fileSet[r.path] = true
			}
		}
		src.allFiles = make([]string, 0, len(fileSet))
		for p := range fileSet {
			src.allFiles = append(src.allFiles, p)
		}
		sort.Strings(src.allFiles)
	}

	accDirs := make([]string, 0, len(reg.Projects))
	for _, p := range reg.Projects {
		if p.Home == "." {
			accDirs = append(accDirs, "tests/acceptance/")
		} else {
			accDirs = append(accDirs, p.Home+"/tests/acceptance/")
		}
	}
	if len(accDirs) > 0 {
		accRecs, aerr := lsTree(ctx, src.dir, env, false, rev, accDirs)
		if aerr != nil {
			return nil, aerr
		}
		for _, r := range accRecs {
			src.recordPath(r.path, r.typ == "tree")
		}
	}

	src.sortDirs()
	found := scanItemsTree(src.tree(), reg)

	rootsCopy := append([]string(nil), reg.Roots()...)
	src.preSplitDoc = func(id string) (string, bool) {
		return preSplitDocFromGitAt(ctx, src.dir, env, rootsCopy, rev, id)
	}

	candidates := make([]string, 0, 1+len(guardutil.LegacyCounters)+len(reg.Roots())+3*len(found))
	candidates = append(candidates, guardutil.CounterFile)
	candidates = append(candidates, guardutil.LegacyCounters...)
	for _, r := range reg.Roots() {
		candidates = append(candidates, r+"/"+outcomes.FileName)
	}
	for _, item := range found {
		candidates = append(candidates, item.Path+"/"+item.ID+".md")
		candidates = append(candidates, item.Path+"/provenance.md")
		if item.Kind == "issue" {
			candidates = append(candidates, item.Path+"/"+trackerfmt.GuessesFile)
		}
	}

	pendingOID := make(map[string]bool)
	oidByPath := make(map[string]string)
	var missingPaths []string
	seenPath := make(map[string]bool, len(candidates))
	for _, p := range candidates {
		if seenPath[p] {
			continue
		}
		seenPath[p] = true
		e, ok := src.entries[p]
		if !ok || !isRegularMode(e.mode) {
			continue
		}
		if b, hit := cache.blobs[e.oid]; hit {
			src.blobs[e.oid] = b
			continue
		}
		if pendingOID[e.oid] {
			continue
		}
		pendingOID[e.oid] = true
		oidByPath[p] = e.oid
		missingPaths = append(missingPaths, p)
	}
	if len(missingPaths) > 0 {
		fetched, ferr := gitx.BatchReadEnv(ctx, src.dir, env, rev, missingPaths)
		if ferr != nil {
			return nil, ferr
		}
		for _, p := range missingPaths {
			b, ok := fetched[p]
			if !ok {
				return nil, fmt.Errorf("missing blob %s for %s at %s", oidByPath[p], p, rev)
			}
			oid := oidByPath[p]
			cache.blobs[oid] = b
			src.blobs[oid] = b
		}
	}
	return &GitTree{src: src}, nil
}

// RunAudit executes the whole-tree tracker audit over the in-memory git tree.
func (t *GitTree) RunAudit() []Problem {
	return RunAuditTree(t.src.tree())
}

// Membership reports raft membership disagreements in the in-memory git tree for the given raft IDs.
func (t *GitTree) Membership(ids []string) ([]string, error) {
	return MembershipTree(t.src.tree(), ids)
}

// ReadFile returns the cached bytes of an audited file loaded into t.
func (t *GitTree) ReadFile(rel string) ([]byte, bool) {
	return t.src.readFile(rel)
}

// HasEntries reports whether t contains any tree or blob entries loaded from its revision.
func (t *GitTree) HasEntries() bool {
	return len(t.src.entries) > 0
}
