--!strict
-- Unit and edge I/O specs for c0614 staticcache (incremental stylua/selene planning and per-home cache).
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local staticcache = require("@znile/lib/staticcache")
local t = require("@tests/lib/t")

local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HERE}/.cache/c0614-unit-staticcache`

local function basePlanInput(): staticcache.LuauPlanInput
	return {
		mode = "affected",
		gitOk = true,
		changedFiles = { "pickman/src/a.luau", "pickman/src/b.luau", "pickman/readme.md" },
		luauDirs = { "pickman/src", "pickman/tests", ".trackers/pickman" },
		existingFiles = {
			["pickman/src/a.luau"] = true,
			["pickman/src/b.luau"] = true,
			["pickman/readme.md"] = true,
		},
		baseBlobs = {
			["pickman/src/a.luau"] = "aaa",
			["pickman/src/b.luau"] = "bbb",
		},
		workBlobs = {
			["pickman/src/a.luau"] = "aaa2",
			["pickman/src/b.luau"] = "bbb",
		},
		symlinkFiles = {},
	}
end

local function baseHomeKeyInput(kind: "roblox" | "build" | "lune", home: string): staticcache.HomeKeyInput
	return {
		kind = kind,
		home = home,
		projectFile = if kind == "build" then `{home}/default.project.json` else nil,
		treeEntries = {
			{ mode = "100644", kind = "blob", sha = "111", name = ".luaurc" },
			{ mode = "100644", kind = "blob", sha = "222", name = "rokit.toml" },
			{ mode = "100644", kind = "blob", sha = "333", name = `{home}/src/main.luau` },
			{ mode = "100644", kind = "blob", sha = "444", name = "arcade/src/init.luau" },
			{ mode = "100644", kind = "blob", sha = "555", name = "z-nile/lib/sh.luau" },
			{ mode = "100644", kind = "blob", sha = "666", name = "z-nile/go/main.go" },
		},
		dirtyEntries = {},
		globalTypesSha = if kind == "roblox" then string.rep("a", 64) else nil,
		toolVersions = {
			rojo = "Rojo 7.7.1",
			luau_lsp = "1.70.1",
			lune = "0.10.5",
			rokit_sha = string.rep("b", 64),
		},
	}
end

return t.spec("staticcache unit and safety specs", function(it)
	it(
		"isDisabled and cacheDir honor ZN_STATIC_CACHE, ZN_STATIC_CACHE_DIR, PICKMAN_TEST_JAIL, XDG_CACHE_HOME, and HOME",
		function()
			t.expect(staticcache.isDisabled("off")).toBe(true)
			t.expect(staticcache.isDisabled("on")).toBe(false)
			t.expect(staticcache.isDisabled(nil)).toBe(false)

			t.expect(staticcache.cacheDir({ ZN_STATIC_CACHE = "off", HOME = "/u/a" })).toBe(nil)
			t.expect(staticcache.cacheDir({
				ZN_STATIC_CACHE_DIR = "/tmp/custom-cache///",
				PICKMAN_TEST_JAIL = "1",
				HOME = "/u/a",
			})).toBe("/tmp/custom-cache")
			t.expect(staticcache.cacheDir({ PICKMAN_TEST_JAIL = "1", HOME = "/u/a" })).toBe(nil)
			t.expect(staticcache.cacheDir({ XDG_CACHE_HOME = "/xdg///", HOME = "/u/a" }))
				.toBe("/xdg/zn/static-pass")
			t.expect(staticcache.cacheDir({ HOME = "/u/a///" })).toBe("/u/a/.cache/zn/static-pass")
			t.expect(staticcache.cacheDir({})).toBe(nil)
		end
	)

	it(
		"planLuau scopes stylua and selene to changed-blob .luau files, keeps symlinks, and falls back on configs/--full/cap",
		function()
			local plan = staticcache.planLuau(basePlanInput())
			t.expect(plan.stylua.full).toBe(false)
			t.expect(plan.stylua.targets).toEqual({ "pickman/src/a.luau" })
			t.expect(plan.selene.full).toBe(false)
			t.expect(plan.selene.targets).toEqual({ "pickman/src/a.luau" })

			-- Symlink with identical blob SHA is still kept (fail closed)
			local symInput = basePlanInput()
			symInput.symlinkFiles = { ["pickman/src/b.luau"] = true }
			local symPlan = staticcache.planLuau(symInput)
			t.expect(symPlan.stylua.targets).toEqual({ "pickman/src/a.luau", "pickman/src/b.luau" })

			-- stylua.toml falls back stylua only; selene stays incremental
			local styCfg = basePlanInput()
			table.insert(styCfg.changedFiles, "pickman/stylua.toml")
			local styPlan = staticcache.planLuau(styCfg)
			t.expect(styPlan.stylua.full).toBe(true)
			t.expect(styPlan.stylua.targets).toEqual(styCfg.luauDirs)
			t.expect(styPlan.selene.full).toBe(false)
			t.expect(styPlan.selene.targets).toEqual({ "pickman/src/a.luau" })

			-- selene.toml falls back selene only; stylua stays incremental
			local selCfg = basePlanInput()
			table.insert(selCfg.changedFiles, "selene.toml")
			local selPlan = staticcache.planLuau(selCfg)
			t.expect(selPlan.stylua.full).toBe(false)
			t.expect(selPlan.stylua.targets).toEqual({ "pickman/src/a.luau" })
			t.expect(selPlan.selene.full).toBe(true)
			t.expect(selPlan.selene.targets).toEqual(selCfg.luauDirs)

			-- mode == full or not gitOk falls back both
			local fullIn = basePlanInput()
			fullIn.mode = "full"
			local fullPlan = staticcache.planLuau(fullIn)
			t.expect(fullPlan.stylua.full).toBe(true)
			t.expect(fullPlan.selene.full).toBe(true)

			local noGit = basePlanInput()
			noGit.gitOk = false
			local noGitPlan = staticcache.planLuau(noGit)
			t.expect(noGitPlan.stylua.full).toBe(true)
			t.expect(noGitPlan.selene.full).toBe(true)

			-- Over MAX_INCREMENTAL_FILES fails closed to full
			local manyIn = basePlanInput()
			manyIn.changedFiles = {}
			manyIn.existingFiles = {}
			manyIn.baseBlobs = nil
			manyIn.workBlobs = nil
			for i = 1, staticcache.MAX_INCREMENTAL_FILES + 1 do
				local p = string.format("pickman/src/f%04d.luau", i)
				table.insert(manyIn.changedFiles, p)
				manyIn.existingFiles[p] = true
			end
			local manyPlan = staticcache.planLuau(manyIn)
			t.expect(manyPlan.stylua.full).toBe(true)
			t.expect(manyPlan.selene.full).toBe(true)
		end
	)

	it(
		"homeKey is deterministic, ignores excluded paths, folds dirty overlays, and fails closed on nil dirty/submodules/other",
		function()
			local k1 = staticcache.homeKey(baseHomeKeyInput("roblox", "pickman"))
			local k2 = staticcache.homeKey(baseHomeKeyInput("roblox", "pickman"))
			t.assert(k1 ~= nil and #k1 == 64, "expected 64-hex key")
			t.expect(k1).toBe(k2)

			-- Changing excluded sourcemap.json does not alter key
			local withSm = baseHomeKeyInput("roblox", "pickman")
			table.insert(
				withSm.treeEntries,
				{ mode = "100644", kind = "blob", sha = "999", name = "pickman/sourcemap.json" }
			)
			t.expect(staticcache.homeKey(withSm)).toBe(k1)

			-- Dirty overlay changes key (file edit, symlink, deletion)
			local dirtyFile = baseHomeKeyInput("roblox", "pickman")
			dirtyFile.dirtyEntries =
				{ { path = "pickman/src/main.luau", kind = "file", mode = "100644", hash = "deadbeef" } }
			t.expect(staticcache.homeKey(dirtyFile) ~= k1).toBe(true)

			local dirtyDel = baseHomeKeyInput("roblox", "pickman")
			dirtyDel.dirtyEntries =
				{ { path = "pickman/src/main.luau", kind = "missing", mode = "", hash = "" } }
			t.expect(staticcache.homeKey(dirtyDel) ~= k1).toBe(true)

			-- z-nile lune excludes z-nile/go/main.go unless dirty .luau/.luaurc appears there
			local znLune1 = staticcache.homeKey(baseHomeKeyInput("lune", "z-nile"))
			local znLuneGoEdit = baseHomeKeyInput("lune", "z-nile")
			znLuneGoEdit.dirtyEntries =
				{ { path = "z-nile/go/main.go", kind = "file", mode = "100644", hash = "abc" } }
			t.expect(staticcache.homeKey(znLuneGoEdit)).toBe(znLune1)

			local znLuneGoLuau = baseHomeKeyInput("lune", "z-nile")
			znLuneGoLuau.dirtyEntries =
				{ { path = "z-nile/go/stray.luau", kind = "file", mode = "100644", hash = "abc" } }
			t.expect(staticcache.homeKey(znLuneGoLuau) ~= znLune1).toBe(true)

			-- Fail closed on nil dirtyEntries, gitlink 160000, or kind == "other"
			local nilDirty = baseHomeKeyInput("build", "pickman")
			nilDirty.dirtyEntries = nil
			t.expect(staticcache.homeKey(nilDirty)).toBe(nil)

			local submod = baseHomeKeyInput("build", "pickman")
			table.insert(
				submod.treeEntries,
				{ mode = "160000", kind = "commit", sha = "123", name = "pickman/sub" }
			)
			t.expect(staticcache.homeKey(submod)).toBe(nil)

			local otherDirty = baseHomeKeyInput("build", "pickman")
			otherDirty.dirtyEntries = { { path = "pickman/fifo", kind = "other", mode = "", hash = "" } }
			t.expect(staticcache.homeKey(otherDirty)).toBe(nil)
		end
	)

	it(
		"non-z-nile Lune keys include shared z-nile Luau inputs while excluding go/skills/app/templates, and home == '.' isolates sibling homes",
		function()
			local pickPaths = staticcache.inputPaths("lune", "pickman", true)
			t.expect(table.find(pickPaths, "z-nile") ~= nil).toBe(true)

			local pLune1 = staticcache.homeKey(baseHomeKeyInput("lune", "pickman"))
			t.assert(pLune1 ~= nil, "expected pickman lune key")

			local pFence = baseHomeKeyInput("lune", "pickman")
			table.insert(pFence.treeEntries, {
				mode = "100644",
				kind = "blob",
				sha = "f01",
				name = "z-nile/tests/tooling/repo-fence.spec.luau",
			})
			t.expect(staticcache.homeKey(pFence) ~= pLune1).toBe(true)

			local pRunner = baseHomeKeyInput("lune", "pickman")
			table.insert(
				pRunner.treeEntries,
				{ mode = "100644", kind = "blob", sha = "f02", name = "z-nile/tests/run.luau" }
			)
			t.expect(staticcache.homeKey(pRunner) ~= pLune1).toBe(true)

			local pGoAndSkill = baseHomeKeyInput("lune", "pickman")
			pGoAndSkill.dirtyEntries = {
				{ path = "z-nile/go/main.go", kind = "file", mode = "100644", hash = "g01" },
				{ path = "z-nile/skills/zz-test/SKILL.md", kind = "file", mode = "100644", hash = "s01" },
			}
			t.expect(staticcache.homeKey(pGoAndSkill)).toBe(pLune1)

			-- home == "." fails closed without registeredHomes and isolates sibling homes with registeredHomes
			local dotNoReg = baseHomeKeyInput("lune", ".")
			t.expect(staticcache.homeKey(dotNoReg)).toBe(nil)

			local dotBase = baseHomeKeyInput("lune", ".")
			dotBase.registeredHomes = { ".", "pickman", "arcade", "z-nile" }
			local kDot1 = staticcache.homeKey(dotBase)
			t.assert(kDot1 ~= nil, "expected root catch-all key")

			local dotPickmanEdit = baseHomeKeyInput("lune", ".")
			dotPickmanEdit.registeredHomes = { ".", "pickman", "arcade", "z-nile" }
			dotPickmanEdit.dirtyEntries = {
				{ path = "pickman/tests/x.spec.luau", kind = "file", mode = "100644", hash = "p01" },
			}
			t.expect(staticcache.homeKey(dotPickmanEdit)).toBe(kDot1)

			local dotScriptsEdit = baseHomeKeyInput("lune", ".")
			dotScriptsEdit.registeredHomes = { ".", "pickman", "arcade", "z-nile" }
			dotScriptsEdit.dirtyEntries = {
				{ path = "scripts/root.luau", kind = "file", mode = "100644", hash = "r01" },
			}
			t.expect(staticcache.homeKey(dotScriptsEdit) ~= kDot1).toBe(true)
		end
	)

	it("validateReceipt, dirSafe, readHit, and writePass enforce schema and refuse symlinks", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		fs.writeDir(BASE)

		local key = string.rep("a", 64)
		local validJson = serde.encode("json" :: "json", {
			version = staticcache.VERSION,
			key = key,
			kind = "build",
			home = "pickman",
			projectFile = "pickman/default.project.json",
			ok = true,
		})
		t.assert(
			staticcache.validateReceipt(validJson, key, "build", "pickman", "pickman/default.project.json")
				~= nil,
			"expected valid receipt"
		)
		t.expect(staticcache.validateReceipt("{bad", key, "build", "pickman", "pickman/default.project.json"))
			.toBe(nil)
		t.expect(
			staticcache.validateReceipt(validJson, key, "lune", "pickman", "pickman/default.project.json")
		)
			.toBe(nil)

		-- Read on missing dir must create nothing and return false
		local missingDir = `{BASE}/does-not-exist`
		t.expect(staticcache.readHit(missingDir, key, "build", "pickman", "pickman/default.project.json"))
			.toBe(false)
		t.expect(fs.isDir(missingDir)).toBe(false)

		-- Write and read back cleanly
		local storeDir = `{BASE}/plain/zn/static-pass`
		t.expect(staticcache.writePass(storeDir, key, "build", "pickman", "pickman/default.project.json"))
			.toBe(true)
		t.expect(staticcache.dirSafe(storeDir, `{BASE}/plain`)).toBe(true)
		t.expect(staticcache.readHit(storeDir, key, "build", "pickman", "pickman/default.project.json"))
			.toBe(true)

		-- Symlinked ancestor refuses dirSafe and readHit
		fs.writeDir(`{BASE}/real-target/zn/static-pass`)
		t.assert(process.exec("ln", { "-s", `{BASE}/real-target`, `{BASE}/sym-parent` }).ok, "ln parent")
		t.expect(staticcache.dirSafe(`{BASE}/sym-parent/zn/static-pass`, BASE)).toBe(false)
		t.expect(
			staticcache.writePass(
				`{BASE}/sym-parent/zn/static-pass`,
				key,
				"build",
				"pickman",
				"pickman/default.project.json"
			)
		).toBe(false)

		-- Symlinked receipt file refuses readHit
		fs.removeFile(`{storeDir}/{key}.json`)
		fs.writeFile(`{BASE}/victim.json`, validJson)
		t.assert(process.exec("ln", { "-s", `{BASE}/victim.json`, `{storeDir}/{key}.json` }).ok, "ln file")
		t.expect(staticcache.readHit(storeDir, key, "build", "pickman", "pickman/default.project.json"))
			.toBe(false)

		fs.removeDir(BASE)
	end)
end)
