--!strict
-- f0212 AC4: behavioral stub-engine tests for Option 1 shared-place layout:
-- ServerStorage.Games.snake.ArenaSession (f0550 Host context, yielding Wallet.arrive, early Ready buffer,
-- non-Studio/Studio "back" refusal, ReplicatedStorage.Snake.Remotes, SNAPSHOT_RATE cap, PlayerRemoving,
-- zero load-time side effects, no Receipts.start), ServerStorage.Games.snake (init.luau routes mode == "arena"
-- via @self/ArenaSession and still throws on bogus modes), and ReplicatedStorage.Games.snake.ArenaHud
-- (winner banner and top-3 panel).
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local gamesSS = (built :: any):GetService("ServerStorage"):FindFirstChild("Games")
local server = gamesSS and gamesSS:FindFirstChild("snake")
local gamesRS = (built :: any):GetService("ReplicatedStorage"):FindFirstChild("Games")
local client = gamesRS and gamesRS:FindFirstChild("snake")

local function signal(): any
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_: any, fn: (...any) -> ()): any
			table.insert(fns, fn)
			return { Disconnect = function() end }
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				local co = coroutine.create(fn)
				local ok, err = coroutine.resume(co, ...)
				assert(ok, tostring(err))
			end
		end,
	}
end

local function makeInstance(className: string): any
	local inst: any = {
		ClassName = className,
		Name = "",
		Text = "",
		Visible = true,
		Children = {},
		Parent = nil,
	}
	function inst:FindFirstChild(name: string): any
		for _, ch in self.Children do
			if ch.Name == name then
				return ch
			end
		end
		return nil
	end
	function inst:GetChildren(): { any }
		return self.Children
	end
	local mt = {
		__newindex = function(self: any, k: string, v: any)
			rawset(self, k, v)
			if k == "Parent" and type(v) == "table" and type(v.Children) == "table" then
				table.insert(v.Children, self)
			end
		end,
	}
	return setmetatable(inst, mt)
end

