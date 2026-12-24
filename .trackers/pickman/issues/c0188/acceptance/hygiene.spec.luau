--!strict
-- c0188 AC6: pickman helpers, meta, inputs and skills no longer point at deleted lobby files.
-- (Checks only files inside pickman/; SETUP.md is checked directly in check.sh AC6.)
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

return t.spec("c0188 pickman helpers, inputs and skills updated", function(it)
	it("drops dead lobby references from helpers, meta, inputs and skills", function()
		local placeWatches = fs.readFile("tests/meta/place-watches.spec.luau")
		t.expect((string.find(placeWatches, "lobby-pad", 1, true))).toBe(nil)
		local fake = fs.readFile("tests/lib/fakeengine.luau")
		t.expect((string.find(fake, "@logic/Lobby", 1, true))).toBe(nil)
		local fakePaths = fs.readFile("tests/place/fakeengine-paths.spec.luau")
		t.expect((string.find(fakePaths, "lobby.project.json", 1, true))).toBe(nil)
		local inputs = fs.readFile("tests/inputs.tsv")
		local deadInputs = {
			"pickman/lobby.project.json",
			"pickman/src/lobby/",
			"pickman/tests/runtime/lobby/",
			"tests/acceptance/c0064/runtime.spec.luau",
			"tests/acceptance/c0202/lobby.spec.luau",
			"tests/acceptance/d0124/lobby.spec.luau",
			"tests/acceptance/f0026/lobby.spec.luau",
			"tests/acceptance/f0061/lobby-adapters.spec.luau",
			"tests/acceptance/f0061/lobby-place.spec.luau",
			"tests/acceptance/f0061/lobby-run.spec.luau",
			"tests/acceptance/f0061/lobby-tooling.spec.luau",
			"tests/acceptance/f0061/lobby.spec.luau",
			"tests/acceptance/f0148/lobby.spec.luau",
			"tests/acceptance/f0186/boards.spec.luau",
			"tests/acceptance/f0186/price.spec.luau",
			"tests/unit/Lobby/",
		}
		for _, dead in deadInputs do
			t.expect((string.find(inputs, dead, 1, true))).toBe(nil)
		end
		local archSkill = fs.readFile("skills/pickman-arch/SKILL.md")
		t.expect((string.find(archSkill, "lobby.project.json", 1, true))).toBe(nil)
		local testSkill = fs.readFile("skills/pickman-test/SKILL.md")
		t.expect((string.find(testSkill, "tests/runtime/lobby/", 1, true))).toBe(nil)
		t.expect((string.find(testSkill, "the lobby place keeps its own names", 1, true))).toBe(nil)
	end)
end)
