// Package goaffected selects the Go packages a change affects (f0615): the reverse-dependency closure, through
// `go list -deps -json ./...`, of the packages whose files changed, plus the packages whose tests read a changed file
// outside the module (WatchedScripts) or build a changed package at test time (RuntimeEdges), plus the always-run
// package (AlwaysOn) for any Go change. A test file or testdata change selects only its own package. Whatever the
// selection cannot place (go.mod, go.sum, a module-root Go file, a Go file in a folder that is no package) selects the
// whole module. LoadGraph and cmd/goaffected are the edge; everything else is pure.
package goaffected

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Package is one package of the module, as `go list -deps -json ./...` reports it.
type Package struct {
	ImportPath   string
	RelDir       string   // slash path from the module root ("" for the root package)
	Imports      []string // non-test imports
	TestImports  []string // imports of the package's own _test.go files
	XTestImports []string // imports of its external _test package
	Deps         []string // transitive non-test dependencies
}

// Graph holds the module's packages and the folder each sits in.
type Graph struct {
	Module   string
	Packages map[string]Package // ImportPath -> Package
	DirToPkg map[string]string  // RelDir -> ImportPath
}

// WatchedScript maps a repository-relative file or folder to the module-relative package folders whose tests read or run it.
type WatchedScript struct {
	Prefix   string
	Packages []string
}

// Result is the selection: All (print "./..."), or sorted "./<RelDir>" patterns ("." for the root package).
type Result struct {
	All      bool
	Packages []string
}

// WatchedScripts returns the files and folders outside the module that some package's tests read or run, with those
// packages. internal/modtest's TestOutsideReadsAreWatched keeps it complete: every test that reads outside its package
// names the row that covers it in a `// affected:` comment.
func WatchedScripts() []WatchedScript {
	return []WatchedScript{
		{"zn", []string{"cmd/zn", "internal/porttest", "internal/znguards/repoguards"}},
		{"z-nile/lib/fence.sh", []string{"internal/proc", "internal/znguards/repoguards"}},
		{"z-nile/lib/git-hooks", []string{"internal/znguards/repoguards"}},
		{"z-nile/lib/gobuild.sh", []string{"cmd/znlive"}},
		{"z-nile/lib/goenv.sh", []string{"cmd/znlive"}},
		{"z-nile/lib/kzone.sh", []string{"internal/kzone"}},
		{"z-nile/lib/znbuild.sh", []string{"internal/release"}},
		{"z-nile/lib", []string{"cmd/zn", "internal/porttest", "internal/proofcache", "internal/scratch", "internal/znguards/repoguards"}},
		{"z-nile/bin/git", []string{"internal/gitx", "internal/cmd/wrap"}},
		{"z-nile/bin", []string{"internal/porttest"}},
		{"z-nile/vendor/marked.umd.js", []string{"internal/cmd/board", "internal/cmd/sync"}},
		{"z-nile/vendor", []string{"cmd/zn", "internal/porttest"}},
		{"z-nile/templates/board.html", []string{"internal/cmd/board", "internal/cmd/sync"}},
		{"z-nile/templates/raft/check.sh", []string{"internal/raftcheck"}},
		{"z-nile/templates", []string{"cmd/zn", "internal/porttest"}},
		{"z-nile/check.sh", []string{"internal/proofcache", "internal/znguards/repoguards"}},
		{"z-nile/projects.toml", []string{"internal/cmd/sync", "internal/znguards/repoguards"}},
		{"z-nile/tests/lib", []string{"internal/testpool", "internal/proofcache", "internal/scratch", "internal/znguards/repoguards"}},
		{"z-nile/tests", []string{"internal/znguards/repoguards"}},
		{"scripts", []string{"internal/znguards/repoguards"}},
		{".luaurc", []string{"internal/znguards/repoguards"}},
		{"z-nile/.luaurc", []string{"internal/znguards/repoguards"}},
		{"pickman/scripts", []string{"internal/znguards/repoguards"}},
		{"portal/scripts", []string{"internal/znguards/repoguards"}},
		{"pickman/tests", []string{"internal/znguards/repoguards"}},
		{"arcade/tests", []string{"internal/znguards/repoguards"}},
		{"portal/tests", []string{"internal/znguards/repoguards"}},
		{"snake/tests", []string{"internal/znguards/repoguards"}},
		{"invaders/tests", []string{"internal/znguards/repoguards"}},
		{"asteroids/tests", []string{"internal/znguards/repoguards"}},
		{"artillery/tests", []string{"internal/znguards/repoguards"}},
		{"z-nile/tests/fixtures/inside-code-cases.json", []string{"internal/cmd/livefacts"}},
		{"z-nile/tests/tooling", []string{"cmd/znlive", "internal/modtest"}},
		{"z-nile/skills/z-work/SKILL.md", []string{"internal/cmd/work"}},
		{"z-nile/skills/z-design/SKILL.md", []string{"internal/cmd/checkdesign"}},
		{"z-nile/skills/zz-review/SKILL.md", []string{"internal/cmd/checkdesign", "internal/cmd/skills"}},
		{"z-nile/skills/z-idea/SKILL.md", []string{"internal/cmd/skills"}},
		{"z-nile/skills/z-design/checklists", []string{"internal/cmd/skills"}},
		{"z-nile/skills", []string{"internal/wrapper"}},
		{"pickman/skills", []string{"internal/wrapper"}},
		{"rokit.toml", []string{"internal/cmd/check", "internal/proofcache"}},
		{"z-nile/go/cmd/zn/commands.go", []string{"internal/cmd/gostatus"}},
		{"z-nile/go/internal/porttest/testdata/port", []string{"internal/goaffected"}},
	}
}

