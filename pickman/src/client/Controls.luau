--!strict
-- Client adapter: binds the key map from View and relays intents to the server. The movement keys, the fire key
-- and the jump (a hop, f0101) send intents; the arrow look is the camera's, handed in through Controls.keys (f0104). On a touch
-- screen it feeds every finger through Touch's fold and applies what it emits (d0149): the steer circle's turns (a
-- pull up folds the boost's touch taps, f0143), the look circle's point (to the camera, through Controls.keys) and
-- its tap's hop, FIRE and PICK; the knobs go to the hook HudView gives.
local ContextActionService = game:GetService("ContextActionService")
local GuiService = game:GetService("GuiService") :: any -- the type library lacks GetInsetArea
local ReplicatedStorage = game:GetService("ReplicatedStorage")
local UserInputService = game:GetService("UserInputService")

local ArcadeLook = require("@game/ReplicatedStorage/Arcade/Logic/Look")
local ArcadePad = require("@game/ReplicatedStorage/Arcade/Logic/Pad")
local ArcadeTouch = require("@game/ReplicatedStorage/Arcade/Logic/Touch")
local Blaster = require("@game/ReplicatedStorage/Pickman/Logic/Blaster")
local Boost = require("@game/ReplicatedStorage/Pickman/Logic/Boost")
local Hop = require("@game/ReplicatedStorage/Pickman/Logic/Hop")
local Maze = require("@game/ReplicatedStorage/Pickman/Logic/Maze")
local Movement = require("@game/ReplicatedStorage/Pickman/Logic/Movement")
local Pad = require("@game/ReplicatedStorage/Pickman/Logic/Pad")
local Touch = require("@game/ReplicatedStorage/Pickman/Logic/Touch")
local View = require("@game/ReplicatedStorage/Pickman/Logic/View")

-- What the keys drive besides the intents: the camera's arrow look, the way a shot would go now (nil before the
-- first snapshot), and where the touch look circle points the view (d0149: quarter turns from the heading, nil
-- when let go).
export type Keys = {
	arrows: (ArcadeLook.Arrows) -> (),
	aim: () -> Maze.Heading?,
	point: ((quarters: number?) -> ())?,
}

local STEER_FOLD: Touch.SteerFold = {
	start = ArcadePad.steerStart,
	step = ArcadePad.steer,
}

local Controls = {}

local keys: Keys? = nil
local held: ArcadeLook.Arrows = ArcadeLook.arrows()

function Controls.keys(k: Keys)
	keys = k
end

