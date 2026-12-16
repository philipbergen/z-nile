--!strict
-- f0617 AC7: All new and touched Go packages pass gofmt -l, go vet ./..., stdlib-only / no-CGO /
-- exported-doc-comment AST checks, cmd/sigguard, and TestLiveSpecsWatchEveryGoSource; skill docs
-- document refs/zn/state/* and trackerindex.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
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

local HYGIENE_TEST_GO = [==[
package f0617hygiene_test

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

func TestF0617GoHygieneAndDocComments(t *testing.T) {
	goRoot := os.Getenv("F0617_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing F0617_GO_DIR")
	}

	modBytes, err := os.ReadFile(filepath.Join(goRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	reqRe := regexp.MustCompile("^req" + `uire([ \t(]|$)`)
	for _, line := range strings.Split(string(modBytes), "\n") {
		if reqRe.MatchString(strings.TrimSpace(line)) {
			t.Fatalf("go.mod gained external dependency: %q", line)
		}
	}

	targets := []string{
		"internal/statebus",
		"internal/trackerindex",
		"internal/live",
		"internal/wire",
		"internal/livecmd",
		"internal/web",
		"internal/publish",
	}
	fset := token.NewFileSet()
	checkedNew := 0
	for _, relDir := range targets {
		dir := filepath.Join(goRoot, relDir)
		if _, statErr := os.Stat(dir); statErr != nil {
			t.Fatalf("missing target package %s: %v", relDir, statErr)
		}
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
			if relDir == "internal/statebus" || relDir == "internal/trackerindex" {
				checkedNew++
			}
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
				if strings.HasPrefix(unq, "znile/internal/cmd/") {
					t.Errorf("%s: daemon/shared package must not import %q", relPath, unq)
				}
			}
			if strings.HasSuffix(d.Name(), "_test.go") {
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
	if checkedNew < 6 {
		t.Fatalf("expected at least 6 Go files across internal/statebus and internal/trackerindex, found %d", checkedNew)
	}
}
]==]

return t.spec("f0617 AC7: Go hygiene, sigguard, live watch coverage, and skill docs", function(it)
	it(
		"z-nile/go packages pass gofmt, go vet, stdlib/no-CGO/doc-comment AST checks, sigguard, live watch coverage, and skill docs pin refs/zn/state/*",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/f0617-go-hygiene`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. gofmt -l .
			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = goDir, env = env })
			t.expect(fmtRes.ok).toBe(true)
			t.expect(trim(fmtRes.stdout)).toBe("")

			-- 2. go vet ./...
			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = goDir, env = env })
			t.expect(vetRes.ok).toBe(true)

			-- 3. sigguard
			local sigRes = process.exec("go", { "run", "./cmd/sigguard", "." }, { cwd = goDir, env = env })
			t.expect(sigRes.ok).toBe(true)

			-- 4. AST hygiene & exported doc comments
			local pkgCopy = `{base}/hygiene-pkg`
			fs.writeDir(pkgCopy)
			fs.writeFile(`{pkgCopy}/go.mod`, "module f0617hygiene\n\ngo 1.24\n")
			fs.writeFile(`{pkgCopy}/hygiene_test.go`, HYGIENE_TEST_GO)
			local hEnv = table.clone(env)
			hEnv.F0617_GO_DIR = goDir
			local astRes = process.exec("go", { "test", "-count=1", "." }, { cwd = pkgCopy, env = hEnv })
			t.expect(astRes.ok).toBe(true)

			-- 5. TestLiveSpecsWatchEveryGoSource
			local watchRes = process.exec(
				"go",
				{ "test", "-count=1", "-run", "TestLiveSpecsWatchEveryGoSource", "./cmd/znlive" },
				{ cwd = goDir, env = env }
			)
			t.expect(watchRes.ok).toBe(true)

			-- 6. Skill docs document refs/zn/state/* and trackerindex
			local rulesDoc = fs.readFile(`{top}/z-nile/skills/zz-rules/SKILL.md`)
			local archDoc = fs.readFile(`{top}/z-nile/skills/zz-arch/SKILL.md`)
			local designDoc = fs.readFile(`{top}/z-nile/skills/z-design/SKILL.md`)
			t.expect(has(rulesDoc, "refs/zn/state/")).toBe(true)
			t.expect(has(archDoc, "internal/statebus")).toBe(true)
			t.expect(has(archDoc, "internal/trackerindex")).toBe(true)
			t.expect(has(designDoc, "refs/zn/state/status")).toBe(true)
		end
	)
end)
