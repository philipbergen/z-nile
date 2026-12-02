--!strict
-- c0470: specs may run concurrently, so no two spec files may own the same `.cache/<dir>` fixture
-- directory. Only tests/ is scanned (sequestered prep specs under tracker/ join the scan when
-- `tracker.sh done` promotes them, which is where a collision is caught). A literal mention counts as
-- use. (`.cache/sim` is the sim library's replay directory: its files are named per model,
-- seed and tick, and are only written when a simulation fails. Model names are not unique across
-- spec files, so a collision is possible in principle; it would only rewrite a replay file, never
-- change a result. That is why it is exempt. `.cache/tests-run.lock` is the runner's own lock, not a fixture: specs only
-- read it, to find the run's top process (c0097).)
local fs = require("@lune/fs")
local process = require("@lune/process")
-- c0120 override: the spec runs from its project's home after the move
local projects = require("@znile/engine/projects")
local t = require("@tests/lib/t")

local PATTERN = "%." .. "cache/([%w_%-]+)" -- built by concatenation so this file never matches itself
-- c0117 (an override, named in its design's Touched modules): `.cache/dispatch` is not a fixture but the dispatcher's
-- run-state folder, which `./zn dispatch` writes inside whatever checkout it runs in; c0117's specs name it only inside
-- their own fixtures' checkouts (`<fixture>/main/.cache/dispatch/<id>`), so two of them never share a directory
-- d0383 (an override): `.cache/watch-net` is not a fixture but the watch net's own folder, in the main checkout, where
-- `./zn watch-kick` and `./zn watch-net` write each kick's files; the d0383 specs and watch-map name it only as the path
-- they expect inside their own fixtures' main checkouts (`<fixture>/main/.cache/watch-net/`), so two of them never share a directory
-- f0424 (an override): `.cache/bin` is not a fixture but where a checkout keeps its built live daemon; live-autostart and
-- live-runner-build name it only inside their own fixtures' checkouts (`<fixture>/.cache/bin/znlive`), so two of them never
-- share a directory
-- d0499 (an override for f0480): `.cache/zn` is `zn`'s own `$HOME/.cache/zn` payload cache, not a checkout fixture;
-- the f0480 specs reference `.cache/zn` only inside their own isolated fake `HOME` directories, so they never share a directory
local SHARED_BY_DESIGN: { [string]: boolean } =
	{ sim = true, ["tests-run"] = true, dispatch = true, ["watch-net"] = true, bin = true, zn = true }

-- returns "<dir> used by <fileA>, <fileB>" lines, sorted, for every non-exempt dir used by 2+ files
local function sharedDirs(texts: { [string]: string }): { string }
	local users: { [string]: { [string]: boolean } } = {}
	for path, text in texts do
		for dir in string.gmatch(text, PATTERN) do
			if not SHARED_BY_DESIGN[dir] then
				users[dir] = users[dir] or {}
				users[dir][path] = true
			end
		end
	end
	local out = {}
	for dir, files in users do
		local list = {}
		for f in files do
			table.insert(list, f)
		end
		if #list > 1 then
			table.sort(list)
			table.insert(out, `{dir} used by {table.concat(list, ", ")}`)
		end
	end
	table.sort(out)
	return out
end

local function collect(dir: string, texts: { [string]: string })
	if not fs.isDir(dir) then
		return
	end
	for _, name in fs.readDir(dir) do
		local path = `{dir}/{name}`
		if fs.isDir(path) then
			collect(path, texts)
		elseif string.match(name, "%.spec%.luau$") then
			texts[path] = fs.readFile(path)
		end
	end
end

local function trim(s: string): string
	return (string.gsub(s, "%s+$", ""))
end

return t.spec("spec fixture directories are not shared", function(it)
	it("the scanner reports a directory used by two files", function()
		local found = sharedDirs({
			["tests/a.spec.luau"] = 'local d = ".' .. 'cache/shared"',
			["tests/b.spec.luau"] = 'local d = ".' .. 'cache/shared/sub"',
			["tests/c.spec.luau"] = 'local d = ".' .. 'cache/own"',
		})
		t.expect(found).toEqual({ "shared used by tests/a.spec.luau, tests/b.spec.luau" })
	end)

	it("the scanner ignores a directory named twice in one file, and the sim replay directory", function()
		local found = sharedDirs({
			["tests/a.spec.luau"] = '".' .. 'cache/own" and ".' .. 'cache/own/x" and ".' .. 'cache/sim"',
			["tests/b.spec.luau"] = '".' .. 'cache/sim"',
		})
		t.expect(found).toEqual({})
	end)

	it("ignores the runner's lock, which specs only read", function()
		local found = sharedDirs({
			["tests/a.spec.luau"] = '".' .. 'cache/tests-run.lock/pid"',
			["tests/b.spec.luau"] = '".' .. 'cache/tests-run.lock/pid"',
		})
		t.expect(found).toEqual({})
	end)

	it(
		"ignores the zn payload cache, which f0480 specs reference only inside isolated fake HOME fixtures",
		function()
			local found = sharedDirs({
				["tests/a.spec.luau"] = '".' .. 'cache/zn/payload"',
				["tests/b.spec.luau"] = '".' .. 'cache/zn/payload"',
			})
			t.expect(found).toEqual({})
		end
	)

	it("treats board and board-unit as different directories", function()
		local found = sharedDirs({
			["tests/a.spec.luau"] = '".' .. 'cache/board"',
			["tests/b.spec.luau"] = '".' .. 'cache/board-unit"',
		})
		t.expect(found).toEqual({})
	end)

	it("no two spec files in the repo share a fixture directory", function()
		local root = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
		local texts: { [string]: string } = {}
		-- c0120 override: every project's specs (pickman's under pickman/tests), one rule for the whole repository
		local seen: { [string]: boolean } = {}
		for _, p in projects.load(root).projects do
			local dir = if p.home == "." then `{root}/tests` else `{root}/{p.home}/tests`
			if not seen[dir] then
				seen[dir] = true
				collect(dir, texts)
			end
		end
		t.expect(seen[`{root}/pickman/tests`]).toBe(true)
		-- a string, so a failure names the colliding directories and files
		t.expect(table.concat(sharedDirs(texts), "\n")).toBe("")
	end)
end)
