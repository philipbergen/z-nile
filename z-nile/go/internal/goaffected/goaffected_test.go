package goaffected

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// graph builds a Graph of module "m" from folder -> direct imports (module folders), with Deps the transitive closure.
func graph(imports map[string][]string, testImports, xtestImports map[string][]string) Graph {
	g := Graph{Module: "m", Packages: map[string]Package{}, DirToPkg: map[string]string{}}
	ip := func(d string) string {
		if d == "" {
			return "m"
		}
		return "m/" + d
	}
	var deps func(d string, seen map[string]bool)
	deps = func(d string, seen map[string]bool) {
		for _, x := range imports[d] {
			if !seen[ip(x)] {
				seen[ip(x)] = true
				deps(x, seen)
			}
		}
	}
	for d := range imports {
		seen := map[string]bool{}
		deps(d, seen)
		var ds []string
		for k := range seen {
			ds = append(ds, k)
		}
		conv := func(list []string) []string {
			var out []string
			for _, x := range list {
				out = append(out, ip(x))
			}
			return out
		}
		g.Packages[ip(d)] = Package{ImportPath: ip(d), RelDir: d, Imports: conv(imports[d]), TestImports: conv(testImports[d]), XTestImports: conv(xtestImports[d]), Deps: ds}
		g.DirToPkg[d] = ip(d)
	}
	return g
}

func fixture() Graph {
	return graph(map[string][]string{
		"":                  nil,
		"a":                 nil,
		"b":                 {"a"},
		"b/nested":          nil,
		"c":                 nil,
		"d":                 nil,
		"e":                 nil,
		"f":                 {"b"},
		"cmd/zn":            nil,
		"internal/porttest": nil,
		"internal/cmd/sync": nil,
		"internal/proc":     nil,
		"internal/modtest":  nil,
	}, map[string][]string{"c": {"a"}}, map[string][]string{"d": {"a"}})
}