local function makeArenaSessionHarness(opts: {
	studio: boolean?,
	portalId: number?,
	teleportThrows: boolean?,
	arriveFn: ((player: any, title: string) -> (string, any))?,
}): any
	local mod = server and server:FindFirstChild("ArenaSession")
	t.expect(mod ~= nil).toBe(true)
	local src = (mod :: any).Source
	t.expect(string.find(src, "Receipts%.start") == nil).toBe(true)

	local Arena = require("@logic/Arena")
	local Rng = require("@arcade/Logic/Rng")
	local Places = require("@arcade/Places")
	local Travel = require("@arcade/Logic/Travel")

	local h: any = {
		playerRemoving = signal(),
		heartbeat = signal(),
		readyEv = { OnServerEvent = signal() },
		intentEv = { OnServerEvent = signal() },
		sent = {},
		arrived = {},
		teleports = {},
		kicks = {},
		now = 1.0,
		sideEffects = 0,
		loading = true,
	}
	h.snapEv = {
		FireClient = function(_: any, p: any, snap: any)
			table.insert(h.sent, { player = p, snap = snap })
		end,
	}
	local remotesMap: { [string]: any } = {
		Ready = h.readyEv,
		Intent = h.intentEv,
		Snapshot = h.snapEv,
	}
	local remotesFolder = {
		WaitForChild = function(_: any, name: string): any
			return remotesMap[name]
		end,
	}
	local services: { [string]: any } = {
		Players = { PlayerRemoving = h.playerRemoving },
		ReplicatedStorage = {
			WaitForChild = function(_: any, child: string): any
				if h.loading then
					h.sideEffects += 1
				end
				t.expect(child).toBe("Snake")
				return {
					WaitForChild = function(_: any, sub: string): any
						t.expect(sub).toBe("Remotes")
						return remotesFolder
					end,
				}
			end,
		},
		RunService = {
			Heartbeat = h.heartbeat,
			IsStudio = function()
				return opts.studio == true
			end,
		},
		ServerScriptService = {
			GetAttribute = function(_: any, attr: string): any
				if attr == "PortalPlaceId" then
					return opts.portalId or 0
				end
				return 0
			end,
		},
		TeleportService = {
			TeleportAsync = function(_: any, dest: number, players: { any })
				if opts.teleportThrows then
					error("teleport unavailable")
				end
				table.insert(h.teleports, { dest = dest, players = players })
			end,
		},
	}
	local wallet = {
		arrive = function(p: any, title: string): (string, any)
			table.insert(h.arrived, { player = p, title = title })
			if opts.arriveFn then
				return opts.arriveFn(p, title)
			end
			return "play", "free"
		end,
	}
	local fakeRequire = function(path: string): any
		if path == "@game/ReplicatedStorage/Snake/Logic/Arena" then
			return Arena
		elseif path == "@game/ReplicatedStorage/Arcade/Logic/Rng" then
			return Rng
		elseif path == "@game/ServerStorage/Arcade/Wallet" then
			return wallet
		elseif path == "@game/ReplicatedStorage/Arcade/Places" then
			return Places
		elseif path == "@game/ReplicatedStorage/Arcade/Logic/Travel" then
			return Travel
		end
		error(`unexpected require: {path}`)
	end
	local env = {
		game = {
			GetService = function(_: any, name: string): any
				if h.loading then
					h.sideEffects += 1
				end
				return services[name]
			end,
		},
		require = fakeRequire,
		os = {
			clock = function()
				return h.now
			end,
			time = function()
				return 1700000000
			end,
		},
		task = {
			spawn = function(fn: (...any) -> (), ...: any)
				local co = coroutine.create(fn)
				local ok, err = coroutine.resume(co, ...)
				assert(ok, tostring(err))
			end,
		},
		print = print,
		warn = function() end,
		pcall = pcall,
		tostring = tostring,
		tonumber = tonumber,
		type = type,
		pairs = pairs,
		ipairs = ipairs,
		math = math,
		table = table,
		string = string,
	}
	h.ArenaSession = luau.load(luau.compile(src), { debugName = "ArenaSession", environment = env })()
	h.loading = false
	return h
end

local function makePlayer(id: number, name: string, kicks: { any }): any
	return {
		UserId = id,
		DisplayName = name,
		Parent = {},
		Kick = function(_: any, msg: string)
			table.insert(kicks, { id = id, msg = msg })
		end,
	}
end

