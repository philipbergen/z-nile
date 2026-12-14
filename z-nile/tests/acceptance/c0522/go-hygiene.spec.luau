--!strict
-- c0522 AC6: z-nile/go Wave B packages stay stdlib-only (no require, no CGO), pass gofmt -l,
-- go vet ./..., AST exported-identifier doc-comment checks (zz-arch Rule 2), and
-- TestLiveSpecsWatchEveryGoSource (./cmd/znlive).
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
package stateutil_test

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

func TestC0522GoHygieneAndDocComments(t *testing.T) {
	goRoot := os.Getenv("C0522_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing C0522_GO_DIR")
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
		"internal/gitx",
		"internal/projects",
		"internal/publish",
		"internal/cmd/guardutil",
		"internal/cmd/audit",
		"internal/cmd/checkdesign",
		"internal/cmd/model",
		"internal/cmd/stateutil",
		"internal/cmd/newcmd",
		"internal/cmd/status",
		"internal/cmd/closecmd",
		"internal/cmd/fold",
		"internal/cmd/unfold",
		"internal/cmd/recombine",
		"internal/cmd/release",
		"internal/cmd/guess",
		"internal/cmd/rework",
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
				t.Errorf("%s: parse error: %v", relPath, err)
				return nil
			}
			checkedFiles++
			for _, imp := range file.Imports {
				unq, uerr := strconv.Unquote(imp.Path.Value)
				if uerr != nil {
					continue
				}
				if unq == "C" {
					t.Errorf("%s: CGO import \"C\" is forbidden", relPath)
				}
				if !strings.HasPrefix(unq, "znile/") && strings.Contains(unq, ".") {
					t.Errorf("%s: external import %q is forbidden (stdlib only)", relPath, unq)
				}
			}
			if strings.HasSuffix(d.Name(), "_test.go") || relDir == "cmd/zn" {
				return nil
			}
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Name.IsExported() && (d.Doc == nil || strings.TrimSpace(d.Doc.Text()) == "") {
						t.Errorf("%s:%d: exported func %s lacks doc comment", relPath, fset.Position(d.Pos()).Line, d.Name.Name)
					}
				case *ast.GenDecl:
					groupDoc := d.Doc != nil && strings.TrimSpace(d.Doc.Text()) != ""
					for _, spec := range d.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							specDoc := s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != ""
							if s.Name.IsExported() && !specDoc && !groupDoc {
								t.Errorf("%s:%d: exported type %s lacks doc comment", relPath, fset.Position(s.Pos()).Line, s.Name.Name)
							}
						case *ast.ValueSpec:
							specDoc := s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != ""
							for _, ident := range s.Names {
								if ident.IsExported() && !specDoc && !groupDoc {
									t.Errorf("%s:%d: exported value %s lacks doc comment", relPath, fset.Position(ident.Pos()).Line, ident.Name)
								}
							}
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("walk %s: %v", relDir, err)
		}
	}
	if checkedFiles < 15 {
		t.Fatalf("expected at least 15 Wave B Go files, found %d", checkedFiles)
	}
}
]==]

return t.spec("c0522 AC6: Wave B Go hygiene, stdlib-only, doc comments, and live-spec watch", function(it)
	it(
		"z-nile/go Wave B packages pass gofmt, go vet, stdlib-only/no-CGO, exported-doc-comment, and live-spec watch checks",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0522-go-hygiene`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. gofmt -l .
			local fmt = process.exec("gofmt", { "-l", "." }, { cwd = goDir, env = env })
			t.expect(fmt.ok).toBe(true)
			t.expect(trim(fmt.stdout)).toBe("")

			-- 2. go vet ./...
			local vet = process.exec("go", { "vet", "./..." }, { cwd = goDir, env = env })
			t.expect(vet.ok).toBe(true)

			-- 3. AST hygiene & exported doc-comment check via scratch package copy
			local pkgCopy = `{base}/hygiene-pkg`
			fs.writeDir(pkgCopy)
			fs.writeFile(`{pkgCopy}/go.mod`, "module hygiene\n\ngo 1.24\n")
			fs.writeFile(`{pkgCopy}/hygiene_test.go`, HYGIENE_ACCEPTANCE_GO)
			local hEnv = table.clone(env)
			hEnv.C0522_GO_DIR = goDir
			local astRes = process.exec("go", { "test", "-count=1", "." }, { cwd = pkgCopy, env = hEnv })
			t.expect(astRes.ok).toBe(true)

			-- 4. TestLiveSpecsWatchEveryGoSource
			local watchRes = process.exec(
				"go",
				{ "test", "-count=1", "-run", "TestLiveSpecsWatchEveryGoSource", "./cmd/znlive" },
				{ cwd = goDir, env = env }
			)
			t.expect(watchRes.ok).toBe(true)
		end
	)
end)
