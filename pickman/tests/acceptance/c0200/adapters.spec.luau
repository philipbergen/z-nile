--!strict
-- c0200 AC3: fakeengine serves @game/ReplicatedStorage/Arcade/Logic/Travel as @arcade/Logic/Travel,
-- rejects the deleted @game/ReplicatedStorage/Shared/Logic/Travel path, and runs the real Starts, LobbyView,
-- and Returns sources from the built places on arcade's Travel.
-- c0650: the game place's Returns is found in the server folder of Pickman's layout (tests/lib/layout.luau), before
-- and after f0568.
-- Narrowed by c0737 (2026-12-21): accepts Lobby* or Portal* return attribute and remote matching the built game place.
local Travel = require("@arcade/Logic/Travel")
local fake = require("@tests/lib/fakeengine")
local layout = require("@tests/lib/layout")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local lobbyPlace = place.load("lobby.project.json")
local gamePlace = place.load()

local function sourceOf(root: any, path: { string }): string
	local node: any = root
	for _, name in path do
		node = node and node:FindFirstChild(name)
	end
	assert(node, `no {table.concat(path, ".")}`)
	return node.Source
end

local REQ = "req" .. "uire"

return t.spec("c0200 adapters on arcade Travel", function(it)
	it("fakeengine resolves arcade Travel and rejects the deleted shared path", function()
		local s = fake.server(lobbyPlace, { GamePlaceId = 1234 })
		local loaded = s.boot(
			`local T = {REQ}("@game/ReplicatedStorage/Arcade/Logic/Travel")\nreturn \{ start = function() end, T = T \}`
		)
		t.expect(loaded.T).toBe(Travel)

		local ok, err = pcall(function()
			s.boot(
				`local T = {REQ}("@game/ReplicatedStorage/Shared/Logic/Travel")\nreturn \{ start = function() end, T = T \}`
			)
		end)
		t.expect(ok).toBe(false)
		t.expect(string.find(tostring(err), "Shared/Logic/Travel", 1, true) ~= nil).toBe(true)
	end)

	it("Starts, LobbyView and Returns run on arcade Travel", function()
		local p = fake.player(42)
		local s = fake.server(lobbyPlace, { GamePlaceId = 777 })
		s.here(p)
		s.boot(sourceOf(lobbyPlace, { "ServerScriptService", "Lobby", "Starts" }))
		s.engine.mode = "error"
		s.press(p)
		t.expect(#s.engine.calls).toBe(1)
		t.expect(s.engine.calls[1].destination).toBe(777)
		s.tick(Travel.DEFAULT.coolSeconds)
		s.engine.mode = "ok"
		s.press(p)
		t.expect(#s.engine.calls).toBe(2)

		local c = fake.client(lobbyPlace)
		c.boot(sourceOf(lobbyPlace, { "StarterPlayer", "StarterPlayerScripts", "Lobby", "LobbyView" }))
		c.status("going", true)
		t.expect(c.find("Start").Text).toBe("STARTING...")
		c.status("idle", true)
		t.expect(c.find("Start").Text).toBe("START GAME")

		local sss = gamePlace:GetService("ServerScriptService")
		local hasPortalAttr = sss:GetAttribute("PortalPlaceId") ~= nil
		local hasLobbyAttr = sss:GetAttribute("LobbyPlaceId") ~= nil
		assert(hasPortalAttr ~= hasLobbyAttr, "expected exactly one of LobbyPlaceId or PortalPlaceId")
		local backAttr = if hasPortalAttr then "PortalPlaceId" else "LobbyPlaceId"
		local gRemotes = gamePlace
		for _, part in layout.get().remotes do
			gRemotes = gRemotes and gRemotes:FindFirstChild(part)
		end
		assert(gRemotes, "no remotes folder in game place")
		local hasPortalRem = gRemotes:FindFirstChild("ToPortal") ~= nil
		local hasLobbyRem = gRemotes:FindFirstChild("ToLobby") ~= nil
		assert(hasPortalRem ~= hasLobbyRem, "expected exactly one of ToLobby or ToPortal")
		local toRemote = if hasPortalRem then "ToPortal" else "ToLobby"

		local g = fake.server(gamePlace, { [backAttr] = 4242 })
		local p2 = fake.player(43)
		g.here(p2)
		g.boot(sourceOf(gamePlace, layout.under(layout.get().server, "Returns")), function(): boolean
			return true
		end)
		g.fire(toRemote, p2)
		t.expect(#g.engine.calls).toBe(1)
		t.expect(g.engine.calls[1].destination).toBe(4242)
	end)
end)
