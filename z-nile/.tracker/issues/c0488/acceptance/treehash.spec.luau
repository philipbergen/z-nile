--!strict
-- c0488: treehash computes a canonical blast-radius Merkle surface digest using one non-recursive git ls-tree call.
-- Verifies tracker-state invariance, doc/symlink sensitivity, per-project blast-radius scoping (game, arcade, z-nile,
-- cross-project), fail-closed behavior, and zero while/repeat loops (c0193 Rule 9).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local loops = require("@tests/lib/loops")
local process = require("@lune/process")
local projects = require("@znile/engine/projects")
local stack = require("@znile/engine/stack")
local t = require("@tests/lib/t")
local treehash = require("@znile/engine/treehash")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function makeReg(): projects.Registry
	return {
		projects = {
			{ name = "pickman", root = "pickman/.tracker", home = "pickman" },
			{ name = "z-nile", root = "z-nile/.tracker", home = "z-nile" },
			{ name = "arcade", root = "arcade/.tracker", home = "arcade" },
			{ name = "portal", root = "portal/.tracker", home = "portal" },
			{ name = "snake", root = "snake/.tracker", home = "snake" },
		},
		retired = { "tracker" },
	}
end

local base = `{fixture.physical(".") :: string}/.cache/c0488-treehash`
local repo = `{base}/repo`

