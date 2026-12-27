--!strict
-- c0737 AC1: the 21 Pickman test files c0737 narrows (16 leaf files plus 5 chained digest pins) are exactly the
-- reviewed ones. Each file is pinned whole by the SHA-256 of its exact text with only item ids masked (so a compaction
-- cannot break it) and line endings made LF: no whitespace is tolerated, because a newline ends a line comment and
-- spaces inside a string are part of what it asserts. Deleting an assertion, joining a line onto a comment, or adding
-- a disabling line in any of them fails here.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local PINS: { { path: string, sha: string } } = {
	{
		path = "tests/runtime/structure.luau",
		sha = "2580a62577a6c6671a676fa68a843cf11bef884cce953c6c958761631c3cc9aa",
	},
	{
		path = "tests/acceptance/d0124/adapters.spec.luau",
		sha = "86efac8145134242cb4b09658595967ecdb02b5820f778ae103ac7a9541d069f",
	},
	{
		path = "tests/acceptance/c0200/adapters.spec.luau",
		sha = "659e7a56972028d897b85f98556847296fa009c7cfa4bd195128de6b83de57ba",
	},
	{
		path = "tests/acceptance/c0202/arrival.spec.luau",
		sha = "d9a012de497d2d526e729f45e73e3119f516040567c724851219a2eb48962058",
	},
	{
		path = "tests/acceptance/c0202/status.spec.luau",
		sha = "ad29754aeb07ae04785102f1ef1c54b9207fff520cf07afc33e45003fb91d59a",
	},
	{
		path = "tests/acceptance/f0065/client.spec.luau",
		sha = "a1ac072c57b3c2f657bc5d15f99fbe193f12c7c0b9eca044f503503555c1d081",
	},
	{
		path = "tests/acceptance/f0065/place.spec.luau",
		sha = "7a8da1ed5453082a1f5c0d0cd208667351b45fe2e4fcbb5351e0c7e4a1120172",
	},
	{
		path = "tests/acceptance/f0065/results.spec.luau",
		sha = "aff47619203b4077c06fce5edfe540a957728d0550058c58c50e17b884fbc85f",
	},
	{
		path = "tests/acceptance/f0065/returns.spec.luau",
		sha = "e56072f2eae26428ebbc748ab063e6c73f3b2b88e3d9c0cc7b17c3f05f4a122e",
	},
	{
		path = "tests/acceptance/f0065/run.spec.luau",
		sha = "656bab65ac1fd906d1befd0240987398c5324bbe5a37eea5a0d5850d2568c495",
	},
	{
		path = "tests/acceptance/f0065/sessions.spec.luau",
		sha = "d699c5ffc8b67336ebc02bfa2e09f438a7c336e4bc862bfba5001463e40bf638",
	},
	{
		path = "tests/acceptance/f0100/place.spec.luau",
		sha = "e8d904d4eb4c6cd46adada70c5f30dcee766f1bd24eeffb6539193e39cfdc59d",
	},
	{
		path = "tests/acceptance/f0145/place.spec.luau",
		sha = "8ccdd8aa50c414421a5183d82a21c0aa1d96234b37821c4a1ebbb950f387c41f",
	},
	{
		path = "tests/acceptance/f0146/flow.spec.luau",
		sha = "3c1ea080e1d83eb216ee70990d8e99e50db7d659459f3ae344eb4dde0db41e2e",
	},
	{
		path = "tests/acceptance/f0568/hosted.spec.luau",
		sha = "429c80852a2bf70bb8ddcc85d722b5c2bde28817ada5ae7ae17f0f69eb9f3de6",
	},
	{
		path = "tests/acceptance/f0568/server.spec.luau",
		sha = "4d2e84eeddebeba1562cd9feede438ef7a3c78ba417cd1e0dc88453b654d4186",
	},
	{
		path = "tests/acceptance/c0380/narrowed.spec.luau",
		sha = "31060e2ae52768de20529941aa2bca08a1194e4f6dfed4ca49f3cefe7ae503a5",
	},
	{
		path = "tests/acceptance/c0200/narrowed.spec.luau",
		sha = "ad9e7ca1ba8739111cf806a14dc435ace915c6c93f59d33dd2ee765976d429bf",
	},
	{
		path = "tests/acceptance/c0649/narrowed.spec.luau",
		sha = "c5e803d6f36ab1b5474a66bbf8ede8ecf70e4eeb134674a7134d21994c201abc",
	},
	{
		path = "tests/acceptance/c0650/pinned.spec.luau",
		sha = "ba77a56ae48d3f199170c262853a3f39c573719834dff624f5e7b896985a442f",
	},
	{
		path = "tests/acceptance/c0198/narrowed.spec.luau",
		sha = "a4d75b9211bff06190bfa0a99f76cfa03afaf0a32f72c36aa0477fdfb3dd6a7e",
	},
}

-- the file's text with item ids masked and CRLF made LF; nothing else changes
local function exact(path: string): string
	local text = string.gsub(fs.readFile(path), "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

return t.spec("c0737 Pickman lobby-return pins, narrowed", function(it)
	it(
		"pins the twenty-one narrowed files once each and verifies every file matches its reviewed text",
		function()
			local seen: { [string]: boolean } = {}
			local problems: { string } = {}
			for _, pin in PINS do
				if seen[pin.path] then
					table.insert(problems, `duplicate: {pin.path}`)
				end
				seen[pin.path] = true
				if not fs.isFile(pin.path) then
					table.insert(problems, `missing: {pin.path}`)
				elseif serde.hash("sha256", exact(pin.path)) ~= pin.sha then
					table.insert(problems, `mismatch: {pin.path}`)
				end
			end
			t.expect(#PINS).toBe(21)
			t.expect(table.concat(problems, "\n")).toBe("")
		end
	)
end)
