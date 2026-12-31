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
		sha = "c67bc02bb280daede2925d064b70ce90da3d32dd2407ed7be1d865175ac761e2",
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
		sha = "d7333af0fb969a7063fd4aad8588824e07054fd67562609fde329dc338b29572",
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
		sha = "58b071306b5ee93ba230a792f49355a872217935cf49789507af6b9f385ebf08",
	},
	{
		path = "tests/acceptance/f0028/place.spec.luau",
		sha = "05d42a590af43a153bd3f2d26b16017971c56b5a5bcd548e0aea6aad30665872",
	},
	{
		path = "tests/acceptance/f0029/jump.spec.luau",
		sha = "559fa73af67177b115a9bdb06f81f96c91ed1667393b93eaccabd4b08223a83d",
	},
	{
		path = "tests/acceptance/f0029/place.spec.luau",
		sha = "1e563f62bce10755362fd612bf0b1756b9a34e92cbeb45de4659a299d44c1081",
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
		sha = "14810c748d103952ac99985ed25e52e8dda4884d603e83c35cba854ba124c5ce",
	},
	{
		path = "tests/acceptance/f0033/adapters.spec.luau",
		sha = "933d9b72014070d71e650632bec38282cfe01da9088cbbd1bd3837c0cea4ef15",
	},
	{
		path = "tests/acceptance/f0054/adapters.spec.luau",
		sha = "2a9fdfd2172da12cf538b24504b66701393de72fd741d6b455a8ba5382fc3923",
	},
	{
		path = "tests/acceptance/f0100/place.spec.luau",
		sha = "e8d904d4eb4c6cd46adada70c5f30dcee766f1bd24eeffb6539193e39cfdc59d",
	},
	{
		path = "tests/acceptance/f0101/place.spec.luau",
		sha = "34d106868c0fd5edad18ae174f8da5f97b59763bc8ce1434ddda04ab6a2857df",
	},
	{
		path = "tests/acceptance/f0102/place.spec.luau",
		sha = "09d36bbbc1aeb83e3e6f449086368dbab810e875856aa809a13e6128fd869dc9",
	},
	{
		path = "tests/acceptance/f0104/place.spec.luau",
		sha = "dee8f78ca4226690b7ff487a2de28e1b94006d83876d8d4834142f1a7a4271fc",
	},
	{
		path = "tests/acceptance/f0109/place.spec.luau",
		sha = "dd84c9596f8549aecf027727365658dcb4e2ae2b94c85292cc02bb756247d95a",
	},
	{
		path = "tests/acceptance/f0110/adapters.spec.luau",
		sha = "5586b66b85fe2a7dcce2d06d8c709295ee41df6f23fc847d6acca9b6c2fd94b1",
	},
	{
		path = "tests/acceptance/f0126/adapters.spec.luau",
		sha = "cdd3803a0dc5bd9a826f9d5fffdf85f7c252157b92a5760a9f13dddb009492ce",
	},
	{
		path = "tests/acceptance/f0126/controls.spec.luau",
		sha = "3f6ecc1e2c9a0e4cbf3a3ae267d87116bdf7ad3156f914b705eab795872679f3",
	},
	{
		path = "tests/acceptance/f0143/controls.spec.luau",
		sha = "aa074fbdeca369ea5fe9132370af5a12621abaa9d46877bc08da75f811b0e29b",
	},
	{
		path = "tests/acceptance/f0143/hud.spec.luau",
		sha = "6c0d144a4f580dd6bbe016d4e9ca5a7e8a9985704554b275c07514da25dcc1d1",
	},
	{
		path = "tests/acceptance/f0143/place.spec.luau",
		sha = "1721381621766e6c5288f65f06df4ecfa9a94559e494d4567aa242ef4bf86916",
	},
	{
		path = "tests/acceptance/f0146/controls.spec.luau",
		sha = "b0f713272994430ad28cee8b04fd70817fc00fdff20f29c00e5162f16721705c",
	},
	{
		path = "tests/acceptance/f0146/flow.spec.luau",
		sha = "3c1ea080e1d83eb216ee70990d8e99e50db7d659459f3ae344eb4dde0db41e2e",
	},
	{
		path = "tests/acceptance/f0146/place.spec.luau",
		sha = "7811122217029c97385739b56abfc3d3881fc1e2d3a6deadd4bb3aad6bb134fa",
	},
	{
		path = "tests/acceptance/f0147/hud.spec.luau",
		sha = "a30756e9c3504687966ab89aad2a58d4788028a7b32a8714068cb9a4176fc531",
	},
	{
		path = "tests/acceptance/f0158/place.spec.luau",
		sha = "a98f89aed5b10aecd3be8502f10021b7fe0de688c11221a423477c0c21b57f68",
	},
	{
		path = "tests/acceptance/f0186/gameover.spec.luau",
		sha = "074ba62edc5ec252003197f51ab4793f9900a2b65942ff7149da01b4ce5177a3",
	},
	{
		path = "tests/acceptance/f0186/submit.spec.luau",
		sha = "64a47641304ee7c62c16792d2dc1d5c7098547dbb956a58c6c5c00db91cf555d",
	},
	{
		path = "tests/lib/moved.luau",
		sha = "680d77aa3c08a27199e092d6b9730be4b10d3e6efad55a20b17041f354840899",
	},
	{
		path = "tests/place/bests-open.spec.luau",
		sha = "c18ad41fa3b7f2fe3de7c72006934836390b8a9db753a6ac0c4b771ec289fd5d",
	},
	{
		path = "tests/place/camera-pad.spec.luau",
		sha = "61075ed5e9d37e5abda3c7aad143b2a2bcebcbb960325f5d755eaa4ce97b8d11",
	},
	{
		path = "tests/place/decline-during-revive.spec.luau",
		sha = "4150b2fab0527123a03b8dd5b2bbe3b9f5689deb3eb7f1bcd08b473a50843ae2",
	},
	{
		path = "tests/place/flow-rank-prompt.spec.luau",
		sha = "10209d0a98e725fe17db8f6c706ddf54004ae0f52b6d545da7ea9862242cfe6e",
	},
	{
		path = "tests/place/hud-shots.spec.luau",
		sha = "29df544524338d5fa77063de59d5a6ca08d6225f9aff5086c570c0439df774a3",
	},
	{
		path = "tests/place/revives-view.spec.luau",
		sha = "54330ce3e17d47072f20c5cc462b960fbd14edf11f3509cb55445271b8e6ae77",
	},
	{
		path = "tests/place/sticks-pads.spec.luau",
		sha = "dbb9c6fbb06644a47189997c260d4da90de61ddd4b04cfebdc3bad2b399c2c13",
	},
	{
		path = "tests/place/structure.spec.luau",
		sha = "8c85a7cc094ae4d1d0b82acc4f5412831f86fe2a4ca13042aa301fe61f9282ca",
	},
	{
		path = "tests/place/touch-adapters.spec.luau",
		sha = "4f0e315ff82050ae2ea569770115ca004219e6d430b5f8bd8aa5517ca001d799",
	},
	{
		path = "tests/runtime/structure.luau",
		sha = "2580a62577a6c6671a676fa68a843cf11bef884cce953c6c958761631c3cc9aa",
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
