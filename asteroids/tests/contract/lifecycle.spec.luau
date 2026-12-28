--!strict
-- Contract spec for joint f0222+f0223 lifecycle wiring across real src/server/init.luau and
-- src/client/init.luau with real Asteroids modules (R0562 final-review-001 F2).
local Classic = require("@logic/Classic")
local CockpitInput = require("@logic/CockpitInput")
local CockpitSession = require("@logic/CockpitSession")
local CockpitSnapshot = require("@logic/CockpitSnapshot")
local Config = require("@shared/Config")
local Field = require("@logic/Field")
local HiscoreGames = require("@arcade/HiscoreGames")
local Hiscores = require("@arcade/Logic/Hiscores")
local Look = require("@arcade/Logic/Look")
local Outcome = require("@logic/Outcome")
local Pad = require("@arcade/Logic/Pad")
local PaidPlay = require("@arcade/Logic/PaidPlay")
local Places = require("@arcade/Places")
local Radar = require("@logic/Radar")
local RearDanger = require("@logic/RearDanger")
local Remotes = require("@shared/RemoteNames")
local Tiling = require("@logic/Tiling")
local Touch = require("@arcade/Logic/Touch")
local Travel = require("@arcade/Logic/Travel")
local TwoPlayer = require("@logic/TwoPlayer")
local fs = require("@lune/fs")
local luau = require("@lune/luau")
local t = require("@tests/lib/t")

local function makeSignal(): any
	local fns: { (...any) -> () } = {}
	return {
		fns = fns,
		Connect = function(_: any, fn: (...any) -> ())
			table.insert(fns, fn)
			return { Disconnect = function() end }
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				local ok, err = coroutine.resume(coroutine.create(fn), ...)
				if not ok then
					error(err, 0)
				end
			end
		end,
	}
end

local function makeEnum(): any
	return setmetatable({}, {
		__index = function(self: any, group: string): any
			local tbl = setmetatable({}, {
				__index = function(gs: any, name: string): any
					local v = { Name = name, Group = group }
					rawset(gs, name, v)
					return v
				end,
			})
			rawset(self, group, tbl)
			return tbl
		end,
	})
end

