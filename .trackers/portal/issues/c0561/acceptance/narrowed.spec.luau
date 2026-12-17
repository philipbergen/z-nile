--!strict
-- c0561 AC1: the promoted portal server specs this chore narrows are pinned whole by SHA-256 of exact text
-- (item ids masked, CRLF made LF; zz-test/narrowing-pins-the-whole-file). Each carries a Narrowed-by header.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local PINS: { { path: string, sha: string, check: string? } } = {
	{
		path = "tests/acceptance/f0207/server.spec.luau",
		sha = "af120b3d4237c480e7df56ff9e9bf1881d2c45a4348cc9909d2f218aae5e1447",
		check = "../.trackers/portal/issues/done/f0207/check.sh",
	},
	{
		path = "tests/acceptance/f0396/server.spec.luau",
		sha = "df07303948a3f05efe30da77ad5212316d2b91dbff58efade23fc69ed1936ee2",
		check = "../.trackers/portal/issues/done/f0396/check.sh",
	},
	{
		path = "tests/acceptance/f0396/acceptance/server.spec.luau",
		sha = "df07303948a3f05efe30da77ad5212316d2b91dbff58efade23fc69ed1936ee2",
		check = nil,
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

return t.spec("c0561 inflight portal pins narrowed for shared place", function(it)
	it("all three narrowed specs are still there and their owners check.sh still run them", function()
		for _, pin in PINS do
			t.expect(fs.isFile(pin.path)).toBe(true)
			if pin.check ~= nil then
				t.expect(checkRuns(pin.check, file(pin.path))).toBe(true)
			end
		end
	end)

	it("tests/acceptance/f0207/server.spec.luau is exactly the narrowed file", function()
		local pin = PINS[1]
		t.expect(serde.hash("sha256", exact(fs.readFile(pin.path)))).toBe(pin.sha)
	end)

	it("tests/acceptance/f0396/server.spec.luau is exactly the narrowed file", function()
		local pin = PINS[2]
		t.expect(serde.hash("sha256", exact(fs.readFile(pin.path)))).toBe(pin.sha)
	end)

	it("tests/acceptance/f0396/acceptance/server.spec.luau is exactly the narrowed file", function()
		local pin = PINS[3]
		t.expect(serde.hash("sha256", exact(fs.readFile(pin.path)))).toBe(pin.sha)
	end)
end)
