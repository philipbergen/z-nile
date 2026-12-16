--!strict
-- f0615 AC4: z-nile/go passes gofmt, go vet, sigguard, stdlib-only go.mod, and exported doc-comment
-- checks on internal/goaffected, internal/gobudget and gittest's template.go, and zz-test / zz-arch document Go
-- reverse-dependency affected selection and the 12-second gobudget budget.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/f0615-hygiene.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/f0615-hygiene`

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

local DOC_CHECK_GO = [==[
package doccheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestF0615HygieneAndDocComments(t *testing.T) {
	goRoot := os.Getenv("F0615_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing F0615_GO_DIR")
	}
	modBytes, err := os.ReadFile(filepath.Join(goRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	reqRe := regexp.MustCompile(`^require([ \t(]|$)`)
	for _, line := range strings.Split(string(modBytes), "\n") {
		if reqRe.MatchString(strings.TrimSpace(line)) {
			t.Fatalf("go.mod gained external dependency: %q", strings.TrimSpace(line))
		}
	}

	fset := token.NewFileSet()
	checked := 0
	for _, relDir := range []string{"internal/goaffected", "cmd/goaffected", "internal/gobudget", "cmd/gobudget", "internal/gittest"} {
		dir := filepath.Join(goRoot, relDir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", relDir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			if relDir == "internal/gittest" && e.Name() != "template.go" {
				continue // only the file f0615 adds to gittest
			}
			full := filepath.Join(dir, e.Name())
			file, err := parser.ParseFile(fset, full, nil, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse %s: %v", full, err)
			}
			for _, imp := range file.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				if p == "C" {
					t.Errorf("%s uses CGO", full)
				}
				if strings.Contains(strings.Split(p, "/")[0], ".") && !strings.HasPrefix(p, "znile/") {
					t.Errorf("%s imports non-stdlib %q", full, p)
				}
			}
			if strings.HasSuffix(e.Name(), "_test.go") || strings.HasPrefix(relDir, "cmd/") {
				continue
			}
			checked++
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if ast.IsExported(d.Name.Name) && (d.Doc == nil || strings.TrimSpace(d.Doc.Text()) == "") {
						t.Errorf("%s: exported func %s lacks doc comment", e.Name(), d.Name.Name)
					}
				case *ast.GenDecl:
					declDoc := d.Doc != nil && strings.TrimSpace(d.Doc.Text()) != ""
					for _, spec := range d.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							specDoc := s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != ""
							if ast.IsExported(s.Name.Name) && !declDoc && !specDoc {
								t.Errorf("%s: exported type %s lacks doc comment", e.Name(), s.Name.Name)
							}
						case *ast.ValueSpec:
							specDoc := s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != ""
							for _, id := range s.Names {
								if ast.IsExported(id.Name) && !declDoc && !specDoc {
									t.Errorf("%s: exported value %s lacks doc comment", e.Name(), id.Name)
								}
							}
						}
					}
				}
			}
		}
	}
	if checked < 3 {
		t.Fatalf("expected non-test Go files in internal/goaffected, internal/gobudget and internal/gittest/template.go, found %d", checked)
	}
}
]==]

return t.spec("f0615 AC4: Go hygiene, doc comments, and skill docs", function(it)
	it(
		"z-nile/go passes gofmt, go vet, sigguard, stdlib-only go.mod, and exported doc comments on internal/goaffected, cmd/goaffected, internal/gobudget, cmd/gobudget and gittest's template.go; zz-test documents Go reverse-dependency affected selection and the 12-second gobudget budget; zz-arch names the four new package paths",
		function()
			t.assert(
				fs.isFile(`{TOP}/z-nile/go/internal/goaffected/goaffected.go`),
				"missing z-nile/go/internal/goaffected/goaffected.go"
			)

			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			local env = goEnv(BASE)
			local goDir = `{TOP}/z-nile/go`

			-- 1. gofmt -l . empty
			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = goDir, env = env })
			t.assert(fmtRes.ok, `gofmt failed: {fmtRes.stderr}`)
			t.expect(trim(fmtRes.stdout)).toBe("")

			-- 2. go vet ./... clean
			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = goDir, env = env })
			t.assert(vetRes.ok, `go vet failed:\n{vetRes.stdout}\n{vetRes.stderr}`)

			-- 3. sigguard clean
			local sigRes = process.exec("go", { "run", "./cmd/sigguard", "." }, { cwd = goDir, env = env })
			t.assert(sigRes.ok, `sigguard failed:\n{sigRes.stdout}\n{sigRes.stderr}`)

			-- 4. stdlib-only + exported doc comments on internal/goaffected
			local checkMod = `{BASE}/doccheck`
			fs.writeDir(checkMod)
			fs.writeFile(`{checkMod}/go.mod`, "module f0615doc\n\ngo 1.24.0\n")
			fs.writeFile(`{checkMod}/doc_test.go`, DOC_CHECK_GO)
			env.F0615_GO_DIR = goDir
			local docRes = process.exec(
				"go",
				{ "test", "-count=1", "-v", "-run", "^TestF0615HygieneAndDocComments$", "." },
				{ cwd = checkMod, env = env }
			)
			t.assert(docRes.ok, `doc-comment/hygiene check failed:\n{docRes.stdout}\n{docRes.stderr}`)

			-- 5. Skill docs updated (zz-test and zz-arch)
			local zzTest = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			t.assert(has(zzTest, "goaffected"), "zz-test SKILL.md does not document cmd/goaffected")
			t.assert(has(zzTest, "go list -deps"), "zz-test SKILL.md does not mention go list -deps")
			t.assert(has(zzTest, "cmd/gobudget"), "zz-test SKILL.md does not document cmd/gobudget")
			t.assert(
				has(zzTest, "12 seconds"),
				"zz-test SKILL.md does not state the 12 seconds Go suite budget"
			)
			t.assert(
				has(zzTest, "gittest.Template"),
				"zz-test SKILL.md does not name gittest.Template among the levers"
			)
			t.assert(
				has(zzTest, "// serial:"),
				"zz-test SKILL.md does not document the `// serial: <reason>` rule"
			)

			local zzArch = fs.readFile(`{TOP}/z-nile/skills/zz-arch/SKILL.md`)
			t.assert(has(zzArch, "cmd/goaffected"), "zz-arch SKILL.md does not mention cmd/goaffected")
			t.assert(
				has(zzArch, "internal/goaffected"),
				"zz-arch SKILL.md does not mention internal/goaffected"
			)
			t.assert(has(zzArch, "cmd/gobudget"), "zz-arch SKILL.md does not mention cmd/gobudget")
			t.assert(has(zzArch, "internal/gobudget"), "zz-arch SKILL.md does not mention internal/gobudget")
		end
	)
end)
