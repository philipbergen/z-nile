--!strict
-- Client entry module (f0568): performs zero side effects at load; boots Pickman's client adapters once on start().
local Client = {}
local started = false

function Client.start()
	if started then
		return
	end
	started = true

	local ReplicatedStorage = game:GetService("ReplicatedStorage")

	local BlastView = require("@self/BlastView")
	local Boost = require("@game/ReplicatedStorage/Pickman/Logic/Boost")
	local Camera = require("@self/Camera")
	local Controls = require("@self/Controls")
	local DangerHud = require("@self/DangerHud")
	local Flow = require("@game/ReplicatedStorage/Pickman/Logic/Flow")
	local FlowView = require("@self/FlowView")
	local GhostView = require("@self/GhostView")
	local HudView = require("@self/HudView")
	local Maze = require("@game/ReplicatedStorage/Pickman/Logic/Maze")
	local MazeView = require("@self/MazeView")
	local OfferView = require("@self/OfferView")
	local Pads = require("@self/Pads")
	local PelletView = require("@self/PelletView")
	local RevivesView = require("@self/RevivesView")
	local Session = require("@game/ReplicatedStorage/Pickman/Logic/Session")
	local Sticks = require("@self/Sticks")
	local View = require("@game/ReplicatedStorage/Pickman/Logic/View")

	local remotes = ReplicatedStorage:WaitForChild("Pickman"):WaitForChild("Remotes")
	local snapshots = remotes:WaitForChild("Snapshot") :: RemoteEvent
	local ready = remotes:WaitForChild("Ready") :: RemoteEvent

	-- the rules the server plays by, so the overlay times its fade to the same dying pause
	local RULES = assert(Session.GAME_CONFIG.play, "Session.GAME_CONFIG has no play rules")

	local built: string? = nil
	local model: Model? = nil
	local pellets: PelletView.Handle? = nil
	local lit = false -- the walls are drawn lit
	local wallsKey: string? = nil -- the holes and marks the walls were built with (f0126)
	snapshots.OnClientEvent:Connect(function(frame: Session.Frame)
		local marked = if frame.walls then frame.walls.marked else {}
		if built ~= frame.maze then
			built = frame.maze
			if model then
				model:Destroy() -- its pellets with it
			end
			local m = Maze.layout(frame.maze)
			-- built with the frame's holes and marks, so the rewall below finds them drawn and the walls are built once (c0228);
			-- its floor is the layout's all the same, since picks open interior walls only (View.bounds' margins stay put)
			local walls = MazeView.build(View.frameMaze(frame), marked)
			model = walls
			pellets = PelletView.build(m, walls)
			lit = false -- new walls are built unlit
			wallsKey = nil
		end
		local key = View.wallsKey(frame)
		if model and key ~= wallsKey then
			wallsKey = key
			MazeView.rewall(model, View.frameMaze(frame), marked)
		end
		Camera.push(frame)
		Camera.hopped(frame.hopped)
		Camera.hopTicks(frame.hopTicks)
		Camera.ready(frame.play, frame.tick)
		Camera.boosted(frame.boosted)
		local snap: Session.Snapshot = frame -- a frame carries everything a snapshot does
		GhostView.push(snap)
		DangerHud.push(snap, View.frameMaze(frame))
		HudView.show(frame.play)
		HudView.shots(frame.shots)
		HudView.boost(Boost.status(frame.boosted, frame.tick))
		HudView.pick(frame.pick, frame.boon, frame.tick)
		BlastView.push(frame)
		local overlay = Flow.overlay(frame.play, RULES, FlowView.trip())
		FlowView.show(overlay)
		OfferView.show(overlay) -- f0145: the continue offer's buttons and keys
		RevivesView.show(frame.play) -- f0186: the revives the run used, at the game over
		if model and overlay.flash ~= lit then
			lit = overlay.flash
			MazeView.flash(model, overlay.flash)
		end
		if model then
			MazeView.edible(model, View.edible(frame.play))
		end
		DangerHud.wallState(overlay.flash, View.edible(frame.play))
		Camera.setCursor(overlay.cursor)
		-- last: a code that fails to decode can't stop the rest of the frame
		if pellets then
			PelletView.show(pellets, frame.pellets)
		end
	end)

	Pads.start()
	Camera.pad(Pads.stick)
	Camera.start()
	GhostView.start()
	DangerHud.start(Camera.pose)
	Controls.keys({ arrows = Camera.arrows, aim = Camera.aim, point = Camera.point })
	Controls.start(Camera.snap, Camera.holdMouse, HudView.buttons, HudView.knobs)
	PelletView.start(Camera.eye, Camera.pose)
	Sticks.start(Pads.stick)
	HudView.start()
	FlowView.start()
	OfferView.start() -- after FlowView, so its keys are asked first (f0145)
	RevivesView.start()

	-- listening now: tell the server, so its first snapshot reaches a client that can show it
	ready:FireServer()
	print("[pickman] client started")
end

return Client