// RuntimeEdges returns, for a package folder, the folders whose tests build or run it at test time with no Go import
// (`go build ./cmd/zn`), which go list cannot see. Select applies the "cmd/zn" entry only when "cmd/zn" itself is
// directly seeded (a non-test change inside cmd/zn or a WatchedScripts row naming "cmd/zn"), never transitively from
// packages cmd/zn imports; non-"cmd/zn" entries stay transitive in reverse.
func RuntimeEdges() map[string][]string {
	return map[string][]string{
		"cmd/zn": {"internal/porttest", "internal/cmd/sync"},
	}
}

// PorttestPackages returns the sorted module-relative internal/cmd package folders exercised by internal/porttest
// through the compiled zn binary (all golden-* prefixes, direct commands guardutil, newcmd, ready, recombine, stage,
// status, stop, unfold, and subprocess-exercised handlers run, worktree, wrap).
func PorttestPackages() []string {
	return []string{
		"internal/cmd/affected",
		"internal/cmd/approve",
		"internal/cmd/board",
		"internal/cmd/compact",
		"internal/cmd/dispatch",
		"internal/cmd/gostatus",
		"internal/cmd/guardbash",
		"internal/cmd/guardutil",
		"internal/cmd/idea",
		"internal/cmd/land",
		"internal/cmd/locallimit",
		"internal/cmd/migrate",
		"internal/cmd/newcmd",
		"internal/cmd/proofcache",
		"internal/cmd/reachcheck",
		"internal/cmd/ready",
		"internal/cmd/recombine",
		"internal/cmd/remap",
		"internal/cmd/renumber",
		"internal/cmd/roots",
		"internal/cmd/run",
		"internal/cmd/settings",
		"internal/cmd/specs",
		"internal/cmd/stage",
		"internal/cmd/staticcache",
		"internal/cmd/status",
		"internal/cmd/stop",
		"internal/cmd/sync",
		"internal/cmd/unfold",
		"internal/cmd/vacuousexempt",
		"internal/cmd/watchcheck",
		"internal/cmd/watchcmd",
		"internal/cmd/watchtrace",
		"internal/cmd/work",
		"internal/cmd/worktree",
		"internal/cmd/wrap",
	}
}

// AlwaysOn returns the package folders every Go change selects: the module-wide rules.
func AlwaysOn() []string { return []string{"internal/modtest"} }

