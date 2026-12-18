--!strict
-- d0653 AC1 & AC2: z-nile/go/internal/cmd/skills/renamed.go defines the 11 c0115 RenamedSkills
-- entries and MoveMark natively in Go without reading retired Luau files, and stateutil's
-- TestInProcessLiveDirRefusesDefaultUnderFence pins its assertions while isolating ZN_LIVE_ROOT.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0653-skills-live-root.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local RENAMED_CONTRACT_GO = [==[
package skills

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestRenamedSkillsContractNative(t *testing.T) {
	renamedPath := os.Getenv("D0653_RENAMED_GO")
	if renamedPath == "" {
		t.Fatal("D0653_RENAMED_GO must be set")
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, renamedPath, nil, 0)
	if err != nil {
		t.Fatalf("parse renamed.go: %v", err)
	}
	if len(file.Imports) != 0 {
		t.Fatalf("renamed.go has %d imports, want 0", len(file.Imports))
	}
	retiredFile := "skills." + "luau"
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.Ident:
			if node.Name == "findSkillsLuau" {
				t.Errorf("renamed.go must not reference findSkillsLuau")
			}
		case *ast.BasicLit:
			if strings.Contains(node.Value, retiredFile) {
				t.Errorf("renamed.go must not reference %s in literal %s", retiredFile, node.Value)
			}
		}
		return true
	})

	want := map[string]string{
		"make-issue":   "z-ticket",
		"ticket-prep":  "z-design",
		"ready-raft":   "z-ready",
		"launch-raft":  "z-run",
		"execute-raft": "zz-execute",
		"stop-raft":    "z-stop",
		"review":       "zz-review",
		"tracker":      "zz-rules",
		"metrics":      "zz-stats",
		"testing":      "zz-test",
		"architecture": "zz-arch",
	}
	if len(RenamedSkills) != len(want) {
		t.Fatalf("len(RenamedSkills) = %d, want %d", len(RenamedSkills), len(want))
	}
	for k, v := range want {
		if got := RenamedSkills[k]; got != v {
			t.Fatalf("RenamedSkills[%q] = %q, want %q", k, got, v)
		}
	}
	if got := MoveMark(); got != ".claude/skills/testing/SKILL.md" {
		t.Fatalf("MoveMark() = %q, want .claude/skills/testing/SKILL.md", got)
	}
}
]==]

local LIVE_CONTRACT_GO = [==[
package stateutil

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func formatFuncBody(t *testing.T, f *ast.File, name string) string {
	t.Helper()
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != name {
			continue
		}
		var buf bytes.Buffer
		if err := format.Node(&buf, token.NewFileSet(), fn.Body); err != nil {
			t.Fatalf("format %s: %v", name, err)
		}
		return buf.String()
	}
	t.Fatalf("function %s not found", name)
	return ""
}

func TestLiveEmitterLiveRootIsolationContract(t *testing.T) {
	if os.Getenv("ZN_LIVE_ROOT") == "" {
		t.Fatal("contract test requires foreign ZN_LIVE_ROOT in env")
	}

	fenceSpecs := "PICKMAN_" + "FENCE_SPECS=1"
	testFence := "PICKMAN_TEST_" + "FENCE=1"

	wantTemplate := `package stateutil
func TestInProcessLiveDirRefusesDefaultUnderFence(t *testing.T) {
	t.Setenv("ZN_LIVE_ROOT", "")
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"@@FENCE_SPECS@@", "@@TEST_FENCE@@", "ZN_BOUNDED_DEADLINE=99"} {
		if _, _, err := ResolveInProcessLiveDir(repo, []string{marker}); err == nil || !strings.Contains(err.Error(), "refusing default live state directory") {
			t.Fatalf("%s: default dir not refused: %v", marker, err)
		}
	}
	named := filepath.Join(t.TempDir(), "live")
	dir, isNamed, err := ResolveInProcessLiveDir(repo, []string{"@@FENCE_SPECS@@", "ZN_LIVE_DIR=" + named})
	if err != nil || !isNamed || dir == "" {
		t.Fatalf("a named ZN_LIVE_DIR under the fence: %q %v %v", dir, isNamed, err)
	}
	if _, _, err := ResolveInProcessLiveDir(repo, []string{"@@FENCE_SPECS@@", "ZN_LIVE_ALLOW_DEFAULT=1"}); err != nil {
		t.Fatalf("ZN_LIVE_ALLOW_DEFAULT=1 must allow the default dir: %v", err)
	}
	if _, _, err := ResolveInProcessLiveDir(repo, []string{"ZN_LIVE_DIR=relative/live"}); err == nil {
		t.Fatal("a relative ZN_LIVE_DIR must be refused")
	}
}
`
	wantSrc := strings.ReplaceAll(wantTemplate, "@@FENCE_SPECS@@", fenceSpecs)
	wantSrc = strings.ReplaceAll(wantSrc, "@@TEST_FENCE@@", testFence)

	wantFile, err := parser.ParseFile(token.NewFileSet(), "want.go", wantSrc, 0)
	if err != nil {
		t.Fatalf("parse want template: %v", err)
	}
	gotFile, err := parser.ParseFile(token.NewFileSet(), "liveemitter_test.go", nil, 0)
	if err != nil {
		t.Fatalf("parse liveemitter_test.go: %v", err)
	}
	wantBody := formatFuncBody(t, wantFile, "TestInProcessLiveDirRefusesDefaultUnderFence")
	gotBody := formatFuncBody(t, gotFile, "TestInProcessLiveDirRefusesDefaultUnderFence")
	if gotBody != wantBody {
		t.Fatalf("TestInProcessLiveDirRefusesDefaultUnderFence body mismatch:\n--- got ---\n%s\n--- want ---\n%s", gotBody, wantBody)
	}

	// Directly exercise ResolveInProcessLiveDir across all four cases with ZN_LIVE_ROOT cleared.
	t.Setenv("ZN_LIVE_ROOT", "")
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{fenceSpecs, testFence, "ZN_BOUNDED_DEADLINE=99"} {
		if _, _, err := ResolveInProcessLiveDir(repo, []string{marker}); err == nil || !strings.Contains(err.Error(), "refusing default live state directory") {
			t.Fatalf("%s: default dir not refused: %v", marker, err)
		}
	}
	named := filepath.Join(t.TempDir(), "live")
	dir, isNamed, err := ResolveInProcessLiveDir(repo, []string{fenceSpecs, "ZN_LIVE_DIR=" + named})
	if err != nil || !isNamed || dir == "" {
		t.Fatalf("a named ZN_LIVE_DIR under the fence: %q %v %v", dir, isNamed, err)
	}
	if _, _, err := ResolveInProcessLiveDir(repo, []string{fenceSpecs, "ZN_LIVE_ALLOW_DEFAULT=1"}); err != nil {
		t.Fatalf("ZN_LIVE_ALLOW_DEFAULT=1 must allow the default dir: %v", err)
	}
	if _, _, err := ResolveInProcessLiveDir(repo, []string{"ZN_LIVE_DIR=relative/live"}); err == nil {
		t.Fatal("a relative ZN_LIVE_DIR must be refused")
	}
}
]==]

