--!strict
-- c0283 AC5 (overrides): whole-file pins over the two c0369 promoted specs this chore narrows so they
-- expect both `approval.md` and `provenance.md` in `tracker: approve <id>` commits (zz-test whole-file pin rule).
-- Requires only @tests/lib/* and @lune/*.
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local PINS = {
	{
		path = "z-nile/tests/acceptance/c0369/approve-branch.spec.luau",
		digest = "430292b8edea6b35bd5f16b06d5c746aa208632fe92590f6f88db08068ab45b8",
		comment = "-- a draft on main takes nothing, even though its text hashes the same; no checkout but the prep's changed",
		assertion = "t.expect(before(out, `{ID}: approving in .worktree/{PREP}`, `approved {ID} `)).toBe(true)",
	},
	{
		path = "z-nile/tests/acceptance/c0369/approve-main.spec.luau",
		digest = "e00306093379b55ba15fd5b4ee24766fc7c012ab277e727c50ec0d1a6d4e6751",
		comment = "-- it says where before it records, and records before it publishes",
		assertion = "t.expect(before(out, `{ID}: approving in origin/main`, `approved {ID} `)).toBe(true)",
	},
}

return t.spec("c0283 narrowed c0369 promoted specs are pinned whole", function(it)
	it(
		"matches the exact normalised digest of both narrowed c0369 specs and kills deleted or comment-joined edits",
		function()
			for _, entry in PINS do
				local text = fs.readFile(`{TOP}/{entry.path}`)
				t.expect(pin.digest(text)).toBe(entry.digest)
				-- confirm the pin kills both a comment-joined line and a deleted assertion
				t.expect(pin.digest(pin.joined(text, entry.comment)) ~= entry.digest).toBe(true)
				t.expect(pin.digest(pin.without(text, entry.assertion)) ~= entry.digest).toBe(true)
			end
		end
	)
end)
