--!strict
-- Tiling: computes wrap-around copies around the viewer's ship at their true shortest distance,
-- plus deterministic unwrapped 3-D visual tumble angles keyed by rock id.
local Field = require("./Field")

export type BodyKind = "rock" | "saucer" | "shot" | "saucerShot" | "ship"
export type Body = {
	id: number,
	kind: BodyKind,
	x: number,
	y: number,
	radius: number,
	size: string?,
	slot: number?,
}
export type Copy = {
	id: number,
	kind: BodyKind,
	dx: number,
	dy: number,
	dist: number,
	radius: number,
	size: string?,
	slot: number?,
	tileX: number,
	tileY: number,
}
export type Config = { drawRadius: number, maxCopies: number, tileRange: number }
export type Tumble = { rx: number, ry: number, rz: number }
export type TumbleConfig = { minRate: number, maxRate: number }

local Tiling = {}

Tiling.DEFAULT = table.freeze({
	drawRadius = 900,
	maxCopies = 128,
	tileRange = 1,
} :: Config)

Tiling.TUMBLE_DEFAULT = table.freeze({
	minRate = 0.35,
	maxRate = 1.4,
} :: TumbleConfig)

local TAU = 2 * math.pi

local function finite(v: number): boolean
	return type(v) == "number" and v == v and math.abs(v) ~= math.huge
end

local function hashUnit(n: number): number
	local h = math.sin(n * 12.9898 + 78.233) * 43758.5453123
	return h - math.floor(h)
end

local function axisAngle(id: number, salt: number, elapsed: number, minRate: number, maxRate: number): number
	local hPhase = hashUnit(id * 31 + salt * 17)
	local hRate = hashUnit(id * 53 + salt * 29 + 7)
	local hSign = hashUnit(id * 97 + salt * 41 + 13)
	local phase = hPhase * TAU
	local sign = if hSign < 0.5 then -1 else 1
	local rate = sign * (minRate + (maxRate - minRate) * hRate)
	return phase + rate * elapsed
end

local function compareCopies(a: Copy, b: Copy): boolean
	if a.dist ~= b.dist then
		return a.dist < b.dist
	end
	if a.id ~= b.id then
		return a.id < b.id
	end
	if a.tileX ~= b.tileX then
		return a.tileX < b.tileX
	end
	return a.tileY < b.tileY
end

function Tiling.copies(f: Field.Field, viewX: number, viewY: number, bodies: { Body }, cfg: Config?): { Copy }
	local c = cfg or Tiling.DEFAULT
	local maxCopies = math.max(0, math.floor(c.maxCopies))
	if maxCopies == 0 then
		return {}
	end
	local range = math.max(0, math.floor(c.tileRange))
	local out: { Copy } = {}
	for _, b in bodies do
		local wx, wy = Field.wrap(f, b.x, b.y)
		local bx, by = Field.delta(f, viewX, viewY, wx, wy)
		local limit = c.drawRadius + b.radius
		for tx = -range, range do
			local dx = bx + tx * f.width
			for ty = -range, range do
				local dy = by + ty * f.height
				local dist = math.sqrt(dx * dx + dy * dy)
				if dist <= limit then
					table.insert(out, {
						id = b.id,
						kind = b.kind,
						dx = dx,
						dy = dy,
						dist = dist,
						radius = b.radius,
						size = b.size,
						slot = b.slot,
						tileX = tx,
						tileY = ty,
					})
				end
			end
		end
	end
	table.sort(out, compareCopies)
	if #out > maxCopies then
		for i = #out, maxCopies + 1, -1 do
			out[i] = nil
		end
	end
	return out
end

function Tiling.tumble(id: number, elapsed: number, cfg: TumbleConfig?): Tumble
	local c = cfg or Tiling.TUMBLE_DEFAULT
	local t = if finite(elapsed) then elapsed else 0
	return {
		rx = axisAngle(id, 1, t, c.minRate, c.maxRate),
		ry = axisAngle(id, 2, t, c.minRate, c.maxRate),
		rz = axisAngle(id, 3, t, c.minRate, c.maxRate),
	}
end

return Tiling
