--!strict
-- c0210 AC3 (end to end): scripts/deploy-beta over a fixture experience (a manifest, the start place's project and a
-- shared game place's project that mounts pickman, under .cache/c0210-deploy), against a local fake of Roblox, with the
-- real Rojo. What reaches the fake (which places, in which order, and each built place), what the command prints and
-- what it appends to $GITHUB_OUTPUT is checked.
local Experience = require("@portal_scripts/lib/experience")
local fs = require("@lune/fs")
local net = require("@lune/net")
local process = require("@lune/process")
local roblox = require("@lune/roblox")
local t = require("@tests/lib/t")

local root = (string.gsub(process.cwd, "/+$", ""))
local script = `{root}/scripts/deploy-beta`
local work = `{root}/.cache/c0210-deploy`
local KEY = "KEY-NOT-IN-OUTPUT"

local function path(id: string): string
	return `/universes/v1/111/places/{id}/versions`
end

type Seen = { path: string, body: string }

-- a fake Roblox: a publish to place <id> answers version <id> + 1000 unless `refuse` names the id
local function serve(refuse: string?): (number, { Seen }, () -> ())
	local seen: { Seen } = {}
	for _ = 1, 30 do
		local port = math.random(30000, 60000)
		local ok, handle = pcall(
			net.serve,
			port,
			function(req: any): any
				table.insert(seen, { path = req.path, body = req.body or "" })
				local id = string.match(req.path, "^/universes/v1/111/places/(%d+)/versions$")
				if id == nil then
					return { status = 404, body = "unexpected" }
				end
				if id == refuse then
					return { status = 403, body = `Forbidden for {id}` }
				end
				return { status = 200, body = `\{"versionNumber":{tonumber(id) :: number + 1000}\}` }
			end :: any
		)
		if ok then
			return port, seen, function()
				(handle :: any):stop()
			end
		end
	end
	error("no free port")
end

local MANIFEST = [[
{
  "places": [
    { "name": "Portal", "env": ["ROBLOX_BETA_PLACE_ID"], "build": "start", "output": "lobby_version" },
    { "name": "Games", "env": ["ROBLOX_BETA_GAME_PLACE_ID", "ROBLOX_BETA_GAMES_PLACE_ID"], "build": "games", "output": "version" }
  ],
  "builds": {
    "games": { "project": "../homes/games/games.project.json", "attributes": { "LobbyPlaceId": "Portal" } },
    "start": { "project": "default.project.json", "attributes": { "GamePlaceId": "Games" } }
  }
}
]]

-- the same experience whose game place's project does not build
local BROKEN = (string.gsub(MANIFEST, "games/games%.project%.json", "games/BROKEN.project.json", 1))

-- c0210 design review 001 F2: Lune's `env` adds to what the child inherits, so every variable the manifest names is
-- given, "" unless the case sets it: a caller's exported ROBLOX_BETA_*_PLACE_ID never reaches the command
local function blanks(): { [string]: string }
	local manifest = Experience.parse(MANIFEST) :: Experience.Manifest
	local out: { [string]: string } = {}
	for _, place in manifest.places do
		for _, var in place.env do
			out[var] = ""
		end
	end
	return out
end

local function project(dir: string, folder: string, attributes: string?)
	fs.writeDir(`{dir}/{folder}`)
	fs.writeFile(`{dir}/{folder}/Main.server.luau`, `print("{folder}")`)
	local attrs = if attributes then `"$attributes":{attributes},` else ""
	fs.writeFile(
		`{dir}/default.project.json`,
		`\{"name":"{folder}","tree":\{"$className":"DataModel","ServerScriptService":\{{attrs}"{folder}":\{"$path":"{folder}"\}\}\}\}`
	)
end

-- a shared game place (f0550's shape): Host in ServerScriptService, pickman mounted under both Games folders, snake
-- under the server's alone (so it is not hosted)
local function games(dir: string)
	for _, folder in { "host", "pickman/server", "pickman/client", "snake/server" } do
		fs.writeDir(`{dir}/{folder}`)
		fs.writeFile(`{dir}/{folder}/init.luau`, `return "{folder}"`)
	end
	fs.writeFile(
		`{dir}/games.project.json`,
		'{"name":"games","tree":{"$className":"DataModel",'
			.. '"ServerScriptService":{"$attributes":{"PortalPlaceId":0,"GamesPlaceId":0},"Host":{"$path":"host"}},'
			.. '"ServerStorage":{"Games":{"$className":"Folder","pickman":{"$path":"pickman/server"},"snake":{"$path":"snake/server"}}},'
			.. '"ReplicatedStorage":{"Games":{"$className":"Folder","pickman":{"$path":"pickman/client"}}}}}'
	)
	fs.writeFile(
		`{dir}/BROKEN.project.json`,
		'{"name":"a","tree":{"$className":"DataModel","X":{"$path":"missing"}}}'
	)
end

-- the fixture: <work>/<name>/start (the manifest and the start place's project, the folder the command runs in) and
-- <work>/<name>/homes/games (the shared game place's project, reached by "../")
local function fixture(name: string, manifest: string?): string
	local base = `{work}/{name}`
	local start = `{base}/start`
	project(start, "Start", '{"GamePlaceId":0}')
	games(`{base}/homes/games`)
	if manifest ~= "" then
		fs.writeFile(`{start}/experience.json`, manifest or MANIFEST)
	end
	return start
end

local function run(dir: string, port: number, extra: { [string]: string }, output: string?)
	local env = blanks()
	env.ROBLOX_API_KEY = KEY
	env.ROBLOX_BETA_UNIVERSE_ID = "111"
	env.ROBLOX_BETA_PLACE_ID = "222"
	env.OPENCLOUD_BASE = `http://127.0.0.1:{port}`
	env.GITHUB_OUTPUT = output or ""
	for k, v in extra do
		env[k] = v
	end
	return process.exec("lune", { "run", script }, { cwd = dir, env = env })
end

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local function place(body: string): any
	t.expect(string.sub(body, 1, 8)).toBe("<roblox!")
	return roblox.deserializePlace(body)
end

local function listing(dir: string): { string }
	local names = fs.readDir(dir)
	table.sort(names)
	return names
end

return t.spec("c0210 scripts/deploy-beta over the experience's manifest", function(it)
	fs.writeDir(work)
	local good = fixture("good")
	local broken = fixture("broken", BROKEN)
	local out = `{work}/github-output`

	it(
		"the child's environment names every variable of the manifest, blank unless the case sets it",
		function()
			local env = blanks()
			local names: { string } = {}
			for name, value in env do
				table.insert(names, name)
				t.expect(value).toBe("")
			end
			table.sort(names)
			t.expect(names).toEqual({
				"ROBLOX_BETA_GAMES_PLACE_ID",
				"ROBLOX_BETA_GAME_PLACE_ID",
				"ROBLOX_BETA_PLACE_ID",
			})
		end
	)

	it(
		"publishes the game place first and the start place last, each told both ids, GamesHosted and test mode",
		function()
			fs.writeFile(out, "existing=1\n")
			local before = listing(good)
			local port, seen, stop = serve()
			local r = run(good, port, { ROBLOX_BETA_GAMES_PLACE_ID = "333" }, out)
			stop()
			t.expect(r.ok).toBe(true)
			t.expect(#seen).toBe(2)
			t.expect(seen[1].path).toBe(path("333"))
			t.expect(seen[2].path).toBe(path("222"))
			local gamePlace, startPlace = place(seen[1].body), place(seen[2].body)
			local game, start =
				gamePlace:GetService("ServerScriptService"), startPlace:GetService("ServerScriptService")
			t.expect(game:FindFirstChild("Host") ~= nil).toBe(true)
			t.expect(
				gamePlace:GetService("ServerStorage"):FindFirstChild("Games"):FindFirstChild("pickman") ~= nil
			)
				.toBe(true)
			t.expect(start:FindFirstChild("Start") ~= nil).toBe(true)
			for _, sss in { game, start } do
				t.expect(sss:GetAttribute("PortalPlaceId")).toBe(222)
				t.expect(sss:GetAttribute("GamesPlaceId")).toBe(333)
				t.expect(sss:GetAttribute("GamesHosted")).toBe("pickman")
				t.expect(sss:GetAttribute("PaidPlay")).toBe("test")
				t.expect(sss:GetAttribute("PlayProductId")).toBe(0)
				t.expect(sss:GetAttribute("SnakeReviveProductId")).toBe(0)
			end
			t.expect(game:GetAttribute("LobbyPlaceId")).toBe(222)
			t.expect(game:GetAttribute("GamePlaceId")).toBe(nil)
			t.expect(start:GetAttribute("GamePlaceId")).toBe(333)
			t.expect(has(r.stdout, "published the Games place (333): version 1333")).toBe(true)
			t.expect(has(r.stdout, "published the Portal place (222): version 1222")).toBe(true)
			t.expect(fs.readFile(out)).toBe("existing=1\nversion=1333\nlobby_version=1222\n")
			t.expect(has(r.stdout .. r.stderr, KEY)).toBe(false)
			t.expect(listing(good)).toEqual(before) -- no project copy or build left beside the manifest
			t.expect(fs.readFile(`{good}/default.project.json`)).toBe(
				'{"name":"Start","tree":{"$className":"DataModel","ServerScriptService":{"$attributes":{"GamePlaceId":0},"Start":{"$path":"Start"}}}}'
			)
		end
	)

	it(
		"with the game place unset only the start place goes out, told GamesPlaceId 0 and nothing hosted",
		function()
			local port, seen, stop = serve()
			local r = run(good, port, {})
			stop()
			t.expect(r.ok).toBe(true)
			t.expect(#seen).toBe(1)
			t.expect(seen[1].path).toBe(path("222"))
			local start = place(seen[1].body):GetService("ServerScriptService")
			t.expect(start:GetAttribute("GamesPlaceId")).toBe(0)
			t.expect(start:GetAttribute("GamesHosted")).toBe("")
			t.expect(start:GetAttribute("GamePlaceId")).toBe(0)
			t.expect(has(r.stdout, "the Games place is not published: set ROBLOX_BETA_GAME_PLACE_ID"))
				.toBe(true)
			t.expect(has(r.stdout, "lobby_version=1222")).toBe(true)
			t.expect(has(r.stdout, "\nversion=")).toBe(false)
		end
	)

	it(
		"a place not published is not built: a game place project that cannot build stops nothing while unset",
		function()
			local port, seen, stop = serve()
			local r = run(broken, port, {})
			stop()
			t.expect(r.ok).toBe(true)
			t.expect(#seen).toBe(1)
			t.expect(seen[1].path).toBe(path("222"))
		end
	)

	it("one place that does not build stops every publish, naming its project", function()
		local port, seen, stop = serve()
		local r = run(broken, port, { ROBLOX_BETA_GAMES_PLACE_ID = "333" }, out)
		stop()
		fs.writeFile(out, "")
		t.expect(r.ok).toBe(false)
		t.expect(#seen).toBe(0)
		t.expect(has(r.stdout, "rojo build failed")).toBe(true)
		t.expect(has(r.stdout, "BROKEN.project.json")).toBe(true)
	end)

	it("a refused publish stops the rest, says which went out, and writes no version", function()
		fs.writeFile(out, "")
		local port, seen, stop = serve("222")
		local r = run(good, port, { ROBLOX_BETA_GAMES_PLACE_ID = "333" }, out)
		stop()
		t.expect(r.ok).toBe(false)
		t.expect(#seen).toBe(2)
		t.expect(has(r.stdout, "Forbidden for 222")).toBe(true)
		t.expect(has(r.stdout, "published before the failure: version=1333")).toBe(true)
		t.expect(has(r.stdout, "lobby_version=")).toBe(false)
		t.expect(fs.readFile(out)).toBe("")
	end)

	-- c0210 design review 002 F1: the folder the places are built in is c0194's, kept through the move and the rewrite;
	-- whatever makes it, it honours a TMPDIR that is a .cache/.tmp (c0194's tmp.place, and mktemp -d alike), and it is
	-- gone when the command ends, after a success, a build failure or a refused publish
	it(
		"leaves no scratch folder: a success, a build failure and a refused publish each remove what they built in",
		function()
			local cases: { { name: string, dir: string, refuse: string?, ok: boolean } } = {
				{ name = "success", dir = good, ok = true },
				{ name = "build-failure", dir = broken, ok = false },
				{ name = "refused", dir = good, refuse = "222", ok = false },
			}
			for _, c in cases do
				local scratch = `{work}/scratch-{c.name}/.cache/.tmp`
				if fs.isDir(`{work}/scratch-{c.name}`) then
					fs.removeDir(`{work}/scratch-{c.name}`) -- fresh: an earlier run's leftovers are not this run's
				end
				fs.writeDir(scratch)
				local port, _, stop = serve(c.refuse)
				local r = run(c.dir, port, { ROBLOX_BETA_GAMES_PLACE_ID = "333", TMPDIR = scratch })
				stop()
				t.expect(`{c.name}: {r.ok}`).toBe(`{c.name}: {c.ok}`)
				local left = {}
				for _, entry in listing(scratch) do
					if entry ~= ".git" and entry ~= ".luaurc" and entry ~= ".metadata_never_index" then
						table.insert(left, entry)
					end
				end
				t.expect(`{c.name}: {table.concat(left, ",")}`).toBe(`{c.name}: `)
				t.expect(`{c.name}: {fs.isDir(`{c.dir}/.cache`)}`).toBe(`{c.name}: false`)
			end
		end
	)

	it("bad ids stop it before anything is built or sent, naming the variable, never the key", function()
		local bad: { { [string]: string } } = {
			{ ROBLOX_BETA_GAMES_PLACE_ID = "12a" },
			{ ROBLOX_BETA_GAMES_PLACE_ID = "222" },
			{ ROBLOX_BETA_GAME_PLACE_ID = "333", ROBLOX_BETA_GAMES_PLACE_ID = "334" },
		}
		for _, extra in bad do
			local port, seen, stop = serve()
			local r = run(good, port, extra)
			stop()
			t.expect(r.ok).toBe(false)
			t.expect(#seen).toBe(0)
			t.expect(has(r.stdout .. r.stderr, "ROBLOX_BETA_GAME")).toBe(true)
			t.expect(has(r.stdout .. r.stderr, KEY)).toBe(false)
		end
	end)

	it("a missing manifest fails, and a broken one fails naming the rule, before anything is sent", function()
		local none = fixture("none", "")
		local port, seen, stop = serve()
		local r = run(none, port, {})
		local wrong = fixture("wrong", (string.gsub(MANIFEST, '"Games"', '"Pong"', 1)))
		local b = run(wrong, port, {})
		stop()
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stdout, "experience.json is missing")).toBe(true)
		t.expect(b.ok).toBe(false)
		t.expect(has(b.stdout, "experience.json: place 2: name must be one of Places.NAMES")).toBe(true)
		t.expect(#seen).toBe(0)
	end)

	it("not configured: a warning and success, with no manifest needed", function()
		local none = fixture("unconfigured", "")
		local r = process.exec("lune", { "run", script }, {
			cwd = none,
			env = (function()
				local env = blanks()
				env.ROBLOX_API_KEY = ""
				env.ROBLOX_BETA_UNIVERSE_ID = "111"
				env.ROBLOX_BETA_PLACE_ID = "222"
				return env
			end)(),
		})
		t.expect(r.ok).toBe(true)
		t.expect(has(r.stdout, "::warning::")).toBe(true)
		t.expect(has(r.stdout, "not configured")).toBe(true)
	end)
end)
