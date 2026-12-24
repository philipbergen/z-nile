--!strict
-- f0475 AC5: `./zn doctor [--parity]` is in READ_ONLY, registers boolean `--parity`, skips `workerlive.beat()`,
-- refuses extra args, runs offline and read-only in under one second (best of 3, including in a `.git`-less
-- sandbox), warns without failing when optional `go` is absent, matches `./zn skills --check` on symlinked
-- `.agents`, refuses symlinked `.agents/hooks.json` and `.agents/agents/verifier.md`, never invokes AI CLIs
-- or `gh`, and is listed in usage, zz-rules, zz-arch, zz-test, and SETUP.md. Fixture lives under
-- `.cache/f0475-doctor` (trackerfix).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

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

-- Best of 3 samples avoids single-sample scheduler spikes under parallel gate load (F9)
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

local function buildCleanBin(base: string, trapLog: string, clis: { string }, includeGo: boolean): string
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
	link(realLune(), `{bin}/lune`)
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
	-- c0733: stub zn on PATH so prereq:zn passes in offline synthetic PATH fixtures
	local fakeZn = `{base}/fake-zn`
	fs.writeFile(
		fakeZn,
		'#!/bin/sh\nif [ "$1" = version ]; then sha=$(git log -1 --format=%H origin/main -- z-nile 2>/dev/null); echo "zn ${sha:-0123456789ab}"; exit 0; fi\nexit 1\n'
	)
	process.exec("chmod", { "+x", fakeZn })
	link(fakeZn, `{bin}/zn`)
	if includeGo then
		local fakeGo = `{base}/fake-go`
		fs.writeFile(
			fakeGo,
			'#!/bin/sh\nif [ "$1" = env ] && [ "$2" = GOVERSION ]; then echo go1.25.0; exit 0; fi\nexit 1\n'
		)
		process.exec("chmod", { "+x", fakeGo })
		link(fakeGo, `{bin}/go`)
	end
	return bin
end

