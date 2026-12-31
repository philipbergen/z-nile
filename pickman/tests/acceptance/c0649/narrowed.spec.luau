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
		sha = "f721e4c3596ac78f7cfd92f73ba78ee0789a67dff826161bd1d497c0f589511f",
	},
	{
		path = "tests/acceptance/f0028/place.spec.luau",
		sha = "2e628f67e4802a44eb6185afb4ae68d201c5ba12a97e957fa9adfc9c870fe822",
	},
	{
		path = "tests/acceptance/f0029/jump.spec.luau",
		sha = "559fa73af67177b115a9bdb06f81f96c91ed1667393b93eaccabd4b08223a83d",
	},
	{
		path = "tests/acceptance/f0029/place.spec.luau",
		sha = "98b06da00a4c23345384b3d6e4d2f959e253cdc1ae1d546f1944a86dda06b26d",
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
		sha = "e8d904d4eb4c6cd46adada70c5f30dcee766f1bd24eeffb6539193e39cfdc59d",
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
		sha = "cb59618bde6662bef15248c53b452a1f46ef419354050b821a3456e83676ed90",
	},
	{
		path = "tests/acceptance/f0126/adapters.spec.luau",
		sha = "cdd3803a0dc5bd9a826f9d5fffdf85f7c252157b92a5760a9f13dddb009492ce",
	},
	{
		path = "tests/acceptance/f0126/controls.spec.luau",
		sha = "7a46c92947d9bb7d760ec098fb11f1369f950d57579973d6381324b4927a3ef1",
	},
	{
		path = "tests/acceptance/f0143/controls.spec.luau",
		sha = "4fd8a86275410db7cde513c4b2e166ffc4bb9ce5e41473fb66639c1a143fc01c",
	},
	{
		path = "tests/acceptance/f0143/hud.spec.luau",
		sha = "9883c0f5b2917409c06736981c5c8b06ac879ab9973f4b460ed9393abec5713c",
	},
	{
		path = "tests/acceptance/f0143/place.spec.luau",
		sha = "1721381621766e6c5288f65f06df4ecfa9a94559e494d4567aa242ef4bf86916",
	},
	{
		path = "tests/acceptance/f0146/controls.spec.luau",
		sha = "774b29e42efdbb9332ce2addfa7d3b1a587e23b5ec7faf4552f3b258ca8a3391",
	},
	{
		path = "tests/acceptance/f0146/flow.spec.luau",
		sha = "3c1ea080e1d83eb216ee70990d8e99e50db7d659459f3ae344eb4dde0db41e2e",
	},
	{
		path = "tests/acceptance/f0146/place.spec.luau",
		sha = "f77820f348dafe5478a96a4ab3e9783f5bc622c83e05141a506cd8a3cce49a40",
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
		sha = "074ba62edc5ec252003197f51ab4793f9900a2b65942ff7149da01b4ce5177a3",
	},
	{
		path = "tests/acceptance/f0186/submit.spec.luau",
		sha = "630b82cff9fdc472a18e6778ec600ec7e8f394f92583080060e129ffaa53c452",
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
		sha = "4fe43e68ee0ac9e4a6d299636ef2cb757dd066773fd93aea82233bb1ac619cfc",
	},
	{
		path = "tests/place/decline-during-revive.spec.luau",
		sha = "5eb8ac14dbc3cfc862231f0560bb0a5df12b180696ee718aabc48b729b5768a8",
	},
	{
		path = "tests/place/flow-rank-prompt.spec.luau",
		sha = "10209d0a98e725fe17db8f6c706ddf54004ae0f52b6d545da7ea9862242cfe6e",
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
		sha = "2761384af8695166960ea5b5991378f3a37f9e225362eef62ca627a37247b80a",
	},
	{
		path = "tests/place/structure.spec.luau",
		sha = "8c85a7cc094ae4d1d0b82acc4f5412831f86fe2a4ca13042aa301fe61f9282ca",
	},
	{
		path = "tests/place/touch-adapters.spec.luau",
		sha = "39d716536efde89f32958c21f37fa0146373c1a9c8de791c299b3ec1c215ca69",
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
