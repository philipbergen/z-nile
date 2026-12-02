--!strict
-- c0410 AC2: the issue template carries a Rules and mutants table under Test plan.
local fs = require("@lune/fs")
-- c0120 override: the spec runs from its project's home after the move
local process = require("@lune/process")
local t = require("@tests/lib/t")
-- c0120 override: specs run from their project's home; the repository files live at the checkout's top
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

return t.spec("c0410 rules and mutants table", function(it)
	it("the issue template ends Test plan with Mutants: mutants.md, before Acceptance criteria", function()
		-- c0120 override: the spec runs from its home: the checkout's files are read from the top
		local doc = fs.readFile(`{TOP}/z-nile/templates/issue/doc.md`)
		local plan = string.find(doc, "\n## Test plan", 1, true)
		local mutants = string.find(doc, "\nMutants: mutants.md", 1, true)
		local ac = string.find(doc, "\n## Acceptance criteria", 1, true)
		t.expect(plan ~= nil and mutants ~= nil and ac ~= nil).toBe(true)
		t.expect((plan :: number) < (mutants :: number) and (mutants :: number) < (ac :: number)).toBe(true)
	end)
end)
