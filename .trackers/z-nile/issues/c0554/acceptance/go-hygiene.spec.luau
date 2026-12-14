--!strict
-- c0554 AC6: z-nile/go Wave B4 packages stay stdlib-only (no require, no CGO), pass gofmt -l,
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
		ZN_LIVE = "off",
	}
end

local HYGIENE_ACCEPTANCE_GO = [==[
package idutil_test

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

func TestC0554GoHygieneAndDocComments(t *testing.T) {
	goRoot := os.Getenv("C0554_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing C0554_GO_DIR")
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
		"internal/cmd/idutil",
		"internal/cmd/renumber",
		"internal/cmd/compact",
		"internal/cmd/remap",
		"internal/cmd/migrate",
		"internal/cmd/board",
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
				switch x := decl.(type) {
				case *ast.FuncDecl:
					if !x.Name.IsExported() {
						continue
					}
					if x.Doc == nil || strings.TrimSpace(x.Doc.Text()) == "" {
						t.Errorf("%s: exported func %s missing doc comment", relPath, x.Name.Name)
					}
				case *ast.GenDecl:
					if x.Tok != token.TYPE && x.Tok != token.CONST && x.Tok != token.VAR {
						continue
					}
					groupHasDoc := x.Doc != nil && strings.TrimSpace(x.Doc.Text()) != ""
					for _, spec := range x.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							if !s.Name.IsExported() {
								continue
							}
							hasDoc := groupHasDoc || (s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != "")
							if !hasDoc {
								t.Errorf("%s: exported type %s missing doc comment", relPath, s.Name.Name)
							}
						case *ast.ValueSpec:
							for _, name := range s.Names {
								if !name.IsExported() {
									continue
								}
								hasDoc := groupHasDoc || (s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != "")
								if !hasDoc {
									t.Errorf("%s: exported value %s missing doc comment", relPath, name.Name)
								}
							}
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", relDir, err)
		}
	}
	if checkedFiles < 6 {
		t.Fatalf("expected >= 6 non-test Wave B4 Go files across 6 internal/cmd packages, found %d", checkedFiles)
	}
}
]==]

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0554 go-hygiene", function(it)
	it(
		"z-nile/go Wave B4 packages pass gofmt, go vet, stdlib-only/no-CGO, exported-doc-comment, and live-spec watch checks",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0554-hygiene")
			local env = goEnv(base)

			local expectedDirs = {
				"internal/cmd/idutil",
				"internal/cmd/renumber",
				"internal/cmd/compact",
				"internal/cmd/remap",
				"internal/cmd/migrate",
				"internal/cmd/board",
			}
			for _, rel in expectedDirs do
				t.assert(fs.isDir(`{goDir}/{rel}`), `missing Go package z-nile/go/{rel}`)
			end

			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = goDir, env = env })
			t.assert(fmtRes.ok, `gofmt failed: {fmtRes.stderr}`)
			t.expect(trim(fmtRes.stdout)).toBe("")

			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = goDir, env = env })
			t.assert(vetRes.ok, `go vet ./... failed:\n{vetRes.stdout}\n{vetRes.stderr}`)

			local watchRes = process.exec(
				"go",
				{ "test", "-count=1", "-run", "TestLiveSpecsWatchEveryGoSource", "./cmd/znlive" },
				{ cwd = goDir, env = env }
			)
			t.assert(
				watchRes.ok,
				`TestLiveSpecsWatchEveryGoSource failed:\n{watchRes.stdout}\n{watchRes.stderr}`
			)

			local scratchGo = `{base}/go`
			local cpRes = process.exec("cp", { "-R", goDir, scratchGo })
			t.assert(cpRes.ok, `cp z-nile/go failed: {cpRes.stderr}`)
			fs.writeFile(
				`{scratchGo}/internal/cmd/idutil/c0554_hygiene_acceptance_test.go`,
				HYGIENE_ACCEPTANCE_GO
			)
			env.C0554_GO_DIR = goDir
			local astRes = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"TestC0554GoHygieneAndDocComments",
				"./internal/cmd/idutil",
			}, { cwd = scratchGo, env = env })
			t.assert(astRes.ok, `Wave B4 Go hygiene AST check failed:\n{astRes.stdout}\n{astRes.stderr}`)
		end
	)
end)
