--!strict
-- f0615 AC3: the heavy Go packages stay parallel (every test and subtest calls t.Parallel() or says
-- `// serial: <reason>`), the porttest/dispatch/payload fixture templates are in place, and
-- gittest.Template behaves as R9 states (an injected test in a copy of the module).
-- Deterministic and structural only: no wall-clock assertion (zz-test); the timing budget is AC5's, in check.sh.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/f0615-parallel.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/f0615-parallel`

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(`{home}/.config`)
	return {
		HOME = home,
		XDG_CONFIG_HOME = `{home}/.config`,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function fresh(dir: string)
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
end

-- The heavy-package table of the design (section 3): every package with >= 9 CPU-s or >= 20 s elapsed in the baseline.
local HEAVY = {
	"internal/porttest",
	"internal/cmd/dispatch",
	"cmd/zn",
	"internal/host",
	"internal/cmd/done",
	"internal/cmd/watchcmd",
	"internal/payload",
	"internal/cmd/remap",
	"internal/cmd/land",
	"internal/cmd/approve",
	"cmd/znlive",
	"internal/cmd/sync",
	"internal/setup",
	"internal/cmd/spend",
	"internal/cmd/salvage",
	"internal/cmd/restack",
	"internal/cmd/finish",
	"internal/cmd/renumber",
}

local AST_CHECK_GO = [==[
package parallelcheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// callsParallel reports whether a body has a statement `<x>.Parallel()` at its top level.
func callsParallel(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	for _, st := range body.List {
		es, ok := st.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok {
			continue
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Parallel" && len(call.Args) == 0 {
			return true
		}
	}
	return false
}

func hasSerialReason(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "//"))
		if strings.HasPrefix(line, "serial:") && strings.TrimSpace(strings.TrimPrefix(line, "serial:")) != "" {
			return true
		}
	}
	return false
}

// commentAbove returns the text of the comment group that ends on the line just above line.
func commentAbove(fset *token.FileSet, file *ast.File, line int) string {
	for _, cg := range file.Comments {
		if fset.Position(cg.End()).Line == line-1 {
			var b strings.Builder
			for _, c := range cg.List {
				b.WriteString(c.Text)
				b.WriteString("\n")
			}
			return b.String()
		}
	}
	return ""
}

func isTestFunc(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Name.Name == "TestMain" {
		return false
	}
	if fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return false
	}
	star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

func parseDir(t *testing.T, fset *token.FileSet, dir string) map[string]*ast.File {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	files := map[string]*ast.File{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", e.Name(), err)
		}
		files[e.Name()] = f
	}
	if len(files) == 0 {
		t.Fatalf("%s has no test files", dir)
	}
	return files
}

func TestF0615EveryHeavyTestIsParallelOrSaysWhy(t *testing.T) {
	goRoot := os.Getenv("F0615_GO_DIR")
	pkgs := strings.Fields(os.Getenv("F0615_HEAVY"))
	if goRoot == "" || len(pkgs) == 0 {
		t.Fatal("missing F0615_GO_DIR or F0615_HEAVY")
	}
	for _, rel := range pkgs {
		fset := token.NewFileSet()
		tops, subs := 0, 0
		for name, file := range parseDir(t, fset, filepath.Join(goRoot, rel)) {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || !isTestFunc(fn) {
					continue
				}
				tops++
				doc := ""
				if fn.Doc != nil {
					doc = fn.Doc.Text()
					for _, c := range fn.Doc.List {
						doc += "\n" + c.Text
					}
				}
				if !callsParallel(fn.Body) && !hasSerialReason(doc) {
					t.Errorf("%s/%s: %s neither calls t.Parallel() nor carries a `// serial: <reason>` doc line", rel, name, fn.Name.Name)
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "Run" || len(call.Args) != 2 {
						return true
					}
					lit, ok := call.Args[1].(*ast.FuncLit)
					if !ok {
						return true
					}
					subs++
					line := fset.Position(call.Pos()).Line
					if !callsParallel(lit.Body) && !hasSerialReason(commentAbove(fset, file, line)) {
						t.Errorf("%s/%s:%d: a t.Run subtest of %s neither calls t.Parallel() nor has a `// serial: <reason>` line just above it", rel, name, line, fn.Name.Name)
					}
					return true
				})
			}
		}
		if tops == 0 {
			t.Errorf("%s: found no top-level tests", rel)
		}
		t.Logf("%s: %d tests, %d subtests checked", rel, tops, subs)
	}
}

func funcNamed(files map[string]*ast.File, name string) *ast.FuncDecl {
	for _, f := range files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
				return fn
			}
		}
	}
	return nil
}

