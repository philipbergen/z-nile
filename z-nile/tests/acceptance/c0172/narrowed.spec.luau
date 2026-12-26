--!strict
-- c0172 AC3: each promoted spec this issue narrows is pinned whole. The digest is SHA-256 of the exact text
-- with item ids masked and CRLF made LF. No other whitespace is tolerated: a newline ends a line comment, and
-- spaces inside a string are part of what a string.find asserts.
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function exact(rel: string): string
	local text = string.gsub(fs.readFile(`{TOP}/{rel}`), "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

-- project, the item id the file was filed under, the file name, the digest of the narrowed text. c0524 (the Go cutover)
-- retired three of them as white-box tests of the deleted Luau engine (c0073/board-stats, c0107/keep, c0120/docs: their
-- rows are gone) and narrowed two again onto Go (c0114/gate-cover, c0114/layout: re-pinned to that text). c0210 override:
-- the rows of c0120 ci, c0015 workflow and c0064 workflow follow c0210's narrowed texts.
local PINNED = {
	{
		"z-nile",
		"c0001",
		"ci-workflow.spec.luau",
		"623dc492a354457644dc074f59e01a9c8d03c11e685120054fa0ab16d1b79666",
	},
	{
		"z-nile",
		"c0048",
		"board-docs.spec.luau",
		"0ef5b5dd7d2b535ac0024bfe8ea3cd6963f1842c3170d9bdc0099387b9e851da",
	},
	{
		"z-nile",
		"c0048",
		"board-workflow.spec.luau",
		"ba99d371d772d32d1b9afc6ddebe47c0f5ade8c7535bb372e96a41fb5113c181",
	},
	{
		"z-nile",
		"c0057",
		"open.spec.luau",
		"612bb85895e4208aec7b3ed6facb2bd3acf75d265cc2b7369342722b63f101e6",
	},
	{
		"z-nile",
		"c0058",
		"fence.spec.luau",
		"9be55ce26f03978bf0fe475497317c7204ea8eb2048cdd810eb58c24dab66465",
	},
	{
		"z-nile",
		"c0114",
		"gate-cover.spec.luau",
		"2b037e91384d916cf2cda025a9e4102c19f745258950cd7dd568b67c11d8f40d",
	},
	{
		"z-nile",
		"c0114",
		"layout.spec.luau",
		"617009f02cb539b64e75ec55e2f36a7963d934ab4d077b9347d3636460e440f2",
	},
	{ "z-nile", "c0120", "ci.spec.luau", "f4df95f1fe03ec59a2aac7c29831eac213ea056c577f589b419954ac0b0ab387" },
	{
		"pickman",
		"c0003",
		"pipeline.spec.luau",
		"9cd8f9c28e2beb6312e06c9d85469cc1afa7272e33e4c86dfbfde3caf9736e76",
	},
	{
		"pickman",
		"c0015",
		"docs.spec.luau",
		"7a1c3047d499dccf4b80603e136691012e15422531940cb97216a4c79f04a225",
	},
	{
		"pickman",
		"c0015",
		"workflow.spec.luau",
		"19669446bbf7a8b0a704b599b3e5fb4370ef729c7abc2045b38606062fc49381",
	},
	{
		"pickman",
		"c0064",
		"workflow.spec.luau",
		"0a24557b1a1e0c9d35c11f26ff96dffcee53d845efe93b031ac05356b90078d7",
	},
}

return t.spec("c0172 narrowed specs pinned whole", function(it)
	it("each narrowed spec is exactly the narrowed text", function()
		for _, row in PINNED do
			local rel = `{row[1]}/tests/acceptance/{renamed.id(row[2])}/{row[3]}`
			t.expect(fs.isFile(`{TOP}/{rel}`)).toBe(true)
			t.expect(serde.hash("sha256", exact(rel))).toBe(row[4])
		end
	end)
end)
