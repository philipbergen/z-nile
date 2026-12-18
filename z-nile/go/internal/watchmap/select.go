package watchmap

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"znile/internal/goaffected"
	"znile/internal/projects"
)

// SpecIsolation is the spec that every change to a spec outside the project roots selects.
const SpecIsolation = "z-nile/tests/acceptance/c0049/spec-isolation.spec.luau"

const tooling = "z-nile"

// Home is a project's name and the prefix of its paths ("pickman/", or "" for the root's).
type Home struct{ Name, Prefix string }

// Rules are the registry's homes and roots in the form selection reads. RootHome is the catch-all project's name, or "".
type Rules struct {
	Homes      []Home
	Roots      []string
	RootHome   string
	RootOwners map[string]string
	Mounts     []Mount // every home's mounts of another home's folders (c0648)
}

// Context is what selection reads: the rules, each spec's watched paths, the current layer's acceptance specs, and the
// sequestered specs the caller names itself (no other is ever selected).
type Context struct {
	Rules        Rules
	Watches      map[string][]string
	Current, Own []string
}

// BuildRules is the rules of a registry and its homes' mounts (Mounts, read from the tree the rules judge).
func BuildRules(reg projects.Registry, mounts []Mount) Rules {
	r := Rules{Roots: reg.Roots(), RootOwners: map[string]string{}, Mounts: mounts}
	for _, p := range reg.Projects {
		prefix := ""
		if p.Home != "." {
			prefix = p.Home + "/"
		}
		r.Homes = append(r.Homes, Home{Name: p.Name, Prefix: prefix})
		if p.Root != projects.Legacy {
			r.RootOwners[p.Root] = p.Name
		}
	}
	if p, ok := reg.RootProject(); ok {
		r.RootHome = p.Name
	}
	return r
}

// underRoot reports whether path is a project root or lies under one.
func (r Rules) underRoot(path string) bool {
	_, _, ok := projects.RootOf(path, r.Roots)
	return ok
}

// homeOf is the home path lies in: the longest prefix. ok is false when none matches, or only the root's empty prefix
// does and no catch-all project is registered.
func (r Rules) homeOf(path string) (best Home, ok bool) {
	found := false
	for _, h := range r.Homes {
		if strings.HasPrefix(path, h.Prefix) && (!found || len(h.Prefix) > len(best.Prefix)) {
			best, found = h, true
		}
	}
	return best, found && (best.Prefix != "" || best.Name == r.RootHome)
}

// sharedFull reports whether a root path can affect every spec of every project.
func sharedFull(path string) bool {
	switch path {
	case "zn", ".luaurc", "rokit.toml", "selene.toml", "stylua.toml":
		return true
	}
	return strings.HasPrefix(path, "scripts/")
}

// homeFull reports whether a home-relative path forces that project's full run.
func homeFull(rel string) bool {
	for _, dir := range []string{"tests/lib/", "tests/meta/", "scripts/"} {
		if strings.HasPrefix(rel, dir) {
			return true
		}
	}
	return rel == "tests/run.luau" || rel == ".luaurc" || strings.HasSuffix(rel, ".project.json") && !strings.Contains(rel, "/")
}

// oldRoot reports whether path lies in a place c0120 emptied. Only tracker/ is one when a catch-all project owns the root.
func oldRoot(path string, catchAll bool) bool {
	if strings.HasPrefix(path, "tracker/") {
		return true
	}
	if catchAll {
		return false
	}
	switch path {
	case "src", "default.project.json", "lobby.project.json":
		return true
	}
	return strings.HasPrefix(path, "tests/") || strings.HasPrefix(path, "src/")
}

// Forces is whether a path forces a full static run: "all" (every project's), a project's name, or "". A path under a
// project root holds tracker documents, which force nothing.
func Forces(rules Rules, path string) string {
	for _, r := range rules.Roots {
		if strings.HasPrefix(path, r+"/") {
			return ""
		}
	}
	if sharedFull(path) {
		return "all"
	}
	if strings.HasPrefix(path, ".agents/") || strings.HasPrefix(path, ".claude/") {
		return tooling
	}
	if h, ok := rules.homeOf(path); ok {
		if homeFull(path[len(h.Prefix):]) {
			return h.Name
		}
		if h.Name == tooling && !strings.HasPrefix(path, "z-nile/tests/") && !strings.HasPrefix(path, "z-nile/skills/") &&
			!(strings.HasPrefix(path, "z-nile/") && strings.HasSuffix(path, ".md")) {
			return h.Name
		}
	}
	if oldRoot(path, rules.RootHome != "") && !rules.underRoot(path) {
		return tooling
	}
	return ""
}

