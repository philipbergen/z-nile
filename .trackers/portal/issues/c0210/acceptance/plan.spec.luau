--!strict
-- c0210 AC2: the Beta publish's plan over a manifest and the environment, pure (scripts/lib/beta). The fixture manifest
-- lists the start place first, so "the start place last" is the plan's rule, not the file's order; the rules here hold
-- whatever build the start place publishes. GamesHosted (f0550) comes from the game table and what each published
-- place's project mounts (Beta.mounts, read through a function the caller gives).
local Beta = require("@portal_scripts/lib/beta")
local Experience = require("@portal_scripts/lib/experience")
local GameTable = require("@arcade/GameTable")
local Places = require("@arcade/Places")
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local KEY = "KEY-NOT-IN-OUTPUT"

-- arcade's Catalog (f0201), a frozen table that requires nothing, read from portal/ where the specs run (design review
-- 002 F5: the product attributes are every entry's, never today's titles)
local Catalog: { { play: string, revive: string } } = (assert(
	loadstring(fs.readFile("../arcade/src/server/Catalog.luau"))
) :: any)()

local MANIFEST = [[
{
  "places": [
    { "name": "Portal", "env": ["ROBLOX_BETA_PLACE_ID"], "build": "start", "output": "lobby_version" },
    { "name": "Games", "env": ["ROBLOX_BETA_GAME_PLACE_ID", "ROBLOX_BETA_GAMES_PLACE_ID"], "build": "games", "output": "version" }
  ],
  "builds": {
    "games": { "project": "g/games.project.json", "runtime": "g/tests/runtime", "attributes": { "LobbyPlaceId": "Portal" } },
    "start": { "project": "s/default.project.json", "attributes": { "GamePlaceId": "Games" } }
  }
}
]]

local function manifest(): Experience.Manifest
	local m, err = Experience.parse(MANIFEST)
	assert(m, err)
	return m :: Experience.Manifest
end

local function env(extra: { [string]: string }): { [string]: string }
	local e: { [string]: string } =
		{ ROBLOX_API_KEY = KEY, ROBLOX_BETA_UNIVERSE_ID = "111", ROBLOX_BETA_PLACE_ID = "222" }
	for k, v in extra do
		e[k] = v
	end
	return e
end

local function plan(extra: { [string]: string }, mounts: { [string]: { string } }?): Beta.Plan
	return Beta.plan(env(extra), manifest(), mounts or {}) :: Beta.Plan
end

local function names(p: Beta.Plan): { string }
	local out: { string } = {}
	for _, target in p.targets do
		table.insert(out, `{target.name}@{target.placeId}`)
	end
	return out
end

local function refusal(extra: { [string]: string }): string
	local ok, err = pcall(Beta.plan, env(extra), manifest(), {})
	t.expect(ok).toBe(false)
	local text = tostring(err)
	t.expect(string.find(text, KEY, 1, true) == nil).toBe(true)
	return text
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

-- a shared-place project mounting `both` under both Games folders and `serverOnly` under ServerStorage.Games alone
local function project(both: { string }, serverOnly: { string }?): string
	local server: { [string]: any } = { ["$className"] = "Folder" }
	local client: { [string]: any } = { ["$className"] = "Folder" }
	for _, name in both do
		server[name] = { ["$path"] = `src/{name}/server` }
		client[name] = { ["$path"] = `src/{name}/client` }
	end
	for _, name in (serverOnly or {}) :: { string } do
		server[name] = { ["$path"] = `src/{name}/server` }
	end
	return serde.encode("json" :: "json", {
		name = "games",
		tree = {
			["$className"] = "DataModel",
			ServerStorage = { Games = server },
			ReplicatedStorage = { Games = client },
		},
	})
end

