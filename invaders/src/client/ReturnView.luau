--!strict
-- ReturnView (f0219): client return-to-portal button and key bindings.
-- Binds Return/KeypadEnter/ButtonA at RunEnd.RETURN_PRIORITY (1000), strictly below OFFER_PRIORITY (2000)
-- and TestPurchase.PRIORITY (3000), and gates activation on canReturn, available, phase == "idle", and not TestPurchase.isOpen().
local RunEnd = require("@game/ReplicatedStorage/Invaders/Logic/RunEnd")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")

local ACTION_NAME = "InvadersReturnControls"

local ReturnView = {}
local started = false

function ReturnView.start(remotes: Folder?): boolean
	if started then
		return false
	end
	started = true

	local ContextActionService = game:GetService("ContextActionService")
	local Players = game:GetService("Players")
	local ReplicatedStorage = game:GetService("ReplicatedStorage")

	local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")
	local screen = Instance.new("ScreenGui")
	screen.Name = "InvadersReturn"
	screen.ResetOnSpawn = false
	screen.Enabled = false

	local returnBtn = Instance.new("TextButton")
	returnBtn.Name = "ReturnToPortal"
	returnBtn.Text = "RETURN TO PORTAL"
	returnBtn.Size = UDim2.fromScale(0.35, 0.1)
	returnBtn.Position = UDim2.fromScale(0.325, 0.78)
	returnBtn.TextScaled = true
	returnBtn.Active = false
	returnBtn.Parent = screen

	screen.Parent = playerGui

	local toPortalRemote: RemoteEvent? = nil
	local canReturn = false
	local phase = "idle"
	local available = false

	local function ready(): boolean
		return canReturn and available and phase == "idle"
	end

	local function render()
		screen.Enabled = canReturn
		returnBtn.Active = ready()
		if not available then
			returnBtn.Text = "PORTAL UNAVAILABLE"
		elseif phase == "going" then
			returnBtn.Text = "RETURNING..."
		elseif phase == "cooling" then
			returnBtn.Text = "RETRYING..."
		else
			returnBtn.Text = "RETURN TO PORTAL"
		end
	end

	local function send()
		if not ready() or TestPurchase.isOpen() or toPortalRemote == nil then
			return
		end
		toPortalRemote:FireServer()
	end

	returnBtn.Activated:Connect(function()
		send()
	end)

	ContextActionService:BindActionAtPriority(
		ACTION_NAME,
		function(
			_name: string,
			inputState: Enum.UserInputState,
			_inputObject: InputObject
		): Enum.ContextActionResult
			if inputState ~= Enum.UserInputState.Begin or not ready() or TestPurchase.isOpen() then
				return Enum.ContextActionResult.Pass
			end
			send()
			return Enum.ContextActionResult.Sink
		end,
		false,
		RunEnd.RETURN_PRIORITY,
		Enum.KeyCode.Return,
		Enum.KeyCode.KeypadEnter,
		Enum.KeyCode.ButtonA
	)

	task.spawn(function()
		local folder = remotes or ReplicatedStorage:WaitForChild("Invaders"):WaitForChild("Remotes")
		toPortalRemote = folder:WaitForChild("ToPortal") :: RemoteEvent
		local statusRemote = folder:WaitForChild("PortalStatus") :: RemoteEvent
		local revStateRemote = folder:WaitForChild("ReviveState") :: RemoteEvent

		statusRemote.OnClientEvent:Connect(function(newPhase: string, isAvailable: boolean)
			phase = newPhase
			available = isAvailable == true
			render()
		end)

		revStateRemote.OnClientEvent:Connect(function(v: RunEnd.View)
			canReturn = v.canReturn == true
			render()
		end)
	end)

	return true
end

return ReturnView
