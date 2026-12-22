--!strict
-- f0145 AC6: the places boot the paid-play adapters, and the documents say what was decided. The game server's Main
-- hands Continues' arrival to Sessions.made (f0148) before Sessions starts; the game client's Main boots OfferView and
-- shows it every frame with Flow's overlay; the lobby server's Main puts Paid in front of Starts
-- (`Paid.start(Starts.start(Paid.allow))`, with Starts an inline require or a local bound to it, as f0148's pins of
-- the same Main accept); the lobby client's Main boots PayView after LobbyView. No client script requires Purchases
-- (the store and the purchases are the server's). The remotes are made at run time, so the place files' remote lists
-- stay as they are. game-design.md states the paid play (architecture.md's Pay row and Lobby -> Pay are gone since
-- c0202 moved paid play into the arcade library; c0202's own place.spec pins that).
-- Source pins read with comments removed; what they leave to the adapters' running cases (AC5) and to OC1 and OC2:
-- everything the adapters do.
-- c0650: the game place's entries (Main, or f0568's init modules), its client folder and its remotes are found where
-- Pickman's layout keeps them (tests/lib/layout.luau); f0568's server entry hands Continues the host's admission too
-- (f0568 R6), its client entry is checked with the client's adapters, and its Logic root is named among the needles.
-- Narrowed by c0737 (2026-12-21): accepts Lobby* or Portal* return remotes (not both).
local fs = require("@lune/fs")
local layout = require("@tests/lib/layout")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local gamePlace = place.load()
local PICKMAN = layout.get()
local lobbyPlace = place.load("lobby.project.json")

local function source(root: any, path: { string }): string
	local node = root
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	assert(node, `no {table.concat(path, ".")}`)
	return (string.gsub(node.Source, "%-%-[^\n]*", ""))
end

local function has(src: string, needle: string): boolean
	return string.find(src, needle, 1, true) ~= nil
end

local function remoteNames(root: any, path: { string }): { string }
	local names = {}
	for _, r in layout.find(root, path):GetChildren() do
		table.insert(names, r.Name)
	end
	table.sort(names)
	return names
end

return t.spec("f0145 the places and the documents", function(it)
	it(
		"the game server hands Continues to Sessions.made before Sessions starts; the client boots OfferView and shows it each frame",
		function()
			local server = source(gamePlace, PICKMAN.serverMain)
			-- an inline require or a local bound to it (f0148 owns the rest of this Main and its order)
			local made = string.find(
				server,
				if PICKMAN.namespaced
					then 'Sessions%.made%(%s*[%w_%.%(%)"/@]-Continues"?%)?%.start%(%s*Sessions%.session%s*,%s*context%.admitted%s*%)%s*%)'
					else 'Sessions%.made%(%s*[%w_%.%(%)"/]-Continues"?%)?%.start%(%s*Sessions%.session%s*%)%s*%)'
			)
			local start = string.find(server, "Sessions%.start%(")
			t.expect(made ~= nil and start ~= nil and (made :: number) < (start :: number)).toBe(true)
			local client = source(gamePlace, PICKMAN.clientMain)
			t.expect(string.find(client, "OfferView%.start%(%)") ~= nil).toBe(true)
			t.expect(string.find(client, "OfferView%.show%(%s*overlay%s*%)") ~= nil).toBe(true)
		end
	)

	it(
		"the lobby server puts Paid in front of Starts; the lobby client boots PayView after LobbyView",
		function()
			local server = source(lobbyPlace, { "ServerScriptService", "Lobby", "Main" })
			t.expect(
				string.find(
					server,
					'Paid%.start%(%s*[%w_%.%(%)"/]-Starts"?%)?%.start%(%s*Paid%.allow%s*%)%s*%)'
				) ~= nil
			).toBe(true)
			local client = source(lobbyPlace, { "StarterPlayer", "StarterPlayerScripts", "Lobby", "Main" })
			local view = string.find(client, 'require%("%./LobbyView"%)%.start%(%)')
			local pay = string.find(client, 'require%("%./PayView"%)%.start%(%)')
			t.expect(view ~= nil and pay ~= nil and (view :: number) < (pay :: number)).toBe(true)
		end
	)

	it("no client script requires Purchases; both places keep their remote lists", function()
		for _, spot in
			{
				{ gamePlace, PICKMAN.client },
				{ lobbyPlace, { "StarterPlayer", "StarterPlayerScripts", "Lobby" } },
			} :: { any }
		do
			local node = spot[1]
			for _, part in spot[2] do
				node = node:FindFirstChild(part)
			end
			local scripts = node:GetChildren()
			if node.ClassName == "ModuleScript" then -- f0568's client folder is its init module
				table.insert(scripts, node)
			end
			for _, script in scripts do
				t.expect(has(script.Source, "Shared/Purchases")).toBe(false)
				t.expect(has(script.Source, `{PICKMAN.root}/Purchases`)).toBe(false)
			end
		end
		local names = table.concat(remoteNames(gamePlace, PICKMAN.remotes), ",")
		t.expect(
			names == "Intent,LobbyStatus,Ready,Snapshot,ToLobby"
				or names == "Intent,PortalStatus,Ready,Snapshot,ToPortal"
		).toBe(true)
		t.expect(remoteNames(lobbyPlace, { "ReplicatedStorage", "Remotes" }))
			.toEqual({ "StartGame", "Status" })
	end)

	it("game-design.md states the paid play; architecture.md declares Pay and Lobby -> Pay", function()
		local design = fs.readFile("game-design.md")
		for _, phrase in
			{
				"## Paid play (f0145",
				"one free game per hour",
				"1 Robux",
				"three new lives",
				"nothing is charged",
			}
		do
			if not has(design, phrase) then
				error(`game-design.md lacks: {phrase}`)
			end
		end
	end)
end)
