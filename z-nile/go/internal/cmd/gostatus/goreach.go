package gostatus

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"znile/internal/projects"
)

// SpecTree is one folder that holds specs: a project's own (Kind live) or its tracker's (Kind tracker).
type SpecTree struct{ Name, Dir, Home, Kind string }

// TrackerMeta is what an item's document says about the modules it plans.
type TrackerMeta struct {
	Closed        bool
	Design        string
	Deps, Touched []string
}

// TreeCounts is how many specs of a tree reach engine Luau, and how.
type TreeCounts struct {
	Name                                          string
	Total, Reaching, Naming, ThroughHelper, Clean int
}

// HelperEntry is a test helper and the engine modules it reaches.
type HelperEntry struct {
	File    string
	Modules []string
}

// CommandEntry is one command and the form it lives in, Go or Luau.
type CommandEntry struct{ Name, Form, Note string }

// LineCount is the size of one engine folder.
type LineCount struct {
	Dir          string
	Files, Lines int
}

// AnalysisInput is everything Analyze reads: file texts by repository path, alias maps by project home, the engine files
// the base had, and the items' plans by folder.
type AnalysisInput struct {
	Registry        projects.Registry
	Files           map[string]string
	AliasesByHome   map[string]map[string]string
	BaseEngineFiles map[string]bool
	TrackerMeta     map[string]TrackerMeta
	HasBoundedPl    bool
}

// AnalysisResult is the report: go-status prints its counts, reach-check its problems.
type AnalysisResult struct {
	Commands                      []CommandEntry
	LineCounts                    []LineCount
	Trees                         []TreeCounts
	NamingHelpers, ThroughHelpers []HelperEntry
	BothFormSpecs                 []string
	ReachByFile                   map[string][]string
	Problems                      []string
}

const (
	mainFile      = engineMain + ".luau"
	goCommands    = "z-nile/go/cmd/zn/commands.go"
	liveHelper    = "z-nile/tests/lib/live.luau"
	hostileHelper = "z-nile/tests/lib/hostile.luau"
	runnerFile    = "z-nile/tests/run.luau"
)

var engineDirs = []string{"z-nile/engine", "z-nile/lib", "scripts"}

// parityExcluded are specs that cannot run in both forms: they test the shell wrapper or a child runner, or stand in a
// tracker without a git repository, which the Go form refuses (c0447 Design, part 1).
var parityExcluded = map[string]bool{
	"z-nile/tests/acceptance/f0480/path-dispatch.spec.luau":  true,
	"z-nile/tests/acceptance/c0191/engine-cpu.spec.luau":     true,
	"z-nile/tests/acceptance/c0500/isolated-pins.spec.luau":  true,
	"z-nile/tests/acceptance/c0500/tooling-specs.spec.luau":  true,
	"z-nile/tests/acceptance/c0447/go-parity.spec.luau":      true,
	"z-nile/tests/tooling/audit-spec-left.spec.luau":         true,
	"z-nile/tests/tooling/metrics-rounds.spec.luau":          true,
	"z-nile/tests/acceptance/c0084/metrics-phases.spec.luau": true,
}

func isLuau(p string) bool { return strings.HasSuffix(p, ".luau") }

func isSpec(p string) bool { return strings.HasSuffix(p, ".spec.luau") }

func underDir(p, dir string) bool { return strings.HasPrefix(p, dir+"/") }

// under is the path sub of a project home, which is "." for a project at the repository's root.
func under(home, sub string) string {
	if home == "." {
		return sub
	}
	return home + "/" + sub
}

// IsEngineLuau is true for a .luau file of the engine, its lib folder or scripts/.
func IsEngineLuau(p string) bool {
	return isLuau(p) && slices.ContainsFunc(engineDirs, func(dir string) bool { return underDir(p, dir) })
}

// SpecTrees is every registered folder of specs: z-nile's, each project's, then the trackers'.
func SpecTrees(reg projects.Registry) []SpecTree {
	var out []SpecTree
	live := func(dir, home string) { out = append(out, SpecTree{Name: dir, Dir: dir, Home: home, Kind: "live"}) }
	for _, sub := range []string{"tooling", "acceptance", "meta"} {
		live("z-nile/tests/"+sub, "z-nile")
	}
	for _, p := range reg.Projects {
		if p.Name != "z-nile" {
			live(under(p.Home, "tests"), p.Home)
		}
	}
	for _, p := range reg.Projects {
		out = append(out, SpecTree{Name: p.Root, Dir: p.Root, Home: p.Home, Kind: "tracker"})
	}
	return out
}