local function goEnv(base: string, sharedCache: string, extra: { [string]: string }?): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	if not fs.isDir(home) then
		fs.writeDir(home)
	end
	if not fs.isDir(tmp) then
		fs.writeDir(tmp)
	end
	local env: { [string]: string } = {
		HOME = home,
		TMPDIR = process.env.TMPDIR or tmp,
		GOTMPDIR = tmp,
		GOCACHE = sharedCache,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	return env
end

local function freshBase(sub: string): (string, string, string)
	local home = fixture.physical(".") :: string
	local root = `{home}/.cache/d0653-skills-live-root`
	if not fs.isDir(root) then
		fs.writeDir(root)
	end
	local sharedCache = `{root}/go-build`
	local base = `{root}/{sub}`
	if fs.isDir(base) then
		fs.removeDir(base)
	end
	fs.writeDir(base)
	local godir = `{base}/go`
	t.expect(process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir }).ok).toBe(true)
	return base, godir, sharedCache
end

return t.spec("d0653: native Go c0115 skill rename table and stateutil ZN_LIVE_ROOT isolation", function(it)
	it(
		"skills/renamed.go defines all 11 c0115 RenamedSkills and MoveMark natively in Go without reading deleted Luau",
		function()
			local base, godir, sharedCache = freshBase("ac1")
			fs.writeFile(`{godir}/internal/cmd/skills/renamed_contract_test.go`, RENAMED_CONTRACT_GO)

			local bin = `{base}/skills.test`
			local build = process.exec("go", {
				"test",
				"-c",
				"-trimpath",
				"-o",
				bin,
				"./internal/cmd/skills",
			}, {
				cwd = godir,
				env = goEnv(base, sharedCache),
			})
			if not build.ok then
				error(`Go skills test binary build failed:\n{build.stdout}\n{build.stderr}`, 2)
			end

			local emptyDir = `{base}/empty`
			fs.writeDir(emptyDir)
			local res = process.exec("bash", {
				"-c",
				'source "$1" && pickman_signal_jail -- "$2" -test.v -test.run "^(TestRenameBlockLoads|TestRenamedSkillsContractNative)$"',
				"_",
				`{TOP}/z-nile/lib/fence.sh`,
				bin,
			}, {
				cwd = emptyDir,
				env = goEnv(base, sharedCache, {
					D0653_RENAMED_GO = `{godir}/internal/cmd/skills/renamed.go`,
				}),
			})
			if not res.ok then
				error(`Go skills rename contract failed:\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(has(res.stdout, "--- PASS: TestRenameBlockLoads ")).toBe(true)
			t.expect(has(res.stdout, "--- PASS: TestRenamedSkillsContractNative ")).toBe(true)
		end
	)

	it(
		"stateutil TestInProcessLiveDirRefusesDefaultUnderFence pins its assertions and isolates ZN_LIVE_ROOT",
		function()
			local base, godir, sharedCache = freshBase("ac2")
			fs.writeFile(`{godir}/internal/cmd/stateutil/liveemitter_contract_test.go`, LIVE_CONTRACT_GO)

			local foreignLiveRoot = `{base}/foreign-live-root`
			fs.writeDir(foreignLiveRoot)
			local res = process.exec("bash", {
				"-c",
				'source "$1" && pickman_signal_jail -- env ZN_LIVE_ROOT="$2" go test -v -count=1 -run "^(TestInProcessLiveDirRefusesDefaultUnderFence|TestLiveEmitterLiveRootIsolationContract)$" ./internal/cmd/stateutil',
				"_",
				`{TOP}/z-nile/lib/fence.sh`,
				foreignLiveRoot,
			}, {
				cwd = godir,
				env = goEnv(base, sharedCache),
			})
			if not res.ok then
				error(`Go stateutil ZN_LIVE_ROOT isolation contract failed:\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(has(res.stdout, "--- PASS: TestInProcessLiveDirRefusesDefaultUnderFence ")).toBe(true)
			t.expect(has(res.stdout, "--- PASS: TestLiveEmitterLiveRootIsolationContract ")).toBe(true)
		end
	)
end)
