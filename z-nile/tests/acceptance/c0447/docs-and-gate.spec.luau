--!strict
-- c0447 AC5 & AC6: Gate wiring (`z-nile/check.sh`, `z-nile/engine/boundcmd.luau`), Go command list
-- (`z-nile/go/cmd/zn/commands.go`), migration plan (`z-nile/go-migration.md`), and restated skill rules
-- (`zz-arch`, `zz-test`, `zz-rules`).
-- Requires only @lune/* and @tests/lib/* (c0460). Read-only against the checkout.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function read(rel: string): string
	local path = `{TOP}/{rel}`
	t.assert(fs.isFile(path), `missing expected file: {rel}`)
	return fs.readFile(path)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0447 gate wiring, migration plan and skills", function(it)
	it(
		"z-nile/check.sh runs z-nile/reach-check and boundcmd.luau lists reach-check and go-parity as tooling",
		function()
			local gate = read("z-nile/check.sh")
			t.expect(has(gate, "lune run z-nile/reach-check")).toBe(true)
			local bound = read("z-nile/engine/boundcmd.luau")
			t.expect(has(bound, '["z-nile/reach-check"] = true')).toBe(true)
			t.expect(has(bound, '["z-nile/go-parity"] = true')).toBe(true)
			local cmds = read("z-nile/go/cmd/zn/commands.go")
			t.expect(has(cmds, "nativeGoCommands")).toBe(true)
			t.expect(has(cmds, '"version"')).toBe(true)
		end
	)

	it(
		"z-nile/go-migration.md records definitions, switch rules, replacement ledger, and ordered waves",
		function()
			local doc = read("z-nile/go-migration.md")
			for _, needle in
				{
					"z-nile/engine",
					"z-nile/lib",
					"scripts/",
					"z-nile/tests/tooling",
					"z-nile/tests/acceptance",
					"z-nile/tests/meta",
					"reach-check",
					"go-parity",
					"go-status",
					"### Spec replacements",
					"bounded.pl",
					"gatequeue.pl",
					"omarchy",
					"c0520",
					"c0521",
					"c0522",
					"c0523",
					"c0524",
				}
			do
				t.assert(has(doc, needle), `z-nile/go-migration.md is missing "{needle}"`)
			end
			t.expect(has(doc, "Wave 1")).toBe(true)
			t.expect(has(doc, "Wave 5")).toBe(true)
		end
	)

	it(
		"zz-arch, zz-test and zz-rules restate the reach check, parity runner and go-status command",
		function()
			local arch = read("z-nile/skills/zz-arch/SKILL.md")
			t.expect(has(arch, "go-migration.md")).toBe(true)
			t.expect(has(arch, "reach-check")).toBe(true)

			local testSkill = read("z-nile/skills/zz-test/SKILL.md")
			t.expect(has(testSkill, "z-nile/reach-check")).toBe(true)
			t.expect(has(testSkill, "z-nile/go-parity")).toBe(true)
			t.expect(has(testSkill, "ZN_GO_BIN")).toBe(true)

			local rules = read("z-nile/skills/zz-rules/SKILL.md")
			t.expect(has(rules, "go-status")).toBe(true)
		end
	)
end)
