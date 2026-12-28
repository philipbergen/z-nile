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
	local Remotes = require("@game/ReplicatedStorage/Snake/Remotes")
	local SnakeView = require("@game/ReplicatedStorage/Snake/Logic/SnakeView")
	local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")

	TestPurchase.start()

	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")
	local boardHandle = BoardView.mount(workspace)
	local miniHandle = Minimap.mount(playerGui)
	local hudHandle = HudView.mount(playerGui)

	Camera.start()
	Controls.start(Camera)

	local readyRemote = Remotes.get("Ready")
	local snapRemote = Remotes.get("Snapshot")

	local cachedWalls: { any } = {}
	local arenaHud: any = nil
	local arenaHandle: any = nil
	snapRemote.OnClientEvent:Connect(function(snap: any)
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
