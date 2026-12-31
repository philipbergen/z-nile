package trackerindex

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"znile/internal/projects"
)

var layerBranchRefRe = regexp.MustCompile(`^(R[0-9]{4}/[0-9]+/([fdc][0-9]{4}))$`)

type packedRefsCacheEntry struct {
	mtimeNs int64
	size    int64
	refs    map[string]string
}

var (
	packedMu    sync.RWMutex
	packedCache = map[string]packedRefsCacheEntry{}
)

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

func loadPackedRefs(gitCommonDir string) map[string]string {
	path := filepath.Join(gitCommonDir, "packed-refs")
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return nil
	}
	mtimeNs := st.ModTime().UnixNano()
	size := st.Size()

	packedMu.RLock()
	entry, ok := packedCache[path]
	packedMu.RUnlock()
	if ok && entry.mtimeNs == mtimeNs && entry.size == size {
		return entry.refs
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	refs := make(map[string]string, 64)
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") {
			continue
		}
		sha, name, ok := strings.Cut(line, " ")
		if !ok || !isHexOID(sha) || name == "" {
			continue
		}
		refs[name] = sha
	}

	packedMu.Lock()
	if len(packedCache) > 64 {
		packedCache = map[string]packedRefsCacheEntry{}
	}
	packedCache[path] = packedRefsCacheEntry{
		mtimeNs: mtimeNs,
		size:    size,
		refs:    refs,
	}
	packedMu.Unlock()
	return refs
}

// ReadRefFast resolves ref in gitCommonDir by reading loose refs first and falling back to packed-refs without spawning git.
func ReadRefFast(gitCommonDir, ref string) (string, bool) {
	if gitCommonDir == "" || ref == "" || strings.Contains(ref, "..") {
		return "", false
	}
	cur := ref
	for depth := 0; depth < 8; depth++ {
		loosePath := filepath.Join(gitCommonDir, filepath.FromSlash(cur))
		raw, err := os.ReadFile(loosePath)
		if err == nil {
			val := strings.TrimSpace(string(raw))
			if target, ok := strings.CutPrefix(val, "ref:"); ok {
				cur = strings.TrimSpace(target)
				if cur == "" || strings.Contains(cur, "..") {
					return "", false
				}
				continue
			}
			if isHexOID(val) {
				return val, true
			}
			return "", false
		}
		if packed := loadPackedRefs(gitCommonDir); packed != nil {
			if sha, ok := packed[cur]; ok && isHexOID(sha) {
				return sha, true
			}
		}
		return "", false
	}
	return "", false
}

// ReadWorktreeBranchFast returns the short local branch name checked out in gitDir (e.g. "R0336/1/f0617"),
// or "" if HEAD is detached or unreadable, without spawning git.
func ReadWorktreeBranchFast(gitDir string) string {
	if gitDir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return ""
	}
	val := strings.TrimSpace(string(raw))
	target, ok := strings.CutPrefix(val, "ref:")
	if !ok {
		return ""
	}
	target = strings.TrimSpace(target)
	if branch, ok := strings.CutPrefix(target, "refs/heads/"); ok {
		return branch
	}
	return ""
}

// RefEntry pairs a git commit OID with its short branch name (e.g. "main", "origin/R0336/1/f0617").
type RefEntry struct {
	SHA  string
	Name string
}

// ReadAllRefsFast lists all local (refs/heads/*) and origin (refs/remotes/origin/*) branch refs
// from loose files and packed-refs without spawning git, matching `git for-each-ref --format="%(objectname) %(refname:short)"`.
func ReadAllRefsFast(gitCommonDir string) []RefEntry {
	if gitCommonDir == "" {
		return nil
	}
	byFull := make(map[string]string, 64)
	if packed := loadPackedRefs(gitCommonDir); packed != nil {
		for name, sha := range packed {
			if strings.HasPrefix(name, "refs/heads/") || strings.HasPrefix(name, "refs/remotes/origin/") {
				byFull[name] = sha
			}
		}
	}
	for _, prefix := range []string{"refs/heads", "refs/remotes/origin"} {
		base := filepath.Join(gitCommonDir, filepath.FromSlash(prefix))
		_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, rerr := filepath.Rel(gitCommonDir, p)
			if rerr != nil {
				return nil
			}
			refName := filepath.ToSlash(rel)
			if sha, ok := ReadRefFast(gitCommonDir, refName); ok {
				byFull[refName] = sha
			}
			return nil
		})
	}
	names := make([]string, 0, len(byFull))
	for k := range byFull {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]RefEntry, 0, len(names))
	for _, full := range names {
		short := full
		if s, ok := strings.CutPrefix(full, "refs/heads/"); ok {
			short = s
		} else if s, ok := strings.CutPrefix(full, "refs/remotes/"); ok {
			short = s
		}
		out = append(out, RefEntry{SHA: byFull[full], Name: short})
	}
	return out
}

