--!strict
-- d0535 AC5: the skills say what changed. zz-test's "Bounded commands" names `--own-status` and what it does to a
-- status 1; zz-execute's Phase 5 says that `done`'s gate on the merged tree selects from the done tree's own changes,
-- not from what main gained since the fork.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local ROOT = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

return t.spec("d0535 docs", function(it)
	it("zz-test's Bounded commands names --own-status and its status-1 rule", function()
		local text = fs.readFile(`{ROOT}/z-nile/skills/zz-test/SKILL.md`)
		t.expect(has(text, "`--own-status`")).toBe(true)
		t.expect(has(text, "status 1 is the command's own")).toBe(true)
	end)

	it("zz-execute says done's gate selects from the done tree's own changes", function()
		local text = fs.readFile(`{ROOT}/z-nile/skills/zz-execute/SKILL.md`)
		t.expect(has(text, "selects specs from the done tree's own changes")).toBe(true)
	end)
end)
