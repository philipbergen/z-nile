--!strict
-- Narrowed by c0561: GetAttribute stub also answers GamesPlaceId and GamesHosted.
-- f0207 AC2: portal server adapter (ServerScriptService.Server.Cards) free-game countdown behavior on a stub server.
-- Sends per-player relative `wait` seconds computed from `PaidPlay.status(record, os.time()).nextFree - os.time()`,
-- recomputes `wait` as server `os.time()` advances across sends, flips to `free = true` once `os.time() >= nextFree`,
-- preserves `nextFree` on a first busy read, clears `wait` on down/second busy/free/unpublished, and isolates players.
local PaidPlay = require("@arcade/Logic/PaidPlay")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local SOURCE = (built :: any)
	:GetService("ServerScriptService")
	:FindFirstChild("Server")
	:FindFirstChild("Cards").Source

type Signal = { Connect: (any, (...any) -> ()) -> any, fire: (...any) -> () }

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

local function world(attributes: { [string]: any }): any
	local w: any = {
		sent = {},
		reads = {},
		errors = {},
		players = {},
		timers = {},
		clock = 5,
		now = 1000000,
	}

	local function spawn(fn: (...any) -> (), ...: any)
		local co = coroutine.create(fn)
		local ok, err = coroutine.resume(co, ...)
		if not ok then
			table.insert(w.errors, tostring(err))
		end
	end

	local function signal(): Signal
		local fns: { (...any) -> () } = {}
		return {
			Connect = function(_: any, fn: (...any) -> ()): any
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

	local remote: any = { OnServerEvent = signal(), Name = "Cards", ClassName = "RemoteEvent" }
	remote.FireClient = function(_: any, player: any, ...: any)
		table.insert(w.sent, { player = player, args = table.pack(...) })
	end
	remote.FireAllClients = function()
		table.insert(w.errors, "FireAllClients: every answer is one player's")
	end
	local remotes: any = {
		Name = "Remotes",
		WaitForChild = function(_: any, name: string): any
			assert(name == "Cards", name)
			return remote
		end,
		FindFirstChild = function(_: any, name: string): any
			return if name == "Cards" then remote else nil
		end,
	}
	local playersService: any = { PlayerRemoving = signal(), PlayerAdded = signal() }
	local services: { [string]: any } = {
		Players = playersService,
		ReplicatedStorage = {
			WaitForChild = function(_: any, name: string): any
				assert(name == "Remotes", name)
				return remotes
			end,
			FindFirstChild = function(_: any, name: string): any
				return if name == "Remotes" then remotes else nil
			end,
		},
		ServerScriptService = {
			GetAttribute = function(_: any, name: string): any
				-- the shared game place (f0550, c0561): the games with a per-game id are the hosted ones
				if name == "GamesPlaceId" then
					return 200
				elseif name == "GamesHosted" then
					local names = {}
					for _, n in { "pickman", "snake", "invaders", "asteroids" } do
						local id =
							attributes[string.upper(string.sub(n, 1, 1)) .. string.sub(n, 2) .. "PlaceId"]
						if type(id) == "number" and id > 0 then
							table.insert(names, n)
						end
					end
					return table.concat(names, ",")
				end
				return attributes[name]
			end,
		},
	}

	local wallet: any = standin()
	wallet.WAIT_SECONDS = 7
	wallet.RETRY_SECONDS = 11
	wallet.READ_SECONDS = 50
	wallet.read = function(player: any, name: string): (any, any)
		table.insert(w.reads, { player = player, name = name, co = coroutine.running(), done = false })
		return coroutine.yield()
	end

	local env: { [string]: any } = {}
	env.game = {
		GetService = function(_: any, name: string): any
			return services[name] or standin()
		end,
	}
	env.task = {
		spawn = spawn,
		defer = spawn,
		delay = function(seconds: number, fn: (...any) -> (), ...: any)
			table.insert(
				w.timers,
				{ at = w.clock + seconds, fn = fn, args = table.pack(...), wait = seconds }
			)
		end,
		wait = function()
			return 0
		end,
	}
	env.os = {
		time = function(): number
			return w.now
		end,
		clock = function(): number
			return w.clock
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

	w.Cards = luau.load(SOURCE, { debugName = "Cards", environment = env })()

	function w.join(name: string, id: number): any
		local p: any = { Name = name, UserId = id, Parent = playersService }
		table.insert(w.players, p)
		playersService.PlayerAdded.fire(p)
		return p
	end
	function w.ask(p: any, ...: any)
		remote.OnServerEvent.fire(p, ...)
	end
	function w.answer(p: any, name: string, record: any, reason: any)
		for _, r in w.reads do
			if r.player == p and r.name == name and not r.done then
				r.done = true
				local ok, err = coroutine.resume(r.co, record, reason)
				if not ok then
					table.insert(w.errors, tostring(err))
				end
				return
			end
		end
		error(`no read of {name} waiting`)
	end
	function w.advance(seconds: number)
		local stop = w.clock + seconds
		while true do
			local due: any = nil
			for _, tm in w.timers do
				if not tm.ran and tm.at <= stop and (due == nil or tm.at < due.at) then
					due = tm
				end
			end
			if due == nil then
				break
			end
			due.ran = true
			w.clock = due.at
			spawn(due.fn, table.unpack(due.args, 1, due.args.n))
		end
		w.clock = stop
	end
	function w.last(p: any): any
		for i = #w.sent, 1, -1 do
			if w.sent[i].player == p then
				return w.sent[i].args[1]
			end
		end
		error("no answer sent to player")
	end
	return w
end

local function playedAt(instant: number): any
	return PaidPlay.record({ free = instant, plays = 0, continues = 0, receipts = {} })
end

local function fresh(): any
	return PaidPlay.record(nil)
end

return t.spec("f0207 server", function(it)
	it("sends remaining wait from PaidPlay.status and recomputes as server time advances", function()
		local w = world({ PickmanPlaceId = 101, SnakePlaceId = 102 })
		w.Cards.start()
		local p = w.join("p", 1)
		w.ask(p)
		-- played 600s ago: 3000s remaining (relative seconds, never raw Unix timestamp)
		w.answer(p, "pickman", playedAt(w.now - 600))
		local s1 = w.last(p)
		t.expect(s1.pickman.free).toBe(false)
		t.expect(s1.pickman.wait).toBe(3000)
		-- 25s pass on the server before snake's read finishes: pickman's wait drops to 2975
		w.now += 25
		w.answer(p, "snake", fresh())
		local s2 = w.last(p)
		t.expect(s2.pickman.free).toBe(false)
		t.expect(s2.pickman.wait).toBe(2975)
		t.expect(s2.snake.free).toBe(true)
		t.expect(s2.snake.wait).toBe(nil)
		t.expect(s2.invaders.published).toBe(false)
		t.expect(s2.invaders.wait).toBe(nil)
		t.expect(#w.errors).toBe(0)
	end)

	it("flips to free when server time reaches nextFree and clears wait on failure", function()
		local w = world({ PickmanPlaceId = 101, SnakePlaceId = 102 })
		w.Cards.start()
		local p = w.join("p", 1)
		w.ask(p)
		w.answer(p, "pickman", playedAt(w.now - (PaidPlay.FREE_SECONDS - 10)))
		t.expect(w.last(p).pickman.wait).toBe(10)
		-- advance server time by 10s so pickman's free hour is now due when snake finishes
		w.now += 10
		w.answer(p, "snake", nil, "down")
		local s = w.last(p)
		t.expect(s.pickman.free).toBe(true)
		t.expect(s.pickman.wait).toBe(nil)
		t.expect(s.snake.free).toBe(false)
		t.expect(s.snake.wait).toBe(nil)
		t.expect(#w.errors).toBe(0)
	end)

	it("preserves nextFree on a first busy read and clears it on a second busy or down read", function()
		local w = world({ PickmanPlaceId = 101 })
		w.Cards.start()
		local p = w.join("p", 1)
		w.ask(p)
		w.answer(p, "pickman", playedAt(w.now - 100))
		t.expect(w.last(p).pickman.wait).toBe(3500)
		w.advance(1)
		w.now += 5
		w.ask(p)
		w.answer(p, "pickman", nil, "busy")
		-- first busy preserves the known countdown, updated to new server time
		t.expect(w.last(p).pickman.free).toBe(false)
		t.expect(w.last(p).pickman.wait).toBe(3495)
		-- second busy is a failure: clears wait
		w.advance(7)
		w.answer(p, "pickman", nil, "busy")
		t.expect(w.last(p).pickman.free).toBe(false)
		t.expect(w.last(p).pickman.wait).toBe(nil)
	end)

	it("isolates per-player countdowns", function()
		local w = world({ PickmanPlaceId = 101 })
		w.Cards.start()
		local a, b = w.join("a", 1), w.join("b", 2)
		w.ask(a)
		w.ask(b)
		w.answer(a, "pickman", playedAt(w.now - 1000))
		w.answer(b, "pickman", playedAt(w.now - 3000))
		t.expect(w.last(a).pickman.wait).toBe(2600)
		t.expect(w.last(b).pickman.wait).toBe(600)
	end)
end)
