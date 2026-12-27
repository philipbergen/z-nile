--!strict
-- Pure first-person projections, input maps, and touch layout for Snake.
local Maps = require("./Maps")
local World = require("./World")

export type RGB = { r: number, g: number, b: number }
export type Rect = { x: number, y: number, w: number, h: number }
export type Action = "Left" | "Right" | "Boost" | "LookUp" | "LookDown" | "LookLeft" | "LookRight"
export type TouchControl = { name: "LEFT" | "RIGHT" | "BOOST", rect: Rect }
export type TouchLayout = {
	width: number,
	height: number,
	buttons: { TouchControl },
	left: "look",
	right: "look",
}
export type SnakeSnap = {
	id: number,
	name: string,
	body: { Maps.Tile },
	heading: Maps.Heading,
	lives: number,
	score: number,
	state: World.SnakeState,
	timer: number,
	boosting: boolean,
}
export type GoldenSnap = { x: number, y: number, timer: number }
export type Snapshot = {
	seq: number,
	map: number,
	side: number,
	goal: number,
	phase: World.Phase,
	timer: number,
	walls: { Maps.Wall }?,
	apples: { Maps.Tile },
	golden: GoldenSnap?,
	crumbs: { Maps.Tile },
	snakes: { SnakeSnap },
	selfId: number,
	mapChanged: boolean,
}
export type BodyRender = {
	id: number,
	name: string,
	color: RGB,
	heading: Maps.Heading,
	state: World.SnakeState,
	boosting: boolean,
	headVisible: boolean,
	body: { Maps.Tile },
}
export type MinimapWall = { x: number, y: number, w: number, h: number }
export type MinimapDot = { x: number, y: number }
export type MinimapSnake = {
	id: number,
	isSelf: boolean,
	color: RGB,
	heading: Maps.Heading,
	state: World.SnakeState,
	body: { MinimapDot },
}
export type MinimapData = {
	walls: { MinimapWall },
	apples: { MinimapDot },
	golden: { x: number, y: number, fraction: number }?,
	crumbs: { MinimapDot },
	snakes: { MinimapSnake },
}
export type HudData = {
	lengthText: string,
	length: number,
	goal: number,
	map: number,
	lives: number,
	score: number,
	banner: string,
	showBoost: boolean,
	goldenSeconds: number?,
}

local SnakeView = {}

SnakeView.SCALE = table.freeze({
	tileSize = 4,
	eyeRatio = 0.6,
	wallRatio = 1.0,
	eyeHeight = 2.4,
	wallHeight = 4.0,
	fieldOfView = 70,
	boostFov = 8,
	turnSeconds = 0.12,
})
SnakeView.CONTROLS_PRIORITY = 2500
SnakeView.MIN_TOUCH_TARGET = 44
SnakeView.TOUCH_BUTTON_SIZE = 72
SnakeView.TOUCH_MARGIN = 16
SnakeView.COLORS = table.freeze({
	table.freeze({ r = 70, g = 210, b = 110 }),
	table.freeze({ r = 70, g = 170, b = 255 }),
	table.freeze({ r = 255, g = 150, b = 60 }),
	table.freeze({ r = 225, g = 90, b = 220 }),
	table.freeze({ r = 70, g = 230, b = 220 }),
	table.freeze({ r = 245, g = 225, b = 75 }),
	table.freeze({ r = 255, g = 95, b = 125 }),
	table.freeze({ r = 170, g = 240, b = 95 }),
})
SnakeView.FOOD_COLORS = table.freeze({
	apple = table.freeze({ r = 230, g = 55, b = 55 }),
	golden = table.freeze({ r = 255, g = 210, b = 45 }),
	crumb = table.freeze({ r = 235, g = 145, b = 55 }),
})
SnakeView.KEYS = table.freeze({
	A = "Left" :: Action,
	D = "Right" :: Action,
	Space = "Boost" :: Action,
	Up = "LookUp" :: Action,
	Down = "LookDown" :: Action,
	Left = "LookLeft" :: Action,
	Right = "LookRight" :: Action,
})
SnakeView.PAD_KEYS = table.freeze({
	DPadLeft = "Left" :: Action,
	DPadRight = "Right" :: Action,
	ButtonR2 = "Boost" :: Action,
})

local YAW_BY_HEADING: { [Maps.Heading]: number } = {
	N = 0,
	W = math.pi / 2,
	S = math.pi,
	E = -math.pi / 2,
}

local function finite(v: number): boolean
	return type(v) == "number" and v == v and math.abs(v) ~= math.huge
end

function SnakeView.world(tx: number, ty: number): (number, number)
	local s = SnakeView.SCALE.tileSize
	return (tx - 0.5) * s, (ty - 0.5) * s
end

function SnakeView.headingYaw(h: Maps.Heading): number
	return YAW_BY_HEADING[h]
end

function SnakeView.interpolate(prevHead: Maps.Tile?, currHead: Maps.Tile, alpha: number): (number, number)
	if prevHead == nil then
		return currHead.x, currHead.y
	end
	local dist = math.abs(currHead.x - prevHead.x) + math.abs(currHead.y - prevHead.y)
	if dist > 2 then
		return currHead.x, currHead.y
	end
	local a = if finite(alpha) then math.clamp(alpha, 0, 1) else 1
	return prevHead.x + (currHead.x - prevHead.x) * a, prevHead.y + (currHead.y - prevHead.y) * a
end

function SnakeView.boostFov(boosting: boolean, alive: boolean): number
	if boosting and alive then
		return SnakeView.SCALE.boostFov
	end
	return 0