func callsSelector(n ast.Node, pkg, name string) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		call, ok := x.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
				found = true
			}
		}
		return true
	})
	return found
}

func TestF0615FixtureTemplatesAreInPlace(t *testing.T) {
	goRoot := os.Getenv("F0615_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing F0615_GO_DIR")
	}

	// porttest: stdlib-only, once-built template, parallel TestPortGolden and TestPortHostRefusal (and its subtests), raised concurrency.
	portFile := filepath.Join(goRoot, "internal", "porttest", "port_golden_test.go")
	raw, err := os.ReadFile(portFile)
	if err != nil {
		t.Fatalf("read port_golden_test.go: %v", err)
	}
	src := string(raw)
	fset := token.NewFileSet()
	pf, err := parser.ParseFile(fset, portFile, nil, 0)
	if err != nil {
		t.Fatalf("parse port_golden_test.go: %v", err)
	}
	for _, imp := range pf.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if strings.HasPrefix(p, "znile/") || strings.Contains(strings.Split(p, "/")[0], ".") {
			t.Errorf("port_golden_test.go must stay stdlib-only, found import %q", p)
		}
	}
	if !strings.Contains(src, "portTemplate") || strings.Count(src, "sync.Once") < 2 {
		t.Errorf("port_golden_test.go must define a once-built fixture template (portTemplate + sync.Once)")
	}
	if strings.Contains(src, "min(8, runtime.NumCPU()/2)") {
		t.Errorf("port_golden_test.go still caps TestPortGolden concurrency at min(8, runtime.NumCPU()/2)")
	}
	port := map[string]*ast.File{"port_golden_test.go": pf}
	if fn := funcNamed(port, "TestPortGolden"); fn == nil || !callsParallel(fn.Body) {
		t.Errorf("TestPortGolden must call t.Parallel()")
	}
	if fn := funcNamed(port, "TestPortHostRefusal"); fn == nil || !callsParallel(fn.Body) {
		t.Errorf("TestPortHostRefusal must call t.Parallel()")
	} else {
		sub := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Run" && len(call.Args) == 2 {
					if lit, ok := call.Args[1].(*ast.FuncLit); ok && callsParallel(lit.Body) {
						sub = true
					}
				}
			}
			return true
		})
		if !sub {
			t.Errorf("TestPortHostRefusal must run each command in a parallel subtest")
		}
	}

	// dispatch: newRig keeps its signature and builds through gittest.Template.
	dfset := token.NewFileSet()
	dfiles := parseDir(t, dfset, filepath.Join(goRoot, "internal", "cmd", "dispatch"))
	if fn := funcNamed(dfiles, "newRig"); fn == nil {
		t.Errorf("internal/cmd/dispatch must keep newRig (f0612/go-parity injects a test that calls it)")
	} else {
		if fn.Type.Params == nil || len(fn.Type.Params.List) != 2 {
			t.Errorf("newRig must keep its (t *testing.T, more map[string]string) signature")
		}
		if !callsSelector(fn.Body, "gittest", "Template") {
			t.Errorf("newRig must build its seeded repositories through gittest.Template")
		}
	}

	// payload: one shared, once-built read-only payload.
	praw, err := os.ReadFile(filepath.Join(goRoot, "internal", "payload", "payload_test.go"))
	if err != nil || !strings.Contains(string(praw), "sync.Once") || !strings.Contains(string(praw), "sharedPayload") {
		t.Errorf("internal/payload/payload_test.go must share the immutable fixture Payload as sharedPayload behind a sync.Once")
	}

	// cmd/zn: TestRunWithinWaitsForASlowRunThatHasNotPrompted is parallel and never assigns withinBound.
	zfset := token.NewFileSet()
	r6, err := parser.ParseFile(zfset, filepath.Join(goRoot, "cmd", "zn", "front_round6_test.go"), nil, 0)
	if err != nil {
		t.Fatalf("parse front_round6_test.go: %v", err)
	}
	fn := funcNamed(map[string]*ast.File{"r6": r6}, "TestRunWithinWaitsForASlowRunThatHasNotPrompted")
	if fn == nil || !callsParallel(fn.Body) {
		t.Errorf("TestRunWithinWaitsForASlowRunThatHasNotPrompted must exist and call t.Parallel()")
	} else {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if as, ok := n.(*ast.AssignStmt); ok {
				for _, lhs := range as.Lhs {
					if id, ok := lhs.(*ast.Ident); ok && id.Name == "withinBound" {
						t.Errorf("TestRunWithinWaitsForASlowRunThatHasNotPrompted must not assign the global withinBound")
					}
				}
			}
			return true
		})
	}
}
]==]