// ReadWorktreeHEADFast resolves the checkout's own HEAD commit OID without spawning git.
// It reads HEAD from gitDir on step 0 and resolves symbolic ref targets against commonDir
// (loose refs then packed-refs), failing closed if HEAD cannot be resolved.
func ReadWorktreeHEADFast(gitDir, commonDir string) (string, bool) {
	if gitDir == "" || commonDir == "" {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return "", false
	}
	val := strings.TrimSpace(string(raw))
	if target, ok := strings.CutPrefix(val, "ref:"); ok {
		target = strings.TrimSpace(target)
		if target == "" || strings.Contains(target, "..") {
			return "", false
		}
		if sha, ok := ReadRefFast(commonDir, target); ok {
			return sha, true
		}
		if gitDir != commonDir {
			if sha, ok := ReadRefFast(gitDir, target); ok {
				return sha, true
			}
		}
		return "", false
	}
	if isHexOID(val) {
		return val, true
	}
	return "", false
}

// ReadTargetMainFast resolves the canonical main branch commit OID in commonDir without spawning git,
// checking refs/remotes/<remote>/main first and falling back to refs/heads/main for local-only repos.
func ReadTargetMainFast(commonDir, remote string) (string, bool) {
	if commonDir == "" {
		return "", false
	}
	if remote == "" {
		remote = "origin"
	}
	if sha, ok := ReadRefFast(commonDir, "refs/remotes/"+remote+"/main"); ok {
		return sha, true
	}
	if sha, ok := ReadRefFast(commonDir, "refs/heads/main"); ok {
		return sha, true
	}
	return "", false
}

func normalizeDirKey(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(real)
	}
	return filepath.Clean(abs)
}

