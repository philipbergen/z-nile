--!strict
-- d0595: verify zz-test/SKILL.md line 89 calls watch misses watch-map-miss chores (d0694) instead of
-- "watch-miss defect" (introduced by c0581), line 91 keeps the exact text pinned by c0266/docs.spec.luau:146,
-- and c0263/record.spec.luau remains absent after c0524.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function netLine(doc: string): string
	for line in string.gmatch(doc, "[^\n]+") do
		if string.sub(line, 1, #"- **The net**:") == "- **The net**:" then
			return line
		end
	end
	error("z-nile/skills/zz-test/SKILL.md has no '- **The net**:' line", 2)
end

return t.spec("d0595: zz-test watch-miss wording and c0263 retirement", function(it)
	it("c0263/record.spec.luau remains absent after c0524", function()
		t.expect(fs.isFile(`{TOP}/z-nile/tests/acceptance/c0263/record.spec.luau`)).toBe(false)
	end)

	it("zz-test line 89 calls watch misses chores matching d0694 and drops watch-miss defect", function()
		local line = netLine(fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`))
		t.expect(has(line, "watch-miss defect")).toBe(false)
		t.expect(has(line, "and a defect issue.")).toBe(false)
		t.expect(has(line, "and a watch-miss chore (`watch-map-miss`, d0694).")).toBe(true)
		t.expect(has(line, "got no watch-miss chore in that pass")).toBe(true)
		t.expect(has(line, "that `watch-map-miss` chore already exists")).toBe(true)
	end)

	it("zz-test line 91 keeps the verbatim Watch miss text pinned by c0266/docs.spec.luau", function()
		local doc = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
		t.expect(
			has(
				doc,
				"That's a hole in the map, a chore (z-idea). `./zn watch-net` fills it and captures it, though it still types the capture a defect (d0353)."
			)
		).toBe(true)
	end)
end)
