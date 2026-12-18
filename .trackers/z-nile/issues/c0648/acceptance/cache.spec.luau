--!strict
-- c0648 AC3: the spec cache follows a mounted game. graph.mountedFolders names the folders of other homes a home's places
-- map, and the spec runner's snapshot (z-nile/tests/lib/speccache.luau) puts them in that home's project blast radius: an
-- edit under pickman/src/server, which portal/games.project.json mounts, moves portal's project digest and no other home's,
-- and a place that does not read turns the cache off. Fixture repository under .cache/c0648-cache (this home's, the spec
-- runs from z-nile/), committed as c0648@example.invalid; every git command goes through tests/lib/fixture.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local graph = require("@tests/lib/graph")
local process = require("@lune/process")
local speccache = require("@tests/lib/speccache")
local t = require("@tests/lib/t")

local BASE = ".cache/c0648-cache"

local REGISTRY = 'retired = []\n\n[[project]]\nname = "arcade"\nroot = ".trackers/arcade"\n\n'
	.. '[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
	.. '[[project]]\nname = "portal"\nroot = ".trackers/portal"\n\n'
	.. '[[project]]\nname = "snake"\nroot = ".trackers/snake"\n\n'
	.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'

local GAMES = [[{ "name": "games", "tree": { "$className": "DataModel",
  "ReplicatedStorage": { "Arcade": { "$path": "../arcade/src/shared" },
    "Games": { "$className": "Folder", "pickman": { "$path": "../pickman/src/client" } },
    "Pickman": { "$path": "../pickman/src/shared" } },
  "ServerStorage": { "Arcade": { "$path": "../arcade/src/server" },
    "Games": { "$className": "Folder", "pickman": { "$path": "../pickman/src/server" } } },
  "ServerScriptService": { "Host": { "$path": "src/games/server" } } } }]]

local function put(root: string, rel: string, text: string)
	local path = `{root}/{rel}`
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end

-- a committed fixture repository: the library, a game, portal mounting the game in its shared game place, and snake
local function repo(): string
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	local dir = `{BASE}/repo`
	fs.writeDir(dir)
	local files: { [string]: string } = {
		["z-nile/projects.toml"] = REGISTRY,
		["arcade/src/shared/Info.luau"] = "return {}\n",
		["arcade/src/server/Host.luau"] = "return {}\n",
		["pickman/src/shared/A.luau"] = "return {}\n",
		["pickman/src/server/init.luau"] = "return {}\n",
		["pickman/src/client/init.luau"] = "return {}\n",
		["pickman/tests/unit/x.spec.luau"] = "return {}\n",
		["pickman/default.project.json"] = [[{ "name": "pickman", "tree": { "$className": "DataModel",
  "ServerStorage": { "Games": { "pickman": { "$path": "src/server" } } } } }]],
		["portal/default.project.json"] = [[{ "name": "portal", "tree": { "$className": "DataModel",
  "ServerScriptService": { "Server": { "$path": "src/server" } },
  "ServerStorage": { "Arcade": { "$path": "../arcade/src/server" } } } }]],
		["portal/games.project.json"] = GAMES,
		["portal/src/server/X.luau"] = "return {}\n",
		["portal/src/games/server/Main.server.luau"] = "return nil\n",
		["snake/default.project.json"] = [[{ "name": "snake", "tree": { "$className": "DataModel",
  "ServerScriptService": { "Server": { "$path": "src/server" } } } }]],
		["snake/src/server/S.luau"] = "return {}\n",
	}
	for rel, text in files do
		put(dir, rel, text)
	end
	process.exec("git", { "init", "-q", "-b", "main", dir })
	fixture.git(dir, { "add", "-A" })
	fixture.git(dir, {
		"-c",
		"user.name=c0648",
		"-c",
		"user.email=c0648@example.invalid",
		"commit",
		"-q",
		"-m",
		"fixture",
	})
	return (string.gsub(process.exec("pwd", { "-P" }, { cwd = dir }).stdout, "%s+$", ""))
end

local function digest(root: string, home: string): string
	local snap = speccache.snapshot(root, home)
	t.expect(snap ~= nil).toBe(true)
	return (snap :: speccache.Snapshot).digests.project
end

-- what c0648 adds to the two libraries, seen untyped so the spec type-checks before the API exists
local graphNew: any = graph
local cacheNew: any = speccache

return t.spec("c0648 the spec cache follows a mounted game", function(it)
	it(
		"AC3: graph.mountedFolders names the folders of other homes a home's places map, and only those",
		function()
			local root = repo()
			t.expect(graphNew.mountedFolders(root, "portal")).toEqual({
				"arcade/src/server",
				"arcade/src/shared",
				"pickman/src/client",
				"pickman/src/server",
				"pickman/src/shared",
			})
			t.expect(graphNew.mountedFolders(root, "snake")).toEqual({})
			t.expect(graphNew.mountedFolders(root, "pickman")).toEqual({})
		end
	)

	it("AC3: the snapshot carries the home's mounted folders into its project digest", function()
		local root = repo()
		local snap = speccache.snapshot(root, "portal")
		t.expect(snap ~= nil).toBe(true)
		t.expect((snap :: any).mounted).toEqual(graphNew.mountedFolders(root, "portal"))
		local portal, snake, pickman = digest(root, "portal"), digest(root, "snake"), digest(root, "pickman")
		-- an edit under a mounted folder moves the mounting home's digest, and the game's own
		put(root, "pickman/src/server/init.luau", "return { changed = true }\n")
		t.expect(digest(root, "portal") ~= portal).toBe(true)
		t.expect(digest(root, "pickman") ~= pickman).toBe(true)
		t.expect(digest(root, "snake")).toBe(snake)
		-- an edit in the game outside every mounted folder moves only the game's
		fixture.git(root, { "checkout", "-q", "--", "." })
		put(root, "pickman/tests/unit/x.spec.luau", "return { changed = true }\n")
		put(root, "pickman/tests/unit/y.luau", "return {}\n")
		t.expect(digest(root, "portal")).toBe(portal)
		t.expect(digest(root, "snake")).toBe(snake)
	end)

	it(
		"AC3: the radius rule takes the mounted folders: a path under one is in, without them it is not",
		function()
			local homes = { "arcade", "pickman", "portal", "snake", "z-nile" }
			local roots = { ".trackers/arcade", ".trackers/pickman", ".trackers/portal", ".trackers/snake" }
			local mounted = { "pickman/src/server" }
			t.expect(
				cacheNew.inProjectBlastRadius("portal", "pickman/src/server/A.luau", homes, roots, mounted)
			)
				.toBe(true)
			t.expect(cacheNew.inProjectBlastRadius("portal", "pickman/src/server", homes, roots, mounted))
				.toBe(true)
			t.expect(
				cacheNew.inProjectBlastRadius("portal", "pickman/src/serverx/A.luau", homes, roots, mounted)
			)
				.toBe(false)
			t.expect(
				cacheNew.inProjectBlastRadius("portal", "pickman/src/shared/A.luau", homes, roots, mounted)
			)
				.toBe(false)
			t.expect(cacheNew.inProjectBlastRadius("portal", "pickman/src/server/A.luau", homes, roots))
				.toBe(false)
		end
	)

	it("AC3: a place that does not read turns the snapshot off, so no stale result is reused", function()
		local root = repo()
		put(root, "portal/games.project.json", "{ not json")
		t.expect(speccache.snapshot(root, "portal")).toBe(nil)
		fs.removeDir(BASE)
	end)
end)