// listed is the part of one `go list -json` package that the selection reads.
type listed struct {
	ImportPath   string
	Dir          string
	Standard     bool
	Imports      []string
	TestImports  []string
	XTestImports []string
	Deps         []string
	Module       *struct {
		Path string
		Dir  string
		Main bool
	}
	Error      *struct{ Err string }
	DepsErrors []struct{ Err string }
}

// ParseGoList decodes the JSON stream of `go list -deps -json ./...` run in the module at moduleDir. It keeps only the
// main module's packages, takes each package's folder relative to its module's folder (moduleDir when go list names
// none), and fails, naming go list -deps and the package, when a module package does not load.
func ParseGoList(r io.Reader, moduleDir string) (Graph, error) {
	g := Graph{Packages: map[string]Package{}, DirToPkg: map[string]string{}}
	dec := json.NewDecoder(r)
	for {
		var p listed
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return Graph{}, fmt.Errorf("go list -deps: the output does not parse: %v", err)
		}
		if p.Standard || p.Module == nil || !p.Module.Main {
			continue
		}
		if p.Error != nil {
			return Graph{}, fmt.Errorf("go list -deps: package %s does not load: %s", p.ImportPath, p.Error.Err)
		}
		if len(p.DepsErrors) > 0 {
			return Graph{}, fmt.Errorf("go list -deps: package %s does not load: %s", p.ImportPath, p.DepsErrors[0].Err)
		}
		root := p.Module.Dir
		if root == "" {
			root = moduleDir
		}
		rel, ok := relDir(root, p.Dir)
		if !ok {
			continue
		}
		g.Module = p.Module.Path
		g.Packages[p.ImportPath] = Package{
			ImportPath: p.ImportPath, RelDir: rel,
			Imports: p.Imports, TestImports: p.TestImports, XTestImports: p.XTestImports, Deps: p.Deps,
		}
		g.DirToPkg[rel] = p.ImportPath
	}
	return g, nil
}

// relDir is dir relative to root as a slash path ("" for root itself), comparing both as given, then symlink-resolved.
func relDir(root, dir string) (string, bool) {
	try := func(a, b string) (string, bool) {
		rel, err := filepath.Rel(a, b)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", false
		}
		if rel = filepath.ToSlash(rel); rel == "." {
			rel = ""
		}
		return rel, true
	}
	if rel, ok := try(filepath.Clean(root), filepath.Clean(dir)); ok {
		return rel, true
	}
	ra, err1 := filepath.EvalSymlinks(root)
	rb, err2 := filepath.EvalSymlinks(dir)
	if err1 != nil || err2 != nil {
		return "", false
	}
	return try(ra, rb)
}

// LoadGraph runs `go list -deps -json ./...` in goDir with GOTOOLCHAIN=local and parses it. A non-zero exit is an
// error naming go list -deps and its stderr.
func LoadGraph(ctx context.Context, goDir string, environ []string) (Graph, error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-deps", "-json", "./...")
	cmd.Dir = goDir
	cmd.Env = append(append([]string(nil), environ...), "GOTOOLCHAIN=local")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return Graph{}, fmt.Errorf("go list -deps -json ./... failed in %s: %s", goDir, strings.ReplaceAll(msg, "\n", "; "))
	}
	abs, err := filepath.Abs(goDir)
	if err != nil {
		abs = goDir
	}
	return ParseGoList(&out, abs)
}

