--!strict
-- f0490 unit & contract specs: projects, select, watch.forSuite, skills.folders, work.scopeName,
-- root prompt architecture.md rendering, light.judgeDiff on check.sh, repo-fence root scan,
-- and treehash blast-radius invariants for optional `.trackers/__root__` catch-all projects.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local light = require("@znile/engine/light")
local process = require("@lune/process")
local projects = require("@znile/engine/projects")
local renamed = require("@tests/lib/renamed")
local sel = require("@znile/lib/select")
local skills = require("@znile/engine/skills")
local t = require("@tests/lib/t")
local treehash = require("@znile/engine/treehash")
local watch = require("@znile/lib/watch")
local work = require("@znile/engine/work")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HERE}/.cache/f0490-unit`

local ROOT_REG_TEXT = table.concat({
	'retired = ["tracker"]',
	"",
	"[[project]]",
	'name = "app"',
	'root = ".trackers/__root__"',
	"",
	"[[project]]",
	'name = "pickman"',
	'root = ".trackers/pickman"',
	"",
	"[[project]]",
	'name = "api"',
	'root = ".trackers/api"',
	"",
	"[[project]]",
	'name = "z-nile"',
	'root = ".trackers/z-nile"',
	"",
}, "\n")

local NO_ROOT_REG_TEXT = table.concat({
	'retired = ["tracker"]',
	"",
	"[[project]]",
	'name = "pickman"',
	'root = ".trackers/pickman"',
	"",
	"[[project]]",
	'name = "z-nile"',
	'root = ".trackers/z-nile"',
	"",
}, "\n")

local LEGACY_REG_TEXT = table.concat({
	"[[project]]",
	'name = "pickman"',
	'root = "tracker"',
	"",
	"[[project]]",
	'name = "z-nile"',
	'root = ".trackers/z-nile"',
	"",
}, "\n")

local function mustParse(text: string): projects.Registry
	local reg, err = projects.parse(text)
	if not reg then
		error(`unexpected parse error: {err}`)
	end
	return reg :: projects.Registry
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function write(dir: string, rel: string, text: string)
	local path = `{dir}/{rel}`
	fs.writeDir(string.match(path, "^(.*)/[^/]+$") :: string)
	fs.writeFile(path, text)
end

local function commit(dir: string, msg: string)
	fixture.git(dir, {
		"-c",
		"user.name=f0490-unit",
		"-c",
		"user.email=f0490-unit@example.invalid",
		"commit",
		"-qm",
		msg,
	})
end

return t.spec("f0490 root catch-all project unit & contract invariants", function(it)
	it(
		"projects: ROOT_TRACKER, isCatchAll, rootProject, shapeOk, parse validation, folderOf, and inDir",
		function()
			t.expect(projects.ROOT_TRACKER).toBe(".trackers/__root__")

			-- shapeOk accepts canonical, legacy, and __root__; rejects other dunder/nested shapes
			t.expect(projects.shapeOk(".trackers/__root__")).toBe(true)
			t.expect(projects.shapeOk(".trackers/app")).toBe(true)
			t.expect(projects.shapeOk("app/.tracker")).toBe(true)
			t.expect(projects.shapeOk("tracker")).toBe(true)
			t.expect(projects.shapeOk(".trackers/__other__")).toBe(false)
			t.expect(projects.shapeOk("__root__/.tracker")).toBe(false)
			t.expect(projects.shapeOk(".trackers/__root__/x")).toBe(false)
			t.expect(projects.shapeOk(".trackers/next")).toBe(false)
			t.expect(projects.shapeOk(".trackers/watch-passed")).toBe(false)

			-- folderOf returns nil for .trackers/__root__ and tracker, <name> for named projects
			t.expect(projects.folderOf(".trackers/__root__")).toBe(nil)
			t.expect(projects.folderOf("tracker")).toBe(nil)
			t.expect(projects.folderOf(".trackers/pickman")).toBe("pickman")
			t.expect(projects.folderOf("pickman/.tracker")).toBe("pickman")

			local reg = mustParse(ROOT_REG_TEXT)
			local rp = projects.rootProject(reg)
			t.expect(rp ~= nil).toBe(true)
			t.expect((rp :: projects.Project).name).toBe("app")
			t.expect((rp :: projects.Project).home).toBe(".")
			t.expect((rp :: projects.Project).root).toBe(".trackers/__root__")
			t.expect(projects.isCatchAll(rp :: projects.Project)).toBe(true)
			t.expect(projects.isCatchAll(projects.named(reg, "pickman") :: projects.Project)).toBe(false)

			-- No root project -> rootProject returns nil
			local noRoot = mustParse(NO_ROOT_REG_TEXT)
			t.expect(projects.rootProject(noRoot)).toBe(nil)

			-- Legacy "tracker" is NOT a catch-all rootProject
			local legacy = mustParse(LEGACY_REG_TEXT)
			t.expect(projects.rootProject(legacy)).toBe(nil)
			t.expect(projects.isCatchAll(projects.named(legacy, "pickman") :: projects.Project)).toBe(false)

			-- Negative parse validations
			local _, errDup = projects.parse(
				'[[project]]\nname = "a"\nroot = ".trackers/__root__"\n\n[[project]]\nname = "b"\nroot = ".trackers/__root__"\n'
			)
			t.expect(has(errDup or "", 'at most one project may have home "."')).toBe(true)

			local _, errMix = projects.parse(
				'[[project]]\nname = "a"\nroot = "tracker"\n\n[[project]]\nname = "b"\nroot = ".trackers/__root__"\n'
			)
			t.expect(has(errMix or "", 'at most one project may have home "."')).toBe(true)

			local _, errZn = projects.parse('[[project]]\nname = "z-nile"\nroot = ".trackers/__root__"\n')
			t.expect(has(errZn or "", "root must be")).toBe(true)

			local _, errHome =
				projects.parse('[[project]]\nname = "app"\nroot = ".trackers/__root__"\nhome = "."\n')
			t.expect(has(errHome or "", "unknown key home")).toBe(true)

			local _, errBoth = projects.parse(
				'retired = [".trackers/__root__"]\n\n[[project]]\nname = "app"\nroot = ".trackers/__root__"\n'
			)
			t.expect(has(errBoth or "", "both a root and retired")).toBe(true)

			local retiredReg, errRet = projects.parse(
				'retired = ["tracker", ".trackers/__root__"]\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			t.expect(errRet).toBe(nil)
			t.expect(retiredReg ~= nil).toBe(true)

			-- inDir precedence: named homes/roots win, .trackers parent -> nil, unowned -> catch-all root only
			local function at(r: projects.Registry, dir: string): string?
				local p = projects.inDir(r, dir)
				return if p then p.name else nil
			end
			t.expect(at(reg, "")).toBe("app")
			t.expect(at(reg, ".")).toBe("app")
			t.expect(at(reg, "docs")).toBe("app")
			t.expect(at(reg, "src/sub")).toBe("app")
			t.expect(at(reg, "z-nile-old")).toBe("app")
			t.expect(at(reg, ".trackers/__root__")).toBe("app")
			t.expect(at(reg, ".trackers/__root__/issues/f0001")).toBe("app")
			t.expect(at(reg, ".trackers")).toBe(nil)
			t.expect(at(reg, ".trackers/other")).toBe(nil)
			t.expect(at(reg, ".trackers/retired-proj")).toBe(nil)
			t.expect(at(reg, ".trackers/retired-proj/issues/f0001")).toBe(nil)
			t.expect(at(reg, "tracker")).toBe(nil)
			t.expect(at(reg, "tracker/issues")).toBe(nil)
			local regRetiredSub = mustParse(
				'retired = ["tracker", ".trackers/retired-proj", "oldproj/.tracker"]\n\n[[project]]\nname = "app"\nroot = ".trackers/__root__"\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			t.expect(at(regRetiredSub, ".trackers/retired-proj")).toBe(nil)
			t.expect(at(regRetiredSub, "oldproj/.tracker")).toBe(nil)
			t.expect(at(regRetiredSub, "oldproj/.tracker/issues")).toBe(nil)
			t.expect(at(regRetiredSub, "tracker")).toBe(nil)
			t.expect(at(regRetiredSub, "tracker/issues")).toBe(nil)
			t.expect(at(regRetiredSub, "oldproj/src")).toBe("app")
			t.expect(at(reg, "pickman")).toBe("pickman")
			t.expect(at(reg, "pickman/src")).toBe("pickman")
			t.expect(at(reg, ".trackers/pickman")).toBe("pickman")
			t.expect(at(reg, ".trackers/pickman/issues/c0001")).toBe("pickman")
			t.expect(at(reg, "z-nile/engine")).toBe("z-nile")

			-- Legacy "tracker" does NOT trigger catch-all fallback
			t.expect(at(legacy, "")).toBe(nil)
			t.expect(at(legacy, "docs")).toBe(nil)
			t.expect(at(legacy, "z-nile/engine")).toBe("z-nile")
		end
	)

	it(
		"select: forces, OLD_ROOTS gating, staticProjects, affected, and scope with and without rootHome",
		function()
			local reg = mustParse(ROOT_REG_TEXT)
			local rules = sel.rules(reg)
			t.expect(rules.rootHome).toBe("app")

			-- forces with rootHome: root HOME_FULL -> app; src/ -> nil (not z-nile); tracker/ -> z-nile
			t.expect(sel.forces(rules, ".trackers/__root__/issues/f0001/f0001.md")).toBe(nil)
			t.expect(sel.forces(rules, "zn")).toBe("all")
			t.expect(sel.forces(rules, ".luaurc")).toBe("all")
			t.expect(sel.forces(rules, "scripts/foo.luau")).toBe("all")
			t.expect(sel.forces(rules, ".claude/skills/app-arch")).toBe("z-nile")
			t.expect(sel.forces(rules, ".agents/skills.json")).toBe("z-nile")
			t.expect(sel.forces(rules, "tests/lib/helper.luau")).toBe("app")
			t.expect(sel.forces(rules, "tests/run.luau")).toBe("app")
			t.expect(sel.forces(rules, "tests/meta/arch.spec.luau")).toBe("app")
			t.expect(sel.forces(rules, "default.project.json")).toBe("app")
			t.expect(sel.forces(rules, "src/app.luau")).toBe(nil)
			t.expect(sel.forces(rules, "tests/unit/a.spec.luau")).toBe(nil)
			t.expect(sel.forces(rules, "tracker/issues/old.md")).toBe("z-nile")

			-- forces without rootHome: OLD_ROOTS still forces z-nile
			local noRootRules = sel.rules(mustParse(NO_ROOT_REG_TEXT))
			t.expect(noRootRules.rootHome).toBe(nil)
			t.expect(sel.forces(noRootRules, "src/old.luau")).toBe("z-nile")
			t.expect(sel.forces(noRootRules, "tests/old.spec.luau")).toBe("z-nile")
			t.expect(sel.forces(noRootRules, "default.project.json")).toBe("z-nile")

			-- staticProjects isolation
			t.expect(sel.staticProjects(rules, { "src/app.luau" })).toEqual({ "app" })
			t.expect(sel.staticProjects(rules, { "README.md" })).toEqual({ "app" })
			t.expect(sel.staticProjects(rules, { ".trackers/__root__/issues/f0001/f0001.md" }))
				.toEqual({ "app" })
			t.expect(sel.staticProjects(rules, { "pickman/src/p.luau" })).toEqual({ "pickman" })
			t.expect(sel.staticProjects(rules, { ".claude/skills/app-arch" })).toEqual({ "z-nile" })
			t.expect(sel.staticProjects(rules, { ".agents/skills.json" })).toEqual({ "z-nile" })
			t.expect(sel.staticProjects(rules, { ".trackers/next" })).toEqual({})
			t.expect(sel.staticProjects(rules, { ".luaurc" })).toBe("ALL")

			-- affected & scope with root vs named specs
			local rootSpec = "tests/unit/root.spec.luau"
			local pickSpec = "pickman/tests/unit/p.spec.luau"
			local rootOwn = ".trackers/__root__/issues/active/f0010/acceptance/own.spec.luau"
			local pickOwn = ".trackers/pickman/issues/active/c0010/acceptance/own.spec.luau"
			local ctx: sel.Context = {
				rules = rules,
				graph = { files = {}, deps = {}, unresolved = {}, dynamic = {} },
				inputs = {},
				places = {},
				watches = {
					[rootSpec] = { "src/app.luau" },
					[pickSpec] = { "pickman/src/p.luau" },
				},
				own = { rootOwn, pickOwn },
			}
			t.expect(sel.affected(ctx, { "src/app.luau" }, "app")).toEqual({
				rootOwn,
				rootSpec,
			})
			t.expect(sel.affected(ctx, { "src/app.luau" }, "pickman")).toEqual({
				"../" .. pickOwn,
			})
			t.expect(sel.affected(ctx, { "pickman/src/p.luau" }, "pickman")).toEqual({
				"../" .. pickOwn,
				"tests/unit/p.spec.luau",
			})
			t.expect(sel.affected(ctx, { "pickman/src/p.luau" }, "app")).toEqual({
				rootOwn,
			})

			-- scope returns app only when confined to app; ALL for shared/.claude/.agents/.trackers/next/cross-project
			local plainCtx: sel.Context = {
				rules = rules,
				graph = { files = {}, deps = {}, unresolved = {}, dynamic = {} },
				inputs = {},
				places = {},
				watches = {
					[rootSpec] = { "src/app.luau" },
					[pickSpec] = { "pickman/src/p.luau" },
				},
			}
			t.expect(sel.scope(plainCtx, { "src/app.luau" })).toBe("app")
			t.expect(sel.scope(plainCtx, { "src/app.luau", "README.md" })).toBe("app")
			t.expect(sel.scope(plainCtx, { "src/app.luau", ".trackers/__root__/issues/f0001/f0001.md" }))
				.toBe("app")
			t.expect(sel.scope(plainCtx, { "src/app.luau", ".luaurc" })).toBe("ALL")
			t.expect(sel.scope(plainCtx, { "src/app.luau", ".claude/skills/app-arch" })).toBe("ALL")
			t.expect(sel.scope(plainCtx, { "src/app.luau", ".agents/skills.json" })).toBe("ALL")
			t.expect(sel.scope(plainCtx, { "src/app.luau", ".trackers/next" })).toBe("ALL")
			t.expect(sel.scope(plainCtx, { "src/app.luau", "pickman/src/p.luau" })).toBe("ALL")
		end
	)

	it(
		"watch.forSuite classifies root tests/, .trackers/__root__/, custom named homes, game homes, and tooling",
		function()
			local reg = mustParse(ROOT_REG_TEXT)
			local mixed = {
				"app.luau",
				"src/app.luau",
				"tests/lib/helper.luau",
				"pickman/src/p.luau",
				"api/src/handler.luau",
				"z-nile/engine/projects.luau",
				"scripts/helper.luau",
				"zn",
				".luaurc",
				"rokit.toml",
				"selene.toml",
				"stylua.toml",
				".agents/skills.json",
				".claude/settings.json",
				".github/workflows/ci.yml",
				".trackers/next",
				".trackers/__root__/issues/f0001/f0001.md",
			}

			-- Catch-all root promoted and sequestered specs keep root sources only
			local wantRoot = { "app.luau", "src/app.luau", "tests/lib/helper.luau" }
			t.expect(watch.forSuite("tests/unit/root.spec.luau", mixed, reg)).toEqual(wantRoot)
			t.expect(watch.forSuite(".trackers/__root__/issues/f0001/acceptance/a.spec.luau", mixed, reg))
				.toEqual(wantRoot)
			-- 2-arg backward compatibility without reg still excludes GAME_HOME + tooling/shared
			t.expect(watch.forSuite("tests/unit/root.spec.luau", {
				"src/app.luau",
				"pickman/src/p.luau",
				"z-nile/engine/main.luau",
				"zn",
			})).toEqual({ "src/app.luau" })

			-- Custom named home (non-GAME_HOME) keeps its own home (+ arcade if registered)
			t.expect(watch.forSuite("api/tests/unit/a.spec.luau", mixed, reg))
				.toEqual({ "api/src/handler.luau" })
			t.expect(watch.forSuite(".trackers/api/issues/f0001/acceptance/a.spec.luau", mixed, reg))
				.toEqual({ "api/src/handler.luau" })

			local regWithArcade =
				mustParse(ROOT_REG_TEXT .. '[[project]]\nname = "arcade"\nroot = ".trackers/arcade"\n')
			t.expect(watch.forSuite("api/tests/unit/a.spec.luau", {
				"api/src/handler.luau",
				"arcade/src/shared/lib.luau",
				"src/app.luau",
				"pickman/src/p.luau",
			}, regWithArcade)).toEqual({
				"api/src/handler.luau",
				"arcade/src/shared/lib.luau",
			})

			-- GAME_HOME and tooling suites keep existing behavior
			t.expect(watch.forSuite("pickman/tests/unit/p.spec.luau", mixed, reg))
				.toEqual({ "pickman/src/p.luau" })
			t.expect(watch.forSuite("z-nile/tests/tooling/z.spec.luau", mixed, reg)).toEqual({
				".agents/skills.json",
				".claude/settings.json",
				".github/workflows/ci.yml",
				".luaurc",
				"app.luau",
				"rokit.toml",
				"scripts/helper.luau",
				"selene.toml",
				"stylua.toml",
				"z-nile/engine/projects.luau",
				"zn",
			})
		end
	)

	it("skills.folders maps root home to skills/ and links ../../skills/<name>", function()
		local reg = mustParse(ROOT_REG_TEXT)
		local folders = skills.folders(reg)
		t.expect(folders).toEqual({
			{ project = "z-nile", path = "z-nile/skills" },
			{ project = "app", path = "skills" },
			{ project = "pickman", path = "pickman/skills" },
			{ project = "api", path = "api/skills" },
		})
		t.expect(skills.target({ name = "app-arch", project = "app", dir = "skills/app-arch" }))
			.toBe("../../skills/app-arch")
		t.expect(has(skills.agentsManifest(folders), '"path": "skills"')).toBe(true)
	end)

	it("work.scopeName resolves root project name via registry and falls back to __root__", function()
		local reg = mustParse(ROOT_REG_TEXT)
		t.expect(work.scopeName(".trackers/__root__", reg)).toBe("app")
		t.expect(work.scopeName(".trackers/__root__")).toBe("__root__")
		t.expect(work.scopeName(".trackers/pickman", reg)).toBe("pickman")
		t.expect(work.scopeName("")).toBe("")

		local report = work.report(
			{ scope = ".trackers/__root__", rafts = {}, issues = {} },
			{ raft = "", layer = "", ticket = "", action = "none", why = "no claimable raft" },
			reg
		)
		t.expect(has(report, "no claimable raft in app")).toBe(true)
		t.expect(has(report, "in .trackers")).toBe(false)
	end)

	it("light.judgeDiff protects top-level check.sh regardless of homes list", function()
		local _, whyNil = light.judgeDiff("1\t0\tcheck.sh\n", nil)
		t.expect(whyNil ~= nil).toBe(true)
		t.expect(has(whyNil or "", "check.sh")).toBe(true)

		local _, whyDot = light.judgeDiff("1\t0\tcheck.sh\n", { ".", "z-nile" })
		t.expect(whyDot ~= nil).toBe(true)
		t.expect(has(whyDot or "", "check.sh")).toBe(true)

		local _, whyOther = light.judgeDiff("1\t0\tsrc/app.luau\n", { ".", "z-nile" })
		t.expect(whyOther).toBe(nil)
	end)

	it(
		"root prompt renders architecture.md (never ./architecture.md or .trackers/__root__/architecture.md)",
		function()
			local dir = `{BASE}/prompt`
			if fs.isDir(dir) then
				fs.removeDir(dir)
			end
			fs.writeDir(dir)
			engine.copy(TOP, dir)
			write(dir, ".gitignore", ".cache/\n.trackers/*/rafts/active/*/prompt.md\n")
			write(dir, "z-nile/projects.toml", ROOT_REG_TEXT)
			write(dir, ".trackers/next", "issue 20 start\nraft 20 start\n")
			write(
				dir,
				".trackers/__root__/issues/active/f0010/f0010.md",
				table.concat({
					"---",
					"id: f0010",
					"type: feature",
					"title: Root item",
					"slug: root-item",
					"raft: R0010",
					"depends_on: []",
					"emergent: false",
					"design: ready",
					"created: 2026-12-01",
					"status: active-x-y-z",
					"size: 20",
					"---",
					"",
					"# f0010: Root item",
					"",
					"## Design",
					"### Touched modules",
					"- `src/app.luau`",
					"",
				}, "\n")
			)
			write(dir, ".trackers/__root__/issues/active/f0010/check.sh", "#!/usr/bin/env bash\nexit 0\n")
			write(
				dir,
				".trackers/__root__/rafts/active/R0010/R0010.md",
				table.concat({
					"---",
					"id: R0010",
					"type: feature",
					"title: Root raft",
					"slug: root-raft",
					"issues: [f0010]",
					"design: ready",
					"created: 2026-12-01",
					"status: active-x-y-z",
					"---",
					"",
					"# R0010: Root raft",
					"",
					"## Theme",
					"Root theme",
					"",
					"## Order & dependencies",
					"1. f0010",
					"",
					"## Whole-raft design",
					"Root design",
					"",
				}, "\n")
			)
			write(dir, ".trackers/__root__/rafts/active/R0010/check.sh", "#!/usr/bin/env bash\nexit 0\n")
			t.expect(process.exec("git", { "init", "-q", "-b", "main", dir }).ok).toBe(true)
			fixture.git(dir, { "add", "-A" })
			commit(dir, "seed root prompt")
			local bare = `{BASE}/prompt-origin.git`
			if fs.isDir(bare) then
				fs.removeDir(bare)
			end
			t.expect(process.exec("git", { "init", "-q", "--bare", bare }).ok).toBe(true)
			fixture.git(dir, { "remote", "add", "origin", bare })
			fixture.git(dir, { "push", "-qu", "origin", "main" })

			-- Without architecture.md
			local r1 = process.exec("bash", { `{dir}/zn`, "ready", "R0010" }, { cwd = dir })
			if not r1.ok then
				error(`ready R0010 (1) failed: {r1.stdout}{r1.stderr}`)
			end
			local p1 = fs.readFile(`{dir}/.trackers/__root__/rafts/active/R0010/prompt.md`)
			t.expect(
				has(p1, "Architecture map (do not edit unless the raft design says so): `architecture.md`")
			)
				.toBe(true)
			t.expect(has(p1, "(app has no architecture.md: this project has none)")).toBe(true)
			t.expect(has(p1, "./architecture.md")).toBe(false)
			t.expect(has(p1, ".trackers/__root__/architecture.md")).toBe(false)

			-- With root architecture.md
			write(dir, "architecture.md", "# architecture\n")
			fixture.git(dir, { "add", "architecture.md" })
			commit(dir, "add root architecture")
			fixture.git(dir, { "push", "-qu", "origin", "main" })
			local r2 = process.exec("bash", { `{dir}/zn`, "ready", "R0010" }, { cwd = dir })
			if not r2.ok then
				error(`ready R0010 (2) failed: {r2.stdout}{r2.stderr}`)
			end
			local p2 = fs.readFile(`{dir}/.trackers/__root__/rafts/active/R0010/prompt.md`)
			t.expect(has(p2, "Read `architecture.md` before you change a dependency.")).toBe(true)
			t.expect(has(p2, "./architecture.md")).toBe(false)
		end
	)

	it("repo-fence scans root tests/ and top-level check.sh when a root project is registered", function()
		local dir = `{BASE}/fence-scan`
		if fs.isDir(dir) then
			fs.removeDir(dir)
		end
		fs.writeDir(dir)
		engine.copy(TOP, dir)
		write(dir, ".gitignore", ".cache/\n")
		write(dir, ".luaurc", fs.readFile(`{TOP}/.luaurc`))
		write(dir, "z-nile/.luaurc", fs.readFile(`{TOP}/z-nile/.luaurc`))
		write(dir, "z-nile/projects.toml", ROOT_REG_TEXT)
		write(dir, "z-nile/tests/run.luau", fs.readFile(`{TOP}/z-nile/tests/run.luau`))
		t.expect(process.exec("cp", { "-R", `{TOP}/z-nile/tests/lib`, `{dir}/z-nile/tests/lib` }).ok)
			.toBe(true)
		write(
			dir,
			"z-nile/tests/tooling/repo-fence.spec.luau",
			fs.readFile(`{TOP}/z-nile/tests/tooling/repo-fence.spec.luau`)
		)
		write(dir, "tests/unit/ok.spec.luau", "--!strict\nreturn { name = 'ok', cases = {} }\n")
		write(dir, "check.sh", "#!/usr/bin/env bash\nexit 0\n")
		t.expect(process.exec("git", { "init", "-q", "-b", "main", dir }).ok).toBe(true)
		fixture.git(dir, { "add", "-A" })
		commit(dir, "seed fence scan")

		local badToken = "GIT_" .. "DIR"
		-- Planted banned token in root tests/ is caught
		write(
			dir,
			"tests/unit/bad.spec.luau",
			'--!strict\nlocal _x = "' .. badToken .. '"\nreturn { name = "b", cases = {} }\n'
		)
		local r1 = process.exec(
			"lune",
			{ "run", "tests/run", "--", "--jobs", "1", "tests/tooling/repo-fence.spec.luau" },
			{ cwd = `{dir}/z-nile` }
		)
		t.expect(r1.ok).toBe(false)
		t.expect(has(r1.stdout .. r1.stderr, "tests/unit/bad.spec.luau")).toBe(true)

		-- Remove bad spec, plant banned token in top-level check.sh -> caught
		fs.removeFile(`{dir}/tests/unit/bad.spec.luau`)
		write(dir, "check.sh", `#!/usr/bin/env bash\n# {badToken}\nexit 0\n`)
		local r2 = process.exec(
			"lune",
			{ "run", "tests/run", "--", "--jobs", "1", "tests/tooling/repo-fence.spec.luau" },
			{ cwd = `{dir}/z-nile` }
		)
		t.expect(r2.ok).toBe(false)
		t.expect(has(r2.stdout .. r2.stderr, "check.sh")).toBe(true)
	end)

	it(
		"treehash: blastPaths, isTrackerEntry, and blastRadius isolate .trackers/__root__ metadata vs root source edits",
		function()
			local reg = mustParse(ROOT_REG_TEXT)
			local appPaths = treehash.blastPaths("app", reg)
			t.expect(table.find(appPaths, ".") ~= nil).toBe(true)
			t.expect(table.find(appPaths, ".trackers/") ~= nil).toBe(true)
			t.expect(table.find(appPaths, ".trackers/__root__/") ~= nil).toBe(true)

			local pickPaths = treehash.blastPaths("pickman", reg)
			t.expect(table.find(pickPaths, ".") == nil).toBe(true)
			t.expect(table.find(pickPaths, ".trackers/") ~= nil).toBe(true)
			t.expect(table.find(pickPaths, ".trackers/__root__/") ~= nil).toBe(true)

			local roots = projects.roots(reg)
			t.expect(
				treehash.isTrackerEntry(
					{ mode = "040000", kind = "tree", sha = "aa", name = ".trackers/__root__/issues" },
					roots
				)
			).toBe(true)
			t.expect(
				treehash.isTrackerEntry(
					{ mode = "040000", kind = "tree", sha = "aa", name = ".trackers/__root__/rafts" },
					roots
				)
			).toBe(true)
			t.expect(treehash.isTrackerEntry({
				mode = "100644",
				kind = "blob",
				sha = "aa",
				name = ".trackers/__root__/tributaries.toml",
			}, roots)).toBe(true)
			t.expect(treehash.isTrackerEntry({
				mode = "100644",
				kind = "blob",
				sha = "aa",
				name = ".trackers/__root__/model-consent.md",
			}, roots)).toBe(true)
			t.expect(
				treehash.isTrackerEntry(
					{ mode = "100644", kind = "blob", sha = "aa", name = ".trackers/__root__/unexpected.txt" },
					roots
				)
			).toBe(false)

			-- Real git tree digest isolation
			local dir = `{BASE}/treehash`
			if fs.isDir(dir) then
				fs.removeDir(dir)
			end
			fs.writeDir(dir)
			write(dir, "z-nile/projects.toml", ROOT_REG_TEXT)
			write(dir, "src/app.luau", "--!strict\nreturn { v = 1 }\n")
			write(dir, "pickman/src/p.luau", "--!strict\nreturn { p = 1 }\n")
			write(dir, ".trackers/__root__/issues/f0001/f0001.md", "v1\n")
			write(dir, ".trackers/pickman/issues/f0002/f0002.md", "v1\n")
			write(dir, ".trackers/z-nile/issues/c0003/c0003.md", "v1\n")
			t.expect(process.exec("git", { "init", "-q", "-b", "main", dir }).ok).toBe(true)
			fixture.git(dir, { "add", "-A" })
			commit(dir, "v1")

			local function gitIn(args: { string }): (boolean, string)
				local r = process.exec("git", args, { cwd = dir })
				return r.ok, r.stdout
			end
			local app1 = treehash.blastRadius("HEAD", "app", reg, nil, gitIn)
			local pick1 = treehash.blastRadius("HEAD", "pickman", reg, nil, gitIn)
			t.expect(app1 ~= nil).toBe(true)
			t.expect(pick1 ~= nil).toBe(true)

			-- Tracker edit under .trackers/__root__/issues/ changes neither digest
			write(dir, ".trackers/__root__/issues/f0001/f0001.md", "v2\n")
			fixture.git(dir, { "add", "-A" })
			commit(dir, "root tracker edit")
			t.expect(treehash.blastRadius("HEAD", "app", reg, nil, gitIn)).toBe(app1)
			t.expect(treehash.blastRadius("HEAD", "pickman", reg, nil, gitIn)).toBe(pick1)

			-- Root source edit invalidates app (wholeRepo) without invalidating pickman
			write(dir, "src/app.luau", "--!strict\nreturn { v = 2 }\n")
			fixture.git(dir, { "add", "-A" })
			commit(dir, "root source edit")
			t.expect(treehash.blastRadius("HEAD", "app", reg, nil, gitIn) ~= app1).toBe(true)
			t.expect(treehash.blastRadius("HEAD", "pickman", reg, nil, gitIn)).toBe(pick1)
		end
	)

	it("CLI new and list scope root catch-all vs named projects accurately (printing titles)", function()
		local dir = `{BASE}/cli-list`
		if fs.isDir(dir) then
			fs.removeDir(dir)
		end
		fs.writeDir(dir)
		engine.copy(TOP, dir)
		write(dir, ".gitignore", ".cache/\n")
		write(dir, "z-nile/projects.toml", ROOT_REG_TEXT)
		write(dir, ".trackers/next", "issue 10 start\nraft 10 start\n")
		write(dir, ".trackers/__root__/issues/.gitkeep", "")
		write(dir, ".trackers/pickman/issues/.gitkeep", "")
		write(dir, ".trackers/z-nile/issues/.gitkeep", "")
		write(dir, "pickman/src/p.luau", "--!strict\nreturn {}\n")
		write(dir, "docs/guide.md", "# guide\n")
		t.expect(process.exec("git", { "init", "-q", "-b", "main", dir }).ok).toBe(true)
		fixture.git(dir, { "add", "-A" })
		commit(dir, "seed cli-list")

		local function znIn(cwdRel: string, args: { string }): (boolean, string)
			local cwd = if cwdRel == "" then dir else `{dir}/{cwdRel}`
			local argv = { `{dir}/zn` }
			for _, a in args do
				table.insert(argv, a)
			end
			local r = process.exec("bash", argv, { cwd = cwd, env = { PICKMAN_PUBLISH = "0" } })
			return r.ok, r.stdout .. r.stderr
		end

		t.expect((znIn("", { "new", "issue", "f", "from-root", "--desc", "root" }))).toBe(true)
		t.expect((znIn("docs", { "new", "issue", "f", "from-docs", "--desc", "docs" }))).toBe(true)
		t.expect((znIn("pickman", { "new", "issue", "f", "from-pickman", "--desc", "pick" }))).toBe(true)
		t.expect((znIn("z-nile", { "new", "issue", "c", "from-znile", "--desc", "zn" }))).toBe(true)

		local okAll, outAll = znIn("", { "list" })
		t.expect(okAll).toBe(true)
		t.expect(has(outAll, "From root")).toBe(true)
		t.expect(has(outAll, "From docs")).toBe(true)
		t.expect(has(outAll, "From pickman")).toBe(true)
		t.expect(has(outAll, "From znile")).toBe(true)

		local okDocs, outDocs = znIn("docs", { "list" })
		t.expect(okDocs).toBe(true)
		t.expect(has(outDocs, "From root")).toBe(true)
		t.expect(has(outDocs, "From docs")).toBe(true)
		t.expect(has(outDocs, "From pickman")).toBe(false)

		local okPick, outPick = znIn("pickman", { "list" })
		t.expect(okPick).toBe(true)
		t.expect(has(outPick, "From pickman")).toBe(true)
		t.expect(has(outPick, "From root")).toBe(false)

		-- roots --luau-dirs does not spuriously emit root project's name ("app") as a folder
		write(dir, "app/unrelated.luau", "--!strict\nreturn {}\n")
		local rDirs = process.exec("lune", { "run", "z-nile/roots", "--", "--luau-dirs" }, { cwd = dir })
		t.expect(rDirs.ok).toBe(true)
		local hasAppDir = false
		for tok in string.gmatch(rDirs.stdout, "%S+") do
			if tok == "app" then
				hasAppDir = true
			end
		end
		t.expect(hasAppDir).toBe(false)

		-- ./zn work next at repo root stays repo-wide (not scoped to "app"), while inside docs/ scopes to "app"
		local okWorkRoot, outWorkRoot = znIn("", { "work", "next" })
		t.expect(okWorkRoot).toBe(true)
		t.expect(has(outWorkRoot, "in app")).toBe(false)
		local okWorkDocs, outWorkDocs = znIn("docs", { "work", "next" })
		t.expect(okWorkDocs).toBe(true)
		t.expect(has(outWorkDocs, "in app")).toBe(true)
	end)

	it(
		"promote-check succeeds for a root catch-all project without tests/run.luau, tests/meta, or tests/",
		function()
			local dir = `{BASE}/promote-root`
			if fs.isDir(dir) then
				fs.removeDir(dir)
			end
			fs.writeDir(dir)
			engine.copy(TOP, dir)
			write(dir, ".gitignore", ".cache/\n")
			write(dir, ".luaurc", fs.readFile(`{TOP}/.luaurc`))
			write(dir, "z-nile/.luaurc", fs.readFile(`{TOP}/z-nile/.luaurc`))
			write(dir, "z-nile/projects.toml", ROOT_REG_TEXT)
			write(dir, "z-nile/tests/run.luau", fs.readFile(`{TOP}/z-nile/tests/run.luau`))
			t.expect(process.exec("cp", { "-R", `{TOP}/z-nile/tests/lib`, `{dir}/z-nile/tests/lib` }).ok)
				.toBe(true)
			local isoRel = "tests/" .. "acceptance/" .. renamed.id("c0049") .. "/spec-isolation.spec.luau"
			write(dir, `z-nile/{isoRel}`, fs.readFile(`{TOP}/z-nile/{isoRel}`))
			write(dir, ".trackers/next", "issue 20 start\nraft 20 start\n")
			write(
				dir,
				".trackers/__root__/issues/f0010/f0010.md",
				"---\nid: f0010\ntype: feature\ntitle: Root item\nslug: root-item\ndesign: ready\ncreated: 2026-12-01\n---\n"
			)
			write(dir, ".trackers/__root__/issues/f0010/check.sh", "#!/usr/bin/env bash\nexit 0\n")
			t.expect(process.exec("git", { "init", "-q", "-b", "main", dir }).ok).toBe(true)
			fixture.git(dir, { "add", "-A" })
			commit(dir, "seed promote-root")

			-- No root tests/ directory and no acceptance specs -> succeeds cleanly
			local rEmpty = process.exec(
				"bash",
				{ `{dir}/zn`, "promote-check", "f0010" },
				{ cwd = dir, env = { PICKMAN_PUBLISH = "0" } }
			)
			t.expect(rEmpty.ok).toBe(true)
			t.expect(has(rEmpty.stdout .. rEmpty.stderr, "promote-check OK")).toBe(true)

			-- With an acceptance spec but still no root tests/run.luau or tests/meta/architecture.spec.luau
			write(
				dir,
				".trackers/__root__/issues/f0010/acceptance/ok.spec.luau",
				"--!strict\nreturn { name = 'ok', cases = {} }\n"
			)
			local rSpec = process.exec(
				"bash",
				{ `{dir}/zn`, "promote-check", "f0010" },
				{ cwd = dir, env = { PICKMAN_PUBLISH = "0" } }
			)
			t.expect(rSpec.ok).toBe(true)
			t.expect(has(rSpec.stdout .. rSpec.stderr, "promote-check OK")).toBe(true)
		end
	)

	it(
		"watchcmd: watch-bootstrap resolves root tests/lib/ requires, excludes root skills/ literals, and falls back to root src/",
		function()
			local dir = `{BASE}/watchcmd-root`
			if fs.isDir(dir) then
				fs.removeDir(dir)
			end
			fs.writeDir(dir)
			engine.copy(TOP, dir)
			write(dir, ".gitignore", ".cache/\n")
			write(dir, ".luaurc", fs.readFile(`{TOP}/.luaurc`))
			write(dir, "z-nile/projects.toml", ROOT_REG_TEXT)
			write(dir, ".trackers/next", "issue 20 start\nraft 20 start\n")
			write(dir, "api/src/a.luau", "--!strict\nreturn { api = 1 }\n")
			write(dir, "api/src/b.luau", "--!strict\nreturn { api = 2 }\n")
			write(dir, "src/app.luau", "--!strict\nreturn { app = 1 }\n")
			write(dir, "tests/lib/helper.luau", "--!strict\nreturn { ok = true }\n")
			write(dir, "skills/app-arch/SKILL.md", "---\nname: app-arch\ndescription: root arch\n---\n")
			t.expect(process.exec("git", { "init", "-q", "-b", "main", dir }).ok).toBe(true)
			fixture.git(dir, { "add", "-A" })
			commit(dir, "seed root sources before specs")

			-- Second commit adds only specs so addingCommit yields no source files and exercises keepResolved, literalSources, and homeOf
			local reqWord = "req" .. "uire"
			write(
				dir,
				"tests/unit/req-only.spec.luau",
				`--!strict\nlocal _h = {reqWord}("../lib/helper")\nreturn \{ name = "req", cases = \{\} \}\n`
			)
			write(
				dir,
				"tests/unit/fallback-only.spec.luau",
				'--!strict\nlocal _doc = "skills/app-arch/SKILL.md"\nreturn { name = "fb", cases = {} }\n'
			)
			write(
				dir,
				"api/tests/unit/api-req.spec.luau",
				`--!strict\nlocal _a = {reqWord}("../../src/b")\nreturn \{ name = "api", cases = \{\} \}\n`
			)
			fixture.git(dir, { "add", "-A" })
			commit(dir, "add specs only")

			local r = process.exec(
				"bash",
				{ `{dir}/zn`, "watch-bootstrap" },
				{ cwd = dir, env = { PICKMAN_PUBLISH = "0" } }
			)
			t.expect(r.ok).toBe(true)

			local reqWatch = fs.readFile(`{dir}/tests/unit/req-only.watch.txt`)
			t.expect(has(reqWatch, "tests/lib/helper.luau")).toBe(true)

			local fbWatch = fs.readFile(`{dir}/tests/unit/fallback-only.watch.txt`)
			t.expect(has(fbWatch, "skills/app-arch/SKILL.md")).toBe(false)
			t.expect(has(fbWatch, "src/app.luau")).toBe(true)

			local apiWatch = fs.readFile(`{dir}/api/tests/unit/api-req.watch.txt`)
			t.expect(has(apiWatch, "api/src/b.luau")).toBe(true)
		end
	)

	it("cleans up", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		t.expect(fs.isDir(BASE)).toBe(false)
	end)
end)
