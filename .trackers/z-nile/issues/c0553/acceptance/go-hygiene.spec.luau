--!strict
-- c0553 AC6: z-nile/go Wave B3 packages stay stdlib-only (no require, no CGO), pass gofmt -l,
-- go vet ./..., AST exported-identifier doc-comment checks (zz-arch Rule 2), and
-- TestLiveSpecsWatchEveryGoSource (./cmd/znlive).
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
		ZN_LIVE = "off",
	}
end

local HYGIENE_ACCEPTANCE_GO = [==[
package gostatus_test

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

func TestC0553GoHygieneAndDocComments(t *testing.T) {
	goRoot := os.Getenv("C0553_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing C0553_GO_DIR")
	}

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

	targets := []string{
		"internal/cmd/livefacts",
		"internal/cmd/sync",
		"internal/cmd/land",
		"internal/cmd/approve",
		"internal/cmd/gostatus",
		"cmd/zn",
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
			if isTest || relDir == "cmd/zn" {
				return nil
			}
			checkedFiles++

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
	if checkedFiles < 14 {
		t.Fatalf("expected at least 14 Go source files across Wave B3 packages, found %d", checkedFiles)
	}
}
]==]

return t.spec("c0553 AC6 Go hygiene, formatting, vet, doc comments, and live-spec watch checks", function(it)
	it(
		"z-nile/go Wave B3 packages pass gofmt, go vet, stdlib-only/no-CGO, exported-doc-comment, and live-spec watch checks",
		function()
			local top = checkout()
			for _, rel in
				{
					"z-nile/go/internal/cmd/livefacts",
					"z-nile/go/internal/cmd/sync",
					"z-nile/go/internal/cmd/land",
					"z-nile/go/internal/cmd/approve",
					"z-nile/go/internal/cmd/gostatus",
					"z-nile/go/cmd/zn/wave_b3.go",
				}
			do
				local full = `{top}/{rel}`
				t.expect(fs.isDir(full) or fs.isFile(full)).toBe(true)
			end

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0553-go-hygiene`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)

			-- Copy z-nile/go and z-nile/tests/tooling watch files so TestLiveSpecsWatchEveryGoSource runs inside .cache.
			local znDir = `{base}/z-nile`
			fs.writeDir(`{znDir}/tests`)
			local cpGo = process.exec("cp", { "-R", `{top}/z-nile/go`, `{znDir}/go` })
			t.expect(cpGo.ok).toBe(true)
			local cpTool = process.exec("cp", { "-R", `{top}/z-nile/tests/tooling`, `{znDir}/tests/tooling` })
			t.expect(cpTool.ok).toBe(true)

			local godir = `{znDir}/go`
			local env = goEnv(base)

			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
			t.expect(fmtRes.ok).toBe(true)
			t.expect(fmtRes.stdout).toBe("")

			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
			if not vetRes.ok then
				error(`go vet ./... failed:\n{vetRes.stdout}\n{vetRes.stderr}`, 2)
			end
			t.expect(vetRes.ok).toBe(true)

			-- TestLiveSpecsWatchEveryGoSource verifies all new .go files are watched.
			local watchRes = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestLiveSpecsWatchEveryGoSource$",
				"./cmd/znlive",
			}, { cwd = godir, env = env })
			if not watchRes.ok then
				error(`TestLiveSpecsWatchEveryGoSource failed:\n{watchRes.stdout}\n{watchRes.stderr}`, 2)
			end
			t.expect(
				string.find(watchRes.stdout, "--- PASS: TestLiveSpecsWatchEveryGoSource", 1, true) ~= nil
			)
				.toBe(true)

			-- AST stdlib-only / no-CGO / exported-doc-comment check.
			fs.writeFile(`{godir}/internal/cmd/gostatus/c0553_hygiene_test.go`, HYGIENE_ACCEPTANCE_GO)
			env.C0553_GO_DIR = godir
			local astRes = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestC0553GoHygieneAndDocComments$",
				"./internal/cmd/gostatus",
			}, { cwd = godir, env = env })
			if not astRes.ok then
				error(`hygiene AST check failed:\n{astRes.stdout}\n{astRes.stderr}`, 2)
			end
			t.expect(string.find(astRes.stdout, "--- PASS: TestC0553GoHygieneAndDocComments", 1, true) ~= nil)
				.toBe(true)
		end
	)
end)
