--!strict
-- f0461 wiring: pins light.overridesNone against light.overridesOf, boundcmd.isTooling against
-- boundcmd.check / checkdesign.commandPasses, and main.luau's check-design command and refusal line.
local boundcmd = require("@znile/engine/boundcmd")
local checkdesign = require("@znile/engine/checkdesign")
local engine = require("@tests/lib/engine")
local fs = require("@lune/fs")
local light = require("@znile/engine/light")
local t = require("@tests/lib/t")

local HOMES = { "z-nile", "pickman", "arcade" }

local function docWithGuard(body: string): string
	return "---\nid: c9999\ntype: feature\n---\n\n# c9999\n\n## Regression guard\n" .. body .. "\n"
end

return t.spec("f0461 check-design wiring", function(it)
	it("light.overridesNone agrees with overridesOf", function()
		local notOk = {
			"---\nid: c9999\n---\n\n# c9999\n\n## Design\nx\n",
			docWithGuard("No entry at all."),
			docWithGuard("Overrides: none\nOverrides: none"),
			docWithGuard("Overrides: none\n## Regression guard\nOverrides: none"),
		}
		for _, doc in notOk do
			t.expect(light.overridesOf(doc).ok).toBe(false)
			t.expect(light.overridesNone(doc)).toBe(false)
		end
		local plain = docWithGuard("Overrides: none")
		local rPlain = light.overridesOf(plain)
		t.expect(rPlain.ok).toBe(true)
		t.expect(rPlain.none).toBe(true)
		t.expect(light.overridesNone(plain)).toBe(true)

		local withList = docWithGuard("Overrides: none\n- `z-nile/tests/acceptance/c0131/accept.spec.luau`")
		t.expect(light.overridesOf(withList).ok).toBe(true)
		t.expect(light.overridesOf(withList).none).toBe(true)
		t.expect(light.overridesNone(withList)).toBe(false)

		local withSpec =
			docWithGuard("Overrides: none\nThe spec z-nile/tests/acceptance/c0131/accept.spec.luau stays.")
		t.expect(light.overridesOf(withSpec).ok).toBe(true)
		t.expect(light.overridesNone(withSpec)).toBe(false)
	end)

	it("hook and check share isTooling", function()
		for _, target in
			{ "tests/run", "z-nile/tests/run", "z-nile/affected", "pickman/tests/run", "arcade/tests/run" }
		do
			t.expect(boundcmd.isTooling(target, HOMES)).toBe(true)
			t.expect(boundcmd.check(`lune run {target} -- x`, { homes = HOMES }).ok).toBe(true)
			t.expect(checkdesign.commandPasses(`lune run {target} -- x`, HOMES)).toBe(true)
		end
		for _, target in { "experiments/E1.luau", "snake/tests/run", "arcade/tests/run/x" } do
			t.expect(boundcmd.isTooling(target, HOMES)).toBe(false)
			t.expect(boundcmd.check(`lune run {target}`, { homes = HOMES }).ok).toBe(false)
			t.expect(checkdesign.commandPasses(`lune run {target}`, HOMES)).toBe(false)
		end
	end)

	it("main.luau wires check-design and status prepared refusal", function()
		local main = fs.readFile(`{engine.TOP}/z-nile/engine/main.luau`)
		local checkDesignCmd = fs.readFile(`{engine.TOP}/z-nile/engine/cmd/check-design.luau`)
		local statusCmd = fs.readFile(`{engine.TOP}/z-nile/engine/cmd/status.luau`)
		t.expect(string.find(main, '["check-design"]', 1, true) ~= nil).toBe(true)
		t.expect(string.find(checkDesignCmd, "checkdesigncmd.run", 1, true) ~= nil).toBe(true)
		local designOpenAt = string.find(statusCmd, "local gap = designOpen(localItem)", 1, true)
		local refusalAt = string.find(statusCmd, "checkdesigncmd.refusal(localItem)", 1, true)
		local guessedAt = string.find(statusCmd, "local unnamed = guesscheck.guessedGap(localItem)", 1, true)
		t.expect(designOpenAt ~= nil and refusalAt ~= nil and guessedAt ~= nil).toBe(true)
		t.expect((designOpenAt :: number) < (refusalAt :: number)).toBe(true)
		t.expect((refusalAt :: number) < (guessedAt :: number)).toBe(true)
	end)

	it("check (d) matches bold experiment headers like c0278 E3 and stops swallowing bold E2", function()
		local function expInput(unknowns: string): checkdesign.Input
			return {
				id = "c9999",
				doc = "---\nid: c9999\ntype: feature\nrisk: normal\n---\n\n# c9999\n\n## Unknowns & experiments\n"
					.. unknowns
					.. "\n\n## Regression guard\nOverrides: none\n",
				checkSh = "",
				acceptance = {},
				basePaths = {},
				pending = {},
				home = "z-nile",
				homes = HOMES,
			}
		end

		local c0278Bounded =
			"- **E3 (pass, run): the cost of reading every live document.** `./zn run --time 60 -- bash /tmp/c0278-e3.sh`"
		t.expect(checkdesign.problems(expInput(c0278Bounded))).toEqual({})

		local c0278Unbounded =
			"- **E3 (pass, run): the cost of reading every live document.** `bash /tmp/c0278-e3.sh`"
		local probsUnbounded = checkdesign.problems(expInput(c0278Unbounded))
		t.expect(#probsUnbounded).toBe(1)
		t.expect(string.find(probsUnbounded[1], "(d) E3:", 1, true) ~= nil).toBe(true)

		local boldAlone = checkdesign.problems(expInput("- **E1** (Run in prep): q"))
		t.expect(#boldAlone).toBe(1)
		t.expect(string.find(boldAlone[1], "(d) E1:", 1, true) ~= nil).toBe(true)

		local twoEntries = expInput(
			"- E1 (run): unbounded probe with no command.\n- **E2 (run): second experiment.** Ran `./zn check c0001`."
		)
		local probsTwo = checkdesign.problems(twoEntries)
		t.expect(#probsTwo).toBe(1)
		t.expect(string.find(probsTwo[1], "(d) E1:", 1, true) ~= nil).toBe(true)
	end)
end)
