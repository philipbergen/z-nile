--!strict
-- Invaders client entry (f0218): thin shared-place adapter booting TestPurchase, Input, and View,
-- waiting for ReplicatedStorage.Invaders.Remotes inside task.spawn, and throttling Input sends.
-- Zero load-time side effects; everything runs in start().
local Input = require("@self/Input")
local OfferView = require("@self/OfferView")
local Remotes = require("@game/ReplicatedStorage/Invaders/RemoteNames")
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
	OfferView.start()
	ReturnView.start()
	View.start()

	local inputRemote: RemoteEvent? = nil
	local latestSnap: any = nil
	local pendingEvents: { any } = {}
	local MAX_PENDING_EVENTS = 64
	local lastMove = 0

	task.spawn(function()
		local remotes = ReplicatedStorage:WaitForChild(Remotes.FOLDER):WaitForChild(Remotes.REMOTES)
		local readyRemote = remotes:WaitForChild(Remotes.READY) :: RemoteEvent
		inputRemote = remotes:WaitForChild(Remotes.INPUT) :: RemoteEvent
		local snapRemote = remotes:WaitForChild(Remotes.SNAPSHOT) :: RemoteEvent
		snapRemote.OnClientEvent:Connect(function(snap: any)
			if type(snap) == "table" and type(snap.events) == "table" then
				for _, ev in snap.events do
					if #pendingEvents >= MAX_PENDING_EVENTS then
						table.remove(pendingEvents, 1)
					end
					table.insert(pendingEvents, ev)
				end
			end
			latestSnap = snap
		end)
		readyRemote:FireServer()
	end)

	RunService.RenderStepped:Connect(function(dt: number)
		local intent = Input.step()
		if inputRemote ~= nil then
			if intent.move ~= lastMove or intent.fire then
				inputRemote:FireServer(intent)
			end
			lastMove = intent.move
		end
		if latestSnap ~= nil then
			if #pendingEvents > 0 then
				local drained = pendingEvents
				pendingEvents = {}
				local merged = table.clone(latestSnap)
				merged.events = drained
				View.render(merged, dt)
			else
				View.render(latestSnap, dt)
			end
		end
	end)
end

return Client
