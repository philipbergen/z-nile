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
		path = "tests/acceptance/f0061/lobby-run.spec.luau",
		sha = "001f8c66b69014cb89ab1a352c4c3a664aba57f8503708618eb66f8d20e4d756",
	},
	{
		path = "tests/acceptance/f0061/lobby-place.spec.luau",
		sha = "ea5b764b8ceb61b92fac7e272d8a349d941e90283e68d4c742d169a85d630d84",
	},
	{
		path = "tests/acceptance/f0065/place.spec.luau",
		sha = "aacafd3470738415702424a37eb4f945b89924e4db61db7abf0bdc9a2120433b",
	},
	{
		path = "tests/acceptance/f0026/adapters.spec.luau",
		sha = "e647aa7429b05278dd53f29e84d45ae477f5a7e53888fcf0eda8457ead68c41f",
	},
	{
		path = "tests/acceptance/d0124/adapters.spec.luau",
		sha = "9c4b3dd3e074b85dc00de949f0b4b7bb94a1a5cfd6b20e8887da1109f9a72e6c",
	},
	{
		path = "tests/acceptance/c0128/golden.spec.luau",
		sha = "8f56ea1dc9cfea95b4553b598df9f389d98636d0922a1f1ec8f5b83e633fcda4",
	},
	{
		path = "tests/acceptance/c0380/narrowed.spec.luau",
		sha = "fb9cebb502a535bf85b7c675ea1cbdaa6abe433149841a6e105bb6bfd3db1399",
	},
	{
		path = "tests/acceptance/f0126/views.spec.luau",
		sha = "4ec2ff8a6caa457f95fb7eb0e06e2a78df462fe153c35ec3b8e0657e9e722f82",
	},
	{
		path = "tests/acceptance/f0148/lobby.spec.luau",
		sha = "31793a2a2f751167216cbdaf9491f00a67e8c4d20d8c4cd0f1d547dc56f588fb",
	},
	{
		path = "tests/acceptance/c0202/arrival.spec.luau",
		sha = "c97feee97b019b43d2a598837436a4f766e4b6dae4de7ea456fe63e010b25838",
	},
	{
		path = "tests/acceptance/c0202/offer.spec.luau",
		sha = "6730b03fdf0ae935d2419688348797dbb82d064d1c25974dd4a3d0393d279d7b",
	},
	{
		path = "tests/acceptance/c0202/lobby.spec.luau",
		sha = "42baf544c5c7dad92eed52aaecf36b9e93b199167bac51694cab9a59ee7b3399",
	},
	{
		path = "tests/acceptance/c0202/records.spec.luau",
		sha = "de53af1cfb23a1528e1a3fd031dd133abacb639d830bab8df8393cfb79096fbf",
	},
	{
		path = "tests/acceptance/c0202/status.spec.luau",
		sha = "8119799e1b35c6285985ce07001b9133985f72bbab4f409a73f86c4b29088a9d",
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
