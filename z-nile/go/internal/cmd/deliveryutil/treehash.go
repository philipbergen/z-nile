package deliveryutil

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
)

// TreeEntry represents one parsed record from git ls-tree -z --full-tree.
type TreeEntry struct {
	Mode string
	Kind string
	SHA  string
	Name string
}

var (
	treeHashSharedPins = []string{
		".luaurc",
		"rokit.toml",
		"scripts",
		"selene.toml",
		"stylua.toml",
		"zn",
	}
	treeHashRegularMode = map[string]bool{
		"100644": true,
		"100755": true,
	}
	treeHashTrackerSubtrees = map[string]bool{
		"issues": true,
		"rafts":  true,
	}
	treeHashTrackerFiles = map[string]bool{
		"tributaries.toml": true,
		"model-consent.md": true,
	}
	treeHashZnileTrackerFiles = map[string]bool{
		".trackers/next":         true,
		".trackers/watch-passed": true,
		"z-nile/next":            true,
		"z-nile/watch-passed":    true,
	}
	lsTreeRecordRe = regexp.MustCompile(`^(\d+) ([A-Za-z]+) ([0-9a-fA-F]+)\t(.+)$`)

	selectSharedFullRes = []*regexp.Regexp{
		regexp.MustCompile(`^zn$`),
		regexp.MustCompile(`^scripts/`),
		regexp.MustCompile(`^\.luaurc$`),
		regexp.MustCompile(`^rokit\.toml$`),
		regexp.MustCompile(`^selene\.toml$`),
		regexp.MustCompile(`^stylua\.toml$`),
	}
	selectHomeFullRes = []*regexp.Regexp{
		regexp.MustCompile(`^tests/lib/`),
		regexp.MustCompile(`^tests/run\.luau$`),
		regexp.MustCompile(`^tests/meta/`),
		regexp.MustCompile(`^scripts/`),
		regexp.MustCompile(`^\.luaurc$`),
		regexp.MustCompile(`^[^/]*\.project\.json$`),
	}
	selectOldRootsRes = []*regexp.Regexp{
		regexp.MustCompile(`^tests/`),
		regexp.MustCompile(`^tracker/`),
		regexp.MustCompile(`^src/`),
		regexp.MustCompile(`^src$`),
		regexp.MustCompile(`^default\.project\.json$`),
		regexp.MustCompile(`^lobby\.project\.json$`),
	}
)