// ForcedAll reports whether the changed paths force a full static run, of every project or of only.
func ForcedAll(rules Rules, changed []string, only string) bool {
	full := map[string]bool{}
	for _, f := range changed {
		switch forced := Forces(rules, f); forced {
		case "all":
			return true
		case "":
		default:
			full[forced] = true
		}
	}
	if only != "" {
		return full[only]
	}
	return len(full) > 0
}

// rootProject is the home of the project whose tracker root holds path.
func (r Rules) rootProject(path string) (Home, bool) {
	root, _, ok := projects.RootOf(path, r.Roots)
	if !ok {
		return Home{}, false
	}
	owner, ok := r.RootOwners[root]
	if !ok {
		if root == projects.RootTracker && r.RootHome != "" {
			owner = r.RootHome
		} else if owner, ok = projects.FolderOf(root); !ok {
			return Home{}, false
		}
	}
	for _, h := range r.Homes {
		if h.Name == owner {
			return h, true
		}
	}
	return Home{}, false
}

// projectOf is the project a path belongs to; "" for a shared path, or a root path no catch-all project owns.
func (r Rules) projectOf(path string) string {
	if h, ok := r.rootProject(path); ok {
		return h.Name
	}
	if sharedFull(path) || path == ".trackers" {
		return ""
	}
	for _, dir := range []string{".claude/", ".agents/", ".trackers/"} {
		if strings.HasPrefix(path, dir) {
			return ""
		}
	}
	if h, ok := r.homeOf(path); ok {
		return h.Name
	}
	return ""
}

// StaticProjects is the projects whose static stages a change can affect, sorted; all is true when a path forces every
// project's.
func StaticProjects(rules Rules, changed []string) (list []string, all bool) {
	names := []string{}
	for _, path := range changed {
		forced := Forces(rules, path)
		if forced == "all" {
			return nil, true
		}
		for _, name := range []string{rules.projectOf(path), forced} {
			if name != "" {
				names = append(names, name)
			}
		}
		for _, m := range rules.mountsOf(path) {
			names = append(names, m.Mounter) // its places are built from the folder too (c0648)
		}
		if rules.readByZNileGo(path) {
			names = append(names, "z-nile") // its Go tests read the file: the gate's selector must see it (f0615)
		}
	}
	return Unique(names), false
}

// readByZNileGo reports whether path is, or is under, a file or folder that z-nile's Go tests read
// (goaffected.WatchedScripts) while z-nile is a project of the registry.
func (r Rules) readByZNileGo(path string) bool {
	if !slices.ContainsFunc(r.Homes, func(h Home) bool { return h.Name == "z-nile" }) {
		return false
	}
	for _, ws := range goaffected.WatchedScripts() {
		if path == ws.Prefix || strings.HasPrefix(path, ws.Prefix+"/") {
			return true
		}
	}
	return false
}

// mountsOf is the mounts whose folder holds path.
func (r Rules) mountsOf(path string) []Mount {
	out := []Mount{}
	for _, m := range r.Mounts {
		if path == m.Folder || strings.HasPrefix(path, m.Folder+"/") {
			out = append(out, m)
		}
	}
	return out
}

// withMounters is changed with, for each path under a mounted folder, the project file that mounts it: a place spec
// watches its project file, and that place is built from the folder (c0648).
func (r Rules) withMounters(changed []string) []string {
	out := append([]string{}, changed...)
	for _, path := range changed {
		for _, m := range r.mountsOf(path) {
			out = append(out, join(m.Home, m.File))
		}
	}
	return Unique(out)
}

func (r Rules) openSpec(path string) bool {
	return strings.HasSuffix(path, specSuffix) && !r.underRoot(path)
}

// IsInput reports whether a change to path can change spec's result: the spec, its watch file, or a path that file names.
func IsInput(ctx Context, spec, path string) bool {
	if path == spec || path == FileFor(spec) || spec == SpecIsolation && ctx.Rules.openSpec(path) {
		return true
	}
	for _, w := range ctx.Watches[spec] {
		if w == path {
			return true
		}
	}
	return false
}

