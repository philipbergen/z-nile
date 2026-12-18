--!strict
-- c0114 AC2: the engine and the whole build moved into z-nile/, ./zn is the command, and every path that a
-- check.sh or a spec of an unfinished raft names still works through a forwarder: scripts/tracker.sh, scripts/check.sh,
-- scripts/setup.sh, scripts/lib/ac.sh and scripts/affected.luau run the moved file, and each
-- scripts/tracker/<module>.luau and scripts/lib/{sh,graph,changed}.luau returns the moved module itself. The shared
-- engine files (templates, compaction map) left tracker/. The counter is never moved by the branch: it is .trackers/next
-- with a tombstone at tracker/next once origin has moved it (the first publish after landing), and tracker/next before.
-- c0524 override: the Luau engine, its libraries and c0114's scripts/ module shims are deleted (the Go zn is the
-- engine): the cases that pinned only them go (the shims returning the moved modules, scripts/affected.luau), the
-- counter is pinned through its files rather than the deleted ids module, and every pin on what survives stays
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

-- c0524 override: the counter's paths, which the deleted ids module named (ids.FILE, ids.OLD_FILE, ids.MAP_FILE); the
-- Go zn keeps them (guardutil.CounterFile, OldCounterFile, MapFile)
local COUNTER = ".trackers/next"
local OLD_COUNTER = "z-nile/next"
local MAP = ".trackers/compaction.txt"

