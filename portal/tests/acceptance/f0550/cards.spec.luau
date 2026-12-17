--!strict
-- f0550 AC6: the portal's cards read the game table and what the shared place contains. A game's card is published
-- when the shared place contains it (the publisher's GamesHosted list, read through the arcade's Hosted; decided with
-- the user 2026-12-08: "a card is playable only if the shared game place actually contains that game; otherwise it
-- says coming soon") and the game table puts it in a place whose id the place-id attributes give
-- (Card.published(entry, ids, hosted); a call with no hosted argument counts as hosted, so f0205's callers keep their
-- answer). The cards' own config (portal/src/shared/Games.luau) names no place any more: where a game is played is
-- the game table's. The server adapter (ServerScriptService.Server.Cards) is run from its real source on a stub
-- server: GamesPlaceId with GamesHosted publishes exactly the hosted games, the per-game ids publish nothing.
local Card = require("@logic/Card")
local GameTable = require("@arcade/GameTable")
local Games = require("@shared/Games")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local SOURCE = (built :: any)
	:GetService("ServerScriptService")
	:FindFirstChild("Server")
	:FindFirstChild("Cards").Source

local function standin(): any
	local s: any
	s = setmetatable({}, {
		__index = function(): any
			return s
		end,
		__call = function(): any
			return nil
		end,
	})
	return s
end

-- the states the server sends one player after one ask, with these ServerScriptService attributes
local function states(attrs: { [string]: any }): { [string]: any }
	local sent: { any } = {}
	local errors: { string } = {}
	local function spawn(fn: any, ...: any)
		local co = if type(fn) == "thread" then fn else coroutine.create(fn)
		local ok, err = coroutine.resume(co, ...)
		if not ok then
			table.insert(errors, tostring(err))
		end
	end
	local function signal(): any
		local fns = {}
		return {
			Connect = function(_: any, fn: any): any
				table.insert(fns, fn)
				return { Disconnect = function() end }
			end,
			fire = function(...: any)
				for _, fn in table.clone(fns) do
					spawn(fn, ...)
				end
			end,
		}
	end
	local remote: any = { OnServerEvent = signal() }
	remote.FireClient = function(_: any, _player: any, message: any)
		table.insert(sent, message)
	end
	local remotes: any = {
		WaitForChild = function(_: any, name: string): any
			assert(name == "Cards", name)
			return remote
		end,
	}
	local players: any = { PlayerRemoving = signal(), PlayerAdded = signal() }
	local services: { [string]: any } = {
		Players = players,
		ReplicatedStorage = {
			WaitForChild = function(_: any, name: string): any
				assert(name == "Remotes", name)
				return remotes
			end,
		},
		ServerScriptService = {
			GetAttribute = function(_: any, name: string): any
				return attrs[name]
			end,
		},
	}
	local wallet: any = standin()
	wallet.read = function(): (any, any)
		return PaidPlay.record(nil), nil
	end
	wallet.WAIT_SECONDS, wallet.RETRY_SECONDS, wallet.READ_SECONDS = 5, 30, 10
	local env: { [string]: any } = {}
	env.game = {
		GetService = function(_: any, name: string): any
			return services[name] or standin()
		end,
	}
	env.task = { spawn = spawn, defer = spawn, delay = function() end, wait = function() end }
	env.os = {
		time = function(): number
			return 1000000
		end,
		clock = function(): number
			return 0
		end,
	}
	env.require = function(spec: string): any
		local logic = string.match(spec, "^@game/ReplicatedStorage/Shared/Logic/(%w+)$")
		if logic then
			return (require :: any)("@logic/" .. logic)
		end
		local shared = string.match(spec, "^@game/ReplicatedStorage/Shared/(%w+)$")
		if shared then
			return (require :: any)("@shared/" .. shared)
		end
		local arcadeLogic = string.match(spec, "^@game/ReplicatedStorage/Arcade/Logic/(%w+)$")
		if arcadeLogic then
			return (require :: any)("@arcade/Logic/" .. arcadeLogic)
		end
		local arcade = string.match(spec, "^@game/ReplicatedStorage/Arcade/(%w+)$")
		if arcade then
			return (require :: any)("@arcade/" .. arcade)
		end
		if spec == "@game/ServerStorage/Arcade/Wallet" then
			return wallet
		end
		return standin()
	end
	local Cards = luau.load(SOURCE, { debugName = "Cards", environment = env })()
	spawn(function()
		Cards.start()
	end)
	local p: any = { Name = "ann", UserId = 1, Parent = players }
	remote.OnServerEvent.fire(p)
	t.expect(table.concat(errors, "\n")).toBe("")
	t.expect(#sent >= 1).toBe(true)
	return sent[#sent]
end

local function published(s: { [string]: any }): string
	local out = {}
	for _, e in Games.LIST do
		table.insert(out, `{e.name}={tostring(s[e.name] and s[e.name].published)}`)
	end
	return table.concat(out, " ")
end

return t.spec("f0550 the cards read the game table", function(it)
	it(
		"Card.published: hosted and in a place with an id, and never when not hosted, with no place or with no id",
		function()
			t.expect((Card :: any).published({ place = "Games" } :: any, { Games = 7 }, true)).toBe(true)
			t.expect((Card :: any).published({ place = "Games" } :: any, { Games = 7 }, false)).toBe(false)
			t.expect((Card :: any).published({ place = "Games" } :: any, {}, true)).toBe(false)
			t.expect((Card :: any).published({} :: any, { Games = 7 }, true)).toBe(false)
		end
	)

	it("without the hosted argument it counts as hosted (f0205's calls)", function()
		t.expect((Card :: any).published({ place = "Games" } :: any, { Games = 7 })).toBe(true)
		t.expect((Card :: any).published({ place = "Games" } :: any, {})).toBe(false)
	end)

	it("the cards' config names no place: where a game is played is the game table's", function()
		for _, e in Games.LIST do
			t.expect(`{e.name} {tostring((e :: any).place)}`).toBe(`{e.name} nil`)
			t.expect(GameTable.entry(e.name) ~= nil).toBe(true)
		end
	end)

	it(
		"with GamesPlaceId, exactly the games GamesHosted names are published, every other one is coming soon",
		function()
			for hosted, want in
				{
					["pickman"] = "pickman=true snake=false invaders=false asteroids=false",
					["snake, invaders"] = "pickman=false snake=true invaders=true asteroids=false",
					["pickman,snake,invaders,asteroids"] = "pickman=true snake=true invaders=true asteroids=true",
					["tetris,asteroids"] = "pickman=false snake=false invaders=false asteroids=true",
				}
			do
				local s = states({ PortalPlaceId = 100, GamesPlaceId = 200, GamesHosted = hosted })
				t.expect(`{hosted}: {published(s)}`).toBe(`{hosted}: {want}`)
			end
			local one = states({ GamesPlaceId = 200, GamesHosted = "snake" })
			t.expect(one.snake.published).toBe(true)
			t.expect(one.pickman.published).toBe(false)
		end
	)

	it("with nothing hosted every card is coming soon", function()
		for _, hosted in { "", 7, "tetris" } :: { any } do
			local s = states({ PortalPlaceId = 100, GamesPlaceId = 200, GamesHosted = hosted })
			t.expect(published(s)).toBe("pickman=false snake=false invaders=false asteroids=false")
		end
		local none = states({ PortalPlaceId = 100, GamesPlaceId = 200 })
		t.expect(published(none)).toBe("pickman=false snake=false invaders=false asteroids=false")
	end)

	it("per-game place ids publish nothing, and with no Games id every card is coming soon", function()
		local s = states({
			PortalPlaceId = 100,
			PickmanPlaceId = 101,
			SnakePlaceId = 102,
			GamesHosted = "pickman,snake,invaders,asteroids",
		})
		t.expect(published(s)).toBe("pickman=false snake=false invaders=false asteroids=false")
	end)

	it("a published card still gets its free state, a coming-soon card gets none", function()
		local s = states({ GamesPlaceId = 200, GamesHosted = "pickman" })
		t.expect(s.pickman.free).toBe(true)
		t.expect(s.snake.free).toBe(nil)
	end)
end)
