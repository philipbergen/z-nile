--!strict
-- c0610 AC5, AC6, AC7: passing spec fixture cleanup (literal and manifest-backed across --jobs 2
-- and --jobs 1, while preserving failing fixtures, runtime dirs, and mid-run fixture-templates),
-- leaked pickman/zn TMPDIR sweep (cross-sandbox live-owner, reused-PID startId mismatch, check.sh
-- EXIT trap, preserving live runs and pickman-spec-lanes-*), and ZN_SCRATCH_DIR routing onto a
-- space-sharing APFS no_log scratch directory with fail-closed checks (including unmeasured check.sh
-- wrapper and symlinked parent roots).
local engine = require("@tests/lib/engine")
local fence = require("@tests/lib/fence")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0610-cleanup`
local REQ = "req" .. "uire"
local CACHE = "." .. "cache"
local BACKUP_ATTR = "com.apple.metadata:com_apple_backup_excludeItem"

local function writeFile(path: string, body: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(path, body)
end

local function writeExec(path: string, body: string)
	writeFile(path, body)
	t.assert(process.exec("chmod", { "+x", path }).ok, `chmod +x {path}`)
end

local function copyTree(srcRoot: string, dstRoot: string, rel: string)
	local src = `{srcRoot}/{rel}`
	if not fs.isFile(src) and not fs.isDir(src) then
		return
	elseif fs.isDir(src) then
		for _, name in fs.readDir(src) do
			copyTree(srcRoot, dstRoot, `{rel}/{name}`)
		end
	else
		writeFile(`{dstRoot}/{rel}`, fs.readFile(src))
	end
end

local function assertStamped(dir: string, label: string)
	local marker = `{dir}/.metadata_never_index`
	t.assert(fs.isFile(marker), `{label}: missing {marker}`)
	t.assert(not process.exec("test", { "-L", marker }).ok, `{label}: {marker} must not be a symlink`)
	if process.os == "macos" then
		local r = process.exec("xattr", { "-s", "-px", BACKUP_ATTR, dir })
		t.assert(r.ok, `{label}: missing {BACKUP_ATTR} on {dir}: {r.stderr}`)
		local hex = string.lower((string.gsub(r.stdout, "%s+", "")))
		t.assert(
			string.sub(hex, 1, 16) == "62706c6973743030"
				and string.find(hex, "636f6d2e6170706c652e6261636b757064", 1, true) ~= nil,
			`{label}: unexpected backup exclude xattr hex: {hex}`
		)
	end
end

local function makeRunnerRepo(name: string): string
	local repo = `{BASE}/{name}`
	if fs.isDir(repo) then
		fs.removeDir(repo)
	end
	fs.writeDir(repo)
	engine.copy(TOP, repo)
	engine.roots(repo)
	for _, rel in
		{
			"z-nile/tests/run.luau",
			"z-nile/tests/lib",
			"z-nile/tests/vacuous-exempt.txt",
			"z-nile/.luaurc",
			".luaurc",
			"rokit.toml",
			".gitignore",
		}
	do
		copyTree(TOP, repo, rel)
	end
	if fs.isDir(`{repo}/z-nile/lib/git-hooks`) then
		process.exec("chmod", { "-R", "+x", `{repo}/z-nile/lib/git-hooks` })
	end
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init")
	fixture.git(repo, { "add", "-A" })
	-- Per-commit fixture identity keeps repo/.git/config free of user.email (satisfies both fence.luau:970 and repo-fence).
	fixture.git(repo, {
		"-c",
		"user.name=c0610",
		"-c",
		"user.email=c0610@example.invalid",
		"commit",
		"-qm",
		"seed",
	})
	return repo
end

-- The real Go zn (c0524): the runner's prebuilt binary, else this checkout's ./zn
local function realZn(): string
	local prebuilt = process.env.ZN_PREBUILT_ZN or ""
	if prebuilt ~= "" then
		return prebuilt
	end
	return `{TOP}/zn`
end

local function writeStubGateTools(repo: string, goLog: string?)
	fs.writeDir(`{repo}/bin`)
	fs.writeDir(`{repo}/home/.lune/.typedefs/0.10.5`)
	for _, tool in { "stylua", "selene", "luau-lsp" } do
		writeExec(`{repo}/bin/{tool}`, "#!/bin/sh\nexit 0\n")
	end
	writeExec(
		`{repo}/bin/curl`,
		'#!/bin/sh\no=; while [ $# -gt 0 ]; do [ "$1" = -o ] && o=$2; shift; done; echo "-- defs" > "$o"\n'
	)
	local logLine = if goLog
		then `printf "GOCACHE=%s GOTMPDIR=%s TMPDIR=%s\\n" "$GOCACHE" "$GOTMPDIR" "$TMPDIR" >> "{goLog}"\n`
		else ""
	writeExec(
		`{repo}/bin/go`,
		`#!/bin/sh\nif [ "$1" = version ]; then echo "go version go1.24.0 darwin/arm64"; exit 0; fi\n`
			.. `if [ "$1" = env ] && [ "$2" = GOVERSION ]; then echo "go1.24.0"; exit 0; fi\n`
			.. logLine
			.. 'if [ "$1" = build ]; then o=; while [ $# -gt 0 ]; do [ "$1" = -o ] && o=$2; shift; done; [ -n "$o" ] && echo bin > "$o"; fi\n'
			.. "exit 0\n"
	)
	writeExec(
		`{repo}/bin/lune`,
		'#!/bin/sh\nif [ "$1" = --version ]; then echo "lune 0.10.5"; exit 0; fi\n'
			.. 'if [ "$2" = z-nile/roots ] && [ "$4" = --projects ]; then printf "z-nile\\tz-nile\\t.trackers/z-nile\\n"; exit 0; fi\n'
			.. 'if [ "$2" = z-nile/roots ] && [ "$4" = --luau-dirs ]; then echo "z-nile"; exit 0; fi\n'
			.. 'if [ "$2" = z-nile/affected ]; then echo "no"; exit 0; fi\n'
			.. "exit 0\n"
	)
	-- c0524 override: the gate calls the Go zn where it ran the Luau engine and scripts through lune, so the fixture fakes
	-- zn as it faked lune (the gate's calls set ZN_GO_BIN to it, which ./zn runs first): roots and affected answer as the
	-- stub lune did, the commands that were lune scripts or engine commands answer nothing, reap stops nothing, and the
	-- commands that were real before (replace-file, run) go to the real Go zn
	writeExec(
		`{repo}/bin/zn`,
		'#!/bin/sh\ncase "$1" in\n'
			.. '  roots) if [ "$2" = --projects ]; then printf "z-nile\\tz-nile\\t.trackers/z-nile\\n"; else echo "z-nile"; fi; exit 0 ;;\n'
			.. '  affected) echo "no"; exit 0 ;;\n'
			.. "  static-cache|proof-cache|settings|watch-check|reach-check|skills|doctor|reap) exit 0 ;;\n"
			.. "esac\n"
			.. `exec "{realZn()}" "$@"\n`
	)
end

local function runTopRunner(
	repo: string,
	args: { string },
	extraEnv: { [string]: string }?
): {
	ok: boolean,
	code: number,
	stdout: string,
	stderr: string,
}
	local env: { [string]: string } = {
		PICKMAN_TEST_FENCE = "",
		ZN_MEASURED = "1",
		ZN_SPEC_CACHE = "off",
		ZN_LUAU_SPECS = "run",
		ZN_LIVE = "off",
		-- c0524 override: the runner bounds itself with the Go zn, and the fixture's ./zn would run the .cache/bin/zn a
		-- stubbed gate's fake go build left there, so the runner is handed the real one
		ZN_GO_BIN = realZn(),
	}
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	local argv = { "run", "tests/run", "--" }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = process.exec("lune", argv, { cwd = `{repo}/z-nile`, env = env })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

local function makeFixtureSpec(fxName: string, shouldPass: boolean): string
	local assertLine = if shouldPass then "\t\tt.expect(1).toBe(1)" else "\t\tt.expect(1).toBe(2)"
	return table.concat({
		"--!strict",
		`local fs = {REQ}("@lune/fs")`,
		`local t = {REQ}("@tests/lib/t")`,
		`return t.spec("fx-{fxName}", function(it)`,
		`\tit("creates fixture", function()`,
		`\t\tfs.writeDir("{CACHE}/{fxName}/sub")`,
		`\t\tfs.writeFile("{CACHE}/{fxName}/sub/data.txt", "hello")`,
		assertLine,
		"\tend)",
		"end)",
		"",
	}, "\n")
end

-- Spec whose fixture path has NO literal ".cache/" substring in source, exercising ZN_FIXTURE_MANIFEST via trackerfix.build.
local function makeManifestFixtureSpec(fxName: string, shouldPass: boolean): string
	local assertLine = if shouldPass then "\t\tt.expect(1).toBe(1)" else "\t\tt.expect(1).toBe(2)"
	return table.concat({
		"--!strict",
		`local t = {REQ}("@tests/lib/t")`,
		`local trackerfix = {REQ}("@tests/lib/trackerfix")`,
		`return t.spec("manifest-{fxName}", function(it)`,
		`\tit("creates dynamic fixture via trackerfix", function()`,
		`\t\tlocal fx = trackerfix.build("{fxName}", nil, \{ noLessons = true \})`,
		"\t\tt.assert(#fx.base > 0, 'fixture base')",
		assertLine,
		"\tend)",
		"end)",
		"",
	}, "\n")
end

return t.spec("c0610 fixture cleanup, TMPDIR sweep, and ZN_SCRATCH_DIR routing", function(it)
	it(
		"AC5: tests/run and check.sh delete passing spec fixture dirs while preserving failing fixtures and runtime dirs",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)

			local repo = makeRunnerRepo("ac5")
			local zCache = `{repo}/z-nile/{CACHE}`
			writeFile(`{repo}/z-nile/tests/pass_fx.spec.luau`, makeFixtureSpec("c0610-fx-pass", true))
			writeFile(`{repo}/z-nile/tests/fail_fx.spec.luau`, makeFixtureSpec("c0610-fx-fail", false))
			writeFile(
				`{repo}/z-nile/tests/dyn_pass.spec.luau`,
				makeManifestFixtureSpec("c0610-dyn-pass", true)
			)
			writeFile(
				`{repo}/z-nile/tests/dyn_fail.spec.luau`,
				makeManifestFixtureSpec("c0610-dyn-fail", false)
			)

			-- Seed runtime dir + regular file that must survive passing cleanup.
			fs.writeDir(`{zCache}/sim`)
			fs.writeFile(`{zCache}/sim/replay.txt`, "keep-sim")
			fs.writeFile(`{zCache}/keep.txt`, "keep-file")

			local rPass = runTopRunner(repo, { "tests/pass_fx.spec.luau" })
			t.assert(rPass.ok, `passing spec failed: {rPass.stdout}{rPass.stderr}`)
			t.expect(fs.isDir(`{zCache}/c0610-fx-pass`)).toBe(false)
			t.expect(fs.isFile(`{zCache}/sim/replay.txt`)).toBe(true)
			t.expect(fs.isFile(`{zCache}/keep.txt`)).toBe(true)
			t.expect(fs.isFile(`{zCache}/.git`)).toBe(true)
			assertStamped(zCache, "tests/run z-nile .cache")

			-- Mixed concurrent (--jobs 2) run with manifest-backed non-literal fixtures: passing deleted, failing preserved.
			local rMix2 =
				runTopRunner(repo, { "--jobs", "2", "tests/dyn_pass.spec.luau", "tests/dyn_fail.spec.luau" })
			t.expect(rMix2.ok).toBe(false)
			t.expect(fs.isDir(`{zCache}/c0610-dyn-pass`)).toBe(false)
			t.expect(fs.isDir(`{zCache}/c0610-dyn-fail`)).toBe(true)
			fs.removeDir(`{zCache}/c0610-dyn-fail`)

			-- Mixed serial (--jobs 1) run (failing spec FIRST, passing spec SECOND): manifest rotates per file so
			-- the second passing spec NEVER deletes the earlier failing spec's manifest-recorded fixture.
			local rMix1 =
				runTopRunner(repo, { "--jobs", "1", "tests/dyn_fail.spec.luau", "tests/dyn_pass.spec.luau" })
			t.expect(rMix1.ok).toBe(false)
			t.expect(fs.isDir(`{zCache}/c0610-dyn-pass`)).toBe(false)
			t.expect(fs.isDir(`{zCache}/c0610-dyn-fail`)).toBe(true)
			fs.removeDir(`{zCache}/c0610-dyn-fail`)

			-- Mixed literal concurrent run also deletes passing and preserves failing.
			local rLit =
				runTopRunner(repo, { "--jobs", "2", "tests/pass_fx.spec.luau", "tests/fail_fx.spec.luau" })
			t.expect(rLit.ok).toBe(false)
			t.expect(fs.isDir(`{zCache}/c0610-fx-pass`)).toBe(false)
			t.expect(fs.isDir(`{zCache}/c0610-fx-fail`)).toBe(true)
			t.expect(fs.isFile(`{zCache}/c0610-fx-fail/sub/data.txt`)).toBe(true)

			-- Passing check.sh sweeps retained fixture dirs in .cache while preserving check.rbxl and runtime dirs,
			-- and skips the sweep safely if tests-run.lock is held by a concurrent run.
			writeStubGateTools(repo, nil)
			fs.writeDir(`{zCache}/c0610-stale-retained/sub`)
			fs.writeFile(`{zCache}/check.rbxl`, "place-bytes")
			fs.writeDir(`{zCache}/tests-run.lock`)
			local gLocked = process.exec("bash", { "z-nile/check.sh", "--project", "z-nile", "--full" }, {
				cwd = repo,
				env = {
					PATH = `{repo}/bin:{process.env.PATH or ""}`,
					HOME = `{repo}/home`,
					ZN_GO_BIN = `{repo}/bin/zn`,
					ZN_MEASURED = "1",
					ZN_LIVE = "off",
				},
			})
			t.assert(gLocked.ok, `stubbed check.sh --full (locked) failed: {gLocked.stdout}{gLocked.stderr}`)
			t.expect(fs.isDir(`{zCache}/c0610-stale-retained`)).toBe(true)
			fs.removeDir(`{zCache}/tests-run.lock`)

			local gPass = process.exec("bash", { "z-nile/check.sh", "--project", "z-nile", "--full" }, {
				cwd = repo,
				env = {
					PATH = `{repo}/bin:{process.env.PATH or ""}`,
					HOME = `{repo}/home`,
					ZN_GO_BIN = `{repo}/bin/zn`,
					ZN_MEASURED = "1",
					ZN_LIVE = "off",
				},
			})
			t.assert(gPass.ok, `stubbed check.sh --full failed: {gPass.stdout}{gPass.stderr}`)
			t.expect(fs.isDir(`{zCache}/c0610-stale-retained`)).toBe(false)
			t.expect(fs.isFile(`{zCache}/check.rbxl`)).toBe(true)
			t.expect(fs.isFile(`{zCache}/sim/replay.txt`)).toBe(true)
		end
	)

	it(
		"AC6: tests/run and check.sh sweep dead-owner and stale leaked pickman/zn dirs in TMPDIR without deleting live runs or shared lanes",
		function()
			local repo = makeRunnerRepo("ac6")
			writeFile(`{repo}/z-nile/tests/noop.spec.luau`, makeFixtureSpec("c0610-ac6-fx", true))

			local myPid = trim(process.exec("sh", { "-c", "echo $PPID" }).stdout)
			local myStartId = fence.startOf(myPid)
			t.assert(myStartId ~= nil and myStartId ~= "", `could not read startId for pid {myPid}`)

			local function seedTmpDir(dir: string, tag: string)
				fs.writeDir(dir)
				-- Dead-owner pickman-run.* (nonexistent PID 999999)
				fs.writeDir(`{dir}/pickman-run.dead{tag}`)
				fs.writeFile(`{dir}/pickman-run.dead{tag}/.zn-owner`, "999999 1.0\n")
				-- Reused-PID pickman-run.* (live PID, mismatched startId -> MUST be removed!)
				fs.writeDir(`{dir}/pickman-run.reused{tag}`)
				fs.writeFile(`{dir}/pickman-run.reused{tag}/.zn-owner`, `{myPid} 1.0\n`)
				-- Live-owner pickman-run.* (live PID + matching real startId -> MUST survive!)
				fs.writeDir(`{dir}/pickman-run.live{tag}`)
				fs.writeFile(`{dir}/pickman-run.live{tag}/.zn-owner`, `{myPid} {myStartId}\n`)
				-- Stale unstamped zn-decoy-* (backdated > 1 hour -> MUST be removed!)
				fs.writeDir(`{dir}/zn-decoy-old{tag}`)
				t.assert(
					process.exec("touch", { "-t", "202001010000", `{dir}/zn-decoy-old{tag}` }).ok,
					"touch old"
				)
				-- Fresh unstamped zn-decoy-* (recent mtime < 3600s -> MUST survive!)
				fs.writeDir(`{dir}/zn-decoy-fresh{tag}`)
				-- Protected shared lanes dir & unrelated dir (backdated -> MUST survive!)
				fs.writeDir(`{dir}/pickman-spec-lanes-501`)
				t.assert(
					process.exec("touch", { "-t", "202001010000", `{dir}/pickman-spec-lanes-501` }).ok,
					"touch lanes"
				)
				fs.writeDir(`{dir}/unrelated-tool-dir`)
				t.assert(
					process.exec("touch", { "-t", "202001010000", `{dir}/unrelated-tool-dir` }).ok,
					"touch unrelated"
				)
			end

			local function assertSwept(dir: string, tag: string)
				t.expect(fs.isDir(`{dir}/pickman-run.dead{tag}`)).toBe(false)
				t.expect(fs.isDir(`{dir}/pickman-run.reused{tag}`)).toBe(false)
				t.expect(fs.isDir(`{dir}/zn-decoy-old{tag}`)).toBe(false)
				t.expect(fs.isDir(`{dir}/pickman-run.live{tag}`)).toBe(true)
				t.expect(fs.isDir(`{dir}/zn-decoy-fresh{tag}`)).toBe(true)
				t.expect(fs.isDir(`{dir}/pickman-spec-lanes-501`)).toBe(true)
				t.expect(fs.isDir(`{dir}/unrelated-tool-dir`)).toBe(true)
			end

			-- 1. tests/run TMPDIR sweep
			local tmpRunner = `{BASE}/tmp-sweep-runner`
			seedTmpDir(tmpRunner, "01")
			local r = runTopRunner(repo, { "tests/noop.spec.luau" }, { TMPDIR = tmpRunner })
			t.assert(r.ok, `ac6 runner failed: {r.stdout}{r.stderr}`)
			assertSwept(tmpRunner, "01")

			-- 2. check.sh EXIT-trap TMPDIR sweep (zn_sweep_tmpdir)
			writeStubGateTools(repo, nil)
			local tmpGate = `{BASE}/tmp-sweep-gate`
			seedTmpDir(tmpGate, "02")
			local g = process.exec("bash", { "z-nile/check.sh", "--project", "z-nile", "--static" }, {
				cwd = repo,
				env = {
					PATH = `{repo}/bin:{process.env.PATH or ""}`,
					HOME = `{repo}/home`,
					ZN_GO_BIN = `{repo}/bin/zn`,
					TMPDIR = tmpGate,
					ZN_MEASURED = "1",
					ZN_LIVE = "off",
				},
			})
			t.assert(g.ok, `ac6 check.sh failed: {g.stdout}{g.stderr}`)
			assertSwept(tmpGate, "02")
		end
	)

	it(
		"AC7: ZN_SCRATCH_DIR routes check.sh and tests/run scratch I/O, reports APFS no_log in --plan, and fails closed on invalid paths",
		function()
			local repo = makeRunnerRepo("ac7")
			local scratchRoot = `{BASE}/scratch-vol`
			fs.writeDir(`{scratchRoot}/.fseventsd`)
			fs.writeFile(`{scratchRoot}/.fseventsd/no_log`, "")
			local physScratch = fixture.physical(scratchRoot) :: string

			-- 1. check.sh --plan WITH ZN_MEASURED unset (tests real outer wrapper!) reports scratch + no_log: yes and writes NOTHING.
			local planYes = process.exec("bash", { "z-nile/check.sh", "--project", "z-nile", "--plan" }, {
				cwd = repo,
				env = { ZN_SCRATCH_DIR = scratchRoot, ZN_MEASURED = "", ZN_LIVE = "off" },
			})
			t.assert(planYes.ok, `plan yes failed: {planYes.stdout}{planYes.stderr}`)
			t.assert(has(planYes.stdout, `scratch: {physScratch} (no_log: yes)`), planYes.stdout)
			t.expect(fs.isDir(`{repo}/{CACHE}`)).toBe(false)
			t.expect(fs.isDir(`{scratchRoot}/tmp`)).toBe(false)
			t.expect(fs.isDir(`{scratchRoot}/go-build`)).toBe(false)

			-- Invalid ZN_SCRATCH_DIR with ZN_MEASURED unset also exits 2 and writes NOTHING (no measure.tsv under the cache dir).
			local badUnmeasured = process.exec(
				"bash",
				{ "z-nile/check.sh", "--project", "z-nile", "--plan" },
				{
					cwd = repo,
					env = { ZN_SCRATCH_DIR = "relative/bad", ZN_MEASURED = "", ZN_LIVE = "off" },
				}
			)
			t.expect(badUnmeasured.code).toBe(2)
			t.assert(has(badUnmeasured.stderr, "ZN_SCRATCH_DIR"), badUnmeasured.stderr)
			t.expect(fs.isDir(`{repo}/{CACHE}`)).toBe(false)

			-- Without .fseventsd/no_log -> reports no_log: no.
			fs.removeFile(`{scratchRoot}/.fseventsd/no_log`)
			local planNo = process.exec("bash", { "z-nile/check.sh", "--project", "z-nile", "--plan" }, {
				cwd = repo,
				env = { ZN_SCRATCH_DIR = scratchRoot, ZN_MEASURED = "1", ZN_LIVE = "off" },
			})
			t.assert(planNo.ok, planNo.stderr)
			t.assert(has(planNo.stdout, `scratch: {physScratch} (no_log: no)`), planNo.stdout)
			fs.writeFile(`{scratchRoot}/.fseventsd/no_log`, "")

			-- 2. tests/run routes runTemp (spec TMPDIR) into <scratch>/tmp/pickman-run.*, stamps <scratch>/tmp, and unsets ZN_SCRATCH_DIR for specs.
			local probeOut = `{repo}/z-nile/{CACHE}/ac7-tmpdir.txt`
			writeFile(
				`{repo}/z-nile/tests/scratch_probe.spec.luau`,
				table.concat({
					"--!strict",
					`local fs = {REQ}("@lune/fs")`,
					`local process = {REQ}("@lune/process")`,
					`local t = {REQ}("@tests/lib/t")`,
					'return t.spec("scratch-probe", function(it)',
					'\tit("sees routed TMPDIR and unset ZN_SCRATCH_DIR", function()',
					`\t\tfs.writeFile("{probeOut}", (process.env.TMPDIR or "") .. "\\n" .. (process.env.ZN_SCRATCH_DIR or "<unset>"))`,
					"\t\tt.expect(1).toBe(1)",
					"\tend)",
					"end)",
					"",
				}, "\n")
			)
			local rScratch = runTopRunner(repo, { "tests/scratch_probe.spec.luau" }, {
				ZN_SCRATCH_DIR = scratchRoot,
			})
			t.assert(rScratch.ok, `runner with ZN_SCRATCH_DIR failed: {rScratch.stdout}{rScratch.stderr}`)
			local lines = string.split(fs.readFile(probeOut), "\n")
			t.assert(
				string.sub(lines[1] or "", 1, #`{physScratch}/tmp/pickman-run.`)
					== `{physScratch}/tmp/pickman-run.`,
				`expected TMPDIR under {physScratch}/tmp/pickman-run., got {lines[1]}`
			)
			t.expect(lines[2]).toBe("<unset>")
			assertStamped(`{physScratch}/tmp`, "tests/run ZN_SCRATCH_DIR/tmp")

			-- 3. Stubbed check.sh routes GOCACHE and GOTMPDIR onto ZN_SCRATCH_DIR.
			fs.writeDir(`{repo}/z-nile/go`)
			fs.writeFile(`{repo}/z-nile/go/go.mod`, "module znile\n\ngo 1.24\n")
			local goLog = `{BASE}/go-env.log`
			writeStubGateTools(repo, goLog)
			local gScratch = process.exec("bash", { "z-nile/check.sh", "--project", "z-nile", "--static" }, {
				cwd = repo,
				env = {
					PATH = `{repo}/bin:{process.env.PATH or ""}`,
					HOME = `{repo}/home`,
					ZN_GO_BIN = `{repo}/bin/zn`,
					ZN_SCRATCH_DIR = scratchRoot,
					ZN_MEASURED = "1",
					ZN_LIVE = "off",
				},
			})
			t.assert(gScratch.ok, `check.sh with ZN_SCRATCH_DIR failed: {gScratch.stdout}{gScratch.stderr}`)
			local logged = fs.readFile(goLog)
			t.assert(has(logged, `GOCACHE={physScratch}/go-build`), logged)
			t.assert(has(logged, `GOTMPDIR={physScratch}/tmp`), logged)
			t.assert(has(logged, `TMPDIR={physScratch}/tmp`), logged)
			t.expect(fs.isDir(`{repo}/{CACHE}/go-build`)).toBe(false)

			-- 4. Invalid ZN_SCRATCH_DIR values (incl. symlinked parent resolving inside checkout) fail closed (exit 2).
			local symScratch = `{BASE}/scratch-link`
			t.assert(process.exec("ln", { "-s", scratchRoot, symScratch }).ok, "symlink scratch")
			local insideCheckout = `{repo}/inside-scratch`
			fs.writeDir(insideCheckout)
			local repoAlias = `{BASE}/ac7-alias`
			t.assert(process.exec("ln", { "-s", repo, repoAlias }).ok, "symlink repo alias")
			local viaSymParent = `{repoAlias}/inside-scratch`
			for _, badVal in
				{ "relative/scratch", `{BASE}/does-not-exist`, symScratch, insideCheckout, viaSymParent }
			do
				local badGate = process.exec("bash", { "z-nile/check.sh", "--project", "z-nile", "--plan" }, {
					cwd = repo,
					env = { ZN_SCRATCH_DIR = badVal, ZN_MEASURED = "1", ZN_LIVE = "off" },
				})
				t.expect({ kind = "gate", val = badVal, code = badGate.code })
					.toEqual({ kind = "gate", val = badVal, code = 2 })
				t.assert(has(badGate.stderr, "ZN_SCRATCH_DIR"), badGate.stderr)

				local badRun = runTopRunner(repo, { "tests/scratch_probe.spec.luau" }, {
					ZN_SCRATCH_DIR = badVal,
				})
				t.expect({ kind = "runner", val = badVal, code = badRun.code })
					.toEqual({ kind = "runner", val = badVal, code = 2 })
				t.assert(has(badRun.stderr, "ZN_SCRATCH_DIR"), badRun.stderr)
			end

			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			t.expect(fs.isDir(BASE)).toBe(false)
		end
	)
end)