-- Injected into a copy of the module's internal/gittest: R9, through the package's public API only.
local TEMPLATE_TEST_GO = [==[
package gittest

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// recordingTB stands in for a test whose failure we want to observe instead of suffer.
type recordingTB struct {
	testing.TB
	mu     sync.Mutex
	failed bool
	msg    string
	dir    string
}

func (r *recordingTB) Helper() {}

// TempDir gives a new folder on every call, as testing.T does.
func (r *recordingTB) TempDir() string {
	d, err := os.MkdirTemp(r.dir, "td-")
	if err != nil {
		r.Fatalf("tempdir: %v", err)
	}
	return d
}

func (r *recordingTB) Fatalf(format string, args ...any) {
	r.mu.Lock()
	r.failed = true
	r.msg = format
	r.mu.Unlock()
	runtime.Goexit()
}

func (r *recordingTB) Fatal(args ...any) { r.Fatalf("fatal") }

func (r *recordingTB) Errorf(format string, args ...any) {
	r.mu.Lock()
	r.failed = true
	r.msg = format
	r.mu.Unlock()
}

// inGoroutine runs f with a recordingTB and reports whether it failed.
func inGoroutine(t *testing.T, f func(tb testing.TB) string) (failed bool, out string) {
	rec := &recordingTB{TB: t, dir: t.TempDir()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		out = f(rec)
	}()
	<-done
	return rec.failed, out
}

func TestF0615TemplateBuildsOncePerKeyAndCopiesIndependently(t *testing.T) {
	var builds atomic.Int32
	build := func(tb testing.TB, dir string) {
		builds.Add(1)
		if err := os.MkdirAll(filepath.Join(dir, "repo", ".git"), 0o755); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "repo", ".git", "config"), []byte("url = "+dir+"/origin.git\n"), 0o644); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "repo", "file.txt"), []byte("seed\n"), 0o644); err != nil {
			tb.Fatal(err)
		}
	}
	const callers = 8
	copies := make([]string, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, copies[i] = inGoroutine(t, func(tb testing.TB) string {
				return Template(tb, "f0615-once", []string{"repo/.git/config"}, build)
			})
		}(i)
	}
	wg.Wait()
	if n := builds.Load(); n != 1 {
		t.Fatalf("the template was built %d times for one key, want 1", n)
	}
	seen := map[string]bool{}
	for i, c := range copies {
		if c == "" || seen[c] {
			t.Fatalf("caller %d got copy %q (empty or shared)", i, c)
		}
		seen[c] = true
		cfg, err := os.ReadFile(filepath.Join(c, "repo", ".git", "config"))
		if err != nil {
			t.Fatal(err)
		}
		if string(cfg) != "url = "+c+"/origin.git\n" {
			t.Fatalf("caller %d: the rewritten config reads %q, want the copy's own folder %q", i, cfg, c)
		}
	}
	if err := os.WriteFile(filepath.Join(copies[0], "repo", "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	other, _ := os.ReadFile(filepath.Join(copies[1], "repo", "file.txt"))
	if string(other) != "seed\n" {
		t.Fatalf("a write to one copy showed in another: %q", other)
	}
	_, again := inGoroutine(t, func(tb testing.TB) string {
		return Template(tb, "f0615-once", []string{"repo/.git/config"}, build)
	})
	fresh, _ := os.ReadFile(filepath.Join(again, "repo", "file.txt"))
	if string(fresh) != "seed\n" || builds.Load() != 1 {
		t.Fatalf("a later copy reads %q after %d builds: the template itself changed or was rebuilt", fresh, builds.Load())
	}
}

func TestF0615TemplateFailuresReachEveryCaller(t *testing.T) {
	broken := func(tb testing.TB, dir string) { tb.Fatalf("the build broke") }
	failed1, _ := inGoroutine(t, func(tb testing.TB) string { return Template(tb, "f0615-broken", nil, broken) })
	failed2, _ := inGoroutine(t, func(tb testing.TB) string { return Template(tb, "f0615-broken", nil, broken) })
	if !failed1 || !failed2 {
		t.Fatalf("a failed build must fail its builder (%v) and every later caller (%v)", failed1, failed2)
	}
	ok := func(tb testing.TB, dir string) {
		if err := os.WriteFile(filepath.Join(dir, "a"), []byte("a"), 0o644); err != nil {
			tb.Fatal(err)
		}
	}
	missing, _ := inGoroutine(t, func(tb testing.TB) string { return Template(tb, "f0615-missing", []string{"no/such/file"}, ok) })
	if !missing {
		t.Fatalf("a rewrite path the tree does not hold must fail the caller")
	}
	empty, _ := inGoroutine(t, func(tb testing.TB) string { return Template(tb, "", nil, ok) })
	nilBuild, _ := inGoroutine(t, func(tb testing.TB) string { return Template(tb, "f0615-nil", nil, nil) })
	if !empty || !nilBuild {
		t.Fatalf("an empty key (%v) or a nil build (%v) must fail the caller", empty, nilBuild)
	}
}

func TestF0615CleanTemplatesRemovesItsFolders(t *testing.T) {
	ok := func(tb testing.TB, dir string) {
		if err := os.WriteFile(filepath.Join(dir, "marker-f0615-clean"), []byte("x"), 0o644); err != nil {
			tb.Fatal(err)
		}
	}
	_, c := inGoroutine(t, func(tb testing.TB) string { return Template(tb, "f0615-clean", nil, ok) })
	if c == "" {
		t.Fatal("no copy")
	}
	tmp := os.TempDir()
	count := func() int {
		n := 0
		entries, _ := os.ReadDir(tmp)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "zn-gittest-f0615-clean-") {
				n++
			}
		}
		return n
	}
	if count() == 0 {
		t.Fatalf("no template folder named zn-gittest-f0615-clean-* under %s", tmp)
	}
	CleanTemplates()
	if n := count(); n != 0 {
		t.Fatalf("CleanTemplates left %d template folders", n)
	}
}
]==]