local function makeServerRig(mode: string)
	local remotesChildren: { [string]: any } = {}
	local sentByRemote: { [string]: { { player: any, args: { any } } } } = {}
	local function makeRemote(name: string): any
		sentByRemote[name] = {}
		local r: any = {
			Name = name,
			ClassName = "RemoteEvent",
			OnServerEvent = makeSignal(),
			FireClient = function(_: any, p: any, ...: any)
				table.insert(sentByRemote[name], { player = p, args = { ... } })
			end,
		}
		return r
	end
	remotesChildren.Ready = makeRemote("Ready")
	remotesChildren.Input = makeRemote("Input")
	remotesChildren.Snapshot = makeRemote("Snapshot")

	local remotesFolder: any = {
		Name = "Remotes",
		FindFirstChild = function(_: any, n: string): any
			return remotesChildren[n]
		end,
		WaitForChild = function(_: any, n: string): any
			return remotesChildren[n]
		end,
	}
	local astFolder: any = {
		Name = "Asteroids",
		FindFirstChild = function(_: any, n: string): any
			return if n == "Remotes" then remotesFolder else nil
		end,
		WaitForChild = function(_: any, _n: string): any
			return remotesFolder
		end,
	}
	local rs: any = {
		FindFirstChild = function(_: any, n: string): any
			return if n == "Asteroids" then astFolder else nil
		end,
		WaitForChild = function(_: any, _n: string): any
			return astFolder
		end,
	}

	local heartbeat = makeSignal()
	local removing = makeSignal()
	local added = makeSignal()
	local initFailed = makeSignal()
	local teleports: { { dest: number, players: { any } } } = {}
	local submissions: { any } = {}
	local playersById: { [number]: any } = {}
	local admittedSet: { [any]: boolean } = {}
	local admitListeners: { (any) -> () } = {}
	local heldRevives: { [any]: boolean } = {}
	local capturedSessions: { any } = {}

	local wrappedSession = setmetatable({}, { __index = CockpitSession })
	wrappedSession.new = function(m: CockpitSession.Mode, cap: number, seed: number)
		local s = CockpitSession.new(m, cap, seed)
		table.insert(capturedSessions, s)
		return s
	end

	local fakeBoards = {
		open = function(prefix: string)
			t.expect(prefix).toBe("Asteroids")
			return {
				submit = function(
					uid: string,
					name: string,
					score: number,
					level: number,
					rev: number,
					run: number
				)
					table.insert(submissions, {
						userId = uid,
						name = name,
						score = score,
						level = level,
						revives = rev,
						run = run,
					})
				end,
				pending = function()
					return 0
				end,
				listen = function() end,
			}
		end,
	}

	local fakeEnv: { [string]: any } = {}
	local moduleCache: { [string]: any } = {}
	local function loadAdapter(path: string): any
		if moduleCache[path] == nil then
			local env = table.clone(fakeEnv)
			moduleCache[path] = luau.load(fs.readFile(path), { debugName = path, environment = env })()
		end
		return moduleCache[path]
	end

	fakeEnv = {
		game = {
			GetService = function(_: any, name: string): any
				if name == "ReplicatedStorage" then
					return rs
				elseif name == "Players" then
					return {
						PlayerRemoving = removing,
						PlayerAdded = added,
						GetPlayers = function()
							local list = {}
							for _, p in playersById do
								table.insert(list, p)
							end
							return list
						end,
						GetPlayerByUserId = function(_: any, id: number)
							return playersById[id]
						end,
					}
				elseif name == "RunService" then
					return {
						Heartbeat = heartbeat,
						IsStudio = function()
							return false
						end,
					}
				elseif name == "ServerScriptService" then
					return {
						GetAttribute = function(_: any, k: string): any
							return if k == "PortalPlaceId" then 777 else nil
						end,
					}
				elseif name == "TeleportService" then
					return {
						TeleportInitFailed = initFailed,
						TeleportAsync = function(_: any, dest: number, players: { any })
							table.insert(teleports, { dest = dest, players = players })
						end,
					}
				end
				error(`unexpected service {name}`)
			end,
			BindToClose = function() end,
		},
		Instance = {
			new = function(cls: string): any
				assert(cls == "RemoteEvent", cls)
				local r = makeRemote("")
				return setmetatable(r, {
					__newindex = function(self: any, k: string, v: any)
						rawset(self, k, v)
						if k == "Parent" and v == remotesFolder and self.Name ~= "" then
							remotesChildren[self.Name] = self
						end
					end,
				})
			end,
		},
		os = os,
		math = math,
		table = table,
		string = string,
		type = type,
		tostring = tostring,
		tonumber = tonumber,
		pairs = pairs,
		ipairs = ipairs,
		next = next,
		pcall = pcall,
		error = error,
		assert = assert,
		warn = function() end,
		coroutine = coroutine,
		task = {
			spawn = function(fn: (...any) -> (), ...: any)
				local ok, err = coroutine.resume(coroutine.create(fn), ...)
				if not ok then
					error(err, 0)
				end
			end,
			delay = function() end,
			wait = function()
				return 0.25
			end,
		},
		require = function(spec: string): any
			if spec == "@self/Submits" then
				return loadAdapter("src/server/Submits.luau")
			elseif spec == "@self/Revives" then
				return loadAdapter("src/server/Revives.luau")
			elseif spec == "@self/Returns" then
				return loadAdapter("src/server/Returns.luau")
			elseif spec == "@game/ServerStorage/Arcade/Boards" then
				return fakeBoards
			elseif spec == "@game/ServerStorage/Arcade/Receipts" then
				return {
					start = function()
						return true
					end,
					ask = function()
						return true
					end,
				}
			elseif spec == "@game/ServerStorage/Arcade/Wallet" then
				return {
					USE_SECONDS = 6,
					mode = function()
						return "live"
					end,
					arrive = function()
						return "play", "free"
					end,
					read = function(p: any)
						return {
							free = nil,
							plays = 0,
							revives = if heldRevives[p] then 1 else 0,
							receipts = {},
						}
					end,
					useRevive = function(p: any)
						if heldRevives[p] then
							heldRevives[p] = false
							return true
						end
						return false
					end,
					refund = function(p: any)
						heldRevives[p] = true
						return true
					end,
				}
			elseif spec == "@game/ReplicatedStorage/Arcade/HiscoreGames" then
				return HiscoreGames
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Hiscores" then
				return Hiscores
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/PaidPlay" then
				return PaidPlay
			elseif spec == "@game/ReplicatedStorage/Arcade/Places" then
				return Places
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Travel" then
				return Travel
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Classic" then
				return Classic
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/TwoPlayer" then
				return TwoPlayer
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/CockpitSession" then
				return wrappedSession
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/CockpitSnapshot" then
				return CockpitSnapshot
			elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Outcome" then
				return Outcome
			elseif spec == "@game/ReplicatedStorage/Asteroids/Config" then
				return Config
			elseif spec == "@game/ReplicatedStorage/Asteroids/RemoteNames" then
				return Remotes
			end
			error(`unexpected require {spec}`)
		end,
	}

	local Server = luau.load(fs.readFile("src/server/init.luau"), {
		debugName = "server/init.luau",
		environment = fakeEnv,
	})()
	Server.start({
		game = "asteroids",
		mode = mode,
		cap = if mode == "pair" then 2 else 8,
		admitted = function(p: any): boolean
			return admittedSet[p] == true and p.Parent ~= nil
		end,
		onAdmit = function(fn: (any) -> ())
			table.insert(admitListeners, fn)
		end,
	})

	local function admit(id: number, name: string): any
		local p = { UserId = id, Name = name, DisplayName = name, Parent = {}, Kick = function() end }
		playersById[id] = p
		admittedSet[p] = true
		for _, fn in table.clone(admitListeners) do
			fn(p)
		end
		remotesChildren.Ready.OnServerEvent.fire(p)
		return p
	end

	local function snapshotsFor(p: any): { CockpitSnapshot.Snapshot }
		local out = {}
		for _, m in sentByRemote.Snapshot do
			if m.player == p then
				table.insert(out, m.args[1])
			end
		end
		return out
	end

	return {
		session = function(): CockpitSession.Session
			return capturedSessions[1]
		end,
		admit = admit,
		heartbeat = heartbeat,
		removing = removing,
		remotes = remotesChildren,
		submissions = submissions,
		teleports = teleports,
		heldRevives = heldRevives,
		snapshotsFor = snapshotsFor,
	}
