--!strict
-- Invaders client input adapter (f0218): binds keyboard, gamepad (via Pad), and touch (solely via
-- Touch.track over UserInputService) strictly below TestPurchase.PRIORITY (3000).
-- Zero load-time side effects; everything runs in start().
local CannonInput = require("@game/ReplicatedStorage/Invaders/Logic/CannonInput")
local Pad = require("@game/ReplicatedStorage/Arcade/Logic/Pad")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")
local Touch = require("@game/ReplicatedStorage/Arcade/Logic/Touch")

local ACTION_NAME = "InvadersCannonControls"

local Input = {}
local started = false
local state = CannonInput.new()

function Input.start()
	if started then
		return
	end
	started = true

	local ContextActionService = game:GetService("ContextActionService")
	local GuiService = game:GetService("GuiService")
	local UserInputService = game:GetService("UserInputService")

	local padTuning = Pad.tune({ axes = "horizontal" })
	local steer = Pad.steerStart()
	local activePad: string? = nil
	local touchState = Touch.empty()
	local touchIds: { [any]: number } = {}
	local nextTouchId = 1

	local function resetPad()
		steer = Pad.steerStart()
		CannonInput.setPadSteer(state, nil, false)
		CannonInput.setPadButton(state, "DPadLeft", false, false)
		CannonInput.setPadButton(state, "DPadRight", false, false)
	end

	local function trackPad(inputTypeName: string, magnitude: number): boolean
		if not Pad.isPad(inputTypeName) then
			return false
		end
		local nextPad = Pad.track(activePad, inputTypeName, magnitude, padTuning)
		if nextPad ~= activePad then
			activePad = nextPad
			resetPad()
		end
		return inputTypeName == activePad
	end

	local function handleAction(
		_name: string,
		inputState: Enum.UserInputState,
		inputObject: InputObject
	): Enum.ContextActionResult
		local keyName = inputObject.KeyCode.Name
		local inputTypeName = inputObject.UserInputType.Name
		local purchaseOpen = TestPurchase.isOpen()
		local down = inputState == Enum.UserInputState.Begin
		local cancelState = (Enum.UserInputState :: any).Cancel
		local up = inputState == Enum.UserInputState.End or (cancelState ~= nil and inputState == cancelState)
		if not (down or up) then
			return Enum.ContextActionResult.Pass
		end

		if keyName == "ButtonA" then
			if Pad.isPad(inputTypeName) then
				if down then
					if not trackPad(inputTypeName, 1) then
						return Enum.ContextActionResult.Pass
					end
				elseif activePad ~= nil and inputTypeName ~= activePad then
					return Enum.ContextActionResult.Pass
				end
			end
			CannonInput.setPadButton(state, "ButtonA", down, purchaseOpen)
			-- Always Pass ButtonA so ReturnView (priority 1000) receives it on game over; CharacterAutoLoads is false.
			return Enum.ContextActionResult.Pass
		end

		if keyName == "DPadLeft" or keyName == "DPadRight" or keyName == "ButtonR2" then
			if Pad.isPad(inputTypeName) then
				if down then
					if not trackPad(inputTypeName, 1) then
						return Enum.ContextActionResult.Pass
					end
				elseif activePad ~= nil and inputTypeName ~= activePad then
					return Enum.ContextActionResult.Pass
				end
			end
			CannonInput.setPadButton(state, keyName, down, purchaseOpen)
			if down and purchaseOpen then
				return Enum.ContextActionResult.Pass
			end
			return Enum.ContextActionResult.Sink
		end

		CannonInput.setKey(state, keyName, down, purchaseOpen)
		if down and purchaseOpen then
			return Enum.ContextActionResult.Pass
		end
		return Enum.ContextActionResult.Sink
	end

	ContextActionService:BindActionAtPriority(
		ACTION_NAME,
		handleAction,
		false,
		CannonInput.ACTION_PRIORITY,
		Enum.KeyCode.A,
		Enum.KeyCode.D,
		Enum.KeyCode.Left,
		Enum.KeyCode.Right,
		Enum.KeyCode.Space,
		Enum.KeyCode.DPadLeft,
		Enum.KeyCode.DPadRight,
		Enum.KeyCode.ButtonA,
		Enum.KeyCode.ButtonR2
	)

	local function handleTouch(phase: Touch.Phase, input: InputObject, processed: boolean)
		if input.UserInputType ~= Enum.UserInputType.Touch then
			return
		end
		if (phase == "begin" or phase == "move") and processed then
			return
		end
		local id = touchIds[input]
		if phase == "begin" then
			if id == nil then
				id = nextTouchId
				nextTouchId += 1
				touchIds[input] = id
			end
		elseif id == nil then
			return
		end
		local ok, area = pcall(function(): any
			return GuiService:GetInsetArea(Enum.ScreenInsets.None)
		end)
		local safeArea = if ok then area else nil
		local cam = workspace.CurrentCamera
		local fbW = if cam ~= nil then cam.ViewportSize.X else 844
		local fbH = if cam ~= nil then cam.ViewportSize.Y else 390
		local w, h = Touch.screenSize(safeArea, fbW, fbH)
		local buttons: { Touch.Button } = {}
		for _, r in CannonInput.touchLayout(w, h) do
			table.insert(buttons, { name = r.name, rect = { x = r.x, y = r.y, w = r.w, h = r.h } })
		end
		local sx, sy = Touch.toScreen(safeArea, input.Position.X, input.Position.Y)
		local ctx: Touch.Context = { width = w, buttons = buttons, left = "none", right = "none" }
		local nextTouch, effects =
			Touch.track(touchState, { id = id :: number, phase = phase, x = sx, y = sy }, ctx)
		touchState = nextTouch
		if phase == "end" then
			touchIds[input] = nil
		end
		local purchaseOpen = TestPurchase.isOpen()
		for _, eff in effects do
			if eff.kind == "press" then
				CannonInput.setTouchButton(state, eff.name, true, purchaseOpen)
			elseif eff.kind == "release" then
				CannonInput.setTouchButton(state, eff.name, false, purchaseOpen)
			end
		end
	end

	UserInputService.InputChanged:Connect(function(input: InputObject, processed: boolean)
		if input.KeyCode == Enum.KeyCode.Thumbstick1 then
			local inputTypeName = input.UserInputType.Name
			local x = input.Position.X
			local y = input.Position.Y
			local mag = math.sqrt(x * x + y * y)
			if not trackPad(inputTypeName, mag) then
				return
			end
			local nextSteer = Pad.steer(steer, x, y, padTuning)
			steer = nextSteer
			CannonInput.setPadSteer(state, steer.held, TestPurchase.isOpen())
			return
		end
		handleTouch("move", input, processed)
	end)

	UserInputService.InputBegan:Connect(function(input: InputObject, processed: boolean)
		handleTouch("begin", input, processed)
	end)

	UserInputService.InputEnded:Connect(function(input: InputObject, processed: boolean)
		handleTouch("end", input, processed)
	end)

	UserInputService.WindowFocusReleased:Connect(function()
		CannonInput.reset(state)
		steer = Pad.steerStart()
		local cleared, _ = Touch.reset(touchState)
		touchState = cleared
		table.clear(touchIds)
	end)
end

function Input.step(): CannonInput.Intent
	return CannonInput.consume(state)
end

return Input
