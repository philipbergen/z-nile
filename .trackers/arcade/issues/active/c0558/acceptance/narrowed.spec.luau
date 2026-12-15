--!strict
-- c0558 AC1: the two promoted f0199 specs this chore narrows are pinned whole by the SHA-256 of their exact
-- text (item ids masked, CRLF made LF; no whitespace tolerated, because a newline ends a line comment:
-- zz-test/narrowing-pins-the-whole-file). Each file carries a `-- Narrowed by c0558:` header. f0199's check.sh
-- still runs both. This spec reads the files as text: any later change to one of them must update its digest
-- here (`exact` the file's text, then `serde.hash("sha256", ...)`).
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local PINS: { { path: string, sha: string } } = {
	{
		path = "tests/acceptance/f0199/places.spec.luau",
		sha = "f8ea8c4e98e8d23823b38232417f3daf0724e4b709c95d304f284e44be77f052",
	},
	{
		path = "tests/acceptance/f0199/place.spec.luau",
		sha = "a7f577f3209271316a558c8ff2caec283b8bd4b5106d951eea0144d25e403da9",
	},
}

local F0199_CHECK = "../.trackers/arcade/issues/done/f0199/check.sh"

local function file(path: string): string
	return string.match(path, "/([^/]+)$") :: string
end

-- Exact text with item ids masked and CRLF made LF; nothing else changes.
local function exact(text: string): string
	text = string.gsub(text, "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

local function checkRuns(name: string): boolean
	local text = fs.readFile(F0199_CHECK)
	for line in string.gmatch(text, "[^\n]+") do
		if string.sub(line, 1, 7) == 'check "' and string.find(line, name, 1, true) then
			return true
		end
	end
	return false
end

local function pinOf(path: string): { path: string, sha: string }
	for _, pin in PINS do
		if pin.path == path then
			return pin
		end
	end
	error(`no pin for {path}`)
end

return t.spec("c0558 place pins narrowed for f0550", function(it)
	it("both narrowed specs are still there and f0199's check.sh still runs them", function()
		for _, pin in PINS do
			t.expect(fs.isFile(pin.path)).toBe(true)
			t.expect(checkRuns(file(pin.path))).toBe(true)
		end
	end)

	it("tests/acceptance/f0199/places.spec.luau is exactly the narrowed file", function()
		local pin = pinOf("tests/acceptance/f0199/places.spec.luau")
		local text = exact(fs.readFile(pin.path))
		t.expect(serde.hash("sha256", text)).toBe(pin.sha)
	end)

	it("tests/acceptance/f0199/place.spec.luau is exactly the narrowed file", function()
		local pin = pinOf("tests/acceptance/f0199/place.spec.luau")
		local text = exact(fs.readFile(pin.path))
		t.expect(serde.hash("sha256", text)).toBe(pin.sha)
	end)
end)
