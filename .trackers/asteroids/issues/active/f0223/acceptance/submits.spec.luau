--!strict
-- f0223 AC3: Submits opens Boards with HiscoreGames.asteroids.prefix ("Asteroids"), submits finished runs
-- (score, wave, revives, run) once per run through Hiscores.onStep(window = 0), sends Rank notifications to the
-- present player, and holds BindToClose via Hiscores.holdClose.
local HiscoreGames = require("@arcade/HiscoreGames")
local Hiscores = require("@arcade/Logic/Hiscores")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local gamePlace = place.load()

local function sourceAt(path: { string }): string
	local node: any = gamePlace
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	assert(node ~= nil, `no {table.concat(path, ".")}`)
	return node.Source
end

local function loadSubmits()
	local openedPrefix: string? = nil
	local submitted: { any } = {}
	local listener: ((string, number, number?, number?) -> ())? = nil
	local pendingBoards = 0
	local rankFires: { any } = {}
	local bindCloseFn: (() -> ())? = nil
	local waits: { number } = {}
	local remotesChildren: { [string]: any } = {}
	local playersById: { [number]: any } = {}

	local function makeRemote(name: string): any
		return {
			Name = name,
			Parent = nil,
			FireClient = function(_: any, player: any, ...: any)
				table.insert(rankFires, { player = player, args = table.pack(...) })
			end,
		}
	end

	local remotes = {
		Name = "Remotes",
		FindFirstChild = function(_: any, name: string): any
			return remotesChildren[name]
		end,
		WaitForChild = function(_: any, name: string): any
			return remotesChildren[name]
		end,
	}

	local asteroidsFolder = {
		Name = "Asteroids",
		FindFirstChild = function(_: any, name: string): any
			return if name == "Remotes" then remotes else nil
		end,
		WaitForChild = function(_: any, name: string): any
			assert(name == "Remotes", `expected Remotes under Asteroids, got {name}`)
			return remotes
		end,
	}

	local ReplicatedStorage = {
		FindFirstChild = function(_: any, name: string): any
			return if name == "Asteroids" then asteroidsFolder else nil
		end,
		WaitForChild = function(_: any, name: string): any
			assert(name == "Asteroids", `expected Asteroids folder, got {name}`)
			return asteroidsFolder
		end,
	}

	local Players = {
		GetPlayerByUserId = function(_: any, id: number): any
			return playersById[id]
		end,
	}

	local fakeBoards = {
		open = function(prefix: string): any
			openedPrefix = prefix
			return {
				submit = function(
					userId: string,
					name: string,
					score: number,
					level: number,
					revives: number,
					run: number
				)
					table.insert(submitted, {
						userId = userId,
						name = name,
						score = score,
						level = level,
						revives = revives,
						run = run,
					})
				end,
				pending = function(): number
					return pendingBoards
				end,
				listen = function(fn: any)
					listener = fn
				end,
			}
		end,
	}

	local fakeInstance = {
		new = function(className: string): any
			if className == "Folder" then
				return remotes
			elseif className == "RemoteEvent" then
				local r = makeRemote("")
				return setmetatable(r, {
					__newindex = function(self: any, k: string, v: any)
						rawset(self, k, v)
						if k == "Parent" and v == remotes and self.Name ~= "" then
							remotesChildren[self.Name] = self
						end
					end,
				})
			end
			error(`unexpected Instance.new({className})`, 2)
		end,
	}

	local fakeGame = {
		GetService = function(_: any, name: string): any
			if name == "Players" then
				return Players
			elseif name == "ReplicatedStorage" then
				return ReplicatedStorage
			end
			error(`unexpected service {name}`, 2)
		end,
		BindToClose = function(_: any, fn: () -> ())
			bindCloseFn = fn
		end,
	}

	local fakeTask = {
		wait = function(s: number): number
			table.insert(waits, s)
			if #waits >= 2 then
				pendingBoards = 0
			end
			return s
		end,
	}

	local env = {
		game = fakeGame,
		Instance = fakeInstance,
		task = fakeTask,
		tonumber = tonumber,
		tostring = tostring,
		type = type,
		table = table,
		error = error,
		require = function(spec: string): any
			if spec == "@game/ServerStorage/Arcade/Boards" then
				return fakeBoards
			elseif spec == "@game/ReplicatedStorage/Arcade/HiscoreGames" then
				return HiscoreGames
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Hiscores" then
				return Hiscores
			end
			error(`unexpected require {spec}`, 2)
		end,
	}

	local src = sourceAt({ "ServerStorage", "Games", "asteroids", "Submits" })
	local chunk = luau.load(src, { debugName = "Submits", environment = env :: any })
	local Submits = chunk()
	assert(openedPrefix == nil, "Submits must not call Boards.open at load time")
	assert(bindCloseFn == nil, "Submits must not call BindToClose at load time")
	return {
		Submits = Submits,
		openedPrefix = function(): string?
			return openedPrefix
		end,
		submitted = submitted,
		listener = function()
			return listener
		end,
		rankFires = rankFires,
		bindClose = function()
			return bindCloseFn
		end,
		waits = waits,
		setPendingBoards = function(n: number)
			pendingBoards = n
		end,
		setPlayer = function(id: number, p: any)
			playersById[id] = p
		end,
	}
