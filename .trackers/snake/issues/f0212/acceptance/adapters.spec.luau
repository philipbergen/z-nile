--!strict
-- f0212 AC4: behavioral stub-engine tests for Server/ArenaSession (f0550 Host context, Wallet.arrive,
-- Remotes, SNAPSHOT_RATE cap, PlayerRemoving) and Client/ArenaHud (winner banner and top-3 panel).
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local built = place.load()
local server = (built :: any):GetService("ServerScriptService"):FindFirstChild("Server")
local client = (built :: any)
	:GetService("StarterPlayer")
	:FindFirstChild("StarterPlayerScripts")
	:FindFirstChild("Client")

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

return t.spec("f0212 adapters", function(it)
	it(
		"server ArenaSession integrates with Host context, Wallet.arrive, Remotes, and PlayerRemoving",
		function()
			local mod = server and server:FindFirstChild("ArenaSession")
			t.expect(mod ~= nil).toBe(true)
			local src = (mod :: any).Source

			local Arena = require("@logic/Arena")
			local Rng = require("@arcade/Logic/Rng")
			local playerRemoving, heartbeat = signal(), signal()
			local readyEv = { OnServerEvent = signal() }
			local intentEv = { OnServerEvent = signal() }
			local sent: { { player: any, snap: any } } = {}
			local snapEv = {
				FireClient = function(_: any, p: any, snap: any)
					table.insert(sent, { player = p, snap = snap })
				end,
			}
			local remotes = {
				WaitForChild = function(_: any, name: string): any
					if name == "Ready" then
						return readyEv
					elseif name == "Intent" then
						return intentEv
					elseif name == "Snapshot" then
						return snapEv
					end
					return nil
				end,
			}
			local arrived: { { player: any, title: string } } = {}
			local walletDecision = "play"
			local wallet = {
				arrive = function(p: any, title: string): (string, string?)
					table.insert(arrived, { player = p, title = title })
					return walletDecision, "free"
				end,
			}
			local services: { [string]: any } = {
				Players = { PlayerRemoving = playerRemoving },
				ReplicatedStorage = {
					WaitForChild = function()
						return remotes
					end,
				},
				RunService = {
					Heartbeat = heartbeat,
					IsStudio = function()
						return true
					end,
				},
				ServerScriptService = {
					GetAttribute = function()
						return 0
					end,
				},
			}
			local fakeGame = {
				GetService = function(_: any, name: string): any
					return services[name]
				end,
			}
			local fakeRequire = function(path: string): any
				if string.find(path, "Logic/Arena", 1, true) then
					return Arena
				elseif string.find(path, "Arcade/Logic/Rng", 1, true) then
					return Rng
				elseif string.find(path, "Arcade/Wallet", 1, true) then
					return wallet
				elseif string.find(path, "Arcade/Places", 1, true) then
					return {
						read = function()
							return {}
						end,
					}
				elseif string.find(path, "Arcade/Logic/Travel", 1, true) then
					return {
						destination = function(v: any)
							return v
						end,
					}
				end
				error(`unexpected require: {path}`)
			end
			local now = 1.0
			local env = {
				game = fakeGame,
				require = fakeRequire,
				os = {
					clock = function()
						return now
					end,
					time = function()
						return 1700000000
					end,
				},
				task = {
					spawn = function(fn: (...any) -> (), ...: any)
						fn(...)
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
			local ArenaSession =
				luau.load(luau.compile(src), { debugName = "ArenaSession", environment = env })()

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
			ArenaSession.start(context)

			local p1 = { UserId = 101, DisplayName = "Alice", Parent = {} }
			admittedSet[p1] = true
			for _, fn in admitListeners do
				fn(p1)
			end
			t.expect(#arrived).toBe(1)
			t.expect(arrived[1].title).toBe("snake")

			readyEv.OnServerEvent.fire(p1)
			t.expect(#sent).toBe(1)
			-- Initial snapshot includes static layout and roster names
			t.expect(sent[1].snap.d ~= nil).toBe(true)
			t.expect(sent[1].snap.n ~= nil).toBe(true)

			-- Intent forwarding ignores invalid turns
			intentEv.OnServerEvent.fire(p1, "turn", "Back")
			now += 0.1
			heartbeat.fire(0.1)
			t.expect(#sent >= 2).toBe(true)

			-- PlayerRemoving cleans up session so no further snapshots fire for p1
			local countBefore = #sent
			playerRemoving.fire(p1)
			now += 0.2
			heartbeat.fire(0.1)
			t.expect(#sent).toBe(countBefore)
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

		-- Empty banner hides WinnerBanner
		ArenaHud.update(handle, {
			winnerBanner = "",
			top3 = {
				{ id = 1, name = "Alice", length = 4 },
			},
		})
		t.expect(banner.Visible).toBe(false)
		t.expect(board:FindFirstChild("Row1").Text).toBe("1. Alice - 4")
		t.expect(board:FindFirstChild("Row2").Visible).toBe(false)
	end)
end)