// ParseTree parses NUL- or newline-delimited git ls-tree output, failing closed on empty or malformed input.
func ParseTree(text string) ([]TreeEntry, bool) {
	if text == "" {
		return nil, false
	}
	sep := "\n"
	if strings.ContainsRune(text, '\x00') {
		sep = "\x00"
	}
	out := make([]TreeEntry, 0)
	for _, rec := range strings.Split(text, sep) {
		if rec == "" {
			continue
		}
		m := lsTreeRecordRe.FindStringSubmatch(rec)
		if m == nil {
			return nil, false
		}
		out = append(out, TreeEntry{
			Mode: m[1],
			Kind: m[2],
			SHA:  m[3],
			Name: m[4],
		})
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// IsTrackerEntry reports whether entry is known tracker-only metadata ignored by blast-radius digests.
func IsTrackerEntry(entry TreeEntry, roots []string) bool {
	if treeHashZnileTrackerFiles[entry.Name] {
		return entry.Kind == "blob" && treeHashRegularMode[entry.Mode]
	}
	for _, r := range roots {
		prefix := r + "/"
		if strings.HasPrefix(entry.Name, prefix) {
			rel := entry.Name[len(prefix):]
			if !strings.Contains(rel, "/") {
				if entry.Kind == "tree" && treeHashTrackerSubtrees[rel] {
					return true
				}
				if entry.Kind == "blob" && treeHashRegularMode[entry.Mode] && treeHashTrackerFiles[rel] {
					return true
				}
			}
			return false
		}
	}
	return false
}

// TouchesUnowned reports whether any path lies outside every registered non-root project's home and tracker root.
func TouchesUnowned(paths []string, reg projects.Registry) bool {
	for _, p := range paths {
		owned := false
		for _, proj := range reg.Projects {
			if proj.Home != "." {
				if strings.HasPrefix(p, proj.Home+"/") || strings.HasPrefix(p, proj.Root+"/") {
					owned = true
					break
				}
			}
		}
		if !owned {
			return true
		}
	}
	return false
}

// BlastPaths builds the sorted deduplicated pathspecs for one git ls-tree -z --full-tree blast-radius read.
func BlastPaths(raftProject string, reg projects.Registry, extra any) []string {
	wholeRepo := false
	if raftProject == "" || raftProject == "z-nile" {
		wholeRepo = true
	} else {
		rp, ok := reg.Named(raftProject)
		if !ok || rp.Home == "." {
			wholeRepo = true
		}
	}
	var extraList []string
	switch v := extra.(type) {
	case string:
		if v != "" {
			wholeRepo = true
		}
	case []string:
		extraList = v
		for _, name := range v {
			ep, ok := reg.Named(name)
			if name == "z-nile" || !ok || ep.Home == "." {
				wholeRepo = true
				break
			}
		}
	}

	seen := make(map[string]bool)
	out := make([]string, 0)
	addUnique := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	addProject := func(p projects.Project) {
		if p.Home == "." {
			return
		}
		rootInsideHome := strings.HasPrefix(p.Root, p.Home+"/")
		if p.Name == "z-nile" {
			addUnique("z-nile/")
			if rootInsideHome {
				addUnique(p.Root + "/")
			}
		} else if rootInsideHome {
			addUnique(p.Home + "/")
			addUnique(p.Root + "/")
		} else {
			addUnique(p.Home)
		}
	}
	addUnifiedTrackers := func() {
		hasUnified := false
		for _, p := range reg.Projects {
			if strings.HasPrefix(p.Root, ".trackers/") {
				hasUnified = true
				addUnique(p.Root + "/")
			}
		}
		if hasUnified {
			addUnique(".trackers/")
		}
	}

	znProj, hasZn := reg.Named("z-nile")
	if wholeRepo {
		addUnique(".")
		addUnique("z-nile/")
		if !hasZn || strings.HasPrefix(znProj.Root, "z-nile/") {
			addUnique("z-nile/.tracker/")
		}
		for _, p := range reg.Projects {
			addProject(p)
		}
		addUnifiedTrackers()
		sort.Strings(out)
		return out
	}

	homes := map[string]bool{raftProject: true}
	for _, name := range extraList {
		homes[name] = true
	}
	if homes["arcade"] {
		for _, p := range reg.Projects {
			if p.Name != "z-nile" && p.Home != "." {
				homes[p.Name] = true
			}
		}
	} else if _, hasArcade := reg.Named("arcade"); hasArcade {
		homes["arcade"] = true
	}

	for _, pin := range treeHashSharedPins {
		addUnique(pin)
	}
	addUnique("z-nile/")
	if !hasZn || strings.HasPrefix(znProj.Root, "z-nile/") {
		addUnique("z-nile/.tracker/")
	}
	for name := range homes {
		if p, ok := reg.Named(name); ok {
			addProject(p)
		}
	}
	addUnifiedTrackers()
	if !homes["pickman"] {
		if _, hasPickman := reg.Named("pickman"); hasPickman {
			addUnique("pickman/tests/meta/architecture.spec.luau")
		}
	}
	sort.Strings(out)
	return out
}

// Digest formats the canonical NUL-delimited surface digest over non-tracker entries, failing closed when empty.
func Digest(entries []TreeEntry, roots []string) (string, bool) {
	byName := make(map[string]string, len(entries))
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !IsTrackerEntry(e, roots) {
			if _, exists := byName[e.Name]; !exists {
				names = append(names, e.Name)
			}
			byName[e.Name] = e.Mode + " " + e.Kind + " " + e.SHA + "\t" + e.Name
		}
	}
	if len(names) == 0 {
		return "", false
	}
	sort.Strings(names)
	lines := make([]string, len(names))
	for i, name := range names {
		lines[i] = byName[name]
	}
	return strings.Join(lines, "\x00"), true
}

// BlastRadius computes the canonical blast-radius surface digest at rev, returning ("", false) on any failure.
func BlastRadius(ctx context.Context, env guardutil.Env, rev, raftProject string, reg projects.Registry, extra any) (string, bool) {
	if rev == "" {
		return "", false
	}
	e := env.Normalized()
	paths := BlastPaths(raftProject, reg, extra)
	args := make([]string, 0, len(paths)+5)
	args = append(args, "ls-tree", "-z", "--full-tree", rev, "--")
	args = append(args, paths...)
	stdout, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, args...)
	if err != nil || code != 0 || stdout == "" {
		return "", false
	}
	parsed, ok := ParseTree(stdout)
	if !ok {
		return "", false
	}
	return Digest(parsed, reg.Roots())
}

