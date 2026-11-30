--!strict
-- c0463 AC1: z-nile/engine/checkpaths.luau is the single check.sh reader; c0120's promoted checkpaths.luau is a thin
-- re-export of @znile/engine/checkpaths with no local scanner functions or path tables of its own.
local checkpaths = require("@znile/engine/checkpaths")
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local REQ = "req" .. "uire"

return t.spec("c0463 checkpaths single reader in z-nile/engine", function(it)
	it("z-nile/engine/checkpaths.luau exists and exports the shared scanner and lint functions", function()
		t.expect(fs.isFile(`{TOP}/z-nile/engine/checkpaths.luau`)).toBe(true)
		t.expect(type(checkpaths.literals)).toBe("function")
		t.expect(type(checkpaths.scan)).toBe("function")
		t.expect(type(checkpaths.repoPath)).toBe("function")
		t.expect(type(checkpaths.owned)).toBe("function")
		t.expect(type(checkpaths.znFindProblems)).toBe("function")
		t.expect(type(checkpaths.sequestrationProblems)).toBe("function")
		t.expect(type(checkpaths.lintText)).toBe("function")
		t.expect(type(checkpaths.lintItem)).toBe("function")
	end)

	it(
		"c0120's checkpaths.luau only re-exports @znile/engine/checkpaths and keeps no local scanner copy",
		function()
			local c120 = renamed.id("c0120")
			local raw = fs.readFile(`{TOP}/z-nile/tests/` .. `acceptance/{c120}/checkpaths.luau`)
			local code = string.gsub(string.gsub(raw, "%-%-%[(=*)%[.-%]%1%]", ""), "%-%-[^\n]*", "")
			t.expect(string.find(code, REQ .. '("@znile/engine/checkpaths")', 1, true) ~= nil).toBe(true)
			for _, name in
				{
					"literals",
					"quoting",
					"present",
					"touched",
					"under",
					"items",
					"scan",
					"repoPath",
					"owned",
					"searchHelpers",
					"textOnlyLoop",
					"matchedUse",
					"znFindProblems",
					"sequestrationProblems",
					"lintText",
					"lintItem",
				}
			do
				t.expect(string.find(code, `function {name}(`, 1, true) == nil).toBe(true)
				t.expect(string.find(code, `function checkpaths.{name}(`, 1, true) == nil).toBe(true)
				t.expect(string.match(code, `local%s+{name}%s*=%s*function`) == nil).toBe(true)
			end
			for _, name in { "PREFIXES", "FILES", "FOLDERS" } do
				t.expect(string.match(code, `{name}%s*=`) == nil).toBe(true)
			end
		end
	)
end)
