--!strict
-- c0200 AC4 whole-file pin: every one of the 15 promoted acceptance specs narrowed onto @arcade/Logic/Travel is
-- pinned whole by the SHA-256 of its exact text (CRLF -> LF, item ids masked to "ID", no whitespace collapsed),
-- taken from c0200/experiments/prototype.patch on origin/main (after f0197 and f0199 landed, before c0198).
-- c0650: twelve of them are narrowed again for Pickman's layout (tests/lib/layout.luau), so each of their digests is
-- taken from c0650/experiments/prototype.patch; f0061's travel and lobby-run specs and f0148's lobby spec keep theirs.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local PINS: { { path: string, sha: string } } = {
	{
		path = "tests/acceptance/f0061/travel.spec.luau",
		sha = "55e31e8b0e7a21491eebc7ac02c2894698414414b685d0faab324e379a33dbbc",
	},
	{
		path = "tests/acceptance/f0065/place.spec.luau",
		sha = "7a8da1ed5453082a1f5c0d0cd208667351b45fe2e4fcbb5351e0c7e4a1120172",
	},
	{
		path = "tests/acceptance/f0026/adapters.spec.luau",
		sha = "03a40df42a06146e0b06019179a13b9b41d23073a9e38580ff9c4003c54c3f60",
	},
	{
		path = "tests/acceptance/d0124/adapters.spec.luau",
		sha = "86efac8145134242cb4b09658595967ecdb02b5820f778ae103ac7a9541d069f",
	},
	{
		path = "tests/acceptance/c0128/golden.spec.luau",
		sha = "96a6e82419924ffe89b0251564bf82e3b86f01b99eb6e16a6f2ca001fec9e2a7",
	},
	{
		path = "tests/acceptance/c0380/narrowed.spec.luau",
		sha = "31060e2ae52768de20529941aa2bca08a1194e4f6dfed4ca49f3cefe7ae503a5",
	},
	{
		path = "tests/acceptance/f0126/views.spec.luau",
		sha = "6973a00a62470c27aca45f96d3f824a94c3552f34d0fd61939923a4a7dbe95b3",
	},
	{
		path = "tests/acceptance/c0202/arrival.spec.luau",
		sha = "d9a012de497d2d526e729f45e73e3119f516040567c724851219a2eb48962058",
	},
	{
		path = "tests/acceptance/c0202/offer.spec.luau",
		sha = "6730b03fdf0ae935d2419688348797dbb82d064d1c25974dd4a3d0393d279d7b",
	},
	{
		path = "tests/acceptance/c0202/records.spec.luau",
		sha = "3ce0b31350fc0f6822987d33b506a53c7f59baa77973021ae551101cdd9011eb",
	},
	{
		path = "tests/acceptance/c0202/status.spec.luau",
		sha = "ad29754aeb07ae04785102f1ef1c54b9207fff520cf07afc33e45003fb91d59a",
	},
}

local function exact(text: string): string
	text = string.gsub(text, "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

return t.spec("c0200 all 15 narrowed promoted specs pinned whole", function(it)
	for _, pin in PINS do
		it(`{pin.path} matches the reviewed whole-file digest`, function()
			t.expect(fs.isFile(pin.path)).toBe(true)
			t.expect(serde.hash("sha256", exact(fs.readFile(pin.path)))).toBe(pin.sha)
		end)
	end

	it("exact keeps line breaks so joining a line onto a comment changes the digest", function()
		t.expect(exact("a\r\nb") == exact("a\nb")).toBe(true)
		t.expect(exact("-- x\nassert()") == exact("-- x assert()")).toBe(false)
	end)
end)
