--!strict
-- Snake client entry (f0213): zero load-time side effects; mounts views and wires snapshots once on start().
local Client = {}
local started = false

function Client.start()
	if started then
		return
	end
	started = true

	local Players = game:GetService("Players")

	local BoardView = require("@self/BoardView")
	local Camera = require("@self/Camera")
	local Controls = require("@self/Controls")
	local HudView = require("@self/HudView")
	local Minimap = require("@self/Minimap")
	local Remotes = require("@game/ReplicatedStorage/Snake/RemoteNames")
	local SnakeView = require("@game/ReplicatedStorage/Snake/Logic/SnakeView")
	local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")

	TestPurchase.start()
	local OfferView = require("@self/OfferView")
	local ReturnView = require("@self/ReturnView")
	if type(OfferView.start) == "function" then
		OfferView.start()
	end
	if type(ReturnView.start) == "function" then
		ReturnView.start()
	end

	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")
	local boardHandle = BoardView.mount(workspace)
	local miniHandle = Minimap.mount(playerGui)
	local hudHandle = HudView.mount(playerGui)

	Camera.start()
	Controls.start(Camera)

	local readyRemote = Remotes.get("Ready")
	local snapRemote = Remotes.get("Snapshot")

	local STATE_NAMES: { [number]: string } = {
		[0] = "ready",
		[1] = "alive",
		[2] = "dying",
		[3] = "over",
	}
	local cachedWalls: { any } = {}
	local cachedSide = 20
	local cachedGoal = 12
	local cachedNames: { [number]: string } = {}
	local arenaHud: any = nil
	local arenaHandle: any = nil

	local function unpackTiles(flat: { number }?): { any }
		local out: { any } = {}
		if flat == nil then
			return out
		end
		for i = 1, #flat, 2 do
			table.insert(out, { x = flat[i], y = flat[i + 1] })
		end
		return out
	end

	local function unpackWalls(flat: { number }?): { any }
		local out: { any } = {}
		if flat == nil then
			return out
		end
		for i = 1, #flat, 4 do
			table.insert(out, {
				x = flat[i],
				y = flat[i + 1],
				dir = if flat[i + 2] == 0 then "H" else "V",
				length = flat[i + 3],
			})
		end
		return out
	end

	local function unpackArenaSnapshot(raw: any, selfId: number?): SnakeView.Snapshot
		local mapChanged = false
		if raw.d ~= nil then
			cachedSide = raw.d
		end
		if raw.g ~= nil then
			cachedGoal = raw.g
		end
		if raw.wl ~= nil then
			cachedWalls = unpackWalls(raw.wl)
			mapChanged = true
		end
		if raw.n ~= nil then
			cachedNames = raw.n
		end
		local snakes: { SnakeView.SnakeSnap } = {}
		for _, entry in raw.s do
			local id = entry[1]
			table.insert(snakes, {
				id = id,
				name = cachedNames[id] or "",
				body = unpackTiles(entry[2]),
				heading = entry[3],
				lives = entry[4],
				score = entry[5],
				state = (STATE_NAMES[entry[6]] or "over") :: any,
				timer = 0,
				boosting = entry[7] == 1,
			})
		end
		local golden: SnakeView.GoldenSnap? = nil
		if raw.gld ~= nil then
			golden = { x = raw.gld[1], y = raw.gld[2], timer = raw.gld[3] }
		end
		return {
			seq = raw.q,
			map = raw.m,
			side = cachedSide,
			goal = cachedGoal,
			phase = raw.p,
			timer = raw.t,
			walls = if mapChanged then cachedWalls else nil,
			apples = unpackTiles(raw.a),
			golden = golden,
			crumbs = unpackTiles(raw.c),
			snakes = snakes,
			selfId = selfId or 0,
			mapChanged = mapChanged,
		}
	end

	snapRemote.OnClientEvent:Connect(function(snap: any, selfId: number?)
		if snap.t3 ~= nil then
			if arenaHandle == nil then
				local gui = Instance.new("ScreenGui")
				gui.Name = "SnakeArenaHud"
				gui.ResetOnSpawn = false
				gui.Parent = playerGui
				arenaHud = require("@self/ArenaHud")
				arenaHandle = arenaHud.mount(gui)
			end
			arenaHud.update(arenaHandle, {
				winnerBanner = snap.w or "",
				top3 = snap.t3,
			})
			local full = unpackArenaSnapshot(snap, selfId)
			if full.selfId > 0 then
				Camera.push(full)
				HudView.update(hudHandle, SnakeView.hud(full))
			end
			BoardView.update(boardHandle, full, cachedWalls)
			Minimap.update(miniHandle, SnakeView.minimap(full, cachedWalls))
			return
		end
		if snap.mapChanged and snap.walls ~= nil then
			cachedWalls = snap.walls
		end
		Camera.push(snap)
		BoardView.update(boardHandle, snap, cachedWalls)
		Minimap.update(miniHandle, SnakeView.minimap(snap, cachedWalls))
		HudView.update(hudHandle, SnakeView.hud(snap))
	end)

	readyRemote:FireServer()
end

return Client
