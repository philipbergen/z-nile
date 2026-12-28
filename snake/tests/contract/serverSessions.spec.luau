--!strict
-- Contract regression specs for Snake server Sessions adapter (R0554 f0213 review-001 F2).
local Places = require("@arcade/Places")
local Rng = require("@arcade/Logic/Rng")
local SnakeSession = require("@logic/SnakeSession")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local function makeSignal()
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_self: any, fn: (...any) -> ())
			table.insert(fns, fn)
			return { Disconnect = function() end }
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				fn(...)
			end
		end,
	}
end

local function makeServerHarness(opts: { teleportThrows: boolean? })
	local built = place.load()
	local mod = (built :: any)
		:GetService("ServerStorage")
		:FindFirstChild("Games")
		:FindFirstChild("snake")
		:FindFirstChild("Sessions")
	local heartbeat = makeSignal()
	local playerRemoving = makeSignal()
	local teleports: { { dest: number, players: { any } } } = {}
	local delays: { { secs: number, fn: () -> () } } = {}
	local admitFn: ((any) -> ())? = nil
	local readyEv = { OnServerEvent = makeSignal() }
	local intentEv = { OnServerEvent = makeSignal() }
	local snapEv = { FireClient = function() end }
	local env: { [string]: any } = {
		os = {
			clock = function()
				return 0
			end,
			time = function()
				return 1000
			end,
		},
		task = {
			spawn = function(fn: any, ...: any)
				fn(...)
			end,
			delay = function(secs: number, fn: () -> ())
				table.insert(delays, { secs = secs, fn = fn })
			end,
		},
		game = {
			GetService = function(_self: any, name: string): any
				if name == "Players" then
					return { PlayerRemoving = playerRemoving }
				elseif name == "RunService" then
					return {
						Heartbeat = heartbeat,
						IsStudio = function()
							return false
						end,
					}
				elseif name == "ServerScriptService" then
					return {
						GetAttribute = function(_s: any, attr: string): any
							if attr == "PortalPlaceId" then
								return 999999
							end
							return nil
						end,
					}
				elseif name == "TeleportService" then
					return {
						TeleportAsync = function(_s: any, dest: number, players: { any })
							if opts.teleportThrows then
								error("teleport unavailable")
							end
							table.insert(teleports, { dest = dest, players = players })
						end,
					}
				end
				return {}
			end,
		},
		require = function(spec: string): any
			if spec == "@game/ReplicatedStorage/Arcade/Places" then
				return Places
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Rng" then
				return Rng
			elseif spec == "@game/ReplicatedStorage/Snake/Logic/SnakeSession" then
				return SnakeSession
			elseif spec == "@game/ServerStorage/Arcade/Wallet" then
				return {
					arrive = function()
						return "back", nil
					end,
				}
			elseif spec == "@game/ReplicatedStorage/Snake/RemoteNames" then
				return {
					get = function(name: string): any
						if name == "Ready" then
							return readyEv
						elseif name == "Intent" then
							return intentEv
						end
						return snapEv
					end,
				}
			end
			return {}
		end,
	}
	local Sessions = luau.load(mod.Source, { debugName = "Sessions", environment = env })()
	Sessions.start({
		game = "snake",
		mode = "solo",
		cap = 8,
		admitted = function()
			return true
		end,
		onAdmit = function(fn: (any) -> ())
			admitFn = fn
		end,
	})
	return {
		admit = admitFn :: (any) -> (),
		playerRemoving = playerRemoving,
		teleports = teleports,
		delays = delays,
	}
end

local function makePlayer(id: number)
	local kicks: { string } = {}
	local player: any = {
		UserId = id,
		DisplayName = "P" .. tostring(id),
		Parent = {},
		kicks = kicks,
		Kick = function(_self: any, msg: string)
			table.insert(kicks, msg)
		end,
	}
	return player
end

return t.spec("Snake server Sessions contract", function(it)
	it("schedules a delayed fallback Kick after TeleportAsync succeeds and skips it after leave", function()
		local h = makeServerHarness({})
		local alice = makePlayer(1)
		h.admit(alice)
		t.expect(#h.teleports).toBe(1)
		t.expect(#alice.kicks).toBe(0)
		t.expect(#h.delays).toBe(1)
		t.expect(h.delays[1].secs).toBe(10)

		-- Stalled teleport kicks once when delayed fallback fires
		h.delays[1].fn()
		t.expect(#alice.kicks).toBe(1)

		-- Leaving before fallback fires suppresses Kick
		local bob = makePlayer(2)
		h.admit(bob)
		t.expect(#h.delays).toBe(2)
		h.playerRemoving.fire(bob)
		h.delays[2].fn()
		t.expect(#bob.kicks).toBe(0)
	end)

	it("kicks immediately without scheduling a delayed fallback when TeleportAsync throws", function()
		local h = makeServerHarness({ teleportThrows = true })
		local carol = makePlayer(3)
		h.admit(carol)
		t.expect(#h.teleports).toBe(0)
		t.expect(#carol.kicks).toBe(1)
		t.expect(#h.delays).toBe(0)
	end)
end)
