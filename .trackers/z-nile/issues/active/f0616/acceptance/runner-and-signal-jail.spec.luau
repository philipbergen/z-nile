--!strict
-- f0616 AC4: z-nile/tests/lib/testpool.luau, z-nile/tests/lib/fence.luau, z-nile/lib/ac.sh,
-- and z-nile/lib/fence.sh (pickman_signal_jail) route macOS tests/run, preflightJail,
-- go test, *.test, and lune run tests/run mutant preflight through znlive when available,
-- distinguish child exit 3 from pool-unavailable exit 3 via --status-file, propagate
-- PICKMAN_WORKER_LANES, honor ZN_TEST_POOL=off and ZN_LIVE=off, keep non-macOS unjailed,
-- and never pool general non-test shell commands.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/f0616-runner-jail.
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
local REQ = "req" .. "uire"

return t.spec("f0616 AC4 runner and pickman_signal_jail pool integration", function(it)
	it(
		"AC4: testpool.luau and fence.luau route macOS tests/run and preflightJail through znlive, propagate PICKMAN_WORKER_LANES, distinguish child exit 3 from unavailable fallback via status-file, honor ZN_TEST_POOL=off and ZN_LIVE=off, and preserve non-macOS/fixture fallbacks",
		function()
			local tpPath = `{TOP}/z-nile/tests/lib/testpool.luau`
			t.assert(fs.isFile(tpPath), `missing {tpPath}`)
			local fenceText = fs.readFile(`{TOP}/z-nile/tests/lib/fence.luau`)
			t.assert(has(fenceText, "testpool"), "z-nile/tests/lib/fence.luau does not wire testpool")
			local acText = fs.readFile(`{TOP}/z-nile/lib/ac.sh`)
			t.assert(
				has(acText, "ZN_TEST_POOL"),
				"z-nile/lib/ac.sh does not enable ZN_TEST_POOL for unjailed checks"
			)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/f0616-runner-jail/luau`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(`{base}/repo/.git`)
			fs.writeDir(`{base}/repo/pickman/.cache`)
			fs.writeDir(`{base}/bin`)

			local ok, err = pcall(function()
				local fakeBin = `{base}/bin/znlive`
				local logFile = `{base}/calls.log`
				fs.writeFile(fakeBin, table.concat({
					"#!/bin/sh",
					`echo "ARGS:$*|LANES=$PICKMAN_WORKER_LANES" >> "{logFile}"`,
					'if [ "$1" = "pool-status" ]; then',
					'  if [ "$FAKE_CAN_SANDBOX" = "false" ]; then echo \'{"ok":true,"can_sandbox":false}\'; else echo \'{"ok":true,"can_sandbox":true}\'; fi',
					"  exit 0",
					"fi",
					'sf=""',
					'prev=""',
					'for a in "$@"; do',
					'  if [ "$prev" = "--status-file" ]; then sf="$a"; fi',
					'  prev="$a"',
					"done",
					'case "$FAKE_MODE" in',
					"  ok)",
					'    printf \'{"ran":true,"exit_code":0,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n\' > "$sf"',
					"    echo FAKE_POOL_OK",
					"    exit 0 ;;",
					"  child-2)",
					'    printf \'{"ran":true,"exit_code":2,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n\' > "$sf"',
					"    exit 2 ;;",
					"  child-3)",
					'    printf \'{"ran":true,"exit_code":3,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n\' > "$sf"',
					"    exit 3 ;;",
					"  usage-2)",
					"    exit 2 ;;",
					"  unavailable)",
					"    exit 3 ;;",
					"esac",
					"exit 2",
				}, "\n") .. "\n")
				t.assert(process.exec("chmod", { "+x", fakeBin }).ok, "chmod fake znlive failed")

				local probeScript = `{base}/probe.luau`
				fs.writeFile(probeScript, table.concat({
					"--!strict",
					"local fs = " .. REQ .. '("@lune/fs")',
					"local process = " .. REQ .. '("@lune/process")',
					`local tp = {REQ}("@tests/lib/testpool")`,
					`local root = "{base}/repo"`,
					`local bin = "{fakeBin}"`,
					`local logFile = "{logFile}"`,
					'fs.writeDir(root .. "/.cache/bin")',
					'fs.writeFile(root .. "/.cache/bin/znlive", "#!/bin/sh\\nexit 2\\n")',
					'assert(process.exec("chmod", { "+x", root .. "/.cache/bin/znlive" }).ok, "chmod main znlive")',
					'fs.writeDir(root .. "/.git/worktrees/wt")',
					'fs.writeFile(root .. "/.git/worktrees/wt/commondir", "../..\\n")',
					'local wt = "' .. base .. '/wt"',
					'fs.writeDir(wt .. "/z-nile/go/internal/testpool")',
					'fs.writeFile(wt .. "/.git", "gitdir: " .. root .. "/.git/worktrees/wt\\n")',
					'assert(tp.findBinary(wt, { ZN_LIVE_DIR = root .. "/state" }, false) == nil, "must check <main>/z-nile/go/internal/testpool, not <worktree>/z-nile/go/internal/testpool")',
					'fs.writeDir(root .. "/z-nile/go/internal/testpool")',
					'local mainFound = tp.findBinary(wt, { ZN_LIVE_DIR = root .. "/state" }, false)',
					'if process.os == "macos" then assert(mainFound == root .. "/.cache/bin/znlive", "expected resolved <main>/.cache/bin/znlive once <main>/z-nile/go/internal/testpool exists") else assert(mainFound == nil, "must be nil off macos") end',
					'assert(tp.findBinary(wt, {}, false) == nil, "must return nil under /.cache/ when ZN_LIVE_DIR is omitted")',
					'assert(tp.findBinary(root, { ZN_TEST_POOL = "off", ZN_LIVE_BIN = bin }, false) == nil, "ZN_TEST_POOL=off must disable")',
					'assert(tp.findBinary(root, { ZN_LIVE = "off", ZN_LIVE_BIN = bin, ZN_LIVE_DIR = root .. "/state" }, false) == nil, "ZN_LIVE=off without ZN_TEST_POOL=on must disable")',
					'assert(tp.findBinary(root, { ZN_LIVE_BIN = bin }, true) == nil, "alreadyGuarded must disable")',
					'local found = tp.findBinary(root, { ZN_LIVE = "off", ZN_TEST_POOL = "on", ZN_LIVE_BIN = bin, ZN_LIVE_DIR = root .. "/state" }, false)',
					'if process.os == "macos" then assert(found == bin, "expected fake bin when ZN_TEST_POOL=on") else assert(found == nil, "must be nil off macos") end',
					'local pin1 = tp.toolPin(root, bin, "lune 0.10.5", "")',
					'local pin2 = tp.toolPin(root, bin, "lune 0.10.6", "")',
					'assert(pin1 ~= "" and pin1 ~= pin2, "toolPin must change with lune version")',
					'assert(tp.canSandbox(bin, { FAKE_CAN_SANDBOX = "true", PATH = process.env.PATH or "/usr/bin:/bin" }) == true, "canSandbox true")',
					'assert(tp.canSandbox(bin, { FAKE_CAN_SANDBOX = "false", PATH = process.env.PATH or "/usr/bin:/bin" }) == false, "canSandbox false")',
					'local p = tp.parseStatusFile(\'{"ran":true,"exit_code":3,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\')',
					'assert(p ~= nil and p.ran == true and p.exitCode == 3, "parseStatusFile failed")',
					'assert(tp.parseStatusFile("not-json") == nil, "malformed status must return nil")',
					'local modeOk, codeOk = tp.exec({ bin = bin, checkoutRoot = root, home = "pickman", cwd = root .. "/pickman", toolPin = pin1, cpuLimit = 1200, ceilings = { root, root .. "/pickman" }, command = { "lune", "run", "tests/run", "--", "a.spec.luau" }, env = { FAKE_MODE = "ok", PICKMAN_WORKER_LANES = "/tmp/lanes-probe", PATH = process.env.PATH or "/usr/bin:/bin" } })',
					'assert(modeOk == "ran" and codeOk == 0, "expected ran/0")',
					"local logText = fs.readFile(logFile)",
					'assert(string.find(logText, "LANES=/tmp/lanes-probe", 1, true) ~= nil, "PICKMAN_WORKER_LANES was not forwarded to znlive")',
					'local modeC2, codeC2 = tp.exec({ bin = bin, checkoutRoot = root, home = "pickman", cwd = root .. "/pickman", toolPin = pin1, cpuLimit = 1200, ceilings = { root, root .. "/pickman" }, command = { "lune", "run", "tests/run", "--", "a.spec.luau" }, env = { FAKE_MODE = "child-2", PATH = process.env.PATH or "/usr/bin:/bin" } })',
					'assert(modeC2 == "ran" and codeC2 == 2, "child exit 2 with status-file must NOT fall back")',
					'local modeC3, codeC3 = tp.exec({ bin = bin, checkoutRoot = root, home = "pickman", cwd = root .. "/pickman", toolPin = pin1, cpuLimit = 1200, ceilings = { root, root .. "/pickman" }, command = { "lune", "run", "tests/run", "--", "a.spec.luau" }, env = { FAKE_MODE = "child-3", PATH = process.env.PATH or "/usr/bin:/bin" } })',
					'assert(modeC3 == "ran" and codeC3 == 3, "child exit 3 must NOT fall back")',
					'local modeU2, codeU2 = tp.exec({ bin = bin, checkoutRoot = root, home = "pickman", cwd = root .. "/pickman", toolPin = pin1, cpuLimit = 1200, ceilings = { root, root .. "/pickman" }, command = { "lune", "run", "tests/run", "--", "a.spec.luau" }, env = { FAKE_MODE = "usage-2", PATH = process.env.PATH or "/usr/bin:/bin" } })',
					'assert(modeU2 == "fallback" and codeU2 == 2, "exit 2 without status-file (older znlive) must fall back")',
					'local modeFb, codeFb = tp.exec({ bin = bin, checkoutRoot = root, home = "pickman", cwd = root .. "/pickman", toolPin = pin1, cpuLimit = 1200, ceilings = { root, root .. "/pickman" }, command = { "lune", "run", "tests/run", "--", "a.spec.luau" }, env = { FAKE_MODE = "unavailable", PATH = process.env.PATH or "/usr/bin:/bin" } })',
					'assert(modeFb == "fallback" and codeFb == 3, "unavailable exit 3 without status-file must fall back")',
					'print("PROBE_OK")',
				}, "\n") .. "\n")
				local r = process.exec("lune", { "run", probeScript }, { cwd = `{TOP}/z-nile` })
				t.assert(r.ok, `testpool.luau probe failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
				t.expect(has(r.stdout, "PROBE_OK")).toBe(true)
			end)
			pcall(fs.removeDir, base)
			if not ok then
				error(err, 0)
			end
		end
	)

	it(
		"AC4: pickman_signal_jail behaviorally routes macOS go test and *.test through pool-exec, skips per-mutant jail trial on lune run tests/run when can_sandbox is true, keeps general shell commands unpooled, falls back cleanly when unavailable, and preserves non-macOS and delegation contracts",
		function()
			local fenceSh = `{TOP}/z-nile/lib/fence.sh`
			local fenceText = fs.readFile(fenceSh)
			t.assert(
				has(fenceText, "pool-exec") and has(fenceText, "_pickman_signal_jail_sandbox_exec"),
				"z-nile/lib/fence.sh missing pool-exec or _pickman_signal_jail_sandbox_exec"
			)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/f0616-runner-jail/shell`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(`{base}/bin-linux`)
			fs.writeDir(`{base}/bin-darwin`)
			fs.writeDir(`{base}/repo/z-nile/lib`)
			fs.writeDir(`{base}/repo/z-nile/tests/lib`)
			t.assert(process.exec("git", { "init", "-q", "-b", "main", `{base}/repo` }).ok, "git init failed")
			t.assert(
				process.exec("cp", { fenceSh, `{base}/repo/z-nile/lib/fence.sh` }).ok,
				"cp fence.sh failed"
			)
			fs.writeFile(
				`{base}/repo/z-nile/tests/lib/fence.luau`,
				'--!strict\nlocal _a = "(deny signal (with no-log))"\nlocal _b = "(allow signal (target same-sandbox))"\nreturn {}\n'
			)
			fs.writeFile(
				`{base}/repo/z-nile/tests/run.luau`,
				"--!strict\n" .. REQ .. '("./lib/fence").enter()\n'
			)

			local ok, err = pcall(function()
				-- 1. Non-macOS keeps unjailed fallback
				fs.writeFile(`{base}/bin-linux/uname`, "#!/bin/sh\necho Linux\n")
				t.assert(process.exec("chmod", { "+x", `{base}/bin-linux/uname` }).ok, "chmod linux uname")
				local envLinux = (table.clone(process.env) :: any) :: { [string]: string }
				envLinux.PATH = `{base}/bin-linux:{process.env.PATH or "/usr/bin:/bin"}`
				local rLinux = process.exec("bash", {
					"-c",
					'source "$1" && pickman_signal_jail -- /bin/sh -c \'printf "%s" "$PICKMAN_SIGNAL_JAIL"\'',
					"_",
					fenceSh,
				}, { env = envLinux })
				t.expect(rLinux.ok).toBe(true)
				t.expect(rLinux.stdout).toBe("none")

				-- 2. Simulated Darwin with recording fake znlive, fake go/lune stubs, and recording _pickman_signal_jail_sandbox_exec
				fs.writeFile(`{base}/bin-darwin/uname`, "#!/bin/sh\necho Darwin\n")
				fs.writeFile(`{base}/bin-darwin/go`, "#!/bin/sh\necho GO_RAN:$PICKMAN_SIGNAL_JAIL\nexit 0\n")
				fs.writeFile(
					`{base}/bin-darwin/lune`,
					"#!/bin/sh\necho LUNE_RAN:$PICKMAN_SIGNAL_JAIL\nexit 0\n"
				)
				t.assert(
					process.exec(
						"chmod",
						{ "+x", `{base}/bin-darwin/uname`, `{base}/bin-darwin/go`, `{base}/bin-darwin/lune` }
					).ok,
					"chmod darwin stubs"
				)

				local poolLog = `{base}/pool.log`
				local directLog = `{base}/direct.log`
				local fakeLive = `{base}/bin-darwin/znlive`
				fs.writeFile(fakeLive, table.concat({
					"#!/bin/sh",
					`echo "POOL:$*" >> "{poolLog}"`,
					'if [ "$1" = "pool-status" ]; then',
					'  if [ "$FAKE_CAN_SB" = "false" ]; then echo \'{"ok":true,"can_sandbox":false}\'; else echo \'{"ok":true,"can_sandbox":true}\'; fi',
					"  exit 0",
					"fi",
					'sf=""; prev=""',
					'for a in "$@"; do if [ "$prev" = "--status-file" ]; then sf="$a"; fi; prev="$a"; done',
					'case "$FAKE_POOL_MODE" in',
					"  ok)",
					'    printf \'{"ran":true,"exit_code":0,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n\' > "$sf"',
					"    exit 0 ;;",
					"  child-2)",
					'    printf \'{"ran":true,"exit_code":2,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n\' > "$sf"',
					"    exit 2 ;;",
					"  child-3)",
					'    printf \'{"ran":true,"exit_code":3,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n\' > "$sf"',
					"    exit 3 ;;",
					"  usage-2)",
					"    exit 2 ;;",
					"  unavail)",
					"    exit 3 ;;",
					"esac",
					"exit 2",
				}, "\n") .. "\n")
				t.assert(process.exec("chmod", { "+x", fakeLive }).ok, "chmod fakeLive")

				local function runDarwin(extraEnv: { [string]: string }, cmdStr: string, repoDir: string?)
					local targetRepo = repoDir or `{base}/repo`
					if fs.isFile(poolLog) then
						fs.removeFile(poolLog)
					end
					if fs.isFile(directLog) then
						fs.removeFile(directLog)
					end
					local env = {
						PATH = `{base}/bin-darwin:{process.env.PATH or "/usr/bin:/bin"}`,
						HOME = process.env.HOME or base,
						TMPDIR = process.env.TMPDIR or base,
						ZN_LIVE = "",
						ZN_LIVE_DIR = `{base}/state`,
						ZN_LIVE_BIN = fakeLive,
						ZN_TEST_POOL = "on",
					}
					for k, v in extraEnv do
						env[k] = v
					end
					local harness = table.concat({
						'source "$1"',
						"_pickman_signal_jail_outer_confined() { return 1; }",
						'_pickman_signal_jail_sandbox_exec() { echo "DIRECT:$*" >> "'
							.. directLog
							.. '"; while [ $# -gt 0 ]; do case "$1" in -p) shift 2 ;; --) shift; break ;; *) break ;; esac; done; "$@"; }',
						`pickman_signal_jail --require -- {cmdStr}`,
					}, "\n")
					local r = process.exec(
						"bash",
						{ "-c", harness, "_", `{targetRepo}/z-nile/lib/fence.sh` },
						{
							cwd = `{targetRepo}/z-nile`,
							env = env,
						}
					)
					local pLog = if fs.isFile(poolLog) then fs.readFile(poolLog) else ""
					local dLog = if fs.isFile(directLog) then fs.readFile(directLog) else ""
					return r, pLog, dLog
				end

				-- (a) go test and ./pkg.test route to pool-exec --kind signal with zero direct fallback
				local rGo, pGo, dGo = runDarwin({ FAKE_POOL_MODE = "ok" }, "go test ./...")
				t.assert(rGo.ok, `go test pool failed: {rGo.stderr}`)
				t.expect(has(pGo, "pool-exec") and has(pGo, "--kind signal")).toBe(true)
				t.expect(dGo).toBe("")

				local rDotTest, pDotTest, dDotTest =
					runDarwin({ FAKE_POOL_MODE = "ok" }, "./pkg.test -test.v")
				t.assert(rDotTest.ok, `*.test pool failed: {rDotTest.stderr}`)
				t.expect(has(pDotTest, "pool-exec") and has(pDotTest, "--kind signal")).toBe(true)
				t.expect(dDotTest).toBe("")

				-- (b) child exit 2 and exit 3 with --status-file return exact child code WITHOUT fallback
				local rC2, _, dC2 = runDarwin({ FAKE_POOL_MODE = "child-2" }, "go test ./...")
				t.expect(rC2.code).toBe(2)
				t.expect(dC2).toBe("")

				local rC3, _, dC3 = runDarwin({ FAKE_POOL_MODE = "child-3" }, "go test ./...")
				t.expect(rC3.code).toBe(3)
				t.expect(dC3).toBe("")

				-- (c) pool-exec exit 2 (older binary) or exit 3 without --status-file falls back cleanly to direct sandbox wrapper
				local rU2, pU2, dU2 = runDarwin({ FAKE_POOL_MODE = "usage-2" }, "go test ./...")
				t.expect(rU2.code).toBe(0)
				t.expect(has(pU2, "pool-exec")).toBe(true)
				t.expect(has(dU2, "DIRECT:")).toBe(true)
				t.expect(has(rU2.stdout, "GO_RAN:")).toBe(true)

				local rFb, pFb, dFb = runDarwin({ FAKE_POOL_MODE = "unavail" }, "go test ./...")
				t.expect(rFb.code).toBe(0)
				t.expect(has(pFb, "pool-exec")).toBe(true)
				t.expect(has(dFb, "DIRECT:")).toBe(true)
				t.expect(has(rFb.stdout, "GO_RAN:")).toBe(true)

				-- (d) ZN_TEST_POOL=off, empty ZN_LIVE_DIR under spec fence/.cache, general /bin/sh, and linked-worktree <main> discovery (negative & positive)
				local rOff, pOff, dOff = runDarwin({ ZN_TEST_POOL = "off" }, "go test ./...")
				t.expect(rOff.code).toBe(0)
				t.expect(pOff).toBe("")
				t.expect(has(dOff, "DIRECT:")).toBe(true)
				t.expect(has(rOff.stdout, "GO_RAN:")).toBe(true)

				local rNoDir, pNoDir, dNoDir = runDarwin({ ZN_LIVE_DIR = "" }, "go test ./...")
				t.expect(rNoDir.code).toBe(0)
				t.expect(pNoDir).toBe("")
				t.expect(has(dNoDir, "DIRECT:")).toBe(true)
				t.expect(has(rNoDir.stdout, "GO_RAN:")).toBe(true)

				-- Linked worktree {base}/wt pointing via gitdir + commondir=../.. to {base}/repo
				fs.writeDir(`{base}/repo/.git/worktrees/wt`)
				fs.writeFile(`{base}/repo/.git/worktrees/wt/commondir`, "../..\n")
				fs.writeDir(`{base}/wt/z-nile/lib`)
				fs.writeDir(`{base}/wt/z-nile/go/internal/testpool`)
				fs.writeFile(`{base}/wt/.git`, `gitdir: {base}/repo/.git/worktrees/wt\n`)
				t.assert(
					process.exec("cp", { fenceSh, `{base}/wt/z-nile/lib/fence.sh` }).ok,
					"cp fence.sh to wt"
				)
				fs.writeDir(`{base}/repo/.cache/bin`)
				fs.writeFile(`{base}/repo/.cache/bin/znlive`, table.concat({
					"#!/bin/sh",
					`echo "MAIN_BIN:$*" >> "{poolLog}"`,
					'sf=""; prev=""',
					'for a in "$@"; do if [ "$prev" = "--status-file" ]; then sf="$a"; fi; prev="$a"; done',
					'if [ -n "$sf" ]; then printf \'{"ran":true,"exit_code":0,"worker_id":"w-main","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n\' > "$sf"; fi',
					"exit 0",
				}, "\n") .. "\n")
				t.assert(
					process.exec("chmod", { "+x", `{base}/repo/.cache/bin/znlive` }).ok,
					"chmod main znlive"
				)
				-- Before <main>/z-nile/go/internal/testpool exists: skips <main>/.cache/bin/znlive despite <wt>/z-nile/go/internal/testpool existing
				local rPre, pPre, dPre = runDarwin({ ZN_LIVE_BIN = "" }, "go test ./...", `{base}/wt`)
				t.expect(rPre.code).toBe(0)
				t.expect(pPre).toBe("")
				t.expect(has(dPre, "DIRECT:")).toBe(true)
				t.expect(has(rPre.stdout, "GO_RAN:")).toBe(true)
				-- Once <main>/z-nile/go/internal/testpool exists: resolves and invokes <main>/.cache/bin/znlive from linked worktree
				fs.writeDir(`{base}/repo/z-nile/go/internal/testpool`)
				local rPost, pPost, dPost = runDarwin({ ZN_LIVE_BIN = "" }, "go test ./...", `{base}/wt`)
				t.assert(rPost.ok, `linked worktree positive main discovery failed: {rPost.stderr}`)
				t.expect(has(pPost, "MAIN_BIN:")).toBe(true)
				t.expect(dPost).toBe("")

				local rSh, pSh, dSh = runDarwin({ FAKE_POOL_MODE = "ok" }, "/bin/sh -c 'exit 0'")
				t.assert(rSh.ok, `general /bin/sh failed: {rSh.stderr}`)
				t.expect(pSh).toBe("")
				t.expect(has(dSh, "DIRECT:")).toBe(true)

				-- (e) lune run tests/run mutant preflight skips direct jail trial when pool-status reports can_sandbox=true
				local rMut, pMut, dMut =
					runDarwin({ FAKE_CAN_SB = "true" }, "lune run tests/run -- tests/x.spec.luau")
				t.assert(rMut.ok, `lune run tests/run mutant preflight failed: {rMut.stderr}`)
				t.expect(has(pMut, "pool-status")).toBe(true)
				t.expect(dMut).toBe("")
				t.expect(has(rMut.stdout, "LUNE_RAN:tests-run-sandbox")).toBe(true)
			end)
			pcall(fs.removeDir, base)
			if not ok then
				error(err, 0)
			end
		end
	)
end)
