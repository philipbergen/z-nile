--!strict
-- CockpitInput: maps keyboard, gamepad (steer.held), and touch buttons into Asteroids intents,
-- and lays out the 5 bottom-region touch buttons leaving both open halves for cockpit look.
export type Intent = { turn: number, thrust: boolean, fire: boolean, hyperspace: boolean }
export type TouchRect = { name: string, side: "left" | "right", x: number, y: number, w: number, h: number }
export type State = {
	keys: { a: boolean, d: boolean, w: boolean, left: boolean, right: boolean, up: boolean },
	padDir: string?,
	padThrust: boolean,
	touch: { rotateLeft: boolean, rotateRight: boolean, thrust: boolean, fire: boolean, hyper: boolean },
	firePending: boolean,
	hyperPending: boolean,
}

local CockpitInput = {}

CockpitInput.TOUCH_LEFT_USE = "look"
CockpitInput.TOUCH_RIGHT_USE = "look"
CockpitInput.ACTION_PRIORITY = 2000
CockpitInput.MIN_TARGET = 44

function CockpitInput.new(): State
	return {
		keys = { a = false, d = false, w = false, left = false, right = false, up = false },
		padDir = nil,
		padThrust = false,
		touch = {
			rotateLeft = false,
			rotateRight = false,
			thrust = false,
			fire = false,
			hyper = false,
		},
		firePending = false,
		hyperPending = false,
	}
end

function CockpitInput.setKey(s: State, key: string, down: boolean, purchaseOpen: boolean?)
	local blocked = purchaseOpen == true
	if key == "A" then
		if down and blocked then
			return
		end
		s.keys.a = down
	elseif key == "Left" then
		if down and blocked then
			return
		end
		s.keys.left = down
	elseif key == "D" then
		if down and blocked then
			return
		end
		s.keys.d = down
	elseif key == "Right" then
		if down and blocked then
			return
		end
		s.keys.right = down
	elseif key == "W" then
		if down and blocked then
			return
		end
		s.keys.w = down
	elseif key == "Up" then
		if down and blocked then
			return
		end
		s.keys.up = down
	elseif key == "Space" then
		if down and not blocked then
			s.firePending = true
		end
	elseif key == "LeftShift" or key == "RightShift" then
		if down and not blocked then
			s.hyperPending = true
		end
	end
end

function CockpitInput.setPadSteer(s: State, dir: string?, purchaseOpen: boolean?)
	if dir == nil then
		s.padDir = nil
		return
	end
	if purchaseOpen == true then
		return
	end
	if dir == "left" or dir == "right" then
		s.padDir = dir
	else
		s.padDir = nil
	end
end

function CockpitInput.setPadButton(s: State, button: string, down: boolean, purchaseOpen: boolean?)
	local blocked = purchaseOpen == true
	if button == "ButtonR2" then
		if down and blocked then
			return
		end
		s.padThrust = down
	elseif button == "ButtonA" then
		if down and not blocked then
			s.firePending = true
		end
	elseif button == "ButtonB" then
		if down and not blocked then
			s.hyperPending = true
		end
	end
end

function CockpitInput.setTouchButton(s: State, name: string, down: boolean, purchaseOpen: boolean?)
	local blocked = purchaseOpen == true
	if name == "rotateLeft" then
		if down and blocked then
			return
		end
		s.touch.rotateLeft = down
	elseif name == "rotateRight" then
		if down and blocked then
			return
		end
		s.touch.rotateRight = down
	elseif name == "thrust" then
		if down and blocked then
			return
		end
		s.touch.thrust = down
	elseif name == "fire" then
		if down and not blocked then
			s.firePending = true
		end
	elseif name == "hyper" then
		if down and not blocked then
			s.hyperPending = true
		end
	end
end

function CockpitInput.reset(s: State)
	s.keys.a = false
	s.keys.d = false
	s.keys.w = false
	s.keys.left = false
	s.keys.right = false
	s.keys.up = false
	s.padDir = nil
	s.padThrust = false
	s.touch.rotateLeft = false
	s.touch.rotateRight = false
	s.touch.thrust = false
	s.touch.fire = false
	s.touch.hyper = false
	s.firePending = false
	s.hyperPending = false
end

function CockpitInput.consume(s: State): Intent
	local left = s.keys.a or s.keys.left or s.padDir == "left" or s.touch.rotateLeft
	local right = s.keys.d or s.keys.right or s.padDir == "right" or s.touch.rotateRight
	local turn = (if left then 1 else 0) - (if right then 1 else 0)
	local thrust = s.keys.w or s.keys.up or s.padThrust or s.touch.thrust
	local fire = s.firePending
	local hyperspace = s.hyperPending
	s.firePending = false
	s.hyperPending = false
	return {
		turn = turn,
		thrust = thrust,
		fire = fire,
		hyperspace = hyperspace,
	}
end

function CockpitInput.touchLayout(width: number, height: number): { TouchRect }
	local minTarget = CockpitInput.MIN_TARGET
	local half = width / 2
	local pad = math.min(12, math.max(0, math.floor((half - minTarget * 3) / 4)))
	local gap = math.min(8, math.max(0, math.floor((half - pad * 2 - minTarget * 3) / 2)))
	local maxBtnW = math.floor((half - pad * 2 - gap * 2) / 3)
	local btnW = math.max(minTarget, math.min(80, maxBtnW))
	local vPad = math.min(12, math.max(0, math.floor(height / 2 - minTarget)))
	local btnH = math.max(minTarget, math.min(64, math.floor(height / 2 - vPad * 2)))
	local y = height - vPad - btnH

	local leftSide: "left" = "left"
	local rightSide: "right" = "right"
	local rRightX = width - pad - btnW
	local rMidX = rRightX - gap - btnW
	local rLeftX = rMidX - gap - btnW

	return {
		{ name = "rotateLeft", side = leftSide, x = pad, y = y, w = btnW, h = btnH },
		{ name = "rotateRight", side = leftSide, x = pad + btnW + gap, y = y, w = btnW, h = btnH },
		{ name = "thrust", side = rightSide, x = rLeftX, y = y, w = btnW, h = btnH },
		{ name = "fire", side = rightSide, x = rMidX, y = y, w = btnW, h = btnH },
		{ name = "hyper", side = rightSide, x = rRightX, y = y, w = btnW, h = btnH },
	}
end

function CockpitInput.arrowDir(key: string): string?
	if key == "Up" then
		return "up"
	elseif key == "Down" then
		return "down"
	elseif key == "Left" then
		return "left"
	elseif key == "Right" then
		return "right"
	end
	return nil
end

return CockpitInput
