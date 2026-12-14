--!strict
-- c0555 AC6: Wave D1 Go packages stay stdlib-only (no require, no CGO), pass gofmt -l,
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
package watchmap_test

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

func TestC0555GoHygieneAndDocComments(t *testing.T) {
	goRoot := os.Getenv("C0555_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing C0555_GO_DIR")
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
		"internal/watchmap",
		"internal/boundcmd",
		"internal/modelstep",
		"internal/cmd/work",
		"internal/cmd/idea",
		"internal/cmd/watchcmd",
		"internal/cmd/affected",
		"internal/cmd/roots",
		"internal/cmd/guardbash",
		"internal/cmd/watchcheck",
		"internal/cmd/preflight",
		"internal/cmd/reachcheck",
		"internal/cmd/vacuousexempt",
		"internal/cmd/specs",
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

			checkDoc := func(name string, doc *ast.CommentGroup, pos token.Pos) {
				if !ast.IsExported(name) {
					return
				}
				if doc == nil || strings.TrimSpace(doc.Text()) == "" {
					p := fset.Position(pos)
					t.Errorf("%s:%d: exported %s lacks a doc comment", relPath, p.Line, name)
				}
			}
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					checkDoc(d.Name.Name, d.Doc, d.Pos())
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							doc := s.Doc
							if doc == nil && len(d.Specs) == 1 {
								doc = d.Doc
							}
							checkDoc(s.Name.Name, doc, s.Pos())
						case *ast.ValueSpec:
							doc := s.Doc
							if doc == nil && len(d.Specs) == 1 {
								doc = d.Doc
							}
							for _, ident := range s.Names {
								checkDoc(ident.Name, doc, ident.Pos())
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
	if checkedFiles < 14 {
		t.Fatalf("expected >=14 non-test Wave D1 Go files checked, got %d", checkedFiles)
	}
}
]==]

return t.spec("c0555 AC6: Wave D1 Go hygiene and doc comments", function(it)
	it(
		"Wave D1 Go packages pass gofmt, go vet, stdlib-only/no-CGO, exported-doc-comment, and TestLiveSpecsWatchEveryGoSource checks",
		function()
			local here = checkout()
			local base = `{fixture.physical(".")}/.cache/c0555-hygiene`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			-- Run gofmt -l across all Go files in z-nile/go.
			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir })
			t.expect(fmtRes.ok).toBe(true)
			t.expect(trim(fmtRes.stdout)).toBe("")

			local env = goEnv(base)
			-- Run go vet ./... across z-nile/go.
			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
			if not vetRes.ok then
				error(`go vet ./... failed ({vetRes.code}):\n{vetRes.stdout}\n{vetRes.stderr}`, 0)
			end

			-- AST check: stdlib-only, no CGO, every exported identifier documented.
			t.expect(fs.isDir(`{godir}/internal/watchmap`)).toBe(true)
			fs.writeFile(`{godir}/internal/watchmap/c0555_hygiene_acceptance_test.go`, HYGIENE_ACCEPTANCE_GO)
			env.C0555_GO_DIR = godir
			local astRes = process.exec(
				"go",
				{ "test", "-count=1", "-run", "TestC0555GoHygieneAndDocComments", "./internal/watchmap" },
				{ cwd = godir, env = env }
			)
			if not astRes.ok then
				error(`AST hygiene test failed ({astRes.code}):\n{astRes.stdout}\n{astRes.stderr}`, 0)
			end

			-- Run TestLiveSpecsWatchEveryGoSource in the real z-nile/go (read-only test, writing caches under base).
			local watchRes = process.exec(
				"go",
				{ "test", "-count=1", "-run", "TestLiveSpecsWatchEveryGoSource", "./cmd/znlive" },
				{ cwd = `{here}/z-nile/go`, env = env }
			)
			if not watchRes.ok then
				error(
					`TestLiveSpecsWatchEveryGoSource failed ({watchRes.code}):\n{watchRes.stdout}\n{watchRes.stderr}`,
					0
				)
			end
		end
	)
end)