// HelperDirs is every registered folder of test helpers.
func HelperDirs(reg projects.Registry) []string {
	out := []string{"z-nile/tests/lib"}
	for _, p := range reg.Projects {
		if p.Name != "z-nile" {
			out = append(out, under(p.Home, "tests/lib"))
		}
	}
	return out
}

// normalize folds `.` and `..`; a path that leaves the repository keeps its leading `..`.
func normalize(p string) string {
	var parts []string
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

// targetBase is the repository path a require names, without .luau; false when it names nothing in the repository.
func targetBase(spec, from string, aliases map[string]string) (string, bool) {
	if strings.HasPrefix(spec, "@lune/") || strings.HasPrefix(spec, "@game/") {
		return "", false
	}
	if spec == engineMain || spec == mainFile {
		return engineMain, true
	}
	clean := strings.TrimSuffix(spec, ".luau")
	isInit := path.Base(from) == "init.luau"
	dir := path.Dir(from)
	switch {
	case clean == "@self" || strings.HasPrefix(clean, "@self/"):
		self := strings.TrimSuffix(from, ".luau")
		if isInit {
			self = dir
		}
		return normalize(self + clean[len("@self"):]), true
	case strings.HasPrefix(clean, "@"):
		alias, rest, found := strings.Cut(clean[1:], "/")
		target, ok := aliases[strings.ToLower(alias)]
		if alias == "" || !ok {
			return "", false
		}
		if found {
			target += "/" + rest
		}
		return normalize(target), true
	case strings.HasPrefix(clean, "./") || strings.HasPrefix(clean, "../"):
		if isInit {
			dir = path.Dir(dir)
		}
		return normalize(dir + "/" + clean), true
	}
	return "", false
}

// ResolveModule is the repository file a require names: a relative path or an alias of .luaurc.
func ResolveModule(specStr, fromFile string, aliases map[string]string, exists func(string) bool) (string, bool) {
	base, ok := targetBase(specStr, fromFile, aliases)
	if !ok {
		return "", false
	}
	for _, file := range []string{base + ".luau", base + "/init.luau"} {
		if exists(file) {
			return file, true
		}
	}
	return "", false
}

var (
	frontBlock   = regexp.MustCompile(`(?s)\A---\r?\n(.*?)\r?\n---`)
	listedDep    = regexp.MustCompile(`^[\s\v]*-[\s\v]*([fdcR]\d{4})`)
	anyID        = regexp.MustCompile(`[fdcR]\d{4}`)
	touchedHead  = regexp.MustCompile(`\n### Touched modules[\s\v]*\n`)
	htmlComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	codeSpan     = regexp.MustCompile("`([^`]+)`")
	itemFolder   = regexp.MustCompile(`^(issues|rafts)/(?:(active|done)/)?([fdcR]\d{4})/`)
	itemFolderID = regexp.MustCompile(`[fdcR]\d{4}$`)
)

func trimSpace(s string) string { return strings.Trim(s, " \t\n\v\f\r") }

// ParseTrackerDocMeta reads an item document's status, design and depends_on, and the paths under `### Touched modules`.
func ParseTrackerDocMeta(doc string) TrackerMeta {
	m := TrackerMeta{Deps: []string{}, Touched: []string{}}
	if fm := frontBlock.FindStringSubmatch(doc); fm != nil {
		inDeps := false
		for _, line := range strings.Split(fm[1], "\n") {
			line = strings.TrimSuffix(line, "\r")
			if inDeps {
				if item := listedDep.FindStringSubmatch(line); item != nil {
					m.Deps = append(m.Deps, item[1])
					continue
				}
				inDeps = trimSpace(line) == ""
			}
			key, value, _ := strings.Cut(line, ":")
			value = trimSpace(value)
			switch key {
			case "status":
				m.Closed = m.Closed || strings.HasPrefix(value, "closed")
			case "design":
				m.Design = value
			case "depends_on":
				if value == "" {
					inDeps = strings.Contains(line, ":")
				}
				m.Deps = append(m.Deps, anyID.FindAllString(value, -1)...)
			}
		}
	}
	body := "\n" + doc + "\n"
	head := touchedHead.FindStringIndex(body)
	if head == nil {
		return m
	}
	start := head[0] + 1
	start += strings.IndexByte(body[start:], '\n') + 1
	section := body[start:]
	if k := strings.Index(section, "\n##"); k >= 0 {
		section = section[:k]
	}
	for _, line := range strings.Split(htmlComment.ReplaceAllString(section, ""), "\n") {
		for _, span := range codeSpan.FindAllStringSubmatch(line, -1) {
			p := trimSpace(span[1])
			named := strings.Contains(p, "/") || p == "zn" || p == ".luaurc"
			if named && !strings.ContainsAny(p, " \t\v\f\r") && !slices.Contains(m.Touched, p) {
				m.Touched = append(m.Touched, p)
			}
		}
	}
	return m
}

func isEngineAlias(spec string) bool {
	return spec == engineMain || spec == mainFile ||
		slices.ContainsFunc(enginePrefixes, func(pref string) bool { return strings.HasPrefix(spec, pref) })
}

// homeOf is the home of the project a file belongs to: its tracker's project, else the folder's, else the root.
func homeOf(p string, reg projects.Registry) string {
	for _, q := range reg.Projects {
		if underDir(p, q.Root) {
			return q.Home
		}
	}
	for _, q := range reg.Projects {
		if q.Home != "." && underDir(p, q.Home) {
			return q.Home
		}
	}
	return "."
}

func aliasesOf(p string, in AnalysisInput) map[string]string {
	if a, ok := in.AliasesByHome[homeOf(p, in.Registry)]; ok {
		return a
	}
	return in.AliasesByHome["."]
}

// itemDir is the tracker item folder a file is in, and whether the item is done.
func itemDir(p string, reg projects.Registry) (dir string, done bool) {
	for _, q := range reg.Projects {
		if !underDir(p, q.Root) {
			continue
		}
		if m := itemFolder.FindString(p[len(q.Root)+1:]); m != "" {
			return q.Root + "/" + strings.TrimSuffix(m, "/"), strings.Contains(m, "/done/")
		}
	}
	return "", false
}

// planned is true when a module is among the paths an item says it touches.
func planned(target, raw, home string, touched []string) bool {
	luaurc := under(home, ".luaurc")
	return slices.ContainsFunc(touched, func(entry string) bool {
		clean := strings.TrimRight(entry, "/")
		return target == clean || target == entry || underDir(target, clean) ||
			strings.HasPrefix(raw, "@scripts/") && clean == luaurc
	})
}

// target is an engine module a file names; missing means no such file.
type target struct {
	path, raw string
	missing   bool
}

// gap is a missing engine module and the file that names it.
type gap struct{ target, via string }

// reach is the require graph and what it reaches.
type reach struct {
	in       AnalysisInput
	edges    map[string][]string
	direct   map[string][]target
	closures map[string][]string
	mods     map[string][]string
	raws     map[gap]string
	gaps     map[string][]gap
}

func newReach(in AnalysisInput, files []string) *reach {
	r := &reach{in: in, edges: map[string][]string{}, direct: map[string][]target{}, closures: map[string][]string{},
		mods: map[string][]string{}, raws: map[gap]string{}, gaps: map[string][]gap{}}
	exists := func(p string) bool { _, ok := in.Files[p]; return ok }
	for _, file := range files {
		if isLuau(file) {
			r.read(file, aliasesOf(file, in), exists)
		}
	}
	return r
}

// read records the modules one file requires and the engine modules it names.
func (r *reach) read(file string, aliases map[string]string, exists func(string) bool) {
	edge := func(p string) {
		if !slices.Contains(r.edges[file], p) {
			r.edges[file] = append(r.edges[file], p)
		}
	}
	name := func(t target) {
		if !slices.ContainsFunc(r.direct[file], func(u target) bool { return u.path == t.path }) {
			r.direct[file] = append(r.direct[file], t)
		}
	}
	missing := func(raw string) (string, bool) {
		base, ok := targetBase(raw, file, aliases)
		return base + ".luau", ok
	}
	src := r.in.Files[file]
	for _, ref := range ScanRequires(src) {
		if ref.Dynamic || ref.Spec == "" {
			continue
		}
		if resolved, ok := ResolveModule(ref.Spec, file, aliases, exists); ok {
			edge(resolved)
			if IsEngineLuau(resolved) || isEngineAlias(ref.Spec) {
				name(target{path: resolved, raw: ref.Spec})
			}
			continue
		}
		expected, ok := missing(ref.Spec)
		switch {
		case isEngineAlias(ref.Spec) && !ok:
			name(target{path: ref.Spec, raw: ref.Spec, missing: true})
		case isEngineAlias(ref.Spec), ok && strings.HasPrefix(ref.Spec, ".") && IsEngineLuau(expected):
			name(target{path: expected, raw: ref.Spec, missing: true})
		}
	}
	for _, raw := range NamedAliases(src) {
		if resolved, ok := ResolveModule(raw, file, aliases, exists); ok {
			name(target{path: resolved, raw: raw})
			edge(resolved)
			continue
		}
		expected, ok := missing(raw)
		if !ok {
			expected = raw
		}
		name(target{path: expected, raw: raw, missing: true})
	}
}

// closure is every file start requires, itself included, sorted.
func (r *reach) closure(start string) []string {
	if hit, ok := r.closures[start]; ok {
		return hit
	}
	seen := map[string]bool{start: true}
	for stack := []string{start}; len(stack) > 0; {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, p := range r.edges[cur] {
			if !seen[p] {
				seen[p] = true
				stack = append(stack, p)
			}
		}
	}
	out := sortedSet(seen)
	r.closures[start] = out
	return out
}

// of is the engine modules a file reaches, sorted, and the missing ones with the file that names each.
func (r *reach) of(file string) ([]string, []gap) {
	if hit, ok := r.mods[file]; ok {
		return hit, r.gaps[file]
	}
	mods := map[string]bool{}
	var gaps []gap
	for _, node := range r.closure(file) {
		for _, t := range r.direct[node] {
			mods[t.path] = true
			if t.missing {
				g := gap{target: t.path, via: node}
				r.raws[g] = t.raw
				gaps = append(gaps, g)
			}
		}
	}
	r.mods[file], r.gaps[file] = sortedSet(mods), gaps
	return r.mods[file], gaps
}

// plans is the paths an item and everything it depends on say they touch.
func plans(dir string, meta map[string]TrackerMeta) []string {
	byID := map[string]string{}
	for d := range meta {
		if id := itemFolderID.FindString(d); id != "" {
			byID[id] = d
		}
	}
	var out []string
	seen := map[string]bool{}
	for stack := []string{dir}; len(stack) > 0; {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		m := meta[cur]
		out = append(out, m.Touched...)
		for _, dep := range m.Deps {
			if d, ok := byID[dep]; ok {
				stack = append(stack, d)
			}
		}
	}
	return out
}

// missing is the problems of the engine modules a file reaches and the repository lacks. A live file may miss none; an
// open, ready item may miss the ones it plans.
func (r *reach) missing(file string, live bool, home string, gaps []gap) []string {
	if len(gaps) == 0 {
		return nil
	}
	dir, done := itemDir(file, r.in.Registry)
	meta, known := r.in.TrackerMeta[dir]
	open := known && !meta.Closed && meta.Design == "ready"
	var touched []string
	if open && !live {
		touched = plans(dir, r.in.TrackerMeta)
	}
	var out []string
	for _, g := range gaps {
		via := ""
		if g.via != file {
			via = " (via " + g.via + ")"
		}
		switch {
		case live || done || !known:
			out = append(out, fmt.Sprintf("%s: reaches missing engine Luau %s%s", file, g.target, via))
		case r.in.BaseEngineFiles[g.target]:
			out = append(out, fmt.Sprintf("%s: reaches deleted engine Luau %s (existed at base)%s", file, g.target, via))
		case open && !planned(g.target, r.raws[g], home, touched):
			out = append(out, fmt.Sprintf("%s: reaches undeclared missing engine Luau %s%s", file, g.target, via))
		}
	}
	return out
}

// isProjectScript is true for a file in the scripts folder of a project that has its own home.
func isProjectScript(p string, reg projects.Registry) bool {
	return slices.ContainsFunc(reg.Projects, func(q projects.Project) bool {
		return q.Home != "." && q.Home != "z-nile" && underDir(p, q.Home+"/scripts")
	})
}

// Analyze computes the report from texts alone.
func Analyze(input AnalysisInput) AnalysisResult {
	files := make([]string, 0, len(input.Files))
	for p := range input.Files {
		files = append(files, p)
	}
	slices.Sort(files)
	r := newReach(input, files)
	reg := input.Registry
	problems := map[string]bool{}
	report := func(msgs ...string) {
		for _, m := range msgs {
			problems[m] = true
		}
	}

	trees := SpecTrees(reg)
	specs := make([][]string, len(trees))
	helpers := map[string]bool{}
	helperDirs := HelperDirs(reg)
	for _, f := range files {
		in := func(dir string) bool { return underDir(f, dir) }
		if isSpec(f) {
			if i := slices.IndexFunc(trees, func(t SpecTree) bool { return in(t.Dir) }); i >= 0 {
				specs[i] = append(specs[i], f)
			}
		} else if isLuau(f) && slices.ContainsFunc(helperDirs, in) {
			helpers[f] = true
		}
	}

	res := AnalysisResult{BothFormSpecs: []string{}}
	for i, tree := range trees {
		count := TreeCounts{Name: tree.Name, Total: len(specs[i])}
		for _, spec := range specs[i] {
			mods, gaps := r.of(spec)
			closure := r.closure(spec)
			for _, node := range closure {
				if _, there := input.Files[node]; there && node != runnerFile && !isSpec(node) && !IsEngineLuau(node) &&
					!isProjectScript(node, reg) {
					helpers[node] = true
				}
			}
			switch {
			case len(r.direct[spec]) > 0:
				count.Naming++
			case len(mods) > 0:
				count.ThroughHelper++
			default:
				count.Clean++
				if tree.Kind == "live" && !parityExcluded[spec] && !slices.Contains(closure, liveHelper) &&
					ExecutesZn(input.Files[spec]) {
					res.BothFormSpecs = append(res.BothFormSpecs, spec)
				}
			}
			for _, load := range ScanRuntimeLoads(input.Files[spec], false) {
				report(spec + ": " + load)
			}
			report(r.missing(spec, tree.Kind == "live", tree.Home, gaps)...)
		}
		count.Reaching = count.Naming + count.ThroughHelper
		res.Trees = append(res.Trees, count)
	}

	for _, h := range sortedSet(helpers) {
		mods, gaps := r.of(h)
		for _, load := range ScanRuntimeLoads(input.Files[h], h == hostileHelper) {
			report(h + ": " + load)
		}
		dir, _ := itemDir(h, reg)
		report(r.missing(h, dir == "", homeOf(h, reg), gaps)...)
		if direct := r.direct[h]; len(direct) > 0 {
			named := make([]string, len(direct))
			for i, t := range direct {
				named[i] = t.path
			}
			slices.Sort(named)
			res.NamingHelpers = append(res.NamingHelpers, HelperEntry{File: h, Modules: named})
		} else if len(mods) > 0 {
			res.ThroughHelpers = append(res.ThroughHelpers, HelperEntry{File: h, Modules: mods})
		}
	}

	for _, dir := range engineDirs {
		count := LineCount{Dir: dir}
		for _, f := range files {
			if isLuau(f) && underDir(f, dir) {
				count.Files++
				count.Lines += strings.Count(input.Files[f], "\n")
			}
		}
		res.LineCounts = append(res.LineCounts, count)
	}

	inLuau := ParseLuauCommands(input.Files[mainFile], input.HasBoundedPl)
	inGo := ParseGoCommands(input.Files[goCommands])
	names := slices.Concat(inLuau, inGo)
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		entry := CommandEntry{Name: name, Form: "Luau"}
		if slices.Contains(inGo, name) {
			entry.Form = "Go"
			if slices.Contains(inLuau, name) {
				report(fmt.Sprintf("dual live command %q: present in both %s and %s", name, goCommands, mainFile))
			}
		} else if name == "run" && input.HasBoundedPl {
			entry.Note = "perl: bounded.pl"
		}
		res.Commands = append(res.Commands, entry)
	}

	slices.Sort(res.BothFormSpecs)
	res.ReachByFile = r.mods
	res.Problems = sortedSet(problems)
	return res
}
