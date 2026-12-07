--!strict
-- Unit specs for z-nile/engine/goreach.luau and z-nile/engine/gostatus.luau (c0447).
local goreach = require("@znile/engine/goreach")
local gostatus = require("@znile/engine/gostatus")
local projects = require("@znile/engine/projects")
local t = require("@tests/lib/t")

local REQ = "req" .. "uire"
local AT = "@"

local function baseRegistry(): projects.Registry
	return {
		projects = {
			{ name = "pickman", root = ".trackers/pickman", home = "pickman" },
			{ name = "z-nile", root = ".trackers/z-nile", home = "z-nile" },
		},
		retired = { "tracker" },
	}
end

local function baseAliases(): { [string]: { [string]: string } }
	return {
		["."] = { tests = "z-nile/tests", scripts = "scripts", znile = "z-nile" },
		["z-nile"] = { tests = "z-nile/tests", scripts = "scripts", znile = "z-nile" },
		pickman = { tests = "pickman/tests", scripts = "pickman/scripts", znile = "z-nile" },
	}
end

local function baseFiles(): { [string]: string }
	return {
		["z-nile/engine/main.luau"] = "--!strict\nlocal cmd = {}\nfunction cmd.list() end\ncmd['go-status'] = function() end\nreturn cmd\n",
		["z-nile/engine/alpha.luau"] = "--!strict\nreturn { ok = true }\n",
		["z-nile/lib/graph.luau"] = "--!strict\nreturn {}\n",
		["scripts/shim.luau"] = "--!strict\nreturn " .. REQ .. '("' .. AT .. 'znile/engine/alpha")\n',
		["pickman/scripts/lib/beta.luau"] = "--!strict\nreturn {}\n",
		["z-nile/go/cmd/zn/commands.go"] = 'package main\n\nvar nativeGoCommands = []string{\n\t"init",\n\t"version",\n}\n',
		["z-nile/tests/lib/t.luau"] = "--!strict\nreturn {}\n",
		["z-nile/tests/lib/live.luau"] = "--!strict\nreturn {}\n",
	}
end

local function has(list: { string }, needle: string): boolean
	for _, s in list do
		if string.find(s, needle, 1, true) ~= nil then
			return true
		end
	end
	return false
end

