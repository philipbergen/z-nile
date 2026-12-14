--!strict
-- c0559 AC1: the three promoted portal specs this chore narrows are pinned whole by SHA-256 of exact text
-- (item ids masked, CRLF made LF; zz-test/narrowing-pins-the-whole-file). Each carries a Narrowed-by header.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local PINS: { { path: string, sha: string, check: string } } = {
	{
		path = "tests/acceptance/f0205/games.spec.luau",
		sha = "3c915d3c9eb7880317bbad0ae2d657e7827718514a112f18c54d98e5171f8fde",
		check = "../.trackers/portal/issues/done/f0205/check.sh",
	},
	{
		path = "tests/acceptance/f0205/server.spec.luau",
		sha = "6dcafd9229e5abd21d630358ad5702842b1a619ee99ab993a5733c84a4727109",
		check = "../.trackers/portal/issues/done/f0205/check.sh",
	},
	{
		path = "tests/acceptance/f0208/server.spec.luau",
		sha = "c488708ef317a6c76af7dfd63751906d9bfc71772da587c8dc48c807d565c6b4",
		check = "../.trackers/portal/issues/done/f0208/check.sh",
	},
}

local function file(path: string): string
	return string.match(path, "/([^/]+)$") :: string
end

local function exact(text: string): string
	text = string.gsub(text, "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

local function checkRuns(checkPath: string, name: string): boolean
	local text = fs.readFile(checkPath)
	for line in string.gmatch(text, "[^\n]+") do
		if string.sub(line, 1, 7) == 'check "' and string.find(line, name, 1, true) then
			return true
		end
	end
	return false
end

return t.spec("c0559 portal pins narrowed for shared place", function(it)
	it("all three narrowed specs are still there and their owners check.sh still run them", function()
		for _, pin in PINS do
			t.expect(fs.isFile(pin.path)).toBe(true)
			t.expect(checkRuns(pin.check, file(pin.path))).toBe(true)
		end
	end)

	it("tests/acceptance/f0205/games.spec.luau is exactly the narrowed file", function()
		local pin = PINS[1]
		t.expect(serde.hash("sha256", exact(fs.readFile(pin.path)))).toBe(pin.sha)
	end)

	it("tests/acceptance/f0205/server.spec.luau is exactly the narrowed file", function()
		local pin = PINS[2]
		t.expect(serde.hash("sha256", exact(fs.readFile(pin.path)))).toBe(pin.sha)
	end)

	it("tests/acceptance/f0208/server.spec.luau is exactly the narrowed file", function()
		local pin = PINS[3]
		t.expect(serde.hash("sha256", exact(fs.readFile(pin.path)))).toBe(pin.sha)
	end)
end)
