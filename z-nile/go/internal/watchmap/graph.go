package watchmap

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Graph is the static require graph of a set of Luau files: each file and the repository files it requires.
type Graph struct {
	Files []string
	Deps  map[string][]string
}

// gameRoot is one mapped node of a Rojo project: its instance path and the folder it maps.
type gameRoot struct{ instance, path string }

// resolver answers requires against one checkout, reading each .luaurc chain and project file once.
type resolver struct {
	root    string
	aliases map[string]map[string]string
	games   map[string][]gameRoot
}

func newResolver(root string) *resolver {
	return &resolver{root: root, aliases: map[string]map[string]string{}, games: map[string][]gameRoot{}}
}

func isFile(root, rel string) bool {
	st, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && st.Mode().IsRegular()
}

func isDir(root, rel string) bool {
	st, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil && st.IsDir()
}

// ListLuau is every .luau file under dir, recursively, relative to root and sorted.
func ListLuau(root, dir string) []string {
	out := []string{}
	_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".luau") {
			return nil // an unreadable folder holds no file to list, as in the original
		}
		if rel, err := filepath.Rel(root, p); err == nil {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// normalize applies "." and ".." segments; a ".." that climbs above the root is kept.
func normalize(p string) string {
	parts := []string{}
	for _, part := range strings.Split(p, "/") {
		switch {
		case part == "" || part == ".":
		case part == ".." && len(parts) > 0 && parts[len(parts)-1] != "..":
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

// aliasesOf is the aliases a file in dir sees: every .luaurc from the filesystem's root down, a nearer one winning.
func (r *resolver) aliasesOf(dir string) map[string]string {
	if hit, ok := r.aliases[dir]; ok {
		return hit
	}
	root, err := filepath.Abs(r.root)
	if err != nil {
		root = r.root
	}
	folders := []string{}
	for at := filepath.Join(root, filepath.FromSlash(dir)); ; at = filepath.Dir(at) {
		folders = append(folders, at)
		if at == filepath.Dir(at) {
			break
		}
	}
	out := map[string]string{}
	for i := len(folders) - 1; i >= 0; i-- {
		raw, err := os.ReadFile(filepath.Join(folders[i], ".luaurc"))
		if err != nil {
			continue
		}
		var cfg struct {
			Aliases map[string]any `json:"aliases"`
		}
		if json.Unmarshal(raw, &cfg) != nil {
			continue
		}
		for name, v := range cfg.Aliases {
			target, ok := v.(string)
			if !ok || strings.HasPrefix(target, "~") {
				continue
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(folders[i], target)
			}
			if rel, err := filepath.Rel(root, target); err == nil {
				out[strings.ToLower(name)] = normalize(filepath.ToSlash(rel))
			}
		}
	}
	r.aliases[dir] = out
	return out
}

// mappings collects every "$path" of a Rojo project's tree, the tree node itself excepted.
func mappings(node map[string]any, instance string, out *[]gameRoot) {
	at := node["$path"]
	if opt, ok := at.(map[string]any); ok {
		at = opt["optional"]
	}
	if p, ok := at.(string); ok && instance != "" {
		if !strings.HasPrefix(p, "/") {
			p = normalize(p)
		}
		*out = append(*out, gameRoot{instance, p})
	}
	for key, child := range node {
		if sub, ok := child.(map[string]any); ok && !strings.HasPrefix(key, "$") {
			mappings(sub, strings.TrimPrefix(instance+"/"+key, "/"), out)
		}
	}
}

// gameRootsOf is the mapped nodes of the place a file belongs to (the nearest default.project.json at or above its
// folder), longest instance path first.
func (r *resolver) gameRootsOf(file string) []gameRoot {
	dir := path.Dir(file)
	for dir != "." && !strings.HasPrefix(dir, "..") && !isFile(r.root, dir+"/default.project.json") {
		dir = path.Dir(dir)
	}
	if strings.HasPrefix(dir, "..") {
		dir = "."
	}
	if hit, ok := r.games[dir]; ok {
		return hit
	}
	out := []gameRoot{}
	var project struct {
		Tree map[string]any `json:"tree"`
	}
	if raw, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(dir), "default.project.json")); err == nil && json.Unmarshal(raw, &project) == nil {
		mappings(project.Tree, "", &out)
	}
	if dir != "." {
		for i := range out {
			out[i].path = normalize(dir + "/" + out[i].path)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].instance, out[j].instance
		if len(a) != len(b) {
			return len(a) > len(b)
		}
		return a < b
	})
	r.games[dir] = out
	return out
}

// module is the file a module path without its extension names, "" when there is none.
func (r *resolver) module(base string) string {
	for _, file := range []string{base + ".luau", base + "/init.luau"} {
		if isFile(r.root, file) {
			return file
		}
	}
	return ""
}

func (r *resolver) resolveGame(from, spec string) string {
	segs := strings.Split(strings.TrimPrefix(spec, "@game/"), "/")
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return ""
		}
	}
	if segs[len(segs)-1] == "init" { // Roblox names the instance after the folder
		return ""
	}
	want := strings.Join(segs, "/")
	for _, g := range r.gameRootsOf(from) {
		if want != g.instance && !strings.HasPrefix(want, g.instance+"/") {
			continue
		}
		base := g.path + want[len(g.instance):] // the longest mapped node owns its subtree: no shorter one is tried
		if strings.HasSuffix(base, ".server") || strings.HasSuffix(base, ".client") {
			return ""
		}
		return r.module(base)
	}
	return ""
}

