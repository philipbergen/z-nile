--!strict
-- c0549 AC2: `./zn check`'s path lint (PREFIXES in z-nile/engine/checkpaths.luau) reads a word under every game home
-- as a repository path, so a missing one is reported and a present one is not. A game home is a registered project
-- whose home holds a game-design.md or a default.project.json (every one but z-nile today); the rule is read from the
-- real registry, so a project registered later is held to it (c0549 adds artillery). Runs in a tracker fixture under
-- .cache (@tests/lib/trackerfix), seeded with the real registry.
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

return t.spec("c0549 the path lint reads every game home", function(it)
	it("AC2: artillery is one of the game homes the rule reads", function()
		t.expect(table.find(gameHomes(), "artillery") ~= nil).toBe(true)
		t.expect(#gameHomes() >= 7).toBe(true)
	end)

	it(
		"AC2: ./zn check's path lint reports a missing path under every game home, and not a present one",
		function()
			local homes = gameHomes()
			local lines = { "#!/usr/bin/env bash", 'cd "$ZN_ROOT" || exit 1' }
			local seed: { [string]: string } = {}
			seedRoots(seed)
			for _, h in homes do
				table.insert(lines, `test -f {h}/c0549-missing.luau`)
				table.insert(lines, `test -f {h}/c0549-present.luau`)
				seed[`{h}/c0549-present.luau`] = "return nil\n"
			end
			table.insert(lines, "exit 0")
			seed[".trackers/z-nile/issues/c0001/c0001.md"] = trackerfix.stub("c0001", "probe", "new")
			seed[".trackers/z-nile/issues/c0001/check.sh"] = table.concat(lines, "\n") .. "\n"
			local f = trackerfix.new("c0549-lists-check", seed)
			local r = trackerfix.tr(f, f.main, { "check", "c0001" })
			local said = r.stderr .. r.stdout
			t.expect(r.ok).toBe(false)
			for _, h in homes do
				local missing = string.find(said, `missing path: {h}/c0549-missing.luau`, 1, true) ~= nil
				local present = string.find(said, `{h}/c0549-present.luau`, 1, true) ~= nil
				t.expect(`{h}: missing reported {missing}, present reported {present}`)
					.toBe(`{h}: missing reported true, present reported false`)
			end
			fs.removeDir(f.base)
		end
	)
end)
