--!strict
-- c0210 AC1: the experience's manifest, portal/experience.json, and its one reader (scripts/lib/experience): every
-- place of arcade's Places once (f0550: the start place, Portal, and the shared game place, Games), each with the
-- variables the design names, a build that is a project file, and a version name; the reader refuses anything
-- ambiguous, naming the rule. Runs from portal/.
local Experience = require("@portal_scripts/lib/experience")
local GameTable = require("@arcade/GameTable")
local Places = require("@arcade/Places")
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local GOOD = {
	places = {
		{
			name = "Games",
			env = { "ROBLOX_BETA_GAME_PLACE_ID", "ROBLOX_BETA_GAMES_PLACE_ID" },
			build = "games",
			output = "version",
		},
		{ name = "Portal", env = { "ROBLOX_BETA_PLACE_ID" }, build = "start", output = "lobby_version" },
	},
	builds = {
		games = {
			project = "games.project.json",
			runtime = "tests/runtime/games",
			attributes = { LobbyPlaceId = "Portal" },
		},
		start = { project = "l/lobby.project.json", attributes = { GamePlaceId = "Games" } },
		spare = { project = "default.project.json" },
	},
}

-- a deep copy of GOOD with `edit` applied, as JSON text
local function variant(edit: ((any) -> ())?): string
	local doc: any = serde.decode("json" :: "json", serde.encode("json" :: "json", GOOD))
	if edit then
		edit(doc)
	end
	return serde.encode("json" :: "json", doc)
end

