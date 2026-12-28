--!strict
-- Config: visual palette, scale, camera FOV, and sound configuration for Invaders (f0218).
local FieldRadar = require("./Logic/FieldRadar")

return table.freeze({
	SCALE = FieldRadar.SCALE,
	CAMERA_FOV = FieldRadar.CAMERA_FOV,
	GROUND_COLOR = Color3.fromRGB(16, 20, 32),
	CANNON_COLOR = Color3.fromRGB(80, 255, 140),
	ALLY_COLOR = Color3.fromRGB(90, 200, 255),
	BUNKER_COLOR = Color3.fromRGB(90, 240, 120),
	SHOT_COLOR = Color3.fromRGB(255, 255, 210),
	BOMB_COLOR = Color3.fromRGB(255, 130, 90),
	MYSTERY_COLOR = Color3.fromRGB(255, 65, 95),
	ROW_COLORS = table.freeze({
		Color3.fromRGB(130, 255, 140),
		Color3.fromRGB(130, 255, 210),
		Color3.fromRGB(130, 210, 255),
		Color3.fromRGB(255, 220, 120),
		Color3.fromRGB(255, 140, 190),
	}),
	BEAT_SOUND_ID = "",
	FIRE_SOUND_ID = "",
	HIT_SOUND_ID = "",
	MYSTERY_SOUND_ID = "",
	BEAT_BASE_PITCH = 1.0,
})
