--!strict
-- c0200 AC1: Pickman's Travel is the arcade library's, with no copy of its own. Both places build
-- ReplicatedStorage.Arcade.Logic.Travel and neither has Shared.Logic.Travel; src/shared/Logic/Travel and
-- tests/unit/Travel are deleted; nothing in pickman/src/ names Shared/Logic/Travel or ./Travel; all four adapters
-- (Starts, LobbyView, Continues, Returns) require @game/ReplicatedStorage/Arcade/Logic/Travel and resolve to
-- ReplicatedStorage.Arcade.Logic.Travel in the built places; architecture.md drops Travel and records c0200.
-- c0650: the game place's adapters are found where Pickman's layout keeps them (tests/lib/layout.luau), and its Logic
-- root (Shared, or Pickman after f0568) is the one checked for a copy and named among the needles.
local fs = require("@lune/fs")
local layout = require("@tests/lib/layout")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local gamePlace = place.load()
local PICKMAN = layout.get()
local lobbyPlace = place.load("lobby.project.json")

local function node(root: any, path: { string }): any
	local n = root
	for _, part in path do
		n = n and n:FindFirstChild(part)
	end
	return n
end

local function stripped(src: string): string
	return (string.gsub(src, "%-%-[^\n]*", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function files(dir: string, out: { [string]: string }?): { [string]: string }
	local found = out or {}
	for _, name in fs.readDir(dir) do
		local path = `{dir}/{name}`
		if fs.isDir(path) then
			files(path, found)
		elseif string.sub(name, -5) == ".luau" then
			found[path] = stripped(fs.readFile(path))
		end
	end
	return found
end

local REQ = "req" .. "uire"
local function requires(text: string, target: string): boolean
	return string.find(text, REQ .. '%(%s*"' .. string.gsub(target, "%p", "%%%0") .. '"%s*%)') ~= nil
end

local function resolved(from: any): { any }
	local out = {}
	for _, spec in place.requireSpecs(from.Source) do
		local target = place.resolveRequire(from, spec)
		if target == nil then
			error(`{from:GetFullName()}: require of "{spec}" does not resolve in the place`)
		end
		table.insert(out, target)
	end
	return out
end

return t.spec("c0200 Pickman's Travel is the arcade library's", function(it)
	it("both places map arcade Travel and have no Shared Travel", function()
		for _, spot in { { gamePlace, PICKMAN.root }, { lobbyPlace, "Shared" } } :: { any } do
			local root, shared = spot[1], spot[2]
			local arcadeTravel = node(root, { "ReplicatedStorage", "Arcade", "Logic", "Travel" })
			t.expect(arcadeTravel ~= nil).toBe(true)
			t.expect(arcadeTravel.ClassName).toBe("ModuleScript")
			t.expect(node(root, { "ReplicatedStorage", shared, "Logic", "Travel" })).toBe(nil)
		end
	end)

	it("pickman keeps no copy of Travel", function()
		t.expect(fs.isDir("src/shared/Logic/Travel")).toBe(false)
		t.expect(fs.isDir("tests/unit/Travel")).toBe(false)
		for path, text in files("src") do
			for _, needle in
				{ "Shared/Logic/Travel", '"./Travel"', '"../Travel"', `{PICKMAN.root}/Logic/Travel` }
			do
				if has(text, needle) then
					error(`{path} still names {needle}`)
				end
			end
		end
	end)

	it("all four adapters require arcade Travel and resolve to it", function()
		local spots: { { root: any, path: { string } } } = {
			{ root = lobbyPlace, path = { "ServerScriptService", "Lobby", "Starts" } },
			{ root = lobbyPlace, path = { "StarterPlayer", "StarterPlayerScripts", "Lobby", "LobbyView" } },
			{ root = gamePlace, path = layout.under(PICKMAN.server, "Continues") },
			{ root = gamePlace, path = layout.under(PICKMAN.server, "Returns") },
		}
		for _, spot in spots do
			local target = node(spot.root, { "ReplicatedStorage", "Arcade", "Logic", "Travel" })
			local mod = node(spot.root, spot.path)
			assert(mod, `no {table.concat(spot.path, ".")}`)
			t.expect(requires(stripped(mod.Source), "@game/ReplicatedStorage/Arcade/Logic/Travel")).toBe(true)
			t.expect(table.find(resolved(mod), target) ~= nil).toBe(true)
		end
	end)

	it("architecture.md drops Travel and records the arcade library", function()
		local arch = fs.readFile("architecture.md")
		local deps = "\n" .. (string.match(arch, "```deps\n(.-)```") or "")
		t.expect(has(deps, "-> Travel\n")).toBe(false)
		t.expect(has(arch, "\n| Travel |")).toBe(false)
		for _, phrase in
			{
				"Travel is the arcade library's",
				"since c0200",
				"no feature here requires it",
			}
		do
			if not has(arch, phrase) then
				error(`architecture.md lacks: {phrase}`)
			end
		end
	end)
end)
