--!strict
-- c0524 AC3: Permanent Go cutover gate check (`./zn reach-check`) passes silently on clean cutover trees,
-- fails closed on stray engine/lib/root-scripts Luau, lib/*.pl, retired standalone Luau (including local-limit
-- and watch-trace), Lune packaging, or live spec engine-alias references across z-nile and every registered
-- game home (including artillery), and leaves historical .trackers/**/done/ specs immutable.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0524-reach`
local REQ = "req" .. "uire"
local AT = "@"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function write(root: string, rel: string, text: string)
	local full = `{root}/{rel}`
	local dir = string.match(full, "^(.*)/[^/]+$")
	if dir then
		fs.writeDir(dir)
	end
	fs.writeFile(full, text)
end

local function reqSpec(target: string): string
	return "--!strict\nlocal _ = " .. REQ .. '("' .. target .. '")\nreturn {}\n'
end

local function cleanFixture(name: string): string
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	write(
		dir,
		"z-nile/projects.toml",
		table.concat({
			"[[project]]",
			'name = "pickman"',
			'root = ".trackers/pickman"',
			"",
			"[[project]]",
			'name = "artillery"',
			'root = ".trackers/artillery"',
			"",
			"[[project]]",
			'name = "z-nile"',
			'root = ".trackers/z-nile"',
			"",
		}, "\n")
	)
	write(dir, ".luaurc", '{\n  "aliases": { "tests": "./z-nile/tests", "znile": "./z-nile" }\n}\n')
	write(dir, "z-nile/.luaurc", '{\n  "aliases": { "tests": "./tests" }\n}\n')
	write(dir, "pickman/.luaurc", '{\n  "aliases": { "tests": "./tests" }\n}\n')
	write(dir, "artillery/.luaurc", '{\n  "aliases": { "tests": "./tests" }\n}\n')
	write(dir, "z-nile/tests/lib/t.luau", "--!strict\nreturn {}\n")
	write(dir, "z-nile/tests/tooling/clean.spec.luau", reqSpec(AT .. "tests/lib/t"))
	write(dir, "artillery/tests/meta/clean.spec.luau", reqSpec(AT .. "tests/lib/t"))
	write(dir, "pickman/scripts/lib/beta.luau", "--!strict\nreturn {}\n")
	return dir
end

local function runReach(dir: string, extra: { string }?): process.ExecResult
	local args = { `{TOP}/zn`, "reach-check", "--root", dir }
	if extra then
		for _, a in extra do
			table.insert(args, a)
		end
	end
	return process.exec("bash", args, { cwd = TOP })
end

return t.spec("c0524 AC3 permanent Go ./zn reach-check cutover gate", function(it)
	it("./zn reach-check passes silently on the cutover repository", function()
		local r = process.exec("bash", { `{TOP}/zn`, "reach-check" }, { cwd = TOP })
		t.assert(r.ok, `./zn reach-check failed ({r.code}):\n{r.stderr}{r.stdout}`)
		t.expect(trim(r.stderr)).toBe("")
	end)

	it(
		"./zn reach-check fails closed on stray engine Luau, lib Perl, standalone Luau, Lune packaging, or live alias refs while leaving done/ immutable",
		function()
			-- Clean fixture with a historical done/ experiment naming an old engine alias must PASS (Q3A/Q3C)
			local clean = cleanFixture("clean-with-done")
			local engineAlias = AT .. "znile" .. "/engine/lessons"
			write(
				clean,
				".trackers/z-nile/issues/done/c0455/experiments/prune-test.spec.luau",
				reqSpec(engineAlias)
			)
			local rClean = runReach(clean)
			t.assert(rClean.ok, `clean fixture with done/ spec failed ({rClean.code}): {rClean.stderr}`)
			t.expect(trim(rClean.stderr)).toBe("")

			-- --base flag accepted cleanly for z-nile/check.sh compatibility
			local rBase = runReach(clean, { "--base", "HEAD" })
			t.assert(rBase.ok, `clean fixture with --base HEAD failed ({rBase.code}): {rBase.stderr}`)
			t.expect(trim(rBase.stderr)).toBe("")

			-- Unknown option refuses with exit 2
			local rBadFlag = runReach(clean, { "--no-such-flag" })
			t.expect(rBadFlag.code).toBe(2)

			-- Missing z-nile/projects.toml fails closed
			local fxNoReg = `{BASE}/no-registry`
			if fs.isDir(fxNoReg) then
				fs.removeDir(fxNoReg)
			end
			fs.writeDir(fxNoReg)
			local rNoReg = runReach(fxNoReg)
			t.expect(rNoReg.ok).toBe(false)
			t.expect(rNoReg.stderr ~= "").toBe(true)

			-- Stray z-nile/engine/*.luau
			local fxEngine = cleanFixture("stray-engine")
			write(fxEngine, "z-nile/engine/main.luau", "--!strict\nreturn {}\n")
			local rEngine = runReach(fxEngine)
			t.expect(rEngine.code).toBe(1)
			t.expect(has(rEngine.stderr, "z-nile/engine/main.luau")).toBe(true)

			-- Stray z-nile/lib/*.luau
			local fxLibLuau = cleanFixture("stray-lib-luau")
			write(fxLibLuau, "z-nile/lib/graph.luau", "--!strict\nreturn {}\n")
			local rLibLuau = runReach(fxLibLuau)
			t.expect(rLibLuau.code).toBe(1)
			t.expect(has(rLibLuau.stderr, "z-nile/lib/graph.luau")).toBe(true)

			-- Stray root scripts/*.luau (while pickman/scripts/lib/beta.luau stays allowed)
			local fxScripts = cleanFixture("stray-root-scripts")
			write(fxScripts, "scripts/tracker/store.luau", "--!strict\nreturn {}\n")
			local rScripts = runReach(fxScripts)
			t.expect(rScripts.code).toBe(1)
			t.expect(has(rScripts.stderr, "scripts/tracker/store.luau")).toBe(true)

			-- Stray z-nile/lib/*.pl
			local fxPerl = cleanFixture("stray-perl")
			write(fxPerl, "z-nile/lib/bounded.pl", "#!/usr/bin/env perl\n")
			local rPerl = runReach(fxPerl)
			t.expect(rPerl.code).toBe(1)
			t.expect(has(rPerl.stderr, "z-nile/lib/bounded.pl")).toBe(true)

			-- Stray retired standalone z-nile/*.luau (including local-limit and watch-trace)
			for _, scriptRel in { "z-nile/roots.luau", "z-nile/local-limit.luau", "z-nile/watch-trace.luau" } do
				local tag = string.gsub(scriptRel, "[^%w]", "-")
				local fxTop = cleanFixture(`stray-{tag}`)
				write(fxTop, scriptRel, "--!strict\nreturn {}\n")
				local rTop = runReach(fxTop)
				t.expect(rTop.code).toBe(1)
				t.expect(has(rTop.stderr, scriptRel)).toBe(true)
			end

			-- Stray embedded-Lune packaging artifact
			local fxPack = cleanFixture("stray-znpack")
			write(fxPack, "z-nile/go/cmd/zn/lune.sum", "darwin-aarch64 bin 0000\n")
			local rPack = runReach(fxPack)
			t.expect(rPack.code).toBe(1)
			t.expect(has(rPack.stderr, "z-nile/go/cmd/zn/lune.sum")).toBe(true)

			-- Live spec referencing engine Luau alias in z-nile/tests/ and in registered game home artillery/tests/
			local fxAlias = cleanFixture("stray-alias")
			write(fxAlias, "z-nile/tests/tooling/bad.spec.luau", reqSpec(engineAlias))
			local rAlias = runReach(fxAlias)
			t.expect(rAlias.code).toBe(1)
			t.expect(has(rAlias.stderr, "z-nile/tests/tooling/bad.spec.luau")).toBe(true)

			local fxArt = cleanFixture("stray-artillery-alias")
			write(fxArt, "artillery/tests/meta/bad.spec.luau", reqSpec(AT .. "znile" .. "/lib/graph"))
			local rArt = runReach(fxArt)
			t.expect(rArt.code).toBe(1)
			t.expect(has(rArt.stderr, "artillery/tests/meta/bad.spec.luau")).toBe(true)
		end
	)
end)