return t.spec("c0210 the Beta publish's plan", function(it)
	it("not configured (no key, universe or start place id): no plan", function()
		for _, missing in { "ROBLOX_API_KEY", "ROBLOX_BETA_UNIVERSE_ID", "ROBLOX_BETA_PLACE_ID" } do
			local e = env({ ROBLOX_BETA_GAMES_PLACE_ID = "333" })
			e[missing] = ""
			t.expect(Beta.plan(e, manifest(), {})).toBe(nil)
		end
	end)

	it(
		"only the start place set: it alone is published, the game place skipped by name and variable",
		function()
			local p = plan({})
			t.expect(names(p)).toEqual({ "Portal@222" })
			t.expect(p.skipped).toEqual({ "the Games place is not published: set ROBLOX_BETA_GAME_PLACE_ID" })
		end
	)

	it("an empty variable is unset", function()
		t.expect(names(plan({ ROBLOX_BETA_GAMES_PLACE_ID = "", ROBLOX_BETA_GAME_PLACE_ID = "" }))).toEqual({
			"Portal@222",
		})
	end)

	it(
		"a place is published from the moment its variable is set, the game place first and the start place last",
		function()
			local p = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" })
			t.expect(names(p)).toEqual({ "Games@333", "Portal@222" })
			t.expect(p.skipped).toEqual({})
		end
	)

	it("each target carries its build, project, runtime, output and the variable its id came from", function()
		local p = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" })
		local games = Beta.target(p, "Games") :: Beta.Target
		t.expect(games.build).toBe("games")
		t.expect(games.project).toBe("g/games.project.json")
		t.expect(games.runtime).toBe("g/tests/runtime")
		t.expect(games.output).toBe("version")
		t.expect(games.variable).toBe("ROBLOX_BETA_GAMES_PLACE_ID")
		local start = Beta.target(p, "Portal") :: Beta.Target
		t.expect(start.build).toBe("start")
		t.expect(start.project).toBe("s/default.project.json")
		t.expect(start.runtime).toBe(nil)
		t.expect(start.variable).toBe("ROBLOX_BETA_PLACE_ID")
		t.expect(start.output).toBe("lobby_version")
		t.expect(Beta.target(plan({}), "Games")).toBe(nil)
	end)

	it("every published place is told every place's id, 0 for a place not published", function()
		local p = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" })
		for _, target in p.targets do
			t.expect(target.attributes.PortalPlaceId).toBe(222)
			t.expect(target.attributes.GamesPlaceId).toBe(333)
		end
		local alone = Beta.target(plan({}), "Portal") :: Beta.Target
		t.expect(alone.attributes.PortalPlaceId).toBe(222)
		t.expect(alone.attributes.GamesPlaceId).toBe(0)
		-- the names are arcade's (f0199, f0550): every Places.attribute of Places.NAMES, numbers
		for _, target in p.targets do
			for _, name in Places.NAMES do
				t.expect(type(target.attributes[Places.attribute(name :: Places.Name)])).toBe("number")
			end
		end
	end)

	it("an id at the top of the range is told exactly", function()
		local p = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "9007199254740991" })
		t.expect((Beta.target(p, "Portal") :: Beta.Target).attributes.GamesPlaceId).toBe(9007199254740991)
	end)

	it("a build's extra attributes name a place, told its id or 0", function()
		local p = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" })
		local games = Beta.target(p, "Games") :: Beta.Target
		local start = Beta.target(p, "Portal") :: Beta.Target
		t.expect(games.attributes.LobbyPlaceId).toBe(222)
		t.expect(games.attributes.GamePlaceId).toBe(nil)
		t.expect(start.attributes.GamePlaceId).toBe(333)
		t.expect(start.attributes.LobbyPlaceId).toBe(nil)
		local alone = Beta.target(plan({}), "Portal") :: Beta.Target
		t.expect(alone.attributes.GamePlaceId).toBe(0)
	end)

	it(
		"every published place is in paid play's test mode with no product: PaidPlay test, each catalog id 0",
		function()
			local p = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" })
			t.expect(#Catalog > 0).toBe(true)
			for _, target in p.targets do
				t.expect(target.attributes.PaidPlay).toBe("test")
				for _, entry in Catalog do
					t.expect(`{target.name} {entry.play}: {target.attributes[entry.play]}`)
						.toBe(`{target.name} {entry.play}: 0`)
					t.expect(`{target.name} {entry.revive}: {target.attributes[entry.revive]}`)
						.toBe(`{target.name} {entry.revive}: 0`)
				end
			end
		end
	)

	-- c0210 design review 001 F7: the attributes the plan writes are exactly those the reader keeps extras off
	it(
		"the attributes every place is told are exactly the reader's reserved names: every place id, GamesHosted, PaidPlay, the catalog ids",
		function()
			local told: { string } = {}
			for name in Beta.attributes({}, {}) do
				table.insert(told, name)
			end
			table.sort(told)
			local reserved = table.clone(Experience.reserved())
			table.sort(reserved)
			t.expect(told).toEqual(reserved)
			t.expect(#told).toBe(#Places.NAMES + 1 + 1 + 2 * #Catalog)
		end
	)

	it(
		"every published place is told GamesHosted: the games the game place's project mounts, in the table's order",
		function()
			local p = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" }, { Games = { "snake", "pickman" } })
			for _, target in p.targets do
				t.expect(`{target.name}: {target.attributes.GamesHosted}`)
					.toBe(`{target.name}: pickman,snake`)
			end
			local all: { string } = {}
			for _, entry in GameTable.LIST do
				table.insert(all, entry.name)
			end
			local every = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" }, { Games = all })
			t.expect((Beta.target(every, "Portal") :: Beta.Target).attributes.GamesHosted)
				.toBe(table.concat(all, ","))
		end
	)

	it("nothing is hosted when the game place is not published, or its project mounts nothing", function()
		local unpublished = plan({}, { Games = { "pickman" } })
		t.expect((Beta.target(unpublished, "Portal") :: Beta.Target).attributes.GamesHosted).toBe("")
		local empty = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" }, { Games = {} })
		for _, target in empty.targets do
			t.expect(target.attributes.GamesHosted).toBe("")
		end
		local none = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" })
		t.expect((Beta.target(none, "Games") :: Beta.Target).attributes.GamesHosted).toBe("")
	end)

	it(
		"a game counts only where the game table plays it: mounted in another place it is not hosted",
		function()
			local p = plan(
				{ ROBLOX_BETA_GAMES_PLACE_ID = "333" },
				{ Portal = { "pickman" }, Games = { "snake" } }
			)
			t.expect((Beta.target(p, "Portal") :: Beta.Target).attributes.GamesHosted).toBe("snake")
			local unknown = plan({ ROBLOX_BETA_GAMES_PLACE_ID = "333" }, { Games = { "pong", "snake" } })
			t.expect((Beta.target(unknown, "Portal") :: Beta.Target).attributes.GamesHosted).toBe("snake")
		end
	)

	it(
		"Beta.mounts reads each place's build's project through the reader it is given: what both Games folders mount",
		function()
			local asked: { string } = {}
			local texts: { [string]: string } = {
				["g/games.project.json"] = project({ "pickman", "invaders" }, { "snake" }),
				["s/default.project.json"] = project({}),
			}
			local mounts = Beta.mounts(manifest(), function(path: string): string?
				table.insert(asked, path)
				return texts[path]
			end)
			table.sort(asked)
			t.expect(asked).toEqual({ "g/games.project.json", "s/default.project.json" })
			t.expect(mounts).toEqual({ Games = { "pickman", "invaders" }, Portal = {} })
		end
	)

	it("Beta.mounts: a missing project or one that is not JSON mounts nothing", function()
		t.expect(Beta.mounts(manifest(), function(): string?
			return nil
		end)).toEqual({ Games = {}, Portal = {} })
		t.expect(Beta.mounts(manifest(), function(): string?
			return "not json {"
		end)).toEqual({ Games = {}, Portal = {} })
	end)

	it("ROBLOX_BETA_GAME_PLACE_ID, the variable Beta has, is the game place's id", function()
		local p = plan({ ROBLOX_BETA_GAME_PLACE_ID = "333" })
		t.expect(names(p)).toEqual({ "Games@333", "Portal@222" })
		t.expect((Beta.target(p, "Games") :: Beta.Target).variable).toBe("ROBLOX_BETA_GAME_PLACE_ID")
		t.expect((Beta.target(p, "Portal") :: Beta.Target).attributes.GamesPlaceId).toBe(333)
	end)

	it("the game place's two variables set to the same id: published once, from the first", function()
		local p = plan({ ROBLOX_BETA_GAME_PLACE_ID = "333", ROBLOX_BETA_GAMES_PLACE_ID = "333" })
		t.expect(names(p)).toEqual({ "Games@333", "Portal@222" })
		t.expect((Beta.target(p, "Games") :: Beta.Target).variable).toBe("ROBLOX_BETA_GAME_PLACE_ID")
	end)

	it("the game place's two variables set to different ids: refused, naming both", function()
		local text = refusal({ ROBLOX_BETA_GAME_PLACE_ID = "333", ROBLOX_BETA_GAMES_PLACE_ID = "334" })
		t.expect(has(text, "ROBLOX_BETA_GAMES_PLACE_ID")).toBe(true)
		t.expect(has(text, "ROBLOX_BETA_GAME_PLACE_ID")).toBe(true)
	end)

	it("a value that is not a place id is refused, naming its variable and never the key", function()
		for _, bad in
			{
				"0",
				"007",
				"abc",
				" 7",
				"7 ",
				"-5",
				"1e3",
				"0x10",
				"1.5",
				"9007199254740992",
				"99999999999999999999",
			}
		do
			local text = refusal({ ROBLOX_BETA_GAMES_PLACE_ID = bad })
			t.expect(`{bad}: {has(text, "ROBLOX_BETA_GAMES_PLACE_ID")}`).toBe(`{bad}: true`)
		end
	end)

	it("a bad value of the second variable is refused too, even when the first is set", function()
		local text = refusal({ ROBLOX_BETA_GAME_PLACE_ID = "333", ROBLOX_BETA_GAMES_PLACE_ID = "x" })
		t.expect(has(text, "ROBLOX_BETA_GAMES_PLACE_ID")).toBe(true)
	end)

	it("a start place id that is not a place id is refused", function()
		local text = refusal({ ROBLOX_BETA_PLACE_ID = "0" })
		t.expect(has(text, "ROBLOX_BETA_PLACE_ID")).toBe(true)
	end)

	it("the game place and the start place with one id are refused, naming both variables", function()
		local text = refusal({ ROBLOX_BETA_GAME_PLACE_ID = "222" })
		t.expect(has(text, "ROBLOX_BETA_GAME_PLACE_ID")).toBe(true)
		t.expect(has(text, "ROBLOX_BETA_PLACE_ID")).toBe(true)
	end)

	it("a variable the manifest does not name publishes nothing, the per-game ones included", function()
		t.expect(names(plan({
			ROBLOX_BETA_LOBBY_PLACE_ID = "777",
			ROBLOX_LIVE_PLACE_ID = "888",
			ROBLOX_BETA_PICKMAN_PLACE_ID = "333",
			ROBLOX_BETA_SNAKE_PLACE_ID = "444",
		}))).toEqual({ "Portal@222" })
	end)
end)
