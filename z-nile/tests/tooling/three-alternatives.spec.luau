--!strict
-- c0528: Require 2 to 3 concrete alternatives with plain-English trade-offs and a recommendation
-- before any non-credential, non-tripwire block, while preserving immediate stops.
local dispatch = require("@znile/engine/dispatch")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(path: string): string
	return fs.readFile(`{TOP}/{path}`)
end

local function sectionBody(text: string, heading: string): string
	local start = string.find(text, heading, 1, true)
	t.assert(start ~= nil, `missing heading: {heading}`)
	local after = (start :: number) + #heading
	local nextHeading = string.find(text, "\n## ", after, true)
	if nextHeading then
		return string.sub(text, after, nextHeading - 1)
	end
	return string.sub(text, after)
end

local function has(text: string, needle: string, where: string)
	t.assert(string.find(text, needle, 1, true) ~= nil, `{where} lacks: {needle}`)
end

local function assertAlternativesRule(text: string, where: string)
	local lower = string.lower(text)
	has(lower, "2 to 3 concrete alternatives", where)
	has(lower, "plain-english trade-offs", where)
	has(lower, "recommendation", where)
	has(lower, "satisfies the contract without cutting scope", where)
end

local function assertImmediateStopsPreserved(text: string, where: string)
	local lower = string.lower(text)
	has(text, "REPOSITORY CHANGED", where)
	has(lower, "credential", where)
	has(lower, "red `main`", where)
	has(lower, "stop immediately", where)
end

return t.spec("c0528: three alternatives before blocking", function(it)
	it("zz-execute Stop conditions requires 2 to 3 alternatives and preserves immediate stops", function()
		local exec = read("z-nile/skills/zz-execute/SKILL.md")
		local stops = sectionBody(exec, "## Stop conditions (escalate; don't improvise)")
		assertAlternativesRule(stops, "zz-execute Stop conditions")
		assertImmediateStopsPreserved(stops, "zz-execute Stop conditions")
		has(stops, "Main is red.", "zz-execute Stop conditions")
	end)

	it("z-work blocking rules require 2 to 3 alternatives and preserve immediate stops", function()
		local work = read("z-nile/skills/z-work/SKILL.md")
		local step5 = string.match(work, "\n(5%. [^\n]+)")
		t.assert(step5 ~= nil, "z-work missing step 5")
		assertAlternativesRule(step5 :: string, "z-work step 5")
		assertImmediateStopsPreserved(step5 :: string, "z-work step 5")
	end)

	it("zz-rules Headless section requires 2 to 3 alternatives and preserves immediate stops", function()
		local rules = read("z-nile/skills/zz-rules/SKILL.md")
		local headless = sectionBody(rules, "## Headless (under `./zn dispatch`)")
		assertAlternativesRule(headless, "zz-rules Headless")
		assertImmediateStopsPreserved(headless, "zz-rules Headless")
	end)

	it("dispatch.prompt includes 2 to 3 alternatives instruction and preserves immediate stops", function()
		local p = dispatch.prompt({
			step = "z-run",
			id = "R0040",
			skillPath = "z-nile/skills/z-code/SKILL.md",
			worktree = "/w/.worktree/R0040",
			stateDir = "/w/.cache/dispatch/R0040",
		})
		assertAlternativesRule(p, "dispatch.prompt")
		assertImmediateStopsPreserved(p, "dispatch.prompt")
		has(p, "`/w/.cache/dispatch/R0040/questions.md`", "dispatch.prompt")
	end)
end)
