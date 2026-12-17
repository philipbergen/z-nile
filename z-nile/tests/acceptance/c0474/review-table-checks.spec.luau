--!strict
-- c0474 AC5: models-review-table.spec.luau itself tests zero xhigh on [clis.*] and [roles.*] and same-model=no for every
-- agy writer/review pair at the same risk level.
-- c0524 override: the white-box tooling/models-review-table.spec.luau was deleted with the Luau engine; its root cases
-- are the `models-review-table` check of c0500's Go lineup driver (c0500/lineup.luau), so this reads that check: its
-- function and the two it calls (noXhigh, agyPairs), and the review activities it walks.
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
			local src = fs.readFile(`{TOP}/z-nile/tests/acceptance/c0500/lineup.luau`)
			local function body(name: string): string
				local at = string.find(src, `\nfunc {name}(`, 1, true)
				t.assert(at ~= nil, `c0500/lineup.luau has no func {name}`)
				local stop = string.find(src, "\n}\n", at :: number, true)
				return string.sub(src, at :: number, stop or #src)
			end
			local reviews = string.match(src, "\n%s*reviews%s*= %[%]string{[^}]*}") or ""
			local spec = body("modelsReviewTable") .. body("noXhigh") .. body("agyPairs") .. reviews
			t.expect(has(body("modelsReviewTable"), "noXhigh(layers[0])")).toBe(true)
			t.expect(has(body("modelsReviewTable"), "agyPairs(layers)")).toBe(true)
			t.expect(has(spec, "xhigh")).toBe(true)
			t.expect(has(spec, "roles")).toBe(true)
			t.expect(has(spec, "same-model=no")).toBe(true)
			for _, pair in { "idea-challenge", "design-review", "raft-review", "final-review" } do
				t.expect(has(spec, pair)).toBe(true)
			end
		end
	)
end)