// resolve is the repository file a require in from names, "" when it names none.
func (r *resolver) resolve(from, spec string) string {
	dir := path.Dir(from)
	isInit := from == "init.luau" || strings.HasSuffix(from, "/init.luau")
	var base string
	switch {
	case strings.HasPrefix(spec, "@lune/"):
		return ""
	case strings.HasPrefix(spec, "@game/"):
		return r.resolveGame(from, spec)
	case spec == "@self" || strings.HasPrefix(spec, "@self/"):
		self := strings.TrimSuffix(from, ".luau")
		if isInit {
			self = dir
		}
		base = self + strings.TrimPrefix(spec, "@self")
	case strings.HasPrefix(spec, "@"):
		alias, rest, cut := strings.Cut(spec[1:], "/")
		target, ok := r.aliasesOf(dir)[strings.ToLower(alias)]
		if !ok {
			return ""
		}
		base = target
		if cut {
			base += "/" + rest
		}
	default:
		if isInit {
			dir = path.Dir(dir)
		}
		base = dir + "/" + spec
	}
	return r.module(normalize(base))
}

var longOpen = regexp.MustCompile(`^\[(=*)\[`)

// longEnd is the index after the long bracket that opens at i, or -1 when none opens there.
func longEnd(src string, i int) int {
	if i >= len(src) {
		return -1
	}
	m := longOpen.FindStringSubmatch(src[i:])
	if m == nil {
		return -1
	}
	open := i + len(m[0])
	if at := strings.Index(src[open:], "]"+m[1]+"]"); at >= 0 {
		return open + at + len(m[1]) + 2
	}
	return len(src)
}

// StripComments removes Luau comments and copies string literals as they are.
func StripComments(src string) string {
	var out strings.Builder
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case strings.HasPrefix(src[i:], "--"):
			if end := longEnd(src, i+2); end >= 0 {
				i = end
			} else if nl := strings.IndexByte(src[i:], '\n'); nl >= 0 {
				i += nl
			} else {
				i = len(src)
			}
		case c == '"' || c == '\'' || c == '`':
			j := i + 1
			for j < len(src) && src[j] != c && (src[j] != '\n' || c == '`') {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			end := min(j+1, len(src))
			out.WriteString(src[i:end])
			i = end
		default:
			end := i + 1
			if long := longEnd(src, i); c == '[' && long >= 0 {
				end = long
			}
			out.WriteString(src[i:end])
			i = end
		}
	}
	return out.String()
}

var literalRequire = regexp.MustCompile(`require\(\s*["']([^"']+)["']`)

// BuildGraph is the require graph of every .luau file under dirs.
func BuildGraph(root string, dirs []string) (Graph, error) {
	g := Graph{Deps: map[string][]string{}}
	r := newResolver(root)
	for _, dir := range dirs {
		g.Files = append(g.Files, ListLuau(root, dir)...)
	}
	sort.Strings(g.Files)
	for _, file := range g.Files {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return Graph{}, err
		}
		deps := []string{}
		for _, m := range literalRequire.FindAllStringSubmatch(StripComments(string(raw)), -1) {
			if strings.HasPrefix(m[1], "@lune/") || strings.Contains(m[1], "{") {
				continue
			}
			if target := r.resolve(file, m[1]); target != "" {
				deps = append(deps, target)
			}
		}
		g.Deps[file] = deps
	}
	return g, nil
}

// Closure is every file reachable from file through requires, itself included.
func (g Graph) Closure(file string) map[string]bool {
	seen := map[string]bool{}
	for stack := []string{file}; len(stack) > 0; {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !seen[f] {
			seen[f] = true
			stack = append(stack, g.Deps[f]...)
		}
	}
	return seen
}
