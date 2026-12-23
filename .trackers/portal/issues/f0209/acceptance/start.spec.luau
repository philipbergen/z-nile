--!strict
-- f0209 AC1: the portal is the experience's start place in the two-place manifest (f0550, c0210). In the checked-in
-- portal/experience.json (read only through scripts/lib/experience) the one place reading ROBLOX_BETA_PLACE_ID publishes
-- the portal's own project, with its runtime folder and no extra attribute, and no place publishes pickman's lobby.
-- The plan for the start place and the shared game place sends Games first (told PortalPlaceId and GamesPlaceId, with
-- GamesHosted, and LobbyPlaceId while Pickman reads it), then Portal at the start place (told GamesPlaceId,
-- PortalPlaceId, GamesHosted and paid play's test mode, with no GamePlaceId or LobbyPlaceId). Pure: no Rojo, no
-- network. Runs from portal/.
local Beta = require("@portal_scripts/lib/beta")
local Experience = require("@portal_scripts/lib/experience")
local Hosted = require("@arcade/Hosted")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

-- the manifest's folder, portal/, where these specs run: the reader compares projects as files under it
local root = (string.gsub(process.cwd, "/+$", ""))
local LOBBY = "../pickman/lobby.project.json"
local RUNTIME = "tests/runtime/portal"
local START = "222"
local GAME = "333"

local function manifest(): Experience.Manifest
	local m, err = Experience.parse(fs.readFile("experience.json"), root)
	assert(m, `experience.json is refused: {err}`)
	return m :: Experience.Manifest
end

local function readProject(project: string): string?
	local path = `{root}/{project}`
	return if fs.isFile(path) then fs.readFile(path) else nil
end

local function planFor(m: Experience.Manifest, extra: { [string]: string }): Beta.Plan
	local e: { [string]: string? } = {
		ROBLOX_API_KEY = "KEY",
		ROBLOX_BETA_UNIVERSE_ID = "111",
		ROBLOX_BETA_PLACE_ID = START,
	}
	for _, p in m.places do
		for _, var in p.env do
			if var ~= "ROBLOX_BETA_PLACE_ID" then
				e[var] = ""
			end
		end
	end
	for k, v in extra do
		e[k] = v
	end
	local mounts = Beta.mounts(m, readProject)
	return Beta.plan(e, m, mounts) :: Beta.Plan
end

local function startPlace(m: Experience.Manifest): Experience.Place
	local found: Experience.Place? = nil
	for _, p in m.places do
		if table.find(p.env, "ROBLOX_BETA_PLACE_ID") then
			assert(found == nil, "two places read ROBLOX_BETA_PLACE_ID")
			found = p
		end
	end
	assert(found, "no place reads ROBLOX_BETA_PLACE_ID")
	return found :: Experience.Place
end

local function expectedHosted(): string
	return Hosted.encode(Hosted.mounted(serde.decode("json" :: "json", fs.readFile("games.project.json"))))
end

-- plain occurrences of a needle with no pattern characters
local function count(text: string, needle: string): number
	assert(not string.find(needle, "[%^%$%(%)%%%.%[%]%*%+%-%?]"), "count takes a plain needle")
	return select(2, string.gsub(text, needle, ""))
end

return t.spec("f0209 the portal is the start place", function(it)
	it("Portal publishes default.project.json with its runtime folder and no extra attribute", function()
		local m = manifest()
		local start = startPlace(m)
		t.expect(start.name).toBe("Portal")
		t.expect(start.env).toEqual({ "ROBLOX_BETA_PLACE_ID" })
		t.expect(start.output).toBe("lobby_version")
		local build = m.builds[start.build]
		t.expect(build ~= nil).toBe(true)
		t.expect(build.project).toBe("default.project.json")
		t.expect(fs.isFile(build.project)).toBe(true)
		t.expect(build.runtime).toBe(RUNTIME)
		t.expect(fs.isDir(RUNTIME)).toBe(true)
		t.expect(build.attributes).toEqual({})
	end)

	it("no place publishes pickman's lobby and the switch sits on Portal's build line", function()
		local m = manifest()
		for _, p in m.places do
			t.expect(`{p.name}: {m.builds[p.build].project == LOBBY}`).toBe(`{p.name}: false`)
		end
		local text = fs.readFile("experience.json")
		t.expect(count(text, '"build": "portal"')).toBe(1)
		t.expect(count(text, '"build": "lobby"')).toBe(0)
	end)

	local function checkVar(var: string)
		local m = manifest()
		local plan = planFor(m, { [var] = GAME })
		t.expect(#plan.targets).toBe(2)
		local games, portal = plan.targets[1], plan.targets[2]
		local hosted = expectedHosted()
		t.expect(games.name).toBe("Games")
		t.expect(games.placeId).toBe(GAME)
		t.expect(games.output).toBe("version")
		t.expect(games.attributes.PortalPlaceId).toBe(tonumber(START))
		t.expect(games.attributes.GamesPlaceId).toBe(tonumber(GAME))
		t.expect(games.attributes.GamesHosted).toBe(hosted)
		if games.attributes.LobbyPlaceId ~= nil then -- shared place keeps it until f0187
			t.expect(games.attributes.LobbyPlaceId).toBe(tonumber(START))
		end
		t.expect(portal.name).toBe("Portal")
		t.expect(portal.placeId).toBe(START)
		t.expect(portal.variable).toBe("ROBLOX_BETA_PLACE_ID")
		t.expect(portal.build).toBe(startPlace(m).build)
		t.expect(portal.project).toBe("default.project.json")
		t.expect(portal.runtime).toBe(RUNTIME)
		t.expect(portal.output).toBe("lobby_version")
		t.expect(portal.attributes.GamesPlaceId).toBe(tonumber(GAME))
		t.expect(portal.attributes.PortalPlaceId).toBe(tonumber(START))
		t.expect(portal.attributes.GamesHosted).toBe(hosted)
		t.expect(portal.attributes.PaidPlay).toBe("test")
		t.expect(portal.attributes.GamePlaceId).toBe(nil)
		t.expect(portal.attributes.LobbyPlaceId).toBe(nil)
	end

	it("with ROBLOX_BETA_GAME_PLACE_ID: Games first, then Portal at the start place", function()
		checkVar("ROBLOX_BETA_GAME_PLACE_ID")
	end)

	it("with ROBLOX_BETA_GAMES_PLACE_ID: Games first, then Portal at the start place", function()
		checkVar("ROBLOX_BETA_GAMES_PLACE_ID")
	end)

	it("with only the start place set, Portal alone is published with GamesPlaceId 0", function()
		local plan = planFor(manifest(), {})
		t.expect(#plan.targets).toBe(1)
		local portal = plan.targets[1]
		t.expect(portal.name).toBe("Portal")
		t.expect(portal.project).toBe("default.project.json")
		t.expect(portal.attributes.GamesPlaceId).toBe(0)
		t.expect(portal.attributes.PortalPlaceId).toBe(tonumber(START))
		t.expect(portal.attributes.GamesHosted).toBe("")
		t.expect(portal.attributes.PaidPlay).toBe("test")
	end)
end)
