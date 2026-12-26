--!strict
-- c0200 final review 001 F2: an override replaces a module only at that module's own path. It must not make the
-- fake serve a path that resolves to nothing in the built place (the deleted Shared/Logic/Travel, or a pickman
-- feature asked for under Arcade/Logic).
local fake = require("@tests/lib/fakeengine")
local layout = require("@tests/lib/layout")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local gamePlace = place.load()
local PICKMAN = layout.get()
local REQ = "req" .. "uire"

local function serves(override: string, path: string): (boolean, any)
	local spy = {}
	local s = fake.server(gamePlace, {}, { [override] = spy })
	local ok, got = pcall(function()
		return s.boot(
			`local M = {REQ}("@game/ReplicatedStorage/{path}")\nreturn \{ start = function() end, M = M }`
		)
	end)
	if not ok then
		return false, got
	end
	return got.M == spy, got.M
end

local function refused(override: string, path: string)
	local served, err = serves(override, path)
	t.expect(served).toBe(false)
	t.expect(
		string.find(tostring(err), `no module for require("@game/ReplicatedStorage/{path}")`, 1, true) ~= nil
	)
		.toBe(true)
end

return t.spec("c0200 the fake engine's overrides", function(it)
	it("an override is served at its own module's path", function()
		t.expect((serves("Travel", "Arcade/Logic/Travel"))).toBe(true)
		t.expect((serves("Session", `{PICKMAN.root}/Logic/Session`))).toBe(true)
	end)

	it("an override does not serve the same name under the other root", function()
		refused("Travel", `{PICKMAN.root}/Logic/Travel`)
		refused("Session", "Arcade/Logic/Session")
	end)
end)
