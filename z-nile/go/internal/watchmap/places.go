package watchmap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"syscall"

	"znile/internal/projects"
)

// libraryHome is the library every place maps (c0185): its two folders are each home's own input already, so they
// are never a mount.
const libraryHome = "arcade"

// Place is one Rojo project file at the top of a home: its name there and every node it maps, paths repo-relative.
type Place struct {
	File  string
	Roots []gameRoot
}

// Owns reports whether one of the place's mapped folders is file or holds it.
func (p Place) Owns(file string) bool {
	for _, g := range p.Roots {
		if file == g.path || strings.HasPrefix(file, g.path+"/") {
			return true
		}
	}
	return false
}

// PlacesOf reads the *.project.json files at the top of home (repo-relative; "." for the root) through r:
// default.project.json first, then the others by name. A file that is not JSON with a tree is an error naming it.
func PlacesOf(r Reader, home string) ([]Place, error) {
	names, err := r.ReadDir(home)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return nil, nil // no such home at this tree
		}
		return nil, fmt.Errorf("%s: %w", home, err)
	}
	files := []string{}
	for _, n := range names {
		if strings.HasSuffix(n, ".project.json") && r.IsFile(join(home, n)) {
			files = append(files, n)
		}
	}
	sort.Slice(files, func(i, j int) bool {
		a, b := files[i] == "default.project.json", files[j] == "default.project.json"
		if a != b {
			return a
		}
		return files[i] < files[j]
	})
	out := []Place{}
	for _, f := range files {
		raw, err := r.ReadFile(join(home, f))
		var project struct {
			Tree map[string]any `json:"tree"`
		}
		if err != nil || json.Unmarshal([]byte(raw), &project) != nil || project.Tree == nil {
			return nil, fmt.Errorf("%s is not a project file (JSON with a tree)", join(home, f))
		}
		roots := []gameRoot{}
		mappings(project.Tree, "", &roots)
		for i := range roots {
			roots[i].path = normalize(join(home, roots[i].path))
		}
		sortRoots(roots)
		out = append(out, Place{File: f, Roots: roots})
	}
	return out, nil
}

// OwnerOf is the place a file of home resolves its @game requires through: default.project.json when it maps the file
// or when no other place does, else the first other place by name that maps it (c0648).
func OwnerOf(places []Place, file string) (Place, bool) {
	if len(places) == 0 {
		return Place{}, false
	}
	if places[0].File == "default.project.json" && places[0].Owns(file) {
		return places[0], true
	}
	for _, p := range places {
		if p.File != "default.project.json" && p.Owns(file) {
			return p, true
		}
	}
	if places[0].File == "default.project.json" {
		return places[0], true
	}
	return Place{}, false
}

// Mount is a folder (repo-relative) of the Mounted project's home that File, a project file at the top of the Mounter
// project's Home, maps.
type Mount struct{ Mounter, Home, File, Mounted, Folder string }

