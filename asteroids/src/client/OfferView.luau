--!strict
-- OfferView (f0223): revive offer ScreenGui (DisplayOrder = 50), binding Return/KeypadEnter/ButtonA
-- and Backspace/ButtonB at Outcome.OFFER_PRIORITY (2600), strictly below TestPurchase (3000).
-- Zero load-time side effects; waits for Asteroids.Remotes inside task.spawn.
local Outcome = require("@game/ReplicatedStorage/Asteroids/Logic/Outcome")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")

local OfferView = {}
local started = false
local offering = false
local row: Frame? = nil
local priceLabel: TextLabel? = nil
local reviveRemote: RemoteEvent? = nil

function OfferView.start()
	if started then
		return
	end
	started = true

	local ContextActionService = game:GetService("ContextActionService")
	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")

	TestPurchase.start()

	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")
	local gui = Instance.new("ScreenGui")
	gui.Name = "Offer"
	gui.ResetOnSpawn = false
	gui.DisplayOrder = 50
	gui.Parent = playerGui

	local buttons = Instance.new("Frame")
	buttons.Name = "Buttons"
	buttons.BackgroundTransparency = 1
	buttons.Size = UDim2.fromScale(1, 0.3)
	buttons.Position = UDim2.fromScale(0, 0.62)
	buttons.Visible = false
	buttons.Parent = gui
	row = buttons

	local yes = Instance.new("TextButton")
	yes.Name = "Continue"
	yes.Text = Outcome.OFFER.buy
	yes.Position = UDim2.fromScale(0.28, 0.1)
	yes.Size = UDim2.fromScale(0.2, 0.4)
	yes.Parent = buttons

	local no = Instance.new("TextButton")
	no.Name = "Decline"
	no.Text = Outcome.OFFER.no
	no.Position = UDim2.fromScale(0.52, 0.1)
	no.Size = UDim2.fromScale(0.2, 0.4)
	no.Parent = buttons

	local price = Instance.new("TextLabel")
	price.Name = "Price"
	price.BackgroundTransparency = 1
	price.Text = Outcome.offerPrice(nil)
	price.Position = UDim2.fromScale(0.2, 0.58)
	price.Size = UDim2.fromScale(0.6, 0.3)
	price.TextColor3 = Color3.fromRGB(255, 255, 255)
	price.Parent = buttons
	priceLabel = price

	local function send(action: string)
		if offering and not TestPurchase.isOpen() and reviveRemote ~= nil then
			reviveRemote:FireServer(action)
		end
	end

	yes.Activated:Connect(function()
		send("ask")
	end)
	no.Activated:Connect(function()
		send("decline")
	end)

	ContextActionService:BindActionAtPriority(
		"AsteroidsOffer",
		function(_name: string, inputState: Enum.UserInputState, inputObject: InputObject)
			if inputState ~= Enum.UserInputState.Begin then
				return Enum.ContextActionResult.Pass
			end
			if not offering or TestPurchase.isOpen() then
				return Enum.ContextActionResult.Pass
			end
			local action = Outcome.offerKey(inputObject.KeyCode.Name)
			if action == nil then
				return Enum.ContextActionResult.Pass
			end
			send(action)
			return Enum.ContextActionResult.Sink
		end,
		false,
		Outcome.OFFER_PRIORITY,
		Enum.KeyCode.Return,
		Enum.KeyCode.KeypadEnter,
		Enum.KeyCode.ButtonA,
		Enum.KeyCode.Backspace,
		Enum.KeyCode.ButtonB
	)

	task.spawn(function()
		local remotes = ReplicatedStorage:WaitForChild("Asteroids"):WaitForChild("Remotes")
		reviveRemote = remotes:WaitForChild("Revive") :: RemoteEvent
		local payStatus = remotes:WaitForChild("PayStatus") :: RemoteEvent
		payStatus.OnClientEvent:Connect(function(mode: any, said: any)
			if priceLabel == nil then
				return
			end
			local held = if type(said) == "table" and type(said.revives) == "number" then said.revives else 0
			priceLabel.Text = Outcome.offerPrice({
				mode = if type(mode) == "string" then mode else nil,
				held = held,
			})
		end)
	end)
end

function OfferView.show(overlay: Outcome.Overlay)
	offering = overlay.offer
	if row ~= nil then
		row.Visible = overlay.offer
	end
end

return OfferView
