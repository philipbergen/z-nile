--!strict
-- OfferView (f0219): client revive offer and run summary overlay.
-- Binds Return/KeypadEnter/ButtonA ("ask") and Backspace/ButtonB ("decline") at RunEnd.OFFER_PRIORITY (2000),
-- strictly below TestPurchase.PRIORITY (3000), and renders prices dynamically via RunEnd.offerPrice.
local RunEnd = require("@game/ReplicatedStorage/Invaders/Logic/RunEnd")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")

local ACTION_NAME = "InvadersOfferControls"
local CURRENT_RUN = 1

local OfferView = {}
local started = false

function OfferView.start(remotes: Folder?): boolean
	if started then
		return false
	end
	started = true

	local ContextActionService = game:GetService("ContextActionService")
	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")

	TestPurchase.start()

	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")
	local screen = Instance.new("ScreenGui")
	screen.Name = "InvadersOffer"
	screen.ResetOnSpawn = false
	screen.Enabled = false

	local panel = Instance.new("Frame")
	panel.Name = "Panel"
	panel.Size = UDim2.fromScale(0.55, 0.45)
	panel.Position = UDim2.fromScale(0.225, 0.275)
	panel.Parent = screen

	local statsLabel = Instance.new("TextLabel")
	statsLabel.Name = "Stats"
	statsLabel.Size = UDim2.fromScale(0.9, 0.2)
	statsLabel.Position = UDim2.fromScale(0.05, 0.05)
	statsLabel.TextScaled = true
	statsLabel.Text = ""
	statsLabel.Parent = panel

	local priceLabel = Instance.new("TextLabel")
	priceLabel.Name = "Price"
	priceLabel.Size = UDim2.fromScale(0.9, 0.18)
	priceLabel.Position = UDim2.fromScale(0.05, 0.27)
	priceLabel.TextScaled = true
	priceLabel.Text = ""
	priceLabel.Parent = panel

	local statusLabel = Instance.new("TextLabel")
	statusLabel.Name = "Status"
	statusLabel.Size = UDim2.fromScale(0.9, 0.18)
	statusLabel.Position = UDim2.fromScale(0.05, 0.47)
	statusLabel.TextScaled = true
	statusLabel.Text = ""
	statusLabel.Parent = panel

	local reviveBtn = Instance.new("TextButton")
	reviveBtn.Name = "Revive"
	reviveBtn.Text = "REVIVE"
	reviveBtn.Size = UDim2.fromScale(0.42, 0.24)
	reviveBtn.Position = UDim2.fromScale(0.05, 0.7)
	reviveBtn.TextScaled = true
	reviveBtn.Visible = false
	reviveBtn.Parent = panel

	local declineBtn = Instance.new("TextButton")
	declineBtn.Name = "Decline"
	declineBtn.Text = "DECLINE"
	declineBtn.Size = UDim2.fromScale(0.42, 0.24)
	declineBtn.Position = UDim2.fromScale(0.53, 0.7)
	declineBtn.TextScaled = true
	declineBtn.Visible = false
	declineBtn.Parent = panel

	screen.Parent = playerGui

	local reviveRemote: RemoteEvent? = nil
	local lastView: RunEnd.View? = nil
	local payMode: string? = nil
	local payStatus: { revives: number }? = nil
	local rankKnown = false
	local rankValue: number? = nil
	local rankMissed: number? = nil

	local function isOfferActive(): boolean
		return lastView ~= nil and lastView.phase == "offer"
	end

	local function render()
		local v = lastView
		if v == nil then
			screen.Enabled = false
			reviveBtn.Visible = false
			declineBtn.Visible = false
			return
		end
		screen.Enabled = v.phase ~= "playing"
		statsLabel.Text = `SCORE {v.score}  WAVE {v.wave}  REVIVES {v.revives}`
		if v.phase == "offer" then
			priceLabel.Text = RunEnd.offerPrice(payMode, payStatus, v.price)
			statusLabel.Text = if v.waitingReceipt
				then "WAITING FOR RECEIPT..."
				elseif v.held then "PAUSED"
				else `{v.secondsLeft}s`
			reviveBtn.Visible = true
			declineBtn.Visible = true
			reviveBtn.Active = not v.held
			declineBtn.Active = true
		elseif v.phase == "over" then
			priceLabel.Text = "GAME OVER"
			statusLabel.Text = RunEnd.rankText(rankKnown, rankValue, rankMissed)
			reviveBtn.Visible = false
			declineBtn.Visible = false
			reviveBtn.Active = false
			declineBtn.Active = false
		else
			priceLabel.Text = ""
			statusLabel.Text = ""
			reviveBtn.Visible = false
			declineBtn.Visible = false
			reviveBtn.Active = false
			declineBtn.Active = false
		end
	end

	local function send(action: string)
		if not isOfferActive() or TestPurchase.isOpen() or reviveRemote == nil then
			return
		end
		reviveRemote:FireServer(action)
	end

	reviveBtn.Activated:Connect(function()
		send("ask")
	end)

	declineBtn.Activated:Connect(function()
		send("decline")
	end)

	ContextActionService:BindActionAtPriority(
		ACTION_NAME,
		function(
			_name: string,
			inputState: Enum.UserInputState,
			inputObject: InputObject
		): Enum.ContextActionResult
			if inputState ~= Enum.UserInputState.Begin or not isOfferActive() or TestPurchase.isOpen() then
				return Enum.ContextActionResult.Pass
			end
			local key = inputObject.KeyCode.Name
			if key == "Return" or key == "KeypadEnter" or key == "ButtonA" then
				send("ask")
				return Enum.ContextActionResult.Sink
			elseif key == "Backspace" or key == "ButtonB" then
				send("decline")
				return Enum.ContextActionResult.Sink
			end
			return Enum.ContextActionResult.Pass
		end,
		false,
		RunEnd.OFFER_PRIORITY,
		Enum.KeyCode.Return,
		Enum.KeyCode.KeypadEnter,
		Enum.KeyCode.ButtonA,
		Enum.KeyCode.Backspace,
		Enum.KeyCode.ButtonB
	)

	task.spawn(function()
		local folder = remotes or ReplicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes")
		reviveRemote = folder:WaitForChild("Revive") :: RemoteEvent
		local revStateRemote = folder:WaitForChild("ReviveState") :: RemoteEvent
		local payStatusRemote = folder:WaitForChild("PayStatus") :: RemoteEvent
		local rankRemote = folder:WaitForChild("Rank") :: RemoteEvent

		revStateRemote.OnClientEvent:Connect(function(v: RunEnd.View)
			lastView = v
			render()
		end)

		payStatusRemote.OnClientEvent:Connect(function(mode: string?, status: { revives: number }?)
			payMode = mode
			payStatus = status
			render()
		end)

		rankRemote.OnClientEvent:Connect(function(run: number, rank: number?, missed: number?)
			if run ~= CURRENT_RUN then
				return
			end
			rankKnown = true
			rankValue = rank
			rankMissed = missed
			render()
		end)
	end)

	return true
end

return OfferView
