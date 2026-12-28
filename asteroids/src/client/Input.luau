--!strict
-- Asteroids client input adapter (f0222): binds keyboard, gamepad (via Pad steer.held + right stick),
-- and touch (via Touch.track with look halves outside the 5 bottom buttons) at ACTION_PRIORITY (2000),
-- strictly below TestPurchase.PRIORITY (3000). Zero load-time side effects; everything runs in start().
local CockpitInput = require("@game/ReplicatedStorage/Asteroids/Logic/CockpitInput")
local Look = require("@game/ReplicatedStorage/Arcade/Logic/Look")
local Pad = require("@game/ReplicatedStorage/Arcade/Logic/Pad")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")
local Touch = require("@game/ReplicatedStorage/Arcade/Logic/Touch")

local ACTION_NAME = "AsteroidsCockpitControls"

local Input = {}
local started = false
local state = CockpitInput.new()
local arrows = Look.arrows()
local springState = Look.rest()
local pendingLook: Look.Look = Look.snap()
local rightStickX = 0
local rightStickY = 0
local padTuning = Pad.tune({ axes = "horizontal" })

function Input.start()
	if started then
		return
	end
	started = true

	local ContextActionService = game:GetService("ContextActionService")
	local GuiService = game:GetService("GuiService")
	local UserInputService = game:GetService("UserInputService")

	local steer = Pad.steerStart()
	local activePad: string? = nil
	local touchState = Touch.empty()
	local touchIds: { [any]: number } = {}
	local nextTouchId = 1

	local function resetInputs()
		steer = Pad.steerStart()
		rightStickX = 0
		rightStickY = 0
		CockpitInput.reset(state)
		arrows = Look.arrows()
		local cleared, _ = Touch.reset(touchState)
		touchState = cleared
		table.clear(touchIds)
	end

	local function trackPad(inputTypeName: string, magnitude: number): boolean
		if not Pad.isPad(inputTypeName) then
			return false
		end
		local nextPad = Pad.track(activePad, inputTypeName, magnitude, padTuning)
		if nextPad ~= activePad then
			activePad = nextPad
			resetInputs()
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

		local arrow = CockpitInput.arrowDir(keyName)
		if arrow ~= nil then
			if down and purchaseOpen then
				return Enum.ContextActionResult.Pass
			end
			arrows = Look.press(arrows, arrow :: Look.Dir, down)
			return Enum.ContextActionResult.Sink
		end

		if keyName == "ButtonR2" or keyName == "ButtonA" or keyName == "ButtonB" then
			if Pad.isPad(inputTypeName) then
				if down then
					if not trackPad(inputTypeName, 1) then
						return Enum.ContextActionResult.Pass
					end
				elseif activePad ~= nil and inputTypeName ~= activePad then
					return Enum.ContextActionResult.Pass
				end
			end
			CockpitInput.setPadButton(state, keyName, down, purchaseOpen)
			if down and purchaseOpen then
				return Enum.ContextActionResult.Pass
			end
			return Enum.ContextActionResult.Sink
		end

		CockpitInput.setKey(state, keyName, down, purchaseOpen)
		if down and purchaseOpen then
			return Enum.ContextActionResult.Pass
		end
		return Enum.ContextActionResult.Sink
	end

	ContextActionService:BindActionAtPriority(
		ACTION_NAME,
		handleAction,
		false,
		CockpitInput.ACTION_PRIORITY,
		Enum.KeyCode.A,
		Enum.KeyCode.D,
		Enum.KeyCode.W,
		Enum.KeyCode.Space,
		Enum.KeyCode.LeftShift,
		Enum.KeyCode.RightShift,
		Enum.KeyCode.Up,
		Enum.KeyCode.Down,
		Enum.KeyCode.Left,
		Enum.KeyCode.Right,
		Enum.KeyCode.ButtonR2,
		Enum.KeyCode.ButtonA,
		Enum.KeyCode.ButtonB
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
		for _, r in CockpitInput.touchLayout(w, h) do
			table.insert(buttons, { name = r.name, rect = { x = r.x, y = r.y, w = r.w, h = r.h } })
		end
		local sx, sy = Touch.toScreen(safeArea, input.Position.X, input.Position.Y)
		local ctx: Touch.Context = {
			width = w,
			buttons = buttons,
			left = CockpitInput.TOUCH_LEFT_USE :: Touch.Use,
			right = CockpitInput.TOUCH_RIGHT_USE :: Touch.Use,
		}
		local nextTouch, effects =
			Touch.track(touchState, { id = id :: number, phase = phase, x = sx, y = sy }, ctx)
		touchState = nextTouch
		if phase == "end" then
			touchIds[input] = nil
		end
		local purchaseOpen = TestPurchase.isOpen()
		for _, eff in effects do
			if eff.kind == "press" then
				CockpitInput.setTouchButton(state, eff.name, true, purchaseOpen)
			elseif eff.kind == "release" then
				CockpitInput.setTouchButton(state, eff.name, false, purchaseOpen)
			elseif eff.kind == "look" and not purchaseOpen then
				pendingLook = Look.mouse(pendingLook, eff.dx, eff.dy)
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
			CockpitInput.setPadSteer(state, steer.held, TestPurchase.isOpen())
			return
		elseif input.KeyCode == Enum.KeyCode.Thumbstick2 then
			local inputTypeName = input.UserInputType.Name
			local x = input.Position.X
			local y = input.Position.Y
			local mag = math.sqrt(x * x + y * y)
			if not trackPad(inputTypeName, mag) then
				return
			end
			rightStickX = x
			rightStickY = y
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
		resetInputs()
	end)
end

function Input.step(dt: number): (CockpitInput.Intent, Look.Look)
	local purchaseOpen = TestPurchase.isOpen()
	local look = pendingLook
	if not purchaseOpen and (rightStickX ~= 0 or rightStickY ~= 0) then
		local dyaw, dpitch = Pad.look(rightStickX, rightStickY, dt, padTuning)
		look = Look.turn(look, dyaw, dpitch)
	end
	springState = Look.spring(springState, look, arrows, dt)
	pendingLook = springState.look
	return CockpitInput.consume(state), springState.look
end

return Input
