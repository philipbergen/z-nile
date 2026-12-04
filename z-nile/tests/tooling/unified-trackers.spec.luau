--!strict
-- Pure unit tests for c0489 unified .trackers/ behavioural rules:
-- projects reserved names & folderOf/inDir, home .luaurc parity, publish splitRoot/cutover,
-- trackerstate under/judge/CONFIG, treehash touchesUnowned/blastPaths, watch isSource/forSuite,
-- and select staticProjects/--own-acceptance.
local audit = require("@znile/engine/audit")
local compact = require("@znile/engine/compact")
local dispatcher = require("@znile/engine/dispatcher")
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local home = require("@tests/lib/home")
local ids = require("@znile/engine/ids")
local light = require("@znile/engine/light")
local mutants = require("@znile/engine/mutants")
local process = require("@lune/process")
local projects = require("@znile/engine/projects")
local publish = require("@znile/engine/publish")
local sel = require("@znile/lib/select")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")
local trackerstate = require("@znile/engine/trackerstate")
local treehash = require("@znile/engine/treehash")
local watch = require("@znile/lib/watch")

local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HERE}/.cache/c0489-home-luaurc`
local REQ = "req" .. "uire"

local function entry(
	status: string,
	path: string,
	oldMode: string?,
	newMode: string?,
	oldBlob: string?,
	newBlob: string?
): trackerstate.Entry
	return {
		oldMode = oldMode or (if status == "A" then "000000" else "100644"),
		newMode = newMode or (if status == "D" then "000000" else "100644"),
		oldBlob = oldBlob or (if status == "A" then "0" else "a1"),
		newBlob = newBlob or (if status == "D" then "0" else "b2"),
		status = status,
		path = path,
	}
end

local function makeReg(): projects.Registry
	return {
		projects = {
			{ name = "pickman", root = ".trackers/pickman", home = "pickman" },
			{ name = "z-nile", root = ".trackers/z-nile", home = "z-nile" },
			{ name = "snake", root = ".trackers/snake", home = "snake" },
		},
		retired = { "tracker", "pickman/.tracker", "z-nile/.tracker", "snake/.tracker" },
	}
end

local function put(rel: string, text: string)
	local path = `{BASE}/{rel}`
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end

return t.spec("c0489 unified .trackers/ pure behavioural rules", function(it)
	it(
		"projects.shapeOk and projects.parse accept three shapes and reject reserved names under .trackers/",
		function()
			t.expect(projects.shapeOk(".trackers/pickman")).toBe(true)
			t.expect(projects.shapeOk("pickman/.tracker")).toBe(true)
			t.expect(projects.shapeOk("tracker")).toBe(true)
			t.expect(projects.shapeOk(".trackers/next")).toBe(false)
			t.expect(projects.shapeOk(".trackers/watch-passed")).toBe(false)

			local reg, err = projects.parse(
				'retired = ["tracker", "pickman/.tracker"]\n\n[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n'
			)
			t.expect(err).toBe(nil)
			t.expect(reg ~= nil and (reg :: projects.Registry).projects[1].home == "pickman").toBe(true)

			local badNext, errNext = projects.parse('[[project]]\nname = "next"\nroot = ".trackers/next"\n')
			t.expect(badNext).toBe(nil)
			t.expect(errNext ~= nil and string.find(errNext :: string, "reserved", 1, true) ~= nil).toBe(true)

			local badWp, errWp =
				projects.parse('[[project]]\nname = "watch-passed"\nroot = ".trackers/watch-passed"\n')
			t.expect(badWp).toBe(nil)
			t.expect(errWp ~= nil and string.find(errWp :: string, "reserved", 1, true) ~= nil).toBe(true)
		end
	)

	it("projects.folderOf and projects.inDir resolve both <home> and .trackers/<name>", function()
		t.expect(projects.folderOf(".trackers/pickman")).toBe("pickman")
		t.expect(projects.folderOf("pickman/.tracker")).toBe("pickman")
		t.expect(projects.folderOf("tracker")).toBe(nil)

		local reg = makeReg()
		local fromHome = projects.inDir(reg, "pickman/src")
		t.expect(fromHome ~= nil and (fromHome :: projects.Project).name == "pickman").toBe(true)
		local fromRoot = projects.inDir(reg, ".trackers/pickman/issues/c0001")
		t.expect(fromRoot ~= nil and (fromRoot :: projects.Project).name == "pickman").toBe(true)
		t.expect(projects.inDir(reg, "")).toBe(nil)
	end)

	it(
		"home.problems checks .trackers/<name>/.luaurc presence, alias target parity, and extra aliases",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			put("stylua.toml", 'indent_type = "Tabs"\n')
			put("selene.toml", 'std = "roblox"\n')
			put(
				"demo/.luaurc",
				'{"languageMode":"strict","aliases":{"logic":"./src/shared/Logic","znile":"../z-nile"}}\n'
			)
			put("demo/architecture.md", "# demo\n\n```deps\n# ok\n```\n")
			local reg, err = projects.parse('[[project]]\nname = "demo"\nroot = ".trackers/demo"\n')
			t.expect(err).toBe(nil)

			local missing = table.concat(home.problems(BASE, reg :: projects.Registry, "demo"), "\n")
			t.expect(string.find(missing, "missing .trackers/demo/.luaurc", 1, true) ~= nil).toBe(true)

			put(
				".trackers/demo/.luaurc",
				'{"languageMode":"strict","aliases":{"logic":"../../demo/wrong","znile":"../../z-nile","extra":"../../z-nile"}}\n'
			)
			local mismatch = table.concat(home.problems(BASE, reg :: projects.Registry, "demo"), "\n")
			t.expect(string.find(mismatch, "alias logic resolves to", 1, true) ~= nil).toBe(true)
			t.expect(string.find(mismatch, "extra alias extra", 1, true) ~= nil).toBe(true)

			put(
				".trackers/demo/.luaurc",
				'{"languageMode":"strict","aliases":{"logic":"../../demo/src/shared/Logic","znile":"../../z-nile"}}\n'
			)
			local ok = table.concat(home.problems(BASE, reg :: projects.Registry, "demo"), "\n")
			t.expect((string.find(ok, ".trackers/demo/.luaurc", 1, true))).toBe(nil)
			fs.removeDir(BASE)
		end
	)

	it(
		"publish.itemPath, publish.counterOf, and publish.allowed enforce .trackers/ and lazy counter cutover",
		function()
			local id, rel, root = publish.itemPath(".trackers/pickman/issues/active/c0010/c0010.md")
			t.expect(id).toBe("c0010")
			t.expect(rel).toBe("c0010.md")
			t.expect(root).toBe(".trackers/pickman")

			local cNew, migNew = publish.counterOf(false, "issue 10 seed\nraft 10 seed\n")
			t.expect(cNew).toBe(".trackers/next")
			t.expect(migNew).toBe(true)

			local cDone, migDone = publish.counterOf(true, ids.TOMBSTONE)
			t.expect(cDone).toBe(".trackers/next")
			t.expect(migDone).toBe(false)

			local roots = { ".trackers/pickman", ".trackers/z-nile" }
			t.expect(publish.allowed(".trackers/next", roots)).toBe(true)
			t.expect(publish.allowed("z-nile/next", roots)).toBe(false)
			t.expect(publish.allowed("tracker/next", roots)).toBe(false)
		end
	)

	it(
		"trackerstate.under and trackerstate.judge enforce watch-passed exclusion, CONFIG, and atomic z-nile/next cutover",
		function()
			local roots = { ".trackers/pickman", ".trackers/z-nile" }
			t.expect(trackerstate.under(".trackers/next", roots)).toBe(true)
			t.expect(trackerstate.under(".trackers/watch-passed", roots)).toBe(false)
			t.expect(trackerstate.under("z-nile/watch-passed", roots)).toBe(false)

			-- CONFIG blocks .luaurc and .config.luau inside tracker roots
			t.expect(trackerstate.judge({ entry("M", ".trackers/pickman/.luaurc") }, roots) ~= nil).toBe(true)
			t.expect(trackerstate.judge({ entry("A", ".trackers/pickman/.config.luau") }, roots) ~= nil)
				.toBe(true)

			-- Pre-cutover update to z-nile/next when .trackers/next is absent in base and result
			t.expect(trackerstate.judge({ entry("M", "z-nile/next") }, roots, { base = {}, result = {} }))
				.toBe(nil)

			-- Atomic cutover commit: .trackers/next added, z-nile/next written with exact ids.TOMBSTONE
			t.expect(trackerstate.judge(
				{
					entry("A", ".trackers/next", nil, nil, "0", "newblob"),
					entry("M", "z-nile/next", nil, nil, "old", "tomb"),
				},
				roots,
				{
					base = {},
					result = { [".trackers/next"] = "newblob", ["z-nile/next"] = "tomb" },
					read = function(blob: string): string?
						return if blob == "tomb" then ids.TOMBSTONE else nil
					end,
				}
			)).toBe(nil)

			-- Non-tombstone edit during cutover is refused
			t.expect(trackerstate.judge(
				{
					entry("A", ".trackers/next", nil, nil, "0", "newblob"),
					entry("M", "z-nile/next", nil, nil, "old", "bad"),
				},
				roots,
				{
					base = {},
					result = { [".trackers/next"] = "newblob", ["z-nile/next"] = "bad" },
					read = function(_blob: string): string?
						return "issue 99 forged\n"
					end,
				}
			) ~= nil).toBe(true)

			-- Deleting z-nile/next or editing it post-cutover is refused
			t.expect(
				trackerstate.judge({ entry("D", "z-nile/next") }, roots, { base = {}, result = {} }) ~= nil
			)
				.toBe(true)
			t.expect(
				trackerstate.judge(
					{ entry("M", "z-nile/next") },
					roots,
					{ base = { [".trackers/next"] = "live" }, result = {} }
				) ~= nil
			).toBe(true)
		end
	)

	it(
		"treehash.touchesUnowned, isTrackerEntry, and blastPaths handle .trackers/ and legacy shapes",
		function()
			local reg = makeReg()
			t.expect(treehash.touchesUnowned({ ".trackers/pickman/issues/c0001/c0001.md" }, reg)).toBe(false)
			t.expect(treehash.touchesUnowned({ "AGENTS.md" }, reg)).toBe(true)

			local roots = { ".trackers/pickman", ".trackers/z-nile", ".trackers/snake" }
			t.expect(
				treehash.isTrackerEntry(
					{ mode = "100644", kind = "blob", sha = "a", name = ".trackers/next" },
					roots
				)
			).toBe(true)
			t.expect(
				treehash.isTrackerEntry(
					{ mode = "100644", kind = "blob", sha = "a", name = ".trackers/watch-passed" },
					roots
				)
			).toBe(true)
			t.expect(
				treehash.isTrackerEntry(
					{ mode = "120000", kind = "blob", sha = "a", name = ".trackers/next" },
					roots
				)
			).toBe(false)
			t.expect(
				treehash.isTrackerEntry(
					{ mode = "100644", kind = "blob", sha = "a", name = ".trackers/compaction.txt" },
					roots
				)
			).toBe(false)
			t.expect(
				treehash.isTrackerEntry(
					{ mode = "100644", kind = "blob", sha = "a", name = ".trackers/pickman/.luaurc" },
					roots
				)
			).toBe(false)

			local scoped = treehash.blastPaths("snake", reg)
			t.expect(table.find(scoped, "snake") ~= nil).toBe(true)
			t.expect(table.find(scoped, "snake/") == nil).toBe(true)
			t.expect(table.find(scoped, "z-nile/") ~= nil).toBe(true)
			t.expect(table.find(scoped, ".trackers/") ~= nil).toBe(true)
			t.expect(table.find(scoped, ".trackers/pickman/") ~= nil).toBe(true)
			t.expect(table.find(scoped, ".trackers/snake/") ~= nil).toBe(true)
			t.expect(table.find(scoped, ".trackers/z-nile/") ~= nil).toBe(true)

			local legacyReg: projects.Registry = {
				projects = {
					{ name = "snake", root = "snake/.tracker", home = "snake" },
					{ name = "z-nile", root = "z-nile/.tracker", home = "z-nile" },
				},
				retired = { "tracker" },
			}
			local legScoped = treehash.blastPaths("snake", legacyReg)
			t.expect(table.find(legScoped, "snake/") ~= nil).toBe(true)
			t.expect(table.find(legScoped, "snake/.tracker/") ~= nil).toBe(true)
			t.expect(table.find(legScoped, ".trackers/") == nil).toBe(true)
		end
	)

	it("watch.isSource and watch.forSuite classify .trackers/ paths and tooling specs", function()
		t.expect(watch.isSource(".trackers/pickman/issues/c0001/c0001.md")).toBe(false)
		t.expect(watch.isSource(".trackers/next")).toBe(false)
		t.expect(watch.isSource(".trackers/watch-passed")).toBe(false)
		t.expect(watch.isSource(".trackers/compaction.txt")).toBe(false)
		t.expect(watch.isSource("pickman/src/A.luau")).toBe(true)

		local mixed = { "pickman/src/A.luau", "z-nile/lib/watch.luau", "zn" }
		t.expect(watch.forSuite(".trackers/z-nile/issues/c0489/acceptance/a.spec.luau", mixed)).toEqual({
			"z-nile/lib/watch.luau",
			"zn",
		})
		t.expect(watch.forSuite(".trackers/pickman/issues/c0001/acceptance/a.spec.luau", mixed)).toEqual({
			"pickman/src/A.luau",
		})
	end)

	it(
		"select.staticProjects and select.affected handle .trackers/<project>/ and --own-acceptance",
		function()
			local rules = sel.rules(makeReg())
			t.expect(sel.staticProjects(rules, { ".trackers/pickman/issues/c0001/c0001.md" }))
				.toEqual({ "pickman" })
			t.expect(sel.forces(rules, ".trackers/pickman/issues/c0001/c0001.md")).toBe(nil)

			local ctx: sel.Context = {
				rules = rules,
				graph = { files = {}, deps = {}, unresolved = {}, dynamic = {} },
				inputs = {},
				places = {},
				watches = {},
				own = { ".trackers/pickman/issues/c0010/acceptance/probe.spec.luau" },
			}
			t.expect(sel.affected(ctx, { "pickman/src/A.luau" }, "pickman")).toEqual({
				"../.trackers/pickman/issues/c0010/acceptance/probe.spec.luau",
			})
		end
	)

	it(
		"tests/run physical .trackers/ path rewrite, specs.luau results.txt normalization, and dispatcher.backstop pre-cutover export",
		function()
			local miniSpec = "--!strict\n"
				.. `local t = {REQ}("@tests/lib/t")\n`
				.. 'return t.spec("mini", function(it)\n'
				.. '\tit("passes", function()\n'
				.. "\t\tt.expect(1).toBe(1)\n"
				.. "\tend)\n"
				.. "end)\n"
			local f = trackerfix.new("c0489-run-specs", {
				["z-nile/projects.toml"] = 'retired = ["tracker", "z-nile/.tracker"]\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n',
				["z-nile/next"] = "issue 20 pre\nraft 10 pre\n",
				[".trackers/z-nile/issues/c0010/acceptance/mini.spec.luau"] = miniSpec,
				[".trackers/z-nile/issues/done/.gitkeep"] = "",
				[".trackers/z-nile/rafts/done/.gitkeep"] = "",
			})
			if fs.isFile(`{f.main}/.trackers/next`) then
				fixture.git(f.main, { "rm", "-q", ".trackers/next" })
				fixture.git(f.main, { "commit", "-qm", "drop new counter for pre-cutover test" })
				fixture.git(f.main, { "push", "-q", "origin", "main" })
			end

			-- Copy the runner and its lib into the fixture (engine.STATE skips z-nile/tests)
			fs.writeDir(`{f.main}/z-nile/tests`)
			t.expect(
				process.exec("cp", { `{engine.TOP}/z-nile/tests/run.luau`, `{f.main}/z-nile/tests/run.luau` }).ok
			).toBe(true)
			t.expect(
				process.exec("cp", { "-R", `{engine.TOP}/z-nile/tests/lib`, `{f.main}/z-nile/tests/lib` }).ok
			)
				.toBe(true)

			-- 1. tests/run.luau rewrites physical <ROOT>/.trackers/... path when invoked from z-nile/
			local physSpec = `{f.main}/.trackers/z-nile/issues/c0010/acceptance/mini.spec.luau`
			local runRes = process.exec(
				"lune",
				{ "run", "tests/run", "--", physSpec },
				{ cwd = `{f.main}/z-nile`, env = { PICKMAN_JOBS = "1" } }
			)
			t.expect(runRes.ok).toBe(true)
			t.expect(string.find(runRes.stdout, "1 passed, 0 failed", 1, true) ~= nil).toBe(true)

			-- 2. z-nile/specs.luau normalizes ../.trackers/... to .trackers/... in results.txt
			local outFile = `{f.base}/results.txt`
			local specRes = process.exec("lune", {
				"run",
				"z-nile/specs",
				"--",
				"run",
				"--project",
				"z-nile",
				"--out",
				outFile,
				"--",
				"../.trackers/z-nile/issues/c0010/acceptance/mini.spec.luau",
			}, { cwd = f.main, env = { PICKMAN_JOBS = "1" } })
			t.expect(specRes.ok).toBe(true)
			local recorded = fs.readFile(outFile)
			t.expect(
				string.find(recorded, ".trackers/z-nile/issues/c0010/acceptance/mini.spec.luau", 1, true)
					~= nil
			)
				.toBe(true)
			t.expect((string.find(recorded, "..", 1, true))).toBe(nil)

			-- 3. dispatcher.backstop exports z-nile/next alongside .trackers/next so dual-counter PRs are refused with old-counter
			fixture.git(f.main, { "checkout", "-q", "-b", "pre-cutover-pr" })
			fs.writeFile(`{f.main}/.trackers/next`, "issue 21 forged\nraft 11 forged\n")
			fixture.git(f.main, { "add", ".trackers/next" })
			fixture.git(f.main, { "commit", "-qm", "add second counter without tombstoning z-nile/next" })
			local mainSha = fixture.git(f.main, { "rev-parse", "origin/main" })
			local prSha = fixture.git(f.main, { "rev-parse", "HEAD" })
			local backstopErr = dispatcher.backstop(
				{
					mainRoot = function()
						return f.main
					end,
				} :: any,
				1,
				mainSha,
				prSha,
				{ ".trackers/z-nile" },
				{}
			)
			t.expect(backstopErr ~= nil and string.find(backstopErr :: string, "old-counter", 1, true) ~= nil)
				.toBe(true)
		end
	)

	it(
		"mutants.owed, light.judgeDiff, audit.leftovers, compact.apply home docs, and tracker/next fallback handle .trackers/",
		function()
			-- mutants.owed exempts .trackers/ bookkeeping (including non-.md files like check.sh) while requiring mutants for source files
			t.expect(mutants.owed({ ".trackers/pickman/issues/c0010/check.sh" })).toBe(false)
			t.expect(mutants.owed({ "z-nile/engine/projects.luau" })).toBe(true)

			-- light.judgeDiff exempts leading .trackers/ paths from line count and promoted-spec refusal,
			-- while still refusing .trackers/<p>/.models.toml
			local nTrack, whyTrack =
				light.judgeDiff("100\t0\t.trackers/pickman/issues/c0010/tests/acceptance/x.spec.luau\n")
			t.expect(nTrack).toBe(0)
			t.expect(whyTrack).toBe(nil)
			local _, whyModels = light.judgeDiff("1\t0\t.trackers/pickman/.models.toml\n")
			t.expect(whyModels ~= nil and string.find(whyModels :: string, ".models.toml", 1, true) ~= nil)
				.toBe(true)

			-- trackerstate.judge accepts two-hop legacy tracker/next pre-cutover and atomic tombstone cutover
			local roots = { ".trackers/pickman", ".trackers/z-nile" }
			t.expect(trackerstate.judge({ entry("M", "tracker/next") }, roots, { base = {}, result = {} }))
				.toBe(nil)
			t.expect(trackerstate.judge(
				{
					entry("A", ".trackers/next", nil, nil, "0", "newblob"),
					entry("M", "tracker/next", nil, nil, "old", "tomb"),
				},
				roots,
				{
					base = {},
					result = { [".trackers/next"] = "newblob", ["tracker/next"] = "tomb" },
					read = function(blob: string): string?
						return if blob == "tomb" then ids.TOMBSTONE else nil
					end,
				}
			)).toBe(nil)

			-- audit.leftovers flags resurrected retired root files with old-root while exempting legacy counter tombstones
			local leftBase = `{BASE}/leftovers`
			if fs.isDir(leftBase) then
				fs.removeDir(leftBase)
			end
			fs.writeDir(`{leftBase}/tracker`)
			fs.writeDir(`{leftBase}/pickman/.tracker/issues/c0099`)
			fs.writeFile(`{leftBase}/tracker/next`, ids.TOMBSTONE)
			fs.writeFile(`{leftBase}/pickman/.tracker/issues/c0099/c0099.md`, "x\n")
			local probs = audit.leftovers(leftBase, {}, makeReg())
			t.expect(#probs).toBe(1)
			t.expect(probs[1].code).toBe("old-root")
			t.expect(probs[1].path).toBe("pickman/.tracker/issues/c0099/c0099.md")
			fs.removeDir(leftBase)

			-- compact.apply rewrites item IDs in <home>/architecture.md and <home>/game-design.md but not README.md
			local cBase = `{BASE}/compact-home-docs`
			if fs.isDir(cBase) then
				fs.removeDir(cBase)
			end
			fs.writeDir(cBase)
			t.expect(process.exec("git", { "init", "-q", "-b", "main", cBase }).ok).toBe(true)
			fixture.git(cBase, { "config", "user.name", "c0489-compact" })
			fixture.git(cBase, { "config", "user.email", "c0489-compact@example.invalid" })
			fs.writeDir(`{cBase}/z-nile`)
			fs.writeDir(`{cBase}/pickman`)
			fs.writeDir(`{cBase}/.trackers/pickman/issues/c0100`)
			fs.writeFile(
				`{cBase}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n'
			)
			fs.writeFile(
				`{cBase}/.trackers/pickman/issues/c0100/c0100.md`,
				"---\nid: c0100\nslug: a\n---\nSee c0100.\n"
			)
			fs.writeFile(`{cBase}/pickman/architecture.md`, "# Arch\nAdded in c0100.\n")
			fs.writeFile(`{cBase}/pickman/game-design.md`, "# Design\nSee c0100.\n")
			fs.writeFile(`{cBase}/README.md`, "# Repo\nExample c0100 stays.\n")
			fixture.git(cBase, { "add", "-A" })
			fixture.git(cBase, { "commit", "-qm", "seed" })
			compact.apply({ c0100 = "c0001" }, {
				{ id = "c0100", kind = "issue", state = "backlog", path = ".trackers/pickman/issues/c0100" },
			}, cBase)
			t.expect(fs.readFile(`{cBase}/pickman/architecture.md`)).toBe("# Arch\nAdded in c0001.\n")
			t.expect(fs.readFile(`{cBase}/pickman/game-design.md`)).toBe("# Design\nSee c0001.\n")
			t.expect(fs.readFile(`{cBase}/README.md`)).toBe("# Repo\nExample c0100 stays.\n")
			fs.removeDir(cBase)
		end
	)
end)