func parseCeilingDirs(ceilingEnv string) map[string]bool {
	if ceilingEnv == "" {
		return nil
	}
	out := map[string]bool{}
	for _, part := range filepath.SplitList(ceilingEnv) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out[filepath.Clean(part)] = true
		out[normalizeDirKey(part)] = true
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ResolveGitDirs locates the enclosing git checkout starting at startDir without spawning git,
// stopping at GIT_CEILING_DIRECTORIES boundaries and the filesystem root. It returns the
// checkout's gitDir, its shared commonDir, and the worktree root directory.
func ResolveGitDirs(startDir, ceilingEnv string) (gitDir, commonDir, worktreeRoot string) {
	if startDir == "" {
		return "", "", ""
	}
	cur, err := filepath.Abs(startDir)
	if err != nil {
		cur = filepath.Clean(startDir)
	}
	ceilings := parseCeilingDirs(ceilingEnv)
	isCeiling := func(dir string) bool {
		if len(ceilings) == 0 {
			return false
		}
		return ceilings[filepath.Clean(dir)] || ceilings[normalizeDirKey(dir)]
	}
	for step := 0; ; step++ {
		if step > 0 && isCeiling(cur) {
			return "", "", ""
		}
		dotGit := filepath.Join(cur, ".git")
		if st, err := os.Stat(dotGit); err == nil {
			if st.IsDir() {
				return dotGit, dotGit, cur
			}
			raw, rerr := os.ReadFile(dotGit)
			if rerr != nil {
				return "", "", ""
			}
			line := strings.TrimSpace(string(raw))
			gd, ok := strings.CutPrefix(line, "gitdir:")
			if !ok {
				return "", "", ""
			}
			gd = strings.TrimSpace(gd)
			if !filepath.IsAbs(gd) {
				gd = filepath.Join(cur, gd)
			}
			gd = filepath.Clean(gd)
			cd := gd
			if comm, cerr := os.ReadFile(filepath.Join(gd, "commondir")); cerr == nil {
				rel := strings.TrimSpace(string(comm))
				if rel != "" {
					if filepath.IsAbs(rel) {
						cd = filepath.Clean(rel)
					} else {
						cd = filepath.Clean(filepath.Join(gd, rel))
					}
				}
			}
			return gd, cd, cur
		}
		if isCeiling(cur) {
			return "", "", ""
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", "", ""
		}
		cur = parent
	}
}

// ResolveGitCommonDir returns the physical .git common directory for repoRoot without spawning git.
func ResolveGitCommonDir(repoRoot string) string {
	_, commonDir, _ := ResolveGitDirs(repoRoot, os.Getenv("GIT_CEILING_DIRECTORIES"))
	return commonDir
}

// ComputeRefsSig hashes all refs under refs/heads and refs/remotes/origin from loose files and packed-refs without spawning git.
func ComputeRefsSig(gitCommonDir string) string {
	if gitCommonDir == "" {
		return ""
	}
	seen := make(map[string]string, 64)
	if packed := loadPackedRefs(gitCommonDir); packed != nil {
		for name, sha := range packed {
			if strings.HasPrefix(name, "refs/heads/") || strings.HasPrefix(name, "refs/remotes/origin/") {
				seen[name] = sha
			}
		}
	}
	for _, prefix := range []string{"refs/heads", "refs/remotes/origin"} {
		base := filepath.Join(gitCommonDir, filepath.FromSlash(prefix))
		_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, rerr := filepath.Rel(gitCommonDir, p)
			if rerr != nil {
				return nil
			}
			refName := filepath.ToSlash(rel)
			if sha, ok := ReadRefFast(gitCommonDir, refName); ok {
				seen[refName] = sha
			}
			return nil
		})
	}
	if len(seen) == 0 {
		return ""
	}
	names := make([]string, 0, len(seen))
	for k := range seen {
		names = append(names, k)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, k := range names {
		_, _ = h.Write([]byte(k))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(seen[k]))
		_, _ = h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}

// ComputeWorktreesSig hashes lightweight stat metadata of waiting-design files under .worktree/{prep-*,R*} without spawning git.
func ComputeWorktreesSig(repoRoot string, projs []projects.Project) string {
	return computeWorktreesSigTargeted(repoRoot, projs, nil)
}

