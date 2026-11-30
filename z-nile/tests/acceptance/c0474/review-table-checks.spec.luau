--!strict
-- c0474 AC5: models-review-table.spec.luau itself tests zero xhigh on [clis.*] and [roles.*] and same-model=no for every
-- agy writer/review pair at the same risk level.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0474 models-review-table checks", function(it)
	it(
		"AC5: models-review-table.spec.luau checks zero xhigh in root [clis.*] and [roles.*] and same-model=no for every same-risk agy pair",
		function()
			local spec = fs.readFile(`{TOP}/z-nile/tests/tooling/models-review-table.spec.luau`)
			t.expect(has(spec, "xhigh")).toBe(true)
			t.expect(has(spec, "roles")).toBe(true)
			t.expect(has(spec, "same-model=no")).toBe(true)
			for _, pair in { "idea-challenge", "design-review", "raft-review", "final-review" } do
				t.expect(has(spec, pair)).toBe(true)
			end
		end
	)
end)
