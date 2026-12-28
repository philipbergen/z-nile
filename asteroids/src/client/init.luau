--!strict
-- Asteroids client entry (f0222, f0223): thin shared-place adapter booting TestPurchase, Input, View,
-- ReturnView, and OfferView in priority order, waiting for ReplicatedStorage.Asteroids.Remotes inside
-- task.spawn, and sending Input on change/edge. Zero load-time side effects; everything runs in start().
local CockpitSnapshot = require("@game/ReplicatedStorage/Asteroids/Logic/CockpitSnapshot")
local Input = require("@self/Input")
local OfferView = require("@self/OfferView")
local Outcome = require("@game/ReplicatedStorage/Asteroids/Logic/Outcome")
local Remotes = require("@game/ReplicatedStorage/Asteroids/RemoteNames")
local ReturnView = require("@self/ReturnView")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")
local View = require("@self/View")

local Client = {}
local started = false

function Client.start()
	if started then
		return
	end
	started = true

	local ReplicatedStorage = game:GetService("ReplicatedStorage")
	local RunService = game:GetService("RunService")

	TestPurchase.start()
	Input.start()
	View.start()
	ReturnView.start()
	OfferView.start()

	local inputRemote: RemoteEvent? = nil
	local latestSnap: CockpitSnapshot.Snapshot? = nil
	local lastTurn = 0
	local lastThrust = false

	task.spawn(function()
		local remotes = ReplicatedStorage:WaitForChild(Remotes.FOLDER):WaitForChild(Remotes.REMOTES)
		local readyRemote = remotes:WaitForChild(Remotes.READY) :: RemoteEvent
		inputRemote = remotes:WaitForChild(Remotes.INPUT) :: RemoteEvent
		local snapRemote = remotes:WaitForChild(Remotes.SNAPSHOT) :: RemoteEvent
		snapRemote.OnClientEvent:Connect(function(snap: any)
			if CockpitSnapshot.isSafe(snap) then
				latestSnap = snap :: CockpitSnapshot.Snapshot
			end
		end)
		readyRemote:FireServer()
	end)

	RunService.RenderStepped:Connect(function(dt: number)
		local intent, look = Input.step(dt)
		if inputRemote ~= nil then
			if intent.turn ~= lastTurn or intent.thrust ~= lastThrust or intent.fire or intent.hyperspace then
				inputRemote:FireServer(intent)
			end
			lastTurn = intent.turn
			lastThrust = intent.thrust
		end
		if latestSnap ~= nil then
			View.render(latestSnap, look, dt, intent)
			if latestSnap.outcome ~= nil then
				local overlay = Outcome.overlay(latestSnap.outcome :: any, ReturnView.trip())
				ReturnView.show(overlay)
				OfferView.show(overlay)
			end
		end
	end)
end

return Client
