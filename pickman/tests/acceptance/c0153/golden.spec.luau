--!strict
-- c0153 AC2: the five promoted specs that round-tripped a snapshot or frame exactly now use plain.roundTrip within
-- 1e-9 (`git grep -nE 'serde\.decode\("json", (serde\.encode|text\))' -- pickman/tests` found them: f0013 snapshot,
-- f0018 frame, f0030 frame, f0032 frame, f0100 drops), and nothing else in them changed. Each narrowed file is
-- pinned whole, by the SHA-256 of its exact text with only item ids masked (so a compaction cannot break it) and line
-- endings made LF: no whitespace is tolerated, because a newline ends a line comment and spaces inside a string are
-- part of what it asserts (zz-test/narrowing-pins-the-whole-file). This spec reads them as text, so `--affected`
-- never selects it (only `--full` runs it): any later change to one of them must update its digest here (`exact` the
-- file's text, then `serde.hash("sha256", …)`).
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

-- Each pin names its spec by its full path, and the item folder's id comes from that path: a compaction renames the
-- item and its tests/acceptance folder and rewrites `tests/acceptance/<id>` paths in this file, but not a bare id.
-- renamed.id would be wrong here: the map's f0100 is an id from before a compaction, not today's f0100, so it would
-- send this f0100 to f0011.
local PINS: { { path: string, sha: string } } = {
	{
		path = "tests/acceptance/f0013/snapshot.spec.luau",
		sha = "8a541b70e4d6e61da6eff376f26ef3dac9efcc1c322fdb0b6dd757ca18780143",
	},
	{
		path = "tests/acceptance/f0018/frame.spec.luau",
		sha = "e2dd50cc773bd104f29c9e30dfa13ac46692731b244e45f5776b0c7e5fe57464",
	},
	{
		path = "tests/acceptance/f0030/frame.spec.luau",
		sha = "590823b23297191b51804d019e8a62ff63fd2ae44433391fdee8b87c64f6acbe",
	},
	{
		path = "tests/acceptance/f0032/frame.spec.luau",
		sha = "0479996098321846f1b0ed10f79a0d732c5bd33fc55c98fddb5bbb9d99494d56",
	},
	{
		path = "tests/acceptance/f0100/drops.spec.luau",
		-- c0176: its sessions are built without f0147's ramp (three lines and one call); the round trip is as it was
		sha = "c92ed870ac2af2cd53756e2e2937d0d17c43d676ad5d19d02c925b48b1fe451f",
	},
}

local function file(pin: { path: string }): string
	return string.match(pin.path, "[^/]+$") :: string
end

local function item(pin: { path: string }): string
	return string.match(pin.path, "^tests/acceptance/([^/]+)/") :: string
end

-- the text with item ids masked and CRLF made LF; nothing else changes
local function exact(text: string): string
	text = string.gsub(text, "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

return t.spec("c0153 the five JSON round trips, narrowed and pinned whole", function(it)
	it("the five specs are still there, and their items' check.sh files still run them", function()
		for _, pin in PINS do
			t.expect(fs.isFile(pin.path)).toBe(true)
			local check = fs.readFile("../.trackers/pickman/issues/done/" .. item(pin) .. "/check.sh")
			t.expect(string.find(check, `"$A/{file(pin)}"`, 1, true) ~= nil).toBe(true)
		end
	end)

	for _, pin in PINS do
		it(`{pin.path} is exactly the narrowed file`, function()
			t.expect(serde.hash("sha256", exact(fs.readFile(pin.path)))).toBe(pin.sha)
		end)
	end

	it("a check joined onto the comment line above it changes the pinned text", function()
		local src = exact(fs.readFile(PINS[1].path))
		local comment = exact(
			"-- c0153: plain data, and a JSON round trip within 1e-9 (Lune's JSON decoder can return a number one ulp off)"
		)
		local at = string.find(src, comment .. "\n", 1, true)
		t.expect(at ~= nil).toBe(true)
		local cut = (at :: number) + #comment
		local joined = string.sub(src, 1, cut - 1)
			.. " "
			.. string.gsub(string.sub(src, cut + 1), "^[ \t]+", "", 1)
		t.expect(serde.hash("sha256", joined) == PINS[1].sha).toBe(false)
		t.expect(exact("a\r\nb") == exact("a\nb")).toBe(true)
		t.expect(exact("-- x\nassert()") == exact("-- x assert()")).toBe(false)
	end)
end)
