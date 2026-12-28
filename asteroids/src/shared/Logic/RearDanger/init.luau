--!strict
-- RearDanger: computes the screen-edge glow alert for threats closing in from behind across the wrap.
local Field = require("./Field")

export type ThreatKind = "rock" | "saucer" | "saucershot"
export type Threat = { kind: ThreatKind, x: number, y: number, vx: number, vy: number, radius: number }
export type Config = { maxDist: number, rearCos: number, closeSpeed: number, sideThreshold: number }
export type Side = "left" | "right" | "center" | "none"
export type Alert = { intensity: number, side: Side, kind: ThreatKind?, distance: number? }

local RearDanger = {}

RearDanger.DEFAULT = table.freeze({
	maxDist = 260,
	rearCos = -0.15,
	closeSpeed = 0.05,
	sideThreshold = 0.25,
} :: Config)

local WEIGHTS: { [ThreatKind]: number } = table.freeze({
	saucershot = 1.0,
	saucer = 0.9,
	rock = 0.85,
})

function RearDanger.compute(
	f: Field.Field,
	shipX: number,
	shipY: number,
	shipVx: number,
	shipVy: number,
	heading: number,
	threats: { Threat },
	cfg: Config?
): Alert
	local c = cfg or RearDanger.DEFAULT
	local fx, fy = Field.unit(heading)
	local bestScore = 0
	local bestDist = math.huge
	local bestKind: ThreatKind? = nil
	local bestSide: Side = "none"

	for _, t in threats do
		local dx, dy = Field.delta(f, shipX, shipY, t.x, t.y)
		local d = math.sqrt(dx * dx + dy * dy)
		if d > 0 then
			local ed = math.max(0, d - t.radius)
			if ed < c.maxDist then
				local ux, uy = dx / d, dy / d
				local dotAhead = ux * fx + uy * fy
				if dotAhead <= c.rearCos then
					local rvx, rvy = t.vx - shipVx, t.vy - shipVy
					local closing = -(rvx * ux + rvy * uy)
					if closing >= c.closeSpeed then
						local weight = WEIGHTS[t.kind] or 0.85
						local score = math.clamp((1 - ed / c.maxDist) * weight, 0, 1)
						if score > 0 and (score > bestScore or (score == bestScore and ed < bestDist)) then
							bestScore = score
							bestDist = ed
							bestKind = t.kind
							local sideDot = ux * fy - uy * fx
							if sideDot > c.sideThreshold then
								bestSide = "right"
							elseif sideDot < -c.sideThreshold then
								bestSide = "left"
							else
								bestSide = "center"
							end
						end
					end
				end
			end
		end
	end

	if bestKind == nil then
		return { intensity = 0, side = "none", kind = nil, distance = nil }
	end
	return { intensity = bestScore, side = bestSide, kind = bestKind, distance = bestDist }
end

return RearDanger
