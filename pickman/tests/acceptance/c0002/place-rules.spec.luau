--!strict
-- c0020 AC2: the Rojo-built place satisfies the structural rules.
-- Narrowed by c0649 (2026-12-17): the script roots and Main scripts are today's or f0568's namespaced ones, through
-- @tests/lib/moved; every check is unchanged.
local moved = require("@tests/lib/moved")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local game = place.load()
local ROOTS = moved.roots(game)

return t.spec("place rules", function(it)
	it("lists scripts only from the three script roots, including both Main scripts", function()
		local names = {}
		for _, s in place.scripts(game) do
			local full = s:GetFullName()
			local ok = false
			for _, prefix in ROOTS do
				ok = ok
					or string.sub(full, 1, #prefix) == prefix
					or (
						string.find(prefix, "%.Games%.pickman%.$") ~= nil
						and full == string.sub(prefix, 1, -2)
					)
			end
			t.expect(ok).toBe(true)
			names[full] = true
		end
		t.expect(names[assert(moved.boot(game, "server")):GetFullName()]).toBe(true)
		t.expect(names[assert(moved.boot(game, "client")):GetFullName()]).toBe(true)
	end)

	it("every script in the place starts with --!strict", function()
		local bad = {}
		for _, s in place.scripts(game) do
			if not string.match(s.Source, "^%-%-!strict") then
				table.insert(bad, s:GetFullName())
			end
		end
		t.expect(table.concat(bad, "\n")).toBe("")
	end)

	it("ReplicatedStorage.Shared contains no Script or LocalScript", function()
		local shared = moved.find(game, { "ReplicatedStorage", "Shared" })
		t.expect(shared ~= nil).toBe(true)
		local bad = {}
		for _, d in assert(shared, "no shared folder in the game place"):GetDescendants() do
			if d.ClassName == "Script" or d.ClassName == "LocalScript" then
				table.insert(bad, d:GetFullName())
			end
		end
		t.expect(table.concat(bad, "\n")).toBe("")
	end)

	it("every string require in src resolves to a ModuleScript in the DataModel", function()
		local bad = {}
		for _, s in place.scripts(game) do
			for _, spec in place.requireSpecs(s.Source) do
				if place.resolveRequire(s, spec) == nil then
					table.insert(bad, `{s:GetFullName()}: require("{spec}")`)
				end
			end
		end
		t.expect(table.concat(bad, "\n")).toBe("")
	end)
end)