end

return t.spec("Joint lifecycle contract (F2)", function(it)
	it("runs solo gameover -> post-doneSent countdown -> revive -> decline submit -> ToPortal", function()
		local r = makeServerRig("solo")
		local p = r.admit(101, "SoloAce")
		local s = r.session()
		local seat = s.solo["101"]
		seat.run.score = 1500
		seat.run.wave = 3
		seat.run.phase = "gameover"

		-- Initial gameover pushes offer snapshot
		r.heartbeat.fire(1 / 60)
		local snaps1 = r.snapshotsFor(p)
		t.expect(#snaps1 >= 1).toBe(true)
		local last1 = snaps1[#snaps1]
		t.expect(last1.outcome ~= nil and last1.outcome.phase).toBe("offer")
		t.expect(last1.outcome ~= nil and last1.outcome.score).toBe(1500)
		t.expect(last1.outcome ~= nil and last1.outcome.wave).toBe(3)

		-- Post-doneSent countdown ticks push updated snapshot when displayed second drops
		local beforeTick = #r.snapshotsFor(p)
		for _ = 1, 15 do
			r.heartbeat.fire(1 / 15)
		end
		local afterTick = r.snapshotsFor(p)
		t.expect(#afterTick > beforeTick).toBe(true)
		local lastOffer = afterTick[#afterTick]
		t.expect(lastOffer.outcome ~= nil and lastOffer.outcome.phase).toBe("offer")
		t.expect(lastOffer.outcome ~= nil and lastOffer.outcome.timer < 600).toBe(true)

		-- Revive via held credit restores playing and pushes snapshot immediately
		r.heldRevives[p] = true
		local beforeRevive = #r.snapshotsFor(p)
		r.remotes.Revive.OnServerEvent.fire(p, "ask")
		local afterRevive = r.snapshotsFor(p)
		t.expect(#afterRevive > beforeRevive).toBe(true)
		local ro = afterRevive[#afterRevive].outcome
		t.expect(ro ~= nil and ro.phase).toBe("playing")
		t.expect(seat.run.revives).toBe(1)

		-- Second gameover declined submits once with (score, wave, revives = 1)
		seat.run.score = 2700
		seat.run.wave = 4
		seat.run.phase = "gameover"
		r.heartbeat.fire(1 / 60)
		r.remotes.Revive.OnServerEvent.fire(p, "decline")
		r.heartbeat.fire(1 / 60)
		t.expect(#r.submissions).toBe(1)
		t.expect(r.submissions[1]).toEqual({
			userId = "101",
			name = "SoloAce",
			score = 2700,
			level = 4,
			revives = 1,
			run = 1,
		})

		-- ToPortal teleports to PortalPlaceId (777)
		r.remotes.ToPortal.OnServerEvent.fire(p)
		t.expect(#r.teleports).toBe(1)
		t.expect(r.teleports[1].dest).toBe(777)
	end)

	it(
		"gives departed pair pilot an offer with m.wave and submits on leave while partner plays on",
		function()
			local r = makeServerRig("pair")
			local p1 = r.admit(1, "Alpha")
			local p2 = r.admit(2, "Bravo")
			local s = r.session()
			local m = s.pair :: TwoPlayer.Match
			m.wave = 5
			m.pilots[1].score = 900
			m.pilots[1].phase = "gameover"

			r.heartbeat.fire(1 / 60)
			local s1 = r.snapshotsFor(p1)
			t.expect(#s1 >= 1).toBe(true)
			local o1 = s1[#s1].outcome
			t.expect(o1 ~= nil and o1.phase).toBe("offer")
			t.expect(o1 ~= nil and o1.wave).toBe(5)
			t.expect(o1 ~= nil and o1.score).toBe(900)

			-- p1 disconnects during offer -> submits immediately; p2 keeps receiving playing snapshots
			p1.Parent = nil
			r.removing.fire(p1)
			t.expect(#r.submissions).toBe(1)
			t.expect(r.submissions[1].userId).toBe("1")
			t.expect(r.submissions[1].level).toBe(5)
			t.expect(r.submissions[1].score).toBe(900)

			local before2 = #r.snapshotsFor(p2)
			r.heartbeat.fire(1 / 60)
			r.heartbeat.fire(1 / 60)
			local after2 = r.snapshotsFor(p2)
			t.expect(#after2 > before2).toBe(true)
			local o2 = after2[#after2].outcome
			t.expect(o2 ~= nil and o2.phase).toBe("playing")
		end
	)

	it("routes snap.outcome through real OfferView and ReturnView while hiding View StatusOverlay", function()
		local Enum = makeEnum()
		local guis: { [string]: any } = {}
		local snapSig = makeSignal()
		local renderStepped = makeSignal()
		local function makeInst(cls: string): any
			local children: { [string]: any } = {}
			local obj: any = {
				ClassName = cls,
				Name = "",
				Text = "",
				Visible = true,
				DisplayOrder = 0,
				Transparency = 0,
				BackgroundTransparency = 0,
				Activated = makeSignal(),
				FindFirstChild = function(_: any, n: string): any
					return children[n]
				end,
				GetChildren = function()
					return {}
				end,
			}
			local proxy = setmetatable({}, {
				__index = function(_: any, k: string): any
					return rawget(obj, k)
				end,
				__newindex = function(self: any, k: string, v: any)
					rawset(obj, k, v)
					if k == "Parent" and v ~= nil then
						if rawget(v, "__isPlayerGui") then
							guis[rawget(obj, "Name") :: string] = self
						elseif type(v) == "table" and v.children then
							v.children[rawget(obj, "Name")] = self
						end
					elseif k == "Name" and rawget(obj, "Parent") ~= nil then
						local p: any = rawget(obj, "Parent")
						if type(p) == "table" then
							if rawget(p, "__isPlayerGui") then
								guis[v] = self
							elseif p.children then
								p.children[v] = self
							end
						end
					end
				end,
			})
			rawset(obj, "children", children)
			return proxy
		end

		local remotesFolder = {
			WaitForChild = function(_: any, n: string): any
				if n == "Snapshot" then
					return { OnClientEvent = snapSig }
				elseif n == "Ready" then
					return { FireServer = function() end }
				elseif n == "Input" then
					return { FireServer = function() end }
				elseif n == "Revive" or n == "ToPortal" then
					return { FireServer = function() end }
				end
				return { OnClientEvent = makeSignal() }
			end,
		}
		local astFolder = {
			WaitForChild = function()
				return remotesFolder
			end,
		}
		local rs = {
			WaitForChild = function()
				return astFolder
			end,
		}
		local playerGui: any = { __isPlayerGui = true }
		local fakeEnv: { [string]: any } = {}
		local cache: { [string]: any } = {}
		local function loadMod(path: string): any
			if cache[path] == nil then
				cache[path] =
					luau.load(fs.readFile(path), { debugName = path, environment = table.clone(fakeEnv) })()
			end
			return cache[path]
		end
		fakeEnv = {
			Enum = Enum,
			workspace = {
				CurrentCamera = {
					CameraType = Enum.CameraType.Custom,
					FieldOfView = 70,
					ViewportSize = { X = 800, Y = 400 },
					CFrame = {},
				},
			},
			Instance = { new = makeInst },
			Vector3 = {
				new = function(x: number, y: number, z: number)
					return { X = x, Y = y, Z = z }
				end,
			},
			Vector2 = {
				new = function(x: number, y: number)
					return { X = x, Y = y }
				end,
			},
			CFrame = {
				new = function()
					return setmetatable({}, {
						__mul = function()
							return {}
						end,
					})
				end,
				Angles = function()
					return setmetatable({}, {
						__mul = function()
							return {}
						end,
					})
				end,
			},
			UDim = {
				new = function()
					return {}
				end,
			},
			UDim2 = {
				fromScale = function()
					return {}
				end,
				fromOffset = function()
					return {}
				end,
				new = function()
					return {}
				end,
			},
			Color3 = {
				fromRGB = function(r: number, g: number, b: number)
					return { r = r, g = g, b = b }
				end,
			},
			game = {
				GetService = function(_: any, name: string): any
					if name == "ReplicatedStorage" then
						return rs
					elseif name == "RunService" then
						return { RenderStepped = renderStepped }
					elseif name == "Players" then
						return {
							LocalPlayer = {
								WaitForChild = function()
									return playerGui
								end,
							},
						}
					elseif name == "ContextActionService" then
						return { BindActionAtPriority = function() end }
					elseif name == "GuiService" then
						return {
							GetInsetArea = function()
								return { Min = { X = 0, Y = 0 }, Max = { X = 800, Y = 400 } }
							end,
						}
					elseif name == "UserInputService" then
						return { TouchEnabled = false }
					end
					error(`unexpected service {name}`)
				end,
			},
			math = math,
			table = table,
			string = string,
			type = type,
			pcall = pcall,
			error = error,
			assert = assert,
			pairs = pairs,
			ipairs = ipairs,
			task = {
				spawn = function(fn: () -> ())
					fn()
				end,
			},
			require = function(spec: string): any
				if spec == "@self/Input" then
					return {
						start = function() end,
						step = function()
							return { turn = 0, thrust = false, fire = false, hyperspace = false }, Look.snap()
						end,
					}
				elseif spec == "@self/View" then
					return loadMod("src/client/View.luau")
				elseif spec == "@self/ReturnView" then
					return loadMod("src/client/ReturnView.luau")
				elseif spec == "@self/OfferView" then
					return loadMod("src/client/OfferView.luau")
				elseif spec == "@game/ReplicatedStorage/Arcade/TestPurchase" then
					return {
						start = function() end,
						isOpen = function()
							return false
						end,
					}
				elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/CockpitInput" then
					return CockpitInput
				elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/CockpitSnapshot" then
					return CockpitSnapshot
				elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Outcome" then
					return Outcome
				elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Field" then
					return Field
				elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Radar" then
					return Radar
				elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/RearDanger" then
					return RearDanger
				elseif spec == "@game/ReplicatedStorage/Asteroids/Logic/Tiling" then
					return Tiling
				elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Look" then
					return Look
				elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Pad" then
					return Pad
				elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Touch" then
					return Touch
				elseif spec == "@game/ReplicatedStorage/Asteroids/Config" then
					return Config
				elseif spec == "@game/ReplicatedStorage/Asteroids/RemoteNames" then
					return Remotes
				end
				error(`unexpected require {spec}`)
			end,
		}

		local Client = luau.load(fs.readFile("src/client/init.luau"), {
			debugName = "client/init.luau",
			environment = fakeEnv,
		})()
		Client.start()

		local offerSnap: CockpitSnapshot.Snapshot = {
			seq = 1,
			mode = "solo",
			you = 1,
			phase = "gameover",
			wave = 2,
			fieldW = 1024,
			fieldH = 768,
			ships = {
				{
					slot = 1,
					x = 512,
					y = 384,
					vx = 0,
					vy = 0,
					heading = 64,
					state = "dead",
					protect = 0,
					lives = 0,
					score = 800,
					phase = "gameover",
				},
			},
			rocks = {},
			saucer = nil,
			shots = {},
			saucerShots = {},
			events = {},
			outcome = {
				phase = "offer",
				offerTicks = 600,
				timer = 300,
				held = false,
				waiting = 0,
				score = 800,
				wave = 2,
				revives = 0,
				refused = false,
			},
		}
		snapSig.fire(offerSnap)
		renderStepped.fire(1 / 60)
		t.expect(guis.AsteroidsHUD:FindFirstChild("StatusOverlay").Visible).toBe(false)
		t.expect(guis.Offer:FindFirstChild("Buttons").Visible).toBe(true)
		t.expect(guis.EndOverlay:FindFirstChild("Banner").Text).toBe("REVIVE?")

		local overSnap = table.clone(offerSnap)
		overSnap.seq = 2
		overSnap.outcome = {
			phase = "gameover",
			offerTicks = 600,
			timer = 0,
			held = false,
			waiting = 0,
			score = 800,
			wave = 2,
			revives = 0,
			refused = false,
		}
		snapSig.fire(overSnap)
		renderStepped.fire(1 / 60)
		t.expect(guis.AsteroidsHUD:FindFirstChild("StatusOverlay").Visible).toBe(false)
		t.expect(guis.Offer:FindFirstChild("Buttons").Visible).toBe(false)
		t.expect(guis.EndOverlay:FindFirstChild("Banner").Text).toBe("GAME OVER")
	end)
end)
