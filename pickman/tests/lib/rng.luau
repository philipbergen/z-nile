--!strict
-- Deterministic Arcade Rng streams matching Pickman's Sessions.luau streams, for non-unit specs
-- (tests/acceptance/, tests/place/, tests/scenario/). Unit specs use local pure stubs (tests/meta/tiers.luau).
local ArcadeRng = require("@arcade/Logic/Rng")

export type Draw = (n: number) -> number
export type Draws = { ghosts: Draw, blaster: Draw, picks: Draw }

local rng = {}

rng.GHOSTS = table.freeze({ multiplier = 16807, mix = 1, offset = 0 } :: ArcadeRng.Stream)
rng.BLASTER = table.freeze({ multiplier = 16807, mix = 48271, offset = 11 } :: ArcadeRng.Stream)
rng.PICKS = table.freeze({ multiplier = 48271, mix = 69621, offset = 7 } :: ArcadeRng.Stream)

function rng.ghosts(seed: number): Draw
	return ArcadeRng.draw(ArcadeRng.new(seed, rng.GHOSTS))
end

function rng.blaster(seed: number): Draw
	return ArcadeRng.draw(ArcadeRng.new(seed, rng.BLASTER))
end

function rng.picks(seed: number): Draw
	return ArcadeRng.draw(ArcadeRng.new(seed, rng.PICKS))
end

function rng.session(seed: number): Draws
	return {
		ghosts = rng.ghosts(seed),
		blaster = rng.blaster(seed),
		picks = rng.picks(seed),
	}
end

return rng
