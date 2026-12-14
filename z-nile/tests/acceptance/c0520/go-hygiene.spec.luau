--!strict
-- c0520 AC5: z-nile/go stays standard-library-only (no require, no CGO), passes gofmt -l, go vet ./...,
-- exported-identifier doc-comment checks (zz-arch Rule 2) across all 7 foundation packages, and preserves
-- live-layer internal/store/store.go and internal/livecmd non-regression.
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

local HYGIENE_ACCEPTANCE_GO = [==[
package projects_test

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

func TestC0520GoHygieneAndDocComments(t *testing.T) {
	goRoot := os.Getenv("C0520_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing C0520_GO_DIR")
	}

	// 1. go.mod stays standard-library only (zero require directives, any spacing/tab/paren form)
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

	// 2. Recursively inspect every Go file in all 7 foundation packages (all .go for CGO/stdlib; non-test for doc comments)
	targets := []string{
		"internal/projects",
		"internal/frontmatter",
		"internal/store",
		"internal/proc",
		"internal/fsx",
		"internal/gitx",
		"internal/publish",
	}
	fset := token.NewFileSet()
	checkedFiles := 0
	for _, relDir := range targets {
		dir := filepath.Join(goRoot, relDir)
		err := filepath.WalkDir(dir, func(full string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			relPath, _ := filepath.Rel(goRoot, full)
			file, err := parser.ParseFile(fset, full, nil, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse %s: %v", relPath, err)
			}
			isTest := strings.HasSuffix(d.Name(), "_test.go")

			// No CGO and no third-party imports (checked on both source and _test.go files)
			for _, imp := range file.Imports {
				path, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Fatalf("bad import in %s: %v", relPath, err)
				}
				if path == "C" {
					t.Errorf("%s uses CGO import \"C\"", relPath)
				}
				first := strings.Split(path, "/")[0]
				if strings.Contains(first, ".") && !strings.HasPrefix(path, "znile/") {
					t.Errorf("%s imports non-stdlib package %q", relPath, path)
				}
			}
			if isTest {
				return nil
			}
			checkedFiles++

			// Every exported top-level identifier must be documented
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
			t.Fatalf("WalkDir %s: %v", relDir, err)
		}
	}
	if checkedFiles < 8 {
		t.Fatalf("expected at least 8 Go source files across the 7 foundation packages, found %d", checkedFiles)
	}
}
]==]

return t.spec("c0520 AC5 Go hygiene, formatting, vet, doc comments, and live non-regression", function(it)
	it(
		"z-nile/go foundation packages pass gofmt, go vet, stdlib-only/no-CGO, exported-doc-comment, and live-store non-regression checks",
		function()
			local top = checkout()
			for _, rel in
				{
					"z-nile/go/internal/projects",
					"z-nile/go/internal/frontmatter",
					"z-nile/go/internal/store/tracker.go",
					"z-nile/go/internal/proc",
					"z-nile/go/internal/fsx",
					"z-nile/go/internal/gitx",
					"z-nile/go/internal/publish",
				}
			do
				local full = `{top}/{rel}`
				t.expect(fs.isDir(full) or fs.isFile(full)).toBe(true)
			end

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0520-hygiene`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			-- 0. Ensure Go toolchain is available with actionable SETUP.md refusal
			local goVer = process.exec("go", { "version" }, { cwd = godir, env = env })
			if not goVer.ok then
				error(`go toolchain not available (see SETUP.md): {goVer.stderr}`, 2)
			end
			-- 1. gofmt -l . is empty
			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
			t.expect(fmtRes.ok).toBe(true)
			t.expect(fmtRes.stdout).toBe("")

			-- 2. go vet ./... passes across the entire z-nile/go module
			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
			if not vetRes.ok then
				error(`go vet ./... failed:\n{vetRes.stdout}\n{vetRes.stderr}`, 2)
			end
			t.expect(vetRes.ok).toBe(true)

			-- 3. Live-layer store_test.go and livecmd continue passing
			local liveRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"./internal/store",
				"./internal/livecmd",
			}, { cwd = godir, env = env })
			if not liveRes.ok then
				error(`live-layer regression test failed:\n{liveRes.stdout}\n{liveRes.stderr}`, 2)
			end
			t.expect(string.find(liveRes.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)

			-- 4. AST stdlib-only / no-CGO / exported-doc-comment check
			fs.writeFile(`{godir}/internal/projects/c0520_hygiene_test.go`, HYGIENE_ACCEPTANCE_GO)
			env.C0520_GO_DIR = godir
			local astRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestC0520GoHygieneAndDocComments$",
				"./internal/projects",
			}, { cwd = godir, env = env })
			if not astRes.ok then
				error(`hygiene AST check failed:\n{astRes.stdout}\n{astRes.stderr}`, 2)
			end
			t.expect(
				string.find(astRes.stdout, "--- PASS: TestC0520GoHygieneAndDocComments ", 1, true) ~= nil
			)
				.toBe(true)
		end
	)
end)