// Affected is the specs a change reaches, sorted; only limits them to one project's, relative to its home. A spec under a
// project root is sequestered: it is never selected unless Own names it.
func Affected(ctx Context, changed []string, only string) []string {
	bindings := []Binding{}
	for spec, paths := range ctx.Watches {
		bindings = append(bindings, Binding{Spec: spec, Watch: FileFor(spec), Paths: paths})
	}
	picked := []string{}
	for _, spec := range Select(bindings, ctx.Rules.withMounters(changed), ctx.Current) {
		if !ctx.Rules.underRoot(spec) {
			picked = append(picked, spec)
		}
	}
	for _, path := range changed {
		if ctx.Rules.openSpec(path) {
			picked = append(picked, SpecIsolation)
			break
		}
	}
	picked = Unique(append(picked, ctx.Own...))
	if only == "" {
		return picked
	}
	out := []string{}
	for _, spec := range picked {
		if h, ok := ctx.Rules.homeOf(spec); ok && h.Name == only && !ctx.Rules.underRoot(spec) {
			out = append(out, spec[len(h.Prefix):])
		} else if h, ok := ctx.Rules.rootProject(spec); ok && h.Name == only {
			if h.Prefix != "" {
				spec = "../" + spec
			}
			out = append(out, spec)
		}
	}
	sort.Strings(out)
	return out
}

// Scope is the one project a change is confined to, every selected spec and every changed path being its own; else "ALL".
func Scope(ctx Context, changed []string) string {
	ctx.Own = nil // the gate's view: never a caller's own list
	picked := Affected(ctx, changed, "")
	if len(picked) == 0 {
		return "ALL"
	}
	name := ctx.Rules.projectOf(picked[0])
	if name == "" {
		return "ALL"
	}
	for _, path := range append(picked, changed...) {
		if ctx.Rules.projectOf(path) != name {
			return "ALL"
		}
	}
	return name
}

// refOK reports whether ref is a full ref name that git check-ref-format accepts.
func refOK(ref string) bool {
	if !strings.HasPrefix(ref, "refs/") || len(ref) <= len("refs/") {
		return false
	}
	for i := 0; i < len(ref); i++ {
		if c := ref[i]; c <= ' ' || c == 0x7f || strings.IndexByte(`~^:?*[\`, c) >= 0 {
			return false
		}
	}
	if strings.Contains(ref, "..") || strings.Contains(ref, "@{") || strings.Contains(ref, "//") ||
		strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".") {
		return false
	}
	for _, comp := range strings.Split(ref, "/") {
		if strings.HasPrefix(comp, ".") || strings.HasSuffix(comp, ".lock") {
			return false
		}
	}
	return true
}

// inputWhy says why a declared input is not one ("" when it is).
func inputWhy(input string, roots []string) string {
	if ref, ok := strings.CutPrefix(input, "ref:"); ok {
		if !refOK(ref) {
			return input + " is not a full ref name"
		}
		return ""
	}
	if input == "*" {
		return ""
	}
	if input[0] == '/' {
		return input + " is absolute"
	}
	for _, comp := range strings.Split(input, "/") {
		if comp == ".." {
			return input + " contains .."
		}
	}
	bare := strings.TrimSuffix(input, "/")
	for _, r := range roots {
		if bare == r {
			return input + " is a project root"
		}
	}
	if strings.HasSuffix(bare, ".tracker") || bare == ".trackers" || strings.HasPrefix(bare, ".trackers/") && projects.ShapeOK(bare) {
		return input + " is a project root"
	}
	if bare[strings.LastIndexByte(bare, '/')+1:] == "spend.md" {
		return input + " is a spend.md"
	}
	return ""
}

// ParseInputs reads one home's tests/inputs.tsv: `<home-relative spec>\t<input>` lines, where an input is a file, a folder
// ending in "/", "*" or "ref:<full ref>". One malformed line refuses the whole file.
func ParseInputs(text, homePrefix string, roots []string) (map[string][]string, error) {
	out := map[string][]string{}
	for i, line := range strings.Split(text, "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		why := ""
		fields := strings.Split(line, "\t")
		switch {
		case len(fields) != 2:
			why = "expected <spec><TAB><input>"
		case !strings.HasSuffix(fields[0], specSuffix):
			why = fields[0] + " is not a .spec.luau path"
		case fields[1] == "":
			why = "empty input"
		default:
			why = inputWhy(fields[1], roots)
		}
		if why != "" {
			return nil, errors.New(fmt.Sprintf("line %d: ", i+1) + why)
		}
		key := homePrefix + fields[0]
		out[key] = append(out[key], fields[1])
	}
	return out, nil
}
