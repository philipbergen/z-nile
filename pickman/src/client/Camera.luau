--!strict
-- Client adapter: a scripted first-person camera at the latest replicated position.
local RunService = game:GetService("RunService")
local UserInputService = game:GetService("UserInputService")

local ArcadeLook = require("@game/ReplicatedStorage/Arcade/Logic/Look")
local ArcadePad = require("@game/ReplicatedStorage/Arcade/Logic/Pad")
local Awareness = require("@game/ReplicatedStorage/Pickman/Logic/Awareness")
local Boost = require("@game/ReplicatedStorage/Pickman/Logic/Boost")
local Hop = require("@game/ReplicatedStorage/Pickman/Logic/Hop")
local Maze = require("@game/ReplicatedStorage/Pickman/Logic/Maze")
local Session = require("@game/ReplicatedStorage/Pickman/Logic/Session")
local View = require("@game/ReplicatedStorage/Pickman/Logic/View")

local Camera = {}

local prev: Session.Snapshot? = nil
local latest: Session.Snapshot? = nil
local arrived = 0
local look: ArcadeLook.Look = ArcadeLook.snap()
local steer: ArcadeLook.Spring = ArcadeLook.rest() -- the arrow look, as of the last frame
local arrows: ArcadeLook.Arrows = ArcadeLook.arrows()
local point: number? = nil -- d0149: where the touch look circle points (quarter turns, nil when let go)
local hopped: number? = nil -- the tick the latest hop started, from the server's frame (f0101)
local hopTicks: number? = nil -- that hop's length, from the frame (f0126's longer jumps)
local readyEnd: number? = nil -- the step the latest READY pause ends and play starts (f0234), nil before any
local boosted: number? = nil -- the tick the latest boost started, from the server's frame (f0143)
local yaw: number? = nil
local padStick: ((name: string) -> (number?, number?, string?))? = nil -- the driving controller's sticks (Pads.stick)
local cursor = false -- the mouse is free (and shown) for a prompt
local current: Awareness.Pose? = nil
local eye: number? = nil -- the eye height the camera last drew, for PelletView's beacons (f0235)
-- a touch looked, or a finger went down or came up, since the last render step; and a finger is down (the
-- locked mouse's delta is then the touch)
local lookedThisFrame, mouseHeld = false, false

-- Snapshots only move forward: a connected client's session is never replaced.
function Camera.push(snap: Session.Snapshot)
	if latest == nil or snap.tick > latest.tick then
		prev = latest
		latest = snap
		arrived = os.clock()
	end
end

-- The camera's pose in tile coordinates and its yaw as View and Awareness define it, as of the last frame,
-- for other client views.
function Camera.pose(): Awareness.Pose?
	return current
end

-- The eye height in world studs that the camera last drew (nil before the first snapshot).
function Camera.eye(): number?
	return eye
end

function Camera.snap()
	look = ArcadeLook.snap()
end

-- Where the touch look circle points the view (d0149): quarter turns from the heading, positive left, the pitch
-- level; nil when it is let go, and the view springs back as it does after the arrows.
function Camera.point(quarters: number?)
	point = quarters
end

-- Whether a touch finger is down; while it is, the mouse delta is not applied. The frame of the change is
-- skipped too: a finger that lifts before the render step has already moved the mouse this frame.
function Camera.holdMouse(held: boolean)
	mouseHeld = held
	lookedThisFrame = true
end

-- The arrow keys held (f0104): they look, and the view springs back when they are let go.
function Camera.arrows(a: ArcadeLook.Arrows)
	arrows = { up = a.up, down = a.down, left = a.left, right = a.right }
end

-- The spy hop (f0101): the tick the latest hop started, as the server's frame says (nil: none yet). The server
-- decides when a hop starts and when the player is airborne; the camera only shows it.
function Camera.hopped(tick: number?)
	hopped = tick
end

-- The latest hop's length in steps, as the server's frame says (nil: Hop.TICKS).
function Camera.hopTicks(ticks: number?)
	hopTicks = ticks
end

-- The run's phase as of the frame at `tick` (f0234): while it waits in READY (a run's, a life's or a level's
-- start) the eye is held at the top of a hop, free to look, and lands as play starts.
function Camera.ready(play: Session.PlayFrame, tick: number)
	readyEnd = View.readyEnd(readyEnd, play, tick)