return t.spec("f0212 adapters", function(it)
	it(
		"server ArenaSession integrates with shared-place Host context, Wallet.arrive, Snake.Remotes, and server/init routing",
		function()
			-- 1. Zero load-time side effects, Snake.Remotes, Wallet.arrive yield/buffer, intent filtering,
			--    10 Hz SNAPSHOT_RATE cap, static omission on steady ticks, and PlayerRemoving cleanup.
			local pending: { [any]: thread } = {}
			local verdicts: { [any]: string } = {}
			local h = makeArenaSessionHarness({
				studio = false,
				portalId = 999999,
				arriveFn = function(p: any): (string, any)
					pending[p] = coroutine.running()
					coroutine.yield()
					return verdicts[p] or "play", "free"
				end,
			})
			t.expect(h.sideEffects).toBe(0)

			local admitListeners: { (any) -> () } = {}
			local admittedSet: { [any]: boolean } = {}
			local context = {
				game = "snake",
				mode = "arena",
				cap = 24,
				admitted = function(p: any): boolean
					return admittedSet[p] == true
				end,
				onAdmit = function(fn: (any) -> ())
					table.insert(admitListeners, fn)
				end,
			}
			h.ArenaSession.start(context)
			local function fireAdmit(p: any)
				for _, fn in admitListeners do
					local co = coroutine.create(fn)
					local ok, err = coroutine.resume(co, p)
					assert(ok, tostring(err))
				end
			end

			local intruder = makePlayer(99, "Mallory", h.kicks)
			h.readyEv.OnServerEvent.fire(intruder)
			h.intentEv.OnServerEvent.fire(intruder, "boost", true)
			t.expect(#h.sent).toBe(0)

			local p1 = makePlayer(101, "Alice", h.kicks)
			admittedSet[p1] = true
			fireAdmit(p1)
			t.expect(#h.arrived).toBe(1)
			t.expect(h.arrived[1].title).toBe("snake")

			-- Early Ready while Wallet.arrive yields is buffered and flushed after joining
			h.readyEv.OnServerEvent.fire(p1)
			t.expect(#h.sent).toBe(0)
			verdicts[p1] = "play"
			assert(coroutine.resume(pending[p1]))
			t.expect(#h.sent).toBe(1)
			t.expect(h.sent[1].snap.d ~= nil).toBe(true)
			t.expect(h.sent[1].snap.n ~= nil).toBe(true)

			-- Invalid intent ignored; steady Heartbeat respects SNAPSHOT_RATE and omits static fields
			h.intentEv.OnServerEvent.fire(p1, "turn", "Back")
			h.now += 0.02
			h.heartbeat.fire(0.02)
			t.expect(#h.sent).toBe(1)

			h.now += 0.1
			h.heartbeat.fire(0.1)
			t.expect(#h.sent).toBe(2)
			t.expect(h.sent[2].snap.d).toBe(nil)
			t.expect(h.sent[2].snap.wl).toBe(nil)
			t.expect(h.sent[2].snap.n).toBe(nil)

			-- Non-Studio "back" verdict teleports to PortalPlaceId and creates no session
			local pBack = makePlayer(102, "Carol", h.kicks)
			admittedSet[pBack] = true
			fireAdmit(pBack)
			verdicts[pBack] = "back"
			assert(coroutine.resume(pending[pBack]))
			t.expect(#h.teleports).toBe(1)
			t.expect(h.teleports[1].dest).toBe(999999)
			t.expect(h.teleports[1].players[1]).toBe(pBack)
			t.expect(#h.kicks).toBe(0)

			-- PlayerRemoving cleans up session so no further snapshots fire for p1
			local countBefore = #h.sent
			h.playerRemoving.fire(p1)
			h.now += 0.2
			h.heartbeat.fire(0.1)
			t.expect(#h.sent).toBe(countBefore)

			-- 2. Teleport failure falls back to Kick; Studio allows "back"
			local hFail = makeArenaSessionHarness({
				studio = false,
				portalId = 999999,
				teleportThrows = true,
				arriveFn = function(): (string, any)
					return "back", nil
				end,
			})
			local failAdmit: ((any) -> ())? = nil
			hFail.ArenaSession.start({
				game = "snake",
				mode = "arena",
				cap = 24,
				admitted = function()
					return true
				end,
				onAdmit = function(fn: (any) -> ())
					failAdmit = fn
				end,
			})
			local pFail = makePlayer(103, "Dave", hFail.kicks);
			(failAdmit :: (any) -> ())(pFail)
			t.expect(#hFail.kicks).toBe(1)
			t.expect(#hFail.sent).toBe(0)

			local hStudio = makeArenaSessionHarness({
				studio = true,
				portalId = 0,
				arriveFn = function(): (string, any)
					return "back", nil
				end,
			})
			local studioAdmit: ((any) -> ())? = nil
			hStudio.ArenaSession.start({
				game = "snake",
				mode = "arena",
				cap = 24,
				admitted = function()
					return true
				end,
				onAdmit = function(fn: (any) -> ())
					studioAdmit = fn
				end,
			})
			local pStudio = makePlayer(104, "Eve", hStudio.kicks);
			(studioAdmit :: (any) -> ())(pStudio)
			hStudio.readyEv.OnServerEvent.fire(pStudio)
			t.expect(#hStudio.kicks).toBe(0)
			t.expect(#hStudio.sent).toBe(1)

			-- 3. ServerStorage.Games.snake (src/server/init.luau) routes mode == "arena" to @self/ArenaSession
			--    and keeps throwing synchronously on unknown modes before started = true.
			t.expect(server ~= nil).toBe(true)
			local arenaRouted = 0
			local initEnv = {
				require = function(spec: string): any
					if spec == "@self/ArenaSession" then
						return {
							start = function(ctx: any)
								t.expect(ctx.mode).toBe("arena")
								arenaRouted += 1
							end,
						}
					elseif string.sub(spec, 1, 6) == "@self/" then
						return { start = function() end }
					end
					error(`unexpected require: {spec}`)
				end,
			}
			local Server = luau.load(
				luau.compile((server :: any).Source),
				{ debugName = "SnakeServer", environment = initEnv }
			)()
			t.expect(function()
				Server.start({
					game = "snake",
					mode = "bogus",
					cap = 1,
					admitted = function()
						return false
					end,
					onAdmit = function() end,
				})
			end).toThrow()
			Server.start({
				game = "snake",
				mode = "arena",
				cap = 24,
				admitted = function()
					return false
				end,
				onAdmit = function() end,
			})
			t.expect(arenaRouted).toBe(1)
		end
	)

	it("client ArenaHud renders the winner banner and top 3 lengths and hides banner when empty", function()
		local mod = client and client:FindFirstChild("ArenaHud")
		t.expect(mod ~= nil).toBe(true)
		local src = (mod :: any).Source

		local env = {
			Instance = { new = makeInstance },
			UDim2 = {
				fromScale = function(x: number, y: number)
					return { x, y }
				end,
				fromOffset = function(x: number, y: number)
					return { x, y }
				end,
			},
			Color3 = {
				fromRGB = function(r: number, g: number, b: number)
					return { r = r, g = g, b = b }
				end,
			},
			Enum = {
				Font = { GothamBold = "GothamBold", Gotham = "Gotham" },
				TextXAlignment = { Left = "Left", Center = "Center" },
			},
			tostring = tostring,
			type = type,
			pairs = pairs,
			ipairs = ipairs,
			table = table,
			string = string,
			math = math,
		}
		local ArenaHud = luau.load(luau.compile(src), { debugName = "ArenaHud", environment = env })()
		local parent = makeInstance("ScreenGui")
		local handle = ArenaHud.mount(parent)
		t.expect(handle ~= nil).toBe(true)

		-- Update with a winner and 3 top players
		ArenaHud.update(handle, {
			winnerBanner = "Alice WINS MAP 1!",
			top3 = {
				{ id = 1, name = "Alice", length = 12 },
				{ id = 2, name = "Bob", length = 9 },
				{ id = 3, name = "Cid", length = 6 },
			},
		})
		local banner = parent:FindFirstChild("WinnerBanner")
		t.expect(banner ~= nil).toBe(true)
		t.expect(banner.Visible).toBe(true)
		t.expect(banner.Text).toBe("Alice WINS MAP 1!")

		local board = parent:FindFirstChild("Top3")
		t.expect(board ~= nil).toBe(true)
		t.expect(board:FindFirstChild("Row1").Text).toBe("1. Alice - 12")
		t.expect(board:FindFirstChild("Row2").Text).toBe("2. Bob - 9")
		t.expect(board:FindFirstChild("Row3").Text).toBe("3. Cid - 6")

		-- Empty banner hides WinnerBanner and unused rows
		ArenaHud.update(handle, {
			winnerBanner = "",
			top3 = {
				{ id = 1, name = "Alice", length = 4 },
			},
		})
		t.expect(banner.Visible).toBe(false)
		t.expect(board:FindFirstChild("Row1").Text).toBe("1. Alice - 4")
		t.expect(board:FindFirstChild("Row2").Visible).toBe(false)
		t.expect(board:FindFirstChild("Row3").Visible).toBe(false)
	end)
end)
