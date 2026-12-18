--!strict
-- d0653 AC1: z-nile/go/internal/cmd/skills/renamed.go defines the 11 c0115 RenamedSkills
-- entries and MoveMark natively in Go without reading any retired Luau file.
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

local CONTRACT_GO = [==[
package skills

import (
	"os"
	"testing"
)

func TestRenamedSkillsContractNative(t *testing.T) {
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWd) })
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}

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

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = process.env.TMPDIR or tmp,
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

return t.spec("d0653 AC1: native Go c0115 skill rename table", function(it)
	it(
		"skills/renamed.go defines all 11 c0115 RenamedSkills and MoveMark natively in Go without reading deleted Luau",
		function()
			local renamedText = fs.readFile(`{TOP}/z-nile/go/internal/cmd/skills/renamed.go`)
			t.expect(has(renamedText, "findSkillsLuau")).toBe(false)
			t.expect(has(renamedText, "skills." .. "luau")).toBe(false)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/d0653-skills-live-root`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			t.expect(process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir }).ok).toBe(true)
			fs.writeFile(`{godir}/internal/cmd/skills/renamed_contract_test.go`, CONTRACT_GO)

			local res = process.exec("bash", {
				"-c",
				'source "$1" && pickman_signal_jail -- go test -v -count=1 -run "^(TestRenameBlockLoads|TestRenamedSkillsContractNative)$" ./internal/cmd/skills',
				"_",
				`{TOP}/z-nile/lib/fence.sh`,
			}, {
				cwd = godir,
				env = goEnv(base),
			})
			if not res.ok then
				error(`Go skills rename contract failed:\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(has(res.stdout, "--- PASS: TestRenameBlockLoads ")).toBe(true)
			t.expect(has(res.stdout, "--- PASS: TestRenamedSkillsContractNative ")).toBe(true)
		end
	)
end)