end

function SnakeView.color(id: number): RGB
	local idx = ((math.max(1, math.floor(id)) - 1) % #SnakeView.COLORS) + 1
	return SnakeView.COLORS[idx]
end

function SnakeView.bodyParts(snakes: { SnakeSnap }, selfId: number): { BodyRender }
	local out: { BodyRender } = table.create(#snakes)
	for i, s in snakes do
		out[i] = {
			id = s.id,
			name = s.name,
			color = SnakeView.color(s.id),
			heading = s.heading,
			state = s.state,
			boosting = s.boosting,
			headVisible = s.id ~= selfId,
			body = s.body,
		}
	end
	return out
end

function SnakeView.minimap(snap: Snapshot, cachedWalls: { Maps.Wall }): MinimapData
	local side = snap.side
	if side <= 0 then
		return {
			walls = {},
			apples = {},
			golden = nil,
			crumbs = {},
			snakes = {},
		}
	end
	local sourceWalls: { Maps.Wall } = if snap.walls ~= nil then snap.walls else cachedWalls
	local walls: { MinimapWall } = table.create(#sourceWalls)
	for i, w in sourceWalls do
		if w.dir == "H" then
			walls[i] = {
				x = (w.x - 1) / side,
				y = (w.y - 1) / side,
				w = w.length / side,
				h = 1 / side,
			}
		else
			walls[i] = {
				x = (w.x - 1) / side,
				y = (w.y - 1) / side,
				w = 1 / side,
				h = w.length / side,
			}
		end
	end
	local apples: { MinimapDot } = table.create(#snap.apples)
	for i, a in snap.apples do
		apples[i] = { x = (a.x - 0.5) / side, y = (a.y - 0.5) / side }
	end
	local golden: { x: number, y: number, fraction: number }? = nil
	if snap.golden ~= nil then
		local life = World.TUNING.goldenLifeSeconds
		golden = {
			x = (snap.golden.x - 0.5) / side,
			y = (snap.golden.y - 0.5) / side,
			fraction = math.clamp(snap.golden.timer / life, 0, 1),
		}
	end
	local crumbs: { MinimapDot } = table.create(#snap.crumbs)
	for i, c in snap.crumbs do
		crumbs[i] = { x = (c.x - 0.5) / side, y = (c.y - 0.5) / side }
	end
	local snakes: { MinimapSnake } = table.create(#snap.snakes)
	for i, s in snap.snakes do
		local dots: { MinimapDot } = table.create(#s.body)
		for j, pt in s.body do
			dots[j] = { x = (pt.x - 0.5) / side, y = (pt.y - 0.5) / side }
		end
		snakes[i] = {
			id = s.id,
			isSelf = s.id == snap.selfId,
			color = SnakeView.color(s.id),
			heading = s.heading,
			state = s.state,
			body = dots,
		}
	end
	return {
		walls = walls,
		apples = apples,
		golden = golden,
		crumbs = crumbs,
		snakes = snakes,
	}
end

function SnakeView.hud(snap: Snapshot): HudData
	local selfSnake: SnakeSnap? = nil
	for _, s in snap.snakes do
		if s.id == snap.selfId then
			selfSnake = s
			break
		end
	end
	local length = 0
	local lives = 0
	local score = 0
	local showBoost = false
	local banner = ""
	if selfSnake ~= nil then
		length = #selfSnake.body
		lives = selfSnake.lives
		score = selfSnake.score
		showBoost = selfSnake.boosting and selfSnake.state == "alive"
	end
	if snap.phase == "clear" then
		banner = "MAP CLEAR"
	elseif selfSnake ~= nil and selfSnake.state == "ready" then
		banner = "Ready"
	end
	local goldenSeconds: number? = nil
	if snap.golden ~= nil then
		goldenSeconds = math.max(1, math.ceil(snap.golden.timer))
	end
	return {
		lengthText = `{length} / {snap.goal}`,
		length = length,
		goal = snap.goal,
		map = snap.map,
		lives = lives,
		score = score,
		banner = banner,
		showBoost = showBoost,
		goldenSeconds = goldenSeconds,
	}
end

function SnakeView.keyAction(keyName: any): Action?
	if type(keyName) ~= "string" then
		return nil
	end
	return (SnakeView.KEYS :: { [string]: Action })[keyName]
end

function SnakeView.padAction(keyName: any): Action?
	if type(keyName) ~= "string" then
		return nil
	end
	return (SnakeView.PAD_KEYS :: { [string]: Action })[keyName]
end

function SnakeView.touchLayout(width: number, height: number): TouchLayout
	local margin = SnakeView.TOUCH_MARGIN
	local maxRow = math.floor((height - 3 * margin) / 2)
	local sz = math.max(SnakeView.MIN_TOUCH_TARGET, math.min(SnakeView.TOUCH_BUTTON_SIZE, maxRow))
	local rightY = math.max(0, height - sz - margin)
	local boostY = math.max(0, rightY - sz - margin)
	local rightX = math.max(0, width - sz - margin)
	local buttons: { TouchControl } = {
		{ name = "LEFT", rect = { x = margin, y = rightY, w = sz, h = sz } },
		{ name = "RIGHT", rect = { x = rightX, y = rightY, w = sz, h = sz } },
		{ name = "BOOST", rect = { x = rightX, y = boostY, w = sz, h = sz } },
	}
	return {
		width = width,
		height = height,
		buttons = buttons,
		left = "look",
		right = "look",
	}
end

return SnakeView
