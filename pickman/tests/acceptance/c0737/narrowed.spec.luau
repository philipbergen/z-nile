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
		sha = "fa0b321395932adaa5aaf54217ed1bac12854db5b545aa8eb618d045afbd5d96",
	},
	{
		path = "tests/acceptance/c0202/status.spec.luau",
		sha = "68f95682e6d0d1b44ae4705913b19afb33d9aafc8f8eeb9d9160b6027a1d7495",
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
		sha = "de2dd94ae91a991aad1b9c15438c56e2d1b352b84286628c11b709a6caf7ec50",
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
		sha = "bbbed57fc6330638be05d75fcbc0325e3fdb50056bb46318779552e4c0ae8b1a",
	},
	{
		path = "tests/acceptance/c0649/narrowed.spec.luau",
		sha = "ea912d074b50e055545120c545bdf8745f76a01f57df137984e6e4e649b9b385",
	},
	{
		path = "tests/acceptance/c0650/pinned.spec.luau",
		sha = "9f8a4f066dc4d40cf5021c0b29c157fd2b51ebf1cc1b900045159ca40cb61d3b",
	},
	{
		path = "tests/acceptance/c0198/narrowed.spec.luau",
		sha = "de9c8197048342d8d25bf31ab0c934ac6e9754f7a06b419a1530ed43648ffb0a",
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
