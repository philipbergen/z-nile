--!strict
-- Radar: round top-down radar centered on the viewer's ship and rotated to the ship's heading.
local Field = require("./Field")

export type BlipKind = "rock" | "saucer" | "shot" | "saucerShot" | "ally"
export type InputBlip = { kind: BlipKind, x: number, y: number, size: string? }
export type Blip = { kind: BlipKind, rx: number, ry: number, size: string?, clamped: boolean }
export type Config = { range: number }

local Radar = {}

Radar.DEFAULT = table.freeze({
	range = 640,
} :: Config)

local function finite(v: number): boolean
	return type(v) == "number" and v == v and math.abs(v) ~= math.huge
end

function Radar.project(
	f: Field.Field,
	viewX: number,
	viewY: number,
	heading: number,
	blips: { InputBlip },
	cfg: Config?
): { Blip }
	local c = cfg or Radar.DEFAULT
	local range = c.range
	local fx, fy = Field.unit(heading)
	local out: { Blip } = {}
	for _, b in blips do
		if finite(b.x) and finite(b.y) then
			local dx, dy = Field.delta(f, viewX, viewY, b.x, b.y)
			local ahead = dx * fx + dy * fy
			local right = dx * fy - dy * fx
			local rx = right / range
			local ry = ahead / range
			local len2 = rx * rx + ry * ry
			local clamped = false
			if len2 > 1 then
				local len = math.sqrt(len2)
				rx /= len
				ry /= len
				clamped = true
			end
			table.insert(out, {
				kind = b.kind,
				rx = rx,
				ry = ry,
				size = b.size,
				clamped = clamped,
			})
		end
	end
	return out
end

return Radar
