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
		sha = "259060afd11e48603f000ac2d2d3475df42b009cbad6ba79fd29e14a8658633b",
	},
	{
		path = "tests/acceptance/c0200/adapters.spec.luau",
		sha = "0f2ae3433c9dfc291cf21bec34e21194a9d2270b6edc4177877b6b35fbc97498",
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
		sha = "0cc8d04ca81b498fbe8a370ef7c54ede43c5d0eae51818285ba81dd4f7af6964",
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
		sha = "d64717538f52d6a2212c4b29cbc16dba86b3c0dfc32b0347b00e836d54ca33cb",
	},
	{
		path = "tests/acceptance/c0200/narrowed.spec.luau",
		sha = "9e69179d5f8c0806c821ae93c5c079490d0b3fb000b7d7838eb8c36cb4f0007c",
	},
	{
		path = "tests/acceptance/c0649/narrowed.spec.luau",
		sha = "a2b95c2ffd2436ee2295b829e3f23ada5167ae256d7f77b6a3b4f827128488f9",
	},
	{
		path = "tests/acceptance/c0650/pinned.spec.luau",
		sha = "d7153e60cf1ee2fca18953eb39e41f70b121cb128bce23885157cb7238fabae0",
	},
	{
		path = "tests/acceptance/c0198/narrowed.spec.luau",
		sha = "141b7863a131587b6610b5597d11cdb41be76803a1ebc7eb80df04885c5b80e6",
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