return t.spec("f0615 AC3: parallel heavy Go suites and fixture templates", function(it)
	it(
		"every test and subtest in the heavy packages calls t.Parallel() or carries a `// serial:` reason; porttest keeps a stdlib-only sync.Once template with parallel TestPortGolden/TestPortHostRefusal and raised concurrency; dispatch's newRig uses gittest.Template; payload shares a sync.Once payload; TestRunWithinWaitsForASlowRunThatHasNotPrompted is parallel without writing withinBound",
		function()
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/gittest/template.go`),
				"missing z-nile/go/internal/gittest/template.go"
			)
			local base = `{BASE}/ast`
			fresh(base)
			local env = goEnv(base)
			local mod = `{base}/astcheck`
			fs.writeDir(mod)
			fs.writeFile(`{mod}/go.mod`, "module f0615ast\n\ngo 1.24.0\n")
			fs.writeFile(`{mod}/parallel_ast_test.go`, AST_CHECK_GO)
			env.F0615_GO_DIR = `{TOP}/z-nile/go`
			env.F0615_HEAVY = table.concat(HEAVY, " ")
			local r = process.exec("go", { "test", "-count=1", "-v", "." }, { cwd = mod, env = env })
			t.assert(r.ok, `parallel/template AST check failed:\n{r.stdout}\n{r.stderr}`)
			for _, name in
				{ "TestF0615EveryHeavyTestIsParallelOrSaysWhy", "TestF0615FixtureTemplatesAreInPlace" }
			do
				t.assert(
					string.find(r.stdout, `--- PASS: {name} `, 1, true) ~= nil,
					`{name} did not report PASS:\n{r.stdout}`
				)
			end
			for _, rel in HEAVY do
				t.assert(
					string.find(r.stdout, `{rel}: `, 1, true) ~= nil,
					`no count line for {rel}:\n{r.stdout}`
				)
			end
		end
	)

	it(
		"gittest.Template (an injected test in a copy of the module) builds once per key under 8 concurrent callers, gives independent copies with rewritten files, fails every caller after a failed build, fails on a missing rewrite path, and CleanTemplates removes its folders",
		function()
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/gittest/template.go`),
				"missing z-nile/go/internal/gittest/template.go"
			)
			local base = `{BASE}/template`
			fresh(base)
			local env = goEnv(base)
			local tmp = `{base}/tmp`
			fs.writeDir(tmp)
			env.TMPDIR = tmp
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{base}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{base}/go/internal/gittest/f0615_template_test.go`, TEMPLATE_TEST_GO)
			local r = process.exec(
				"go",
				{ "test", "-count=1", "-v", "-run", "^TestF0615", "./internal/gittest" },
				{ cwd = `{base}/go`, env = env }
			)
			t.assert(r.ok, `gittest.Template test failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			for _, name in
				{
					"TestF0615TemplateBuildsOncePerKeyAndCopiesIndependently",
					"TestF0615TemplateFailuresReachEveryCaller",
					"TestF0615CleanTemplatesRemovesItsFolders",
				}
			do
				t.assert(
					string.find(r.stdout, `--- PASS: {name} `, 1, true) ~= nil,
					`{name} did not pass:\n{r.stdout}`
				)
			end
		end
	)
end)
