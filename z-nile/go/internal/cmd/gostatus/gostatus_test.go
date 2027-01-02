package gostatus

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/projects"
)

// The engine's names are built up, so no scan of this repository takes a test text for a real use.
const (
	at1     = "@"
	engine  = at1 + "znile/engine/"
	lib     = at1 + "znile/lib/"
	scripts = at1 + "scripts/"
)

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func TestScanStrings(t *testing.T) {
	t.Parallel()
	src := "-- \"no\"\n--[[ 'no'\n]] a('it\\'s') [==[x\ny]] z]==] `b{c}\n` \"open\nd = 1 [[last"
	var got []string
	for _, k := range ScanStrings(src) {
		if k.Text != "" && !strings.Contains(src[k.StartPos:k.EndPos+1], k.Text) {
			t.Errorf("%+v is not at its place", k)
		}
		got = append(got, fmt.Sprintf("%d %s %s", k.Line, k.Quote, k.Text))
	}
	same(t, "strings", got, []string{"3 ' it\\'s", "3 [==[ x\ny]] z", "4 ` b{c}\n", "5 \" open", "6 [[ last"})
}

func TestScanRequires(t *testing.T) {
	t.Parallel()
	src := `pcall(require, "a") pcall(require, x) pcall( require , "b", 3) x.require("q") y:require("q") require"z"
require [[w]] require ` + "`a{b}`" + ` pcall(require) -- require("no")
required("no") require("s" .. t) require(
"last") local text = "require('no')" requires "no" pcall(requires, "no")`
	var got []string
	for _, r := range ScanRequires(src) {
		got = append(got, fmt.Sprintf("%d %v %s", r.Line, r.Dynamic, r.Spec))
	}
	same(t, "requires", got, []string{"1 false a", "1 true ", "1 false b", "1 false z", "2 false w", "2 true ", "3 true ", "3 false last"})
}

func TestMaskCode(t *testing.T) {
	t.Parallel()
	src := "a = 'bc' --x\n[[d\ne]] 'f\ng"
	if got, want := MaskCode(src), "a = '  '    \n\"  \n  \"   \ng"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestScanRuntimeLoads(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"plain", `require("./a") local m = "` + engine + `x" luau.load(y) loadstring(z) "` + engine + `" , 1`, nil},
		{"dynamic", "\nrequire(x)", []string{"line 2: untraceable dynamic require"}},
		{"joined", `"` + engine + `" .. x`, []string{"line 1: runtime-constructed engine alias via concatenation (" + engine + ")"}},
		{"interpolated", "`" + lib + "{x}`", []string{"line 1: runtime-constructed engine alias via interpolation (" + lib + ")"}},
		{"format", `string.format("` + scripts + `%s", x) ("` + scripts + `%s"):format(y) print("` + scripts + `%s")`, []string{
			"line 1: runtime-constructed engine alias via string.format (" + scripts + ")",
			"line 1: runtime-constructed engine alias via string.format (" + scripts + ")",
		}},
		{"no hostile, no check", "run({ module = x })", nil},
		{"hostile", "hostile.run({ module = x })\nhostile.run({module='a' .. b})", []string{
			"line 1: untraceable non-literal module field in hostile caller",
			"line 2: untraceable non-literal module field in hostile caller",
		}},
		{"hostile, literal", "hostile.run({ module = 'a' }) local module = x m.module = y if module == z then end f{module = nil}", nil},
		{"hostile, nil-like", "hostile.run({ module = nilly })", []string{"line 1: untraceable non-literal module field in hostile caller"}},
	} {
		same(t, c.name, ScanRuntimeLoads(c.src, false), c.want)
	}
	if got := ScanRuntimeLoads("hostile.run({ module = x })", true); len(got) != 0 {
		t.Errorf("the hostile helper itself is reported: %q", got)
	}
}

func TestNamedAliases(t *testing.T) {
	t.Parallel()
	src := `"x` + scripts + `foo ` + scripts + `dir/ ` + scripts + `a.sh ` + scripts + `b.luau ` + scripts + `c. ` + lib + `"
"bash z-nile/` + `engine/main.luau" -- "` + scripts + `comment"
"xz-nile/` + `engine/main z-nile/` + `engine/main.x"`
	same(t, "aliases", NamedAliases(src), []string{scripts + "b.luau", scripts + "c", scripts + "dir", "z-nile/" + "engine/main"})
	same(t, "a near miss", NamedAliases(`"xz-nile/`+`engine/main z-nile/`+`engine/main.x"`), []string{})
}

