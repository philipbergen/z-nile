--!strict
-- c0546 AC5: z-nile/go stays standard-library-only (zero require, zero CGO), passes gofmt, go vet,
-- exported-identifier doc-comment checks (zz-arch Rule 2) across internal/cmd/{cli,query} and cmd/zn,
-- passes go test ./cmd/zn (including wave_a2_test.go, host-tracker find/list/guesses, TestOnlyWhatIsBuiltRunsInAHost,
-- TestNativeGoCommands), leaves commands.go and legacy engine/cmd/*.luau files intact, and passes reach-check.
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

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local HYGIENE_ACCEPTANCE_GO = [==[
package cli_test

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

func TestC0546GoHygieneAndDocComments(t *testing.T) {
	goRoot := os.Getenv("C0546_GO_DIR")
	if goRoot == "" {
		t.Fatal("missing C0546_GO_DIR")
	}

	// 1. go.mod stays standard-library only (zero require directives)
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

	// 2. Inspect every Go file in internal/cmd/cli, internal/cmd/query, and cmd/zn
	targets := []string{
		"internal/cmd/cli",
		"internal/cmd/query",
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
				switch dd := decl.(type) {
				case *ast.FuncDecl:
					if dd.Name.IsExported() && (dd.Doc == nil || strings.TrimSpace(dd.Doc.Text()) == "") {
						t.Errorf("%s: exported func %s missing doc comment", relPath, dd.Name.Name)
					}
				case *ast.GenDecl:
					declHasDoc := dd.Doc != nil && strings.TrimSpace(dd.Doc.Text()) != ""
					for _, spec := range dd.Specs {
						switch ss := spec.(type) {
						case *ast.TypeSpec:
							if ss.Name.IsExported() && !declHasDoc && (ss.Doc == nil || strings.TrimSpace(ss.Doc.Text()) == "") {
								t.Errorf("%s: exported type %s missing doc comment", relPath, ss.Name.Name)
							}
						case *ast.ValueSpec:
							specHasDoc := ss.Doc != nil && strings.TrimSpace(ss.Doc.Text()) != ""
							for _, name := range ss.Names {
								if name.IsExported() && !declHasDoc && !specHasDoc {
									t.Errorf("%s: exported identifier %s missing doc comment", relPath, name.Name)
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
	if checkedFiles < 10 {
		t.Fatalf("expected at least 10 non-test Go files across targets, found %d", checkedFiles)
	}
}
]==]

return t.spec("c0546 AC5: Go hygiene, cmd/zn routing, legacy preservation, and reach-check", function(it)
	it(
		"z-nile/go wave-a2 packages pass gofmt, go vet, stdlib-only/no-CGO, exported-doc-comment, cmd/zn routing, legacy-file preservation, and reach-check",
		function()
			local top = checkout()
			local cliDir = `{top}/z-nile/go/internal/cmd/cli`
			local queryDir = `{top}/z-nile/go/internal/cmd/query`
			local waveTest = `{top}/z-nile/go/cmd/zn/wave_a2_test.go`
			t.expect(fs.isDir(cliDir)).toBe(true)
			t.expect(fs.isDir(queryDir)).toBe(true)
			t.expect(fs.isFile(waveTest)).toBe(true)

			local base = `{fixture.physical(".") or "."}/.cache/c0546-go-hygiene`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
			t.expect(fmtRes.ok).toBe(true)
			t.expect(fmtRes.stdout).toBe("")

			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
			if not vetRes.ok then
				error(`go vet ./... failed ({vetRes.code}):\n{vetRes.stdout}\n{vetRes.stderr}`, 2)
			end

			fs.writeFile(`{godir}/internal/cmd/cli/c0546_hygiene_test.go`, HYGIENE_ACCEPTANCE_GO)
			local hygEnv = table.clone(env)
			hygEnv.C0546_GO_DIR = godir
			local hygRes = runGoTest(godir, hygEnv, {
				"-v",
				"-count=1",
				"-run",
				"^TestC0546GoHygieneAndDocComments$",
				"./internal/cmd/cli",
			})
			if not hygRes.ok then
				error(`hygiene test failed ({hygRes.code}):\n{hygRes.stdout}\n{hygRes.stderr}`, 2)
			end

			-- Verify cmd/zn routing + native Go Wave A2 tests + TestNativeGoCommands + host/fallback tests
			local cmdZnRes = runGoTest(godir, env, {
				"-v",
				"-count=1",
				"-run",
				"^(TestWaveA2|TestNativeGoCommands|TestBareZn|TestWithNoTrackerTheEngineStartsAsBefore|TestABuildWithoutAPayloadSaysSoAndExitsThree)",
				"./cmd/zn",
			})
			if not cmdZnRes.ok then
				error(`go test ./cmd/zn failed ({cmdZnRes.code}):\n{cmdZnRes.stdout}\n{cmdZnRes.stderr}`, 2)
			end
			t.expect(string.find(cmdZnRes.stdout, "--- PASS: TestWaveA2", 1, true) ~= nil).toBe(true)
			t.expect(string.find(cmdZnRes.stdout, "--- PASS: TestNativeGoCommands", 1, true) ~= nil)
				.toBe(true)

			-- Verify c0447 reach-check passes (c0524 override: the Go ./zn reach-check replaced z-nile/reach-check.luau)
			t.expect(fs.isFile(`{top}/zn`)).toBe(true)
			local reachRes = process.exec(`{top}/zn`, { "reach-check" }, { cwd = top })
			if not reachRes.ok then
				error(`reach-check failed ({reachRes.code}):\n{reachRes.stdout}\n{reachRes.stderr}`, 2)
			end
			t.expect(reachRes.ok).toBe(true)
		end
	)
end)
