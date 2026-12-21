--!strict
-- c0198 AC2: Submits, Ranks and lobby/server/Boards wire arcade's Boards.open(HiscoreGames.pickman.prefix)
-- (prefix "", preserving Pickman's Hiscores, HiscoreEntries and HiscoreTop stores).
-- Adapter wiring cases inject a canary HiscoreGames prefix so hard-coded Boards.open("") or a wrong game key fails;
-- Ranks uses tests/lib/layout so the spec passes on both today's layout and f0568's Pickman.Remotes layout.
local HiscoreGames = require("@arcade/HiscoreGames")
local Hiscores = require("@arcade/Logic/Hiscores")
local fs = require("@lune/fs")
local layout = require("@tests/lib/layout")
local luau = require("@lune/luau")
local t = require("@tests/lib/t")

local ARCADE_HISCORES = "@game/ReplicatedStorage/Arcade/Logic/Hiscores"
local ARCADE_GAMES = "@game/ReplicatedStorage/Arcade/HiscoreGames"
local ARCADE_BOARDS = "@game/ServerStorage/Arcade/Boards"
local CANARY_GAMES = {
	pickman = { prefix = "Canary", progress = "Level" },
	snake = { prefix = "Snake", progress = "Map" },
}

local function stripped(path: string): string
	return string.gsub(fs.readFile(path), "%-%-[^\n]*", "")
end

local function makeRemote(name: string): any
	local remote: any = {
		Name = name,
		ClassName = "RemoteEvent",
		Parent = nil,
		toClient = {},
		OnServerEvent = { fns = {} },
		FireClient = function(self: any, player: any, ...: any)
			table.insert(self.toClient, { player = player, args = { ... } })
		end,
	}
	return remote
end

local function makeRemotesFolder(): any
	local children: { [string]: any } = {}
	return {
		WaitForChild = function(_: any, name: string): any
			return children[name]
		end,
		FindFirstChild = function(_: any, name: string): any
			return children[name]
		end,
		attach = function(name: string, obj: any)
			children[name] = obj
		end,
	}
end

return t.spec("c0198 Pickman adapters wired to arcade Boards", function(it)
	it("HiscoreGames.pickman keeps Pickman's exact existing store names", function()
		t.expect(HiscoreGames.pickman.prefix).toBe("")
		t.expect(HiscoreGames.pickman.progress).toBe("Level")
		local names = Hiscores.names(HiscoreGames.pickman.prefix)
		t.expect(names.ordered).toBe("Hiscores")
		t.expect(names.companion).toBe("HiscoreEntries")
		t.expect(names.top).toBe("HiscoreTop")
	end)

	it(
		"Submits opens HiscoreGames.pickman.prefix, exports ready/step/pending/close, passes (userId,name,score,level,revives,run), and waits on boards.pending",
		function()
			local opened: { string } = {}
			local submits: { { n: number, args: { any } } } = {}
			local drives = 0
			local waited = 0
			local store = {
				submit = function(...: any)
					table.insert(submits, { n = select("#", ...), args = { ... } })
					drives += 1
				end,
				pending = function(): number
					return drives
				end,
			}
			local modules: { [string]: any } = {
				[ARCADE_HISCORES] = Hiscores,
				[ARCADE_GAMES] = CANARY_GAMES,
				[ARCADE_BOARDS] = {
					open = function(prefix: string): any
						table.insert(opened, prefix)
						return store
					end,
				},
			}
			local env: { [string]: any } = {
				game = { BindToClose = function() end },
				task = {
					wait = function(s: number?): number
						waited += 1
						drives = 0
						return s or 0.25
					end,
				},
				require = function(spec: string): any
					local found = modules[spec]
					assert(found ~= nil, `unexpected require: {spec}`)
					return found
				end,
			}
			local Submits = luau.load(fs.readFile("src/server/Submits.luau"), {
				environment = env,
				debugName = "Submits",
			})() :: any
			t.expect(opened).toEqual({ "Canary" })
			local exports: { string } = {}
			for k in Submits do
				table.insert(exports, k)
			end
			table.sort(exports)
			t.expect(exports).toEqual({ "close", "pending", "ready", "step" })

			-- step with here = false so each completed session drops immediately, leaving only boards.pending() > 0
			local s = {}
			local p: any = { UserId = 7, DisplayName = "  Ada\n", Name = "ada_raw" }
			Submits.ready(s, p)
			local kept1 = Submits.step(
				s,
				{ { kind = "GameOver", score = 900, level = 3, lives = 6, revives = 2 } },
				false
			)
			t.expect(kept1).toBe(false)
			t.expect(#submits).toBe(1)
			t.expect(submits[1].n).toBe(6)
			t.expect(submits[1].args).toEqual({ "7", "Ada", 900, 3, 2, 1 } :: { any })

			local s2 = {}
			Submits.ready(s2, { UserId = 8, DisplayName = "", Name = "Bea" })
			local kept2 =
				Submits.step(s2, { { kind = "GameOver", score = 100, level = 1, lives = 3 } }, false)
			t.expect(kept2).toBe(false)
			t.expect(#submits).toBe(2)
			t.expect(submits[2].args).toEqual({ "8", "Bea", 100, 1, 0, 1 } :: { any })

			-- close holds exactly once while Submits.pending() == 0 and boards.pending() > 0
			t.expect(Submits.pending()).toBe(0)
			t.expect(drives).toBe(2)
			Submits.close()
			t.expect(waited).toBe(1)

			-- close does not wait when both Submits.pending() and boards.pending() are 0
			t.expect(drives).toBe(0)
			Submits.close()
			t.expect(waited).toBe(1)
		end
	)

	it("Submits drops a departed run after Hiscores.LEAVE_STEPS steps", function()
		local modules: { [string]: any } = {
			[ARCADE_HISCORES] = Hiscores,
			[ARCADE_GAMES] = CANARY_GAMES,
			[ARCADE_BOARDS] = {
				open = function(): any
					return {
						submit = function() end,
						pending = function(): number
							return 0
						end,
					}
				end,
			},
		}
		local env: { [string]: any } = {
			game = { BindToClose = function() end },
			task = {
				wait = function(): number
					return 0.25
				end,
			},
			require = function(spec: string): any
				return assert(modules[spec], `unexpected require: {spec}`)
			end,
		}
		local Submits = luau.load(fs.readFile("src/server/Submits.luau"), {
			environment = env,
			debugName = "Submits",
		})() :: any
		local s = {}
		Submits.ready(s, { UserId = 9, DisplayName = "Cy", Name = "Cy" })
		for _ = 1, Hiscores.LEAVE_STEPS - 1 do
			t.expect(Submits.step(s, {}, false)).toBe(true)
		end
		t.expect(Submits.step(s, {}, false)).toBe(false)
	end)

	it(
		"Ranks opens HiscoreGames.pickman.prefix, creates Rank under Remotes, and forwards rank or miss only to present players",
		function()
			local opened: { string } = {}
			local remotes = makeRemotesFolder()
			local pickmanLayout = layout.get()
			local made: { [string]: any } = {}
			local players: { [number]: any } = {
				[1] = { UserId = 1, Parent = {} },
				[2] = { UserId = 2, Parent = nil },
			}
			local callback: ((string, number, number?, number?) -> ())? = nil
			local modules: { [string]: any } = {
				[ARCADE_GAMES] = CANARY_GAMES,
				[ARCADE_BOARDS] = {
					open = function(prefix: string): any
						table.insert(opened, prefix)
						return {
							listen = function(fn: any)
								callback = fn
							end,
						}
					end,
				},
			}
			local env: { [string]: any } = {
				game = {
					GetService = function(_: any, name: string): any
						if name == "Players" then
							return {
								GetPlayerByUserId = function(_: any, id: number): any
									return players[id]
								end,
							}
						elseif name == "ReplicatedStorage" then
							return {
								WaitForChild = function(_: any, child: string): any
									local want = if pickmanLayout.namespaced then "Pickman" else "Remotes"
									assert(child == want, `expected WaitForChild("{want}"), got "{child}"`)
									return layout.nest(pickmanLayout, child, remotes)
								end,
							}
						end
						error(`unexpected service: {name}`)
					end,
				},
				Instance = {
					new = function(className: string): any
						assert(className == "RemoteEvent", `expected RemoteEvent, got {className}`)
						local r = makeRemote("")
						return setmetatable({}, {
							__index = r,
							__newindex = function(_: any, k: string, v: any)
								r[k] = v
								if k == "Parent" and v == remotes then
									made[r.Name] = r
								end
							end,
						})
					end,
				},
				require = function(spec: string): any
					return assert(modules[spec], `unexpected require: {spec}`)
				end,
			}
			local Ranks = luau.load(fs.readFile("src/server/Ranks.luau"), {
				environment = env,
				debugName = "Ranks",
			})() :: any
			Ranks.start()
			t.expect(opened).toEqual({ "Canary" })
			t.expect(made.Rank ~= nil).toBe(true)
			t.expect(callback ~= nil).toBe(true);
			(callback :: any)("1", 2, 3, nil);
			(callback :: any)("1", 3, nil, 10);
			(callback :: any)("2", 1, 1, nil);
			(callback :: any)("99", 1, 1, nil)
			t.expect(#made.Rank.toClient).toBe(2)
			t.expect(made.Rank.toClient[1].args).toEqual({ 2, 3, nil } :: { any })
			t.expect(made.Rank.toClient[2].args).toEqual({ 3, nil, 10 } :: { any })
		end
	)

	it(
		"lobby/server/Boards creates Board under Remotes, serves via arcade Boards using HiscoreGames.pickman.prefix, and holds no store code",
		function()
			local opened: { string } = {}
			local servedRemote: any = nil
			local remotes = makeRemotesFolder()
			local made: { [string]: any } = {}
			local modules: { [string]: any } = {
				[ARCADE_GAMES] = CANARY_GAMES,
				[ARCADE_BOARDS] = {
					open = function(prefix: string): any
						table.insert(opened, prefix)
						return {
							serve = function(remote: any)
								servedRemote = remote
							end,
						}
					end,
				},
			}
			local env: { [string]: any } = {
				game = {
					GetService = function(_: any, name: string): any
						assert(name == "ReplicatedStorage", `unexpected service: {name}`)
						return {
							WaitForChild = function(_: any, child: string): any
								assert(child == "Remotes", `expected WaitForChild("Remotes"), got "{child}"`)
								return remotes
							end,
						}
					end,
				},
				Instance = {
					new = function(className: string): any
						assert(className == "RemoteEvent", `expected RemoteEvent, got {className}`)
						local r = makeRemote("")
						return setmetatable({}, {
							__index = r,
							__newindex = function(_: any, k: string, v: any)
								r[k] = v
								if k == "Parent" and v == remotes then
									made[r.Name] = r
								end
							end,
						})
					end,
				},
				require = function(spec: string): any
					return assert(modules[spec], `unexpected require: {spec}`)
				end,
			}
			local Boards = luau.load(fs.readFile("src/lobby/server/Boards.luau"), {
				environment = env,
				debugName = "Boards",
			})() :: any
			Boards.start()
			t.expect(opened).toEqual({ "Canary" })
			t.expect(made.Board ~= nil).toBe(true)
			t.expect(servedRemote ~= nil).toBe(true)
			t.expect(servedRemote.Name).toBe("Board")

			local src = stripped("src/lobby/server/Boards.luau")
			for _, banned in { "DataStore", "SetAsync", "UpdateAsync", "HiscoreStore", "AdvanceToNextPage" } do
				t.expect((string.find(src, banned, 1, true))).toBe(nil)
			end
		end
	)
end)
