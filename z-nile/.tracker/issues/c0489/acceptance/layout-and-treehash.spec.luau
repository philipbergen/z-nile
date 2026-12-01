--!strict
-- c0489 behavioral acceptance specs (AC1, AC2, AC3, AC8).
-- Requires only @tests/lib/* and @lune/* (c0460); verifies through CLI invocations, git tree hashes, and disk layout.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local EXPECTED_PROJECTS = { "pickman", "z-nile", "arcade", "portal", "snake", "invaders", "asteroids" }
local EXPECTED_ARCH_HOMES = { "pickman", "arcade", "portal", "snake", "invaders", "asteroids" }
local EXPECTED_DESIGN_HOMES = { "pickman", "portal", "snake", "invaders", "asteroids" }

local function trim(s: string): string
	return (string.gsub(s, "^%s*(.-)%s*$", "%1"))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function gitOut(cwd: string, args: { string }): (boolean, string)
	local r = process.exec("git", args, { cwd = cwd })
	return r.ok, trim(r.stdout)
end

local function zn(cwd: string, args: { string }): process.ExecResult
	local full: { string } = { "zn" }
	for _, a in args do
		table.insert(full, a)
	end
	return process.exec("bash", full, { cwd = cwd })
end

return t.spec("unified .trackers/ layout, treehash invariance, and lazy cutover", function(it)
	it(
		"AC1: real repository uses .trackers/<project>/ roots, retired <project>/.tracker, and home docs",
		function()
			local raw = fs.readFile(`{TOP}/z-nile/projects.toml`)
			local doc = serde.decode("toml", raw) :: { [string]: any }
			local list = doc.project :: { { name: string, root: string } }
			local byName: { [string]: string } = {}
			for _, p in list do
				byName[p.name] = p.root
				t.expect(p.root).toBe(`.trackers/{p.name}`)
			end
			for _, name in EXPECTED_PROJECTS do
				t.expect(byName[name]).toBe(`.trackers/{name}`)
			end
			local retired = doc.retired :: { string }
			t.expect(table.find(retired, "tracker") ~= nil).toBe(true)
			for _, name in EXPECTED_PROJECTS do
				t.expect(table.find(retired, `{name}/.tracker`) ~= nil).toBe(true)
				local ok, ls = gitOut(TOP, { "ls-files", "--", `{name}/.tracker` })
				t.expect(ok).toBe(true)
				t.expect(ls).toBe("")
			end
			-- Compaction map moved to .trackers/compaction.txt
			t.expect(fs.isFile(`{TOP}/.trackers/compaction.txt`)).toBe(true)
			t.expect(fs.isFile(`{TOP}/z-nile/compaction.txt`)).toBe(false)
			-- Docs live in project homes, not under .tracker/
			for _, home in EXPECTED_ARCH_HOMES do
				t.expect(fs.isFile(`{TOP}/{home}/architecture.md`)).toBe(true)
				t.expect(fs.isFile(`{TOP}/{home}/.tracker/architecture.md`)).toBe(false)
			end
			for _, home in EXPECTED_DESIGN_HOMES do
				t.expect(fs.isFile(`{TOP}/{home}/game-design.md`)).toBe(true)
				t.expect(fs.isFile(`{TOP}/{home}/.tracker/game-design.md`)).toBe(false)
			end
			-- .gitignore and deploy.yml updated for .trackers/
			local gitignore = fs.readFile(`{TOP}/.gitignore`)
			t.expect(has(gitignore, "/.trackers/*/rafts/active/*/prompt.md")).toBe(true)
			local deploy = fs.readFile(`{TOP}/.github/workflows/deploy.yml`)
			t.expect(has(deploy, ".trackers/pickman/**")).toBe(true)
			t.expect(has(deploy, ".trackers/next")).toBe(true)
			-- Audit clean of old-root and misplaced-spec
			local aud = zn(TOP, { "audit" })
			t.expect(aud.ok).toBe(true)
			t.expect(has(aud.stdout, "old-root")).toBe(false)
			t.expect(has(aud.stdout, "misplaced-spec")).toBe(false)
		end
	)

	it("AC2: git rev-parse REV:<project> is invariant to tracker writes and changes on home docs", function()
		local f = trackerfix.new("c0489-treehash-rev", {
			["z-nile/projects.toml"] = 'retired = ["tracker", "pickman/.tracker", "z-nile/.tracker"]\n\n'
				.. '[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
				.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n',
			[".trackers/next"] = "issue 10 seed\nraft 10 seed\n",
			[".trackers/pickman/issues/done/.gitkeep"] = "",
			[".trackers/pickman/rafts/done/.gitkeep"] = "",
			[".trackers/z-nile/issues/done/.gitkeep"] = "",
			[".trackers/z-nile/rafts/done/.gitkeep"] = "",
			["pickman/architecture.md"] = "# Pickman Architecture\n",
			["pickman/game-design.md"] = "# Pickman Design\n",
			["pickman/src/A.luau"] = "--!strict\nreturn 1\n",
		})
		local ok1, pickBefore = gitOut(f.main, { "rev-parse", "origin/main:pickman" })
		local ok2, znBefore = gitOut(f.main, { "rev-parse", "origin/main:z-nile" })
		t.expect(ok1 and ok2).toBe(true)
		-- Tracker writes under .trackers/ must leave REV:pickman and REV:z-nile unchanged
		local cap =
			trackerfix.tr(f, f.main, { "new", "issue", "c", "pure-tracker-write", "--project", "pickman" })
		t.expect(cap.ok).toBe(true)
		local ok3, pickAfter = gitOut(f.main, { "rev-parse", "origin/main:pickman" })
		local ok4, znAfter = gitOut(f.main, { "rev-parse", "origin/main:z-nile" })
		t.expect(ok3 and ok4).toBe(true)
		t.expect(pickAfter).toBe(pickBefore)
		t.expect(znAfter).toBe(znBefore)
		-- Editing pickman/architecture.md or pickman/game-design.md MUST change REV:pickman
		trackerfix.elsewhere(
			f,
			{ ["pickman/architecture.md"] = "# Pickman Architecture v2\n" },
			"arch change"
		)
		local ok5, pickArch = gitOut(f.main, { "rev-parse", "origin/main:pickman" })
		t.expect(ok5).toBe(true)
		t.expect(pickArch ~= pickBefore).toBe(true)
		trackerfix.elsewhere(f, { ["pickman/game-design.md"] = "# Pickman Design v2\n" }, "design change")
		local ok6, pickDesign = gitOut(f.main, { "rev-parse", "origin/main:pickman" })
		t.expect(ok6).toBe(true)
		t.expect(pickDesign ~= pickArch).toBe(true)
	end)

	it("AC3: lazy counter and watch-passed cutover migrate cleanly on first publish", function()
		local f = trackerfix.new("c0489-lazy-counter", {
			["z-nile/projects.toml"] = 'retired = ["tracker", "pickman/.tracker", "z-nile/.tracker"]\n\n'
				.. '[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
				.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n',
			["z-nile/next"] = "issue 42 legacy\nraft 12 legacy\n",
			[".trackers/pickman/issues/done/.gitkeep"] = "",
			[".trackers/pickman/rafts/done/.gitkeep"] = "",
			[".trackers/z-nile/issues/done/.gitkeep"] = "",
			[".trackers/z-nile/rafts/done/.gitkeep"] = "",
			["pickman/architecture.md"] = "# Pickman Architecture\n",
		})
		-- Remove .trackers/next if seeded by helper so we start in the exact post-merge pre-cutover state
		if fs.isFile(`{f.main}/.trackers/next`) then
			fixture.git(f.main, { "rm", "-q", ".trackers/next" })
			fixture.git(f.main, { "commit", "-q", "-m", "drop new counter before cutover" })
			fixture.git(f.main, { "push", "-q", "origin", "main" })
		end
		-- First publish migrates z-nile/next -> .trackers/next and writes tombstone to z-nile/next
		local cap =
			trackerfix.tr(f, f.main, { "new", "issue", "c", "first-after-cutover", "--project", "pickman" })
		t.expect(cap.ok).toBe(true)
		local okNew, newNext = gitOut(f.main, { "show", "origin/main:.trackers/next" })
		local okOld, oldNext = gitOut(f.main, { "show", "origin/main:z-nile/next" })
		t.expect(okNew and okOld).toBe(true)
		t.expect(has(newNext, "issue 43 ")).toBe(true)
		t.expect(has(oldNext, "moved to .trackers/next")).toBe(true)
		-- Audit accepts migrated tree cleanly
		local aud = trackerfix.tr(f, f.main, { "audit" })
		t.expect(aud.ok).toBe(true)
		t.expect(has(aud.stdout, "old-counter")).toBe(false)
		-- Audit refuses if both .trackers/next and z-nile/next parse as counters
		trackerfix.elsewhere(f, { ["z-nile/next"] = "issue 99 bad\nraft 99 bad\n" }, "both counters parse")
		local badAud = trackerfix.tr(f, f.main, { "audit" })
		t.expect(badAud.ok).toBe(false)
		t.expect(has(badAud.stdout .. badAud.stderr, "old-counter")).toBe(true)
		-- watchcmd writes .trackers/watch-passed and falls back to reading z-nile/watch-passed
		local watchCmd = fs.readFile(`{TOP}/z-nile/engine/watchcmd.luau`)
		t.expect(has(watchCmd, '".trackers/watch-passed"')).toBe(true)
		t.expect(has(watchCmd, '"z-nile/watch-passed"')).toBe(true)
	end)

	it("AC8: CLI commands, roots reader, and affected selector work under .trackers/<project>/", function()
		local rRoots = process.exec("lune", { "run", "z-nile/roots", "--", "--projects" }, { cwd = TOP })
		t.expect(rRoots.ok).toBe(true)
		t.expect(has(rRoots.stdout, "pickman\tpickman\t.trackers/pickman")).toBe(true)
		t.expect(has(rRoots.stdout, "z-nile\tz-nile\t.trackers/z-nile")).toBe(true)
		-- affected maps .trackers/pickman/... to static project pickman without selecting specs
		local rAff = process.exec(
			"lune",
			{ "run", "z-nile/affected", "--", "--projects", ".trackers/pickman/issues/c0001/c0001.md" },
			{ cwd = TOP }
		)
		t.expect(rAff.ok).toBe(true)
		t.expect(trim(rAff.stdout)).toBe("pickman")
		local rSpecs = process.exec(
			"lune",
			{ "run", "z-nile/affected", "--", ".trackers/pickman/issues/c0001/c0001.md" },
			{ cwd = TOP }
		)
		t.expect(rSpecs.ok).toBe(true)
		t.expect(trim(rSpecs.stdout)).toBe("")
	end)
end)
