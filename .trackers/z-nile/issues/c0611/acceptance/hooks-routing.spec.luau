--!strict
-- c0611 AC1: scripts/hooks/{pre-bash,post-edit,post-steps,session-end}.sh run the built `<checkout>/.cache/bin/zn hook
-- <name>` (the ./zn shim when there is none) with no lune, perl or git, never rebuild, and fail as the Design's 1.5 says;
-- `zn hook` keeps every Claude and agy behaviour, spawns no git for normal repositories and outside files, and asks git
-- once when the walk cannot judge. No case here runs the real `zn hook session-end`: the reaper is pinned in Go
-- (R0322 final-review-001 F2), and the wrapper cases use a stand-in zn. Every fixture lives under .cache and is removed
-- before it is seeded.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0611-hooks`
local HOOKS = { "pre-bash", "post-edit", "post-steps", "session-end" }

local function read(rel: string): string
	local p = `{TOP}/{rel}`
	t.assert(fs.isFile(p), `missing file: {rel}`)
	return fs.readFile(p)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function fresh(dir: string): string
	if fs.isDir(dir) then
		fs.removeDir(dir)
	elseif fs.isFile(dir) then
		fs.removeFile(dir)
	end
	fs.writeDir(dir)
	return dir
end

local function chmodX(path: string)
	t.assert(process.exec("chmod", { "+x", path }).ok, `chmod +x {path} failed`)
end

-- the lines a shell runs: comments and blank lines dropped
local function activeShell(rel: string): string
	local out: { string } = {}
	for line in string.gmatch(read(rel), "[^\n]+") do
		if string.match(line, "^%s*#") == nil and string.match(line, "^%s*$") == nil then
			table.insert(out, line)
		end
	end
	return table.concat(out, "\n")
end

-- the zn built from the tree under test: tests/run builds <checkout>/.cache/bin/zn once and hands it down
local function prebuiltZn(): string
	local p = process.env.ZN_PREBUILT_ZN or ""
	if p == "" then
		p = `{TOP}/.cache/bin/zn`
	end
	t.assert(
		fs.isFile(p),
		`no built zn ({p}): run this spec through tests/run, which builds <checkout>/.cache/bin/zn from the tree under test`
	)
	return p
end

-- the real git, never z-nile/bin's wrapper (zz-test lesson specs-set-host-markers-explicitly)
local function realGit(): string
	local z = process.env.ZN_REAL_GIT or ""
	if z ~= "" and fs.isFile(z) then
		return z
	end
	for _, dir in string.split(process.env.PATH or "", ":") do
		if dir ~= "" and not has(dir, "z-nile/bin") and fs.isFile(`{dir}/git`) then
			return `{dir}/git`
		end
	end
	error("no real git on PATH")
end

local function basePath(): string
	local p = process.env.PATH or "/usr/bin:/bin"
	local home = process.env.HOME or ""
	if home ~= "" and not has(p, `{home}/.rokit/bin`) then
		return `{home}/.rokit/bin:{p}`
	end
	return p
end

-- a `git` first on PATH that records every call and fails (failing = true) or runs the real git
local function gitStub(dir: string, log: string, failing: boolean)
	fresh(dir)
	local body = if failing
		then `#!/bin/sh\nprintf 'GIT:%s\\n' "$*" >> '{log}'\nexit 99\n`
		else `#!/bin/sh\nprintf 'GIT:%s\\n' "$*" >> '{log}'\nexec '{realGit()}' "$@"\n`
	fs.writeFile(`{dir}/git`, body)
	chmodX(`{dir}/git`)
end

local function gitLines(log: string): { string }
	local out: { string } = {}
	if fs.isFile(log) then
		for line in string.gmatch(fs.readFile(log), "[^\n]+") do
			table.insert(out, line)
		end
	end
	return out
end

local function initRepo(repo: string)
	fresh(repo)
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, `git init {repo}`)
	fixture.git(repo, { "config", "user.name", "c0611" })
	fixture.git(repo, { "config", "user.email", "c0611@example.invalid" })
end

-- Go tests of a package, on a copy of z-nile/go under .cache with the shared fallback build cache
local goCopy: string? = nil
local function goTree(): string
	if goCopy then
		return goCopy
	end
	local dir = `{BASE}/go`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(BASE)
	local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, dir })
	t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
	goCopy = dir
	return dir
end