// StaticProjects computes the projects whose static stages changed paths affect (matching z-nile/lib/select.luau:staticProjects).
func StaticProjects(reg projects.Registry, changed []string) (projectsList []string, all bool) {
	type homeEntry struct {
		name   string
		prefix string
	}
	homes := make([]homeEntry, 0, len(reg.Projects))
	rootOwners := make(map[string]string, len(reg.Projects))
	rootHome := ""
	if rp, ok := reg.RootProject(); ok {
		rootHome = rp.Name
	}
	for _, p := range reg.Projects {
		prefix := ""
		if p.Home != "." {
			prefix = p.Home + "/"
		}
		homes = append(homes, homeEntry{name: p.Name, prefix: prefix})
		if p.Root != projects.Legacy {
			rootOwners[p.Root] = p.Name
		}
	}
	roots := reg.Roots()

	homeOf := func(p string) *homeEntry {
		var best *homeEntry
		for i := range homes {
			h := &homes[i]
			if strings.HasPrefix(p, h.prefix) && (best == nil || len(h.prefix) > len(best.prefix)) {
				best = h
			}
		}
		return best
	}
	forces := func(p string) string {
		for _, r := range roots {
			if strings.HasPrefix(p, r+"/") {
				return ""
			}
		}
		for _, re := range selectSharedFullRes {
			if re.MatchString(p) {
				return "all"
			}
		}
		if strings.HasPrefix(p, ".agents/") || strings.HasPrefix(p, ".claude/") {
			return "z-nile"
		}
		if h := homeOf(p); h != nil && (h.prefix != "" || h.name == rootHome) {
			rel := p[len(h.prefix):]
			for _, re := range selectHomeFullRes {
				if re.MatchString(rel) {
					return h.name
				}
			}
			if h.name == "z-nile" &&
				!strings.HasPrefix(p, "z-nile/tests/") &&
				!strings.HasPrefix(p, "z-nile/skills/") &&
				!strings.HasSuffix(p, ".md") {
				return h.name
			}
		}
		if rootHome != "" {
			if _, _, inRoot := projects.RootOf(p, roots); strings.HasPrefix(p, "tracker/") && !inRoot {
				return "z-nile"
			}
		} else {
			_, _, inRoot := projects.RootOf(p, roots)
			for _, re := range selectOldRootsRes {
				if re.MatchString(p) && !inRoot {
					return "z-nile"
				}
			}
		}
		return ""
	}
	rootProject := func(p string) string {
		r, _, okRoot := projects.RootOf(p, roots)
		if !okRoot {
			return ""
		}
		owner := rootOwners[r]
		if owner == "" {
			if r == projects.RootTracker && rootHome != "" {
				owner = rootHome
			} else if f, okF := projects.FolderOf(r); okF {
				owner = f
			}
		}
		for _, h := range homes {
			if h.name == owner {
				return h.name
			}
		}
		return ""
	}
	isSharedInfra := func(p string) bool {
		for _, re := range selectSharedFullRes {
			if re.MatchString(p) {
				return true
			}
		}
		return strings.HasPrefix(p, ".claude/") ||
			strings.HasPrefix(p, ".agents/") ||
			p == ".trackers" ||
			strings.HasPrefix(p, ".trackers/")
	}
	projectOf := func(p string) string {
		if rp := rootProject(p); rp != "" {
			return rp
		}
		if isSharedInfra(p) {
			return ""
		}
		if h := homeOf(p); h != nil && (h.prefix != "" || h.name == rootHome) {
			return h.name
		}
		return ""
	}

	seen := make(map[string]bool)
	order := make([]string, 0)
	add := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			order = append(order, name)
		}
	}
	for _, p := range changed {
		f := forces(p)
		if f == "all" {
			return nil, true
		}
		add(projectOf(p))
		add(f)
	}
	sort.Strings(order)
	return order, false
}
