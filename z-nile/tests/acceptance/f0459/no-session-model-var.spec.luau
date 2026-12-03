--!strict
-- f0459 AC2: the variable that named an agy session's model (ZN_ + MODEL, written in two halves here so this file is not
-- its own hit) is read and mentioned by nothing that runs or teaches z-nile. Scope (design-review-001 F15): every tracked
-- file of the repository, the root `zn`, `scripts/`, `SETUP.md` and every project's skills included, except any `.tracker/`
-- folder, any skill's `lessons/` folder and the one frozen copy of an old root table the models pin reads
-- (z-nile/tests/fixtures/models/root-5e8f5eaa4.models.toml). The spec runner's list of cleared variables loses it and gains
-- the two agy session variables.
local fence = require("@tests/lib/fence")
local modelcmd = require("@znile/engine/modelcmd")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local NEEDLE = "ZN_" .. "MODEL"
local FROZEN = "z-nile/tests/fixtures/models/root-5e8f5eaa4.models.toml"

local function top(): string
	return (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
end

local function skipped(path: string): boolean
	return string.find(path, "/.tracker/", 1, true) ~= nil
		or string.find(path, "^%.tracker/") ~= nil
		or string.find(path, "/.trackers/", 1, true) ~= nil
		or string.find(path, "^%.trackers/") ~= nil
		or string.find(path, "/lessons/", 1, true) ~= nil
		or path == FROZEN
end

return t.spec("f0459 no session-model variable", function(it)
	it(
		"AC2: no tracked file outside .tracker/, lessons/ and the frozen table mentions the variable",
		function()
			local root = top()
			-- every tracked file holding the name, binary files included (git grep reads the index's paths)
			local found = process.exec("git", { "-C", root, "grep", "-lF", "--", NEEDLE })
			local hits: { string } = {}
			for path in string.gmatch(found.stdout, "[^\n]+") do
				if not skipped(path) then
					table.insert(hits, path)
				end
			end
			t.expect(hits).toEqual({})
		end
	)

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
			-- only the conversation names agy: the folder variable is in every agy shell and names no CLI
			local agy = 0
			for _, pair in modelcmd.SESSION_VARS do
				if pair[2] == "agy" then
					agy += 1
					t.expect(pair[1]).toBe("ANTIGRAVITY_CONVERSATION_ID")
				end
			end
			t.expect(agy).toBe(1)
		end
	)
end)