local function goEnv(): { [string]: string }
	return {
		GOCACHE = `{HERE}/.cache/go-build`,
		GOPATH = `{BASE}/gopath`,
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GOFLAGS = "-buildvcs=false",
		CGO_ENABLED = "0",
	}
end

-- every named test exists (go test -list) and passes: a renamed or removed case fails here instead of passing empty
local function goCasesPass(pkg: string, names: { string })
	local listed = process.exec("go", { "test", "-list", ".", pkg }, { cwd = goTree(), env = goEnv() })
	t.assert(listed.ok, `go test -list {pkg} failed ({listed.code}):\n{listed.stdout}\n{listed.stderr}`)
	local seen: { [string]: boolean } = {}
	for line in string.gmatch(listed.stdout, "[^\n]+") do
		seen[trim(line)] = true
	end
	for _, name in names do
		t.assert(seen[name] == true, `{pkg} has no test {name}`)
	end
	local run = process.exec(
		"go",
		{ "test", "-count=1", "-run", "^(" .. table.concat(names, "|") .. ")$", pkg },
		{ cwd = goTree(), env = goEnv() }
	)
	t.assert(run.ok, `go test {pkg} failed ({run.code}):\n{run.stdout}\n{run.stderr}`)
end

-- a copy of the four wrappers in a fixture checkout, with a stand-in zn binary at .cache/bin/zn (when `binary`), a
-- stand-in shim at ./zn, a gobuild.sh that records a build, and a Go source newer than everything
local function wrapperFixture(dir: string, binary: boolean): string
	fresh(dir)
	fs.writeDir(`{dir}/scripts/hooks`)
	fs.writeDir(`{dir}/z-nile/lib`)
	fs.writeDir(`{dir}/z-nile/go`)
	fs.writeFile(`{dir}/z-nile/lib/cpu.sh`, read("z-nile/lib/cpu.sh"))
	fs.writeFile(`{dir}/z-nile/lib/gobuild.sh`, `#!/bin/sh\necho BUILD >> '{dir}/calls.log'\nexit 1\n`)
	chmodX(`{dir}/z-nile/lib/gobuild.sh`)
	for _, name in HOOKS do
		fs.writeFile(`{dir}/scripts/hooks/{name}.sh`, read(`scripts/hooks/{name}.sh`))
		chmodX(`{dir}/scripts/hooks/{name}.sh`)
	end
	-- the stand-in: records who ran, its arguments, ZN_LAUNCHER_TOP, the CPU limit, ZN_CHECKOUT and stdin; prints
	-- out.txt when present and exits with status.txt (default 0)
	local standIn = function(label: string): string
		return "#!/bin/sh\n"
			.. 'd="$(cd "$(dirname "$0")" && pwd -P)"\n'
			.. 'while [ ! -f "$d/calls.log.root" ] && [ "$d" != / ]; do d="$(dirname "$d")"; done\n'
			.. 'in="$(cat)"\n'
			.. "printf '%s|%s|%s|%s|%s|%s\\n' '"
			.. label
			.. '\' "$*" "${ZN_LAUNCHER_TOP:-none}" "$(ulimit -t)" "${ZN_CHECKOUT:-none}" "$in" >> "$d/calls.log"\n'
			.. '[ -f "$d/out.txt" ] && cat "$d/out.txt"\n'
			.. '[ -f "$d/err.txt" ] && cat "$d/err.txt" >&2\n'
			.. 'if [ -f "$d/status.txt" ]; then exit "$(cat "$d/status.txt")"; fi\n'
			.. "exit 0\n"
	end
	fs.writeFile(`{dir}/calls.log.root`, "")
	fs.writeFile(`{dir}/zn`, standIn("SHIM"))
	chmodX(`{dir}/zn`)
	if binary then
		fs.writeDir(`{dir}/.cache/bin`)
		fs.writeFile(`{dir}/.cache/bin/zn`, standIn("BIN"))
		chmodX(`{dir}/.cache/bin/zn`)
		fs.writeFile(`{dir}/.cache/bin/zn.id`, "old\n")
	end
	-- a Go source newer than the binary: the shim would rebuild, a hook must not
	fs.writeFile(`{dir}/z-nile/go/newer.go`, "package main\n")
	return dir
end

local function callLog(dir: string): string
	return if fs.isFile(`{dir}/calls.log`) then fs.readFile(`{dir}/calls.log`) else ""
end

