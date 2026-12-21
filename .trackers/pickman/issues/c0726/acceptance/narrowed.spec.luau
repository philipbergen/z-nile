--!strict
-- c0726 AC1: the 9 promoted Pickman acceptance specs c0726 narrows are exactly the reviewed ones.
-- Each file is pinned whole by the SHA-256 of its exact text with only item ids masked (so a compaction cannot break
-- it) and line endings made LF: no whitespace is tolerated, because a newline ends a line comment and spaces inside a
-- string are part of what it asserts. Deleting an assertion, joining a line onto a comment, or adding a disabling line
-- in any of them fails here.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local PINS: { { path: string, sha: string } } = {
	{
		path = "tests/acceptance/c0228/walls.spec.luau",
		sha = "f9d86dd257008683dbffe24911ccc7136399932e76e8ad749384ba4aa909af7e",
	},
	{
		path = "tests/acceptance/f0234/camera.spec.luau",
		sha = "dd590b0aa713d190970128f25c124493c7ce79393028766de072d5583eb7ea91",
	},
	{
		path = "tests/acceptance/f0234/place.spec.luau",
		sha = "5d837798dc33cab194302b103e0e7bdabe01c0b5a5c48fe407453eaa25e5907f",
	},
	{
		path = "tests/acceptance/f0235/camera.spec.luau",
		sha = "74cb4338726bd017fe9450908d3e9790ae93ed6b610770e890619e949071d82d",
	},
	{
		path = "tests/acceptance/f0235/pellets.spec.luau",
		sha = "aeeab8167d54a4ce447f0fbe2b9bdb0959142e2b8fae21ee9902645ec86a7d51",
	},
	{
		path = "tests/acceptance/f0235/place.spec.luau",
		sha = "7a7f37eed86b49a3592ed768928a845245b08ad631dfdcbb3787cc1d2f6cc4f9",
	},
	{
		path = "tests/acceptance/f0236/glow.spec.luau",
		sha = "b18ecdc57b888ebb1616ca5ae9420cf3d69e70ead8438daa4e2f01bd6bdd8606",
	},
	{
		path = "tests/acceptance/f0236/pellets.spec.luau",
		sha = "ec429e2f596c17a855353ddf5e02f927b0eb39a409ea9a9c80462a1341126102",
	},
	{
		path = "tests/acceptance/f0236/place.spec.luau",
		sha = "8a960d1974710dadf3b1f5dfa9396df988b7c04aa2b4fce8f12cdbbb75b78661",
	},
}

-- the file's text with item ids masked and CRLF made LF; nothing else changes
local function exact(path: string): string
	local text = string.gsub(fs.readFile(path), "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

return t.spec("c0726 recent pickman specs, narrowed", function(it)
	it("pins the nine narrowed specs once each and verifies every file matches its reviewed text", function()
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
		t.expect(#PINS).toBe(9)
		t.expect(table.concat(problems, "\n")).toBe("")
	end)
end)