local function write(path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{repo}/{parent}`)
	end
	fs.writeFile(`{repo}/{path}`, text)
end

local function commit(msg: string): string
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-qm", msg })
	return fixture.git(repo, { "rev-parse", "HEAD" })
end

local function gitAtRepo(args: { string }): (boolean, string)
	local r = fixture.exec(repo, "git", args)
	return r.ok, r.stdout
end

local function hasStr(list: { string }, want: string): boolean
	for _, s in list do
		if s == want then
			return true
		end
	end
	return false
end

return t.spec("c0488 treehash blast-radius surface digest", function(it)
	it("sets up a throwaway multi-project git repository", function()
		if fs.isDir(base) then
			fs.removeDir(base)
		end
		fs.writeDir(repo)
		local init = process.exec("git", { "init", "-q", "-b", "main", repo })
		if not init.ok then
			error(`git init failed: {init.stderr}`)
		end
		fixture.git(repo, { "config", "user.name", "c0488" })
		fixture.git(repo, { "config", "user.email", "c0488@example.invalid" })
		write(".luaurc", "{}\n")
		write("rokit.toml", "[tools]\n")
		write("selene.toml", "std = 'roblox'\n")
		write("stylua.toml", "indent_type = 'Tabs'\n")
		write("zn", "#!/bin/sh\n")
		write("scripts/tracker.sh", "#!/bin/sh\n")
		write("z-nile/check.sh", "#!/bin/sh\n")
		write("z-nile/next", "10\n")
		write("z-nile/watch-passed", "abc\n")
		write("z-nile/compaction.txt", "map\n")
		write("z-nile/.tracker/issues/c0010/c0010.md", "issue\n")
		write("z-nile/.tracker/rafts/R0010/R0010.md", "raft\n")
		write("z-nile/.tracker/tributaries.toml", "a = 1\n")
		write("z-nile/.tracker/model-consent.md", "ok\n")
		write("arcade/src/shared/Lib.luau", "return 1\n")
		write("arcade/.tracker/architecture.md", "arcade arch\n")
		write("arcade/.tracker/issues/f0010/f0010.md", "a\n")
		write("pickman/src/shared/Game.luau", "return 1\n")
		write("pickman/tests/meta/architecture.spec.luau", "return true\n")
		write("pickman/.tracker/architecture.md", "pickman arch\n")
		write("pickman/.tracker/game-design.md", "pickman design\n")
		write("pickman/.tracker/issues/f0020/f0020.md", "p\n")
		write("snake/src/shared/Snake.luau", "return 1\n")
		write("snake/.tracker/architecture.md", "snake arch\n")
		write("portal/src/shared/Portal.luau", "return 1\n")
		write("portal/.tracker/architecture.md", "portal arch\n")
		commit("seed")
	end)

	it("AC1: tracker invariance and doc/symlink sensitivity", function()
		local reg = makeReg()
		local baseSha = fixture.git(repo, { "rev-parse", "HEAD" })
		local hPick0 = treehash.blastRadius(baseSha, "pickman", reg, nil, gitAtRepo)
		local hZn0 = treehash.blastRadius(baseSha, "z-nile", reg, nil, gitAtRepo)
		t.expect(hPick0 ~= nil).toBe(true)
		t.expect(hZn0 ~= nil).toBe(true)

		-- Tracker-only edits (issues, rafts, tributaries, model-consent, next, watch-passed) leave digests identical
		write("pickman/.tracker/issues/f0020/f0020.md", "p edited\n")
		write("pickman/.tracker/rafts/R0099/R0099.md", "new raft\n")
		write("pickman/.tracker/tributaries.toml", "t = 2\n")
		write("z-nile/.tracker/issues/c0010/c0010.md", "z edited\n")
		write("z-nile/.tracker/model-consent.md", "updated consent\n")
		write("z-nile/next", "11\n")
		write("z-nile/watch-passed", "def456\n")
		local trackerSha = commit("tracker only")
		t.expect(treehash.blastRadius(trackerSha, "pickman", reg, nil, gitAtRepo)).toBe(hPick0)
		t.expect(treehash.blastRadius(trackerSha, "z-nile", reg, nil, gitAtRepo)).toBe(hZn0)

		-- architecture.md change invalidates digest (watched by meta/architecture.spec)
		write("pickman/.tracker/architecture.md", "pickman arch v2\n")
		local archSha = commit("pickman architecture")
		t.expect(treehash.blastRadius(archSha, "pickman", reg, nil, gitAtRepo) ~= hPick0).toBe(true)
		t.expect(treehash.blastRadius(archSha, "z-nile", reg, nil, gitAtRepo) ~= hZn0).toBe(true)

		-- game-design.md change invalidates digest
		local hPickArch = treehash.blastRadius(archSha, "pickman", reg, nil, gitAtRepo)
		write("pickman/.tracker/game-design.md", "pickman design v2\n")
		local gdSha = commit("pickman game-design")
		t.expect(treehash.blastRadius(gdSha, "pickman", reg, nil, gitAtRepo) ~= hPickArch).toBe(true)

		-- z-nile/compaction.txt is watched by board.spec and pickman/tests/inputs.tsv -> must invalidate
		local hPickGd = treehash.blastRadius(gdSha, "pickman", reg, nil, gitAtRepo)
		write("z-nile/compaction.txt", "map v2\n")
		local compSha = commit("compaction")
		t.expect(treehash.blastRadius(compSha, "pickman", reg, nil, gitAtRepo) ~= hPickGd).toBe(true)

		-- Non-regular mode (symlink 120000) under .tracker/ or at z-nile/next is never skipped (fail-closed)
		local roots = projects.roots(reg)
		t.expect(treehash.isTrackerEntry({
			mode = "100644",
			kind = "blob",
			sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			name = "z-nile/next",
		}, roots)).toBe(true)
		t.expect(treehash.isTrackerEntry({
			mode = "120000",
			kind = "blob",
			sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			name = "z-nile/next",
		}, roots)).toBe(false)
		t.expect(treehash.isTrackerEntry({
			mode = "120000",
			kind = "blob",
			sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			name = "pickman/.tracker/tributaries.toml",
		}, roots)).toBe(false)
		t.expect(treehash.isTrackerEntry({
			mode = "100644",
			kind = "blob",
			sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			name = "pickman/.tracker/.gitattributes",
		}, roots)).toBe(false)
	end)

	it("AC2: project blast-radius scoping (game, arcade, z-nile, cross-project, fail-closed)", function()
		local reg = makeReg()
		local sha0 = fixture.git(repo, { "rev-parse", "HEAD" })
		local hPick0 = treehash.blastRadius(sha0, "pickman", reg, nil, gitAtRepo)
		local hSnake0 = treehash.blastRadius(sha0, "snake", reg, nil, gitAtRepo)
		local hArcade0 = treehash.blastRadius(sha0, "arcade", reg, nil, gitAtRepo)
		local hZn0 = treehash.blastRadius(sha0, "z-nile", reg, nil, gitAtRepo)

		-- Unrelated game (snake) code change: invalidates snake, arcade (downstream dependent!), z-nile (whole repo),
		-- but leaves pickman UNCHANGED
		write("snake/src/shared/Snake.luau", "return 2\n")
		local shaSnake = commit("snake code")
		t.expect(treehash.blastRadius(shaSnake, "pickman", reg, nil, gitAtRepo)).toBe(hPick0)
		t.expect(treehash.blastRadius(shaSnake, "snake", reg, nil, gitAtRepo) ~= hSnake0).toBe(true)
		t.expect(treehash.blastRadius(shaSnake, "arcade", reg, nil, gitAtRepo) ~= hArcade0).toBe(true)
		t.expect(treehash.blastRadius(shaSnake, "z-nile", reg, nil, gitAtRepo) ~= hZn0).toBe(true)

		-- Cross-project pickman raft whose extraProjects includes snake MUST invalidate on snake change
		local hCross0 = treehash.blastRadius(sha0, "pickman", reg, { "pickman", "snake" }, gitAtRepo)
		local hCross1 = treehash.blastRadius(shaSnake, "pickman", reg, { "pickman", "snake" }, gitAtRepo)
		t.expect(hCross0 ~= hCross1).toBe(true)

		-- pickman/tests/meta/architecture.spec.luau is required by snake's meta spec -> must invalidate snake!
		local hSnake1 = treehash.blastRadius(shaSnake, "snake", reg, nil, gitAtRepo)
		write("pickman/tests/meta/architecture.spec.luau", "return 'v2'\n")
		local shaPickMeta = commit("pickman meta spec")
		t.expect(treehash.blastRadius(shaPickMeta, "snake", reg, nil, gitAtRepo) ~= hSnake1).toBe(true)

		-- arcade code change invalidates every game
		local hPick1 = treehash.blastRadius(shaPickMeta, "pickman", reg, nil, gitAtRepo)
		local hSnake2 = treehash.blastRadius(shaPickMeta, "snake", reg, nil, gitAtRepo)
		write("arcade/src/shared/Lib.luau", "return 2\n")
		local shaArcade = commit("arcade lib")
		t.expect(treehash.blastRadius(shaArcade, "pickman", reg, nil, gitAtRepo) ~= hPick1).toBe(true)
		t.expect(treehash.blastRadius(shaArcade, "snake", reg, nil, gitAtRepo) ~= hSnake2).toBe(true)

		-- Shared root pin (zn) invalidates every project
		local hPick2 = treehash.blastRadius(shaArcade, "pickman", reg, nil, gitAtRepo)
		write("zn", "#!/bin/sh\n# v2\n")
		local shaZn = commit("zn pin")
		t.expect(treehash.blastRadius(shaZn, "pickman", reg, nil, gitAtRepo) ~= hPick2).toBe(true)

		-- blastPaths checks: arcade includes downstream portal; unknown project or "ALL" uses "."
		local arcadePaths = treehash.blastPaths("arcade", reg)
		t.expect(hasStr(arcadePaths, "portal/")).toBe(true)
		t.expect(hasStr(arcadePaths, "snake/")).toBe(true)
		local unknownPaths = treehash.blastPaths("unknown-proj", reg)
		t.expect(hasStr(unknownPaths, ".")).toBe(true)
		local allPaths = treehash.blastPaths("pickman", reg, "ALL")
		t.expect(hasStr(allPaths, ".")).toBe(true)

		-- Fail-closed: empty rev, git error, or empty entries return nil
		t.expect(treehash.blastRadius("", "pickman", reg, nil, gitAtRepo)).toBe(nil)
		t.expect(
			treehash.blastRadius("0000000000000000000000000000000000000000", "pickman", reg, nil, gitAtRepo)
		)
			.toBe(nil)
		t.expect(treehash.blastRadius(shaZn, "pickman", reg, nil, function()
			return false, ""
		end)).toBe(nil)
		t.expect(treehash.digest({}, projects.roots(reg))).toBe(nil)

		-- Pure doneNeedsBase decision (fail-closed on nil surface when main moved)
		t.expect(stack.doneNeedsBase("aaa", "aaa", "s1", "s1")).toBe(false)
		t.expect(stack.doneNeedsBase("aaa", "bbb", "s1", "s1")).toBe(false)
		t.expect(stack.doneNeedsBase("aaa", "bbb", "s1", "s2")).toBe(true)
		t.expect(stack.doneNeedsBase("aaa", "bbb", nil, "s1")).toBe(true)
		t.expect(stack.doneNeedsBase("aaa", "bbb", "s1", nil)).toBe(true)
	end)

	it("AC2: zero while/repeat loops in treehash.luau (c0193 Rule 9)", function()
		local text = fs.readFile(`{TOP}/z-nile/engine/treehash.luau`)
		local stripped = string.gsub(text, "%-%-[^\n]*", "")
		t.expect(string.find(stripped, "%f[%w_]while%f[^%w_]") == nil).toBe(true)
		t.expect(string.find(stripped, "%f[%w_]repeat%f[^%w_]") == nil).toBe(true)
		t.expect(table.concat(loops.problems("z-nile/engine/treehash.luau", text, nil, {}), "\n")).toBe("")
	end)

	it("cleans up", function()
		if fs.isDir(base) then
			fs.removeDir(base)
		end
	end)
end)