return t.spec("f0475 zn doctor CLI", function(it)
	it(
		"zn doctor is READ_ONLY, offline, read-only, matches skills --check, and finishes under one second",
		function()
			-- c0524: main.luau is gone. The Go zn runs doctor in wave A3 outside waveA3NeedsRepoRootGuard (its READ_ONLY),
			-- lists it in stateutil.UsageText, and doctor.go takes --parity as a boolean flag
			local waveA3 = fs.readFile(`{TOP}/z-nile/go/cmd/zn/wave_a3.go`)
			local roBlock = string.match(
				waveA3,
				"func waveA3NeedsRepoRootGuard%(name string%) bool {\n(.-)\n}\n"
			) or ""
			t.expect(roBlock ~= "" and not has(roBlock, '"doctor"')).toBe(true)
			t.expect(has(waveA3, 'case "doctor":')).toBe(true)
			t.expect(has(fs.readFile(`{TOP}/z-nile/go/internal/cmd/stateutil/render.go`), "  doctor"))
				.toBe(true)
			-- --parity is registered as a boolean flag (F6; the worker heartbeat skip is proven behaviorally below)
			t.expect(has(fs.readFile(`{TOP}/z-nile/go/internal/cmd/doctor/doctor.go`), 'k != "--parity"'))
				.toBe(true)

			local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(rules, "`doctor`")).toBe(true)
			t.expect(has(rules, "./zn doctor")).toBe(true)
			local arch = fs.readFile(`{TOP}/z-nile/skills/zz-arch/SKILL.md`)
			t.expect(has(arch, "doctor")).toBe(true)
			local testSkill = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			local hooksSec = string.match(testSkill, "## Hooks %(Claude Code only%).-\n## ") or ""
			t.expect(has(hooksSec, ".agents/hooks.json")).toBe(true)
			local setupDoc = fs.readFile(`{TOP}/SETUP.md`)
			t.expect(has(setupDoc, "./zn doctor")).toBe(true)
			t.expect(has(setupDoc, "z-nile/setup.sh --doctor")).toBe(true)

			t.expect(fs.isFile(`{TOP}/.agents/hooks.json`)).toBe(true)
			t.expect(fs.isFile(`{TOP}/.agents/agents/verifier.md`)).toBe(true)

			local f = trackerfix.new("f0475-doctor", {
				["rokit.toml"] = fs.readFile(`{TOP}/rokit.toml`),
				[".models.toml"] = fs.readFile(`{TOP}/.models.toml`),
				[".claude/settings.json"] = fs.readFile(`{TOP}/.claude/settings.json`),
				[".agents/hooks.json"] = fs.readFile(`{TOP}/.agents/hooks.json`),
				[".agents/agents/verifier.md"] = fs.readFile(`{TOP}/.agents/agents/verifier.md`),
			})
			local wt = `{f.base}/wt`
			fixture.git(f.main, { "worktree", "add", "-q", "-b", "doctor-work", wt, "main" })
			t.expect(trackerfix.tr(f, wt, { "skills" }).ok).toBe(true)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "parity" })

			local trapLog = `{f.base}/trapped.log`
			local fakeHome = `{f.base}/home`
			fs.writeDir(fakeHome)
			local bin = buildCleanBin(f.base, trapLog, { "agy", "claude" }, true)

			-- exit 0, best of 3 < 1.0s, zero trap executions, clean git status (read-only)
			local r, elapsed = bestOf3(wt, "bash", { `{wt}/zn`, "doctor" }, {
				PATH = bin,
				HOME = fakeHome,
			})
			if not r.ok then
				error(`zn doctor failed ({r.code}): {r.stdout}\n{r.stderr}`)
			end
			t.expect(has(r.stdout, "doctor: ok")).toBe(true)
			t.expect(fs.isFile(trapLog)).toBe(false)
			t.expect(elapsed < 1.0).toBe(true)
			t.expect(fixture.git(wt, { "status", "--porcelain" })).toBe("")

			-- behavioral check: doctor and doctor --parity skip workerlive.beat(), while a control command runs it (R2 F1;
			-- c0524: `rework --help`, as the Go `list` is a query that never beats)
			-- c0524: the Go zn beats the live daemon over its socket (guardutil.BeatWorkerLive), not by running
			-- ZN_LIVE_BIN as the Luau engine did, so a bounded listener on the socket ZN_LIVE_DIR names stands in for
			-- the daemon and records what each command sent (the socket in the run's own temp folder, where a spec's
			-- daemons keep theirs)
			local liveDir = `{f.base}/live`
			fs.writeDir(liveDir)
			local sockDir = (string.gsub(process.exec("mktemp", { "-d" }).stdout, "%s+$", ""))
			t.assert(sockDir ~= "", "mktemp -d")
			local sock = `{sockDir}/live.sock`
			if #sock > 100 then
				-- macOS sockaddr_un.sun_path holds at most 103 usable bytes; fall back inside f.base when TMPDIR is too deep
				sock = `{f.base}/s`
			end
			fs.writeFile(`{liveDir}/socket`, sock)
			local beatLog = `{f.base}/beats.log`
			local liveEnv = {
				PATH = bin,
				HOME = fakeHome,
				ZN_LIVE = "",
				ZN_WORKER = "w-f0475",
				ZN_LIVE_BIN = `{f.base}/trap`,
				ZN_LIVE_DIR = liveDir,
			}
			local listen = table.concat({
				"sock=$1; log=$2; shift 2",
				'rm -f "$sock"',
				'"$ZNW" run --time 10 -- nc -lU "$sock" > "$log" 2>/dev/null &',
				'i=0; while [ ! -S "$sock" ] && [ "$i" -lt 200 ]; do sleep 0.05; i=$((i + 1)); done',
				'"$@"; code=$?',
				'kill $! 2>/dev/null; wait; rm -f "$sock"',
				"exit $code",
			}, "\n")
			local function underListener(args: { string }): process.ExecResult
				local argv = { "-c", listen, "_", sock, beatLog, "bash", `{wt}/zn` }
				for _, a in args do
					table.insert(argv, a)
				end
				local env = table.clone(liveEnv)
				env.ZNW = `{TOP}/zn`
				env.PATH = `{bin}:/usr/bin:/bin`
				return process.exec("bash", argv, { cwd = wt, env = env })
			end
			local function beats(): string
				return if fs.isFile(beatLog) then fs.readFile(beatLog) else ""
			end
			t.expect(underListener({ "doctor" }).code).toBe(0)
			t.expect(has(beats(), '"beat"')).toBe(false)
			t.expect(fs.isFile(trapLog)).toBe(false)
			t.expect(underListener({ "doctor", "--parity" }).code).toBe(0)
			t.expect(has(beats(), '"beat"')).toBe(false)
			t.expect(fs.isFile(trapLog)).toBe(false)
			underListener({ "rework", "--help" })
			t.expect(has(beats(), '"beat"')).toBe(true)
			t.expect(has(beats(), "w-f0475")).toBe(true)
			t.expect(fs.isFile(trapLog)).toBe(false)

			-- CLI usage refusals: extra positional arg, unknown flag, and extra arg after --parity (F6)
			for _, badArgs in
				{ { "doctor", "extra" }, { "doctor", "--bogus" }, { "doctor", "--parity", "extra" } }
			do
				local argv = { `{wt}/zn` }
				for _, a in badArgs do
					table.insert(argv, a)
				end
				local rBad = process.exec("bash", argv, {
					cwd = wt,
					env = { PATH = bin, HOME = fakeHome },
				})
				t.expect(rBad.code).toBe(1)
				t.expect(has(rBad.stderr, "usage: ./zn doctor [--parity]")).toBe(true)
			end

			-- optional go absent warns but exits 0
			local noGoBin = buildCleanBin(`{f.base}/nogo`, trapLog, { "agy" }, false)
			local rNoGo = process.exec("bash", { `{wt}/zn`, "doctor" }, {
				cwd = wt,
				env = { PATH = noGoBin, HOME = fakeHome },
			})
			t.expect(rNoGo.code).toBe(0)
			t.expect(has(rNoGo.stdout, "WARN optional:go")).toBe(true)
			t.expect(fs.isFile(trapLog)).toBe(false)

			-- works in a .git-less directory (READ_ONLY exemption)
			local nogit = `{f.base}/nogit`
			local cp = process.exec("cp", { "-R", wt, nogit })
			assert(cp.ok, cp.stderr)
			process.exec("rm", { "-rf", `{nogit}/.git` })
			local rNoGit = process.exec("bash", { `{nogit}/zn`, "doctor" }, {
				cwd = nogit,
				env = { PATH = bin, HOME = fakeHome },
			})
			t.expect(rNoGit.code).toBe(0)
			t.expect(has(rNoGit.stdout, "doctor: ok")).toBe(true)

			-- symlinked .agents/hooks.json and .agents/agents/verifier.md are refused without following outside (F8)
			local outside = `{f.base}/outside-agents`
			fs.writeDir(outside)
			fs.writeFile(`{outside}/hooks.json`, fs.readFile(`{TOP}/.agents/hooks.json`))
			fs.writeFile(`{outside}/verifier.md`, fs.readFile(`{TOP}/.agents/agents/verifier.md`))
			local origAgyHooks = fs.readFile(`{wt}/.agents/hooks.json`)
			fs.removeFile(`{wt}/.agents/hooks.json`)
			link(`{outside}/hooks.json`, `{wt}/.agents/hooks.json`)
			local rLinkHooks = process.exec("bash", { `{wt}/zn`, "doctor", "--parity" }, {
				cwd = wt,
				env = { PATH = bin, HOME = fakeHome },
			})
			t.expect(rLinkHooks.code).toBe(1)
			t.expect(has(rLinkHooks.stdout, "FAIL parity:hooks")).toBe(true)
			t.expect(has(rLinkHooks.stdout, "link")).toBe(true)
			process.exec("rm", { "-f", `{wt}/.agents/hooks.json` })
			fs.writeFile(`{wt}/.agents/hooks.json`, origAgyHooks)

			local origVer = fs.readFile(`{wt}/.agents/agents/verifier.md`)
			fs.removeFile(`{wt}/.agents/agents/verifier.md`)
			link(`{outside}/verifier.md`, `{wt}/.agents/agents/verifier.md`)
			local rLinkVer = process.exec("bash", { `{wt}/zn`, "doctor", "--parity" }, {
				cwd = wt,
				env = { PATH = bin, HOME = fakeHome },
			})
			t.expect(rLinkVer.code).toBe(1)
			t.expect(has(rLinkVer.stdout, "FAIL parity:verifier")).toBe(true)
			t.expect(has(rLinkVer.stdout, "link")).toBe(true)
			process.exec("rm", { "-f", `{wt}/.agents/agents/verifier.md` })
			fs.writeFile(`{wt}/.agents/agents/verifier.md`, origVer)

			-- linked .agents gives identical skills problem lines from both `skills --check` and `doctor` (F8)
			fs.writeFile(`{outside}/skills.json`, "{bad json\n")
			fs.removeDir(`{wt}/.agents`)
			link(outside, `{wt}/.agents`)
			local skCheck = process.exec("bash", { `{wt}/zn`, "skills", "--check" }, {
				cwd = wt,
				env = { PATH = bin, HOME = fakeHome },
			})
			local docCheck = process.exec("bash", { `{wt}/zn`, "doctor" }, {
				cwd = wt,
				env = { PATH = bin, HOME = fakeHome },
			})
			t.expect(skCheck.code).toBe(1)
			t.expect(docCheck.code).toBe(1)
			t.expect(has(skCheck.stderr, ".agents: a link")).toBe(true)
			t.expect(has(docCheck.stdout, ".agents: a link")).toBe(true)
			t.expect(has(docCheck.stdout, "invalid JSON")).toBe(false)
		end
	)
end)