local function runWrapper(
	dir: string,
	name: string,
	payload: string,
	env: { [string]: string }?
): { ok: boolean, code: number, stdout: string, stderr: string }
	local e: { [string]: string } = {
		ZN_LIVE = "",
		ZN_DISPATCH = "",
		PICKMAN_FENCE_SPECS = "",
		PICKMAN_TEST_FENCE = "",
		ZN_BOUNDED_DEADLINE = "",
		ZN_CHECKOUT = "",
		ZN_LAUNCHER_TOP = "",
	}
	if env then
		for k, v in env do
			e[k] = v
		end
	end
	return process.exec("bash", { `{dir}/scripts/hooks/{name}.sh` }, {
		cwd = "/",
		env = e,
		stdio = { stdin = payload },
	})
end

local function setStandIn(dir: string, status: number, out: string?, err: string?)
	fs.writeFile(`{dir}/status.txt`, tostring(status))
	if out then
		fs.writeFile(`{dir}/out.txt`, out)
	elseif fs.isFile(`{dir}/out.txt`) then
		fs.removeFile(`{dir}/out.txt`)
	end
	if err then
		fs.writeFile(`{dir}/err.txt`, err)
	elseif fs.isFile(`{dir}/err.txt`) then
		fs.removeFile(`{dir}/err.txt`)
	end
	if fs.isFile(`{dir}/calls.log`) then
		fs.removeFile(`{dir}/calls.log`)
	end
end

local AGY_STOP = '{"hookEventName":"Stop","conversationId":"conv-c0611","fullyIdle":true}'
local CLAUDE_END = '{"reason":"other"}'

