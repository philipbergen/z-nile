--!strict
-- ReturnView (f0223): end-of-run overlay ScreenGui (DisplayOrder = 10, below Offer at 50), binding
-- Return/KeypadEnter/ButtonA at Outcome.RETURN_PRIORITY (2400), above CockpitInput (2000) and strictly
-- below OfferView (2600) and TestPurchase (3000). Zero load-time side effects.
local Outcome = require("@game/ReplicatedStorage/Asteroids/Logic/Outcome")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")

local ReturnView = {}
local started = false
local canTap = false
local lastOver = false
local tripState: Outcome.Trip = Outcome.NO_REPORT
local rankView: Outcome.RankView = Outcome.newRankView()

local fadeFrame: Frame? = nil
local bannerLabel: TextLabel? = nil
local detailLabel: TextLabel? = nil
local promptLabel: TextLabel? = nil
local revivesLabel: TextLabel? = nil
local rankLabel: TextLabel? = nil
local tapButton: TextButton? = nil
local toPortalRemote: RemoteEvent? = nil

local function makeLabel(parent: Instance, name: string, pos: UDim2, size: UDim2): TextLabel
	local lbl = Instance.new("TextLabel")
	lbl.Name = name
	lbl.BackgroundTransparency = 1
	lbl.Position = pos
	lbl.Size = size
	lbl.Text = ""
	lbl.TextColor3 = Color3.fromRGB(255, 255, 255)
	lbl.Parent = parent
	return lbl
end

function ReturnView.start()
	if started then
		return
	end
	started = true

	local ContextActionService = game:GetService("ContextActionService")
	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")

	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")
	local gui = Instance.new("ScreenGui")
	gui.Name = "EndOverlay"
	gui.ResetOnSpawn = false
	gui.DisplayOrder = 10
	gui.Parent = playerGui

	local fade = Instance.new("Frame")
	fade.Name = "Fade"
	fade.BackgroundColor3 = Color3.fromRGB(0, 0, 0)
	fade.BackgroundTransparency = 1
	fade.Size = UDim2.fromScale(1, 1)
	fade.Visible = false
	fade.Parent = gui
	fadeFrame = fade

	bannerLabel = makeLabel(gui, "Banner", UDim2.fromScale(0, 0.2), UDim2.fromScale(1, 0.14))
	detailLabel = makeLabel(gui, "Detail", UDim2.fromScale(0, 0.35), UDim2.fromScale(1, 0.08))
	revivesLabel = makeLabel(gui, "Revives", UDim2.fromScale(0, 0.43), UDim2.fromScale(1, 0.07))
	rankLabel = makeLabel(gui, "Rank", UDim2.fromScale(0, 0.50), UDim2.fromScale(1, 0.07))
	promptLabel = makeLabel(gui, "Prompt", UDim2.fromScale(0, 0.58), UDim2.fromScale(1, 0.08))

	local tap = Instance.new("TextButton")
	tap.Name = "Tap"
	tap.BackgroundTransparency = 1
	tap.Text = ""
	tap.Size = UDim2.fromScale(1, 1)
	tap.Visible = false
	tap.Parent = gui
	tapButton = tap

	local function go()
		if canTap and not TestPurchase.isOpen() and toPortalRemote ~= nil then
			toPortalRemote:FireServer()
		end
	end

	tap.Activated:Connect(go)

	ContextActionService:BindActionAtPriority(
		"AsteroidsReturn",
		function(_name: string, inputState: Enum.UserInputState, inputObject: InputObject)
			if inputState ~= Enum.UserInputState.Begin then
				return Enum.ContextActionResult.Pass
			end
			if not canTap or TestPurchase.isOpen() then
				return Enum.ContextActionResult.Pass
			end
			if not Outcome.isReturnKey(inputObject.KeyCode.Name) then
				return Enum.ContextActionResult.Pass
			end
			go()
			return Enum.ContextActionResult.Sink
		end,
		false,
		Outcome.RETURN_PRIORITY,
		Enum.KeyCode.Return,
		Enum.KeyCode.KeypadEnter,
		Enum.KeyCode.ButtonA
	)

	task.spawn(function()
		local remotes = ReplicatedStorage:WaitForChild("Asteroids"):WaitForChild("Remotes")
		toPortalRemote = remotes:WaitForChild("ToPortal") :: RemoteEvent
		local portalStatus = remotes:WaitForChild("PortalStatus") :: RemoteEvent
		portalStatus.OnClientEvent:Connect(function(phase: any, configured: any)
			local p: Outcome.TravelPhase = if phase == "going" or phase == "cooling" then phase else "idle"
			tripState = { phase = p, configured = configured == true }
		end)
		local rankRemote = remotes:WaitForChild("Rank") :: RemoteEvent
		rankRemote.OnClientEvent:Connect(function(run: any, rank: any, missed: any)
			if type(run) ~= "number" then
				return
			end
			local isOver = lastOver
			if rank ~= nil then
				rankView = Outcome.hearRank(rankView, run, rank, isOver)
			elseif missed ~= nil then
				rankView = Outcome.hearMiss(rankView, run, missed, isOver)
			end
			if rankLabel ~= nil then
				rankLabel.Text = Outcome.shownRank(rankView, isOver) or ""
			end
		end)
	end)
end

function ReturnView.show(overlay: Outcome.Overlay)
	local isOver = overlay.banner == "GAME OVER"
	rankView, lastOver = Outcome.follow(rankView, isOver, lastOver)
	local active = overlay.fade > 0
	canTap = overlay.tap
	if fadeFrame ~= nil then
		fadeFrame.Visible = active
		fadeFrame.BackgroundTransparency = 1 - overlay.fade
	end
	if bannerLabel ~= nil then
		bannerLabel.Visible = active
		bannerLabel.Text = overlay.banner or ""
	end
	if detailLabel ~= nil then
		detailLabel.Visible = active
		detailLabel.Text = overlay.detail or ""
	end
	if revivesLabel ~= nil then
		revivesLabel.Visible = active
		revivesLabel.Text = overlay.revivesLine or ""
	end
	if rankLabel ~= nil then
		rankLabel.Visible = isOver
		rankLabel.Text = Outcome.shownRank(rankView, isOver) or ""
	end
	if promptLabel ~= nil then
		promptLabel.Visible = active
		promptLabel.Text = overlay.prompt or ""
	end
	if tapButton ~= nil then
		tapButton.Visible = overlay.tap
	end
end

function ReturnView.trip(): Outcome.Trip
	return tripState
end

return ReturnView
