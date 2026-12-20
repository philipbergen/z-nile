package watchmap

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"znile/internal/goaffected"
	"znile/internal/projects"
)

const demoSpec, toolSpec = "demo/tests/a.spec.luau", "z-nile/tests/tooling/b.spec.luau"

func registry(t *testing.T, more ...projects.Project) projects.Registry {
	t.Helper()
	return projects.Registry{Projects: append([]projects.Project{
		{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"}, {Name: "demo", Root: ".trackers/demo", Home: "demo"},
	}, more...)}
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

// Every line of tests/inputs.tsv that is no input refuses the whole file, by its number and its reason.
func TestParseInputs(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/demo", "old/root"}
	got, err := ParseInputs("# a note\n\ntests/a.spec.luau\tsrc/\ntests/a.spec.luau\t*\ntests/b.spec.luau\tref:refs/heads/main\ntests/b.spec.luau\t.trackers/next\n", "demo/", roots)
	if err != nil || len(got) != 2 {
		t.Fatalf("a sound file: %v, %v", got, err)
	}
	same(t, "one spec's inputs", got[demoSpec], "src/", "*")
	same(t, "a ref", got["demo/tests/b.spec.luau"], "ref:refs/heads/main", ".trackers/next")
	for line, why := range map[string]string{
		"tests/a.spec.luau":              "expected <spec><TAB><input>",
		"tests/a.spec.luau\tsrc\tmore":   "expected <spec><TAB><input>",
		"tests/a.luau\tsrc":              "tests/a.luau is not a .spec.luau path",
		"tests/a.spec.luau\t":            "empty input",
		"tests/a.spec.luau\t/etc/hosts":  "/etc/hosts is absolute",
		"tests/a.spec.luau\tsrc/../x":    "src/../x contains ..",
		"tests/a.spec.luau\told/root/":   "old/root/ is a project root",
		"tests/a.spec.luau\tx/.tracker":  "x/.tracker is a project root",
		"tests/a.spec.luau\t.trackers/":  ".trackers/ is a project root",
		"tests/a.spec.luau\t.trackers/x": ".trackers/x is a project root",
		"tests/a.spec.luau\ta/spend.md":  "a/spend.md is a spend.md",
		"tests/a.spec.luau\tref:main":    "ref:main is not a full ref name",
	} {
		if got, err := ParseInputs("# one\n"+line+"\n", "demo/", roots); err == nil || err.Error() != "line 2: "+why {
			t.Errorf("%q: %v, %v; want %q", line, got, err, why)
		}
	}
	for _, ref := range []string{"refs/", "refs", "heads/main", "refs/heads/a b", "refs/heads/a\x7f", "refs/heads/a~1", "refs/heads/a..b", "refs/heads/@{1}", "refs//a", "refs/heads/", "refs/heads/a.", "refs/.a", "refs/a.lock"} {
		if refOK(ref) {
			t.Errorf("%q is taken for a ref", ref)
		}
	}
}

// Which static run a changed path forces: every project's, one project's, or none.
func TestForces(t *testing.T) {
	t.Parallel()
	plain, catchAll := BuildRules(registry(t), nil), BuildRules(registry(t, projects.Project{Name: "game", Root: projects.RootTracker, Home: "."}), nil)
	for path, want := range map[string]string{
		"zn": "all", ".luaurc": "all", "rokit.toml": "all", "selene.toml": "all", "stylua.toml": "all", "scripts/x.sh": "all",
		".trackers/demo/tests/lib/x.luau": "", ".agents/skills.json": "z-nile", ".claude/settings.json": "z-nile",
		"demo/tests/lib/x.luau": "demo", "demo/tests/meta/x.luau": "demo", "demo/scripts/x": "demo", "demo/tests/run.luau": "demo", "demo/.luaurc": "demo",
		"demo/default.project.json": "demo", "demo/places/x.project.json": "", "demo/src/x.luau": "", "demo/tests/x.spec.luau": "",
		"z-nile/engine/x.luau": "z-nile", "z-nile/tests/tooling/x.luau": "", "z-nile/skills/a/x.sh": "", "z-nile/README.md": "", "demo/README.md": "",
		"tracker/x": "z-nile", "src/x.luau": "z-nile", "src": "z-nile", "tests/x.luau": "z-nile", "default.project.json": "z-nile", "lobby.project.json": "z-nile", "other/x": "",
	} {
		if got := Forces(plain, path); got != want {
			t.Errorf("Forces(%s) = %q, want %q", path, got, want)
		}
	}
	for path, want := range map[string]string{"src/x.luau": "", "tests/lib/x.luau": "game", "default.project.json": "game", "tracker/issues/c0001/x": "z-nile"} {
		if got := Forces(catchAll, path); got != want {
			t.Errorf("with a project at the root, Forces(%s) = %q, want %q", path, got, want)
		}
	}
	for _, c := range []struct {
		changed string
		only    string
		want    bool
	}{{"zn", "demo", true}, {"demo/.luaurc", "demo", true}, {"demo/.luaurc", "z-nile", false}, {"demo/.luaurc", "", true}, {"demo/src/x.luau", "", false}} {
		if got := ForcedAll(plain, []string{"other/x", c.changed}, c.only); got != c.want {
			t.Errorf("ForcedAll(%+v) = %v", c, got)
		}
	}
}

func TestStaticProjects(t *testing.T) {
	t.Parallel()
	rules := BuildRules(registry(t), nil)
	list, all := StaticProjects(rules, []string{".trackers/demo/issues/c0001/c0001.md", ".agents/x", "other/x", ".trackers", ".trackers/next", ".claude/x"})
	if all {
		t.Error("no path here forces every project")
	}
	same(t, "a root's owner and what .agents/ forces", list, "demo", "z-nile")
	if list, all := StaticProjects(rules, []string{"demo/src/x.luau", "zn"}); !all || list != nil {
		t.Errorf("zn forces every project: %v %v", list, all)
	}
	catchAll := BuildRules(registry(t, projects.Project{Name: "game", Root: projects.RootTracker, Home: "."}), nil)
	for path, want := range map[string]string{"src/x.luau": "game", "zn": "", ".trackers": "", ".trackers/next": "", ".agents/x": "", ".claude/x": "", projects.RootTracker + "/issues/x": "game", "demo/x": "demo"} {
		if got := catchAll.projectOf(path); got != want {
			t.Errorf("with a project at the root, projectOf(%s) = %q, want %q", path, got, want)
		}
	}
}

// A change selects the specs that watch it, the specs it edits, and the isolation spec when one of those is open; never a sequestered one that
// nobody named.
func TestAffected(t *testing.T) {
	t.Parallel()
	const sequestered = ".trackers/demo/issues/c0001/acceptance/c.spec.luau"
	ctx := Context{Rules: BuildRules(registry(t), nil), Watches: map[string][]string{demoSpec: {"demo/src/a.luau"}, toolSpec: {"z-nile/lib/b.luau"}, sequestered: {"demo/src/a.luau"}}}
	same(t, "a watched source", Affected(ctx, []string{"demo/src/a.luau"}, ""), demoSpec)
	same(t, "a watch file", Affected(ctx, []string{"demo/tests/a.watch.txt"}, ""), demoSpec)
	same(t, "an open spec", Affected(ctx, []string{demoSpec}, ""), demoSpec, SpecIsolation)
	same(t, "a sequestered spec", Affected(ctx, []string{sequestered}, ""))
	same(t, "nothing watched", Affected(ctx, []string{"demo/src/other.luau"}, ""))
	changed := []string{"demo/src/a.luau", "z-nile/lib/b.luau"}
	ctx.Own = []string{sequestered}
	same(t, "one's own", Affected(ctx, changed, ""), sequestered, demoSpec, toolSpec)
	same(t, "one project's, from its home", Affected(ctx, changed, "demo"), "../"+sequestered, "tests/a.spec.luau")
	same(t, "another project's", Affected(ctx, changed, "z-nile"), "tests/tooling/b.spec.luau")

	for path, want := range map[string]bool{demoSpec: true, "demo/tests/a.watch.txt": true, "demo/src/a.luau": true, "z-nile/lib/b.luau": false} {
		if got := IsInput(ctx, demoSpec, path); got != want {
			t.Errorf("IsInput(%s) = %v", path, got)
		}
	}
	if !IsInput(ctx, SpecIsolation, "demo/tests/new.spec.luau") || IsInput(ctx, SpecIsolation, sequestered) || IsInput(ctx, SpecIsolation, "demo/src/x.luau") || IsInput(ctx, toolSpec, demoSpec) {
		t.Error("every open spec, and nothing else, is an input of the isolation spec alone")
	}
	for name, c := range map[string]struct {
		changed []string
		want    string
	}{
		"one project's": {[]string{"demo/src/a.luau"}, "demo"}, "another's path too": {[]string{"demo/src/a.luau", "z-nile/README.md"}, "ALL"},
		"two projects'": {changed, "ALL"}, "no spec": {[]string{"demo/src/other.luau"}, "ALL"}, "a shared path": {[]string{"demo/src/a.luau", "zn"}, "ALL"},
	} {
		if got := Scope(ctx, c.changed); got != c.want {
			t.Errorf("Scope, %s: %s, want %s", name, got, c.want)
		}
	}
}

func TestIsSource(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]bool{
		"z-nile/lib/x.luau": true, "zn": true, "demo/tests/lib/x.luau": true, ".agents/agents/reviewer.md": true,
		"": false, "/etc/hosts": false, ".trackers/demo/x": false, "a/.trackers/x": false, "a/.tracker/x": false, "skills/x": false, "z-nile/skills/x.sh": false,
		"a/lessons/x.luau": false, "README.md": false, ".agents/agents/a/b.md": false, demoSpec: false, "watch.txt": false, "demo/tests/a.watch.txt": false, "a/watch.txt": false,
		"z-nile/next": false, "z-nile/watch-passed": false,
	} {
		if got := IsSource(path); got != want {
			t.Errorf("IsSource(%q) = %v", path, got)
		}
	}
}

// A suite's specs watch only what its run can read.
func TestForSuite(t *testing.T) {
	t.Parallel()
	paths := []string{"zn", "README", "z-nile/lib/x", "scripts/x", ".agents/x", ".github/x", "pickman/src/x", "arcade/src/x", "demo/src/x", "mods/x", ".trackers", ".tracker", ".trackers/x", ".tracker/x"}
	reg, arcade := registry(t), registry(t, projects.Project{Name: "arcade", Root: ".trackers/arcade", Home: "arcade"}, projects.Project{Name: "game", Root: projects.RootTracker, Home: "."})
	tools := []string{".agents/x", ".github/x", ".tracker", ".trackers", "README", "scripts/x", "z-nile/lib/x", "zn"}
	for _, c := range []struct {
		name, spec string
		reg        *projects.Registry
		want       []string
	}{
		{"the tooling's", toolSpec, &reg, tools},
		{"a tooling ticket's", ".trackers/z-nile/issues/c0001/acceptance/x.spec.luau", nil, tools},
		{"the root's", "tests/x.spec.luau", &reg, []string{"README", "arcade/src/x", "mods/x", "pickman/src/x"}},
		{"the root's, with no registry", "tests/x.spec.luau", nil, []string{"README", "demo/src/x", "mods/x"}},
		{"a root ticket's", projects.RootTracker + "/issues/c0001/acceptance/x.spec.luau", &arcade, []string{"README", "mods/x", "pickman/src/x"}},
		{"a project's own", demoSpec, &reg, []string{"demo/src/x"}},
		{"a project's ticket, with an arcade", ".trackers/demo/issues/c0001/acceptance/x.spec.luau", &arcade, []string{"arcade/src/x", "demo/src/x"}},
		{"a game's", "pickman/tests/x.spec.luau", &reg, []string{"arcade/src/x", "pickman/src/x"}},
		{"any other, with no registry", demoSpec, nil, []string{"arcade/src/x", "pickman/src/x"}},
		{"one in no folder", "x.spec.luau", &reg, []string{"arcade/src/x", "pickman/src/x"}},
	} {
		same(t, c.name, ForSuite(c.spec, paths, c.reg), c.want...)
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	if got, why := Parse("a/b\n\na/c\n"); why != "" || !slices.Equal(got, []string{"a/b", "a/c"}) {
		t.Errorf("a sound watch file: %q, %q", got, why)
	}
	for text, want := range map[string]string{
		"a b\n": "line 1: a path has whitespace", "#a\n": "is not a repository-relative path", "/a\n": "is not a repository-relative path", "a/../b\n": "contains ..",
		"./a\n": "contains .", "a/\n": "line 1: a/ is a directory", "a\na\n": "line 2: a is duplicated", "b\na\n": "line 2: a is out of order",
	} {
		if got, why := Parse(text); !strings.Contains(why, want) || got != nil {
			t.Errorf("Parse(%q) = %q, %q; want %q", text, got, why, want)
		}
	}
}

// A commit that names no member, two, or a stranger gives every member the whole layer's sources; one that changed no source counts for nothing.
func TestAssign(t *testing.T) {
	t.Parallel()
	one := Commit{Message: "x\n\nIssue: c0001 +1/-0\n", Files: []string{"z-nile/a", "README.md"}}
	two := Commit{Message: "x\n\nIssue: c0002\n", Files: []string{"z-nile/b"}}
	docs := Commit{Message: "no trailer", Files: []string{"README.md"}}
	per, shared := Assign([]Commit{one, two, docs}, []string{"c0001", "c0002"})
	same(t, "c0001", per["c0001"], "z-nile/a")
	same(t, "c0002", per["c0002"], "z-nile/b")
	if shared {
		t.Error("each commit names its member")
	}
	for name, message := range map[string]string{"none": "x", "two": "Issue: c0001\nIssue: c0002", "a stranger": "Issue: c0009", "no id": "Issue: c00011"} {
		per, shared := Assign([]Commit{one, {Message: message, Files: []string{"z-nile/b"}}}, []string{"c0001", "c0002"})
		if same(t, name, per["c0002"], "z-nile/a", "z-nile/b"); !shared {
			t.Errorf("%s: not shared", name)
		}
	}
	log := ParseLog("---COMMIT---\none\n\n---FILES---\na\n-dash\n\nb\n---COMMIT---\ncut off\n---COMMIT---\ntwo\n\n---FILES---\nc\n")
	if len(log) != 2 || log[0].Message != "one\n" || !slices.Equal(log[0].Files, []string{"a", "b"}) || log[1].Files[0] != "c" {
		t.Errorf("ParseLog = %+v", log)
	}
}

func TestTextsThatNamePaths(t *testing.T) {
	t.Parallel()
	same(t, "required", RequirePaths("require('./c') require(\"@a/b\") require(\"@a/b\") require (`d`)"), "@a/b", "./c", "d")
	same(t, "quoted", PathLiterals(`"z-nile/a" "z-nile/a" "noslash" "z-nile/README.md" "z-nile/b"`), "z-nile/a", "z-nile/b")
	same(t, "failing", FailingSpecs("FAIL b.spec.luau :: x\nFAIL a.spec.luau\nPASS c.spec.luau\nFAIL b.spec.luau\n"), "a.spec.luau", "b.spec.luau")
	same(t, "pruned", PruneKicks([]string{"0000000003-1.log", "0000000001-9.log", "0000000001-9.exit", "notes.txt", "0000000002-1.pid"}, 2), "0000000001-9.exit", "0000000001-9.log")
	if MainCheckout("worktree /a b\nHEAD x\n") != "/a b" || MainCheckout("bare") != "" {
		t.Error("the main checkout is the first line's worktree")
	}
	if ErrorLine("why\n  \n\n") != "why" {
		t.Error("the last line that is not blank says why")
	}
	for given, want := range map[string]int{"5": 5, "0": 0, "": 0, "-1": 0, "1:": 0, "1a": 0, "+5": 0, "x": 0, "99999999999999999999": 0} {
		if n, ok := WaitSeconds(given); ok != (want > 0) || ok && n != want {
			t.Errorf("WaitSeconds(%q) = %d %v", given, n, ok)
		}
	}
	if !Again(true, 1, 4, nil, 0) {
		t.Error("with no time bound another round runs")
	}
	if NetLimit(0, 9) != 9 || NetLimit(5, 9) != 5 || NetLimit(10, 9) != 9 {
		t.Error("a limit only lowers the bound")
	}
	for raw, want := range map[string]bool{"unlimited": true, "7200": true, "7199": false, "": false, "?": false} {
		if got := CPULimitStringOK(raw, 7200); got != want {
			t.Errorf("CPULimitStringOK(%q) = %v", raw, got)
		}
	}
	if !HardCPULimitOK(0, false, 5) {
		t.Error("no limit is enough")
	}
}

// Collect reads a tree given as its files; a folder is what lies above one.
func TestCollect(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"demo/src/a.luau": "", "demo/tests/a.spec.luau": "", "demo/tests/a.watch.txt": "demo/src/a.luau\n", "demo/tests/gone.watch.txt": "demo/src/none.luau\n",
		"demo/tests/acceptance/c0001/b.spec.luau": "", "demo/tests/acceptance/c0001/c.spec.luau": "", "demo/tests/acceptance/c0001/watch.txt": "demo/src/a.luau\n", "demo/tests/acceptance/c0001/notes.txt": "",
	}
	// a watch.txt in a folder of another name covers nothing
	files["demo/tests/unit/d.spec.luau"], files["demo/tests/unit/d.watch.txt"], files["demo/tests/unit/watch.txt"] = "", "demo/src/a.luau\n", "none/such\n"
	unreadable := map[string]bool{}
	isDir := func(p string) bool {
		for f := range files {
			if strings.HasPrefix(f, p+"/") {
				return true
			}
		}
		return false
	}
	r := Reader{IsDir: isDir, IsFile: func(p string) bool { _, ok := files[p]; return ok },
		ReadDir: func(dir string) (names []string, err error) {
			if unreadable[dir] {
				return nil, errors.New("not readable")
			}
			for f := range files {
				if rest, ok := strings.CutPrefix(f, dir+"/"); ok {
					names = append(names, strings.Split(rest, "/")[0])
				}
			}
			return Unique(names), nil
		},
		ReadFile: func(p string) (string, error) {
			if unreadable[p] {
				return "", errors.New("not readable")
			}
			return files[p], nil
		}}
	watches, problems := Collect(r, "demo/")
	if len(problems) != 0 || len(watches) != 4 || !slices.Equal(watches["demo/tests/acceptance/c0001/c.spec.luau"], []string{"demo/src/a.luau"}) {
		t.Fatalf("a sound tree: %v, %q", watches, problems)
	}
	if watches, problems := Collect(r, "none/"); len(watches)+len(problems) != 0 {
		t.Errorf("no tests folder: %v %q", watches, problems)
	}
	for text, want := range map[string]string{"": "demo/tests/a.watch.txt is empty", "demo/src/none.luau\n": "demo/src/none.luau does not exist", "b b\n": "a path has whitespace"} {
		files["demo/tests/a.watch.txt"] = text
		if _, problems := Collect(r, "demo/"); !strings.Contains(strings.Join(problems, "\n"), want) {
			t.Errorf("%q: %q, want %q", text, problems, want)
		}
	}
	for _, path := range []string{"demo/tests/a.watch.txt", "demo/tests"} {
		unreadable = map[string]bool{path: true}
		if _, problems := Collect(r, "demo/"); !strings.Contains(strings.Join(problems, "\n"), path+": not readable") {
			t.Errorf("%s cannot be read: %q", path, problems)
		}
	}
	unreadable = nil
	delete(files, "demo/tests/a.watch.txt")
	if _, problems := Collect(r, "demo/"); !slices.Equal(problems, []string{"demo/tests/a.spec.luau has no watch file"}) {
		t.Errorf("a spec with no watch file: %q", problems)
	}
}

func TestVacuous(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		".trackers/demo/issues/c0001/acceptance/x.spec.luau": "c0001", "a/.tracker/issues/done/f0002/x": "f0002", "demo/tests/acceptance/d0003/x.spec.luau": "d0003",
		".trackers/demo/x": "", "demo/tests/acceptance/later/x": "", "demo/tests/acceptance": "", "acceptance/c0001/x": "", "demo/acceptance/c0001/x": "", "demo/tests/c0001/x": "", "tests/lib/c0001/x": "",
	} {
		if got, ok := VacuousItemOf(path); got != want || ok != (want != "") {
			t.Errorf("VacuousItemOf(%s) = %q %v", path, got, ok)
		}
	}
	list := map[string]bool{"c0001": true, "": true}
	if !VacuousIsExempt(list, "tests/acceptance/c0001/x") || VacuousIsExempt(list, "tests/acceptance/c0002/x") || VacuousIsExempt(list, "src/x") {
		t.Error("a spec is exempt by its item alone")
	}
	for _, c := range []struct {
		val, measured string
		want          bool
	}{{"c0001", "1", true}, {"c0001", "", false}, {"", "1", false}, {"c0002", "1", false}} {
		if got, ok := VacuousInherited(c.val, c.measured, list); ok != c.want || ok && got != c.val {
			t.Errorf("VacuousInherited(%+v) = %q %v", c, got, ok)
		}
	}
	if !VacuousInCache("/a/.cache/b") || VacuousInCache("/a/x.cache/b") {
		t.Error("a fixture lies in a folder named .cache")
	}
	for path, want := range map[string]bool{"x.spec.luau": true, "tests/x": true, "demo/tests/x": true, "demo/src/x": false} {
		if got := VacuousGateNeeded([]string{"README.md", path}); got != want {
			t.Errorf("VacuousGateNeeded(%s) = %v", path, got)
		}
	}
}

