--!strict
-- c0649 AC2: the files c0649 narrows are exactly the reviewed ones. Each of the 39 promoted acceptance specs, the 9
-- place specs and tests/runtime/structure.luau that f0568's namespaced layout would break, and the helper they find
-- Pickman's paths through (tests/lib/moved.luau), is pinned whole by the SHA-256 of its exact text with only item ids
-- masked (so a compaction cannot break it) and line endings made LF: no whitespace is tolerated, because a newline
-- ends a line comment and spaces inside a string are part of what it asserts. Deleting an assertion, joining a line
-- onto a comment, or adding a disabling line in any of them fails here. This spec reads them as text, so `--affected`
-- selects it only when the helper changes (only `--full` runs it otherwise): any later change to one of these files
-- must update its digest here.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

-- today's ids, as full tests/acceptance/<id> paths, which a compaction rewrites with the folders
local PINS: { { path: string, sha: string } } = {
	{
		path = "tests/acceptance/c0002/place-rules.spec.luau",
		sha = "8a6a8a8feb65310c83f59acbcf23514b9db4c0f3b2f5a9364259ec56b177e517",
	},
	{
		path = "tests/acceptance/c0041/graph-game.spec.luau",
		sha = "22613da1b4e94c680c05a0b69fc865ad2055c2626bcfd47e8c167901773fdab0",
	},
	{
		path = "tests/acceptance/c0041/place-game.spec.luau",
		sha = "82a22178ec53293de6b3be5f6f370c30858a06c3c098077b43e324cbcae0a20f",
	},
	{
		path = "tests/acceptance/c0106/narrow-adapter.spec.luau",
		sha = "6baafe867aec9b3ab2b6dfe72a73138c610f57013079052e7277d6422717bef0",
	},
	{
		path = "tests/acceptance/c0150/narrowed.spec.luau",
		sha = "90e78cd149fef02b4a32c850da964374221adf44d8171501b1a405728a80a2a7",
	},
	{
		path = "tests/acceptance/c0159/narrowed.spec.luau",
		sha = "8ca9d65d38389149769d1784c4ea7f3804c59e8871b59fd74aad7d1e37673837",
	},
	{
		path = "tests/acceptance/d0105/adapter.spec.luau",
		sha = "7b607bd1478ee4fa09199c51fd1ae7239cbc3566fcf66051f1544bbc3fe97bb1",
	},
	{
		path = "tests/acceptance/f0013/place.spec.luau",
		sha = "4ba40a46b4d43098713cc23e7b8443d4a839fa3ce726bae1ed9b95558519c3ba",
	},
	{
		path = "tests/acceptance/f0014/place.spec.luau",
		sha = "9b9d29572eb26d1d504176528d3e4d33087e4f6b3fea336a4f1db0b0c58f4be7",
	},
	{
		path = "tests/acceptance/f0018/adapter.spec.luau",
		sha = "18d40c4272b0f8ffc5169cde80c69e6d986543cb4c60826f393eaecb06dedf79",
	},
	{
		path = "tests/acceptance/f0019/place.spec.luau",
		sha = "0d20c408eae1d202c69a48f4bd9c5c4ee9312f5c5e8b1e3796819937cead70a1",
	},
	{
		path = "tests/acceptance/f0027/place.spec.luau",
		sha = "f1e4e9164b89dec4f2681ab222c987d54ba41c74fdd39cea3b0aa16aa7166069",
	},
	{
		path = "tests/acceptance/f0028/place.spec.luau",
		sha = "e96d68c2439155697d1851435749a4221ea936151167fd27f88b52aeb4f4ed07",
	},
	{
		path = "tests/acceptance/f0029/jump.spec.luau",
		sha = "eaade4a14933a337228ce37f3132efdc47a5318195d2816000cc5ca14d93eee8",
	},
	{
		path = "tests/acceptance/f0029/place.spec.luau",
		sha = "8cf7782913c0bc26a4acb1bb89f7532150c67f7371a8fa33c65be16fcf76ff60",
	},
	{
		path = "tests/acceptance/f0030/place.spec.luau",
		sha = "7f694764d7d284b6529cad779d8cc4fbcc080ace3e0e6a5d74dbfa6a49da6228",
	},
	{
		path = "tests/acceptance/f0031/adapter.spec.luau",
		sha = "4c99e5cdcc6b6da10ab4b04a4145d3d3292e265d321e653411dbe61e1bab9acd",
	},
	{
		path = "tests/acceptance/f0031/place.spec.luau",
		sha = "00b86798d42a789e082d9afce93f59fd4aea4b133c6bfd19c4b9a68f7f11e9f6",
	},
	{
		path = "tests/acceptance/f0032/adapters.spec.luau",
		sha = "7a5d704b4d2422d47f920a87984e58d5c767eba8a6161cd7f5741f34b9d5092a",
	},
	{
		path = "tests/acceptance/f0033/adapters.spec.luau",
		sha = "933d9b72014070d71e650632bec38282cfe01da9088cbbd1bd3837c0cea4ef15",
	},
	{
		path = "tests/acceptance/f0054/adapters.spec.luau",
		sha = "a4c45e2d79136938fc20106166e23003b54ef1f5cc5dea872d8ab9e1ffdca614",
	},
	{
		path = "tests/acceptance/f0100/place.spec.luau",
		sha = "91c4ca17bed2864911bc7745c07a15e57268da5ccc747b9d5c64a27124adcca1",
	},
	{
		path = "tests/acceptance/f0101/place.spec.luau",
		sha = "3b79898fd2e1074f94647398a28b2943428ec1fcde6059b6ecf4dfab43763ff7",
	},
	{
		path = "tests/acceptance/f0102/place.spec.luau",
		sha = "09d36bbbc1aeb83e3e6f449086368dbab810e875856aa809a13e6128fd869dc9",
	},
	{
		path = "tests/acceptance/f0104/place.spec.luau",
		sha = "7e9be1963119226aba1bcbaf80364b16623532a3774b98fa966efe095c895e99",
	},
	{
		path = "tests/acceptance/f0109/place.spec.luau",
		sha = "791a0cfc2360c0faaff3021745e5f7d95fc5bdedc1e10c59208eb785e257e658",
	},
	{
		path = "tests/acceptance/f0110/adapters.spec.luau",
		sha = "d7ef3ca132a04504f90132f6175f791e0ff6b331298ab23dc6cf3647bf2d0fb0",
	},
	{
		path = "tests/acceptance/f0126/adapters.spec.luau",
		sha = "cdd3803a0dc5bd9a826f9d5fffdf85f7c252157b92a5760a9f13dddb009492ce",
	},
	{
		path = "tests/acceptance/f0126/controls.spec.luau",
		sha = "36b8f00b1aeabc27ea09debea546f0982c0916a8d8a5abd87752e595b80b6723",
	},
	{
		path = "tests/acceptance/f0143/controls.spec.luau",
		sha = "15eb516915b199137f78a846da099d3d8a35c87332419a6bb28f254b08f5f733",
	},
	{
		path = "tests/acceptance/f0143/hud.spec.luau",
		sha = "9883c0f5b2917409c06736981c5c8b06ac879ab9973f4b460ed9393abec5713c",
	},
	{
		path = "tests/acceptance/f0143/place.spec.luau",
		sha = "0b10619b09121f9ad9a7f0bb0ab0dab2e78770da3c635cf2df49f69b625ad073",
	},
	{
		path = "tests/acceptance/f0146/controls.spec.luau",
		sha = "6b7e26a57f2ff2042cc014883bc9a3d2a0a4ad91dff56e6d0e4da9cd6cba0f0f",
	},
	{
		path = "tests/acceptance/f0146/flow.spec.luau",
		sha = "ddb29c7ccb2a667abc33fc6c7426f5fe70e62263dd487f31dbd7223df0f79073",
	},
	{
		path = "tests/acceptance/f0146/place.spec.luau",
		sha = "957a781a21a9c133db25f552438133f78c49bc1d856f764452f2cba8958ce162",
	},
	{
		path = "tests/acceptance/f0147/hud.spec.luau",
		sha = "7305eab732f514c5fdfa340430e7fea74d5780ac32143256ca55401afb6a0e39",
	},
	{
		path = "tests/acceptance/f0158/place.spec.luau",
		sha = "6b1d1e6277015b898b4be96f3de3a8c2db1fbd9974c599930d931de1708f78f1",
	},
	{
		path = "tests/acceptance/f0186/gameover.spec.luau",
		sha = "8b623e3470e387293faad94b07b629a8ebca0edc863b29eeec88c922af8c5937",
	},
	{
		path = "tests/acceptance/f0186/submit.spec.luau",
		sha = "8ea8429078358580273bd6400b53ef9025eee16d86b3dfc3637f2d407eb34b14",
	},
	{
		path = "tests/lib/moved.luau",
		sha = "c3199dd4ee292e968d05951a493394816a3d879d7e8b20221f39be2a266475fa",
	},
	{
		path = "tests/place/bests-open.spec.luau",
		sha = "c18ad41fa3b7f2fe3de7c72006934836390b8a9db753a6ac0c4b771ec289fd5d",
	},
	{
		path = "tests/place/camera-pad.spec.luau",
		sha = "4fe43e68ee0ac9e4a6d299636ef2cb757dd066773fd93aea82233bb1ac619cfc",
	},
	{
		path = "tests/place/decline-during-revive.spec.luau",
		sha = "5eb8ac14dbc3cfc862231f0560bb0a5df12b180696ee718aabc48b729b5768a8",
	},
	{
		path = "tests/place/flow-rank-prompt.spec.luau",
		sha = "b07953449e8f99d88f279159325241d849dfc2a3216d25a7996c16a7da7c9711",
	},
	{
		path = "tests/place/hud-shots.spec.luau",
		sha = "c0a5ecc64bb83b90687a86b2f2678d4b24b460af3eb2673a1e5698a5c5b17539",
	},
	{
		path = "tests/place/revives-view.spec.luau",
		sha = "54330ce3e17d47072f20c5cc462b960fbd14edf11f3509cb55445271b8e6ae77",
	},
	{
		path = "tests/place/sticks-pads.spec.luau",
		sha = "56e65347fe3c1ecc2b0a0eb87f9fe311ba7b28a63569d68890bcd8e3feb8a679",
	},
	{
		path = "tests/place/structure.spec.luau",
		sha = "8c85a7cc094ae4d1d0b82acc4f5412831f86fe2a4ca13042aa301fe61f9282ca",
	},
	{
		path = "tests/place/touch-adapters.spec.luau",
		sha = "8335017c5feb29bbb3910b421e86f881f04966182e788f60e040ec9d06fd905d",
	},
	{
		path = "tests/runtime/structure.luau",
		sha = "77dc88ce265de6ebe57271f0867a3eb1e3da7e0335cdf4fa0b5592ca45046a90",
	},
}

-- the file's text with item ids masked and CRLF made LF; nothing else changes
local function exact(path: string): string
	local text = string.gsub(fs.readFile(path), "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

return t.spec("c0649 the place pins, narrowed", function(it)
	it("pins the fifty files once each", function()
		local seen: { [string]: boolean } = {}
		for _, pin in PINS do
			t.expect(seen[pin.path]).toBe(nil)
			seen[pin.path] = true
		end
		t.expect(#PINS).toBe(50)
	end)

	it("every narrowed file is there", function()
		local missing: { string } = {}
		for _, pin in PINS do
			if not fs.isFile(pin.path) then
				table.insert(missing, pin.path)
			end
		end
		t.expect(table.concat(missing, "\n")).toBe("")
	end)

	it("each narrowed file is exactly the reviewed text", function()
		local moved: { string } = {}
		for _, pin in PINS do
			if fs.isFile(pin.path) and serde.hash("sha256", exact(pin.path)) ~= pin.sha then
				table.insert(moved, pin.path)
			end
		end
		t.expect(table.concat(moved, "\n")).toBe("")
	end)
end)
