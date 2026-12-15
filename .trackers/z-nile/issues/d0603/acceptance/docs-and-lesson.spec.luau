--!strict
-- d0603 AC7: zz-execute, zz-review, zz-test, and children-need-a-lifeline document
-- pickman_signal_jail --require, the fence.sh mutant precaution, the canonical internal/proc
-- signal guard with injectable SignalFunc, and the static sigguard AST check, and
-- ./zn lessons --check passes.
-- Requires only @lune/* and @tests/lib/* (c0460).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

return t.spec("d0603 AC7 skills and lesson documentation", function(it)
	it(
		"zz-execute, zz-review, zz-test, and children-need-a-lifeline document signal jail, fence.sh mutant precaution, canonical proc guard, and sigguard AST check",
		function()
			local execSkill = read("z-nile/skills/zz-execute/SKILL.md")
			for _, phrase in { "pickman_signal_jail --require", "SignalFunc", "internal/proc", "fence.sh" } do
				t.assert(has(execSkill, phrase), `zz-execute/SKILL.md missing: {phrase}`)
			end

			local reviewSkill = read("z-nile/skills/zz-review/SKILL.md")
			for _, phrase in { "pickman_signal_jail --require", "internal/proc", "sigguard", "SignalFunc" } do
				t.assert(has(reviewSkill, phrase), `zz-review/SKILL.md missing: {phrase}`)
			end

			local testSkill = read("z-nile/skills/zz-test/SKILL.md")
			for _, phrase in
				{ "pickman_signal_jail", "--require", "sigguard", "internal/proc", "KERN_PROC_UID" }
			do
				t.assert(has(testSkill, phrase), `zz-test/SKILL.md missing: {phrase}`)
			end

			local lesson = read("z-nile/skills/zz-arch/lessons/children-need-a-lifeline.md")
			for _, phrase in { "internal/proc", "SignalFunc", "pickman_signal_jail --require" } do
				t.assert(has(lesson, phrase), `children-need-a-lifeline.md missing: {phrase}`)
			end
		end
	)

	it("./zn lessons --check passes", function()
		local r = process.exec(`{TOP}/zn`, { "lessons", "--check" }, { cwd = TOP })
		t.assert(r.ok, `./zn lessons --check failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
	end)
end)