// Mounts is every mount of the registry's homes, sorted: a $path of a home's top-level project file that leads into
// another registered home's folder, the library's and the root's excepted. Any project file that does not read is an
// error: the callers fail closed on it.
func Mounts(r Reader, reg projects.Registry) ([]Mount, error) {
	out := []Mount{}
	for _, p := range reg.Projects {
		if p.Home == "." {
			continue
		}
		places, err := PlacesOf(r, p.Home)
		if err != nil {
			return nil, err
		}
		for _, pl := range places {
			for _, g := range pl.Roots {
				if g.path == p.Home || strings.HasPrefix(g.path, p.Home+"/") {
					continue
				}
				for _, q := range reg.Projects {
					if q.Home == "." || q.Name == p.Name || q.Name == libraryHome {
						continue
					}
					if g.path == q.Home || strings.HasPrefix(g.path, q.Home+"/") {
						out = append(out, Mount{Mounter: p.Name, Home: p.Home, File: pl.File, Mounted: q.Name, Folder: g.path})
					}
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Mounter != b.Mounter {
			return a.Mounter < b.Mounter
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Folder < b.Folder
	})
	return out, nil
}

// MountedHomes is names with every project one of them mounts or is mounted by, sorted, each once.
func MountedHomes(names []string, mounts []Mount) []string {
	in := map[string]bool{}
	for _, n := range names {
		in[n] = true
	}
	out := append([]string{}, names...)
	for _, m := range mounts {
		if in[m.Mounter] {
			out = append(out, m.Mounted)
		}
		if in[m.Mounted] {
			out = append(out, m.Mounter)
		}
	}
	return Unique(out)
}

// MountedFolders is the folders the project files of mounter map in other homes, each once, sorted; with file given,
// only that project file's.
func MountedFolders(mounts []Mount, mounter, file string) []string {
	out := []string{}
	for _, m := range mounts {
		if m.Mounter == mounter && (file == "" || m.File == file) {
			out = append(out, m.Folder)
		}
	}
	return Unique(out)
}

// PlaceDirs is a project file of a home other than default.project.json and the src/ folders only it maps,
// home-relative.
type PlaceDirs struct {
	File string
	Dirs []string
}

// ExtraDirs is, for each place of home but default.project.json, the folders under src/ it maps that
// default.project.json neither maps nor holds, and that exist (isDir, repo-relative): the gate type-checks each against
// that place's own sourcemap (c0648). Folders of another home are that home's to check.
func ExtraDirs(places []Place, home string, isDir func(string) bool) []PlaceDirs {
	var dflt *Place
	for i := range places {
		if places[i].File == "default.project.json" {
			dflt = &places[i]
		}
	}
	prefix := ""
	if home != "." {
		prefix = home + "/"
	}
	out := []PlaceDirs{}
	for _, pl := range places {
		if pl.File == "default.project.json" {
			continue
		}
		dirs := []string{}
		for _, g := range pl.Roots {
			if !strings.HasPrefix(g.path, prefix+"src/") || !isDir(g.path) {
				continue
			}
			if dflt != nil && dflt.Owns(g.path) {
				continue
			}
			dirs = append(dirs, strings.TrimPrefix(g.path, prefix))
		}
		if dirs = Unique(dirs); len(dirs) > 0 {
			out = append(out, PlaceDirs{File: pl.File, Dirs: dirs})
		}
	}
	return out
}

// RevReader reads the tree of rev in the repository at root, paths repo-relative: one git ls-tree per folder, and
// cat-file per file. A path the tree lacks reads as absent; a git failure (a rev that does not resolve, an unreadable
// object) is an error from ReadDir, never an absent folder.
func RevReader(ctx context.Context, root string, env []string, rev string) Reader {
	listed := map[string]map[string]string{} // folder -> entry name -> git object type
	list := func(dir string) (map[string]string, error) {
		if dir == "" {
			dir = "."
		}
		if got, ok := listed[dir]; ok {
			return got, nil
		}
		args := []string{"ls-tree", "-z", "--full-tree", rev}
		if dir != "." {
			args = append(args, "--", dir+"/")
		}
		out, stderr, code, err := runGit(ctx, root, env, args...)
		if err != nil || code != 0 {
			return nil, fmt.Errorf("git ls-tree %s %s failed: %s", rev, dir, strings.TrimSpace(stderr))
		}
		entries := map[string]string{}
		for _, line := range strings.Split(out, "\x00") {
			meta, name, ok := strings.Cut(line, "\t")
			if fields := strings.Fields(meta); ok && len(fields) == 3 {
				entries[path.Base(name)] = fields[1]
			}
		}
		listed[dir] = entries
		return entries, nil
	}
	kind := func(p string) string {
		entries, err := list(path.Dir(p))
		if err != nil {
			return ""
		}
		return entries[path.Base(p)]
	}
	return Reader{
		IsDir:  func(p string) bool { return kind(p) == "tree" },
		IsFile: func(p string) bool { return kind(p) == "blob" },
		ReadDir: func(p string) ([]string, error) {
			entries, err := list(p)
			if err != nil {
				return nil, err
			}
			if len(entries) == 0 {
				return nil, fs.ErrNotExist // git holds no empty folder
			}
			names := []string{}
			for name := range entries {
				names = append(names, name)
			}
			sort.Strings(names)
			return names, nil
		},
		ReadFile: func(p string) (string, error) {
			out, _, code, err := runGit(ctx, root, env, "cat-file", "blob", rev+":"+p)
			if err != nil || code != 0 {
				return "", fmt.Errorf("git cat-file %s:%s failed", rev, p)
			}
			return out, nil
		},
	}
}

func join(home, rel string) string {
	if home == "." || home == "" {
		return rel
	}
	return home + "/" + rel
}

func sortRoots(roots []gameRoot) {
	sort.Slice(roots, func(i, j int) bool {
		a, b := roots[i].instance, roots[j].instance
		if len(a) != len(b) {
			return len(a) > len(b)
		}
		return a < b
	})
}
