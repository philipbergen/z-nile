--!strict
-- f0550 AC9: the designs say what changed (the capture: "the portal, arcade docs ... read that table"). The arcade's
-- architecture names the game table as the one table that maps every game to its place, gives the shared game place
-- its own section (the host's rules and adapter, the reserved server, the record, no TeleportData, the hosted list),
-- lists Places' two names, keeps the host a leaf, marks every mention of a per-game place attribute as superseded,
-- and writes f0550's cross-project exception beside the rule it bends. The portal's game design records the owner's
-- decision of 2026-12-08 with its source, the portal's architecture gives the shared place its own section (its
-- project file and its two script folders) and says the cards' config names no place, and portal-arch's Layout names
-- the shared place's project file and its two folders.
-- These specs run from portal/: the checkout is read from its top.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

-- the section that starts with the heading line `heading`, up to the next heading of the same or a higher level
local function section(text: string, heading: string): string?
	local s = string.find(text, "\n" .. heading .. "\n", 1, true)
	if s == nil then
		return nil
	end
	local level = #(string.match(heading, "^(#+)") or "#")
	local rest = string.sub(text, s + 1)
	local pos = #heading + 2
	while true do
		local nl = string.find(rest, "\n#", pos, true)
		if nl == nil then
			return rest
		end
		local hashes = string.match(rest, "^(#+) ", nl + 1)
		if hashes ~= nil and #hashes <= level then
			return string.sub(rest, 1, nl)
		end
		pos = nl + 1
	end
end

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

return t.spec("f0550 the designs", function(it)
	it("the arcade's architecture names the game table as the one table of every game's place", function()
		local doc = read("arcade/architecture.md")
		t.expect(has(doc, "`src/shared/GameTable.luau`")).toBe(true)
		t.expect(has(doc, "the one table that maps every game to its place")).toBe(true)
	end)

	it(
		"it has a section for the shared game place, naming the host, the record and the reserved server",
		function()
			local s = section(read("arcade/architecture.md"), "### The shared game place (f0550)")
			t.expect(s ~= nil).toBe(true)
			for _, needle in
				{
					"`src/shared/Logic/Host`",
					"`src/server/Host.luau`",
					"reserved server",
					"`game.PrivateServerId`",
					"ArcadeServers",
					"TeleportData is never trusted",
					"`portal/games.project.json`",
					"`src/shared/Hosted.luau`",
					"`GamesHosted`",
				}
			do
				t.expect(`{needle}: {tostring(has(s, needle))}`).toBe(`{needle}: true`)
			end
		end
	)

	it(
		"Places has two names, and every mention of a per-game place attribute is marked superseded",
		function()
			local doc = read("arcade/architecture.md")
			t.expect(has(doc, "`PortalPlaceId` and `GamesPlaceId`")).toBe(true)
			local stale = {}
			for line in string.gmatch(doc, "[^\n]+") do
				for _, attr in { "PickmanPlaceId", "SnakePlaceId", "InvadersPlaceId", "AsteroidsPlaceId" } do
					if has(line, attr) and not has(string.lower(line), "superseded") then
						table.insert(stale, attr)
					end
				end
			end
			t.expect(table.concat(stale, ", ")).toBe("")
		end
	)

	it("the host is a leaf in the arcade's dependency map", function()
		local doc = read("arcade/architecture.md")
		local deps = string.match(doc, "```deps\n(.-)```") or ""
		t.expect((string.find(deps, "Host ->", 1, true))).toBe(nil)
		t.expect(has(deps, "Host")).toBe(true)
	end)

	it("the cross-project exception is written beside the rule it bends", function()
		local doc = read("arcade/architecture.md")
		local found = false
		for line in string.gmatch(doc, "[^\n]+") do
			if has(line, "A raft never spans two projects") then
				t.expect(`{has(line, "f0550")}`).toBe("true")
				found = true
			end
		end
		t.expect(found).toBe(true)
	end)

	it("the portal's game design records the owner's decision of 2026-12-08, with its source", function()
		local doc = read("portal/game-design.md")
		local line: string? = nil
		for l in string.gmatch(doc, "[^\n]+") do
			if has(l, "Decided with the owner (2026-12-08)") then
				line = l
			end
		end
		t.expect(line ~= nil).toBe(true)
		for _, needle in
			{
				"one shared game place",
				"reserved server",
				"TeleportData is never trusted",
				"coming soon",
				"`.trackers/arcade/plan.md`",
			}
		do
			t.expect(`{needle}: {tostring(has(line, needle))}`).toBe(`{needle}: true`)
		end
	end)

	it("the portal's architecture gives the shared place its section and its two script folders", function()
		local s = section(read("portal/architecture.md"), "### The shared game place (f0550)")
		t.expect(s ~= nil).toBe(true)
		for _, needle in { "`games.project.json`", "`src/games/server/`", "`src/games/client/`", "GameTable" } do
			t.expect(`{needle}: {tostring(has(s, needle))}`).toBe(`{needle}: true`)
		end
	end)

	it("portal-arch's Layout names the shared place's project and its two folders", function()
		local s = section(
			read("portal/skills/portal-arch/SKILL.md"),
			"## Layout (Rojo: `default.project.json` is the start place, `games.project.json` the shared game place)"
		)
		t.expect(s ~= nil).toBe(true)
		for _, needle in
			{
				"| `src/games/server/` |",
				"| `src/games/client/` |",
				"ServerScriptService.Host",
				"StarterPlayerScripts.Dispatch",
			}
		do
			t.expect(`{needle}: {tostring(has(s, needle))}`).toBe(`{needle}: true`)
		end
	end)

	it("the portal's architecture says the cards' config names no place: the game table does", function()
		local doc = read("portal/architecture.md")
		local bullet = string.match(doc, "\n%- `src/shared/Games%.luau`:([^\n]*)")
		t.expect(bullet ~= nil).toBe(true)
		t.expect(has(bullet, "its place")).toBe(false)
		t.expect(has(bullet, "game table")).toBe(true)
	end)
end)
