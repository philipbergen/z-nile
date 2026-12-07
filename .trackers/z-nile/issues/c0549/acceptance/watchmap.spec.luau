--!strict
-- c0549 AC3: the watch map (GAME_HOME in z-nile/lib/watch.luau) keeps another game home's file in every game home's
-- spec (`./zn watch-bootstrap` fills a spec's watch from its requires), as it does for the arcade's. A game home is a
-- registered project whose home holds a game-design.md or a default.project.json (every one but z-nile today); the
-- rule is read from the real registry, so a project registered later is held to it (c0549 adds artillery). Runs in a
-- tracker fixture under .cache (@tests/lib/trackerfix), seeded with the real registry.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

-- the checkout's top (these specs run from z-nile/)
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local REGISTRY = fs.readFile(`{TOP}/z-nile/projects.toml`)

-- the registered projects' names, in file order, read as plain text (each `name = "<name>"` line)
local function registered(): { string }
	local out: { string } = {}
	for name in string.gmatch(REGISTRY, '\nname%s*=%s*"([^"]+)"') do
		table.insert(out, name)
	end
	return out
end

-- the game homes: a registered project whose home holds a game-design.md or a default.project.json
local function gameHomes(): { string }
	local out: { string } = {}
	for _, name in registered() do
		if fs.isFile(`{TOP}/{name}/game-design.md`) or fs.isFile(`{TOP}/{name}/default.project.json`) then
			table.insert(out, name)
		end
	end
	return out
end

-- the registry's roots exist in a fixture, as they do in the repository
local function seedRoots(seed: { [string]: string })
	seed["z-nile/projects.toml"] = REGISTRY
	for _, name in registered() do
		seed[`.trackers/{name}/issues/.gitkeep`] = ""
		seed[`.trackers/{name}/rafts/.gitkeep`] = ""
	end
end

return t.spec("c0549 the watch map keeps every game home", function(it)
	it("AC3: the watch map keeps another game home's file in every game home's spec", function()
		local homes = gameHomes()
		local seed: { [string]: string } = {}
		seedRoots(seed)
		local other: { [string]: string } = {}
		for i, h in homes do
			-- each home's probe requires the next home's helper (the last one's, the first's)
			local o = homes[(i % #homes) + 1]
			other[h] = o
			seed[`{o}/tests/lib/c0549-probe.luau`] = "--!strict\nreturn nil\n"
			seed[`{h}/tests/meta/c0549-probe.spec.luau`] =
				`--!strict\nreturn require("../../../{o}/tests/lib/c0549-probe")\n`
		end
		local f = trackerfix.new("c0549-lists-watch", seed)
		local r = trackerfix.tr(f, f.main, { "watch-bootstrap" })
		t.expect(r.ok).toBe(true)
		for _, h in homes do
			local file = `{f.main}/{h}/tests/meta/c0549-probe.watch.txt`
			local text = if fs.isFile(file) then fs.readFile(file) else ""
			local kept = string.find(text, `{other[h]}/tests/lib/c0549-probe.luau`, 1, true) ~= nil
			t.expect(`{h} keeps {other[h]}: {kept}`).toBe(`{h} keeps {other[h]}: true`)
		end
		fs.removeDir(f.base)
	end)
end)
