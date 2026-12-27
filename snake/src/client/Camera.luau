--!strict
-- First-person head camera adapter (f0213): 0.6-tile eye height, step interpolation, 120 ms eased turn,
-- free-look (arrows, right stick, touch drag), and boost FOV widening.
local Look = require("@game/ReplicatedStorage/Arcade/Logic/Look")
local Maps = require("@game/ReplicatedStorage/Snake/Logic/Maps")
local Pad = require("@game/ReplicatedStorage/Arcade/Logic/Pad")
local SnakeView = require("@game/ReplicatedStorage/Snake/Logic/SnakeView")

local Camera = {}

local tune = Look.tune({ turnSeconds = SnakeView.SCALE.turnSeconds })
local started = false
local lastSnap: SnakeView.Snapshot? = nil
local lastMap: number? = nil
local prevHead: Maps.Tile? = nil
local currHead: Maps.Tile? = nil
local movedAt = 0
local easedYaw: number? = nil
local heldArrows: Look.Arrows = Look.arrows()
local look: Look.Look = Look.snap()
local spring: Look.Spring = Look.rest()
local padX = 0
local padY = 0

local function findSelf(snap: SnakeView.Snapshot): SnakeView.SnakeSnap?
	for _, s in snap.snakes do
		if s.id == snap.selfId then
			return s
		end
	end
	return nil
end

function Camera.push(snap: SnakeView.Snapshot)
	lastSnap = snap
	local selfSnake = findSelf(snap)
	if selfSnake == nil or #selfSnake.body == 0 then
		prevHead = nil
		currHead = nil
		easedYaw = nil
		lastMap = snap.map
		return
	end
	local head = selfSnake.body[1]
	if lastMap ~= snap.map or selfSnake.state == "ready" then
		prevHead = nil
		currHead = { x = head.x, y = head.y }
		easedYaw = nil
		movedAt = os.clock()
		lastMap = snap.map
		return
	end
	if selfSnake.state ~= "alive" or snap.phase == "clear" then
		prevHead = nil
		currHead = { x = head.x, y = head.y }
		movedAt = os.clock()
		lastMap = snap.map
		return
	end
	if currHead == nil then
		prevHead = nil
		currHead = { x = head.x, y = head.y }
		movedAt = os.clock()
	elseif currHead.x ~= head.x or currHead.y ~= head.y then
		local dist = math.abs(head.x - currHead.x) + math.abs(head.y - currHead.y)
		if dist > 2 then
			prevHead = nil
			easedYaw = nil
		else
			prevHead = currHead
		end
		currHead = { x = head.x, y = head.y }
		movedAt = os.clock()
	end
end

function Camera.lookBy(dx: number, dy: number)
	look = Look.mouse(look, dx, dy, tune)
end

function Camera.arrows(a: Look.Arrows)
	heldArrows = a
end

function Camera.padLook(x: number, y: number)
	padX = x
	padY = y
end

function Camera.start()
	if started then
		return
	end
	started = true
	local RunService = game:GetService("RunService")
	RunService:BindToRenderStep("SnakeCamera", Enum.RenderPriority.Camera.Value + 1, function(dt: number)
		local cam = workspace.CurrentCamera
		local snap = lastSnap
		if cam == nil or snap == nil then
			return
		end
		local selfSnake = findSelf(snap)
		if selfSnake == nil or currHead == nil then
			return
		end
		local alpha = 1
		if selfSnake.state == "alive" and snap.phase == "play" and prevHead ~= nil then
			local rate = Maps.speed(snap.map) * (if selfSnake.boosting then 2 else 1)
			alpha = Look.alpha(os.clock() - movedAt, rate)
		end
		local tx, ty = SnakeView.interpolate(prevHead, currHead, alpha)
		local x, z = SnakeView.world(tx, ty)
		local targetYaw = SnakeView.headingYaw(selfSnake.heading)
		easedYaw = Look.ease(easedYaw, targetYaw, dt, tune)

		local dyaw, dpitch = Pad.look(padX, padY, dt)
		if dyaw ~= 0 or dpitch ~= 0 then
			look = Look.turn(look, dyaw, dpitch, tune)
		end
		spring = Look.spring(spring, look, heldArrows, dt, tune)
		look = spring.look

		cam.CameraType = Enum.CameraType.Scriptable
		cam.FieldOfView = SnakeView.SCALE.fieldOfView
			+ SnakeView.boostFov(selfSnake.boosting, selfSnake.state == "alive")
		cam.CFrame = CFrame.new(x, SnakeView.SCALE.eyeHeight, z)
			* CFrame.Angles(0, (easedYaw :: number) + look.yaw, 0)
			* CFrame.Angles(look.pitch, 0, 0)
	end)
end

return Camera
