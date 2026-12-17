--!strict
-- Dispatch (f0550): shared game place client adapter. Starts the game named by ReplicatedStorage's ArcadeGame
-- attribute once the local player is admitted (ArcadeAdmitted) and not refused (ArcadeRefused), and shows the
-- refusal reason's message on a ScreenGui named ArcadeRefused in PlayerGui when refused.
local Host = require("@game/ReplicatedStorage/Arcade/Logic/Host")
local Hosted = require("@game/ReplicatedStorage/Arcade/Hosted")

local Players = game:GetService("Players")
local ReplicatedStorage = game:GetService("ReplicatedStorage")

export type Entry = { start: () -> () }

local Dispatch = {}

local started = false

function Dispatch.start(games: { [string]: () -> Entry })
	if started then
		return
	end
	started = true

	local player = Players.LocalPlayer
	if player == nil then
		return
	end

	local launched = false
	local label: TextLabel? = nil

	local function isRefused(): boolean
		return player:GetAttribute(Host.REFUSED) ~= nil
	end

	local function showRefusal()
		local reason = player:GetAttribute(Host.REFUSED)
		if reason == nil then
			return
		end
		local text = if type(reason) == "string" and (Hosted.MESSAGE :: any)[reason] ~= nil
			then (Hosted.MESSAGE :: any)[reason]
			else Hosted.MESSAGE.unknown
		if label == nil then
			local playerGui = player:WaitForChild("PlayerGui")
			local gui = Instance.new("ScreenGui")
			gui.Name = Host.REFUSED
			gui.ResetOnSpawn = false
			local msg = Instance.new("TextLabel")
			msg.Name = "Message"
			msg.Size = UDim2.fromScale(0.8, 0.2)
			msg.Position = UDim2.fromScale(0.1, 0.4)
			msg.BackgroundColor3 = Color3.fromRGB(20, 20, 30)
			msg.TextColor3 = Color3.fromRGB(255, 255, 255)
			msg.TextScaled = true
			msg.TextWrapped = true
			msg.Font = Enum.Font.GothamBold
			msg.Parent = gui
			gui.Parent = playerGui
			label = msg
		end
		(label :: TextLabel).Text = text
	end

	local function tryStart()
		if launched or isRefused() then
			return
		end
		if player:GetAttribute(Host.ADMITTED) ~= true then
			return
		end
		local name = ReplicatedStorage:GetAttribute(Host.ATTRIBUTE)
		if type(name) ~= "string" then
			return
		end
		local loader = games[name]
		if loader == nil then
			return
		end
		launched = true
		task.spawn(function()
			loader().start()
		end)
	end

	player:GetAttributeChangedSignal(Host.REFUSED):Connect(showRefusal)
	player:GetAttributeChangedSignal(Host.ADMITTED):Connect(tryStart)
	ReplicatedStorage:GetAttributeChangedSignal(Host.ATTRIBUTE):Connect(tryStart)

	showRefusal()
	tryStart()
end

return Dispatch
