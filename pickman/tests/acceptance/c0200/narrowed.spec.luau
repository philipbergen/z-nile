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
		sha = "91a237d1ec70ce022452e58d394e81efd9b89f89b7c25a113f44b194068dba03",
	},
	{
		path = "tests/acceptance/c0202/arrival.spec.luau",
		sha = "fa0b321395932adaa5aaf54217ed1bac12854db5b545aa8eb618d045afbd5d96",
	},
	{
		path = "tests/acceptance/c0202/offer.spec.luau",
		sha = "313dc944923a101384c8ea3a977ea4e178b7c63caa70f929cdac1469c666418a",
	},
	{
		path = "tests/acceptance/c0202/records.spec.luau",
		sha = "93f7029dbc775e78bbad189294851610c4efe541911cea2385df3d4687ea0dcc",
	},
	{
		path = "tests/acceptance/c0202/status.spec.luau",
		sha = "68f95682e6d0d1b44ae4705913b19afb33d9aafc8f8eeb9d9160b6027a1d7495",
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
