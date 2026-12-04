--!strict
-- c0200 AC4 whole-file pin: every one of the 15 promoted acceptance specs narrowed onto @arcade/Logic/Travel is
-- pinned whole by the SHA-256 of its exact text (CRLF -> LF, item ids masked to "ID", no whitespace collapsed),
-- taken from c0200/experiments/prototype.patch on origin/main (after f0197 and f0199 landed, before c0198).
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
		sha = "e3aac1fab41a7422e1467359cae60ae6755b664705f3f0f993a05f88f1b42cb5",
	},
	{
		path = "tests/acceptance/f0065/place.spec.luau",
		sha = "fce0de6e5f2f750618d851ca694390d1b2e8cf46e0c416eb5d54ae3b578edb04",
	},
	{
		path = "tests/acceptance/f0026/adapters.spec.luau",
		sha = "e5bb6eee3888408d70e2ae19d38075cc2b41961652a37647e275b39c892d969e",
	},
	{
		path = "tests/acceptance/d0124/adapters.spec.luau",
		sha = "c179533050f5a50ed1e288b752c390ab8967d44d87f0fc04a2969bd2f3defc39",
	},
	{
		path = "tests/acceptance/c0128/golden.spec.luau",
		sha = "3cb2662911a280aecf7dbb2ed4938f33d90c97d2ae7adfb99f9972a453eeac39",
	},
	{
		path = "tests/acceptance/c0380/narrowed.spec.luau",
		sha = "0bafda3096d675bfe9793d995d9f2fd68814a0e2211ea703212698ace5710f1a",
	},
	{
		path = "tests/acceptance/f0126/views.spec.luau",
		sha = "1d86569120dd8c67e398c256736534ba9e87ef9ca8bbae81680ebdfaab094dcd",
	},
	{
		path = "tests/acceptance/f0148/lobby.spec.luau",
		sha = "31793a2a2f751167216cbdaf9491f00a67e8c4d20d8c4cd0f1d547dc56f588fb",
	},
	{
		path = "tests/acceptance/c0202/arrival.spec.luau",
		sha = "eeed4bbcca103ac832cd15563d9648b33b2fa1df101d004b69462ddc891216e1",
	},
	{
		path = "tests/acceptance/c0202/offer.spec.luau",
		sha = "a14934efc980f96ba192a86ff14751299bd4e110ed097982db55d2a23eaf1232",
	},
	{
		path = "tests/acceptance/c0202/lobby.spec.luau",
		sha = "0cbe9d7fa029d98b64c3d7e121277ed2ce87489e6723d889c7b534f2a5afffab",
	},
	{
		path = "tests/acceptance/c0202/records.spec.luau",
		sha = "2672bf63b95a3a25d9df608a7d9b3f2cd9f12d9c91329415e5a7b3ac7c7ad592",
	},
	{
		path = "tests/acceptance/c0202/status.spec.luau",
		sha = "12eef9a5fd276f21b96d455a51adc018715e1f58b378a2ebb6f22e7bd903b628",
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