function Controls.start(
	onSnap: () -> (),
	onTouch: ((held: boolean) -> ())?,
	buttons: (() -> Touch.Buttons?)?,
	onKnobs: ((Touch.Knobs) -> ())?
)
	local intent =
		ReplicatedStorage:WaitForChild("Pickman"):WaitForChild("Remotes"):WaitForChild("Intent") :: RemoteEvent

	-- the shot goes the way Camera.aim says now; nothing before the first snapshot or without Controls.keys
	local function fire()
		local k = keys
		local h: Maze.Heading? = if k then k.aim() else nil
		if h then
			intent:FireServer(Blaster.intent(h))
		end
	end

	-- the double tap of forward (f0143): one fold for the keys and the D-pad, one for touch swipes (the stick's own
	-- is Sticks'); a pair asks the server for a boost, after the Forward both presses already sent
	local keyTaps, touchTaps = Boost.taps(), Boost.taps()

	local function handle(
		_name: string,
		state: Enum.UserInputState,
		input: InputObject
	): Enum.ContextActionResult
		local action: View.Action? = View.action(input.KeyCode.Name) or Pad.action(input.KeyCode.Name)
		local k = keys
		if state == Enum.UserInputState.Begin then
			if action == "Snap" then
				onSnap()
			elseif Movement.isIntent(action) then
				intent:FireServer(action)
				if action == "Forward" then
					local pair: boolean
					keyTaps, pair = Boost.tap(keyTaps, os.clock())
					if pair then
						intent:FireServer(Boost.INTENT)
					end
				end
			elseif action == "Boost" then
				intent:FireServer(Boost.INTENT) -- the left stick's click, alone
			elseif action == "Fire" then
				fire()
			elseif action == "Jump" then
				intent:FireServer(Hop.INTENT)
			elseif action == "Pick" then
				intent:FireServer(View.PICK_INTENT)
			end
		end
		-- the arrows are held: they look while down, and a cancelled input (focus lost) lets go
		local down = state == Enum.UserInputState.Begin
		if down or state == Enum.UserInputState.End or state == Enum.UserInputState.Cancel then
			local nextHeld = ArcadeLook.press(held, View.lookDir(action), down)
			if
				nextHeld.up ~= held.up
				or nextHeld.down ~= held.down
				or nextHeld.left ~= held.left
				or nextHeld.right ~= held.right
			then
				held = nextHeld
				if k then
					k.arrows(held)
				end
			end
		end
		-- the pad's continue is FlowView's too (f0146): it jumps here and goes on to FlowView's binding
		if input.KeyCode.Name == Pad.CONTINUE then
			return Enum.ContextActionResult.Pass
		end
		return Enum.ContextActionResult.Sink
	end

	local codes: { EnumItem } = {}
	for name in View.KEYS do
		table.insert(codes, (Enum.KeyCode :: any)[name])
	end
	for name in Pad.BUTTONS do
		table.insert(codes, (Enum.KeyCode :: any)[name])
	end
	ContextActionService:BindActionAtPriority(
		"PickmanControls",
		handle,
		false,
		Enum.ContextActionPriority.High.Value,
		table.unpack(codes)
	)

	-- Roblox's own thumbstick and jump button would sit where the circles are
	GuiService.TouchControlsEnabled = false
	local fingers = Touch.empty()
	local ids: { [InputObject]: number } = {}
	local lastId = 0
	local touching = false
	local laidOut: Touch.Buttons? = nil -- the controls the held fingers were measured against

	-- Held while any physical touch is down, including one the fold ignored: it still moves the locked mouse.
	local function hold()
		local down = next(ids) ~= nil
		if down ~= touching then
			touching = down
			if onTouch then
				onTouch(touching)
			end
		end
	end

	-- Every finger is let go: the view springs back and the knobs centre. Fingers still down stay unheard until
	-- they lift (their ids stay, so the mouse stays held).
	local function forget()
		fingers = Touch.empty()
		local k = keys
		if k and k.point then
			k.point(nil)
		end
		if onKnobs then
			onKnobs({})
		end
	end

	-- The controls now. When they moved (a turn, the top bar shown or hidden), a held finger's pull would be measured
	-- from the new place, so every finger is let go first (the fold's source changed).
	local function controlsNow(): Touch.Context
		local placed = if buttons then buttons() else nil
		if laidOut ~= nil and not Touch.same(placed, laidOut) then
			forget()
		end
		laidOut = placed
		return placed or {}
	end

	local function apply(effects: { Touch.Effect })
		for _, effect in effects do
			if effect.kind == "turn" then
				intent:FireServer(effect.intent)
				if effect.intent == "Forward" then
					local pair: boolean
					touchTaps, pair = Boost.tap(touchTaps, os.clock())
					if pair then
						intent:FireServer(Boost.INTENT)
					end
				end
			elseif effect.kind == "point" then
				local k = keys
				if k and k.point then
					k.point(effect.quarters)
				end
			elseif effect.kind == "fire" then
				fire()
			elseif effect.kind == "hop" then
				intent:FireServer(Hop.INTENT)
			elseif effect.kind == "pick" then
				intent:FireServer(View.PICK_INTENT) -- the PICK button (f0126), as F and Y send it
			end
		end
	end

	-- Every path into the fold (a touch event, a tap timer) goes through here: the controls are read first, so a
	-- re-layout lets every finger go before the fold sees them; then the fold, its effects, and the knobs.
	local function step(fold: (Touch.State, Touch.Context) -> (Touch.State, { Touch.Effect }))
		local placed = controlsNow()
		local effects
		fingers, effects = fold(fingers, placed)
		apply(effects)
		if onKnobs then
			onKnobs(Touch.knobs(fingers, placed))
		end
	end

	-- Every touch event is converted to screen pixels, read afresh each time: the first frames can report an empty
	-- area, and a rotation changes it.
	local function onInput(input: InputObject, phase: Touch.Phase)
		if input.UserInputType ~= Enum.UserInputType.Touch then
			return
		end
		local id = ids[input]
		if id == nil then
			if phase ~= "begin" then
				return
			end
			lastId += 1
			id = lastId
			ids[input] = id
		end
		if phase == "end" then
			ids[input] = nil
		end
		local sx, sy = ArcadeTouch.toScreen(
			GuiService:GetInsetArea(Enum.ScreenInsets.None),
			input.Position.X,
			input.Position.Y
		)
		local event: Touch.Event = { id = id, phase = phase, x = sx, y = sy, t = os.clock() }
		step(function(state: Touch.State, placed: Touch.Context): (Touch.State, { Touch.Effect })
			return Touch.track(state, event, placed, STEER_FOLD)
		end)
		local f = fingers.fingers[id]
		if phase == "begin" and f and f.zone == "look" then
			-- a thumb that rests without moving sends no events: once a tap's time has passed, its own timer asks the
			-- fold, through the same step (so a re-layout meanwhile has let it go first), by this finger's id (ids are
			-- never reused): a finger lifted or let go meanwhile is simply not there
			task.delay(Touch.TAP_SECONDS, function()
				step(function(state: Touch.State, placed: Touch.Context): (Touch.State, { Touch.Effect })
					return Touch.hold(state, id, placed)
				end)
			end)
		end
		hold()
	end

	UserInputService.InputBegan:Connect(function(input: InputObject, _: boolean)
		onInput(input, "begin")
	end)
	UserInputService.InputChanged:Connect(function(input: InputObject, _: boolean)
		onInput(input, "move")
	end)
	UserInputService.InputEnded:Connect(function(input: InputObject, _: boolean)
		onInput(input, "end")
	end)
	-- a touch held while the window loses focus may never end; drop every finger so no control stays held
	UserInputService.WindowFocusReleased:Connect(function()
		forget()
		ids = {}
		hold()
	end)
end

return Controls
