--!strict
-- c0723: .models.toml header comment reminds maintainers to re-run targeted ./zn eval suites
-- after model swaps, model upgrades, or major skill rewrites.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function readHeader(text: string): string
	local lines: { string } = {}
	for line in string.gmatch(text .. "\n", "(.-)\n") do
		local stripped = string.gsub(line, "\r$", "")
		if string.sub(stripped, 1, 1) == "#" or stripped == "" then
			table.insert(lines, stripped)
		else
			break
		end
	end
	return table.concat(lines, "\n")
end

return t.spec("c0723: .models.toml eval rerun reminder", function(it)
	it("header comment reminds maintainers to rerun targeted eval suites", function()
		local text = fs.readFile(`{TOP}/.models.toml`)
		local header = string.lower(readHeader(text))
		t.assert(header ~= "", ".models.toml has a header comment")
		t.assert(string.find(header, "./zn eval", 1, true) ~= nil, "header mentions ./zn eval")
		t.assert(
			string.find(header, "re-run", 1, true) ~= nil or string.find(header, "rerun", 1, true) ~= nil,
			"header reminds maintainers to re-run eval suites"
		)
		t.assert(
			string.find(header, "swap", 1, true) ~= nil or string.find(header, "upgrade", 1, true) ~= nil,
			"header mentions model swaps or upgrades"
		)
		t.assert(string.find(header, "skill", 1, true) ~= nil, "header mentions major skill rewrites")
		t.assert(string.find(text, "[dispatch]", 1, true) ~= nil, ".models.toml still has [dispatch]")
		t.assert(string.find(text, "[roles.idea]", 1, true) ~= nil, ".models.toml still has [roles.idea]")
	end)
end)
