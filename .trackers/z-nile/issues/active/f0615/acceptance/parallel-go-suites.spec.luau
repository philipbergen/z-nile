--!strict
-- f0615 AC3: deterministic structural (go/ast) and parallel stress verification for refactored
-- Go test suites in internal/porttest, internal/host, cmd/zn, internal/payload, and slow internal/cmd packages.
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
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local AST_CHECK_GO = [==[
package goaffected_test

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

func countParallel(t *testing.T, dir string) (topTests, topPar, subRuns, subPar int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", e.Name(), err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Name.Name == "TestMain" || fn.Body == nil {
				continue
			}
			topTests++
			if callsParallel(fn.Body.List) {
				topPar++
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
				if !ok || lit.Body == nil {
					return true
				}
				subRuns++
				if callsParallel(lit.Body.List) {
					subPar++
				}
				return true
			})
		}
	}
	return
}

func callsParallel(stmts []ast.Stmt) bool {
	for _, st := range stmts {
		es, ok := st.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok {
			continue
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if ok && sel.Sel.Name == "Parallel" && len(call.Args) == 0 {
			return true
		}
	}
	return false
}

func TestF0615ParallelSuiteInvariants(t *testing.T) {
	goRoot := os.Getenv("F0615_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing F0615_GO_DIR")
	}

	// 1. internal/porttest/port_golden_test.go: stdlib-only, sync.Once template, parallel TestPortGolden & TestPortHostRefusal + subtests.
	portFile := filepath.Join(goRoot, "internal", "porttest", "port_golden_test.go")
	portRaw, err := os.ReadFile(portFile)
	if err != nil {
		t.Fatalf("read port_golden_test.go: %v", err)
	}
	portSrc := string(portRaw)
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
	if !strings.Contains(portSrc, "portTemplate") || strings.Count(portSrc, "sync.Once") < 2 {
		t.Errorf("port_golden_test.go must define a once-built fixture template (portTemplate + sync.Once)")
	}
	if strings.Contains(portSrc, "min(8, runtime.NumCPU()/2)") {
		t.Errorf("port_golden_test.go still caps TestPortGolden concurrency at min(8, runtime.NumCPU()/2)")
	}
	foundGoldenPar, foundHostPar, foundHostSubPar := false, false, false
	for _, decl := range pf.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if fn.Name.Name == "TestPortGolden" && callsParallel(fn.Body.List) {
			foundGoldenPar = true
		}
		if fn.Name.Name == "TestPortHostRefusal" {
			foundHostPar = callsParallel(fn.Body.List)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if ok && sel.Sel.Name == "Run" && len(call.Args) == 2 {
					if lit, ok := call.Args[1].(*ast.FuncLit); ok && lit.Body != nil && callsParallel(lit.Body.List) {
						foundHostSubPar = true
					}
				}
				return true
			})
		}
	}
	if !foundGoldenPar {
		t.Errorf("TestPortGolden must call t.Parallel()")
	}
	if !foundHostPar || !foundHostSubPar {
		t.Errorf("TestPortHostRefusal must call t.Parallel() at top level (%v) and in per-command subtests (%v)", foundHostPar, foundHostSubPar)
	}

	// 2. internal/host: majority of t.Run subtests and independent top-level tests call t.Parallel().
	_, hTopPar, hSub, hSubPar := countParallel(t, filepath.Join(goRoot, "internal", "host"))
	if hTopPar < 205 {
		t.Errorf("internal/host top-level parallel tests = %d, want >= 205", hTopPar)
	}
	if hSub < 60 || hSubPar < 55 {
		t.Errorf("internal/host parallel subtests = %d/%d, want >= 55 parallel subtests", hSubPar, hSub)
	}

	// 3. cmd/zn: independent tests & subtests parallel, and TestRunWithinWaitsForASlowRunThatHasNotPrompted is parallel without mutating withinBound.
	_, zTopPar, zSub, zSubPar := countParallel(t, filepath.Join(goRoot, "cmd", "zn"))
	if zTopPar < 138 {
		t.Errorf("cmd/zn top-level parallel tests = %d, want >= 138", zTopPar)
	}
	if zSub >= 10 && zSubPar < 8 {
		t.Errorf("cmd/zn parallel subtests = %d/%d, want >= 8 parallel subtests", zSubPar, zSub)
	}
	r6File := filepath.Join(goRoot, "cmd", "zn", "front_round6_test.go")
	r6f, err := parser.ParseFile(fset, r6File, nil, 0)
	if err != nil {
		t.Fatalf("parse front_round6_test.go: %v", err)
	}
	foundWithinPar := false
	for _, decl := range r6f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == "TestRunWithinWaitsForASlowRunThatHasNotPrompted" && fn.Body != nil {
			foundWithinPar = callsParallel(fn.Body.List)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				as, ok := n.(*ast.AssignStmt)
				if !ok {
					return true
				}
				for _, lhs := range as.Lhs {
					if id, ok := lhs.(*ast.Ident); ok && id.Name == "withinBound" {
						t.Errorf("TestRunWithinWaitsForASlowRunThatHasNotPrompted must not mutate global withinBound")
					}
				}
				return true
			})
		}
	}
	if !foundWithinPar {
		t.Errorf("TestRunWithinWaitsForASlowRunThatHasNotPrompted must call t.Parallel()")
	}

	// 4. internal/payload: sync.Once cached payload + >= 35 parallel tests/subtests.
	pTop, pTopPar, _, pSubPar := countParallel(t, filepath.Join(goRoot, "internal", "payload"))
	if pTopPar+pSubPar < 35 {
		t.Errorf("internal/payload parallel tests+subtests = %d+%d (of %d top), want >= 35", pTopPar, pSubPar, pTop)
	}
	pSrc, err := os.ReadFile(filepath.Join(goRoot, "internal", "payload", "payload_test.go"))
	if err != nil || !strings.Contains(string(pSrc), "sync.Once") {
		t.Errorf("internal/payload/payload_test.go must cache the immutable fixture Payload via sync.Once")
	}

	// 5. Slow internal/cmd packages: independent tests parallelized.
	for _, sub := range []string{"approve", "done", "finish", "land", "restack", "salvage"} {
		top, par, _, _ := countParallel(t, filepath.Join(goRoot, "internal", "cmd", sub))
		if top > 0 && par < top/2 {
			t.Errorf("internal/cmd/%s parallel tests = %d/%d, want at least half parallel", sub, par, top)
		}
	}
}
]==]

