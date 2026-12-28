--!strict
-- Asteroids rendering and HUD tuning constants (f0222). Engine-free so both server and client can require it.
return table.freeze({
	SCALE = 0.25,
	CAMERA_HEIGHT = 3,
	FOV = 75,
	RADAR_SIZE = 140,
	RADAR_BLIP_SIZE = 6,
	COLORS = table.freeze({
		ROCK = table.freeze({ 165, 165, 175 }),
		SAUCER = table.freeze({ 255, 110, 90 }),
		SHOT = table.freeze({ 255, 245, 140 }),
		SAUCER_SHOT = table.freeze({ 255, 80, 210 }),
		SHIP = table.freeze({ 90, 210, 255 }),
		GLOW = table.freeze({ 255, 65, 55 }),
		SHIELD = table.freeze({ 120, 230, 255 }),
		HYPERSPACE = table.freeze({ 60, 80, 220 }),
	}),
	BODY_Y = table.freeze({
		rock = 2.5,
		saucer = 3.0,
		shot = 2.5,
		saucerShot = 2.5,
		ship = 2.5,
	}),
	ROCK_RADIUS = table.freeze({
		large = 40,
		medium = 20,
		small = 10,
	}),
	SAUCER_RADIUS = table.freeze({
		large = 20,
		small = 10,
	}),
	SHIP_RADIUS = 12,
	SHOT_RADIUS = 3,
	SAUCER_SHOT_RADIUS = 4,
	SNAPSHOT_RATE = 30,
	BACK_SECONDS = 15,
})