end

-- The speed boost (f0143): the tick the latest boost started, as the server's frame says (nil: none yet). The server
-- decides the boost; the camera only widens its view while it runs.
function Camera.boosted(tick: number?)
	boosted = tick
end

-- The heading a shot would go now (f0100, f0104), nil before the first snapshot.
function Camera.aim(): Maze.Heading?
	local last = latest
	if last == nil then
		return nil
	end
	return View.aim(
		last.player.heading,
		steer.look.yaw,
		View.pointQuarters(ArcadeLook.quarters(arrows), point)
	)
end

-- Frees the mouse and shows it (true), or locks it to the centre and hides it (false), from the next frame.
function Camera.setCursor(free: boolean)
	cursor = free
end

-- The driving controller's sticks (f0146: Pads.stick, the one tracker Sticks reads too).
function Camera.pad(read: (name: string) -> (number?, number?, string?))
	padStick = read
end

function Camera.start()
	local camera = workspace.CurrentCamera :: Camera
	camera.CameraType = Enum.CameraType.Scriptable
	camera.FieldOfView = View.SCALE.fieldOfView

	RunService:BindToRenderStep("PickmanCamera", Enum.RenderPriority.Camera.Value + 1, function(dt: number)
		UserInputService.MouseBehavior = if cursor
			then Enum.MouseBehavior.Default
			else Enum.MouseBehavior.LockCenter
		UserInputService.MouseIconEnabled = cursor
		local delta = UserInputService:GetMouseDelta() -- read every frame: the read clears it
		if not mouseHeld and not lookedThisFrame then
			look = ArcadeLook.mouse(look, delta.X, delta.Y)
		end
		-- cleared here, after the guard read it: a touch that began and ended before this step still counts
		lookedThisFrame = false
		-- the right stick looks (f0146), at a rate, and stays where it is left, like the mouse
		local read = padStick
		if read then
			local x, y = read("Thumbstick2")
			if x and y then
				local dyaw, dpitch = ArcadePad.look(x, y, dt)
				look = ArcadeLook.turn(look, dyaw, dpitch)
			end
		end
		local q = ArcadeLook.quarters(arrows)
		if q == nil and point ~= nil and point == point and math.abs(point) ~= math.huge then
			local s = ArcadeLook.rate()
				* (if dt == dt and math.abs(dt) ~= math.huge and dt > 0 then dt else 0)
			steer = { look = View.pointStep(steer.look, point, s, ArcadeLook.approach), spring = true }
		else
			steer = ArcadeLook.spring(steer, look, arrows, dt)
		end
		look = steer.look

		local snap = latest
		if snap == nil then
			return
		end
		local alpha = ArcadeLook.alpha(os.clock() - arrived, Session.STEP_RATE)
		local pose = View.interpolate(prev, snap, alpha)
		local shown = View.shownTick(prev, snap, alpha)
		local target = View.headingYaw(snap.player.heading)
		local turned = ArcadeLook.ease(yaw, target, dt)
		yaw = turned
		camera.FieldOfView = View.SCALE.fieldOfView + Boost.fov(boosted, shown)

		current = { x = pose.x, y = pose.y, yaw = turned + look.yaw }
		local x, z = View.world(pose.x, pose.y)
		local drawn = View.SCALE.eyeHeight + Hop.rise(hopped, shown, hopTicks) + Hop.held(readyEnd, shown)
		eye = drawn
		camera.CFrame = CFrame.new(x, drawn, z)
			* CFrame.Angles(0, turned + look.yaw, 0)
			* CFrame.Angles(look.pitch, 0, 0)
	end)
end

return Camera
