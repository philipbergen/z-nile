--!strict
-- f0475 AC6: `z-nile/setup.sh --doctor` runs read-only diagnostics in under one second (best of 3) without
-- installing tools or running `check.sh`, refuses extra args (`--doctor --extra`), never executes AI CLI or
-- `gh` binaries, fails when configured `.models.toml` tiers have no locally installed CLI, provides a fast
-- fallback without `lune` (with no dead ok branch), and default `setup.sh` runs doctor, still runs the gate,
-- then exits 1 with `SETUP FAILED: doctor` if doctor failed. Fixtures live under `.cache/f0475-setup-doc`
-- (trackerfix) and `.cache/f0475-setup-bins`.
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

local function bestOf3(
	cwd: string,
	prog: string,
	args: { string },
	env: { [string]: string }?
): (fixture.Result, number)
	local best = math.huge
	local last: fixture.Result = { ok = false, code = 1, stdout = "", stderr = "" }
	for _ = 1, 3 do
		local r, dt = timed(cwd, prog, args, env)
		last = r
		if dt < best then
			best = dt
		end
	end
	return last, best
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
	-- c0733: stub zn on PATH so prereq:zn passes in offline synthetic PATH fixtures
	local fakeZn = `{base}/fake-zn`
	fs.writeFile(
		fakeZn,
		'#!/bin/sh\nif [ "$1" = version ]; then sha=$(git log -1 --format=%H origin/main -- z-nile 2>/dev/null); echo "zn ${sha:-0123456789ab}"; exit 0; fi\nexit 1\n'
	)
	process.exec("chmod", { "+x", fakeZn })
	link(fakeZn, `{bin}/zn`)
	return bin
end

return t.spec("f0475 setup.sh --doctor", function(it)
	it("setup.sh --doctor and default setup handle diagnostics, missing lune, and failing doctor", function()
		t.expect(fs.isFile(`{TOP}/.agents/hooks.json`)).toBe(true)
		t.expect(fs.isFile(`{TOP}/.agents/agents/verifier.md`)).toBe(true)
		-- No dead fallback ok branch (F11b)
		local setupText = fs.readFile(`{TOP}/z-nile/setup.sh`)
		t.expect(has(setupText, "doctor: ok (fallback)")).toBe(false)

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

		-- Extra arg after --doctor exits 2 before running any tool (F6)
		local binOk = buildBin(`{BINS}/ok`, trapLog, { "agy" }, true)
		local rExtra = process.exec("bash", { `{wt}/z-nile/setup.sh`, "--doctor", "--extra" }, {
			cwd = wt,
			env = { PATH = binOk, HOME = fakeHome },
		})
		t.expect(rExtra.code).toBe(2)
		t.expect(has(rExtra.stderr, "unknown argument")).toBe(true)
		t.expect(fs.isFile(trapLog)).toBe(false)

		-- Healthy setup.sh --doctor passes in < 1s (best of 3) without executing traps or modifying tree
		local rOk, elapsed = bestOf3(wt, "bash", { `{wt}/z-nile/setup.sh`, "--doctor" }, {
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

		-- Missing lune falls back cleanly in < 1s (best of 3) without installing anything or running check.sh
		local binNoLune = buildBin(`{BINS}/nolune`, trapLog, { "agy" }, false)
		local rNoLune, noLuneElapsed = bestOf3(wt, "bash", { `{wt}/z-nile/setup.sh`, "--doctor" }, {
			PATH = binNoLune,
			HOME = fakeHome,
		})
		t.expect(rNoLune.code).toBe(1)
		t.expect(has(rNoLune.stdout .. rNoLune.stderr, "lune")).toBe(true)
		t.expect(noLuneElapsed < 1.0).toBe(true)
		t.expect(fs.isFile(trapLog)).toBe(false)

		-- Default setup.sh with stub zn whose doctor fails still runs z-nile/check.sh --full, then exits 1 with SETUP FAILED: doctor (F7)
		local defDir = `{BINS}/default-fail`
		fs.writeDir(`{defDir}/z-nile`)
		fs.writeDir(`{defDir}/bin`)
		fs.writeFile(`{defDir}/z-nile/setup.sh`, setupText)
		local callLog = `{defDir}/calls.log`
		fs.writeFile(
			`{defDir}/zn`,
			`#!/bin/sh\necho "zn $*" >> "{callLog}"\n[ "$1" = doctor ] && exit 1\nexit 0\n`
		)
		fs.writeFile(`{defDir}/z-nile/check.sh`, `#!/bin/sh\necho "check.sh $*" >> "{callLog}"\nexit 0\n`)
		process.exec("chmod", { "+x", `{defDir}/zn`, `{defDir}/z-nile/check.sh` })
		local stub = `{defDir}/stub`
		fs.writeFile(
			stub,
			'#!/bin/sh\nname=${0##*/}\ncase "$name" in\n'
				.. '  uname) if [ "$1" = -m ]; then echo arm64; else echo Darwin; fi ;;\n'
				.. "  xcode-select) echo /Library/Developer/CommandLineTools ;;\n"
				.. '  git) echo "git version 2.0" ;;\n'
				.. '  *) echo "$name 1.0.0" ;;\n'
				.. "esac\n"
		)
		process.exec("chmod", { "+x", stub })
		for _, tool in
			{
				"uname",
				"xcode-select",
				"git",
				"gh",
				"curl",
				"unzip",
				"rokit",
				"rojo",
				"selene",
				"stylua",
				"luau-lsp",
				"lune",
			}
		do
			link(stub, `{defDir}/bin/{tool}`)
		end
		for _, sys in { "bash", "sh", "cat", "dirname", "head", "mkdir", "rm", "env" } do
			link(realBin(sys), `{defDir}/bin/{sys}`)
		end
		local rDef = process.exec("bash", { `{defDir}/z-nile/setup.sh` }, {
			cwd = defDir,
			env = { PATH = `{defDir}/bin`, HOME = fakeHome },
		})
		t.expect(rDef.code).toBe(1)
		local logText = if fs.isFile(callLog) then fs.readFile(callLog) else ""
		t.expect(has(logText, "zn doctor")).toBe(true)
		t.expect(has(logText, "check.sh --full")).toBe(true)
		t.expect(has(rDef.stderr, "SETUP FAILED: doctor")).toBe(true)
		t.expect(has(rDef.stdout, "SETUP OK")).toBe(false)

		fs.removeDir(BINS)
	end)
end)
