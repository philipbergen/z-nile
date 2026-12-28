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
		sha = "f721e4c3596ac78f7cfd92f73ba78ee0789a67dff826161bd1d497c0f589511f",
	},
	{
		path = "tests/acceptance/f0027/screen.spec.luau",
		sha = "4a956a5b792f9cb20c30f77ebc5053e9ca27347dc9329e99ddc2aa03eccb2f0e",
	},
	{
		path = "tests/acceptance/f0028/look.spec.luau",
		sha = "4abc3ebe20765526154513618a5fb25bfaebf314d0ed554f9b10c3c18465a06f",
	},
	{
		path = "tests/acceptance/f0028/place.spec.luau",
		sha = "2e628f67e4802a44eb6185afb4ae68d201c5ba12a97e957fa9adfc9c870fe822",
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
		sha = "98b06da00a4c23345384b3d6e4d2f959e253cdc1ae1d546f1944a86dda06b26d",
	},
	{
		path = "tests/acceptance/f0110/adapters.spec.luau",
		sha = "cb59618bde6662bef15248c53b452a1f46ef419354050b821a3456e83676ed90",
	},
	{
		path = "tests/acceptance/f0110/buttons.spec.luau",
		sha = "28376873b9c958130a14883f85a66e048740344bd199b1c0074492c7c06cbeb1",
	},
	{
		path = "tests/acceptance/f0110/fold.spec.luau",
		sha = "ab07d9d6e2ef641d95fab6a722e657a73f03125469dc730488a92201e678c5a7",
	},
	{
		path = "tests/acceptance/f0126/controls.spec.luau",
		sha = "7a46c92947d9bb7d760ec098fb11f1369f950d57579973d6381324b4927a3ef1",
	},
	{
		path = "tests/acceptance/f0126/parts.spec.luau",
		sha = "ff7e1438b6992fe16a680a8fa9a2939fff0c0bbb84f0814c61e84d92ff526760",
	},
	{
		path = "tests/acceptance/f0126/touch.spec.luau",
		sha = "2fff9897695cc18707f05afce865e7e1b0020faa708541d9c99101d81377c2a4",
	},
	{
		path = "tests/acceptance/f0143/controls.spec.luau",
		sha = "4fd8a86275410db7cde513c4b2e166ffc4bb9ce5e41473fb66639c1a143fc01c",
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
