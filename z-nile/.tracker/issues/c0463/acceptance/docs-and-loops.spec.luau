--!strict
-- c0463 AC6: z-nile/engine/checkpaths.luau satisfies zz-arch rule 9 (loops listed in tests/lib/loops.luau and swept
-- in tests/lib/scanners.luau), and zz-test and z-design restate the static lint in ./zn check and ./zn promote-check.
local fs = require("@lune/fs")
local loops = require("@tests/lib/loops")
local process = require("@lune/process")
local scanners = require("@tests/lib/scanners")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0463 loop registration, scanner sweep, and restated skill rules", function(it)
	it("lists z-nile/engine/checkpaths.luau in loops.ALLOWED and sweeps it in scanners.CASES", function()
		local path = "z-nile/engine/checkpaths.luau"
		t.expect(loops.ALLOWED[path] ~= nil).toBe(true)
		local sweeps = scanners.files()
		local foundSweep = false
		for _, file in sweeps do
			if file == path then
				foundSweep = true
			end
		end
		t.expect(foundSweep).toBe(true)
		local text = fs.readFile(`{TOP}/{path}`)
		local probs = loops.problems(path, text, loops.ALLOWED[path], sweeps)
		t.expect(probs).toEqual({})
	end)

	it("restates the static check.sh path and sequestration lint in zz-test and z-design", function()
		local zzTest = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
		t.expect(has(zzTest, "z-nile/engine/checkpaths.luau")).toBe(true)
		t.expect(has(zzTest, "branch-editable")).toBe(true)

		local zDesign = fs.readFile(`{TOP}/z-nile/skills/z-design/SKILL.md`)
		t.expect(has(zDesign, "static")).toBe(true)
		t.expect(has(zDesign, "branch-editable")).toBe(true)
	end)
end)
