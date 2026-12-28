--!strict
-- Thin client adapter for Snake revive offer and game-over overlay (f0215).
-- Zero load-time side effects; binds ContextActionService at priority 2600 (below TestPurchase 3000).
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")
local World = require("@game/ReplicatedStorage/Snake/Logic/World")
local _Prices = require("@game/ReplicatedStorage/Arcade/Prices")

local OfferView = {}
local started = false
local currentOffer: World.Offer = World.Offer.new("solo")
local payReport: World.PayReport = { mode = "test", held = 0 }
local rankView: World.RankView = { over = 0 }
local wasOver = false
local lastTrip: World.Trip = { phase = "idle", configured = true }
local phaseListeners: { (World.OfferPhase) -> () } = {}

local function makeLabel(parent: Instance, name: string, pos: UDim2, size: UDim2): TextLabel
	local lbl = Instance.new("TextLabel")
	lbl.Name = name
	lbl.Position = pos
	lbl.Size = size
	lbl.BackgroundTransparency = 1
	lbl.TextScaled = true
	lbl.Text = ""
	lbl.TextColor3 = Color3.fromRGB(245, 248, 252)
	lbl.Parent = parent
	return lbl
end

local function makeButton(parent: Instance, name: string, text: string, pos: UDim2, size: UDim2): TextButton
	local btn = Instance.new("TextButton")
	btn.Name = name
	btn.Text = text
	btn.Position = pos
	btn.Size = size
	btn.BackgroundColor3 = Color3.fromRGB(45, 55, 72)
	btn.TextColor3 = Color3.fromRGB(245, 248, 252)
	btn.Parent = parent
	return btn
end

function OfferView.phase(): World.OfferPhase
	return currentOffer.phase
end

function OfferView.onPhase(fn: (World.OfferPhase) -> ())
	table.insert(phaseListeners, fn)
end

function OfferView.start()
	if started then
		return
	end
	started = true

	local ContextActionService = game:GetService("ContextActionService")
	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")

	local remotes = ReplicatedStorage:WaitForChild("Snake"):WaitForChild("Remotes")
	local continueRemote = remotes:WaitForChild("Continue") :: RemoteEvent
	local payRemote = remotes:WaitForChild("PayStatus") :: RemoteEvent
	local offerRemote = remotes:WaitForChild("OfferState") :: RemoteEvent
	local rankRemote = remotes:WaitForChild("RankStatus") :: RemoteEvent

	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")
	local gui = Instance.new("ScreenGui")
	gui.Name = "SnakeOffer"
	gui.ResetOnSpawn = false
	gui.Enabled = false
	gui.Parent = playerGui

	local panel = Instance.new("Frame")
	panel.Name = "Panel"
	panel.Position = UDim2.fromScale(0.25, 0.25)
	panel.Size = UDim2.fromScale(0.5, 0.5)
	panel.BackgroundColor3 = Color3.fromRGB(20, 24, 34)
	panel.Parent = gui

	local banner = makeLabel(panel, "Banner", UDim2.fromScale(0.05, 0.05), UDim2.fromScale(0.9, 0.18))
	local detail = makeLabel(panel, "Detail", UDim2.fromScale(0.05, 0.25), UDim2.fromScale(0.9, 0.12))
	local price = makeLabel(panel, "Price", UDim2.fromScale(0.05, 0.38), UDim2.fromScale(0.9, 0.12))
	local revives = makeLabel(panel, "Revives", UDim2.fromScale(0.05, 0.51), UDim2.fromScale(0.9, 0.1))
	local rank = makeLabel(panel, "Rank", UDim2.fromScale(0.05, 0.62), UDim2.fromScale(0.9, 0.1))
	local reviveBtn = makeButton(
		panel,
		"Revive",
		World.Offer.TEXT.buy,
		UDim2.fromScale(0.08, 0.76),
		UDim2.fromScale(0.38, 0.16)
	)
	local endBtn = makeButton(
		panel,
		"EndGame",
		World.Offer.TEXT.no,
		UDim2.fromScale(0.54, 0.76),
		UDim2.fromScale(0.38, 0.16)
	)

	local function render()
		local isOver = currentOffer.phase == "gameover"
		local ov =
			World.Offer.overlay(currentOffer, lastTrip, payReport, World.Offer.shownRank(rankView, isOver))
		gui.Enabled = ov.offer or ov.gameover
		banner.Text = ov.banner or ""
		detail.Text = ov.detail or ""
		price.Text = ov.priceText or ""
		price.Visible = ov.offer
		revives.Text = ov.revivesText or ""
		rank.Text = ov.rankText or ""
		rank.Visible = ov.gameover and ov.rankText ~= nil
		reviveBtn.Visible = ov.offer
		endBtn.Visible = ov.offer
	end

	local function sendContinue(kind: "ask" | "decline")
		if TestPurchase.isOpen() or currentOffer.phase ~= "offer" then
			return
		end
		continueRemote:FireServer(kind)
	end

	reviveBtn.Activated:Connect(function()
		sendContinue("ask")
	end)
	endBtn.Activated:Connect(function()
		sendContinue("decline")
	end)

	ContextActionService:BindActionAtPriority(
		"SnakeOffer",
		function(_name: string, state: any, input: any): any
			if state ~= Enum.UserInputState.Begin then
				return Enum.ContextActionResult.Pass
			end
			if TestPurchase.isOpen() or currentOffer.phase ~= "offer" then
				return Enum.ContextActionResult.Pass
			end
			local action: ("ask" | "decline")? = World.Offer.key(input.KeyCode.Name)
			if action == nil then
				return Enum.ContextActionResult.Pass
			end
			sendContinue(action)
			return Enum.ContextActionResult.Sink
		end,
		false,
		2600,
		Enum.KeyCode.Return,
		Enum.KeyCode.KeypadEnter,
		Enum.KeyCode.ButtonA,
		Enum.KeyCode.Backspace,
		Enum.KeyCode.ButtonB
	)

	payRemote.OnClientEvent:Connect(function(mode: any, info: any)
		local held = if type(info) == "table" and type(info.revives) == "number" then info.revives else 0
		payReport = { mode = if type(mode) == "string" then mode else nil, held = held }
		render()
	end)

	rankRemote.OnClientEvent:Connect(function(run: any, r: any, missed: any)
		if type(run) ~= "number" then
			return
		end
		local isOver = currentOffer.phase == "gameover"
		if type(r) == "number" then
			rankView = World.Offer.hearRank(rankView, run, r, isOver)
		elseif type(missed) == "number" then
			rankView = World.Offer.hearMiss(rankView, run, missed, isOver)
		end
		render()
	end)

	offerRemote.OnClientEvent:Connect(function(snap: any)
		if type(snap) ~= "table" then
			return
		end
		local prevPhase = currentOffer.phase
		if snap.phase == "playing" or snap.phase == "offer" or snap.phase == "gameover" then
			currentOffer.phase = snap.phase
		end
		if currentOffer.phase ~= prevPhase then
			for _, fn in phaseListeners do
				fn(currentOffer.phase)
			end
		end
		if type(snap.timer) == "number" then
			currentOffer.timer = snap.timer
		end
		if type(snap.score) == "number" then
			currentOffer.score = snap.score
		end
		if type(snap.map) == "number" then
			currentOffer.map = snap.map
		end
		if type(snap.revives) == "number" then
			currentOffer.revives = snap.revives
		end
		local isOver = currentOffer.phase == "gameover"
		rankView, wasOver = World.Offer.follow(rankView, isOver, wasOver)
		render()
	end)
end

return OfferView
