--!strict
-- FieldRadar: pure 2-D field to 3-D world, top-down radar, and cannon-seat camera framing (f0218).
export type CameraFrame = { px: number, py: number, pz: number, tx: number, ty: number, tz: number }

local FieldRadar = {}
FieldRadar.FIELD_WIDTH = 224
FieldRadar.SOLO_DEPTH = 232
FieldRadar.PAIR_DEPTH = 464
FieldRadar.SCALE = 0.25 -- 56 studs wide x 58 deep (solo) / 116 deep (pair)
FieldRadar.CAMERA_BACK = 20 -- studs behind cannon base line
FieldRadar.CAMERA_HEIGHT = 6.5
FieldRadar.CAMERA_LOOK_Y = 2
FieldRadar.CAMERA_LOOK_Z = -32
FieldRadar.CAMERA_FOV = 70 -- vertical FOV degrees

local function finite(v: any): boolean
	return type(v) == "number" and v == v and v ~= math.huge and v ~= -math.huge
end

function FieldRadar.toWorld(x: number, d: number, y: number?): (number, number, number)
	local s = FieldRadar.SCALE
	return (x - FieldRadar.FIELD_WIDTH / 2) * s, y or 0, -d * s
end

function FieldRadar.radarNorm(x: number, d: number, fieldWidth: number, fieldDepth: number): (number, number)
	if
		not finite(x)
		or not finite(d)
		or not finite(fieldWidth)
		or not finite(fieldDepth)
		or fieldWidth <= 0
		or fieldDepth <= 0
	then
		return 0.5, 0.5
	end
	local u = math.clamp(x / fieldWidth, 0, 1)
	local v = math.clamp(1 - d / fieldDepth, 0, 1)
	return u, v
end

function FieldRadar.cameraFrame(cannonX: number, fieldWidth: number?): CameraFrame
	local w = if fieldWidth ~= nil
			and finite(fieldWidth)
			and fieldWidth > 0
		then fieldWidth
		else FieldRadar.FIELD_WIDTH
	local cx = if finite(cannonX) then cannonX else w / 2
	local px = (cx - w / 2) * FieldRadar.SCALE
	return {
		px = px,
		py = FieldRadar.CAMERA_HEIGHT,
		pz = FieldRadar.CAMERA_BACK,
		tx = px,
		ty = FieldRadar.CAMERA_LOOK_Y,
		tz = FieldRadar.CAMERA_LOOK_Z,
	}
end

return FieldRadar