end

return t.spec("f0223 submits", function(it)
	it("opens Boards with HiscoreGames.asteroids.prefix and binds close", function()
		local h = loadSubmits()
		h.Submits.start()
		t.expect(h.openedPrefix()).toBe("Asteroids")
		t.expect(h.bindClose() ~= nil).toBe(true)
	end)

	it("submits score, wave, and revives once per run and drops immediately when away", function()
		local h = loadSubmits()
		h.Submits.start()
		local player = { UserId = 42, DisplayName = "Pilot Ace", Name = "ace42", Parent = {} }
		local key = {}
		h.Submits.ready(key, player)
		t.expect(h.Submits.pending()).toBe(1)

		-- Offer event does not submit
		t.expect(h.Submits.step(key, { { kind = "Offer", ticks = 600 } }, true)).toBe(true)
		t.expect(#h.submitted).toBe(0)

		-- GameOver submits once
		local over = { kind = "GameOver", score = 1500, level = 4, revives = 2 }
		t.expect(h.Submits.step(key, { over }, true)).toBe(true)
		t.expect(#h.submitted).toBe(1)
		t.expect(h.submitted[1]).toEqual({
			userId = "42",
			name = "Pilot Ace",
			score = 1500,
			level = 4,
			revives = 2,
			run = 1,
		})

		-- Duplicate GameOver does not submit twice
		t.expect(h.Submits.step(key, { over }, true)).toBe(true)
		t.expect(#h.submitted).toBe(1)

		-- Departed player drops immediately (window = 0)
		t.expect(h.Submits.step(key, {}, false)).toBe(false)
		t.expect(h.Submits.pending()).toBe(0)
	end)

	it("forwards rank and miss notifications only to a present player", function()
		local h = loadSubmits()
		h.Submits.start()
		local fn = h.listener()
		assert(fn ~= nil, "listener registered")
		local p: any = { UserId = 7, Parent = {} }
		h.setPlayer(7, p)
		fn("7", 1, 3, nil)
		t.expect(#h.rankFires).toBe(1)
		t.expect(h.rankFires[1].player).toBe(p)
		t.expect(h.rankFires[1].args[1]).toBe(1)
		t.expect(h.rankFires[1].args[2]).toBe(3)
		t.expect(h.rankFires[1].args[3]).toBe(nil)

		-- Departed player receives nothing
		p.Parent = nil
		fn("7", 2, nil, 10)
		t.expect(#h.rankFires).toBe(1)
	end)

	it("holds BindToClose while boards writes are pending", function()
		local h = loadSubmits()
		h.Submits.start()
		h.setPendingBoards(1)
		h.Submits.close()
		t.expect(#h.waits >= 1).toBe(true)
		t.expect(h.waits[1]).toBe(0.25)
	end)
end)
