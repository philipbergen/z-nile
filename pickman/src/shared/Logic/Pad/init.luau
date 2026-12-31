--!strict
-- Pad: Pickman's gamepad button and direction map (f0146, c0204), engine-free. Generic stick folds, look rates and
-- active-controller tracking live in Arcade/Logic/Pad; adapters pass Arcade directions into Pad.intent.
local Movement = require("./Movement")
local View = require("./View")

export type Dir = "up" | "down" | "left" | "right"

local BUTTONS: { [string]: View.Action } = {
	ButtonA = "Jump", -- the bottom face button: PlayStation's cross, Xbox's A
	ButtonR2 = "Fire",
	ButtonY = "Pick", -- the wall pick (f0126; user, 2026-10-25: "Y / triangle")
	ButtonR3 = "Snap",
	ButtonL3 = "Boost", -- the left stick's click (f0143; user, 2026-10-26)
	DPadUp = "Forward",
	DPadDown = "Back",
	DPadLeft = "Left",
	DPadRight = "Right",
}

local DIRS: { [Dir]: Movement.Intent } = {
	up = "Forward",
	down = "Back",
	left = "Left",
	right = "Right",
}

local Pad = {}
Pad.BUTTONS = table.freeze(BUTTONS)
Pad.DIRS = table.freeze(DIRS)
Pad.CONTINUE = "ButtonA" -- continues on the overlay at the end of a run

function Pad.action(keyName: string): View.Action?
	return BUTTONS[keyName]
end

function Pad.intent(dir: Dir?): Movement.Intent?
	return if dir then DIRS[dir] else nil
end

return Pad