return t.spec("c0611 AC1 native Go zn hook subcommands and their wrappers", function(it)
	it(
		"the four wrappers run the built zn hook or the shim and never lune, perl or git, and hook is registered outside the front door with its usage",
		function()
			for _, name in HOOKS do
				local code = activeShell(`scripts/hooks/{name}.sh`)
				t.assert(has(code, `hook {name}`), `{name}.sh does not run "hook {name}"`)
				t.assert(has(code, ".cache/bin/zn"), `{name}.sh does not prefer <checkout>/.cache/bin/zn`)
				t.assert(has(code, "ZN_LAUNCHER_TOP"), `{name}.sh does not set ZN_LAUNCHER_TOP`)
				t.expect(has(code, "lune")).toBe(false)
				t.expect(has(code, "perl")).toBe(false)
				t.expect(has(code, "rev-parse")).toBe(false)
				t.expect(string.find(code, "%f[%w]git%f[%W]") == nil).toBe(true)
			end

			local cmds = read("z-nile/go/cmd/zn/commands.go")
			t.expect(has(cmds, '"hook"')).toBe(true)
			t.expect(has(cmds, '"guard-bash"')).toBe(true)
			local front = read("z-nile/go/cmd/zn/front.go")
			local wants = string.match(front, "func wantsFrontDoor%(.-\n}") or ""
			t.assert(wants ~= "", "missing wantsFrontDoor in cmd/zn/front.go")
			t.expect(has(wants, '"hook"')).toBe(true)

			local zn = prebuiltZn()
			local help = process.exec(zn, { "hook", "--help" }, { cwd = TOP })
			t.expect(help.code).toBe(0)
			t.expect(trim(help.stdout)).toBe("usage: zn hook <pre-bash|post-edit|post-steps|session-end>")
			for _, args in { { "hook", "no-such-hook" }, { "hook" } } do
				local bad = process.exec(zn, args, { cwd = TOP })
				t.expect(bad.code).toBe(2)
				t.expect(has(bad.stderr, "usage: zn hook <pre-bash|post-edit|post-steps|session-end>"))
					.toBe(true)
			end

			-- outside the front door: in a folder whose parent holds a .trackers and where git fails, a front-door
			-- command refuses, while hook answers without starting git
			local host = fresh(`{BASE}/frontdoor`)
			fs.writeDir(`{host}/.trackers`)
			fs.writeDir(`{host}/sub`)
			local log = `{BASE}/frontdoor-git.log`
			if fs.isFile(log) then
				fs.removeFile(log)
			end
			gitStub(`{BASE}/frontdoor-stub`, log, true)
			local env = { PATH = `{BASE}/frontdoor-stub:{basePath()}`, ZN_LAUNCHER_TOP = "" }
			local refused = process.exec(zn, { "list" }, { cwd = `{host}/sub`, env = env })
			t.expect(refused.code).toBe(4)
			if fs.isFile(log) then
				fs.removeFile(log)
			end
			local h = process.exec(zn, { "hook", "--help" }, { cwd = `{host}/sub`, env = env })
			t.expect(h.code).toBe(0)
			t.expect(#gitLines(log)).toBe(0)
		end
	)

	it(
		"wrapper failure modes with a failing stand-in zn and with no binary, and no rebuild when a .go file is newer than the binary",
		function()
			local dir = wrapperFixture(`{BASE}/wrappers`, true)

			-- every wrapper runs the built binary with ZN_LAUNCHER_TOP, never the shim, never a build
			for _, name in HOOKS do
				setStandIn(dir, 0)
				local r = runWrapper(dir, name, CLAUDE_END)
				t.assert(r.code == 0, `{name}.sh exited {r.code}: {r.stderr}`)
				local calls = callLog(dir)
				t.assert(has(calls, `BIN|hook {name}|{dir}|`), `{name}.sh did not run the binary: {calls}`)
				t.expect(has(calls, "SHIM|")).toBe(false)
				t.expect(has(calls, "BUILD")).toBe(false)
			end

			-- pre-bash: 2 s of CPU, ZN_CHECKOUT, status passed through (only 2 refuses)
			for _, status in { 0, 1, 2, 152 } do
				setStandIn(dir, status)
				local r = runWrapper(dir, "pre-bash", "{}")
				t.expect(r.code).toBe(status)
				t.assert(
					has(callLog(dir), `BIN|hook pre-bash|{dir}|2|{dir}|`),
					`pre-bash call: {callLog(dir)}`
				)
			end

			-- post-edit: 0 and 2 pass through; any other status names the failure and exits 1
			setStandIn(dir, 2, nil, "selene: unused\n")
			local pe2 = runWrapper(dir, "post-edit", '{"tool_input":{"file_path":"/x/a.luau"}}')
			t.expect(pe2.code).toBe(2)
			t.expect(has(pe2.stderr, "selene: unused")).toBe(true)
			t.expect(has(callLog(dir), '|{"tool_input":{"file_path":"/x/a.luau"}}')).toBe(true)
			for _, status in { 1, 127, 152 } do
				setStandIn(dir, status)
				local r = runWrapper(dir, "post-edit", '{"tool_input":{"file_path":"/x/a.luau"}}')
				t.expect(r.code).toBe(1)
				t.assert(has(r.stderr, "zn hook unavailable"), `post-edit status {status}: stderr {r.stderr}`)
			end

			-- post-steps: {} and 0 whatever zn does; nothing started when fenced or off
			setStandIn(dir, 1)
			local ps1 = runWrapper(dir, "post-steps", '{"conversationId":"c"}')
			t.expect(ps1.code).toBe(0)
			t.expect(trim(ps1.stdout)).toBe("{}")
			setStandIn(dir, 0, "{}\n")
			local ps0 = runWrapper(dir, "post-steps", '{"conversationId":"c"}')
			t.expect(ps0.stdout).toBe("{}\n")
			local fencedEnvs: { { [string]: string } } = {
				{ ZN_LIVE = "off" },
				{ ZN_DISPATCH = "1" },
				{ PICKMAN_FENCE_SPECS = "1" },
				{ PICKMAN_TEST_FENCE = "/x" },
				{ ZN_BOUNDED_DEADLINE = "1" },
			}
			for _, fenced in fencedEnvs do
				setStandIn(dir, 0, "{}\n")
				local r = runWrapper(dir, "post-steps", '{"conversationId":"c"}', fenced)
				t.expect(r.code).toBe(0)
				t.expect(trim(r.stdout)).toBe("{}")
				t.expect(callLog(dir)).toBe("")
			end

			-- session-end: 15 s of CPU, ZN_CHECKOUT, payload on stdin, exit 0 whatever zn says; the agy allow line
			-- once, from zn when it printed one, else from the wrapper for an agy payload only
			setStandIn(dir, 3)
			local seClaude = runWrapper(dir, "session-end", CLAUDE_END)
			t.expect(seClaude.code).toBe(0)
			t.expect(seClaude.stdout).toBe("")
			t.assert(
				has(callLog(dir), `BIN|hook session-end|{dir}|15|{dir}|{CLAUDE_END}`),
				`session-end call: {callLog(dir)}`
			)
			setStandIn(dir, 3)
			local seAgy = runWrapper(dir, "session-end", AGY_STOP)
			t.expect(seAgy.code).toBe(0)
			t.expect(trim(seAgy.stdout)).toBe('{"decision":"allow"}')
			setStandIn(dir, 0, '{"decision":"allow"}\n')
			local seAgyOk = runWrapper(dir, "session-end", AGY_STOP)
			t.expect(seAgyOk.stdout).toBe('{"decision":"allow"}\n')

			-- no binary (and a link where it should be): the shim runs; a shim that fails keeps the same contracts
			for _, variant in { "missing", "link" } do
				local d2 = wrapperFixture(`{BASE}/wrappers-{variant}`, false)
				if variant == "link" then
					fs.writeDir(`{d2}/.cache/bin`)
					fs.writeFile(`{d2}/real-zn`, fs.readFile(`{d2}/zn`))
					chmodX(`{d2}/real-zn`)
					t.assert(process.exec("ln", { "-s", `{d2}/real-zn`, `{d2}/.cache/bin/zn` }).ok, "ln -s")
				end
				setStandIn(d2, 0)
				runWrapper(d2, "pre-bash", "{}")
				t.assert(
					has(callLog(d2), "SHIM|hook pre-bash|"),
					`{variant}: pre-bash did not run the shim: {callLog(d2)}`
				)
				t.expect(has(callLog(d2), "BIN|")).toBe(false)
				setStandIn(d2, 1)
				t.expect(runWrapper(d2, "pre-bash", "{}").code).toBe(1)
				local ps = runWrapper(d2, "post-steps", "{}")
				t.expect(ps.code).toBe(0)
				t.expect(trim(ps.stdout)).toBe("{}")
				local pe = runWrapper(d2, "post-edit", '{"tool_input":{"file_path":"/x/a.luau"}}')
				t.expect(pe.code).toBe(1)
				t.expect(has(pe.stderr, "zn hook unavailable")).toBe(true)
				local se = runWrapper(d2, "session-end", AGY_STOP)
				t.expect(se.code).toBe(0)
				t.expect(trim(se.stdout)).toBe('{"decision":"allow"}')
			end
		end
	)

	it(
		"the prebuilt zn's hook pre-bash and post-edit keep Claude and agy verdicts, worktree-scoped lint, the agy queue and drain, and spawn no git for normal repositories and outside files",
		function()
			local zn = prebuiltZn()

			-- pre-bash: Claude exit 2 with the wrapper to use; a bounded command passes silently; agy deny JSON / silence
			local function pre(payload: any): { ok: boolean, code: number, stdout: string, stderr: string }
				return process.exec(zn, { "hook", "pre-bash" }, {
					cwd = "/",
					env = { ZN_CHECKOUT = TOP },
					stdio = { stdin = serde.encode("json", payload) },
				})
			end
			local claudeDeny = pre({ tool_name = "Bash", tool_input = { command = "lune run probe.luau" } })
			t.expect(claudeDeny.code).toBe(2)
			t.expect(has(claudeDeny.stderr, `{TOP}/zn run --time`)).toBe(true)
			local claudeOk = pre({
				tool_name = "Bash",
				tool_input = { command = "./zn run --time 10 -- lune run probe.luau" },
			})
			t.expect(claudeOk.code).toBe(0)
			t.expect(claudeOk.stdout).toBe("")
			t.expect(claudeOk.stderr).toBe("")
			local agyDeny = pre({
				hookEventName = "PreToolUse",
				toolCall = {
					name = "run_command",
					args = { CommandLine = "make build", WaitMsBeforeAsync = 500 },
				},
			})
			t.expect(agyDeny.code).toBe(0)
			t.expect((serde.decode("json", agyDeny.stdout) :: any).decision).toBe("deny")
			local agyOk = pre({
				hookEventName = "PreToolUse",
				toolCall = {
					name = "run_command",
					args = { CommandLine = "git status", WaitMsBeforeAsync = 5000 },
				},
			})
			t.expect(agyOk.code).toBe(0)
			t.expect(agyOk.stdout).toBe("")
			-- ZN_CHECKOUT is filled from ZN_LAUNCHER_TOP when unset
			local viaLauncher = process.exec(zn, { "hook", "pre-bash" }, {
				cwd = "/",
				env = { ZN_CHECKOUT = "", ZN_LAUNCHER_TOP = TOP },
				stdio = {
					stdin = serde.encode(
						"json",
						{ tool_name = "Bash", tool_input = { command = "lune run probe.luau" } }
					),
				},
			})
			t.expect(viaLauncher.code).toBe(2)
			t.expect(has(viaLauncher.stderr, `{TOP}/zn run --time`)).toBe(true)

			-- post-edit: a repository and its linked worktree with opposite selene configs, a file outside any
			-- repository (below the spec fence's ceiling), and a failing recording git first on PATH
			local repo = `{BASE}/pe-repo`
			local wt = `{BASE}/pe-wt`
			local outside = fresh(`{BASE}/pe-outside`)
			local stateDir = fresh(`{BASE}/pe-state`)
			local gitLog = `{BASE}/pe-git.log`
			if fs.isDir(wt) then
				fs.removeDir(wt)
			end
			initRepo(repo)
			fs.writeFile(`{repo}/selene.toml`, 'std = "roblox"\n\n[rules]\nunused_variable = "deny"\n')
			fixture.git(repo, { "add", "selene.toml" })
			fixture.git(repo, { "commit", "-q", "-m", "seed" })
			fixture.git(repo, { "worktree", "add", "-q", "--detach", wt })
			fs.writeFile(`{wt}/selene.toml`, 'std = "roblox"\n\n[rules]\nunused_variable = "allow"\n')
			local badCode = "--!strict\nlocal unused = 1\nreturn nil\n"
			fs.writeFile(`{repo}/bad.luau`, badCode)
			fs.writeFile(`{wt}/bad.luau`, badCode)
			fs.writeFile(`{outside}/bad.luau`, badCode)
			fs.writeFile(`{repo}/notes.txt`, "not luau\n")
			if fs.isFile(gitLog) then
				fs.removeFile(gitLog)
			end
			gitStub(`{BASE}/pe-gitstub`, gitLog, true)
			local env = { PATH = `{BASE}/pe-gitstub:{basePath()}`, XDG_STATE_HOME = stateDir }
			local function post(payload: any): { ok: boolean, code: number, stdout: string, stderr: string }
				return process.exec(zn, { "hook", "post-edit" }, {
					cwd = "/",
					env = env,
					stdio = {
						stdin = if type(payload) == "string" then payload else serde.encode("json", payload),
					},
				})
			end

			t.expect(post({ tool_input = { file_path = `{wt}/bad.luau` } }).code).toBe(0)
			local mainRes = post({ tool_input = { file_path = `{repo}/bad.luau` } })
			t.expect(mainRes.code).toBe(2)
			t.expect(has(mainRes.stderr, "unused")).toBe(true)
			t.expect(post({ file_path = `{repo}/bad.luau` }).code).toBe(2)
			local outRes = post({ tool_input = { file_path = `{outside}/bad.luau` } })
			t.expect(outRes.code).toBe(0)
			t.expect(outRes.stdout).toBe("")
			t.expect(post({ tool_input = { file_path = `{repo}/notes.txt` } }).code).toBe(0)
			t.expect(post("{not json").code).toBe(0)

			-- agy: PostToolUse queues; PreInvocation drains once into injectSteps; the next returns {}
			local queued = post({
				hookEventName = "PostToolUse",
				conversationId = "conv-c0611-1",
				cwd = repo,
				toolCall = { name = "edit_file", args = { Path = "bad.luau" } },
			})
			t.expect(queued.code).toBe(0)
			t.expect(trim(queued.stdout)).toBe("{}")
			t.expect(fs.isFile(`{stateDir}/z-nile/lint-pending/conv-c0611-1.txt`)).toBe(true)
			local drain = post({ hookEventName = "PreInvocation", conversationId = "conv-c0611-1" })
			t.expect(drain.code).toBe(0)
			local decoded = serde.decode("json", drain.stdout) :: any
			t.expect(has(decoded.injectSteps[1].systemMessage.systemMessage or "", "unused")).toBe(true)
			t.expect(trim(post({ hookEventName = "PreInvocation", conversationId = "conv-c0611-1" }).stdout))
				.toBe("{}")
			local agyOutside = post({
				hookEventName = "PostToolUse",
				conversationId = "conv-c0611-2",
				toolCall = { name = "edit_file", args = { Path = `{outside}/bad.luau` } },
			})
			t.expect(agyOutside.code).toBe(0)
			t.expect(trim(agyOutside.stdout)).toBe("{}")

			-- an unsafe conversation id, and a linked lint-pending folder: nothing written, the message, exit 2
			local unsafe = post({
				hookEventName = "PostToolUse",
				conversationId = "../escape",
				toolCall = { name = "write_file", args = { Path = `{repo}/bad.luau` } },
			})
			t.expect(unsafe.code).toBe(2)
			t.expect(has(unsafe.stderr, "unused")).toBe(true)
			t.expect(fs.isFile(`{stateDir}/z-nile/escape.txt`)).toBe(false)
			local elsewhere = fresh(`{BASE}/pe-elsewhere`)
			fs.removeDir(`{stateDir}/z-nile/lint-pending`)
			t.assert(
				process.exec("ln", { "-s", elsewhere, `{stateDir}/z-nile/lint-pending` }).ok,
				"ln -s lint-pending"
			)
			local linked = post({
				hookEventName = "PostToolUse",
				conversationId = "conv-c0611-3",
				toolCall = { name = "write_file", args = { Path = `{repo}/bad.luau` } },
			})
			t.expect(linked.code).toBe(2)
			t.expect(#fs.readDir(elsewhere)).toBe(0)

			-- no git child for any of it
			t.expect(gitLines(gitLog)).toEqual({})
		end
	)

	it("post-edit lints a file whose repository has a symlinked .git by asking git once", function()
		local zn = prebuiltZn()
		local repo = `{BASE}/sym-repo`
		local gitDir = `{BASE}/sym-gitdir`
		if fs.isDir(gitDir) then
			fs.removeDir(gitDir)
		end
		initRepo(repo)
		fs.writeFile(`{repo}/selene.toml`, 'std = "roblox"\n\n[rules]\nunused_variable = "deny"\n')
		fixture.git(repo, { "add", "selene.toml" })
		fixture.git(repo, { "commit", "-q", "-m", "seed" })
		t.assert(process.exec("mv", { `{repo}/.git`, gitDir }).ok, "mv .git")
		t.assert(process.exec("ln", { "-s", gitDir, `{repo}/.git` }).ok, "ln -s .git")
		fs.writeFile(`{repo}/bad.luau`, "--!strict\nlocal unused = 1\nreturn nil\n")
		local gitLog = `{BASE}/sym-git.log`
		if fs.isFile(gitLog) then
			fs.removeFile(gitLog)
		end
		gitStub(`{BASE}/sym-gitstub`, gitLog, false)
		local r = process.exec(zn, { "hook", "post-edit" }, {
			cwd = "/",
			env = { PATH = `{BASE}/sym-gitstub:{basePath()}`, XDG_STATE_HOME = fresh(`{BASE}/sym-state`) },
			stdio = { stdin = serde.encode("json", { tool_input = { file_path = `{repo}/bad.luau` } }) },
		})
		t.expect(r.code).toBe(2)
		t.expect(has(r.stderr, "unused")).toBe(true)
		local calls = gitLines(gitLog)
		t.expect(#calls).toBe(1)
		t.expect(has(calls[1], "rev-parse --show-toplevel")).toBe(true)
	end)

	it(
		"the prebuilt zn's hook post-steps forwards progress from a worktree without git and skips ZN_LIVE=off, the dispatch and fence variables and a hostile id",
		function()
			local zn = prebuiltZn()
			local repo = `{BASE}/ps-repo`
			local wt = `{BASE}/ps-wt`
			local gitLog = `{BASE}/ps-git.log`
			local liveLog = `{BASE}/ps-live.log`
			if fs.isDir(wt) then
				fs.removeDir(wt)
			end
			for _, f in { gitLog, liveLog } do
				if fs.isFile(f) then
					fs.removeFile(f)
				end
			end
			initRepo(repo)
			fixture.git(repo, { "commit", "-q", "--allow-empty", "-m", "seed" })
			fixture.git(repo, { "worktree", "add", "-q", "--detach", wt })
			fs.writeDir(`{repo}/.cache/bin`)
			fs.writeFile(
				`{repo}/.cache/bin/znlive`,
				"#!/bin/sh\n"
					.. `printf '%s\\n' "$@" >> '{liveLog}'\n`
					.. `printf 'BUDGET=%s DIR=%s\\n' "$ZN_LIVE_CALL_BUDGET" "$(pwd -P)" >> '{liveLog}'\n`
			)
			chmodX(`{repo}/.cache/bin/znlive`)
			gitStub(`{BASE}/ps-gitstub`, gitLog, true)
			local env: { [string]: string } = {
				PATH = `{BASE}/ps-gitstub:{basePath()}`,
				ZN_LIVE = "",
				ZN_LIVE_BIN = "",
				ZN_DISPATCH = "",
				PICKMAN_FENCE_SPECS = "",
				PICKMAN_TEST_FENCE = "",
				ZN_BOUNDED_DEADLINE = "",
			}
			local payload = function(conv: string): string
				return serde.encode("json", {
					hookEventName = "PostToolUse",
					conversationId = conv,
					cwd = wt,
					toolCall = {
						name = "update_steps",
						args = {
							steps = {
								{ title = "Claim xf9999", status = "done" },
								{ title = "Implement c0611", status = "in_progress" },
								{ title = "Verify", status = "pending" },
							},
						},
					},
				})
			end

			local r = process.exec(zn, { "hook", "post-steps" }, {
				cwd = "/",
				env = env,
				stdio = { stdin = payload("conv-c0611-steps") },
			})
			t.expect(r.code).toBe(0)
			t.expect(trim(r.stdout)).toBe("{}")
			t.assert(fs.isFile(liveLog), "post-steps did not run znlive")
			local logged = fs.readFile(liveLog)
			for _, want in
				{
					"progress\n",
					"--session\nconv-c0611-steps\n",
					"--status\nworking\n",
					"--unit\nc0611\n",
					"--done-count\n1\n",
					"--total\n3\n",
					"BUDGET=0.5 ",
					`DIR={fixture.physical(repo)}`,
				}
			do
				t.assert(has(logged, want), `znlive log lacks {want}: {logged}`)
			end
			t.expect(has(logged, "xf9999")).toBe(true)
			t.expect(has(logged, "--unit\nf9999")).toBe(false)
			t.expect(gitLines(gitLog)).toEqual({})

			local skipCases: { { env: { [string]: string }, conv: string } } = {
				{ env = { ZN_LIVE = "off" }, conv = "conv-c0611-steps" },
				{ env = { ZN_DISPATCH = "1" }, conv = "conv-c0611-steps" },
				{ env = { PICKMAN_FENCE_SPECS = "1" }, conv = "conv-c0611-steps" },
				{ env = { PICKMAN_TEST_FENCE = "/x" }, conv = "conv-c0611-steps" },
				{ env = { ZN_BOUNDED_DEADLINE = "1" }, conv = "conv-c0611-steps" },
				{ env = {}, conv = "../hostile" },
			}
			for _, case in skipCases do
				if fs.isFile(liveLog) then
					fs.removeFile(liveLog)
				end
				local e = table.clone(env)
				for k, v in case.env do
					e[k] = v
				end
				local s = process.exec(zn, { "hook", "post-steps" }, {
					cwd = "/",
					env = e,
					stdio = { stdin = payload(case.conv) },
				})
				t.expect(s.code).toBe(0)
				t.expect(trim(s.stdout)).toBe("{}")
				t.expect(fs.isFile(liveLog)).toBe(false)
			end
		end
	)

	it(
		"the hook package's Go cases for the session-end reaper arguments, log path, skips, repoDir, DefaultDeps wiring and the parsers pass and are all listed by go test -list",
		function()
			-- the reaper is reached only through Deps.Reap, and only Go tests with a recording Reap drive it
			local se = read("z-nile/go/internal/cmd/hook/sessionend.go")
			t.expect(has(se, "d.Reap(")).toBe(true)
			t.expect(has(se, "cmdreap.Run(")).toBe(false)
			goCasesPass("./internal/cmd/hook", {
				"TestHookUsage",
				"TestParsePostEdit",
				"TestFormatPreInvocation",
				"TestPostEditAsksGitOnlyWhenUnknown",
				"TestParsePostSteps",
				"TestBuildZnliveArgs",
				"TestPostStepsAsksGitOnlyWhenUnknown",
				"TestParseSessionEnd",
				"TestBuildReapArgs",
				"TestSessionEndReapsWithExactArguments",
				"TestSessionEndLogPathAndFolder",
				"TestSessionEndSkipsCallNothing",
				"TestSessionEndRepoDirPrecedence",
				"TestDefaultDepsReapIsTheReaper",
				"TestDefaultDepsResolvesToolsFromEnvPath",
			})
		end
	)
end)