// Select returns the packages a change to the repository-relative paths changed affects, for the module at goPrefix
// (a repository-relative folder, such as "z-nile/go").
func Select(g Graph, goPrefix string, changed []string) Result {
	prefix := strings.Trim(strings.TrimPrefix(filepath.ToSlash(goPrefix), "./"), "/")
	if prefix == "." {
		prefix = "" // a module at the repository's root owns every path
	}
	seeds, direct := map[string]bool{}, map[string]bool{}
	anyGo := false
	for _, raw := range changed {
		f := strings.TrimPrefix(filepath.ToSlash(raw), "./")
		if f == "" {
			continue
		}
		rel, ok := f, true
		if prefix != "" {
			rel, ok = strings.CutPrefix(f, prefix+"/")
		}
		if ok && rel != "" {
			isGo := strings.HasSuffix(rel, ".go")
			inTestdata := slices.Contains(strings.Split(rel, "/"), "testdata")
			if rel == "go.mod" || rel == "go.sum" || (isGo && !strings.Contains(rel, "/")) {
				return Result{All: true}
			}
			var ip string
			var found bool
			if isGo && !inTestdata {
				ip, found = g.DirToPkg[path.Dir(rel)] // a Go file belongs to the package in exactly its folder
			} else {
				ip, found = nearest(g, path.Dir(rel)) // testdata and other files: the nearest package above
			}
			if !found {
				return Result{All: true} // a deleted or moved package, or a file go list did not load
			}
			if strings.HasSuffix(rel, "_test.go") || inTestdata {
				direct[ip] = true // no other package imports a test file or another package's testdata
			} else {
				seeds[ip] = true
			}
			anyGo = anyGo || isGo
		}
		for _, ws := range WatchedScripts() {
			if f == ws.Prefix || strings.HasPrefix(f, ws.Prefix+"/") {
				for _, d := range ws.Packages {
					if ip, ok := g.DirToPkg[d]; ok {
						seeds[ip] = true
					}
				}
			}
		}
	}
	if znIP, ok := g.DirToPkg["cmd/zn"]; ok && seeds[znIP] {
		for _, dst := range RuntimeEdges()["cmd/zn"] {
			if d, ok := g.DirToPkg[dst]; ok {
				direct[d] = true
			}
		}
	}
	if anyGo {
		for _, d := range AlwaysOn() {
			if ip, ok := g.DirToPkg[d]; ok {
				direct[ip] = true
			}
		}
	}
	rev := reverse(g)
	selected := map[string]bool{}
	queue := make([]string, 0, len(seeds))
	for ip := range seeds {
		queue = append(queue, ip)
	}
	for len(queue) > 0 {
		ip := queue[0]
		queue = queue[1:]
		if selected[ip] {
			continue
		}
		selected[ip] = true
		queue = append(queue, rev[ip]...)
	}
	for ip := range direct {
		selected[ip] = true
	}
	if len(selected) == 0 {
		return Result{}
	}
	out := make([]string, 0, len(selected))
	for ip := range selected {
		if rel := g.Packages[ip].RelDir; rel == "" {
			out = append(out, ".")
		} else {
			out = append(out, "./"+rel)
		}
	}
	sort.Strings(out)
	return Result{Packages: out}
}

// nearest is the package in the folder dir or the nearest folder above it.
func nearest(g Graph, dir string) (string, bool) {
	for d := dir; ; d = path.Dir(d) {
		if d == "." {
			d = ""
		}
		if ip, ok := g.DirToPkg[d]; ok {
			return ip, true
		}
		if d == "" {
			return "", false
		}
	}
}

// reverse maps each module package to the module packages that import it (directly, from tests, or transitively) or
// build it at test time.
func reverse(g Graph) map[string][]string {
	return reverseWith(g, RuntimeEdges())
}

// reverseWith builds the reverse-dependency map using edges for non-"cmd/zn" RuntimeEdges entries
// and PorttestPackages() -> internal/porttest.
func reverseWith(g Graph, edges map[string][]string) map[string][]string {
	rev := map[string][]string{}
	add := func(dep, user string) {
		if _, ok := g.Packages[dep]; ok && dep != user && !slices.Contains(rev[dep], user) {
			rev[dep] = append(rev[dep], user)
		}
	}
	for ip, p := range g.Packages {
		for _, list := range [][]string{p.Imports, p.TestImports, p.XTestImports, p.Deps} {
			for _, d := range list {
				add(d, ip)
			}
		}
	}
	for src, dsts := range edges {
		if src == "cmd/zn" {
			continue
		}
		s, ok := g.DirToPkg[src]
		if !ok {
			continue
		}
		for _, dst := range dsts {
			if d, ok := g.DirToPkg[dst]; ok {
				add(s, d)
			}
		}
	}
	if portIP, ok := g.DirToPkg["internal/porttest"]; ok {
		for _, src := range PorttestPackages() {
			if s, ok := g.DirToPkg[src]; ok {
				add(s, portIP)
			}
		}
	}
	return rev
}
