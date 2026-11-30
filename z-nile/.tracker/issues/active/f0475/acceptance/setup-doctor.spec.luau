--!strict
-- f0475 AC6: `z-nile/setup.sh --doctor` runs read-only diagnostics in under one second without installing tools
-- or running `check.sh`, never executes AI CLI or `gh` binaries, fails when configured `.models.toml` tiers have
-- no locally installed CLI, and provides a fast fallback when `lune` is not yet installed.
-- Fixtures live under `.cache/f0475-setup-doc` (trackerfix) and `.cache/f0475-setup-bins`.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BINS = `{(string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))}/.cache/f0475-setup-bins`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function realBin(name: string): string
	local r = process.exec("/usr/bin/which", { name })
	local p = (string.gsub(r.stdout, "%s+$", ""))
	if not (r.ok and string.sub(p, 1, 1) == "/") then
		r = process.exec("sh", { "-c", `command -v {name}` })
		p = (string.gsub(r.stdout, "%s+$", ""))
	end
	assert(r.ok and string.sub(p, 1, 1) == "/", `missing system tool {name}`)
	return p
end

local function realLune(): string
	local p = realBin("lune")
	local home = process.env.HOME or ""
	if home ~= "" and has(p, "/.rokit/bin/") then
		local root = `{home}/.rokit/tool-storage/lune-org/lune`
		if fs.isDir(root) then
			local dirs = fs.readDir(root)
			table.sort(dirs)
			for i = #dirs, 1, -1 do
				local cand = `{root}/{dirs[i]}/lune`
				if fs.isFile(cand) then
					return cand
				end
			end
		end
	end
	return p
end

local function link(target: string, dest: string)
	local r = process.exec("ln", { "-s", target, dest })
	assert(r.ok, r.stderr)
end

local function timed(
	cwd: string,
	prog: string,
	args: { string },
	env: { [string]: string }?
): (fixture.Result, number)
	local before = tonumber(process.exec("perl", { "-MTime::HiRes=time", "-e", "print time()" }).stdout)
		or os.clock()
	local r = process.exec(prog, args, { cwd = cwd, env = env })
	local after = tonumber(process.exec("perl", { "-MTime::HiRes=time", "-e", "print time()" }).stdout)
		or os.clock()
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }, after - before
end

local function buildBin(base: string, trapLog: string, clis: { string }, includeLune: boolean): string
	local bin = `{base}/bin`
	if fs.isDir(bin) then
		fs.removeDir(bin)
	end
	fs.writeDir(bin)
	for _, name in
		{
			"bash",
			"sh",
			"env",
			"perl",
			"git",
			"dirname",
			"pwd",
			"cat",
			"rm",
			"ln",
			"sed",
			"grep",
			"head",
			"test",
		}
	do
		link(realBin(name), `{bin}/{name}`)
	end
	local trap = `{base}/trap`
	fs.writeFile(trap, `#!/bin/sh\necho "$0 $*" >> "{trapLog}"\nexit 99\n`)
	process.exec("chmod", { "+x", trap })
	link(trap, `{bin}/gh`)
	for _, cli in clis do
		link(trap, `{bin}/{cli}`)
	end
	for _, tool in { "rokit", "rojo", "selene", "stylua", "luau-lsp" } do
		link(trap, `{bin}/{tool}`)
	end
	if includeLune then
		link(realLune(), `{bin}/lune`)
	end
	local fakeGo = `{base}/fake-go`
	fs.writeFile(
		fakeGo,
		'#!/bin/sh\nif [ "$1" = env ] && [ "$2" = GOVERSION ]; then echo go1.25.0; exit 0; fi\nexit 1\n'
	)
	process.exec("chmod", { "+x", fakeGo })
	link(fakeGo, `{bin}/go`)
	return bin
end

return t.spec("f0475 setup.sh --doctor", function(it)
	it(
		"setup.sh --doctor runs read-only diagnostics under one second and fails on missing CLIs or lune",
		function()
			t.expect(fs.isFile(`{TOP}/.agents/hooks.json`)).toBe(true)
			t.expect(fs.isFile(`{TOP}/.agents/agents/verifier.md`)).toBe(true)

			if fs.isDir(BINS) then
				fs.removeDir(BINS)
			end
			fs.writeDir(BINS)

			local f = trackerfix.new("f0475-setup-doc", {
				["rokit.toml"] = fs.readFile(`{TOP}/rokit.toml`),
				[".models.toml"] = fs.readFile(`{TOP}/.models.toml`),
				[".claude/settings.json"] = fs.readFile(`{TOP}/.claude/settings.json`),
				[".agents/hooks.json"] = fs.readFile(`{TOP}/.agents/hooks.json`),
				[".agents/agents/verifier.md"] = fs.readFile(`{TOP}/.agents/agents/verifier.md`),
			})
			local wt = `{f.base}/wt`
			fixture.git(f.main, { "worktree", "add", "-q", "-b", "setup-doctor", wt, "main" })
			t.expect(trackerfix.tr(f, wt, { "skills" }).ok).toBe(true)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "parity" })

			local trapLog = `{BINS}/trapped.log`
			local fakeHome = `{BINS}/home`
			fs.writeDir(fakeHome)

			-- Healthy setup.sh --doctor passes in < 1s without executing traps or modifying tree
			local binOk = buildBin(`{BINS}/ok`, trapLog, { "agy" }, true)
			local rOk, elapsed = timed(wt, "bash", { `{wt}/z-nile/setup.sh`, "--doctor" }, {
				PATH = binOk,
				HOME = fakeHome,
			})
			if not rOk.ok then
				error(`setup.sh --doctor failed ({rOk.code}): {rOk.stdout}\n{rOk.stderr}`)
			end
			t.expect(has(rOk.stdout, "doctor: ok")).toBe(true)
			t.expect(elapsed < 1.0).toBe(true)
			t.expect(fs.isFile(trapLog)).toBe(false)
			t.expect(fixture.git(wt, { "status", "--porcelain" })).toBe("")

			-- Missing all configured AI CLI binaries fails naming models:aliases
			local binNoCli = buildBin(`{BINS}/nocli`, trapLog, {}, true)
			local rNoCli = process.exec("bash", { `{wt}/z-nile/setup.sh`, "--doctor" }, {
				cwd = wt,
				env = { PATH = binNoCli, HOME = fakeHome },
			})
			t.expect(rNoCli.code).toBe(1)
			t.expect(has(rNoCli.stdout .. rNoCli.stderr, "FAIL models:aliases")).toBe(true)
			t.expect(fs.isFile(trapLog)).toBe(false)

			-- Missing lune falls back cleanly in < 1s without installing anything or running check.sh
			local binNoLune = buildBin(`{BINS}/nolune`, trapLog, { "agy" }, false)
			local rNoLune, noLuneElapsed = timed(wt, "bash", { `{wt}/z-nile/setup.sh`, "--doctor" }, {
				PATH = binNoLune,
				HOME = fakeHome,
			})
			t.expect(rNoLune.code).toBe(1)
			t.expect(has(rNoLune.stdout .. rNoLune.stderr, "lune")).toBe(true)
			t.expect(noLuneElapsed < 1.0).toBe(true)
			t.expect(fs.isFile(trapLog)).toBe(false)

			fs.removeDir(BINS)
		end
	)
end)