func computeWorktreesSigTargeted(repoRoot string, projs []projects.Project, snap *Snapshot) string {
	if repoRoot == "" {
		return ""
	}
	wtBase := filepath.Join(repoRoot, ".worktree")
	wtEntries, err := os.ReadDir(wtBase)
	if err != nil || len(wtEntries) == 0 {
		return ""
	}
	type wtName struct {
		name string
		path string
	}
	var activeWTs []wtName
	for _, e := range wtEntries {
		name := e.Name()
		if !e.IsDir() {
			continue
		}
		if strings.HasPrefix(name, "prep-") || isRaftID(name) {
			activeWTs = append(activeWTs, wtName{name: name, path: filepath.Join(wtBase, name)})
		}
	}
	if len(activeWTs) == 0 {
		return ""
	}
	sort.Slice(activeWTs, func(i, j int) bool { return activeWTs[i].name < activeWTs[j].name })

	roots := make([]string, 0, len(projs))
	for _, p := range projs {
		roots = append(roots, p.Root)
	}
	if len(roots) == 0 {
		roots = []string{".trackers/z-nile"}
	}

	h := sha256.New()
	var buf [64]byte
	writeStat := func(label string, st os.FileInfo) {
		_, _ = h.Write([]byte(label))
		_, _ = h.Write([]byte{'='})
		b := strconv.AppendInt(buf[:0], st.ModTime().UnixNano(), 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, st.Size(), 10)
		b = append(b, '\n')
		_, _ = h.Write(b)
	}

	// Build targeted issue set per worktree from snap so warm hits stat only the active prep/raft/waiting issues
	// instead of statting all 200-800+ unchanged issue folders in every worktree.
	statIssueDir := func(root, sub, dir, id string) {
		itemDir := filepath.Join(dir, id)
		if ist, ierr := os.Stat(itemDir); ierr == nil {
			writeStat(root+"/"+sub+"/"+id, ist)
		}
		for _, fname := range []string{id + ".md", "guesses.md", "approval.md", "check.sh", "rework.md"} {
			if fst, ferr := os.Stat(filepath.Join(itemDir, fname)); ferr == nil {
				writeStat(root+"/"+sub+"/"+id+"/"+fname, fst)
			}
		}
		if entries, derr := os.ReadDir(itemDir); derr == nil {
			for _, de := range entries {
				if de.IsDir() {
					continue
				}
				name := de.Name()
				if reviewFileRe.MatchString(name) || refuteFileRe.MatchString(name) {
					if fst, ferr := os.Stat(filepath.Join(itemDir, name)); ferr == nil {
						writeStat(root+"/"+sub+"/"+id+"/"+name, fst)
					}
				}
			}
		}
		accDir := filepath.Join(itemDir, "acceptance")
		if accEntries, aerr := os.ReadDir(accDir); aerr == nil {
			for _, ae := range accEntries {
				if !ae.IsDir() && strings.HasSuffix(ae.Name(), ".spec.luau") {
					if fst, ferr := os.Stat(filepath.Join(accDir, ae.Name())); ferr == nil {
						writeStat(root+"/"+sub+"/"+id+"/acceptance/"+ae.Name(), fst)
					}
				}
			}
		}
	}

	for _, wt := range activeWTs {
		_, _ = h.Write([]byte("wt:" + wt.name + "\n"))
		// Check worktree HEAD / gitdir index mtime if present.
		if dotRaw, derr := os.ReadFile(filepath.Join(wt.path, ".git")); derr == nil {
			if gd, ok := strings.CutPrefix(strings.TrimSpace(string(dotRaw)), "gitdir:"); ok {
				gd = strings.TrimSpace(gd)
				if !filepath.IsAbs(gd) {
					gd = filepath.Join(wt.path, gd)
				}
				if headSt, herr := os.Stat(filepath.Join(gd, "HEAD")); herr == nil {
					writeStat("HEAD", headSt)
				}
				if idxSt, ierr := os.Stat(filepath.Join(gd, "index")); ierr == nil {
					writeStat("index", idxSt)
				}
			}
		}
		var targeted map[string]bool
		if snap != nil {
			targeted = make(map[string]bool)
			for _, w := range snap.WorktreeApprovals {
				if w.Place == "worktree "+wt.name || w.Branch == wt.name {
					targeted[w.ID] = true
				}
			}
			if slug, ok := strings.CutPrefix(wt.name, "prep-"); ok && slug != "" {
				for _, it := range snap.Items {
					if it != nil && it.Kind == "issue" && it.Slug == slug {
						targeted[it.ID] = true
					}
				}
			} else if isRaftID(wt.name) {
				for _, mid := range snap.Members[wt.name] {
					targeted[mid] = true
				}
			}
		}
		var targetIDs []string
		if targeted != nil {
			targetIDs = make([]string, 0, len(targeted))
			for id := range targeted {
				targetIDs = append(targetIDs, id)
			}
			sort.Strings(targetIDs)
		}
		for _, root := range roots {
			for _, sub := range []string{"issues", "issues/active"} {
				dir := filepath.Join(wt.path, filepath.FromSlash(root), filepath.FromSlash(sub))
				dirSt, derr := os.Stat(dir)
				if derr != nil || !dirSt.IsDir() {
					continue
				}
				writeStat(root+"/"+sub, dirSt)
				if targeted != nil {
					for _, id := range targetIDs {
						statIssueDir(root, sub, dir, id)
					}
					continue
				}
				entries, rerr := os.ReadDir(dir)
				if rerr != nil {
					continue
				}
				for _, e := range entries {
					id := e.Name()
					if !isIssueID(id) || !e.IsDir() {
						continue
					}
					statIssueDir(root, sub, dir, id)
				}
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}

// LayerBranchRef pairs a layer branch short name (Rxxxx/<n>/<id>) with its resolved commit OID.
type LayerBranchRef struct {
	Branch string
	SHA    string
}

func parseLayerBranchRefName(refName string) (branch, raft, id string, ok bool) {
	switch {
	case strings.HasPrefix(refName, "refs/heads/"):
		branch = strings.TrimPrefix(refName, "refs/heads/")
	case strings.HasPrefix(refName, "refs/remotes/origin/"):
		branch = strings.TrimPrefix(refName, "refs/remotes/origin/")
	default:
		return "", "", "", false
	}
	m := layerBranchRefRe.FindStringSubmatch(branch)
	if m == nil {
		return "", "", "", false
	}
	raft, _, _ = strings.Cut(branch, "/")
	return branch, raft, m[2], true
}

func collectLayerBranchRefsFast(gitCommonDir string) (byBranch map[string]LayerBranchRef, byID map[string]LayerBranchRef, byRaftIssue map[[2]string]string) {
	if gitCommonDir == "" {
		return nil, nil, nil
	}
	byFull := make(map[string]string)
	if packed := loadPackedRefs(gitCommonDir); packed != nil {
		for name, sha := range packed {
			if _, _, _, ok := parseLayerBranchRefName(name); ok {
				byFull[name] = sha
			}
		}
	}
	for _, prefix := range []string{"refs/remotes/origin", "refs/heads"} {
		base := filepath.Join(gitCommonDir, filepath.FromSlash(prefix))
		_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, rerr := filepath.Rel(gitCommonDir, p)
			if rerr != nil {
				return nil
			}
			refName := filepath.ToSlash(rel)
			if _, _, _, ok := parseLayerBranchRefName(refName); !ok {
				return nil
			}
			if sha, ok := ReadRefFast(gitCommonDir, refName); ok {
				byFull[refName] = sha
			}
			return nil
		})
	}
	fullNames := make([]string, 0, len(byFull))
	for name := range byFull {
		fullNames = append(fullNames, name)
	}
	sort.Strings(fullNames)

	// Because "refs/heads/" sorts before "refs/remotes/origin/", local refs always precede remote refs
	// and branches within each scope are visited in ascending lexicographic order.
	byBranch = make(map[string]LayerBranchRef, len(fullNames))
	byID = make(map[string]LayerBranchRef, len(fullNames))
	byRaftIssue = make(map[[2]string]string, len(fullNames))
	for _, refName := range fullNames {
		branch, raft, id, ok := parseLayerBranchRefName(refName)
		if !ok {
			continue
		}
		ref := LayerBranchRef{Branch: branch, SHA: byFull[refName]}
		if _, exists := byBranch[branch]; !exists {
			byBranch[branch] = ref
		}
		if _, exists := byID[id]; !exists {
			byID[id] = ref
		}
		rk := [2]string{raft, id}
		if _, exists := byRaftIssue[rk]; !exists {
			byRaftIssue[rk] = branch
		}
	}
	return byBranch, byID, byRaftIssue
}

// ReadLayerBranchRefsFast maps issue IDs to their layer branch names and resolved SHAs by reading
// loose and packed refs under refs/heads/ and refs/remotes/origin/ without spawning git.
func ReadLayerBranchRefsFast(gitCommonDir string) map[string]LayerBranchRef {
	_, byID, _ := collectLayerBranchRefsFast(gitCommonDir)
	return byID
}

// ReadLayerBranchesFast maps issue IDs to their layer branch names (Rxxxx/<n>/<id>) by reading
// loose and packed refs under refs/heads/ and refs/remotes/origin/ without spawning git.
func ReadLayerBranchesFast(gitCommonDir string) map[string]string {
	refs := ReadLayerBranchRefsFast(gitCommonDir)
	if refs == nil {
		return nil
	}
	out := make(map[string]string, len(refs))
	for id, ref := range refs {
		out[id] = ref.Branch
	}
	return out
}