func TestResolveModule(t *testing.T) {
	t.Parallel()
	aliases := map[string]string{"tests": "demo/tests", "dots": "../x"}
	have := map[string]bool{"a/b.luau": true, "a/d/init.luau": true, "demo/tests/t.luau": true, "a/d/in.luau": true, "a/self/p.luau": true}
	for _, c := range []struct{ spec, from, want string }{
		{"./b", "a/c.luau", "a/b.luau"},
		{"./b.luau", "a/c.luau", "a/b.luau"},
		{"../a/b", "a/c.luau", "a/b.luau"},
		{"./d", "a/c.luau", "a/d/init.luau"},
		{"./b", "a/d/init.luau", "a/b.luau"},
		{"@self/in", "a/d/init.luau", "a/d/in.luau"},
		{"@self/p", "a/self.luau", "a/self/p.luau"},
		{"@Tests/t", "a/c.luau", "demo/tests/t.luau"},
		{"@nope/t", "a/c.luau", ""},
		{"@lune/fs", "a/c.luau", ""},
		{"b", "a/c.luau", ""},
	} {
		got, ok := ResolveModule(c.spec, c.from, aliases, func(p string) bool { return have[p] })
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s from %s = %q %v, want %q", c.spec, c.from, got, ok, c.want)
		}
	}
}

func TestParseCommands(t *testing.T) {
	t.Parallel()
	req := "req" + "uire"
	src := "function cmd.beta(x) end cmd.gamma = function() end cmd[ \"a-b\" ] = function() end cmd['q'] = function() end\n" +
		"-- function cmd.no() end\nlocal s = 'function cmd.no() end' cmd.data = 3\n" + req + "('./cmd/sync') " + req + "('./cmd/sync/x')"
	same(t, "Luau", ParseLuauCommands(src, true), []string{"a-b", "beta", "gamma", "q", "run", "sync"})
	same(t, "no bounded.pl", ParseLuauCommands("", false), []string{})
	same(t, "Go", ParseGoCommands("var nativeGoCommands = []string{\n\"b\", // \"no\"\n/* \"no\", \n*/ \"a\", \"b\"}\nvar x = []string{\"no\"}"), []string{"a", "b"})
	same(t, "no list", ParseGoCommands("package main"), []string{})
}

func TestParseTrackerDocMeta(t *testing.T) {
	t.Parallel()
	m := ParseTrackerDocMeta("---\r\nstatus: closed (x)\r\ndesign:  ready \r\ndepends_on:\r\n  - c0001 x\r\n\r\n  - f0002\r\nid: c9\r\n---\r\n" +
		"### Touched modules  \n`a/b` `zn` `x y/z` `plain` <!-- `c/d`\n`e/f` -->\n`.luaurc` ` a/b `\n## no `g/h`\n")
	if !m.Closed || m.Design != "ready" {
		t.Errorf("%+v", m)
	}
	same(t, "deps", m.Deps, []string{"c0001", "f0002"})
	same(t, "touched", m.Touched, []string{"a/b", "zn", ".luaurc"})
	m = ParseTrackerDocMeta("---\nstatus: active\ndepends_on: [c0001, R0002]\n---\n")
	if m.Closed || len(m.Touched) != 0 {
		t.Errorf("%+v", m)
	}
	same(t, "inline deps", m.Deps, []string{"c0001", "R0002"})
}

func TestExecutesZn(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]bool{
		`fixture.exec(dir, "bash", { "./zn", "list" })`:    true,
		`process.exec(top .. "/zn", {})`:                   true,
		`process.exec("bash", { "scripts/tracker.sh" })`:   true,
		`local a = "./zn" fixture.exec(dir, "bash", {})`:   false,
		`run.exec("./zn")`:                                 false,
		`-- fixture.exec("./zn")`:                          false,
		`fixture.exec(dir, "bash", { "./znx", "a/zn/b" })`: false,
	} {
		if got := ExecutesZn(src); got != want {
			t.Errorf("%s: got %v", src, got)
		}
	}
}

