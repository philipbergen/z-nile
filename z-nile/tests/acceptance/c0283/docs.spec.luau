--!strict
-- c0283 AC5 (docs): zz-rules and z-nile/README.md restate the approved provenance row and matching-pair
-- publish rule, and flip c0283 to exists in z-nile/README.md. Requires only @tests/lib/* and @lune/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function lacks(path: string, needles: { string }): { string }
	local text = fs.readFile(`{TOP}/{path}`)
	local out: { string } = {}
	for _, needle in needles do
		if not string.find(text, needle, 1, true) then
			table.insert(out, needle)
		end
	end
	return out
end

return t.spec("c0283 restated rules in zz-rules and README", function(it)
	it(
		"zz-rules documents the approved provenance row, post-finish active layer, and matching-pair publish rule",
		function()
			t.expect(lacks("z-nile/skills/zz-rules/SKILL.md", {
				"appends `approved | human:<who> | design=<first 12 hex of that hash>` to the issue's `provenance.md` in the same `tracker: approve` commit",
				"`provenance.md` also counts as post-finish on a raft's top layer",
				"run `./zn sync` in the prep worktree: it unites the records",
				"publishing also appends the matching `approved` row to `origin/main`'s `provenance.md` in that same commit when the worktree holds one",
				"`./zn approve` also publishes a single `approved` row only in the commit that appends the matching `approval.md` row (`./zn provenance record` never publishes one)",
			})).toEqual({})
		end
	)

	it("z-nile/README.md flips c0283 to exists in Provenance and the Roadmap", function()
		t.expect(lacks("z-nile/README.md", {
			"`./zn approve` appends an `approved` row to the issue's `provenance.md`",
			"*exists* (c0283)",
			"| approved provenance row in `./zn approve` and publish | c0283 | exists |",
		})).toEqual({})
	end)
end)