return t.spec("goreach and gostatus", function(it)
	it("isEngineLuau includes only .luau under z-nile/engine/, z-nile/lib/, and scripts/", function()
		t.expect(goreach.isEngineLuau("z-nile/engine/main.luau")).toBe(true)
		t.expect(goreach.isEngineLuau("z-nile/engine/cmd/list.luau")).toBe(true)
		t.expect(goreach.isEngineLuau("z-nile/lib/graph.luau")).toBe(true)
		t.expect(goreach.isEngineLuau("scripts/affected.luau")).toBe(true)
		t.expect(goreach.isEngineLuau("scripts/tracker/x.luau")).toBe(true)

		t.expect(goreach.isEngineLuau("z-nile/tests/run.luau")).toBe(false)
		t.expect(goreach.isEngineLuau("z-nile/lib/bounded.pl")).toBe(false)
		t.expect(goreach.isEngineLuau("z-nile/check.sh")).toBe(false)
		t.expect(goreach.isEngineLuau("pickman/src/A.luau")).toBe(false)
		t.expect(goreach.isEngineLuau("pickman/scripts/lib/beta.luau")).toBe(false)
		t.expect(goreach.isEngineLuau("z-nile/engine/readme.md")).toBe(false)
	end)

	it("specTrees and helperDirs cover standard projects and root catch-all projects", function()
		local reg: projects.Registry = {
			projects = {
				{ name = "app", root = ".trackers/__root__", home = "." },
				{ name = "pickman", root = ".trackers/pickman", home = "pickman" },
				{ name = "z-nile", root = ".trackers/z-nile", home = "z-nile" },
			},
			retired = {},
		}
		local trees = goreach.specTrees(reg)
		local names: { string } = {}
		for _, tr in trees do
			table.insert(names, tr.dir)
		end
		t.expect(table.find(names, "z-nile/tests/tooling") ~= nil).toBe(true)
		t.expect(table.find(names, "z-nile/tests/acceptance") ~= nil).toBe(true)
		t.expect(table.find(names, "z-nile/tests/meta") ~= nil).toBe(true)
		t.expect(table.find(names, "tests") ~= nil).toBe(true)
		t.expect(table.find(names, "pickman/tests") ~= nil).toBe(true)
		t.expect(table.find(names, ".trackers/__root__") ~= nil).toBe(true)
		t.expect(table.find(names, ".trackers/pickman") ~= nil).toBe(true)
		t.expect(table.find(names, ".trackers/z-nile") ~= nil).toBe(true)

		local helpers = goreach.helperDirs(reg)
		local hdirs: { string } = {}
		for _, h in helpers do
			table.insert(hdirs, h.dir)
		end
		t.expect(table.find(hdirs, "z-nile/tests/lib") ~= nil).toBe(true)
		t.expect(table.find(hdirs, "tests/lib") ~= nil).toBe(true)
		t.expect(table.find(hdirs, "pickman/tests/lib") ~= nil).toBe(true)
	end)

	it("scanStrings extracts all Luau string forms and ignores comments", function()
		local src = table.concat({
			'-- "ignored in line comment"',
			"--[=[ 'ignored in long comment' ]=]",
			'local a = "hello\\"world"',
			"local b = 'single'",
			"local c = `back{x}tick`",
			"local d = [=[long [[nested]] string]=]",
		}, "\n")
		local toks = goreach.scanStrings(src)
		t.expect(#toks).toBe(4)
		t.expect(toks[1].text).toBe('hello\\"world')
		t.expect(toks[1].line).toBe(3)
		t.expect(toks[2].text).toBe("single")
		t.expect(toks[2].line).toBe(4)
		t.expect(toks[3].text).toBe("back{x}tick")
		t.expect(toks[3].line).toBe(5)
		t.expect(toks[4].text).toBe("long [[nested]] string")
		t.expect(toks[4].line).toBe(6)
	end)

	it("scanRequires finds static requires and marks dynamic requires", function()
		local src = table.concat({
			"-- " .. REQ .. '("commented/out")',
			'local s = "' .. REQ .. "('in-string')\"",
			"local a = " .. REQ .. '("@tests/lib/t")',
			"local b = " .. REQ .. " './helper'",
			"local ok, c = pcall(" .. REQ .. ', "@znile/lib/graph")',
			"local d = " .. REQ .. "(modPath)",
			"local ok2, e = pcall(" .. REQ .. ", dynPath)",
		}, "\n")
		local refs = goreach.scanRequires(src)
		t.expect(#refs).toBe(5)
		t.expect(refs[1]).toEqual({ spec = "@tests/lib/t", dynamic = false, line = 3 })
		t.expect(refs[2]).toEqual({ spec = "./helper", dynamic = false, line = 4 })
		t.expect(refs[3]).toEqual({ spec = "@znile/lib/graph", dynamic = false, line = 5 })
		t.expect(refs[4].dynamic).toBe(true)
		t.expect(refs[4].line).toBe(6)
		t.expect(refs[5].dynamic).toBe(true)
		t.expect(refs[5].line).toBe(7)
	end)

	it(
		"scanRuntimeLoads catches dynamic require, concat, interpolation, format, and hostile module expr",
		function()
			local p1 = goreach.scanRuntimeLoads("local x = " .. REQ .. "(name)\n")
			t.expect(#p1).toBe(1)

			local p2 = goreach.scanRuntimeLoads('local x = "' .. AT .. 'znile/engine/" .. name\n')
			t.expect(#p2).toBe(1)

			local p3 = goreach.scanRuntimeLoads("local x = `" .. AT .. "znile/lib/{name}`\n")
			t.expect(#p3).toBe(1)

			local p4 = goreach.scanRuntimeLoads('local x = string.format("' .. AT .. 'scripts/%s", name)\n')
			t.expect(#p4).toBe(1)

			local hostileBad = "local hostile = " .. REQ .. '("./hostile")\nlocal c = { module = dynVar }\n'
			local p5 = goreach.scanRuntimeLoads(hostileBad)
			t.expect(#p5).toBe(1)

			local p5Allowed = goreach.scanRuntimeLoads(hostileBad, true)
			t.expect(#p5Allowed).toBe(0)

			local hostileGood = table.concat({
				"local hostile = " .. REQ .. '("./hostile")',
				"local module = dynVar",
				"local t1 = { module = nil }",
				'local t2 = { module = "' .. AT .. 'znile/engine/alpha" }',
				"t1.module = dynVar",
			}, "\n")
			t.expect(#goreach.scanRuntimeLoads(hostileGood)).toBe(0)
		end
	)

	it("namedAliases extracts only engine aliases and exact z-nile/engine/main", function()
		local src = table.concat({
			"-- " .. AT .. "znile/engine/commented",
			'local a = "' .. AT .. 'znile/engine/alpha"',
			'local b = "' .. AT .. 'znile/lib/graph.luau"',
			'local c = "' .. AT .. 'scripts/lib/beta"',
			'local d = "lune run z-nile/engine/main -- list"',
			'local e = "z-nile/engine/main.luau"',
			'local f = "z-nile/engine/nonexistent-fixture-data.luau"',
			'local g = "z-nile/lib/bounded.pl"',
			'local h = "z-nile/engine/main2"',
		}, "\n")
		local found = goreach.namedAliases(src)
		t.expect(found).toEqual({
			AT .. "scripts/lib/beta",
			AT .. "znile/engine/alpha",
			AT .. "znile/lib/graph.luau",
			"z-nile/engine/main",
		})
		t.expect(goreach.namedAliases('local h = "z-nile/engine/main2"\nlocal p = "z-nile/lib/bounded.pl"'))
			.toEqual({})
	end)

	it("parseLuauCommands handles both pre-c0441 and post-c0441 forms plus bounded.pl", function()
		local pre = table.concat({
			"local cmd = {}",
			"--[=[",
			'cmd["commented-out"] = function() end',
			"]=]",
			"function cmd.list() end",
			'cmd["go-status"] = function() end',
			"cmd.audit = function() end",
		}, "\n")
		t.expect(goreach.parseLuauCommands(pre, true)).toEqual({ "audit", "go-status", "list", "run" })
		t.expect(goreach.parseLuauCommands(pre, false)).toEqual({ "audit", "go-status", "list" })

		local post = table.concat({
			"local DISPATCH = {",
			"\tlist = function() return " .. REQ .. '("./cmd/list") end,',
			'\t["go-status"] = function() return ' .. REQ .. '("./cmd/go-status") end,',
			"}",
		}, "\n")
		t.expect(goreach.parseLuauCommands(post, false)).toEqual({ "go-status", "list" })
	end)

	it("parseGoCommands reads nativeGoCommands entries", function()
		local src = table.concat({
			"package main",
			'var other = "ignored"',
			"var nativeGoCommands = []string{",
			'\t// "commented-line",',
			'\t/* "commented-block", */',
			'\t"app",',
			'\t"version",',
			"}",
			'var after = "also-ignored"',
		}, "\n")
		t.expect(goreach.parseGoCommands(src)).toEqual({ "app", "version" })
	end)

	it("parseTrackerDocMeta reads frontmatter and Touched modules stripping HTML comments", function()
		local doc = table.concat({
			"---",
			"id: c0100",
			"status: prepared-a-b-c",
			"design: ready",
			"depends_on: [c0090, c0091]",
			"---",
			"",
			"### Touched modules",
			"<!-- ignore `z-nile/engine/commented.luau` -->",
			"- `z-nile/engine/newmod.luau`",
			"- `z-nile/engine/cmd/`",
			"",
			"### Next section",
			"- `z-nile/engine/outside.luau`",
		}, "\n")
		local meta = goreach.parseTrackerDocMeta(doc)
		t.expect(meta.closed).toBe(false)
		t.expect(meta.design).toBe("ready")
		t.expect(meta.deps).toEqual({ "c0090", "c0091" })
		t.expect(meta.touched).toEqual({ "z-nile/engine/newmod.luau", "z-nile/engine/cmd/" })
	end)

	it("analyze classifies trees, helpers, bothFormSpecs, tracker policies, and dual commands", function()
		local files = baseFiles()
		files["z-nile/tests/lib/h1.luau"] = "--!strict\nreturn "
			.. REQ
			.. '("'
			.. AT
			.. 'znile/engine/alpha")\n'
		files["z-nile/tests/lib/h2.luau"] = "--!strict\nreturn " .. REQ .. '("@tests/lib/h1")\n'
		files["z-nile/tests/tooling/both.spec.luau"] = "--!strict\nlocal _ = "
			.. REQ
			.. '("@tests/lib/h1")\nlocal __ = "'
			.. AT
			.. 'znile/engine/alpha"\nreturn {}\n'
		files["z-nile/tests/tooling/helper-only.spec.luau"] = "--!strict\nreturn "
			.. REQ
			.. '("@tests/lib/h2")\n'
		files["z-nile/tests/tooling/clean-zn.spec.luau"] = "--!strict\nlocal fixture = "
			.. REQ
			.. '("@tests/lib/t")\nlocal r = fixture.exec(".", "./zn", { "list" })\nreturn r\n'
		files["z-nile/tests/tooling/live-clean.spec.luau"] = "--!strict\nlocal live = "
			.. REQ
			.. '("@tests/lib/live")\nlocal r = live.exec(".", "./zn", { "live" })\nreturn r\n'
		files["z-nile/tests/tooling/prose-only.spec.luau"] = "--!strict\nlocal _ = "
			.. REQ
			.. '("@tests/lib/t")\nlocal note = "run ./zn list"\nreturn note\n'
		files["pickman/tests/acceptance/c0064/plan.spec.luau"] = "--!strict\nreturn "
			.. REQ
			.. '("'
			.. AT
			.. 'scripts/lib/beta")\n'
		files[".trackers/z-nile/issues/c0200/acceptance/helper.luau"] = "--!strict\nreturn "
			.. REQ
			.. '("'
			.. AT
			.. 'znile/engine/future")\n'
		files[".trackers/z-nile/issues/c0200/acceptance/planned.spec.luau"] = "--!strict\nreturn "
			.. REQ
			.. '("./helper")\n'

		local res = goreach.analyze({
			registry = baseRegistry(),
			files = files,
			aliasesByHome = baseAliases(),
			baseEngineFiles = { ["z-nile/engine/alpha.luau"] = true },
			trackerMeta = {
				[".trackers/z-nile/issues/c0200"] = {
					closed = false,
					design = "ready",
					deps = {},
					touched = { "z-nile/engine/future.luau" },
				},
			},
			hasBoundedPl = true,
		})

		t.expect(#res.problems).toBe(0)
		local tooling: goreach.TreeCounts? = nil
		for _, tr in res.trees do
			if tr.name == "z-nile/tests/tooling" then
				tooling = tr
			end
		end
		t.assert(tooling ~= nil, "missing tooling tree")
		-- both.spec counts once in naming; helper-only in throughHelper; clean-zn, live-clean, prose-only are clean
		t.expect((tooling :: goreach.TreeCounts).total).toBe(5)
		t.expect((tooling :: goreach.TreeCounts).naming).toBe(1)
		t.expect((tooling :: goreach.TreeCounts).throughHelper).toBe(1)
		t.expect((tooling :: goreach.TreeCounts).clean).toBe(3)

		t.expect(res.bothFormSpecs).toEqual({ "z-nile/tests/tooling/clean-zn.spec.luau" })
		t.expect(#res.namingHelpers).toBe(2)
		t.expect(res.namingHelpers[1].file).toBe(".trackers/z-nile/issues/c0200/acceptance/helper.luau")
		t.expect(res.namingHelpers[2].file).toBe("z-nile/tests/lib/h1.luau")
		t.expect(#res.throughHelpers).toBe(1)
		t.expect(res.throughHelpers[1].file).toBe("z-nile/tests/lib/h2.luau")

		local formatted = gostatus.format(res)
		t.expect(string.find(formatted, "Commands (2 Go, 3 Luau):", 1, true) ~= nil).toBe(true)
		t.expect(string.find(formatted, "run  Luau  (perl: bounded.pl)", 1, true) ~= nil).toBe(true)
		t.expect(string.find(formatted, "Engine Luau lines:", 1, true) ~= nil).toBe(true)
		t.expect(string.find(formatted, "Specs reaching engine Luau:", 1, true) ~= nil).toBe(true)
		t.expect(string.find(formatted, "Helpers naming engine Luau (2):", 1, true) ~= nil).toBe(true)
		t.expect(
			string.find(formatted, "Helpers reaching engine Luau through another helper (1):", 1, true) ~= nil
		)
			.toBe(true)

		-- Dual command triggers a problem
		files["z-nile/go/cmd/zn/commands.go"] =
			'package main\n\nvar nativeGoCommands = []string{\n\t"list",\n\t"version",\n}\n'
		local dual = goreach.analyze({
			registry = baseRegistry(),
			files = files,
			aliasesByHome = baseAliases(),
			hasBoundedPl = false,
		})
		t.expect(has(dual.problems, "list")).toBe(true)
	end)

	it(
		"analyze blocks unconditionally on missing targets in done/ specs even when declared in Touched modules",
		function()
			local files = baseFiles()
			files["z-nile/engine/alpha.luau"] = nil
			files["scripts/shim.luau"] = nil
			files[".trackers/z-nile/issues/done/c0088/experiments/probe.spec.luau"] = "--!strict\nreturn "
				.. REQ
				.. '("'
				.. AT
				.. 'znile/engine/alpha")\n'
			local res = goreach.analyze({
				registry = baseRegistry(),
				files = files,
				aliasesByHome = baseAliases(),
				baseEngineFiles = {},
				trackerMeta = {
					[".trackers/z-nile/issues/done/c0088"] = {
						closed = false,
						design = "ready",
						deps = {},
						touched = { "z-nile/engine/alpha.luau" },
					},
				},
				hasBoundedPl = false,
			})
			t.expect(has(res.problems, "z-nile/engine/alpha.luau")).toBe(true)
			t.expect(has(res.problems, "probe.spec.luau")).toBe(true)
		end
	)
end)