func TestEngineRefsAndTraces(t *testing.T) {
	t.Parallel()
	engine := map[string]bool{"z-nile/engine/a.luau": true, "z-nile/engine/cmd/sync.luau": true, "z-nile/engine/cmd/land.luau": true}
	same(t, "named files", EngineRefs("\"engine/a.luau\" `{TOP}/z-nile/engine/cmd/sync.luau` 'land' \"none.luau\"", engine), "z-nile/engine/a.luau", "z-nile/engine/cmd/sync.luau")
	same(t, "any command the spec quotes", EngineRefs("`{TOP}/z-nile/engine/cmd/{name}.luau` 'land' \"nope\"", engine), "z-nile/engine/cmd/land.luau")

	trace, err := ParseTrace("a.spec.luau\tsync,land,sync\nb.spec.luau\t-\n\n")
	if err != nil || len(trace) != 2 || len(trace["b.spec.luau"]) != 0 {
		t.Fatalf("a sound trace: %v, %v", trace, err)
	}
	same(t, "a spec's commands", trace["a.spec.luau"], "land", "sync")
	for _, line := range []string{"a", "a\tb\tc", "\tsync", "a\t", "a\tSync", "a\tsync,,land"} {
		if trace, err := ParseTrace("b\t-\n" + line + "\n"); err == nil || !strings.HasPrefix(err.Error(), "line 2: ") {
			t.Errorf("ParseTrace(%q) = %v, %v", line, trace, err)
		}
	}

	core := Graph{Deps: map[string][]string{mainPath: {"z-nile/lib/x.luau", workerLivePath, "z-nile/engine/cmd/sync.luau"}, "z-nile/lib/x.luau": {mainPath}, "z-nile/engine/cmd/sync.luau": {"z-nile/lib/y.luau"}, workerLivePath: {"z-nile/lib/z.luau"}}}
	same(t, "what every command runs through", CoreClosure(core), mainPath, "z-nile/lib/x.luau")
	closure, ok := CommandClosure(core, "sync")
	if same(t, "one command's", closure, "z-nile/engine/cmd/sync.luau", "z-nile/lib/y.luau"); !ok {
		t.Error("sync has a module")
	}
	if _, ok := CommandClosure(core, "nope"); ok {
		t.Error("a command with no module has no closure")
	}
}

