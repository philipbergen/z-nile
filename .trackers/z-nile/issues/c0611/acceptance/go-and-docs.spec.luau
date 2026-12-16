--!strict
-- c0611 AC4: Go quality gates (gofmt, go vet, sigguard, stdlib-only go.mod, exported doc comments,
-- approval-guard, TestNativeGoCommands, and package tests), cachepaths update, restated docs/skills,
-- and narrowed promoted Overrides specs.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0611-quality`
local ACC_PREFIX = "z-nile/" .. "tests/" .. "acceptance/"

local function read(rel: string): string
	local p = `{TOP}/{rel}`
	t.assert(fs.isFile(p), `missing file: {rel}`)
	return fs.readFile(p)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function checkExportedDocs(relFiles: { string }): { string }
	local missing: { string } = {}
	for _, rel in relFiles do
		local lines = string.split(read(rel), "\n")
		for idx, line in lines do
			local name = string.match(line, "^func%s+([A-Z][A-Za-z0-9_]*)%(")
				or string.match(line, "^type%s+([A-Z][A-Za-z0-9_]*)%s+")
				or string.match(line, "^const%s+([A-Z][A-Za-z0-9_]*)%s*=")
				or string.match(line, "^var%s+([A-Z][A-Za-z0-9_]*)%s*=")
			if name then
				local prev = if idx > 1 then lines[idx - 1] else ""
				if string.sub(prev, 1, 2) ~= "//" then
					table.insert(missing, `{rel}:{idx} {name}`)
				end
			end
		end
	end
	return missing
end

return t.spec("c0611 AC4 Go quality gates, cachepaths, docs, and Overrides", function(it)
	it(
		"z-nile/go passes gofmt, go vet, sigguard, stdlib-only, doc-comment, approval-guard, native-command, and package unit tests",
		function()
			local goMod = read("z-nile/go/go.mod")
			t.expect(has(goMod, "module znile")).toBe(true)
			t.expect(string.match(goMod, "\nrequire%s") == nil).toBe(true)

			local checkedFiles = {
				"z-nile/go/internal/cmd/hook/hook.go",
				"z-nile/go/internal/cmd/hook/postedit.go",
				"z-nile/go/internal/cmd/hook/poststeps.go",
				"z-nile/go/internal/cmd/hook/sessionend.go",
				"z-nile/go/internal/host/gitplaces.go",
				"z-nile/go/internal/cmd/query/list.go",
			}
			t.expect(checkExportedDocs(checkedFiles)).toEqual({})

			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			local godir = `{BASE}/go`
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
			t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
			local home = `{BASE}/home`
			fs.writeDir(home)
			local env = {
				HOME = home,
				GOCACHE = `{BASE}/go-build`,
				GOPATH = `{BASE}/gopath`,
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				ZN_MEASURED = "1",
			}

			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
			t.assert(fmtRes.ok, `gofmt failed: {fmtRes.stderr}`)
			t.expect(fmtRes.stdout).toBe("")

			local vetRes = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
			t.assert(vetRes.ok, `go vet ./... failed ({vetRes.code}):\n{vetRes.stdout}\n{vetRes.stderr}`)

			local sigRes = process.exec("go", { "run", "./cmd/sigguard", "." }, { cwd = godir, env = env })
			t.assert(sigRes.ok, `sigguard failed ({sigRes.code}):\n{sigRes.stdout}\n{sigRes.stderr}`)

			local apprRes = process.exec(
				"go",
				{ "test", "-count=1", "-run", "^TestNoGoSourceRecordsAnApproval$", "./internal/web" },
				{ cwd = godir, env = env }
			)
			t.assert(
				apprRes.ok,
				`approval guard failed ({apprRes.code}):\n{apprRes.stdout}\n{apprRes.stderr}`
			)

			local cmdRes = process.exec(
				"go",
				{ "test", "-count=1", "-run", "^TestNativeGoCommands$", "./cmd/zn" },
				{ cwd = godir, env = env }
			)
			t.assert(
				cmdRes.ok,
				`TestNativeGoCommands failed ({cmdRes.code}):\n{cmdRes.stdout}\n{cmdRes.stderr}`
			)

			local pkgRes = process.exec("go", {
				"test",
				"-count=1",
				"./internal/cmd/hook",
				"./internal/cmd/query",
				"./internal/host",
				"./cmd/zn",
			}, { cwd = godir, env = env })
			t.assert(pkgRes.ok, `package tests failed ({pkgRes.code}):\n{pkgRes.stdout}\n{pkgRes.stderr}`)
		end
	)

	it(
		"cachepaths, cmd/zn usage, skills, and narrowed Overrides specs reflect Go hook routing cleanly",
		function()
			local cpText = read("z-nile/tests/lib/cachepaths.luau")
			t.expect(has(cpText, '["scripts/hooks/post-steps.sh"]')).toBe(false)
			t.expect(has(cpText, "z-nile/go/internal/cmd/hook/poststeps.go")).toBe(true)

			local cmdMain = read("z-nile/go/cmd/zn/main.go")
			t.expect(has(cmdMain, "hook <pre-bash|post-edit|post-steps|session-end>")).toBe(true)

			local rules = read("z-nile/skills/zz-rules/SKILL.md")
			local worktreesSec = string.match(rules, "(## Worktrees.-## Lifecycle)") or ""
			t.expect(has(worktreesSec, "`hook`")).toBe(true)
			local otherSec = string.match(rules, "(## Other commands.-## Dispatch)") or ""
			t.expect(has(otherSec, "./zn hook")).toBe(true)

			local arch = read("z-nile/skills/zz-arch/SKILL.md")
			t.expect(has(arch, "internal/cmd/hook")).toBe(true)

			local testSkill = read("z-nile/skills/zz-test/SKILL.md")
			t.expect(has(testSkill, "zn hook")).toBe(true)

			-- Verify narrowed promoted specs contain no commented-out assertions
			local c0191Hooks = read(`{ACC_PREFIX}{renamed.id("c0191")}/hooks.spec.luau`)
			t.expect(has(c0191Hooks, "hook pre-bash")).toBe(true)
			t.expect(has(c0191Hooks, "hook session-end")).toBe(true)
			for line in string.gmatch(pin.normalise(c0191Hooks), "[^\n]+") do
				t.expect(string.match(line, "%-%-.*t%.expect%(")).toBe(nil)
			end

			local c0524GatePath = `{TOP}/{ACC_PREFIX}{renamed.id("c0524")}/gate-and-hooks.spec.luau`
			if fs.isFile(c0524GatePath) then
				local c0524Gate = fs.readFile(c0524GatePath)
				t.expect(has(c0524Gate, "hook pre-bash")).toBe(true)
				for line in string.gmatch(pin.normalise(c0524Gate), "[^\n]+") do
					t.expect(string.match(line, "%-%-.*t%.expect%(")).toBe(nil)
				end
			end
		end
	)
end)
