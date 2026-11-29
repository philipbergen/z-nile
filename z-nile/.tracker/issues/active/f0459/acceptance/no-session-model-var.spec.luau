--!strict
-- f0459 AC2: the variable that named an agy session's model (ZN_ + MODEL, written in two halves here so this file is not
-- its own hit) is read and mentioned by nothing that runs or teaches z-nile. Scope: every tracked file under z-nile/ and
-- AGENTS.md and .models.toml, except any `.tracker/` folder, any skill's `lessons/` folder and `tests/fixtures/` (frozen
-- copies of old files). The spec runner's list of cleared variables loses it too and gains the two agy session variables.
local fence = require("@tests/lib/fence")
local modelcmd = require("@znile/engine/modelcmd")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local NEEDLE = "ZN_" .. "MODEL"

local function top(): string
	return (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
end

local function skipped(path: string): boolean
	return string.find(path, "/.tracker/", 1, true) ~= nil
		or string.find(path, "^.tracker/") ~= nil
		or string.find(path, "/lessons/", 1, true) ~= nil
		or string.find(path, "^z%-nile/tests/fixtures/") ~= nil
end

return t.spec("f0459 no session-model variable", function(it)
	it("AC2: no tracked file of z-nile, AGENTS.md or .models.toml mentions the variable", function()
		local root = top()
		local listed =
			process.exec("git", { "-C", root, "ls-files", "z-nile", "AGENTS.md", ".models.toml" }).stdout
		local hits: { string } = {}
		for path in string.gmatch(listed, "[^\n]+") do
			if
				not skipped(path)
				and not string.find(path, "%.png$")
				and not string.find(path, "^z%-nile/vendor/")
			then
				local grep = process.exec("grep", { "-lF", "--", NEEDLE, `{root}/{path}` })
				if grep.ok then
					table.insert(hits, path)
				end
			end
		end
		t.expect(hits).toEqual({})
	end)

	it(
		"AC2: modelcmd has no session-model variable, and the runner clears the two agy session variables instead",
		function()
			local M: any = modelcmd
			t.expect(M.MODEL_VAR).toBe(nil)
			local cleared: { [string]: boolean } = {}
			for _, name in fence.CLI_VARS do
				cleared[name] = true
			end
			t.expect(cleared[NEEDLE]).toBe(nil)
			t.expect(cleared.ANTIGRAVITY_CONVERSATION_ID).toBe(true)
			t.expect(cleared.ANTIGRAVITY_APP_DATA_DIR).toBe(true)
			-- every variable that names a CLI is cleared (the existing tie, now with agy's)
			for _, pair in modelcmd.SESSION_VARS do
				t.expect(cleared[pair[1]]).toBe(true)
			end
		end
	)
end)
