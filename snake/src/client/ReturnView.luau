--!strict
-- Thin client adapter for the game-over return-to-portal prompt (f0215).
-- Zero load-time side effects; binds ContextActionService at priority 2400 (below Controls 2500).
local OfferView = require("./OfferView")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")
local World = require("@game/ReplicatedStorage/Snake/Logic/World")

local ReturnView = {}
local started = false

function ReturnView.start()
	if started then
		return
	end
	started = true

	local ContextActionService = game:GetService("ContextActionService")
	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")
	local UserInputService = game:GetService("UserInputService")

	local remotes = ReplicatedStorage:WaitForChild("Snake"):WaitForChild("Remotes")
	local toPortal = remotes:WaitForChild("ToPortal") :: RemoteEvent
	local statusRemote = remotes:WaitForChild("PortalStatus") :: RemoteEvent

	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")
	local gui = Instance.new("ScreenGui")
	gui.Name = "SnakeReturn"
	gui.ResetOnSpawn = false
	gui.Enabled = OfferView.phase() == "gameover"
	gui.Parent = playerGui

	if type((OfferView :: any).onPhase) == "function" then
		(OfferView :: any).onPhase(function(phase: World.OfferPhase)
			gui.Enabled = phase == "gameover"
		end)
	end

	local prompt = Instance.new("TextLabel")
	prompt.Name = "Prompt"
	prompt.Position = UDim2.fromScale(0.2, 0.8)
	prompt.Size = UDim2.fromScale(0.6, 0.08)
	prompt.BackgroundTransparency = 1
	prompt.TextScaled = true
	prompt.TextColor3 = Color3.fromRGB(245, 248, 252)
	prompt.Text = World.Offer.PROMPT.idle
	prompt.Parent = gui

	statusRemote.OnClientEvent:Connect(function(phase: any, configured: any)
		if not configured then
			prompt.Text = World.Offer.PROMPT.unset
		elseif phase == "going" then
			prompt.Text = World.Offer.PROMPT.going
		elseif phase == "cooling" then
			prompt.Text = World.Offer.PROMPT.cooling
		else
			prompt.Text = World.Offer.PROMPT.idle
		end
	end)

	ContextActionService:BindActionAtPriority(
		"SnakeReturn",
		function(_name: string, state: any, input: any): any
			if state ~= Enum.UserInputState.Begin then
				return Enum.ContextActionResult.Pass
			end
			if OfferView.phase() ~= "gameover" then
				return Enum.ContextActionResult.Pass
			end
			if TestPurchase.isOpen() or UserInputService:GetFocusedTextBox() ~= nil then
				return Enum.ContextActionResult.Pass
			end
			if not World.Offer.isReturnKey(input.KeyCode.Name) then
				return Enum.ContextActionResult.Pass
			end
			toPortal:FireServer()
			return Enum.ContextActionResult.Sink
		end,
		false,
		2400,
		Enum.KeyCode.Return,
		Enum.KeyCode.KeypadEnter,
		Enum.KeyCode.ButtonA
	)
end

return ReturnView
