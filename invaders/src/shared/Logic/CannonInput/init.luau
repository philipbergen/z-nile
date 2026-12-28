--!strict
-- CannonInput: pure input state for Invaders (f0218). Tracks keyboard keys independently,
-- horizontal gamepad steer and buttons, and touch LEFT/RIGHT/FIRE buttons. Drops new presses
-- while a purchase overlay is open while allowing releases to clear held state.
export type Intent = { move: number, fire: boolean }
export type Side = "left" | "right"
export type TouchRect = { name: string, side: Side, x: number, y: number, w: number, h: number }
export type State = {
	keys: { a: boolean, d: boolean, left: boolean, right: boolean },
	padDir: string?,
	padButtons: { left: boolean, right: boolean },
	touch: { left: boolean, right: boolean },
	firePending: boolean,
}

local CannonInput = {}
CannonInput.ACTION_PRIORITY = 2000 -- strictly below TestPurchase.PRIORITY (3000)
CannonInput.MIN_TARGET = 44 -- matches Touch.MIN_TARGET

function CannonInput.new(): State
	return {
		keys = { a = false, d = false, left = false, right = false },
		padDir = nil,
		padButtons = { left = false, right = false },
		touch = { left = false, right = false },
		firePending = false,
	}
end

function CannonInput.setKey(s: State, key: string, down: boolean, purchaseOpen: boolean?)
	if purchaseOpen == true and down then
		return
	end
	if key == "A" or key == "a" then
		s.keys.a = down
	elseif key == "D" or key == "d" then
		s.keys.d = down
	elseif key == "Left" then
		s.keys.left = down
	elseif key == "Right" then
		s.keys.right = down
	elseif key == "Space" then
		if down then
			s.firePending = true
		end
	end
end

function CannonInput.setPadSteer(s: State, dir: string?, purchaseOpen: boolean?)
	if purchaseOpen == true and dir ~= nil then
		return
	end
	if dir == "left" or dir == "right" then
		s.padDir = dir
	elseif dir == nil then
		s.padDir = nil
	end
end

function CannonInput.setPadButton(s: State, button: string, down: boolean, purchaseOpen: boolean?)
	if purchaseOpen == true and down then
		return
	end
	if button == "DPadLeft" then
		s.padButtons.left = down
	elseif button == "DPadRight" then
		s.padButtons.right = down
	elseif button == "ButtonA" or button == "ButtonR2" then
		if down then
			s.firePending = true
		end
	end
end

function CannonInput.setTouchButton(s: State, name: string, down: boolean, purchaseOpen: boolean?)
	if purchaseOpen == true and down then
		return
	end
	if name == "left" then
		s.touch.left = down
	elseif name == "right" then
		s.touch.right = down
	elseif name == "fire" then
		if down then
			s.firePending = true
		end
	end
end

function CannonInput.reset(s: State)
	s.keys.a = false
	s.keys.d = false
	s.keys.left = false
	s.keys.right = false
	s.padDir = nil
	s.padButtons.left = false
	s.padButtons.right = false
	s.touch.left = false
	s.touch.right = false
	s.firePending = false
end

function CannonInput.consume(s: State): Intent
	local wantLeft = s.keys.a or s.keys.left or s.padDir == "left" or s.padButtons.left or s.touch.left
	local wantRight = s.keys.d or s.keys.right or s.padDir == "right" or s.padButtons.right or s.touch.right
	local move = 0
	if wantLeft and not wantRight then
		move = -1
	elseif wantRight and not wantLeft then
		move = 1
	end
	local fire = s.firePending
	s.firePending = false
	return { move = move, fire = fire }
end

function CannonInput.touchLayout(width: number, height: number): { TouchRect }
	local minTarget = CannonInput.MIN_TARGET
	local halfW = math.floor(width / 2)
	local halfH = math.ceil(height / 2)
	local availH = height - halfH

	local margin = math.min(16, math.max(8, math.floor(math.min(width, height) * 0.03)))
	local gap = math.min(16, math.max(8, math.floor(width * 0.02)))
	-- Guarantee two non-overlapping targets fit in [0, halfW) even on narrow portrait screens.
	if 2 * minTarget + 2 * margin + gap > halfW then
		margin = math.max(0, math.floor((halfW - 2 * minTarget) / 3))
		gap = math.max(0, halfW - 2 * minTarget - 2 * margin)
	end
	if minTarget + margin > availH then
		margin = math.max(0, availH - minTarget)
	end

	local maxMoveW = math.max(minTarget, math.floor((halfW - 2 * margin - gap) / 2))
	local moveW = math.min(88, maxMoveW)
	local moveH = math.min(72, math.max(minTarget, availH - margin))
	if moveH > moveW then
		moveH = math.max(minTarget, moveW)
	end
	local moveY = height - margin - moveH

	local maxFire = math.max(minTarget, math.min(halfW - 2 * margin, availH - margin))
	local fireSize = math.min(88, maxFire)
	local fireX = width - margin - fireSize
	local fireY = height - margin - fireSize

	return {
		{
			name = "left",
			side = "left",
			x = margin,
			y = moveY,
			w = moveW,
			h = moveH,
		},
		{
			name = "right",
			side = "left",
			x = margin + moveW + gap,
			y = moveY,
			w = moveW,
			h = moveH,
		},
		{
			name = "fire",
			side = "right",
			x = fireX,
			y = fireY,
			w = fireSize,
			h = fireSize,
		},
	}
end

return CannonInput
