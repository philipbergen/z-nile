--!strict
-- Input adapter (f0213): binds keyboard, gamepad, and touch controls at priority 2500 via arcade Pad/Touch/Look cores.
local Look = require("@game/ReplicatedStorage/Arcade/Logic/Look")
local Pad = require("@game/ReplicatedStorage/Arcade/Logic/Pad")
local Remotes = require("@game/ReplicatedStorage/Snake/RemoteNames")
local SnakeView = require("@game/ReplicatedStorage/Snake/Logic/SnakeView")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")
local Touch = require("@game/ReplicatedStorage/Arcade/Logic/Touch")

export type Hooks = {
	lookBy: (dx: number, dy: number) -> (),
	arrows: (a: Look.Arrows) -> (),
	padLook: (x: number, y: number) -> (),
}

local Controls = {}
local started = false

local function pressArrow(arrows: Look.Arrows, action: SnakeView.Action, down: boolean): Look.Arrows?
	if action == "LookUp" then
		return Look.press(arrows, "up", down)
	elseif action == "LookDown" then
		return Look.press(arrows, "down", down)
	elseif action == "LookLeft" then
		return Look.press(arrows, "left", down)
	elseif action == "LookRight" then
		return Look.press(arrows, "right", down)
	end
	return nil
end

function Controls.start(hooks: Hooks)
	if started then
		return
	end
	started = true

	local ContextActionService = game:GetService("ContextActionService")
	local GuiService = game:GetService("GuiService")
	local Players = game:GetService("Players")
	local UserInputService = game:GetService("UserInputService")

	local intentRemote = Remotes.get("Intent")
	local steerTune = Pad.tune({ axes = "horizontal" })

	local activePad: string? = nil
	local steerState: Pad.Steer = Pad.steerStart()
	local arrowsState: Look.Arrows = Look.arrows()
	local boostHeld = false
	local padLookActive = false
	local touchState: Touch.State = Touch.empty()
	local touchIds: { [any]: number } = {}
	local nextTouchId = 0

	local function sendTurn(dir: "Left" | "Right")
		intentRemote:FireServer("turn", dir)
	end

	local function setBoost(on: boolean)
		if on then
			boostHeld = true
			intentRemote:FireServer("boost", true)
		else
			boostHeld = false
			intentRemote:FireServer("boost", false)
		end
	end

	local function setPadLook(x: number, y: number)
		padLookActive = x ~= 0 or y ~= 0
		hooks.padLook(x, y)
	end

	local function resetInputs()
		setBoost(false)
		arrowsState = Look.arrows()
		hooks.arrows(arrowsState)
		steerState = Pad.steerStart()
		setPadLook(0, 0)
	end

	local function applyTouchEffects(effects: { Touch.Effect })
		for _, eff in effects do
			if eff.kind == "press" then
				if eff.name == "LEFT" then
					sendTurn("Left")
				elseif eff.name == "RIGHT" then
					sendTurn("Right")
				elseif eff.name == "BOOST" then
					setBoost(true)
				end
			elseif eff.kind == "release" then
				if eff.name == "BOOST" then
					setBoost(false)
				end
			elseif eff.kind == "look" then
				hooks.lookBy(eff.dx, eff.dy)
			end
		end
	end

	local function resetTouch()
		local nextState, effects = Touch.reset(touchState)
		touchState = nextState
		table.clear(touchIds)
		applyTouchEffects(effects)
	end

	local function insetArea(): Touch.Area?
		local ok, area = pcall(function(): any
			local r = (GuiService :: any):GetInsetArea(Enum.ScreenInsets.CoreUISafeInsets)
			if r ~= nil and r.Min ~= nil and r.Max ~= nil then
				return r
			end
			return nil
		end)
		if ok and area ~= nil then
			return area
		end
		return nil
	end

	local function currentLayout(): (SnakeView.TouchLayout, Touch.Area?)
		local area = insetArea()
		local cam = workspace.CurrentCamera
		local fbW = if cam ~= nil then cam.ViewportSize.X else 800
		local fbH = if cam ~= nil then cam.ViewportSize.Y else 400
		local w, h = Touch.screenSize(area, fbW, fbH)
		return SnakeView.touchLayout(w, h), area
	end

	local function touchContext(layout: SnakeView.TouchLayout): Touch.Context
		return {
			width = layout.width,
			buttons = layout.buttons :: any,
			left = layout.left,
			right = layout.right,
		}
	end

	local function touchIdOf(input: any): number
		local id = touchIds[input]
		if id == nil then
			nextTouchId += 1
			id = nextTouchId
			touchIds[input] = id
		end
		return id
	end

	local function isBlocked(): boolean
		return TestPurchase.isOpen() or UserInputService:GetFocusedTextBox() ~= nil
	end

	local function handleAction(_name: string, state: any, input: any): any
		if state == Enum.UserInputState.Cancel then
			resetInputs()
			return Enum.ContextActionResult.Sink
		end
		local isBegin = state == Enum.UserInputState.Begin
		local isEnd = state == Enum.UserInputState.End
		local isChange = state == Enum.UserInputState.Change
		if (isBegin or isChange) and isBlocked() then
			if padLookActive then
				setPadLook(0, 0)
			end
			if steerState.held ~= nil then
				steerState = Pad.steerStart()
			end
			return Enum.ContextActionResult.Pass
		end

		local inputTypeName = if input.UserInputType ~= nil then input.UserInputType.Name else ""
		local keyName = if input.KeyCode ~= nil then input.KeyCode.Name else ""
		local isStick = keyName == "Thumbstick1" or keyName == "Thumbstick2"
		local pos = input.Position

		if Pad.isPad(inputTypeName) then
			local mag = if isStick and pos ~= nil
				then math.sqrt(pos.X * pos.X + pos.Y * pos.Y)
				elseif isBegin then 1
				else 0
			local nextPad = Pad.track(activePad, inputTypeName, mag)
			if nextPad ~= activePad and activePad ~= nil then
				if boostHeld then
					setBoost(false)
				end
				steerState = Pad.steerStart()
				setPadLook(0, 0)
			end
			activePad = nextPad
			if inputTypeName ~= activePad then
				return Enum.ContextActionResult.Pass
			end
		end

		if keyName == "Thumbstick1" then
			if isChange or isEnd then
				local sx = if isEnd or pos == nil then 0 else pos.X
				local sy = if isEnd or pos == nil then 0 else pos.Y
				local nextSteer, dir = Pad.steer(steerState, sx, sy, steerTune)
				steerState = nextSteer
				if dir == "left" then
					sendTurn("Left")
				elseif dir == "right" then
					sendTurn("Right")
				end
			end
			return Enum.ContextActionResult.Sink
		end

		if keyName == "Thumbstick2" then
			if isChange and pos ~= nil then
				setPadLook(pos.X, pos.Y)
			elseif isEnd then
				setPadLook(0, 0)
			end
			return Enum.ContextActionResult.Sink
		end

		local action: SnakeView.Action? = SnakeView.keyAction(keyName)
		if action == nil then
			action = SnakeView.padAction(keyName)
		end
		if action == nil then
			return Enum.ContextActionResult.Pass
		end

		if action == "LookUp" or action == "LookDown" or action == "LookLeft" or action == "LookRight" then
			if isBegin or isEnd then
				local nextArrows = pressArrow(arrowsState, action, isBegin)
				if nextArrows ~= nil then
					arrowsState = nextArrows
					hooks.arrows(arrowsState)
				end
			end
			return Enum.ContextActionResult.Sink
		end

		if action == "Boost" then
			if isBegin then
				setBoost(true)
			elseif isEnd then
				setBoost(false)
			end
			return Enum.ContextActionResult.Sink
		end

		if isBegin and (action == "Left" or action == "Right") then
			sendTurn(action)
		end
		return Enum.ContextActionResult.Sink
	end

	ContextActionService:BindActionAtPriority(
		"SnakeControls",
		handleAction,
		false,
		SnakeView.CONTROLS_PRIORITY,
		Enum.KeyCode.A,
		Enum.KeyCode.D,
		Enum.KeyCode.Space,
		Enum.KeyCode.Up,
		Enum.KeyCode.Down,
		Enum.KeyCode.Left,
		Enum.KeyCode.Right,
		Enum.KeyCode.DPadLeft,
		Enum.KeyCode.DPadRight,
		Enum.KeyCode.ButtonR2,
		Enum.KeyCode.Thumbstick1,
		Enum.KeyCode.Thumbstick2
	)

	UserInputService.WindowFocusReleased:Connect(function()
		resetInputs()
		resetTouch()
	end)

	-- Disable Roblox's built-in mobile thumbstick/jump controls so Snake's bottom-left LEFT button and look zone stay clear.
	GuiService.TouchControlsEnabled = false

	local touchGui: any = nil
	local function renderTouchButtons(layout: SnakeView.TouchLayout)
		if not UserInputService.TouchEnabled then
			if touchGui ~= nil then
				touchGui.Enabled = false
			end
			return
		end
		if touchGui == nil then
			local playerGui = Players.LocalPlayer:WaitForChild("PlayerGui")
			local screen = Instance.new("ScreenGui")
			screen.Name = "SnakeTouch"
			screen.ResetOnSpawn = false
			screen.ScreenInsets = Enum.ScreenInsets.CoreUISafeInsets
			screen.Parent = playerGui
			touchGui = screen
		end
		touchGui.Enabled = true
		touchGui:ClearAllChildren()
		for _, btn in layout.buttons do
			local label = Instance.new("TextLabel")
			label.Name = btn.name
			label.Text = btn.name
			label.Position = UDim2.fromOffset(btn.rect.x, btn.rect.y)
			label.Size = UDim2.fromOffset(btn.rect.w, btn.rect.h)
			label.BackgroundTransparency = 0.35
			label.BackgroundColor3 = Color3.fromRGB(30, 35, 45)
			label.TextColor3 = Color3.fromRGB(245, 245, 250)
			label.Parent = touchGui
		end
	end

	local initialLayout = currentLayout()
	renderTouchButtons(initialLayout)

	local function handleTouch(phase: Touch.Phase, input: any, gameProcessed: boolean?)
		if input.UserInputType ~= Enum.UserInputType.Touch then
			return
		end
		if phase == "begin" and (gameProcessed or isBlocked()) then
			return
		end
		local layout, area = currentLayout()
		local sx, sy = Touch.toScreen(area, input.Position.X, input.Position.Y)
		local id = touchIdOf(input)
		local nextState, effects =
			Touch.track(touchState, { id = id, phase = phase, x = sx, y = sy }, touchContext(layout))
		touchState = nextState
		if phase == "end" then
			touchIds[input] = nil
		end
		applyTouchEffects(effects)
	end

	UserInputService.InputBegan:Connect(function(input: any, gameProcessed: boolean)
		handleTouch("begin", input, gameProcessed)
	end)
	UserInputService.InputChanged:Connect(function(input: any, _gameProcessed: boolean)
		handleTouch("move", input, false)
	end)
	UserInputService.InputEnded:Connect(function(input: any, _gameProcessed: boolean)
		handleTouch("end", input, false)
	end)

	local cam = workspace.CurrentCamera
	if cam ~= nil then
		cam:GetPropertyChangedSignal("ViewportSize"):Connect(function()
			resetTouch()
			local layout = currentLayout()
			renderTouchButtons(layout)
		end)
	end
end

return Controls
