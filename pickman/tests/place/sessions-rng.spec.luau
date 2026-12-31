--!strict
-- c0204 (final review 001 F2, Design rule R3): Sessions.luau builds three independent Arcade/Logic/Rng streams
-- ({16807, 1, 0}, {16807, 48271, 11}, {48271, 69621, 7}) from player.UserId and passes them to Session.new.
local Maze = require("@logic/Maze")
local Rng = require("@arcade/Logic/Rng")
local Session = require("@logic/Session")
local layout = require("@tests/lib/layout")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local rng = require("@tests/lib/rng")
local t = require("@tests/lib/t")

local gamePlace = place.load()
local PICKMAN = layout.get()

local function sourceAt(path: { string }): string
	local node: any = gamePlace
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	assert(node, `no {table.concat(path, ".")}`)
	return node.Source
end

local SESSIONS = sourceAt(layout.under(PICKMAN.server, "Sessions"))

type Signal = { Connect: (any, (...any) -> ()) -> (), fire: (...any) -> () }
local function signal(): Signal
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
		end,
		fire = function(...: any)
			for _, fn in fns do
				fn(...)
			end
		end,
	}
end

local function loadSessions(): (any, { Session.Draws }, { [string]: any })
	local captured: { Session.Draws } = {}
	local remotes: { [string]: any } = {}
	for _, name in { "Ready", "Intent", "Snapshot" } do
		remotes[name] = { OnServerEvent = signal(), FireClient = function() end }
	end
	local services: { [string]: any } = {
		Players = { PlayerRemoving = signal() },
		ReplicatedStorage = {
			WaitForChild = function(_: any, n: string): any
				return layout.nest(PICKMAN, n, {
					WaitForChild = function(_: any, name: string): any
						return assert(remotes[name], name)
					end,
				})
			end,
		},
		RunService = { Heartbeat = signal() },
	}
	local spySession = setmetatable({
		new = function(_maze: any, draws: Session.Draws, _config: any): any
			table.insert(captured, draws)
			return {}
		end,
		join = function() end,
	}, { __index = Session })
	local modules: { [string]: any } = {
		[PICKMAN.logic .. "Maze"] = Maze,
		[PICKMAN.logic .. "Session"] = spySession,
		["@game/ReplicatedStorage/Arcade/Logic/Rng"] = Rng,
	}
	local env: { [string]: any } = {
		game = {
			GetService = function(_: any, name: string): any
				return assert(services[name], name)
			end,
		},
		require = function(spec: string): any
			return assert(modules[spec], `unexpected require: {spec}`)
		end,
	}
	local mod = luau.load(SESSIONS, { environment = env, debugName = "Sessions" })() :: any
	mod.start()
	return mod, captured, remotes
end

local function sample(draw: (number) -> number, count: number, max: number): { number }
	local out: { number } = {}
	for _ = 1, count do
		table.insert(out, draw(max))
	end
	return out
end

return t.spec("c0204 Sessions arcade Rng stream wiring", function(it)
	it("passes three independent Arcade/Logic/Rng streams seeded from player.UserId", function()
		local _, captured, remotes = loadSessions()
		local players = {
			{ UserId = 7, Name = "Ada", DisplayName = "Ada", Parent = {} },
			{ UserId = 42, Name = "Grace", DisplayName = "Grace", Parent = {} },
		}
		for _, player in players do
			remotes.Ready.OnServerEvent.fire(player)
		end
		t.expect(#captured).toBe(2)

		local expectedByUser: { [number]: { ghosts: { number }, blaster: { number }, picks: { number } } } =
			{}
		for i, player in players do
			local draws = captured[i]
			t.expect(type(draws)).toBe("table")
			-- Draw one full stream at a time so any shared generator would shift the remaining two.
			local ghosts = sample(draws.ghosts, 10, 100)
			local blaster = sample(draws.blaster, 10, 100)
			local picks = sample(draws.picks, 10, 100)
			t.expect(ghosts).toEqual(sample(rng.ghosts(player.UserId), 10, 100))
			t.expect(blaster).toEqual(sample(rng.blaster(player.UserId), 10, 100))
			t.expect(picks).toEqual(sample(rng.picks(player.UserId), 10, 100))
			expectedByUser[player.UserId] = { ghosts = ghosts, blaster = blaster, picks = picks }
		end

		t.expect(table.concat(expectedByUser[7].ghosts, ",") ~= table.concat(expectedByUser[42].ghosts, ","))
			.toBe(true)
		t.expect(
			table.concat(expectedByUser[7].blaster, ",") ~= table.concat(expectedByUser[42].blaster, ",")
		)
			.toBe(true)
		t.expect(table.concat(expectedByUser[7].picks, ",") ~= table.concat(expectedByUser[42].picks, ","))
			.toBe(true)
	end)
end)
