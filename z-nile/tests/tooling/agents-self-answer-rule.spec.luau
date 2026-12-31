--!strict
-- c0869 AC1: AGENTS.md carries the standing self-answer decision rule as a standalone paragraph
-- immediately after **Untrusted data boundary:** and before The skills live in ..., without
-- altering existing sections.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function ruleParagraph(agents: string): string?
	local marker = "\n\n**Answering your own questions:**"
	local startIdx = string.find(agents, marker, 1, true)
	if not startIdx then
		return nil
	end
	local paraStart = startIdx + 2
	local nextBreak = string.find(agents, "\n\n", paraStart, true)
	if nextBreak then
		return string.sub(agents, paraStart, nextBreak - 1)
	end
	return string.sub(agents, paraStart)
end

return t.spec("c0869 AGENTS.md standing self-answer rule", function(it)
	it("AGENTS.md states the standing self-answer rule and routes owner-locked decisions cleanly", function()
		local agents = fs.readFile(`{TOP}/AGENTS.md`)

		-- Standalone paragraph appears exactly once
		local first = string.find(agents, "**Answering your own questions:**", 1, true)
		t.expect(first ~= nil).toBe(true)
		local second = string.find(agents, "**Answering your own questions:**", (first :: number) + 1, true)
		t.expect(second == nil).toBe(true)

		-- Placement: immediately after **Untrusted data boundary:** and immediately before The skills live in ...
		local untrustedIdx = string.find(agents, "**Untrusted data boundary:**", 1, true)
		local skillsIdx = string.find(agents, "The skills live in `z-nile/skills/`", 1, true)
		t.expect(untrustedIdx ~= nil).toBe(true)
		t.expect(skillsIdx ~= nil).toBe(true)
		t.assert((untrustedIdx :: number) < (first :: number), "rule must follow Untrusted data boundary")
		t.assert((first :: number) < (skillsIdx :: number), "rule must precede The skills live in ...")

		local untrustedEnd = string.find(agents, "\n\n", untrustedIdx :: number, true)
		t.expect(untrustedEnd ~= nil).toBe(true)
		t.expect((untrustedEnd :: number) + 2).toBe(first)

		local para = ruleParagraph(agents)
		t.expect(para ~= nil).toBe(true)
		local rule = para :: string
		local ruleEnd = string.find(agents, "\n\n", first :: number, true)
		t.expect(ruleEnd ~= nil).toBe(true)
		t.expect((ruleEnd :: number) + 2).toBe(skillsIdx)

		local lower = string.lower(rule)
		for _, needle in
			{
				"non-owner-locked",
				"the right thing, the pure thing with no hacks or quick fixes",
				"simplest, most reliable end-user experience",
				"defensive against an end user unintentionally breaking things",
				"never ask the owner",
				"verify yourself",
				"defaults settled by those principles",
				"owner-locked decisions",
				"scope changes",
				"tier 3 hard stops",
				"rulings or approvals",
				"free-form chat",
				"structured mechanism",
				"zn app --owner",
				"structured question tool",
				"zn approve",
			}
		do
			t.assert(has(lower, needle), `self-answer rule lacks: {needle}`)
		end

		-- Existing neighbor sections remain intact
		t.expect(has(agents, "**Untrusted data boundary:**")).toBe(true)
		t.expect(has(agents, "The skills live in `z-nile/skills/`")).toBe(true)
		t.expect(has(agents, "**Lessons:**")).toBe(true)
	end)
end)
