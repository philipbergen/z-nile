--!strict
-- LevelPicker (f0396): client adapter for Pickman's start-level picker inside Pickman's Buttons slot.
-- Shows ◀ and ▶ when PickmanBest >= 2 and Pickman's PLAY button is visible, handles taps and
-- ContextActionService (PortalStartLevel), and notifies PlayButtons when the chosen level changes.
local ContextActionService = game:GetService("ContextActionService")
local Players = game:GetService("Players")
local UserInputService = game:GetService("UserInputService")

local CarouselView = require("./CarouselView")
local StartLevel = require("@game/ReplicatedStorage/Shared/Logic/StartLevel")
local TestPurchase = require("@game/ReplicatedStorage/Arcade/TestPurchase")

local LevelPicker = {}

local started = false
local chosen: number? = nil
local slotVisible = false
local slotNoted = false
local downButton: TextButton? = nil
local upButton: TextButton? = nil
local listeners: { () -> () } = {}

local function best(): number
	local me = Players.LocalPlayer
	local raw = if me ~= nil then me:GetAttribute(StartLevel.ATTRIBUTE) else nil
	return StartLevel.decode({ best = raw }).best
end

local function notify()
	for _, fn in listeners do
		fn()
	end
end

local function render()
	local p = StartLevel.picker(best(), chosen)
	local show = slotVisible and p.shown
	local slots = StartLevel.slots(slotNoted)
	local function drawArrow(btn: TextButton?, slot: StartLevel.Slot, live: boolean)
		if btn == nil then
			return
		end
		btn.Visible = show
		btn.Active = live
		btn.AutoButtonColor = live
		btn.BackgroundColor3 = if live then Color3.fromRGB(255, 221, 0) else Color3.fromRGB(90, 90, 90)
		btn.Position = UDim2.fromScale(slot.x, slot.y)
		btn.Size = UDim2.fromScale(slot.width, slot.height)
	end
	drawArrow(downButton, slots.down, p.down)
	drawArrow(upButton, slots.up, p.up)
end

local function stepBy(delta: number)
	chosen = StartLevel.step(best(), chosen, delta)
	render()
	notify()
end

local function makeArrow(parent: Instance, name: string, text: string, delta: number): TextButton
	local b = Instance.new("TextButton")
	b.Name = name
	b.Text = text
	b.Selectable = false
	b.TextScaled = true
	b.Font = Enum.Font.GothamBold
	b.TextColor3 = Color3.new(0, 0, 0)
	b.Visible = false
	b.Parent = parent
	b.Activated:Connect(function()
		local p = StartLevel.picker(best(), chosen)
		if TestPurchase.isOpen() or not slotVisible or not p.shown then
			return
		end
		local live = if delta < 0 then p.down else p.up
		if not live then
			return
		end
		stepBy(delta)
	end)
	return b
end

-- Creates LevelDown/LevelUp in Pickman's Buttons slot and listens for attribute/key changes; idempotent.
function LevelPicker.start()
	if started then
		return
	end
	started = true
	local frame = CarouselView.card(StartLevel.TITLE)
	local slot = if frame ~= nil then frame:FindFirstChild("Buttons") else nil
	if slot ~= nil then
		downButton = makeArrow(slot, "LevelDown", "◀", -1)
		upButton = makeArrow(slot, "LevelUp", "▶", 1)
	end
	local me = Players.LocalPlayer
	if me ~= nil then
		me:GetAttributeChangedSignal(StartLevel.ATTRIBUTE):Connect(function()
			render()
			notify()
		end)
	end
	local keys: { any } = {}
	for name in StartLevel.KEYS do
		table.insert(keys, (Enum.KeyCode :: any)[name])
	end
	ContextActionService:BindActionAtPriority(
		StartLevel.ACTION,
		function(_: string, state: Enum.UserInputState, input: InputObject): Enum.ContextActionResult
			if UserInputService:GetFocusedTextBox() ~= nil then
				return Enum.ContextActionResult.Pass
			end
			if state ~= Enum.UserInputState.Begin or TestPurchase.isOpen() then
				return Enum.ContextActionResult.Pass
			end
			if CarouselView.focused() ~= StartLevel.TITLE or not slotVisible then
				return Enum.ContextActionResult.Pass
			end
			local p = StartLevel.picker(best(), chosen)
			local delta = StartLevel.keyStep(input.KeyCode.Name)
			if not p.shown or delta == nil then
				return Enum.ContextActionResult.Pass
			end
			stepBy(delta)
			return Enum.ContextActionResult.Sink
		end,
		false,
		StartLevel.PRIORITY,
		table.unpack(keys)
	)
	render()
	if StartLevel.picker(best(), chosen).shown then
		notify()
	end
end

-- Returns the chosen start level when name is Pickman and best >= 2, else nil.
function LevelPicker.level(name: string): number?
	if name ~= StartLevel.TITLE then
		return nil
	end
	local p = StartLevel.picker(best(), chosen)
	return if p.shown then p.level else nil
end

-- Registers a listener invoked whenever PickmanBest or the chosen start level changes.
function LevelPicker.changed(fn: () -> ())
	table.insert(listeners, fn)
end

-- Updates arrow visibility and layout inside Pickman's Buttons slot when PlayButtons redraws.
function LevelPicker.sync(visible: boolean, noted: boolean)
	slotVisible = visible
	slotNoted = noted
	render()
end

return LevelPicker
