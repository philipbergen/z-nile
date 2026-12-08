--!strict
-- c0556 AC4: z-nile/go/internal/dispatch passes gofmt, go vet, stdlib-only/no-CGO/doc-comment AST
-- hygiene checks (zz-arch Rule 2), its own Go unit tests, and preserves non-goals (dispatch is not
-- registered in nativeGoCommands and z-nile/engine/dispatch.luau stays intact).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local HYGIENE_GO = [==[
package dispatch_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestC0556GoHygieneAndNonGoals(t *testing.T) {
	goRoot := os.Getenv("C0556_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing C0556_GO_DIR")
	}

	// 1. go.mod has zero external require directives
	modBytes, err := os.ReadFile(filepath.Join(goRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	reqRe := regexp.MustCompile(`^require([ \t(]|$)`)
	for _, line := range strings.Split(string(modBytes), "\n") {
		trimmed := strings.TrimSpace(line)
		if reqRe.MatchString(trimmed) {
			t.Fatalf("go.mod gained external dependency: %q", trimmed)
		}
	}

	// 2. Every file in internal/dispatch uses stdlib only (no CGO, no third-party, no internal/cmd) and documents exported identifiers
	fset := token.NewFileSet()
	srcFiles := 0
	testFiles := 0
	pkgDir := filepath.Join(goRoot, "internal", "dispatch")
	err = filepath.WalkDir(pkgDir, func(full string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		if d.Name() == "c0556_hygiene_test.go" {
			return nil
		}
		relPath, _ := filepath.Rel(goRoot, full)
		file, err := parser.ParseFile(fset, full, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", relPath, err)
		}
		isTest := strings.HasSuffix(d.Name(), "_test.go")
		for _, imp := range file.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("bad import in %s: %v", relPath, err)
			}
			if p == "C" {
				t.Errorf("%s uses CGO import \"C\"", relPath)
			}
			first := strings.Split(p, "/")[0]
			if strings.Contains(first, ".") && !strings.HasPrefix(p, "znile/") {
				t.Errorf("%s imports non-stdlib package %q", relPath, p)
			}
			if strings.HasPrefix(p, "znile/internal/cmd/") {
				t.Errorf("%s must not import CLI command package %q", relPath, p)
			}
		}
		if isTest {
			testFiles++
			return nil
		}
		srcFiles++
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if ast.IsExported(d.Name.Name) && (d.Doc == nil || strings.TrimSpace(d.Doc.Text()) == "") {
					t.Errorf("%s: exported func %s lacks doc comment", relPath, d.Name.Name)
				}
			case *ast.GenDecl:
				declDoc := d.Doc != nil && strings.TrimSpace(d.Doc.Text()) != ""
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						specDoc := s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != ""
						if ast.IsExported(s.Name.Name) && !declDoc && !specDoc {
							t.Errorf("%s: exported type %s lacks doc comment", relPath, s.Name.Name)
						}
					case *ast.ValueSpec:
						specDoc := s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != ""
						for _, id := range s.Names {
							if ast.IsExported(id.Name) && !declDoc && !specDoc {
								t.Errorf("%s: exported value %s lacks doc comment", relPath, id.Name)
							}
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir internal/dispatch: %v", err)
	}
	if srcFiles < 1 {
		t.Fatal("expected at least 1 non-test Go source file in internal/dispatch")
	}
	if testFiles < 1 {
		t.Fatal("expected at least 1 Go unit test file in internal/dispatch")
	}

	// 3. Non-goal fence: dispatch is not registered in nativeGoCommands while legacy dispatch.luau still exists
	repoTop := os.Getenv("C0556_REPO_TOP")
	if repoTop == "" {
		t.Fatal("missing C0556_REPO_TOP")
	}
	luauPath := filepath.Join(repoTop, "z-nile", "engine", "dispatch.luau")
	if _, err := os.Stat(luauPath); err == nil {
		cmdBytes, err := os.ReadFile(filepath.Join(goRoot, "cmd", "zn", "commands.go"))
		if err != nil {
			t.Fatalf("read cmd/zn/commands.go: %v", err)
		}
		if strings.Contains(string(cmdBytes), `"dispatch"`) {
			t.Fatal("cmd/zn/commands.go registered \"dispatch\" in nativeGoCommands while z-nile/engine/dispatch.luau is still live")
		}
	}
}
]==]

return t.spec("c0556 AC4 Go hygiene, unit tests, and non-goal fences", function(it)
	it(
		"passes gofmt, go vet, stdlib-only/no-CGO/doc-comment checks, own unit tests, and preserves non-goals",
		function()
			local top = checkout()
			local pkgSrc = `{top}/z-nile/go/internal/dispatch`
			t.expect(fs.isDir(pkgSrc)).toBe(true)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0556-hygiene`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			local goVer = process.exec("go", { "version" }, { cwd = godir, env = env })
			if not goVer.ok then
				error(`go toolchain not available (see SETUP.md): {goVer.stderr}`, 2)
			end

			-- 1. gofmt -l . is empty
			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
			t.expect(fmtRes.ok).toBe(true)
			t.expect(fmtRes.stdout).toBe("")

			-- 2. go vet ./... passes
			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
			if not vetRes.ok then
				error(`go vet ./... failed:\n{vetRes.stdout}\n{vetRes.stderr}`, 2)
			end
			t.expect(vetRes.ok).toBe(true)

			-- 3. Executor's own unit tests in ./internal/dispatch and TestNativeGoCommands in ./cmd/zn pass
			local ownRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"./internal/dispatch",
			}, { cwd = godir, env = env })
			if not ownRes.ok then
				error(`own internal/dispatch unit tests failed:\n{ownRes.stdout}\n{ownRes.stderr}`, 2)
			end
			t.expect(string.find(ownRes.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)
			t.expect(string.find(ownRes.stdout .. ownRes.stderr, "no tests to run", 1, true) == nil)
				.toBe(true)

			local cmdRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestNativeGoCommands$",
				"./cmd/zn",
			}, { cwd = godir, env = env })
			if not cmdRes.ok then
				error(`TestNativeGoCommands failed:\n{cmdRes.stdout}\n{cmdRes.stderr}`, 2)
			end
			t.expect(string.find(cmdRes.stdout, "--- PASS: TestNativeGoCommands ", 1, true) ~= nil).toBe(true)

			-- 4. AST stdlib-only / no-CGO / doc-comment / non-goal check
			fs.writeFile(`{godir}/internal/dispatch/c0556_hygiene_test.go`, HYGIENE_GO)
			env.C0556_GO_DIR = godir
			env.C0556_REPO_TOP = top
			local astRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestC0556GoHygieneAndNonGoals$",
				"./internal/dispatch",
			}, { cwd = godir, env = env })
			if not astRes.ok then
				error(`hygiene AST check failed:\n{astRes.stdout}\n{astRes.stderr}`, 2)
			end
			t.expect(string.find(astRes.stdout, "--- PASS: TestC0556GoHygieneAndNonGoals ", 1, true) ~= nil)
				.toBe(true)
		end
	)
end)