local function refuses(text: string, needle: string)
	local m, err = Experience.parse(text)
	t.expect(m).toBe(nil)
	local message = tostring(err)
	t.expect(string.sub(message, 1, #"experience.json: ")).toBe("experience.json: ")
	t.expect(`{needle}: {string.find(message, needle, 1, true) ~= nil}`).toBe(`{needle}: true`)
end

local function place(doc: any, name: string): any
	for _, p in doc.places do
		if p.name == name then
			return p
		end
	end
	error(`no place {name}`)
end

local real = fs.readFile("experience.json")

return t.spec("c0210 the experience's manifest", function(it)
	it("a good manifest reads back as written, unused builds kept", function()
		local m, err = Experience.parse(variant())
		t.expect(err).toBe(nil)
		local manifest = m :: Experience.Manifest
		t.expect(#manifest.places).toBe(2)
		t.expect(manifest.places[1].name).toBe("Games")
		t.expect(manifest.places[1].env)
			.toEqual({ "ROBLOX_BETA_GAME_PLACE_ID", "ROBLOX_BETA_GAMES_PLACE_ID" })
		t.expect(manifest.places[2].env).toEqual({ "ROBLOX_BETA_PLACE_ID" })
		t.expect(manifest.builds.start.attributes).toEqual({ GamePlaceId = "Games" })
		t.expect(manifest.builds.games.runtime).toBe("tests/runtime/games")
		t.expect(manifest.builds.start.runtime).toBe(nil)
		t.expect(manifest.builds.spare.attributes).toEqual({})
		t.expect(manifest.builds.spare.project).toBe("default.project.json")
	end)

	it("refuses what is not a manifest", function()
		refuses("not json", "not a JSON object")
		refuses("[1, 2]", "not a JSON object")
		refuses(
			variant(function(d)
				d.extra = 1
			end),
			"unknown key extra"
		)
		refuses(
			variant(function(d)
				d.places = {}
			end),
			"places must be a list"
		)
		refuses(
			variant(function(d)
				d.builds = { 1 }
			end),
			"builds must be an object"
		)
	end)

	it("every place of Places.NAMES once, and nothing else", function()
		refuses(
			variant(function(d)
				table.remove(d.places, 1)
			end),
			"place Games is missing"
		)
		refuses(
			variant(function(d)
				place(d, "Games").name = "Pickman"
			end),
			"name must be one of Places.NAMES"
		)
		refuses(
			variant(function(d)
				table.insert(
					d.places,
					{ name = "Games", env = { "ROBLOX_BETA_X_PLACE_ID" }, build = "spare", output = "x" }
				)
			end),
			"place Games is listed twice"
		)
		refuses(
			variant(function(d)
				place(d, "Games").colour = "green"
			end),
			"unknown key colour"
		)
	end)

	it("a place's variables are Beta place-id variables, each a place's alone", function()
		refuses(
			variant(function(d)
				place(d, "Games").env = {}
			end),
			"env must be a list"
		)
		for _, var in
			{
				"ROBLOX_LIVE_GAMES_PLACE_ID",
				"ROBLOX_BETA_GAMES",
				"GAMES_PLACE_ID",
				"roblox_beta_games_place_id",
			}
		do
			refuses(
				variant(function(d)
					place(d, "Games").env = { var }
				end),
				`env {var} is not`
			)
		end
		refuses(
			variant(function(d)
				place(d, "Portal").env = { "ROBLOX_BETA_GAME_PLACE_ID" }
			end),
			"env ROBLOX_BETA_GAME_PLACE_ID is also place Games's"
		)
	end)

	it("exactly one place, the start place, reads ROBLOX_BETA_PLACE_ID, and it alone", function()
		refuses(
			variant(function(d)
				place(d, "Portal").env = { "ROBLOX_BETA_PORTAL_PLACE_ID" }
			end),
			"exactly one place reads ROBLOX_BETA_PLACE_ID"
		)
		refuses(
			variant(function(d)
				place(d, "Portal").env = { "ROBLOX_BETA_PLACE_ID", "ROBLOX_BETA_PORTAL_PLACE_ID" }
			end),
			"the start place reads ROBLOX_BETA_PLACE_ID alone"
		)
	end)

	it("a place's build is a build no other place publishes, and its output a name of its own", function()
		refuses(
			variant(function(d)
				place(d, "Portal").build = "nope"
			end),
			"build must name a build"
		)
		refuses(
			variant(function(d)
				place(d, "Portal").build = "games"
			end),
			"build games is also place Games's"
		)
		refuses(
			variant(function(d)
				place(d, "Portal").output = "Lobby-Version"
			end),
			"output must be lowercase"
		)
		refuses(
			variant(function(d)
				place(d, "Portal").output = "version"
			end),
			"output version is another place's"
		)
	end)

	it(
		"a build is a relative *.project.json, an optional relative runtime folder and attributes naming places",
		function()
			refuses(
				variant(function(d)
					d.builds.spare.project = "x/default.json"
				end),
				"project must be a relative path"
			)
			refuses(
				variant(function(d)
					d.builds.spare.project = "/abs/default.project.json"
				end),
				"project must be a relative path"
			)
			refuses(
				variant(function(d)
					d.builds.spare.runtime = "/abs"
				end),
				"runtime must be a relative folder"
			)
			refuses(
				variant(function(d)
					d.builds.spare.runtime = ""
				end),
				"runtime must be a relative folder"
			)
			refuses(
				variant(function(d)
					d.builds.spare.extra = true
				end),
				"build spare: unknown key extra"
			)
			refuses(
				variant(function(d)
					d.builds.spare.attributes = { lower = "Games" }
				end),
				"attribute lower must be a capitalized name"
			)
			refuses(
				variant(function(d)
					d.builds.spare.attributes = { BackPlaceId = "Lobby" }
				end),
				"attribute BackPlaceId must name a place"
			)
			refuses(
				variant(function(d)
					d.builds.Bad = { project = "b/default.project.json" }
				end),
				"build Bad: a build's name"
			)
			refuses(
				variant(function(d)
					d.builds.env = { project = "b/default.project.json" }
				end),
				"build env: a build's name"
			)
		end
	)

	it("an extra attribute never overrides one the publish writes itself", function()
		for _, attribute in
			{
				"PortalPlaceId",
				"GamesPlaceId",
				"GamesHosted",
				"PaidPlay",
				"PlayProductId",
				"ContinueProductId",
				"AsteroidsReviveProductId",
			}
		do
			refuses(
				variant(function(d)
					d.builds.spare.attributes = { [attribute] = "Games" }
				end),
				`attribute {attribute} is one the publish writes itself`
			)
		end
	end)

	it("a repeated key is refused, not read as its last value", function()
		local text = variant()
		local twice = string.gsub(text, '"build":"start"', '"build":"start","build":"spare"', 1)
		t.expect(twice ~= text).toBe(true)
		refuses(twice, "a key build is repeated")
		local env =
			string.gsub(text, '"output":"version"', '"output":"version","env":["ROBLOX_BETA_X_PLACE_ID"]', 1)
		t.expect(env ~= text).toBe(true)
		refuses(env, "a key env is repeated")
		local project = string.gsub(
			text,
			'"project":"default.project.json"',
			'"project":"default.project.json","project":"x/a.project.json"',
			1
		)
		t.expect(project ~= text).toBe(true)
		refuses(project, "a key project is repeated")
	end)

	-- c0210 design review 001 F3: every key the decoder returned is counted, and no key can hide behind an escape
	it("a repeated attribute name or build name is refused too", function()
		local text = variant()
		local attribute =
			string.gsub(text, '"GamePlaceId":"Games"', '"GamePlaceId":"Games","GamePlaceId":"Portal"', 1)
		t.expect(attribute ~= text).toBe(true)
		refuses(attribute, "a key GamePlaceId is repeated")
		local build = string.gsub(
			text,
			'"spare":{"project":"default.project.json"}',
			'"spare":{"project":"default.project.json"},"spare":{"project":"y/default.project.json"}',
			1
		)
		t.expect(build ~= text).toBe(true)
		-- the second "spare" also repeats "project", which is counted first (keys in sorted order)
		refuses(build, "is repeated")
	end)

	it("a backslash escape is refused anywhere, so no key or value hides behind one", function()
		local text = variant()
		local escaped = string.gsub(
			text,
			'"project":"default.project.json"',
			'"project":"default.project.json","proj\\u0065ct":"p/default.project.json"',
			1
		)
		t.expect(escaped ~= text).toBe(true)
		refuses(escaped, "a backslash escape is not allowed")
		local slashed = string.gsub(text, "l/lobby", "l\\/lobby", 1)
		t.expect(slashed ~= text).toBe(true)
		refuses(slashed, "a backslash escape is not allowed")
	end)

	it("one project file under two builds is refused, however it is spelled", function()
		refuses(
			variant(function(d)
				d.builds.spare.project = "games.project.json"
			end),
			"project games.project.json is also build"
		)
		refuses(
			variant(function(d)
				d.builds.spare.project = "./x/../games.project.json"
			end),
			"is also build"
		)
		-- against the manifest's folder, `../portal/x` is `x` when the folder is portal/
		local m, err = Experience.parse(
			variant(function(d)
				d.builds.other = { project = "../portal/default.project.json" }
			end),
			"/checkout/portal"
		)
		t.expect(m).toBe(nil)
		t.expect(
			string.find(
				tostring(err),
				"build spare: project default.project.json is also build other's",
				1,
				true
			) ~= nil
		).toBe(true)
		local elsewhere, why = Experience.parse(
			variant(function(d)
				d.builds.other = { project = "../other/default.project.json" }
			end),
			"/checkout/portal"
		)
		t.expect(why).toBe(nil)
		t.expect(elsewhere ~= nil).toBe(true)
	end)

	it("the checked-in manifest reads", function()
		local m, err = Experience.parse(real)
		t.expect(err).toBe(nil)
		t.expect(m ~= nil).toBe(true)
	end)

	it("it lists arcade's Places.NAMES, each once (f0199, f0550)", function()
		local m = Experience.parse(real) :: Experience.Manifest
		local listed: { string } = {}
		for _, p in m.places do
			table.insert(listed, p.name)
		end
		table.sort(listed)
		local expected: { string } = {}
		for _, name in Places.NAMES do
			table.insert(expected, name)
		end
		table.sort(expected)
		t.expect(listed).toEqual(expected)
	end)

	it(
		"each place reads the variables the design names: Games the one Beta has first, then ROBLOX_BETA_GAMES_PLACE_ID",
		function()
			local m = Experience.parse(real) :: Experience.Manifest
			local env: { [string]: { string } } = {}
			for _, p in m.places do
				env[p.name] = p.env
			end
			t.expect(env).toEqual({
				Portal = { "ROBLOX_BETA_PLACE_ID" },
				Games = { "ROBLOX_BETA_GAME_PLACE_ID", "ROBLOX_BETA_GAMES_PLACE_ID" },
			})
		end
	)

	it(
		"the shared game place publishes games.project.json, and the portal's own project is a build",
		function()
			local m = Experience.parse(real) :: Experience.Manifest
			local games = nil
			for _, p in m.places do
				if p.name == "Games" then
					games = m.builds[p.build]
				end
			end
			t.expect(games ~= nil).toBe(true)
			t.expect((games :: Experience.Build).project).toBe("games.project.json")
			local portal = false
			for _, build in m.builds do
				portal = portal or build.project == "default.project.json"
			end
			t.expect(portal).toBe(true)
		end
	)

	it("no build publishes a game's own home project: every game is played in the shared place", function()
		local m = Experience.parse(real) :: Experience.Manifest
		for key, build in m.builds do
			t.expect(#GameTable.LIST > 0).toBe(true)
			for _, entry in GameTable.LIST do
				t.expect(`{key}: {build.project == `../{entry.name}/default.project.json`}`)
					.toBe(`{key}: false`)
			end
		end
	end)

	it("every build's project file exists, and every runtime folder", function()
		local m = Experience.parse(real) :: Experience.Manifest
		for key, build in m.builds do
			t.expect(`{key}: {fs.isFile(build.project)}`).toBe(`{key}: true`)
			if build.runtime then
				t.expect(`{key}: {fs.isDir(build.runtime :: string)}`).toBe(`{key}: true`)
			end
		end
	end)

	it(
		"the outputs keep their names: version for the game place, lobby_version for the start place",
		function()
			local m = Experience.parse(real) :: Experience.Manifest
			local out: { [string]: string } = {}
			for _, p in m.places do
				out[p.name] = p.output
			end
			t.expect(out).toEqual({ Games = "version", Portal = "lobby_version" })
		end
	)
end)
