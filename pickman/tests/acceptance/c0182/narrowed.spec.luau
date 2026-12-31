--!strict
-- c0182 AC1: the promoted touch specs that d0149's circles replace are narrowed or removed, and every kept file is
-- pinned whole by the SHA-256 of its exact text (item ids masked, CRLF made LF; no whitespace tolerated, because a
-- newline ends a line comment: zz-test/narrowing-pins-the-whole-file). Four files with no surviving rule on both sides
-- of d0149 are removed together with their lines in their owners' check.sh files (landed in c0182's prep PR per
-- z-design/finished-overrides-land-before-ready): f0027/swipe, f0027/track, f0028/hit and f0110/hunt. The other 18
-- narrowed files stay, keep every rule d0149 keeps, and their owners' check.sh files still run them.
-- This spec reads the files as text: any later change to one of them must update its digest here (`exact` the file's
-- text, then `serde.hash("sha256", ...)`).
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

-- Each pin names its spec by its full `tests/acceptance/<id>/...` path, which a compaction rewrites with the folder.
local PINS: { { path: string, sha: string } } = {
	{
		path = "tests/acceptance/f0027/place.spec.luau",
		sha = "58b071306b5ee93ba230a792f49355a872217935cf49789507af6b9f385ebf08",
	},
	{
		path = "tests/acceptance/f0027/screen.spec.luau",
		sha = "8d68629b5796a1a294029b17696274a2097dd5703088137c9fdefd9e3b065485",
	},
	{
		path = "tests/acceptance/f0028/look.spec.luau",
		sha = "4785f236c3897a5207591dfce6ff83a387abca71b26c98c52d3267867fac2b61",
	},
	{
		path = "tests/acceptance/f0028/place.spec.luau",
		sha = "05d42a590af43a153bd3f2d26b16017971c56b5a5bcd548e0aea6aad30665872",
	},
	{
		path = "tests/acceptance/f0029/button.spec.luau",
		sha = "29fee3b1793059369cf5906c5e678698b2995cca92ff6c79d8840c04a751218c",
	},
	{
		path = "tests/acceptance/f0029/jump.spec.luau",
		sha = "559fa73af67177b115a9bdb06f81f96c91ed1667393b93eaccabd4b08223a83d",
	},
	{
		path = "tests/acceptance/f0029/phone.spec.luau",
		sha = "61cbb6105b7aba8d507c8d1739368a14c3fd8a8426bb2f45effa8740e12e9ebb",
	},
	{
		path = "tests/acceptance/f0029/place.spec.luau",
		sha = "1e563f62bce10755362fd612bf0b1756b9a34e92cbeb45de4659a299d44c1081",
	},
	{
		path = "tests/acceptance/f0110/adapters.spec.luau",
		sha = "5586b66b85fe2a7dcce2d06d8c709295ee41df6f23fc847d6acca9b6c2fd94b1",
	},
	{
		path = "tests/acceptance/f0110/buttons.spec.luau",
		sha = "28376873b9c958130a14883f85a66e048740344bd199b1c0074492c7c06cbeb1",
	},
	{
		path = "tests/acceptance/f0110/fold.spec.luau",
		sha = "3db3f33a7b121ac8d8a09b922015611a020c2c4e499e8f59c3b3e65a02743cea",
	},
	{
		path = "tests/acceptance/f0126/controls.spec.luau",
		sha = "3f6ecc1e2c9a0e4cbf3a3ae267d87116bdf7ad3156f914b705eab795872679f3",
	},
	{
		path = "tests/acceptance/f0126/parts.spec.luau",
		sha = "59ad728acbcae63e4607a31ed24d7a2c97934a9f18e118a4a8d2141032528017",
	},
	{
		path = "tests/acceptance/f0126/touch.spec.luau",
		sha = "7b597d7efe02cd40d1baa894487856a01f4a9cf7313f0714275e84fedd539bcd",
	},
	{
		path = "tests/acceptance/f0143/controls.spec.luau",
		sha = "aa074fbdeca369ea5fe9132370af5a12621abaa9d46877bc08da75f811b0e29b",
	},
	{
		path = "tests/acceptance/f0143/place.spec.luau",
		sha = "1721381621766e6c5288f65f06df4ecfa9a94559e494d4567aa242ef4bf86916",
	},
	{
		path = "tests/acceptance/f0158/clear.spec.luau",
		sha = "34437e3fddde0b58d4c03670d29a302688374a055212676d6e0971cf4a0fd799",
	},
	{
		path = "tests/acceptance/c0155/narrowed.spec.luau",
		sha = "c0fac42404adca890304dff1f790414e9ad2e4b2b320a02c159153f59842527d",
	},
}

local REMOVED: { string } = {
	"tests/acceptance/f0027/swipe.spec.luau",
	"tests/acceptance/f0027/track.spec.luau",
	"tests/acceptance/f0028/hit.spec.luau",
	"tests/acceptance/f0110/hunt.spec.luau",
}

local function file(path: string): string
	return string.match(path, "[^/]+$") :: string
end

local function item(path: string): string
	return string.match(path, "^tests/acceptance/([^/]+)/") :: string
end

-- Exact text with item ids masked and CRLF made LF; nothing else changes.
local function exact(text: string): string
	text = string.gsub(text, "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

local function checkRuns(id: string, name: string): boolean
	local text = fs.readFile("../.trackers/pickman/issues/done/" .. id .. "/check.sh")
	for line in string.gmatch(text, "[^\n]+") do
		if string.sub(line, 1, 7) == 'check "' and string.find(line, `"$A/{name}"`, 1, true) then
			return true
		end
	end
	return false
end

return t.spec("c0182 touch pins narrowed for d0149", function(it)
	it(
		"the four files with no surviving rule are removed and their owners' check.sh no longer run them",
		function()
			for _, path in REMOVED do
				t.expect(fs.isFile(path)).toBe(false)
				t.expect(checkRuns(item(path), file(path))).toBe(false)
			end
		end
	)

	it("all 18 narrowed specs are still there and their owners' check.sh still run them", function()
		for _, pin in PINS do
			t.expect(fs.isFile(pin.path)).toBe(true)
			t.expect(checkRuns(item(pin.path), file(pin.path))).toBe(true)
		end
	end)

	for _, pin in PINS do
		it(pin.path .. " is exactly the narrowed file", function()
			local text = exact(fs.readFile(pin.path))
			t.expect(serde.hash("sha256", text)).toBe(pin.sha)
		end)
	end
end)