return t.spec("f0615 AC3: parallelized Go test suites and fixture templates", function(it)
	it(
		"internal/porttest uses a stdlib-only sync.Once CoW fixture template and parallel TestPortGolden/TestPortHostRefusal; internal/host, cmd/zn, internal/payload, and slow internal/cmd packages call t.Parallel() across independent tests/subtests and pass under -parallel=16",
		function()
			t.assert(fs.isDir(`{TOP}/z-nile/go/internal/goaffected`), "missing z-nile/go/internal/goaffected")

			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			local env = goEnv(BASE)

			-- Copy a minimal Go module into BASE to run the AST check without touching the real repo.
			local checkMod = `{BASE}/astcheck`
			fs.writeDir(checkMod)
			fs.writeFile(`{checkMod}/go.mod`, "module f0615ast\n\ngo 1.24.0\n")
			fs.writeFile(`{checkMod}/parallel_ast_test.go`, AST_CHECK_GO)
			env.F0615_GO_DIR = `{TOP}/z-nile/go`

			local astRes = process.exec(
				"go",
				{ "test", "-count=1", "-v", "-run", "^TestF0615ParallelSuiteInvariants$", "." },
				{ cwd = checkMod, env = env }
			)
			t.assert(astRes.ok, `parallel suite AST check failed:\n{astRes.stdout}\n{astRes.stderr}`)
			t.assert(
				string.find(astRes.stdout, "--- PASS: TestF0615ParallelSuiteInvariants ", 1, true) ~= nil,
				`AST check did not report PASS:\n{astRes.stdout}`
			)

			-- Runtime parallel stress: run parallelized suites under -parallel=16 with isolated temp dirs.
			local stress = process.exec("go", {
				"test",
				"-count=1",
				"-parallel=16",
				"-timeout=120s",
				"./internal/goaffected",
				"./internal/payload",
				"./internal/cmd/done",
				"./internal/cmd/finish",
				"./internal/cmd/land",
			}, { cwd = `{TOP}/z-nile/go`, env = env })
			t.assert(stress.ok, `parallel stress run failed:\n{stress.stdout}\n{stress.stderr}`)

			-- Targeted high-parallelism check on TestPortHostRefusal in internal/porttest.
			local portStress = process.exec("go", {
				"test",
				"-count=1",
				"-parallel=16",
				"-timeout=120s",
				"-run",
				"^TestPortHostRefusal$",
				"./internal/porttest",
			}, { cwd = `{TOP}/z-nile/go`, env = env })
			t.assert(
				portStress.ok,
				`TestPortHostRefusal -parallel=16 failed:\n{portStress.stdout}\n{portStress.stderr}`
			)
		end
	)
end)
