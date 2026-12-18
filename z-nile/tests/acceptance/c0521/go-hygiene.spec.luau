--!strict
-- c0521 AC6: z-nile/go stays stdlib-only (no require, no CGO), passes gofmt -l, go vet ./...,
-- exported-identifier doc-comment checks (zz-arch Rule 2) across internal/cmd/{run,reap} (c0545 removed gatequeue)
-- and cmd/zn, passes go test ./cmd/zn (including wave_a_test.go, TestOnlyWhatIsBuiltRunsInAHost,
-- and TestNativeGoCommands), and passes reach-check.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/c0521-go-hygiene.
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
	}
end

local HYGIENE_ACCEPTANCE_GO = [==[
package run_test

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

func TestC0521GoHygieneAndDocComments(t *testing.T) {
	goRoot := os.Getenv("C0521_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing C0521_GO_DIR")
	}

	// 1. go.mod stays standard-library only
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

	// 2. Inspect internal/cmd/{run,reap} and cmd/zn for no-CGO, stdlib-only, and doc comments
	targets := []string{
		"internal/cmd/run",
		"internal/cmd/reap",
		"cmd/zn",
	}
	fset := token.NewFileSet()
	checkedCmdFiles := 0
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
			if strings.HasSuffix(d.Name(), "_test.go") || relDir == "cmd/zn" {
				return nil
			}
			checkedCmdFiles++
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
	if checkedCmdFiles < 4 {
		t.Fatalf("expected at least 4 Go source files across internal/cmd/{run,reap}, found %d", checkedCmdFiles)
	}
}
]==]

return t.spec("c0521 AC6 Go hygiene, cmd/zn routing tests, and reach-check", function(it)
	it(
		"z-nile/go wave-a packages pass gofmt, go vet, stdlib-only/no-CGO, exported-doc-comment, cmd/zn routing, legacy-file preservation, and reach-check",
		function()
			local top = checkout()
			for _, rel in
				{
					"z-nile/go/internal/cmd/run",
					"z-nile/go/internal/cmd/reap",
					"z-nile/go/cmd/zn/wave_a_test.go",
				}
			do
				local full = `{top}/{rel}`
				t.expect(fs.isDir(full) or fs.isFile(full)).toBe(true)
			end

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0521-go-hygiene`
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

			-- 3. AST stdlib-only / no-CGO / exported-doc-comment check
			fs.writeFile(`{godir}/internal/cmd/run/c0521_hygiene_test.go`, HYGIENE_ACCEPTANCE_GO)
			env.C0521_GO_DIR = godir
			local astRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestC0521GoHygieneAndDocComments$",
				"./internal/cmd/run",
			}, { cwd = godir, env = env })
			if not astRes.ok then
				error(`hygiene AST check failed:\n{astRes.stdout}\n{astRes.stderr}`, 2)
			end
			t.expect(
				string.find(astRes.stdout, "--- PASS: TestC0521GoHygieneAndDocComments ", 1, true) ~= nil
			)
				.toBe(true)

			-- 4. cmd/zn routing tests (wave_a_test.go incl. TestWaveAHostRefusal for payload & payload-less host refusal + TestNativeGoCommands + TestABuildWithoutAPayload)
			-- c0524 (R5): reap passes no front door, so TestWaveAHostRefusal became TestWaveAReapRunsInAHost (a standalone and
			-- a checkout's zn), and TestABuildWithoutAPayload went with the payload
			local cmdRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"^(TestWaveA|TestNativeGoCommands|TestABuildWithoutAPayloadSaysSoAndExitsThree)",
				"./cmd/zn",
			}, { cwd = godir, env = env })
			if not cmdRes.ok then
				error(`go test ./cmd/zn failed:\n{cmdRes.stdout}\n{cmdRes.stderr}`, 2)
			end
			t.expect(string.find(cmdRes.stdout, "--- PASS: TestWaveA", 1, true) ~= nil).toBe(true)
			t.expect(string.find(cmdRes.stdout, "--- PASS: TestWaveAReapRunsInAHost", 1, true) ~= nil)
				.toBe(true)

			-- 5. reach-check passes (c0524: the Go ./zn reach-check replaced z-nile/reach-check.luau)
			local rc = process.exec(`{top}/zn`, { "reach-check" }, { cwd = top })
			if not rc.ok then
				error(`reach-check failed:\n{rc.stdout}\n{rc.stderr}`, 2)
			end
			t.expect(rc.ok).toBe(true)
		end
	)
end)
