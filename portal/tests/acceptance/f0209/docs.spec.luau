--!strict
-- f0209 AC5: the documents that say what the start place publishes say the portal. Pins anchor phrases and structural
-- invariants (c0665), not full prose. Runs from portal/.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local function beta(): string
	local setup = fs.readFile("../SETUP.md")
	local from = string.find(setup, "## Beta publishing", 1, true)
	assert(from, "SETUP.md has a Beta publishing section")
	local to = string.find(setup, "\n## ", from + 5, true)
	return string.sub(setup, from, to)
end

local function expectAll(text: string, needles: { string })
	for _, needle in needles do
		t.expect(`{needle}: {has(text, needle)}`).toBe(`{needle}: true`)
	end
end

return t.spec("f0209 the documents name the portal as the start place", function(it)
	it("SETUP.md Beta section names the portal as the start place and deploy flip proof", function()
		local s = beta()
		expectAll(s, {
			"portal/default.project.json",
			"since f0209",
			"**The start place is the portal** (f0209)",
			"git show <m>:portal/experience.json",
			"queued or still running at the merge",
		})
		t.expect(has(s, "until the portal replaces it")).toBe(false)
	end)

	it("SETUP.md Beta section documents one-line rollback and f0209 overrides", function()
		expectAll(beta(), {
			"**Rolling the start place back**",
			'"build": "portal"',
			'"build": "lobby"',
			"f0209's promoted specs",
			"portal/tests/acceptance/f0209/",
		})
	end)

	it("SETUP.md Beta section points start-place runtime tests to portal/tests/runtime/portal", function()
		expectAll(beta(), {
			"runtime-test -- --place Portal <lobby version>",
			"portal/tests/runtime/portal/",
		})
	end)

	it("pickman/game-design.md names the portal as the start place since f0209", function()
		expectAll(fs.readFile("../pickman/game-design.md"), {
			"Since f0209",
			"portal/game-design.md",
			"lobby is no longer published",
		})
	end)

	it("portal-test documents tests/runtime/portal and its rename rule", function()
		expectAll(fs.readFile("skills/portal-test/SKILL.md"), {
			"tests/runtime/portal/",
			"runtime-test -- --place Portal <version>",
			'returns `"PASS"`',
			"structure.luau",
			"full gate",
		})
	end)

	it("pickman-test scopes lobby runtime scripts to before f0209 or rollback", function()
		expectAll(fs.readFile("../pickman/skills/pickman-test/SKILL.md"), {
			"before f0209",
			"after a rollback",
			"portal/tests/runtime/portal/",
		})
	end)
end)
