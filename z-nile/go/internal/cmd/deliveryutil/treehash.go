package deliveryutil

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
	"znile/internal/watchmap"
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
		"plans":  true,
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
// mounts are the homes' mounts at the tree the paths are read from; nil with mountsOK false (a project file that did not
// read) reads the whole repository.
func BlastPaths(raftProject string, reg projects.Registry, extra any, mounts []watchmap.Mount, mountsOK bool) []string {
	wholeRepo := false
	if raftProject == "" || raftProject == "z-nile" || !mountsOK {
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

	homes := map[string]bool{}
	for _, name := range watchmap.MountedHomes(append([]string{raftProject}, extraList...), mounts) {
		homes[name] = true // a home that mounts another's folders, or whose folders another mounts, goes with it (c0648)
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
	mounts, err := watchmap.Mounts(watchmap.RevReader(ctx, e.RepoRoot, e.Environ, rev), reg)
	paths := BlastPaths(raftProject, reg, extra, mounts, err == nil)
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

// StaticProjects computes the projects whose static stages changed paths affect (watchmap.StaticProjects), with the
// homes' mounts read through r (the tree the registry is from); a project file that does not read is every project.
func StaticProjects(r watchmap.Reader, reg projects.Registry, changed []string) (projectsList []string, all bool) {
	mounts, err := watchmap.Mounts(r, reg)
	if err != nil {
		return nil, true
	}
	return watchmap.StaticProjects(watchmap.BuildRules(reg, mounts), changed)
}