-- c0524 override: a counter file parses when it holds the issue and the raft numbers (".trackers/next": "issue <n>
-- <words>" and "raft <n> <words>"); the tombstone never does
local function counterParses(text: string): boolean
	return string.match(text, "^issue %d+ ") ~= nil and string.match(text, "\nraft %d+ ") ~= nil
end

-- c0524 override: the compaction map parses when every line but a # comment is "<old> <new>", two ids of one kind,
-- each old id and each new id at most once (the deleted ids.parseMap's rules)
local function mapParses(text: string): boolean
	local old: { [string]: boolean } = {}
	local new: { [string]: boolean } = {}
	for line in string.gmatch(text, "[^\n]+") do
		if string.sub(line, 1, 1) ~= "#" then
			local a, b = string.match(line, "^(%a%d+) (%a%d+)$")
			if not a or not b or string.sub(a, 1, 1) ~= string.sub(b, 1, 1) or old[a] or new[b] then
				return false
			end
			old[a], new[b] = true, true
		end
	end
	return true
end

-- c0120 override: the spec runs from z-nile/, so it reads and runs the checkout from its top
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

-- the lines of a shell script that run something: no shebang, no comment, no blank
local function commands(path: string): { string }
	local out: { string } = {}
	for line in string.gmatch(fs.readFile(`{TOP}/{path}`), "[^\n]+") do -- c0120 override: from the top
		if not string.match(line, "^%s*#") and string.match(line, "%S") then
			table.insert(out, line)
		end
	end
	return out
end

local function executable(path: string): boolean
	return process.exec("test", { "-x", path }, { cwd = TOP }).ok -- c0120 override: from the top
end

return t.spec("c0114 the engine and the build live in z-nile/", function(it)
	it("the engine, the build, the templates, the counter and the map are under z-nile/", function()
		for _, f in
			{
				-- c0524 override: the engine's Luau files (main, projects), its Lune and Perl libraries (sh, graph, changed,
				-- replace-file.pl) and z-nile/affected.luau are deleted; the board page moved to z-nile/templates (c0524)
				"z-nile/templates/board.html",
				"z-nile/lib/ac.sh",
				"z-nile/lib/fence.sh",
				"z-nile/lib/par.sh",
				"z-nile/lib/git-hooks/reference-transaction",
				"z-nile/lib/git-hooks/pre-push",
				"z-nile/check.sh",
				"z-nile/setup.sh",
				"z-nile/templates/issue/doc.md",
				"z-nile/templates/issue/check.sh",
				"z-nile/templates/raft/doc.md",
				"z-nile/templates/raft/check.sh",
				"z-nile/templates/prompt.md",
				"z-nile/vendor/marked.umd.js",
				"z-nile/projects.toml",
			}
		do
			if not fs.isFile(`{TOP}/{f}`) then -- c0120 override: from the top
				error(`missing: {f}`)
			end
		end
		for _, f in
			{
				"zn",
				"z-nile/check.sh",
				"z-nile/setup.sh",
				"z-nile/lib/git-hooks/pre-push",
			}
		do
			t.expect(executable(f)).toBe(true)
		end
		-- c0524 override: the counter and the map are pinned by their files (the ids module is deleted)
		t.expect(fs.isFile(`{TOP}/{COUNTER}`)).toBe(true)
		t.expect(fs.isFile(`{TOP}/{MAP}`)).toBe(true)
		t.expect(mapParses(fs.readFile(`{TOP}/{MAP}`))).toBe(true) -- c0120 override: from the top
	end)

	it("nothing of the build is left at its old path, and exactly one counter file is live", function()
		for _, gone in
			{
				"tracker/templates",
				"tracker/compaction.txt",
				"scripts/vendor",
				"scripts/lib/fence.sh",
				"scripts/lib/par.sh",
				"scripts/lib/replace-file.pl",
				"scripts/lib/git-hooks",
				"scripts/tracker/main.luau",
				"scripts/tracker/board.html",
			}
		do
			if fs.isFile(`{TOP}/{gone}`) or fs.isDir(`{TOP}/{gone}`) then -- c0120 override: from the top
				error(`still there: {gone}`)
			end
		end
		-- c0524 override: the counter's files are read as text (the ids module is deleted)
		-- c0120 override: the counter files are read from the top
		t.expect(fs.isFile(`{TOP}/{OLD_COUNTER}`)).toBe(true)
		local old = counterParses(fs.readFile(`{TOP}/{OLD_COUNTER}`))
		if fs.isFile(`{TOP}/{COUNTER}`) then
			-- moved on origin: .trackers/next counts, and an engine from before the move refuses on the tombstone
			-- c0120 override: the spec runs from z-nile/, its home: the checkout's files are read from the top
			t.expect(counterParses(fs.readFile(`{TOP}/{COUNTER}`))).toBe(true)
			-- c0524 override: the tombstone is the one that names the move and never parses
			t.expect(old).toBe(false)
			t.expect(has(fs.readFile(`{TOP}/{OLD_COUNTER}`), "moved to .trackers/next")).toBe(true)
		else
			-- not moved yet (this branch, and main until its first publish after landing): tracker/next still counts
			t.expect(old).toBe(true)
		end
	end)

	it("./zn runs the engine from the repository root, passing on the directory it was run from", function()
		local zn = commands("zn")
		t.expect(table.find(zn, 'top="$(cd "$(dirname "$0")" && pwd -P)"') ~= nil).toBe(true)
		-- c0524 override: ./zn is the launcher of the Go zn, which it runs with the checkout's root (the Lune engine it
		-- ran from the root, with ZN_TOP and ZN_CWD, is deleted); the Go zn reads the directory it was run from itself
		t.expect(table.find(zn, 'ZN_LAUNCHER_TOP="$top" exec "$bin" "$@"') ~= nil).toBe(true)
		local usage = process.exec("bash", { "zn" }, { cwd = TOP }) -- c0120 override: at the root
		t.expect(has(usage.stdout, "usage: ./zn <command>")).toBe(true)
		-- run from a folder below the root, it still runs the engine there
		-- c0524 override: from z-nile/go, two folders below the root as z-nile/engine (deleted) was
		local below = process.exec("bash", { "../../zn" }, { cwd = `{TOP}/z-nile/go` }) -- c0120 override: from the top
		t.expect(has(below.stdout, "usage: ./zn <command>")).toBe(true)
	end)

	it("each forwarder is one command that runs the moved file", function()
		local want: { [string]: string } = {
			["scripts/tracker.sh"] = 'exec bash "$(dirname "$0")/../zn" "$@"',
			["scripts/check.sh"] = 'exec bash "$(dirname "$0")/../z-nile/check.sh" "$@"',
			["scripts/setup.sh"] = 'exec bash "$(dirname "$0")/../z-nile/setup.sh" "$@"',
		}
		for path, line in want do
			t.expect(commands(path)).toEqual({ line })
			t.expect(executable(path)).toBe(true)
		end
		local ac = commands("scripts/lib/ac.sh")
		t.expect(#ac).toBe(1)
		t.expect(has(ac[1], 'source "$(dirname "${BASH_SOURCE[0]}")/../../z-nile/lib/ac.sh"')).toBe(true)
		t.expect(has(ac[1], "exit 1")).toBe(true) -- a missing target fails the check.sh
		-- c0524 override: scripts/affected.luau and the z-nile/affected.luau it forwarded to are deleted (`./zn affected`)
	end)

	it("the forwarders give the same output and exit code as the moved files", function()
		local function run(argv: { string }): process.ExecResult
			return process.exec("bash", argv, { cwd = TOP }) -- c0120 override: at the root
		end
		local a, b = run({ "scripts/tracker.sh", "find", "c0114" }), run({ "zn", "find", "c0114" })
		t.expect(a.ok).toBe(true)
		t.expect(a.stdout).toBe(b.stdout)
		local x, y = run({ "scripts/tracker.sh", "find", "c9999" }), run({ "zn", "find", "c9999" })
		t.expect(x.ok).toBe(false)
		t.expect(x.code).toBe(y.code)
		-- c0524 override: the scripts/affected.luau forwarder and its target are deleted, so only tracker.sh is compared
	end)

	-- c0524 override: "every scripts/ module shim returns the moved module itself, so its types and state are shared"
	-- is retired: the scripts/tracker/*.luau and scripts/lib/{sh,graph,changed}.luau shims and the modules they returned
	-- are deleted with the Luau engine

	it("the znile alias names z-nile/", function()
		t.expect(has(fs.readFile(`{TOP}/.luaurc`), '"znile": "./z-nile"')).toBe(true) -- c0120 override: the root's .luaurc
	end)
end)
