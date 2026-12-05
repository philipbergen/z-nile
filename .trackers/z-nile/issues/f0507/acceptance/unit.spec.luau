--!strict
-- f0507 unit acceptance spec: pure fingerprinting, blast-radius scoping, watch/inputs extra digests,
-- tree/status/inputs parsing, fail-closed entry/stage validation, and atomic/symlink-safe batch I/O
-- in @tests/lib/speccache.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local speccache = require("@tests/lib/speccache")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function physical(path: string): string
	local r = process.exec("sh", { "-c", 'cd "$1" && pwd -P', "_", path })
	t.assert(r.ok, `physical({path}) failed: {r.stderr}`)
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function makeTempDir(prefix: string): string
	local base = string.gsub(process.env.TMPDIR or "", "/+$", "")
	if base == "" then
		base = "/tmp"
	end
	local physBase = if fs.isDir(base) then physical(base) else "/tmp"
	if physBase == TOP or string.sub(physBase, 1, #TOP + 1) == TOP .. "/" then
		base = "/tmp"
	end
	local r = process.exec("mktemp", { "-d", `{base}/{prefix}.XXXXXX` })
	t.assert(r.ok, `mktemp failed: {r.stderr}`)
	local made = physical((string.gsub(r.stdout, "%s+$", "")))
	t.assert(made ~= TOP and string.sub(made, 1, #TOP + 1) ~= TOP .. "/", `temp dir inside TOP: {made}`)
	return made
end

local HOMES = { "pickman", "z-nile", "arcade", "portal", "snake" }
local ROOTS = { ".trackers/pickman", ".trackers/z-nile", ".trackers/arcade", "tracker" }

local function baseTree(): { [string]: speccache.TreeEntry }
	return {
		[".luaurc"] = { mode = "100644", hash = "aa01" },
		["rokit.toml"] = { mode = "100644", hash = "aa02" },
		[".models.toml"] = { mode = "100644", hash = "aa03" },
		[".github/workflows/deploy.yml"] = { mode = "100644", hash = "aa04" },
		[".trackers/compaction.txt"] = { mode = "100644", hash = "aa05" },
		["pickman/src/Maze.luau"] = { mode = "100644", hash = "bb01" },
		["pickman/tests/unit/Maze/maze.spec.luau"] = { mode = "100644", hash = "bb02" },
		["pickman/skills/pickman-arch/SKILL.md"] = { mode = "100644", hash = "bb03" },
		["arcade/src/Score.luau"] = { mode = "100644", hash = "cc01" },
		["snake/src/Snake.luau"] = { mode = "100644", hash = "dd01" },
		["portal/default.project.json"] = { mode = "100644", hash = "dd02" },
		["z-nile/tests/run.luau"] = { mode = "100644", hash = "ee01" },
		["z-nile/tests/lib/speccache.luau"] = { mode = "100644", hash = "ee02" },
		["z-nile/setup.sh"] = { mode = "100755", hash = "ee05" },
		["z-nile/skills/zz-test/SKILL.md"] = { mode = "100644", hash = "ee03" },
		["z-nile/skills/zz-test/lessons/sample.md"] = { mode = "100644", hash = "ee04" },
		[".trackers/pickman/issues/f0001/f0001.md"] = { mode = "100644", hash = "ff01" },
		[".trackers/pickman/issues/f0001/results.txt"] = { mode = "100644", hash = "ff02" },
		[".trackers/pickman/issues/f0001/spend.d/dev.tsv"] = { mode = "100644", hash = "ff03" },
		[".trackers/pickman/rafts/R0001/trace.md"] = { mode = "100644", hash = "ff04" },
		[".trackers/z-nile/issues/f0507/acceptance/unit.spec.luau"] = { mode = "100644", hash = "ff05" },
		["pickman/." .. "cache/f0507-unit-junk.txt"] = { mode = "100644", hash = "9901" },
		["." .. "cache/f0507-unit-board.html"] = { mode = "100644", hash = "9902" },
	}
end

return t.spec("f0507 speccache unit rules", function(it)
	it(
		"AC1: fingerprint is deterministic, worktree-independent, and sensitive to flags, exempt status, lune version, and spec bytes",
		function()
			t.expect(speccache.isDisabled("off")).toBe(true)
			t.expect(speccache.isDisabled("")).toBe(false)
			t.expect(speccache.isDisabled(nil)).toBe(false)
			t.expect(speccache.isDisabled("on")).toBe(false)

			t.expect(speccache.isFixturePath("." .. "cache/f0507-unit-foo/a.spec.luau")).toBe(true)
			t.expect(speccache.isFixturePath("tests/." .. "cache/f0507-unit-a.spec.luau")).toBe(true)
			t.expect(speccache.isFixturePath("tests/unit/a.spec.luau")).toBe(false)
			t.expect(speccache.dir("/Users/alice/")).toBe("/Users/alice/.cache/zn/spec-pass")
			t.expect(speccache.dir("")).toBe(nil)
			t.expect(speccache.dir(nil)).toBe(nil)
			t.expect(speccache.summaryLine(3, 2)).toBe("spec-cache: 3 cached, 2 executed")

			local digests = speccache.treeDigests(baseTree(), "pickman", HOMES, ROOTS)
			local baseInput: speccache.FingerprintInput = {
				os = "macos",
				luneVersion = "lune 0.10.5",
				home = "pickman",
				file = "tests/unit/Maze/maze.spec.luau",
				scope = "project",
				flags = {
					requireAssertions = false,
					checkActive = true,
					fileExempt = false,
					vacuousParent = "",
				},
				specText = "return { name = 'maze', cases = {} }",
				digests = digests,
				extraSha = "",
			}

			local k1 = speccache.fingerprint(baseInput)
			local k2 = speccache.fingerprint(table.clone(baseInput))
			t.expect(string.match(k1, "^[0-9a-f]+$") ~= nil and #k1 == 64).toBe(true)
			t.expect(k1).toBe(k2)

			-- Mode flag sensitivity: --require-assertions, checkActive, exempt status, vacuousParent
			local withReq = table.clone(baseInput)
			withReq.flags = {
				requireAssertions = true,
				checkActive = true,
				fileExempt = false,
				vacuousParent = "",
			}
			t.expect(speccache.fingerprint(withReq) ~= k1).toBe(true)

			local withExempt = table.clone(baseInput)
			withExempt.flags = {
				requireAssertions = false,
				checkActive = true,
				fileExempt = true,
				vacuousParent = "",
			}
			t.expect(speccache.fingerprint(withExempt) ~= k1).toBe(true)

			local withCheckOff = table.clone(baseInput)
			withCheckOff.flags = {
				requireAssertions = false,
				checkActive = false,
				fileExempt = false,
				vacuousParent = "c0001",
			}
			t.expect(speccache.fingerprint(withCheckOff) ~= k1).toBe(true)

			-- Lune version, spec bytes, and extraSha sensitivity
			local otherLune = table.clone(baseInput)
			otherLune.luneVersion = "lune 0.11.0"
			t.expect(speccache.fingerprint(otherLune) ~= k1).toBe(true)

			local editedSpec = table.clone(baseInput)
			editedSpec.specText = "return { name = 'maze-v2', cases = {} }"
			t.expect(speccache.fingerprint(editedSpec) ~= k1).toBe(true)

			local withExtra = table.clone(baseInput)
			withExtra.extraSha = "deadbeef"
			t.expect(speccache.fingerprint(withExtra) ~= k1).toBe(true)
		end
	)

	it(
		"AC1: blast radius excludes .cache and tracker-only metadata for non-tracker specs while including full trackers, skills, lessons, root configs, watch files, and inputs.tsv",
		function()
			-- Classification checks
			t.expect(speccache.classify("pickman", "tests/unit/Maze/maze.spec.luau", "local m = 1", nil, nil))
				.toBe("project")
			-- Watch file listing helper modules must NOT falsely promote non-tracker specs to "repo"
			t.expect(
				speccache.classify(
					"z-nile",
					"tests/tooling/normal.spec.luau",
					"local x = 1",
					{ "z-nile/tests/lib/loops.luau", "z-nile/tests/lib/cachepaths.luau" },
					nil
				)
			).toBe("project")
			-- Sequestered specs classify as "repo" (covers cross-home reads + full .trackers/skills/lessons)
			t.expect(
				speccache.classify(
					"portal",
					"../.trackers/portal/issues/c0210/acceptance/pickman.spec.luau",
					"local m = 1",
					nil,
					nil
				)
			).toBe("repo")
			-- inputs.tsv "*" -> "repo", "ref:..." -> nil (uncacheable, fail closed)
			t.expect(speccache.classify("z-nile", "tests/tooling/a.spec.luau", "local m = 1", nil, { "*" }))
				.toBe("repo")
			t.expect(
				speccache.classify(
					"z-nile",
					"tests/tooling/a.spec.luau",
					"local m = 1",
					nil,
					{ "ref:refs/remotes/origin/main" }
				)
			).toBe(nil)
			t.expect(
				speccache.classify(
					"z-nile",
					"tests/tooling/docs.spec.luau",
					'fs.readFile("z-nile/skills/zz-test/SKILL.md")',
					nil,
					nil
				)
			).toBe("tracker")
			t.expect(
				speccache.classify(
					"z-nile",
					"tests/acceptance/c0082/real-tree.spec.luau",
					"audit.run(root)",
					nil,
					nil
				)
			).toBe("tracker")
			t.expect(speccache.classify("pickman", "tests/meta/home.spec.luau", "return 1", nil, nil))
				.toBe("repo")

			local d0 = speccache.treeDigests(baseTree(), "pickman", HOMES, ROOTS)

			-- Editing .cache/ files changes no digest at all
			local tCache = baseTree()
			tCache["pickman/." .. "cache/f0507-unit-junk.txt"] = { mode = "100644", hash = "9999" }
			tCache["." .. "cache/f0507-unit-new.tmp"] = { mode = "100644", hash = "8888" }
			local dCache = speccache.treeDigests(tCache, "pickman", HOMES, ROOTS)
			t.expect(dCache.project).toBe(d0.project)
			t.expect(dCache.tracker).toBe(d0.tracker)
			t.expect(dCache.repo).toBe(d0.repo)

			-- Editing tracker-only metadata (trace.md, spend.d, results.txt) leaves non-tracker project digest unchanged,
			-- but changes tracker and repo digests!
			local tMeta = baseTree()
			tMeta[".trackers/pickman/issues/f0001/results.txt"] = { mode = "100644", hash = "aaaa" }
			tMeta[".trackers/pickman/issues/f0001/spend.d/dev.tsv"] = { mode = "100644", hash = "bbbb" }
			tMeta[".trackers/pickman/rafts/R0001/trace.md"] = { mode = "100644", hash = "cccc" }
			local dMeta = speccache.treeDigests(tMeta, "pickman", HOMES, ROOTS)
			t.expect(dMeta.project).toBe(d0.project)
			t.expect(dMeta.tracker ~= d0.tracker).toBe(true)
			t.expect(dMeta.repo ~= d0.repo).toBe(true)

			-- Editing skills and lessons leaves non-tracker project digest unchanged, but changes tracker digest!
			local tSkills = baseTree()
			tSkills["z-nile/skills/zz-test/lessons/sample.md"] = { mode = "100644", hash = "dddd" }
			local dSkills = speccache.treeDigests(tSkills, "pickman", HOMES, ROOTS)
			t.expect(dSkills.project).toBe(d0.project)
			t.expect(dSkills.tracker ~= d0.tracker).toBe(true)

			-- Editing .models.toml, .github/workflows/deploy.yml, and .trackers/compaction.txt invalidates project digest
			local tModels = baseTree()
			tModels[".models.toml"] = { mode = "100644", hash = "m999" }
			t.expect(
				speccache.treeDigests(tModels, "z-nile", HOMES, ROOTS).project
					~= speccache.treeDigests(baseTree(), "z-nile", HOMES, ROOTS).project
			).toBe(true)

			local tGh = baseTree()
			tGh[".github/workflows/deploy.yml"] = { mode = "100644", hash = "g999" }
			t.expect(speccache.treeDigests(tGh, "pickman", HOMES, ROOTS).project ~= d0.project).toBe(true)

			local tCompact = baseTree()
			tCompact[".trackers/compaction.txt"] = { mode = "100644", hash = "c999" }
			t.expect(speccache.treeDigests(tCompact, "pickman", HOMES, ROOTS).project ~= d0.project)
				.toBe(true)

			-- Editing an unrelated game home (snake/) leaves pickman's project digest unchanged, but changes repo digest
			local tSnake = baseTree()
			tSnake["snake/src/Snake.luau"] = { mode = "100644", hash = "eeee" }
			local dSnake = speccache.treeDigests(tSnake, "pickman", HOMES, ROOTS)
			t.expect(dSnake.project).toBe(d0.project)
			t.expect(dSnake.repo ~= d0.repo).toBe(true)

			-- extraDigest pins cross-home watch.txt and inputs.tsv entries (exact files and directory prefixes)
			local e0 = speccache.extraDigest(
				baseTree(),
				{ "portal/default.project.json", "z-nile/setup.sh" },
				{ "snake/src/" }
			)
			local tPortal = baseTree()
			tPortal["portal/default.project.json"] = { mode = "100644", hash = "p999" }
			local e1 = speccache.extraDigest(
				tPortal,
				{ "portal/default.project.json", "z-nile/setup.sh" },
				{ "snake/src/" }
			)
			t.expect(e0 ~= "" and e0 ~= e1).toBe(true)
			local eSnake = speccache.extraDigest(
				tSnake,
				{ "portal/default.project.json", "z-nile/setup.sh" },
				{ "snake/src/" }
			)
			t.expect(eSnake ~= e0).toBe(true)

			-- Editing pickman/src, shared arcade/src, or runner invalidates pickman's project digest
			local tPickman = baseTree()
			tPickman["pickman/src/Maze.luau"] = { mode = "100644", hash = "1111" }
			t.expect(speccache.treeDigests(tPickman, "pickman", HOMES, ROOTS).project ~= d0.project)
				.toBe(true)

			local tArcade = baseTree()
			tArcade["arcade/src/Score.luau"] = { mode = "100644", hash = "2222" }
			t.expect(speccache.treeDigests(tArcade, "pickman", HOMES, ROOTS).project ~= d0.project).toBe(true)

			local tRunner = baseTree()
			tRunner["z-nile/tests/run.luau"] = { mode = "100644", hash = "3333" }
			t.expect(speccache.treeDigests(tRunner, "pickman", HOMES, ROOTS).project ~= d0.project).toBe(true)
		end
	)

	it(
		"AC1: parseLsTree, parseStatus, and parseInputs handle tracked entries, gitlinks, renames, untracked files, deletions, and inputs rules without while loops",
		function()
			local rawTree = table.concat({
				"100644 blob 1111111111111111111111111111111111111111\tz-nile/tests/run.luau",
				"100755 blob 2222222222222222222222222222222222222222\tzn",
				"",
			}, "\0")
			local parsed, why = speccache.parseLsTree(rawTree)
			t.expect(why).toBe(nil)
			t.assert(parsed ~= nil, "parseLsTree must succeed")
			local entries = parsed :: { [string]: speccache.TreeEntry }
			t.expect(entries["z-nile/tests/run.luau"]).toEqual({
				mode = "100644",
				hash = "1111111111111111111111111111111111111111",
			})
			t.expect(entries["zn"]).toEqual({
				mode = "100755",
				hash = "2222222222222222222222222222222222222222",
			})

			-- Gitlink (160000) fails closed
			local gitlinkTree = "160000 commit 3333333333333333333333333333333333333333\tsubmod\0"
			local badTree, badWhy = speccache.parseLsTree(gitlinkTree)
			t.expect(badTree).toBe(nil)
			t.expect(badWhy ~= nil).toBe(true)

			-- Structured status records preserve XY and origPath
			local rawStatus = table.concat({
				" M pickman/src/A.luau",
				"?? pickman/src/New.luau",
				"D  pickman/src/Gone.luau",
				"R  pickman/src/After.luau",
				"pickman/src/Before.luau",
				"",
			}, "\0")
			local dirty = speccache.parseStatus(rawStatus)
			t.expect(dirty).toEqual({
				{ xy = " M", path = "pickman/src/A.luau" },
				{ xy = "R ", path = "pickman/src/After.luau", origPath = "pickman/src/Before.luau" },
				{ xy = "D ", path = "pickman/src/Gone.luau" },
				{ xy = "??", path = "pickman/src/New.luau" },
			})

			-- parseInputs delegates to select.parseInputs: parses valid <spec>\t<rule> and fails closed on malformed lines
			local parsedInputs, inWhy = speccache.parseInputs(
				"# header\n\ntests/a.spec.luau\t.models.toml\ntests/a.spec.luau\tz-nile/lib/\ntests/b.spec.luau\t*\n"
			)
			t.expect(inWhy).toBe(nil)
			t.expect(parsedInputs).toEqual({
				["tests/a.spec.luau"] = { ".models.toml", "z-nile/lib/" },
				["tests/b.spec.luau"] = { "*" },
			})
			local badInputs, badInWhy = speccache.parseInputs("tests/a.spec.luau  *\n")
			t.expect(badInputs).toBe(nil)
			t.expect(badInWhy ~= nil).toBe(true)
			local badDots, badDotsWhy = speccache.parseInputs("tests/a.spec.luau\t../escape\n")
			t.expect(badDots).toBe(nil)
			t.expect(badDotsWhy ~= nil).toBe(true)
		end
	)

	it(
		"AC4: validateEntry and validateStageRecord reject corrupt, oversized, mismatched, failed, unloaded, non-dense, or non-finite entries and accept valid entries",
		function()
			local key = string.rep("a", 64)
			local valid: speccache.CacheEntry = {
				version = speccache.VERSION,
				key = key,
				file = "tests/a.spec.luau",
				luneVersion = "lune 0.10.5",
				loaded = true,
				passed = 2,
				failed = 0,
				detail = "",
				seconds = 0.25,
				cases = { { name = "one", ok = true }, { name = "two", ok = true } },
			}
			local encoded = speccache.encodeEntry(valid)
			local got = speccache.validateEntry(encoded, key, "tests/a.spec.luau", "lune 0.10.5")
			t.expect(got).toEqual(valid)

			-- Corrupt / empty / oversized
			t.expect(speccache.validateEntry("", key, "tests/a.spec.luau", "lune 0.10.5")).toBe(nil)
			t.expect(speccache.validateEntry("{not json", key, "tests/a.spec.luau", "lune 0.10.5")).toBe(nil)
			t.expect(
				speccache.validateEntry(
					string.rep(" ", speccache.MAX_ENTRY_BYTES + 1),
					key,
					"tests/a.spec.luau",
					"lune 0.10.5"
				)
			).toBe(nil)

			-- Mismatched key / file / luneVersion / version
			t.expect(
				speccache.validateEntry(encoded, string.rep("b", 64), "tests/a.spec.luau", "lune 0.10.5")
			)
				.toBe(nil)
			t.expect(speccache.validateEntry(encoded, key, "tests/other.spec.luau", "lune 0.10.5")).toBe(nil)
			t.expect(speccache.validateEntry(encoded, key, "tests/a.spec.luau", "lune 0.9.0")).toBe(nil)

			local function mutate(fn: (any) -> ()): string
				local copy = serde.decode("json", encoded) :: any
				fn(copy)
				return serde.encode("json", copy)
			end
			t.expect(speccache.validateEntry(
				mutate(function(c)
					c.failed = 1
				end),
				key,
				"tests/a.spec.luau",
				"lune 0.10.5"
			)).toBe(nil)
			t.expect(speccache.validateEntry(
				mutate(function(c)
					c.loaded = false
				end),
				key,
				"tests/a.spec.luau",
				"lune 0.10.5"
			)).toBe(nil)
			t.expect(speccache.validateEntry(
				mutate(function(c)
					c.cases[2].ok = false
				end),
				key,
				"tests/a.spec.luau",
				"lune 0.10.5"
			)).toBe(nil)
			t.expect(speccache.validateEntry(
				mutate(function(c)
					c.passed = 99
				end),
				key,
				"tests/a.spec.luau",
				"lune 0.10.5"
			)).toBe(nil)
			t.expect(speccache.validateEntry(
				mutate(function(c)
					c.seconds = -1
				end),
				key,
				"tests/a.spec.luau",
				"lune 0.10.5"
			)).toBe(nil)

			-- Non-dense / extra string keys in `cases` rejected by both validateEntry and validateStageRecord
			local nonDenseJson = '{"version":1,"key":"'
				.. key
				.. '","file":"tests/a.spec.luau","luneVersion":"lune 0.10.5","loaded":true,"passed":0,"failed":0,"detail":"","seconds":0.1,"cases":{"extra":{"name":"x","ok":true}}}'
			t.expect(speccache.validateEntry(nonDenseJson, key, "tests/a.spec.luau", "lune 0.10.5")).toBe(nil)
			local nonDenseStage = {
				file = "tests/a.spec.luau",
				loaded = true,
				detail = "",
				seconds = 0.1,
				cases = { extra = { name = "x", ok = true } },
			}
			t.expect(speccache.validateStageRecord(nonDenseStage, "tests/a.spec.luau")).toBe(nil)
			t.expect(speccache.validateStageRecord({
				file = "tests/a.spec.luau",
				loaded = true,
				detail = "",
				seconds = 0.1,
				cases = { { name = "ok", ok = true } },
			}, "tests/a.spec.luau") ~= nil).toBe(true)
		end
	)

	it(
		"AC4: readBatch, writeBatch, and writeFileAtomic fail closed on symlinked entries, symlinked cache directories, and oversized files while writing atomically",
		function()
			local tmp = makeTempDir("f0507-unit")
			local ok, err = pcall(function()
				local fakeHome = `{tmp}/home`
				local cacheDir = speccache.dir(fakeHome) :: string
				local keyGood = string.rep("1", 64)
				local keyLink = string.rep("2", 64)
				local keyBig = string.rep("3", 64)

				-- Atomic write & clean read back
				t.expect(speccache.writeBatch(cacheDir, { { key = keyGood, payload = '{"ok":true}' } }))
					.toBe(true)
				local read1 = speccache.readBatch(cacheDir, { keyGood })
				t.expect(read1[keyGood]).toBe('{"ok":true}')

				-- Symlinked entry file is ignored on read, and atomic write replaces the symlink without writing to its target
				local secret = `{tmp}/secret.json`
				fs.writeFile(secret, "UNTOUCHED")
				t.assert(
					process.exec("ln", { "-s", secret, `{cacheDir}/{keyLink}.json` }).ok,
					"create symlink entry"
				)
				local readLink = speccache.readBatch(cacheDir, { keyLink })
				t.expect(readLink[keyLink]).toBe(nil)
				t.expect(speccache.writeBatch(cacheDir, { { key = keyLink, payload = '{"replaced":true}' } }))
					.toBe(true)
				t.expect(fs.readFile(secret)).toBe("UNTOUCHED")
				t.expect(speccache.readBatch(cacheDir, { keyLink })[keyLink]).toBe('{"replaced":true}')

				-- Oversized entry (> MAX_ENTRY_BYTES) is ignored on read
				fs.writeFile(`{cacheDir}/{keyBig}.json`, string.rep("x", speccache.MAX_ENTRY_BYTES + 64))
				t.expect(speccache.readBatch(cacheDir, { keyBig })[keyBig]).toBe(nil)

				-- Symlinked cache directory refuses both read and write without touching target
				local symHome = `{tmp}/symhome`
				local targetDir = `{tmp}/target-dir`
				fs.writeDir(`{symHome}/.cache/zn`)
				fs.writeDir(targetDir)
				fs.writeFile(`{targetDir}/{keyGood}.json`, '{"from":"target"}')
				t.assert(
					process.exec("ln", { "-s", targetDir, `{symHome}/.cache/zn/spec-pass` }).ok,
					"create symlink cacheDir"
				)
				local symDir = speccache.dir(symHome) :: string
				t.expect(speccache.readBatch(symDir, { keyGood })[keyGood]).toBe(nil)
				t.expect(speccache.writeBatch(symDir, { { key = keyBig, payload = '{"bad":1}' } }))
					.toBe(false)
				t.expect(fs.isFile(`{targetDir}/{keyBig}.json`)).toBe(false)

				-- writeFileAtomic replaces target symlink without writing through, and refuses symlinked parent dir
				local baseDir = `{tmp}/atomic-base`
				fs.writeDir(baseDir)
				local atomicTarget = `{baseDir}/out.json`
				local atomicSecret = `{tmp}/atomic-secret.json`
				fs.writeFile(atomicSecret, "KEEP")
				t.assert(process.exec("ln", { "-s", atomicSecret, atomicTarget }).ok, "symlink atomic target")
				t.expect(speccache.writeFileAtomic(baseDir, atomicTarget, '{"fresh":1}')).toBe(true)
				t.expect(fs.readFile(atomicSecret)).toBe("KEEP")
				t.expect(fs.readFile(atomicTarget)).toBe('{"fresh":1}')

				local symParent = `{baseDir}/linkdir`
				t.assert(process.exec("ln", { "-s", targetDir, symParent }).ok, "symlink parent dir")
				t.expect(speccache.writeFileAtomic(baseDir, `{symParent}/evil.json`, '{"bad":1}')).toBe(false)
				t.expect(fs.isFile(`{targetDir}/evil.json`)).toBe(false)
			end)
			pcall(fs.removeDir, tmp)
			if not ok then
				error(err)
			end
		end
	)
end)