func TestSelectIsTheReverseClosure(t *testing.T) {
	t.Parallel()
	g := fixture()
	mod := []string{"./internal/modtest"}
	cases := []struct {
		name    string
		changed []string
		want    Result
	}{
		{"nothing changed", nil, Result{}},
		{"a production file reaches importers, test importers and transitive importers", []string{"z/a/a.go"}, Result{Packages: append([]string{"./a", "./b", "./c", "./d", "./f"}, mod...)}},
		{"a test file stays in its package", []string{"z/a/a_test.go"}, Result{Packages: append([]string{"./a"}, mod...)}},
		{"testdata stays in its package and is no Go change", []string{"z/a/testdata/x.txt"}, Result{Packages: []string{"./a"}}},
		{"a Go file in testdata stays in its package", []string{"z/a/testdata/deep/x.go"}, Result{Packages: append([]string{"./a"}, mod...)}},
		{"a non-Go file belongs to the nearest package above", []string{"z/b/nested/notes/x.md"}, Result{Packages: []string{"./b/nested"}}},
		{"a nested package is its own", []string{"z/b/nested/n.go"}, Result{Packages: append([]string{"./b/nested"}, mod...)}},
		{"a middle package reaches its importers only", []string{"z/b/b.go"}, Result{Packages: append([]string{"./b", "./f"}, mod...)}},
		{"go.mod selects everything", []string{"z/go.mod"}, Result{All: true}},
		{"go.sum selects everything", []string{"z/go.sum"}, Result{All: true}},
		{"a module-root Go file selects everything", []string{"z/root.go"}, Result{All: true}},
		{"a Go file in a folder that is no package selects everything", []string{"z/gone/gone.go"}, Result{All: true}},
		{"a Go file under a package folder but not in one selects everything", []string{"z/b/nested/deeper/x.go"}, Result{All: true}},
		{"a path outside that no row names selects nothing", []string{"docs/x.md", "pickman/src/a.luau"}, Result{}},
		{"a runtime edge: cmd/zn reaches the packages that build it", []string{"z/cmd/zn/main.go"}, Result{Packages: append([]string{"./cmd/zn", "./internal/cmd/sync"}, append(mod, "./internal/porttest")...)}},
		{"a watched file seeds every row it is under, with no Go change", []string{"z-nile/lib/fence.sh"}, Result{Packages: []string{"./cmd/zn", "./internal/cmd/sync", "./internal/porttest", "./internal/proc"}}},
		{"a file under a watched folder seeds the folder's row", []string{"z-nile/bin/git"}, Result{Packages: []string{"./internal/porttest"}}},
		{"the root package prints as a dot", []string{"z/notes.md"}, Result{Packages: []string{"."}}},
	}
	for _, c := range cases {
		got := Select(g, "z", c.changed)
		sortStrings(c.want.Packages)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Select(%v) = %+v, want %+v", c.name, c.changed, got, c.want)
		}
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func TestSelectIgnoresRowsAndEdgesWhosePackagesAreGone(t *testing.T) {
	t.Parallel()
	g := graph(map[string][]string{"cmd/zn": nil, "x": nil}, nil, nil)
	if got := Select(g, "z", []string{"z/cmd/zn/main.go"}); !reflect.DeepEqual(got, Result{Packages: []string{"./cmd/zn"}}) {
		t.Errorf("an edge to a package not in the graph adds nothing: %+v", got)
	}
	if got := Select(g, "z", []string{"z-nile/check.sh"}); !reflect.DeepEqual(got, Result{}) {
		t.Errorf("a row whose packages are not in the graph adds nothing: %+v", got)
	}
}

func TestTablesNameModuleFolders(t *testing.T) {
	t.Parallel()
	for _, ws := range WatchedScripts() {
		if ws.Prefix == "" || strings.HasSuffix(ws.Prefix, "/") || len(ws.Packages) == 0 {
			t.Errorf("row %+v: a prefix with no trailing slash and at least one package", ws)
		}
		for _, p := range ws.Packages {
			if strings.HasPrefix(p, "./") || strings.HasPrefix(p, "/") || p == "" {
				t.Errorf("row %s names %q: a module-relative folder", ws.Prefix, p)
			}
		}
	}
	if !reflect.DeepEqual(AlwaysOn(), []string{"internal/modtest"}) {
		t.Errorf("AlwaysOn() = %v", AlwaysOn())
	}
	if !reflect.DeepEqual(RuntimeEdges()["cmd/zn"], []string{"internal/porttest", "internal/cmd/sync"}) {
		t.Errorf("RuntimeEdges() = %v", RuntimeEdges())
	}
	portPkgs := PorttestPackages()
	if len(portPkgs) == 0 {
		t.Fatal("PorttestPackages() must not be empty")
	}
	for i, p := range portPkgs {
		if strings.HasPrefix(p, "./") || strings.HasPrefix(p, "/") || p == "" {
			t.Errorf("PorttestPackages()[%d] = %q: want a module-relative folder", i, p)
		}
		if i > 0 && p <= portPkgs[i-1] {
			t.Errorf("PorttestPackages() must be sorted and unique: %q after %q", p, portPkgs[i-1])
		}
	}
}

func TestParseGoListKeepsTheMainModule(t *testing.T) {
	t.Parallel()
	stream := `{"ImportPath":"fmt","Dir":"/goroot/src/fmt","Standard":true}
{"ImportPath":"other.example/x","Dir":"/mods/x","Module":{"Path":"other.example","Dir":"/mods","Main":false}}
{"ImportPath":"m/a","Dir":"/src/m/a","Module":{"Path":"m","Dir":"/src/m","Main":true},"Imports":["fmt"]}
{"ImportPath":"m/b","Dir":"/src/m/b","Module":{"Path":"m","Dir":"/src/m","Main":true},"Imports":["m/a"],"Deps":["fmt","m/a"],"TestImports":["testing"],"XTestImports":["m/b"]}
{"ImportPath":"m","Dir":"/src/m","Module":{"Path":"m","Dir":"/src/m","Main":true}}
`
	g, err := ParseGoList(strings.NewReader(stream), "/ignored")
	if err != nil {
		t.Fatal(err)
	}
	if g.Module != "m" || len(g.Packages) != 3 {
		t.Fatalf("module %q packages %v", g.Module, g.Packages)
	}
	if g.DirToPkg["a"] != "m/a" || g.DirToPkg[""] != "m" || g.DirToPkg["b"] != "m/b" {
		t.Fatalf("DirToPkg %v", g.DirToPkg)
	}
	if b := g.Packages["m/b"]; !reflect.DeepEqual(b.Deps, []string{"fmt", "m/a"}) || !reflect.DeepEqual(b.XTestImports, []string{"m/b"}) {
		t.Fatalf("m/b %+v", b)
	}
	for _, bad := range []string{
		`{"ImportPath":"m/a","Dir":"/src/m/a","Module":{"Path":"m","Dir":"/src/m","Main":true},"Error":{"Err":"no Go files"}}`,
		`{"ImportPath":"m/a","Dir":"/src/m/a","Module":{"Path":"m","Dir":"/src/m","Main":true},"DepsErrors":[{"Err":"cycle"}]}`,
		`{not json`,
	} {
		if _, err := ParseGoList(strings.NewReader(bad), "/src/m"); err == nil || !strings.Contains(err.Error(), "go list -deps") {
			t.Errorf("%s: want an error naming go list -deps, got %v", bad, err)
		}
	}
}

func TestParseGoListResolvesALinkedModuleFolder(t *testing.T) {
	t.Parallel()
	real := t.TempDir()
	if err := os.MkdirAll(filepath.Join(real, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	stream := `{"ImportPath":"m/a","Dir":"` + filepath.Join(real, "a") + `","Module":{"Path":"m","Dir":"` + link + `","Main":true}}`
	g, err := ParseGoList(strings.NewReader(stream), "")
	if err != nil {
		t.Fatal(err)
	}
	if g.DirToPkg["a"] != "m/a" {
		t.Fatalf("a module folder reached through a link must still place its packages: %v", g.DirToPkg)
	}
}

func TestLoadGraphRunsGoList(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(rel, text string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module fixmod\n\ngo 1.24\n")
	write("a/a.go", "package a\n")
	write("b/b.go", "package b\n\nimport _ \"fixmod/a\"\n")
	g, err := LoadGraph(context.Background(), dir, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if got := Select(g, "mod", []string{"mod/a/a.go"}); !reflect.DeepEqual(got, Result{Packages: []string{"./a", "./b"}}) {
		t.Fatalf("Select = %+v", got)
	}
	write("broken/broken.go", "this is not Go\n")
	if _, err := LoadGraph(context.Background(), dir, os.Environ()); err == nil || !strings.Contains(err.Error(), "go list -deps") || strings.Contains(err.Error(), "\n") {
		t.Fatalf("a module go list cannot load: want a one-line error naming go list -deps, got %v", err)
	}
}

// A module at the repository's root (--go-prefix . or an empty prefix) owns every path: its files select as any
// module's do, and nothing fails open to an empty selection (final-review-001 F4).
func TestSelectAModuleAtTheRepositoryRoot(t *testing.T) {
	t.Parallel()
	g := fixture()
	mod := []string{"./internal/modtest"}
	for _, prefix := range []string{".", "", "./", "/"} {
		for _, c := range []struct {
			changed string
			want    Result
		}{
			{"go.mod", Result{All: true}},
			{"./go.sum", Result{All: true}},
			{"root.go", Result{All: true}},
			{"a/a.go", Result{Packages: append([]string{"./a", "./b", "./c", "./d", "./f"}, mod...)}},
			{"a/a_test.go", Result{Packages: append([]string{"./a"}, mod...)}},
			{"notes.md", Result{Packages: []string{"."}}},
		} {
			got := Select(g, prefix, []string{c.changed})
			sortStrings(c.want.Packages)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("prefix %q: Select(%s) = %+v, want %+v", prefix, c.changed, got, c.want)
			}
		}
	}
}

func TestSelectGuardWatchedPathsAreLeafOnly(t *testing.T) {
	t.Parallel()
	g := graph(map[string][]string{
		"cmd/zn":                       nil,
		"internal/porttest":            nil,
		"internal/proofcache":          nil,
		"internal/proc":                nil,
		"internal/cmd/sync":            nil,
		"internal/modtest":             nil,
		"internal/znguards/repoguards": nil,
	}, nil, nil)
	leaf := Result{Packages: []string{"./internal/znguards/repoguards"}}
	for _, p := range []string{
		".luaurc",
		"z-nile/.luaurc",
		"pickman/scripts/cicd.luau",
		"portal/scripts/cicd.luau",
		"pickman/tests/unit/Maze.spec.luau",
		"arcade/tests/unit/x.spec.luau",
		"portal/tests/unit/x.spec.luau",
		"snake/tests/unit/x.spec.luau",
		"invaders/tests/unit/x.spec.luau",
		"asteroids/tests/unit/x.spec.luau",
		"artillery/tests/unit/x.spec.luau",
	} {
		if got := Select(g, "z-nile/go", []string{p}); !reflect.DeepEqual(got, leaf) {
			t.Errorf("Select(%s) = %+v, want %+v", p, got, leaf)
		}
	}
	acGot := Select(g, "z-nile/go", []string{"z-nile/lib/ac.sh"})
	wantAC := Result{Packages: []string{"./cmd/zn", "./internal/cmd/sync", "./internal/porttest", "./internal/proofcache", "./internal/znguards/repoguards"}}
	if !reflect.DeepEqual(acGot, wantAC) {
		t.Errorf("Select(z-nile/lib/ac.sh) = %+v, want %+v", acGot, wantAC)
	}
}

func TestPorttestPackagesCoverGoldens(t *testing.T) {
	t.Parallel()
	// affected: z-nile/go/internal/porttest/testdata/port
	entries, err := os.ReadDir(filepath.Join("..", "porttest", "testdata", "port"))
	if err != nil {
		t.Fatalf("read porttest goldens: %v", err)
	}
	listed := map[string]bool{}
	for _, p := range PorttestPackages() {
		listed[p] = true
	}
	aliases := map[string]string{
		"go-status":       "gostatus",
		"guard":           "guardutil",
		"guard-bash":      "guardbash",
		"local-limit":     "locallimit",
		"proof-cache":     "proofcache",
		"reach-check":     "reachcheck",
		"static-cache":    "staticcache",
		"vacuous-exempt":  "vacuousexempt",
		"watch-bootstrap": "watchcmd",
		"watch-check":     "watchcheck",
		"watch-kick":      "watchcmd",
		"watch-net":       "watchcmd",
		"watch-trace":     "watchtrace",
	}
	seen := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "golden-") || !strings.HasSuffix(name, ".txt") {
			continue
		}
		prefix, _, ok := strings.Cut(strings.TrimPrefix(name, "golden-"), "__")
		if !ok || prefix == "" {
			continue
		}
		seen++
		pkg := prefix
		if mapped, ok := aliases[prefix]; ok {
			pkg = mapped
		}
		want := "internal/cmd/" + pkg
		if !listed[want] {
			t.Errorf("golden prefix %q (file %s) maps to %s, which is missing from PorttestPackages()", prefix, name, want)
		}
	}
	if seen == 0 {
		t.Fatal("found no golden-*.txt files under ../porttest/testdata/port")
	}
}

func TestSelectNarrowsCmdZnRuntimeEdge(t *testing.T) {
	t.Parallel()
	g := graph(map[string][]string{
		"cmd/zn":                {"internal/cmd/dream", "internal/cmd/land", "internal/cmd/run", "internal/cmd/sync", "internal/cmd/worktree", "internal/cmd/wrap"},
		"internal/cmd/dream":    nil,
		"internal/cmd/land":     {"internal/cmd/idutil"},
		"internal/cmd/idutil":   nil,
		"internal/cmd/run":      nil,
		"internal/cmd/worktree": nil,
		"internal/cmd/wrap":     nil,
		"internal/cmd/sync":     {"internal/syncdep"},
		"internal/syncdep":      nil,
		"internal/goaffected":   nil,
		"internal/porttest":     nil,
		"internal/modtest":      nil,
		"internal/proc":         nil,
		"internal/other":        nil,
		"internal/otherleaf":    nil,
		"internal/othercaller":  nil,
	}, nil, nil)
	mod := []string{"./internal/modtest"}
	cases := []struct {
		name    string
		changed []string
		want    Result
	}{
		{
			name:    "unexercised leaf imported by cmd/zn excludes porttest and sync",
			changed: []string{"z/internal/cmd/dream/dream.go"},
			want:    Result{Packages: append([]string{"./cmd/zn", "./internal/cmd/dream"}, mod...)},
		},
		{
			name:    "porttest-exercised package not imported by sync selects porttest only",
			changed: []string{"z/internal/cmd/land/land.go"},
			want:    Result{Packages: append([]string{"./cmd/zn", "./internal/cmd/land", "./internal/porttest"}, mod...)},
		},
		{
			name:    "transitive dep of porttest-exercised package not imported by sync selects porttest only",
			changed: []string{"z/internal/cmd/idutil/ids.go"},
			want:    Result{Packages: append([]string{"./cmd/zn", "./internal/cmd/idutil", "./internal/cmd/land", "./internal/porttest"}, mod...)},
		},
		{
			name:    "direct dep of sync still selects sync via Go reverse closure",
			changed: []string{"z/internal/syncdep/dep.go"},
			want:    Result{Packages: append([]string{"./cmd/zn", "./internal/cmd/sync", "./internal/porttest", "./internal/syncdep"}, mod...)},
		},
		{
			name:    "cmd/zn test edit stays local without triggering runtime edges",
			changed: []string{"z/cmd/zn/main_test.go"},
			want:    Result{Packages: append([]string{"./cmd/zn"}, mod...)},
		},
		{
			name:    "direct cmd/zn production edit retains porttest and sync",
			changed: []string{"z/cmd/zn/main.go"},
			want:    Result{Packages: append([]string{"./cmd/zn", "./internal/cmd/sync", "./internal/porttest"}, mod...)},
		},
		{
			name:    "watched script seeding cmd/zn retains porttest and sync",
			changed: []string{"z-nile/lib/fence.sh"},
			want:    Result{Packages: []string{"./cmd/zn", "./internal/cmd/sync", "./internal/porttest", "./internal/proc"}},
		},
		{
			name:    "subprocess-exercised run selects porttest without sync",
			changed: []string{"z/internal/cmd/run/run.go"},
			want:    Result{Packages: append([]string{"./cmd/zn", "./internal/cmd/run", "./internal/porttest"}, mod...)},
		},
		{
			name:    "subprocess-exercised worktree selects porttest without sync",
			changed: []string{"z/internal/cmd/worktree/worktree.go"},
			want:    Result{Packages: append([]string{"./cmd/zn", "./internal/cmd/worktree", "./internal/porttest"}, mod...)},
		},
		{
			name:    "subprocess-exercised wrap selects porttest without sync",
			changed: []string{"z/internal/cmd/wrap/wrap.go"},
			want:    Result{Packages: append([]string{"./cmd/zn", "./internal/cmd/wrap", "./internal/porttest"}, mod...)},
		},
	}
	for _, c := range cases {
		got := Select(g, "z", c.changed)
		sortStrings(c.want.Packages)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Select(%v) = %+v, want %+v", c.name, c.changed, got, c.want)
		}
	}

	goldenGot := Select(g, "z-nile/go", []string{"z-nile/go/internal/porttest/testdata/port/golden-pdi__new.txt"})
	wantGolden := Result{Packages: []string{"./internal/goaffected", "./internal/porttest"}}
	if !reflect.DeepEqual(goldenGot, wantGolden) {
		t.Errorf("new golden file under testdata/port selects goaffected and porttest: got %+v, want %+v", goldenGot, wantGolden)
	}

	// Non-"cmd/zn" RuntimeEdges entries stay transitive in reverseWith.
	rev := reverseWith(g, map[string][]string{
		"internal/other": {"internal/othercaller"},
		"cmd/zn":         {"internal/porttest", "internal/cmd/sync"},
	})
	otherIP := g.DirToPkg["internal/other"]
	callerIP := g.DirToPkg["internal/othercaller"]
	if !reflect.DeepEqual(rev[otherIP], []string{callerIP}) {
		t.Errorf("non-cmd/zn RuntimeEdges entry must stay in reverse graph: rev[%s] = %v, want [%s]", otherIP, rev[otherIP], callerIP)
	}
	znIP := g.DirToPkg["cmd/zn"]
	if len(rev[znIP]) != 0 {
		t.Errorf("cmd/zn RuntimeEdges entry must not be added to reverse graph: rev[%s] = %v", znIP, rev[znIP])
	}
}

func TestSelectNarrowedWatchedScripts(t *testing.T) {
	t.Parallel()
	g := graph(map[string][]string{
		"cmd/zn":                   nil,
		"internal/porttest":        nil,
		"internal/cmd/board":       nil,
		"internal/cmd/sync":        nil,
		"internal/cmd/skills":      nil,
		"internal/cmd/checkdesign": nil,
		"internal/raftcheck":       nil,
		"internal/wrapper":         nil,
	}, nil, nil)
	cases := []struct {
		changed string
		want    Result
	}{
		{"z-nile/templates/explainer.html", Result{Packages: []string{"./cmd/zn", "./internal/cmd/sync", "./internal/porttest"}}},
		{"z-nile/templates/board.html", Result{Packages: []string{"./cmd/zn", "./internal/cmd/board", "./internal/cmd/sync", "./internal/porttest"}}},
		{"z-nile/templates/raft/check.sh", Result{Packages: []string{"./cmd/zn", "./internal/cmd/sync", "./internal/porttest", "./internal/raftcheck"}}},
		{"z-nile/vendor/elk.bundled.js", Result{Packages: []string{"./cmd/zn", "./internal/cmd/sync", "./internal/porttest"}}},
		{"z-nile/vendor/marked.umd.js", Result{Packages: []string{"./cmd/zn", "./internal/cmd/board", "./internal/cmd/sync", "./internal/porttest"}}},
		{"z-nile/skills/z-raft/SKILL.md", Result{Packages: []string{"./internal/wrapper"}}},
		{"z-nile/skills/z-idea/SKILL.md", Result{Packages: []string{"./internal/cmd/skills", "./internal/wrapper"}}},
		{"z-nile/skills/zz-review/SKILL.md", Result{Packages: []string{"./internal/cmd/checkdesign", "./internal/cmd/skills", "./internal/wrapper"}}},
		{"z-nile/skills/z-design/checklists/feature.md", Result{Packages: []string{"./internal/cmd/skills", "./internal/wrapper"}}},
	}
	for _, c := range cases {
		got := Select(g, "z-nile/go", []string{c.changed})
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Select(%s) = %+v, want %+v", c.changed, got, c.want)
		}
	}
}