// repo is a registry of z-nile and one project, with the files a test needs.
func input(files map[string]string, meta map[string]TrackerMeta, base ...string) AnalysisInput {
	in := AnalysisInput{
		Registry: projects.Registry{Projects: []projects.Project{
			{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"}, {Name: "demo", Root: ".trackers/demo", Home: "demo"}}},
		Files:           files,
		AliasesByHome:   map[string]map[string]string{".": {"znile": "z-nile", "scripts": "scripts", "tests": "z-nile/tests"}},
		TrackerMeta:     meta,
		BaseEngineFiles: map[string]bool{},
	}
	for _, b := range base {
		in.BaseEngineFiles[b] = true
	}
	return in
}

func TestAnalyzeCounts(t *testing.T) {
	t.Parallel()
	req := "req" + "uire"
	res := Analyze(input(map[string]string{
		"z-nile/engine/cli.luau":               "a\nb\n",
		"z-nile/engine/main.luau":              "function cmd.list() end\nfunction cmd.version() end\n",
		"z-nile/go/cmd/zn/commands.go":         `var nativeGoCommands = []string{"version", "new"}`,
		"z-nile/tests/lib/direct.luau":         req + "('" + engine + "cli')",
		"z-nile/tests/lib/through.luau":        req + "('./direct')",
		"z-nile/tests/lib/plain.luau":          "return 1",
		"z-nile/tests/tooling/a.spec.luau":     req + "('" + engine + "cli')",
		"z-nile/tests/tooling/b.spec.luau":     req + "('@tests/lib/through')",
		"z-nile/tests/acceptance/c.spec.luau":  `fixture.exec(d, "./zn", {})`,
		"demo/tests/d.spec.luau":               "return 1",
		".trackers/demo/issues/x/e.spec.luau":  `fixture.exec(d, "./zn", {})`,
		"elsewhere/tests/not-counted.spec.lua": "",
	}, nil))
	for _, want := range []string{
		"Commands (2 Go, 1 Luau):\nlist  Luau\nnew  Go\nversion  Go\n",
		"z-nile/engine  4 lines (2 files)\nz-nile/lib  0 lines (0 files)\nscripts  0 lines (0 files)\ntotal  4 lines (2 files)\n",
		"z-nile/tests/tooling  total=2  reaching=2  naming=1  through-helper=1  clean=0\n",
		"demo/tests  total=1  reaching=0  naming=0  through-helper=0  clean=1\n",
		"total  total=5  reaching=2  naming=1  through-helper=1  clean=3\n",
		"Helpers naming engine Luau (1):\nz-nile/tests/lib/direct.luau: z-nile/engine/cli.luau\n",
		"Helpers reaching engine Luau through another helper (1):\nz-nile/tests/lib/through.luau: z-nile/engine/cli.luau\n",
	} {
		if out := Format(res); !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	same(t, "both forms", res.BothFormSpecs, []string{"z-nile/tests/acceptance/c.spec.luau"})
	same(t, "problems", res.Problems, []string{
		`dual live command "version": present in both z-nile/go/cmd/zn/commands.go and z-nile/engine/main.luau`})
	withPl := input(map[string]string{}, nil)
	withPl.HasBoundedPl = true
	if out := Format(Analyze(withPl)); !strings.Contains(out, "run  Luau  (perl: bounded.pl)") || !strings.Contains(out, "(0):\n(none)\n") {
		t.Errorf("no note for run, or no (none):\n%s", out)
	}
}

func TestAnalyzeMissing(t *testing.T) {
	t.Parallel()
	req := "req" + "uire"
	gone := req + "('" + engine + "gone')"
	file := "z-nile/engine/gone.luau"
	spec := ".trackers/z-nile/issues/%s/acceptance/a.spec.luau"
	one := func(dir string, m TrackerMeta, more ...TrackerMeta) AnalysisInput {
		meta := map[string]TrackerMeta{".trackers/z-nile/issues/" + dir: m}
		for i, x := range more {
			meta[fmt.Sprintf(".trackers/z-nile/issues/c000%d", i+8)] = x
		}
		return input(map[string]string{fmt.Sprintf(spec, dir): gone}, meta)
	}
	ready := TrackerMeta{Design: "ready"}
	at := func(dir string) string { return fmt.Sprintf(spec, dir) + ": reaches " }
	based := one("c0001", ready)
	based.BaseEngineFiles[file] = true
	for _, c := range []struct {
		name string
		in   AnalysisInput
		want string
	}{
		{"live", input(map[string]string{"z-nile/tests/meta/a.spec.luau": gone}, nil), "z-nile/tests/meta/a.spec.luau: reaches missing engine Luau " + file},
		{"no document", input(map[string]string{fmt.Sprintf(spec, "c0001"): gone}, nil), at("c0001") + "missing engine Luau " + file},
		{"done", one("done/c0001", ready), at("done/c0001") + "missing engine Luau " + file},
		{"deleted since the base", based, at("c0001") + "deleted engine Luau " + file + " (existed at base)"},
		{"not planned", one("active/c0001", ready), at("active/c0001") + "undeclared missing engine Luau " + file},
		{"a draft", one("c0001", TrackerMeta{Design: "draft"}), ""},
		{"closed", one("c0001", TrackerMeta{Design: "ready", Closed: true}), ""},
		{"planned", one("c0001", TrackerMeta{Design: "ready", Touched: []string{file}}), ""},
		{"planned folder", one("c0001", TrackerMeta{Design: "ready", Touched: []string{"z-nile/engine/"}}), ""},
		{"planned by what it depends on", one("c0001", TrackerMeta{Design: "ready", Deps: []string{"c0008"}},
			TrackerMeta{Deps: []string{"c0009", "c0008"}}, TrackerMeta{Touched: []string{file}}), ""},
	} {
		var want []string
		if c.want != "" {
			want = []string{c.want}
		}
		same(t, c.name, Analyze(c.in).Problems, want)
	}
	through := input(map[string]string{
		"z-nile/tests/lib/h.luau":       req + "('../../engine/gone')",
		"z-nile/tests/meta/a.spec.luau": req + "('../lib/h')",
	}, nil)
	same(t, "through a helper", Analyze(through).Problems, []string{
		"z-nile/tests/lib/h.luau: reaches missing engine Luau " + file,
		"z-nile/tests/meta/a.spec.luau: reaches missing engine Luau " + file + " (via z-nile/tests/lib/h.luau)",
	})
	aliased := input(map[string]string{fmt.Sprintf(spec, "c0001"): req + "('" + scripts + "new')"},
		map[string]TrackerMeta{".trackers/z-nile/issues/c0001": {Design: "ready", Touched: []string{"z-nile/.luaurc"}}})
	same(t, "a new alias", Analyze(aliased).Problems, nil)
}

func write(t *testing.T, root, name, text string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestLoadAndRun(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	// Set a decoy GIT_DIR in the parent process environment to prove gittest.Env(t) isolates fixture git calls.
	decoyGitDir := filepath.Join(t.TempDir(), "decoy.git")
	t.Setenv("GIT_DIR", decoyGitDir)
	gitEnv := gittest.Env(t)
	var out, errOut bytes.Buffer
	env := guardutil.Env{RepoRoot: root, Environ: gitEnv, Stdout: &out, Stderr: &errOut}
	if code := Run(ctx, env, nil); code != 1 || !strings.HasPrefix(errOut.String(), "tracker go-status: no z-nile/projects.toml") {
		t.Errorf("no registry: %d %s", code, errOut.String())
	}
	errOut.Reset()
	if code := Run(ctx, env, []string{"--x"}); code != 1 || errOut.String() != "usage: zn go-status\n" {
		t.Errorf("a flag: %d %s", code, errOut.String())
	}
	req := "req" + "uire"
	write(t, root, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	write(t, root, ".luaurc", `{"aliases": {"ZNile": "z-nile/", "home": "~/x", "scripts": "./scripts"}}`)
	write(t, root, "demo/.luaurc", `{"aliases": {"up": "../z-nile"}}`)
	write(t, root, "scripts/a.luau", "x\n")
	write(t, root, "z-nile/engine/cli.luau", "x\n")
	write(t, root, "z-nile/.cache/b.luau", "x\n")
	write(t, root, "demo/tests/a.spec.luau", req+"('@up/engine/cli')")
	write(t, root, "demo/tests/b.spec.luau", req+"('"+engine+"gone')")
	write(t, root, "z-nile/lib/bounded.pl", "")
	write(t, root, ".trackers/z-nile/issues/active/c0001/c0001.md", "---\ndesign: ready\n---\n### Touched modules\n`z-nile/engine/new.luau`\n")
	write(t, root, ".trackers/z-nile/issues/active/c0001/acceptance/n.spec.luau", req+"('"+engine+"new')")
	res, err := LoadEnv(ctx, gitEnv, root, "")
	if err != nil {
		t.Fatal(err)
	}
	same(t, "problems", res.Problems, []string{"demo/tests/b.spec.luau: reaches missing engine Luau z-nile/engine/gone.luau"})
	same(t, "reach", res.ReachByFile["demo/tests/a.spec.luau"], []string{"z-nile/engine/cli.luau"})
	if res.LineCounts[0].Files != 1 || res.LineCounts[2].Files != 1 || res.Commands[0].Name != "run" {
		t.Errorf("%+v %+v", res.LineCounts, res.Commands)
	}
	if _, err := LoadEnv(ctx, gitEnv, root, "HEAD"); err == nil || !strings.Contains(err.Error(), "not a git checkout") {
		t.Errorf("a base without git: %v", err)
	}

	gittest.Run(t, root, gitEnv, "init", "-q", "-b", "main")
	write(t, root, "z-nile/engine/new.luau", "x\n")
	gittest.Run(t, root, gitEnv, "add", "-A")
	gittest.Run(t, root, gitEnv, "commit", "-qm", "base")
	if _, err := os.Stat(decoyGitDir); !os.IsNotExist(err) {
		t.Fatalf("decoy GIT_DIR %s was created: fixture git was not isolated", decoyGitDir)
	}
	if err := os.Remove(filepath.Join(root, "z-nile/engine/new.luau")); err != nil {
		t.Fatal(err)
	}
	deleted := ".trackers/z-nile/issues/active/c0001/acceptance/n.spec.luau: reaches deleted engine Luau z-nile/engine/new.luau (existed at base)"
	for _, ref := range []string{"", "HEAD"} {
		if res, err = LoadEnv(ctx, gitEnv, root, ref); err != nil || !slices.Contains(res.Problems, deleted) {
			t.Errorf("base %q: %v %q", ref, err, res.Problems)
		}
	}
	if _, err := LoadEnv(ctx, gitEnv, root, "nope"); err == nil || !strings.Contains(err.Error(), "cannot read base nope") {
		t.Errorf("an unknown base: %v", err)
	}
	out.Reset()
	if code := Run(ctx, env, nil); code != 0 || !strings.HasPrefix(out.String(), "Commands (0 Go, 1 Luau):\n") {
		t.Errorf("%d %s", code, out.String())
	}

	// Verify Load with isolated process env (unset decoy GIT_DIR, fixture gitconfig).
	home := gittest.Home(t)
	if err := os.Unsetenv("GIT_DIR"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("PATH", gittest.CleanPath())
	if res, err = Load(ctx, root, "HEAD"); err != nil || !slices.Contains(res.Problems, deleted) {
		t.Errorf("Load with isolated env: %v %q", err, res.Problems)
	}
}

// c0524: after the cutover there is no engine and no lib/bounded.pl: every command of the real commands.go is Go, and
// the engine, lib and scripts counts are 0 lines.
func TestAfterTheCutoverEveryCommandIsGo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	// affected: z-nile/go/cmd/zn/commands.go
	commands, err := os.ReadFile(filepath.Join("..", "..", "..", "cmd", "zn", "commands.go"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(t, root, "z-nile/go/cmd/zn/commands.go", string(commands))
	gitEnv := gittest.Env(t)
	res, err := LoadEnv(ctx, gitEnv, root, "")
	if err != nil {
		t.Fatal(err)
	}
	n := len(ParseGoCommands(string(commands)))
	if n != 113 { // d0856: rule, d0426: kzone, c0372: publish, f0432: talk, c0394: reject, f0818: backtest, c0189: hooks, f0706: outcome, f0744: decision, f0597: plan, f0730: questions, f0339: explain, f0600: budget, f0531: taste, c0152: merge-ready, f0529: eval, c0194: tmp, f0533: dream, f0601: pdi, d0760: gocache, f0729: rebalance-tributaries, f0750: tributary-describe, c0161: design-record, f0446: stats, c0250: block, resolve, rulings
		t.Errorf("commands.go lists %d commands, want 113", n)
	}
	for _, c := range res.LineCounts {
		if c.Files != 0 || c.Lines != 0 {
			t.Errorf("%+v: want 0 files and 0 lines", c)
		}
	}
	var out, errOut bytes.Buffer
	env := guardutil.Env{RepoRoot: root, Environ: gitEnv, Stdout: &out, Stderr: &errOut}
	if code := Run(ctx, env, nil); code != 0 || !strings.HasPrefix(out.String(), fmt.Sprintf("Commands (%d Go, 0 Luau):\n", n)) {
		t.Errorf("exit %d: %s%s", code, out.String(), errOut.String())
	}
}
