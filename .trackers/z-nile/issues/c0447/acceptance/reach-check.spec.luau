--!strict
-- c0447 AC1: `lune run z-nile/reach-check` computes the transitive reach of every spec and helper
-- across all registered spec trees, fails when any reaches a missing engine Luau path (including string-only
-- helper references, game project specs, game @scripts/ specs, transitive helper chains, sibling non-tests/lib
-- helpers, .trackers/**/done/ specs, and deleted modules reached by open tracker specs), fails on untraceable
-- run-time loads, fails when a command has both Luau and Go live implementations, and passes on clean trees
-- (including closed backlog items whose planned modules never existed).
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/c0447-reach.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0447-reach`
local REQ = "req" .. "uire"
local AT = "@"

local function alias(kind: string, name: string): string
	return AT .. kind .. "/" .. name
end

local function reqSpec(target: string): string
	return "--!strict\nlocal _ = " .. REQ .. '("' .. target .. '")\nreturn {}\n'
end

local function write(root: string, rel: string, text: string)
	local full = `{root}/{rel}`
	local dir = string.match(full, "^(.*)/[^/]+$")
	if dir then
		fs.writeDir(dir)
	end
	fs.writeFile(full, text)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function makeFixture(name: string, withGit: boolean?): string
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	write(
		dir,
		".luaurc",
		'{\n  "languageMode": "strict",\n  "aliases": {\n    "tests": "./z-nile/tests",\n    "scripts": "./scripts",\n    "znile": "./z-nile"\n  }\n}\n'
	)
	write(dir, "z-nile/.luaurc", '{\n  "languageMode": "strict",\n  "aliases": { "tests": "./tests" }\n}\n')
	write(
		dir,
		"pickman/.luaurc",
		'{\n  "languageMode": "strict",\n  "aliases": { "tests": "./tests", "scripts": "./scripts", "znile": "../z-nile" }\n}\n'
	)
	write(
		dir,
		"z-nile/projects.toml",
		table.concat({
			"[[project]]",
			'name = "pickman"',
			'root = ".trackers/pickman"',
			"",
			"[[project]]",
			'name = "z-nile"',
			'root = ".trackers/z-nile"',
			"",
		}, "\n")
	)
	write(dir, "z-nile/engine/main.luau", "--!strict\nlocal cmd = {}\nfunction cmd.list() end\nreturn cmd\n")
	write(dir, "z-nile/engine/alpha.luau", "--!strict\nreturn { ok = true }\n")
	write(dir, "z-nile/lib/graph.luau", "--!strict\nreturn { build = function() end }\n")
	write(
		dir,
		"scripts/tracker/alpha.luau",
		"--!strict\nreturn " .. REQ .. '("' .. alias("znile/engine", "alpha") .. '")\n'
	)
	write(dir, "pickman/scripts/lib/beta.luau", "--!strict\nreturn { plan = function() end }\n")
	write(
		dir,
		"z-nile/go/cmd/zn/commands.go",
		'package main\n\nvar nativeGoCommands = []string{\n\t"version",\n}\n'
	)
	write(dir, "z-nile/tests/lib/t.luau", "--!strict\nreturn {}\n")
	write(dir, "z-nile/tests/tooling/clean.spec.luau", reqSpec("@tests/lib/t"))
	write(dir, "z-nile/tests/acceptance/c0001/ok.spec.luau", reqSpec("@tests/lib/t"))
	write(dir, "z-nile/tests/meta/ok.spec.luau", reqSpec("@tests/lib/t"))
	write(dir, "pickman/tests/acceptance/c0064/beta.spec.luau", reqSpec(alias("scripts", "lib/beta")))
	if withGit then
		local r = process.exec("git", { "init", "-q", "-b", "main" }, { cwd = dir })
		t.assert(r.ok, `git init failed: {r.stderr}`)
		fixture.git(dir, { "config", "user.name", "c0447" })
		fixture.git(dir, { "config", "user.email", "c0447@example.invalid" })
		fixture.git(dir, { "add", "-A" })
		fixture.git(dir, { "commit", "-q", "-m", "seed" })
	end
	return dir
end

local function reachCheck(dir: string, extraArgs: { string }?): process.ExecResult
	local args = { "run", `{TOP}/z-nile/reach-check`, "--", "--root", dir }
	if extraArgs then
		for _, a in extraArgs do
			table.insert(args, a)
		end
	end
	return process.exec("lune", args, { cwd = TOP })
end

return t.spec("c0447 reach check", function(it)
	it("passes on the real repository", function()
		local r = process.exec("lune", { "run", "z-nile/reach-check" }, { cwd = TOP })
		t.assert(r.ok, `reach-check failed on real repo (code {r.code}):\n{r.stderr}{r.stdout}`)
		t.expect(trim(r.stderr)).toBe("")
	end)

	it(
		"passes on a clean fixture including existing game @scripts/ targets, existing done/ targets, and closed backlog items",
		function()
			local dir = makeFixture("clean")
			write(
				dir,
				".trackers/z-nile/issues/c0099/c0099.md",
				"---\nid: c0099\ntype: chore\nstatus: closed-done-gone-here\ndesign: ready\n---\n"
			)
			write(
				dir,
				".trackers/z-nile/issues/c0099/acceptance/old.spec.luau",
				reqSpec(alias("znile/engine", "retired_mod"))
			)
			write(
				dir,
				".trackers/z-nile/issues/done/c0088/c0088.md",
				"---\nid: c0088\ntype: chore\nstatus: active-pink-silver-brisk\ndesign: ready\n---\n"
			)
			write(
				dir,
				".trackers/z-nile/issues/done/c0088/experiments/probe.spec.luau",
				reqSpec(alias("znile/engine", "alpha"))
			)
			write(
				dir,
				"z-nile/tests/tooling/fixture-data.spec.luau",
				'--!strict\nlocal sample = "z-nile/engine/nonexistent-fixture-data.luau"\nreturn { sample = sample }\n'
			)
			local r = reachCheck(dir)
			t.assert(r.ok, `clean fixture should pass, got:\n{r.stderr}{r.stdout}`)
			t.expect(r.code).toBe(0)
		end
	)

	it("fails for a deleted module reached only by a .trackers/**/done/ spec", function()
		local dir = makeFixture("done-tracker-spec")
		write(
			dir,
			".trackers/z-nile/issues/done/c0088/c0088.md",
			"---\nid: c0088\ntype: chore\nstatus: active-pink-silver-brisk\ndesign: ready\n---\n"
		)
		write(
			dir,
			".trackers/z-nile/issues/done/c0088/experiments/probe.spec.luau",
			reqSpec(alias("znile/engine", "alpha"))
		)
		t.expect(reachCheck(dir).ok).toBe(true)
		fs.removeFile(`{dir}/z-nile/engine/alpha.luau`)
		fs.removeFile(`{dir}/scripts/tracker/alpha.luau`)
		local r = reachCheck(dir)
		t.expect(r.ok).toBe(false)
		local out = r.stdout .. r.stderr
		t.expect(has(out, "z-nile/engine/alpha.luau")).toBe(true)
		t.expect(has(out, "probe.spec.luau")).toBe(true)
	end)

	it("fails for a deleted @scripts/ module required only by a game project spec", function()
		local dir = makeFixture("game-scripts-spec")
		t.expect(reachCheck(dir).ok).toBe(true)
		fs.removeFile(`{dir}/pickman/scripts/lib/beta.luau`)
		local r = reachCheck(dir)
		t.expect(r.ok).toBe(false)
		local out = r.stdout .. r.stderr
		t.expect(has(out, "pickman/scripts/lib/beta.luau")).toBe(true)
		t.expect(has(out, "pickman/tests/acceptance/c0064/beta.spec.luau")).toBe(true)
	end)

	it("fails for a deleted module named only as a string in a helper", function()
		local dir = makeFixture("helper-string")
		write(
			dir,
			"z-nile/tests/lib/scanners.luau",
			'--!strict\nreturn { CASES = { { module = "' .. alias("znile/engine", "alpha") .. '" } } }\n'
		)
		write(dir, "z-nile/tests/tooling/sweep.spec.luau", reqSpec("@tests/lib/scanners"))
		t.expect(reachCheck(dir).ok).toBe(true)
		fs.removeFile(`{dir}/z-nile/engine/alpha.luau`)
		fs.removeFile(`{dir}/scripts/tracker/alpha.luau`)
		local r = reachCheck(dir)
		t.expect(r.ok).toBe(false)
		local out = r.stdout .. r.stderr
		t.expect(has(out, "z-nile/engine/alpha.luau")).toBe(true)
		t.expect(has(out, "scanners.luau")).toBe(true)
	end)

	it("fails for a deleted module required only by a game project spec", function()
		local dir = makeFixture("game-spec")
		write(dir, "pickman/tests/meta/arch.spec.luau", reqSpec(alias("znile/lib", "graph")))
		t.expect(reachCheck(dir).ok).toBe(true)
		fs.removeFile(`{dir}/z-nile/lib/graph.luau`)
		local r = reachCheck(dir)
		t.expect(r.ok).toBe(false)
		local out = r.stdout .. r.stderr
		t.expect(has(out, "z-nile/lib/graph.luau")).toBe(true)
		t.expect(has(out, "pickman/tests/meta/arch.spec.luau")).toBe(true)
	end)

	it(
		"fails for a deleted module reached through a multi-hop helper chain or sibling non-tests/lib helper",
		function()
			local dir = makeFixture("transitive-helper")
			write(
				dir,
				"z-nile/tests/lib/inner.luau",
				"--!strict\nreturn " .. REQ .. '("' .. alias("znile/engine", "alpha") .. '")\n'
			)
			write(dir, "z-nile/tests/lib/outer.luau", "--!strict\nreturn " .. REQ .. '("@tests/lib/inner")\n')
			write(dir, "z-nile/tests/tooling/uses-outer.spec.luau", reqSpec("@tests/lib/outer"))
			write(
				dir,
				"z-nile/tests/acceptance/c0001/sibling-helper.luau",
				"--!strict\nreturn " .. REQ .. '("' .. alias("znile/engine", "alpha") .. '")\n'
			)
			write(dir, "z-nile/tests/acceptance/c0001/uses-sibling.spec.luau", reqSpec("./sibling-helper"))
			t.expect(reachCheck(dir).ok).toBe(true)
			fs.removeFile(`{dir}/z-nile/engine/alpha.luau`)
			fs.removeFile(`{dir}/scripts/tracker/alpha.luau`)
			local r = reachCheck(dir)
			t.expect(r.ok).toBe(false)
			local out = r.stdout .. r.stderr
			t.expect(has(out, "z-nile/engine/alpha.luau")).toBe(true)
			t.expect(has(out, "uses-outer.spec.luau")).toBe(true)
			t.expect(has(out, "uses-sibling.spec.luau")).toBe(true)
		end
	)

	it("fails for a deleted module reached only by an open tracker acceptance spec", function()
		local dir = makeFixture("tracker-deleted", true)
		write(
			dir,
			".trackers/z-nile/issues/c0010/c0010.md",
			"---\nid: c0010\ntype: chore\ndesign: ready\nstatus: prepared-a-b-c\n---\n\n### Touched modules\n- `z-nile/engine/alpha.luau`\n"
		)
		write(
			dir,
			".trackers/z-nile/issues/c0010/acceptance/uses-alpha.spec.luau",
			reqSpec(alias("znile/engine", "alpha"))
		)
		fixture.git(dir, { "add", "-A" })
		fixture.git(dir, { "commit", "-q", "-m", "add open item" })
		t.expect(reachCheck(dir, { "--base", "HEAD" }).ok).toBe(true)
		fs.removeFile(`{dir}/z-nile/engine/alpha.luau`)
		fs.removeFile(`{dir}/scripts/tracker/alpha.luau`)
		local r = reachCheck(dir, { "--base", "HEAD" })
		t.expect(r.ok).toBe(false)
		local out = r.stdout .. r.stderr
		t.expect(has(out, "z-nile/engine/alpha.luau")).toBe(true)
		t.expect(has(out, "uses-alpha.spec.luau")).toBe(true)
	end)

	it("fails on untraceable run-time loads in a spec or helper", function()
		local dir1 = makeFixture("dyn-req")
		write(
			dir1,
			"z-nile/tests/lib/dyn.luau",
			"--!strict\nlocal function loadIt(p: string) return " .. REQ .. "(p) end\nreturn loadIt\n"
		)
		local r1 = reachCheck(dir1)
		t.expect(r1.ok).toBe(false)
		t.expect(has(r1.stdout .. r1.stderr, "dyn.luau")).toBe(true)

		local dir2 = makeFixture("concat-alias")
		write(
			dir2,
			"z-nile/tests/tooling/concat.spec.luau",
			'--!strict\nlocal function f(x: string) return "' .. AT .. 'znile/engine/" .. x end\nreturn f\n'
		)
		local r2 = reachCheck(dir2)
		t.expect(r2.ok).toBe(false)
		t.expect(has(r2.stdout .. r2.stderr, "concat.spec.luau")).toBe(true)
	end)

	it("fails when a command has both a live Luau and a live Go implementation", function()
		local dir = makeFixture("dual-cmd")
		write(
			dir,
			"z-nile/go/cmd/zn/commands.go",
			'package main\n\nvar nativeGoCommands = []string{\n\t"list",\n\t"version",\n}\n'
		)
		local r = reachCheck(dir)
		t.expect(r.ok).toBe(false)
		local out = r.stdout .. r.stderr
		t.expect(has(out, "list")).toBe(true)

		-- Post-c0441 DISPATCH form: require("./cmd/<name>") in main.luau
		local dir2 = makeFixture("dual-cmd-dispatch")
		write(dir2, "z-nile/engine/cmd/list.luau", "--!strict\nreturn function() end\n")
		write(
			dir2,
			"z-nile/engine/main.luau",
			"--!strict\nlocal DISPATCH = {\n\tlist = function() return "
				.. REQ
				.. '("./cmd/list") end,\n}\nreturn DISPATCH\n'
		)
		write(
			dir2,
			"z-nile/go/cmd/zn/commands.go",
			'package main\n\nvar nativeGoCommands = []string{\n\t"list",\n\t"version",\n}\n'
		)
		local r2 = reachCheck(dir2)
		t.expect(r2.ok).toBe(false)
		local out2 = r2.stdout .. r2.stderr
		t.expect(has(out2, "list")).toBe(true)
	end)

	it("cleans up", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		t.expect(fs.isDir(BASE)).toBe(false)
	end)
end)
