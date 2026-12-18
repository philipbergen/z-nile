--!strict
-- c0521 AC5: Unjailed live macOS parity for `./zn reap` (freshly built Go `zn` against the Luau form's output).
-- c0524 (G11): the Luau form is gone; each parity case pins the Go output to the text the Luau `zn reap` printed
-- at the cutover's merge base (captured by E9), so the Luau leg is the literal it printed.
-- `ps` and `lsof` are setuid and cannot run inside tests/run's macOS jail, so check.sh runs this
-- script directly (bounded by `./zn run --time 120`), matching c0191/reap-e2e.luau.
-- Builds Go `zn` in a fresh $TMPDIR folder, cleans up all decoys and temp files on exit, and never
-- writes to the real repository.
-- Requires only @lune/* (c0460).
local fs = require("@lune/fs")
local process = require("@lune/process")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function physicalDir(dir: string): string
	local r = process.exec("pwd", { "-P" }, { cwd = dir })
	if not r.ok then
		error(`pwd -P {dir} failed: {r.stderr}`, 0)
	end
	return trim(r.stdout)
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local tmpBase = (string.gsub(process.env.TMPDIR or "", "/+$", ""))
if tmpBase == "" then
	tmpBase = "/tmp"
end
local mk = process.exec("mktemp", { "-d", `{tmpBase}/zn-c0521-reap.XXXXXX` })
if not mk.ok then
	error(`mktemp failed: {mk.stderr}`, 0)
end
local TMP = physicalDir(trim(mk.stdout))
local SKIP_ZNILE: { [string]: boolean } = {
	[".cache"] = true,
	tests = true,
	[".tracker"] = true,
	[".trackers"] = true,
	next = true,
	["compaction.txt"] = true,
	["watch-passed"] = true,
}

local function stageCheckout(top: string, dst: string)
	fs.writeDir(dst)
	local function cp(from: string, to: string)
		local r = process.exec("cp", { "-R", from, to })
		if not r.ok then
			error(`cp {from} -> {to} failed: {r.stderr}`, 0)
		end
	end
	cp(`{top}/zn`, `{dst}/zn`)
	if fs.isDir(`{top}/scripts`) then
		cp(`{top}/scripts`, `{dst}/scripts`)
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, name in fs.readDir(`{top}/z-nile`) do
		if not SKIP_ZNILE[name] then
			cp(`{top}/z-nile/{name}`, `{dst}/z-nile/{name}`)
		end
	end
	local function git(args: { string })
		local full: { string } = { "-C", dst }
		for _, a in args do
			table.insert(full, a)
		end
		local r = process.exec("git", full)
		if not r.ok then
			error(`git {table.concat(args, " ")} failed: {r.stderr}`, 0)
		end
	end
	git({ "init", "-q", "-b", "main" })
	git({ "config", "user.name", "c0521" })
	git({ "config", "user.email", "c0521@example.invalid" })
	git({ "add", "-A" })
	git({ "commit", "-qm", "seed" })
end

local failed = 0
local function expect(name: string, ok: boolean, detail: string?)
	if ok then
		print(`ok   {name}`)
	else
		print(`FAIL {name}{if detail then ": " .. detail else ""}`)
		failed += 1
	end
end

local decoyPid = ""
local decoyLstart = ""

local function cleanupDecoy()
	if decoyPid ~= "" and decoyLstart ~= "" then
		local now = process.exec("ps", { "-o", "lstart=", "-p", decoyPid })
		if trim(now.stdout) == decoyLstart then
			process.exec("kill", { "-KILL", decoyPid })
		end
	end
end

local ok, runErr = pcall(function(): boolean
	local srcDir = `{TMP}/src`
	local goCache = `{TMP}/gocache`
	local znCache = `{TMP}/zncache`
	local goBin = `{TMP}/zn`
	fs.writeDir(znCache)
	stageCheckout(TOP, srcDir)

	local build = process.exec("bash", {
		`{srcDir}/z-nile/lib/znbuild.sh`,
		"--checkout",
		srcDir,
		"--go-dir",
		`{srcDir}/z-nile/go`,
		"--out",
		goBin,
	}, {
		env = { GOCACHE = goCache },
	})
	if not build.ok then
		error(`znbuild.sh failed ({build.code}):\n{build.stdout}{build.stderr}`, 0)
	end

	local function runGo(args: { string }): process.ExecResult
		local argv = { "reap" }
		for _, a in args do
			table.insert(argv, a)
		end
		return process.exec(goBin, argv, {
			cwd = TOP,
			env = { ZN_CACHE = znCache },
		})
	end

	if process.os ~= "macos" then
		local rg = runGo({})
		expect(
			"non-macOS refusal parity",
			rg.code == 2 and rg.stdout == "" and has(rg.stderr, "reap: "),
			`go=({rg.code},{rg.stderr})`
		)
		return true
	end

	local emptyDir = `{TMP}/empty`
	fs.writeDir(emptyDir)

	-- 1. Option refusal exact exit-code, stdout, and stderr parity
	-- luau: the exit code, stdout and stderr the Luau `zn reap` printed at the merge base (E9)
	type Luau = { code: number, stdout: string, stderr: string }
	local refusalCases: { { name: string, args: { string }, luau: Luau } } = {
		{
			name = "invalid --min-age",
			args = { "--min-age", "notanumber" },
			luau = { code = 2, stdout = "", stderr = "reap: --min-age needs a whole number of seconds\n" },
		},
		{
			name = "invalid --conversation (..)",
			args = { "--conversation", "bad..id" },
			luau = {
				code = 2,
				stdout = "",
				stderr = "reap: --conversation bad..id is not a valid conversation id\n",
			},
		},
		{
			name = "refused --root /",
			args = { "--root", "/" },
			luau = {
				code = 2,
				stdout = "",
				stderr = "reap: --root / must be an absolute folder that is neither / nor the home folder\n",
			},
		},
		{
			name = "refused --min-age 5 without --root",
			args = { "--min-age", "5" },
			luau = {
				code = 2,
				stdout = "",
				stderr = "reap: --min-age 5 is under 60 seconds: name a --root to use it\n",
			},
		},
		{
			name = "refused --under 1",
			args = { "--under", "1", "--root", emptyDir },
			luau = { code = 2, stdout = "", stderr = "reap: --under 1 is no session's process\n" },
		},
	}
	for _, tc in refusalCases do
		local rl = tc.luau
		local rg = runGo(tc.args)
		expect(
			`AC5 refusal parity: {tc.name}`,
			rl.code == 2 and rg.code == 2 and rl.stdout == rg.stdout and rl.stderr == rg.stderr,
			`luau=({rl.code}, out={rl.stdout}, err={rl.stderr}) vs go=({rg.code}, out={rg.stdout}, err={rg.stderr})`
		)
	end

	-- 2. Empty --dry-run --root parity (using a fresh empty ZN_CACHE to prove Go zn ran reap natively without extracting embedded Lune)
	local freshCache = `{TMP}/fresh-zncache`
	fs.writeDir(freshCache)
	-- the Luau form's output at the merge base (E9)
	local rEmptyL = { code = 0, stdout = "", stderr = "reap: no leaked processes\n" }
	local rEmptyG = process.exec(goBin, { "reap", "--dry-run", "--min-age", "0", "--root", emptyDir }, {
		cwd = TOP,
		env = { ZN_CACHE = freshCache },
	})
	expect(
		"AC5 Go zn reap runs natively without extracting embedded Lune payload",
		#fs.readDir(freshCache) == 0,
		`expected empty ZN_CACHE after native Go reap, found {#fs.readDir(freshCache)} entries`
	)
	expect(
		"AC5 empty --dry-run --root parity",
		rEmptyL.code == 0
			and rEmptyG.code == 0
			and rEmptyL.stdout == ""
			and rEmptyG.stdout == ""
			and rEmptyL.stderr == "reap: no leaked processes\n"
			and rEmptyG.stderr == rEmptyL.stderr,
		`luau=({rEmptyL.code}, {rEmptyL.stderr}) go=({rEmptyG.code}, {rEmptyG.stderr})`
	)

	-- 3. Live orphaned decoy in throwaway --root folder: both report would stop with identical PID, reason, cwd
	local decoyDir = `{TMP}/in`
	fs.writeDir(decoyDir)
	local spawn = process.exec("sh", {
		"-c",
		'( cd "$1"; perl -e "sleep 60" >/dev/null 2>&1 & echo $! )',
		"sh",
		decoyDir,
	})
	if not spawn.ok then
		error(`spawn decoy failed: {spawn.stderr}`, 0)
	end
	decoyPid = trim(spawn.stdout)
	-- Wait briefly for subshell exit so decoy ppid == 1
	for _ = 1, 50 do
		local pp = trim(process.exec("ps", { "-o", "ppid=", "-p", decoyPid }).stdout)
		if pp == "1" then
			break
		end
		process.exec("sleep", { "0.05" })
	end
	decoyLstart = trim(process.exec("ps", { "-o", "lstart=", "-p", decoyPid }).stdout)

	local rDryG = runGo({ "--dry-run", "--min-age", "0", "--root", decoyDir })
	local wantPid = `reap: would stop pid {decoyPid}`
	expect(
		"AC5 live orphan --dry-run parity",
		rDryG.code == 0
			and rDryG.stdout == ""
			and has(rDryG.stderr, wantPid)
			and has(rDryG.stderr, "orphaned (its parent is gone)")
			and has(rDryG.stderr, `cwd {decoyDir}:`),
		`go=({rDryG.code}, {rDryG.stderr})`
	)
	-- Neither dry-run signaled the decoy
	local stillUp = trim(process.exec("ps", { "-o", "lstart=", "-p", decoyPid }).stdout)
	expect("AC5 --dry-run signaled nothing", stillUp == decoyLstart and decoyLstart ~= "")
	return true
end)

cleanupDecoy()
process.exec("chmod", { "-R", "u+w", TMP })
pcall(fs.removeDir, TMP)

if not ok then
	print(`FAIL reap-parity crashed: {runErr}`)
	process.exit(1)
end
process.exit(if failed == 0 then 0 else 1)