func TestRewriteTraced(t *testing.T) {
	t.Parallel()
	in := TracedWatch{WatchPath: "z-nile/tests/tooling/b.watch.txt", SpecPath: toolSpec, CurrentPaths: []string{mainPath, "z-nile/lib/kept"}, TracedCommands: []string{"sync", "usage"},
		CoreClosure: []string{"z-nile/core"}, EngineClosures: map[string][]string{"sync": {"z-nile/sync"}}, AllEngineFiles: []string{"z-nile/whole"}, Quoted: []string{"z-nile/quoted"}}
	rewrite := func(change func(*TracedWatch)) []string {
		t.Helper()
		row := in
		change(&row)
		got, err := RewriteTraced(row)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	same(t, "traced", rewrite(func(*TracedWatch) {}), "z-nile/core", "z-nile/lib/kept", "z-nile/quoted", "z-nile/sync")
	same(t, "one that reads the whole engine", rewrite(func(w *TracedWatch) { w.WatchPath = "z-nile/tests/meta/architecture.watch.txt" }), "z-nile/core", "z-nile/lib/kept", "z-nile/quoted", "z-nile/sync", "z-nile/whole")
	same(t, "nothing left", rewrite(func(w *TracedWatch) { w.CurrentPaths, w.TracedCommands, w.Quoted = []string{mainPath}, nil, nil }), mainPath)
	in.TracedCommands = []string{"nope"}
	if got, err := RewriteTraced(in); err == nil || err.Error() != "unknown traced command: nope" {
		t.Errorf("an unknown command: %q, %v", got, err)
	}
}

// Only a layer that touches more than half of the commands is narrowed, and never an acceptance folder's list or one that reads the whole engine.
func TestFilterMultiCmdSources(t *testing.T) {
	t.Parallel()
	a, b, c := cmdPrefix+"a.luau", cmdPrefix+"b.luau", cmdPrefix+"c.luau"
	sweep := []string{"z-nile/lib/x", a, b, c}
	for name, row := range map[string]struct {
		watch   string
		sources []string
		total   int
		want    []string
	}{
		"a sweep":            {"z-nile/tests/tooling/b.watch.txt", sweep, 5, []string{"z-nile/lib/x", a, b}},
		"half of them":       {"z-nile/tests/tooling/b.watch.txt", sweep, 6, sweep},
		"one command":        {"z-nile/tests/tooling/b.watch.txt", []string{c}, 1, []string{c}},
		"the whole engine's": {"z-nile/tests/meta/architecture.watch.txt", sweep, 5, sweep},
		"an acceptance list": {"z-nile/tests/acceptance/c0001/watch.txt", sweep, 5, sweep},
		"a bare one":         {"watch.txt", sweep, 5, sweep},
	} {
		same(t, name, FilterMultiCmdSources(row.watch, []string{a}, row.sources, map[string]bool{b: true}, row.total), row.want...)
	}
}

// Which project a path is of when homes nest, a root is old, or its owner is named by its folder alone.
func TestWhoseProject(t *testing.T) {
	t.Parallel()
	const own = "issues/c0001/acceptance/x.spec.luau"
	reg := registry(t, projects.Project{Name: "inner", Root: ".trackers/inner", Home: "demo/inner"}, projects.Project{Name: "old", Root: projects.Legacy, Home: "old"},
		projects.Project{Name: "game", Root: projects.RootTracker, Home: "."})
	rules := BuildRules(reg, nil)
	for path, want := range map[string]string{"demo/inner/x": "inner", "demo/x": "demo", ".trackers/inner/" + own: "inner", projects.RootTracker + "/" + own: "game", "free/x": "game"} {
		if got := rules.projectOf(path); got != want {
			t.Errorf("projectOf(%s) = %q, want %q", path, got, want)
		}
	}
	if got := Forces(rules, projects.Legacy+"/scripts/x"); got != "" {
		t.Errorf("a document under an old root forces %q", got)
	}
	if _, ok := rules.RootOwners[projects.Legacy]; ok {
		t.Error("the old root has no owner of its own")
	}
	if h, ok := rules.rootProject("demo/x"); ok {
		t.Errorf("a path under no root is %+v's", h)
	}
	// a root no project registers is its folder's, when that is a project
	rules.RootOwners = map[string]string{}
	for root, want := range map[string]string{".trackers/demo": "demo", projects.RootTracker: "game"} {
		if h, ok := rules.rootProject(root + "/" + own); !ok || h.Name != want {
			t.Errorf("%s is %+v's (%v), want %s", root, h, ok, want)
		}
	}
	rules.RootHome = ""
	if h, ok := rules.rootProject(projects.RootTracker + "/" + own); ok {
		t.Errorf("with no project at the root its tracker is %+v's", h)
	}
	rules = BuildRules(registry(t), nil)
	stray := Context{Rules: rules, Own: []string{"free/x.spec.luau", demoSpec}}
	same(t, "a spec of no project", Affected(stray, nil, "demo"), "tests/a.spec.luau")
	if got := Scope(Context{Rules: rules, Watches: map[string][]string{"free/x.spec.luau": {"free/y"}}}, []string{"free/y"}); got != "ALL" {
		t.Errorf("a spec of no project is confined to %q", got)
	}
}

func TestWatchLists(t *testing.T) {
	t.Parallel()
	for spec, want := range map[string]string{demoSpec: "demo/tests/a.watch.txt", "demo/tests/acceptance/c0001/b.spec.luau": "demo/tests/acceptance/c0001/watch.txt"} {
		if got := FileFor(spec); got != want {
			t.Errorf("FileFor(%s) = %s, want %s", spec, got, want)
		}
	}
	if Render(nil) != "" || Render([]string{"b", "a", "b"}) != "a\nb\n" {
		t.Error("a list is sorted, each path once, and an empty one is no text")
	}
	same(t, "a rename and a deletion", Rewrite([]string{"a", "b", "c"}, map[string]string{"a": "z"}, map[string]bool{"b": true}), "c", "z")
	same(t, "what is gone", Missing([]string{"a", "b"}, func(p string) bool { return p == "a" }), "b")
	same(t, "a new spec, the current one and nothing else", Select(nil, []string{"x.spec.luau", "x.luau"}, []string{"y"}), "x.spec.luau", "y")
	if _, _, ok := LastPass("40\tabc\tsomething else\n"); ok {
		t.Error("a log with no pass has one")
	}
	if NoPassLine(1, 0, -5) != "" || NoPassLine(0, 99, 1) != "" {
		t.Error("with a time unknown nothing is said")
	}
	if LockHeld("7 \n", "") || LockHeld("7 x\n", "") || LockHeld("torn", "") {
		t.Error("a lock nobody lives under holds")
	}
}

// A file outside z-nile/ that a z-nile Go test reads (a goaffected.WatchedScripts row, such as pickman/skills) picks
// z-nile too, so an unflagged gate runs the selector and the tests that read it (final-review-001 F1).
func TestStaticProjectsPickZNileForItsWatchedFiles(t *testing.T) {
	t.Parallel()
	rules := BuildRules(registry(t, projects.Project{Name: "pickman", Root: ".trackers/pickman", Home: "pickman"}), nil)
	list, all := StaticProjects(rules, []string{"pickman/skills/pickman-arch/SKILL.md"})
	if all {
		t.Fatal("a skill forces no project's static run")
	}
	same(t, "a watched skill outside z-nile", list, "pickman", "z-nile")
	list, _ = StaticProjects(rules, []string{"pickman/game-design.md"})
	same(t, "an unwatched file of the same project", list, "pickman")
	for _, ws := range goaffected.WatchedScripts() {
		if list, all := StaticProjects(rules, []string{ws.Prefix}); !all && !slices.Contains(list, "z-nile") {
			t.Errorf("the watched row %s picks %q, not z-nile", ws.Prefix, list)
		}
	}
	noZNile := BuildRules(projects.Registry{Projects: []projects.Project{{Name: "pickman", Root: ".trackers/pickman", Home: "pickman"}}}, nil)
	list, _ = StaticProjects(noZNile, []string{"pickman/skills/pickman-arch/SKILL.md"})
	same(t, "with no z-nile project", list, "pickman")
}
