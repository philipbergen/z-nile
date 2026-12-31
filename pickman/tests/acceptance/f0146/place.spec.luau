--!strict
-- f0146 AC3, AC4 and AC5: the gamepad's adapters and documents, as source pins read with comments removed. Controls
-- binds Pad.BUTTONS' key codes beside View.KEYS', reads View.action or Pad.action, passes Pad.CONTINUE on (so
-- FlowView hears it), and never says "Gamepad" (f0027 pins that). Pads is the one tracker of the most recently used
-- controller (Pad.track over InputBegan and InputChanged); only it reads a gamepad's state. Main boots it and hands
-- Pads.stick to Camera and to Sticks; Sticks sends its turns on the Intent remote. Camera reads Thumbstick2 through it into Pad.look
-- and View.look before View.steer. In the lobby, Main boots LobbyPad after LobbyView, and
-- LobbyPad selects the Start button when the last input is a gamepad (Pad.isPad), at start and on
-- LastInputTypeChanged, only when nothing is selected. What the pins leave to the code review: that the polls run every
-- frame, and the Roblox selection behaviour itself (OC1). game-design.md's Platforms row includes gamepad and states
-- the map; architecture.md declares Pad -> View, Pad -> Movement and the Pad row.
local fs = require("@lune/fs")
-- Narrowed by c0649 (2026-12-17): each Pickman path is today's or f0568's namespaced one, through @tests/lib/moved
-- (the lobby keeps today's); every check is unchanged.
local moved = require("@tests/lib/moved")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local gamePlace = place.load()

local function node(root: any, path: { string }): any
	local n: any = moved.find(root, path)
	if n == nil then
		error(`no {table.concat(path, ".")}`)
	end
	return n
end

local function code(text: string): string
	local noBlock = string.gsub(text, "%-%-%[(=*)%[.-%]%1%]", "")
	local noLine = string.gsub(noBlock, "%-%-[^\n]*", "")
	return noLine
end

local function client(name: string): string
	return code(node(gamePlace, { "StarterPlayer", "StarterPlayerScripts", "Client", name }).Source)
end

local function has(src: string, needle: string): boolean
	return string.find(src, needle, 1, true) ~= nil
end

local function resolvesPad(root: any, path: { string }): boolean
	local from = node(root, path)
	local pad = node(root, { "ReplicatedStorage", "Shared", "Logic", "Pad" })
	for _, spec in place.requireSpecs(from.Source) do
		if place.resolveRequire(from, spec) == pad then
			return true
		end
	end
	return false
end

local function resolvesArcadePad(root: any, path: { string }): boolean
	local from = node(root, path)
	local pad = node(root, { "ReplicatedStorage", "Arcade", "Logic", "Pad" })
	for _, spec in place.requireSpecs(from.Source) do
		if place.resolveRequire(from, spec) == pad then
			return true
		end
	end
	return false
end

return t.spec("f0146 the gamepad's adapters and documents", function(it)
	it(
		"Controls binds Pad.BUTTONS beside View.KEYS, reads View.action or Pad.action, passes the continue on, and never says Gamepad",
		function()
			t.expect(
				resolvesPad(gamePlace, { "StarterPlayer", "StarterPlayerScripts", "Client", "Controls" })
			)
				.toBe(true)
			local src = client("Controls")
			t.expect(has(src, "Pad.BUTTONS")).toBe(true)
			t.expect(has(src, "View.KEYS")).toBe(true)
			t.expect(string.find(src, "View%.action%([^)]*%)%s*or%s*Pad%.action%(") ~= nil).toBe(true)
			t.expect(has(src, "Pad.CONTINUE")).toBe(true)
			t.expect(has(src, "ContextActionResult.Pass")).toBe(true)
			t.expect(has(src, "Gamepad")).toBe(false)
		end
	)

	it("Pads, the one tracker, reads the gamepads; Main hands Pads.stick to Camera and Sticks", function()
		t.expect(resolvesArcadePad(gamePlace, { "StarterPlayer", "StarterPlayerScripts", "Client", "Pads" }))
			.toBe(true)
		t.expect(resolvesPad(gamePlace, { "StarterPlayer", "StarterPlayerScripts", "Client", "Sticks" }))
			.toBe(true)
		t.expect(
			resolvesArcadePad(gamePlace, { "StarterPlayer", "StarterPlayerScripts", "Client", "Sticks" })
		)
			.toBe(true)
		local pads = client("Pads")
		for _, needle in
			{ "GetGamepadState(", "GetGamepadConnected(", "ArcadePad.track(", "InputBegan", "InputChanged" }
		do
			if not has(pads, needle) then
				error(`Pads lacks {needle}`)
			end
		end
		-- one copy of the tracking: no other client script reads a gamepad's state or the last input type
		for _, name in { "Sticks", "Camera", "Controls" } do
			local src = client(name)
			t.expect(has(src, "GetGamepadState")).toBe(false)
			t.expect(has(src, "Pad.track(")).toBe(false)
			t.expect(has(src, "LastInputType")).toBe(false)
		end
		local sticks = client("Sticks")
		for _, needle in
			{ '"Thumbstick1"', "ArcadePad.steer(", "Pad.intent(", "Heartbeat", ':WaitForChild("Intent")' }
		do
			if not has(sticks, needle) then
				error(`Sticks lacks {needle}`)
			end
		end
		local main = client("Main")
		t.expect(string.find(main, "Pads%.start%(%)") ~= nil).toBe(true)
		t.expect(string.find(main, "Camera%.pad%(%s*Pads%.stick%s*%)") ~= nil).toBe(true)
		t.expect(string.find(main, "Sticks%.start%(%s*Pads%.stick%s*%)") ~= nil).toBe(true)
	end)

	it(
		"Camera reads Thumbstick2 through Pads.stick and applies ArcadePad.look through ArcadeLook.turn before ArcadeLook.spring",
		function()
			t.expect(
				resolvesArcadePad(gamePlace, { "StarterPlayer", "StarterPlayerScripts", "Client", "Camera" })
			)
				.toBe(true)
			local src = client("Camera")
			-- the right stick of the driving controller, through Pads.stick (the one tracker), its own numbers in order
			local x, y =
				string.match(src, 'local%s+([%w_]+)%s*,%s*([%w_]+)%s*=%s*[%w_]+%(%s*"Thumbstick2"%s*%)')
			t.expect(x ~= nil and y ~= nil).toBe(true)
			t.expect(has(src, `ArcadePad.look({x}, {y}, dt)`)).toBe(true)
			t.expect(has(src, "function Camera.pad(")).toBe(true)
			local looked = string.find(src, "ArcadeLook%.turn%(%s*look%s*,%s*dyaw%s*,%s*dpitch%s*%)")
			local steered = string.find(src, "ArcadeLook.spring(", 1, true)
			t.expect(looked ~= nil and steered ~= nil and (looked :: number) < (steered :: number)).toBe(true)
			t.expect(has(src, "FireServer")).toBe(false)
		end
	)

	it(
		"game-design.md's Platforms row includes gamepad and states the map; architecture.md declares Pad",
		function()
			local design = fs.readFile("game-design.md")
			for _, phrase in
				{
					"| Platforms | Desktop (keyboard and mouse), mobile (touch) and gamepad: every input produces the same intents, and every feature supports keyboard, console and touch",
					"**Gamepad** (f0146",
					"left stick and the D-pad turn",
					"right stick looks",
					"R3 recentres",
					"bottom face button jumps",
					"R2 fires",
				}
			do
				if not has(design, phrase) then
					error(`game-design.md lacks: {phrase}`)
				end
			end
			t.expect(has(design, "Gamepad isn't planned")).toBe(false)
			local arch = fs.readFile("architecture.md")
			local deps = "\n" .. (string.match(arch, "```deps\n(.-)```") or "")
			t.expect(has(deps, "\nPad -> View\n")).toBe(true)
			t.expect(has(deps, "\nPad -> Movement\n")).toBe(true)
			t.expect(has(arch, "\n| Pad |")).toBe(true)
		end
	)
end)
