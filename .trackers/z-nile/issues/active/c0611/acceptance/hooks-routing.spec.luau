--!strict
-- c0611 AC1: scripts/hooks/{pre-bash,post-edit,post-steps,session-end}.sh route to compiled Go
-- `./zn hook <subcommand>` with zero lune, perl, or git rev-parse calls, nativeGoCommands and
-- wantsFrontDoor register "hook", and all four hook subcommands preserve Claude and Antigravity
-- behavior without spawning git in post-edit or post-steps.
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

local function read(rel: string): string
	local p = `{TOP}/{rel}`
	t.assert(fs.isFile(p), `missing file: {rel}`)
	return fs.readFile(p)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function activeShell(rel: string): string
	local out: { string } = {}
	for line in string.gmatch(read(rel), "[^\n]+") do
		if string.match(line, "^%s*#") == nil then
			table.insert(out, line)
		end
	end
	return table.concat(out, "\n")
end

local function basePath(): string
	local p = process.env.PATH or "/usr/bin:/bin"
	local home = process.env.HOME or ""
	if home ~= "" and not has(p, `{home}/.rokit/bin`) then
		return `{home}/.rokit/bin:{p}`
	end
	return p
end

local function buildZn(dir: string): string
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	local godir = `{dir}/go`
	local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
	t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
	local home = `{dir}/home`
	fs.writeDir(home)
	local bin = `{dir}/zn`
	local r = process.exec("go", { "build", "-buildvcs=false", "-o", bin, "./cmd/zn" }, {
		cwd = godir,
		env = {
			HOME = home,
			GOCACHE = `{dir}/go-build`,
			GOPATH = `{dir}/gopath`,
			GOTOOLCHAIN = "local",
			GOTELEMETRY = "off",
			CGO_ENABLED = "0",
		},
	})
	t.assert(r.ok, `go build ./cmd/zn failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
	return bin
end

local function writeFailingGitStub(stubDir: string, gitLog: string)
	fs.writeDir(stubDir)
	fs.writeFile(`{stubDir}/git`, '#!/bin/sh\nprintf "GIT:%s\\n" "$*" >> "' .. gitLog .. '"\nexit 99\n')
	t.assert(process.exec("chmod", { "+x", `{stubDir}/git` }).ok, "chmod git stub failed")
end

return t.spec("c0611 AC1 native Go zn hook subcommands and shell shims", function(it)
	it(
		"all four scripts/hooks wrappers route to Go zn hook with zero lune, perl, or git rev-parse and nativeGoCommands/wantsFrontDoor register hook",
		function()
			local hooks = {
				{ file = "scripts/hooks/pre-bash.sh", sub = "hook pre-bash" },
				{ file = "scripts/hooks/post-edit.sh", sub = "hook post-edit" },
				{ file = "scripts/hooks/post-steps.sh", sub = "hook post-steps" },
				{ file = "scripts/hooks/session-end.sh", sub = "hook session-end" },
			}
			for _, h in hooks do
				local code = activeShell(h.file)
				t.expect(has(code, h.sub)).toBe(true)
				t.expect(has(code, "lune")).toBe(false)
				t.expect(has(code, "perl")).toBe(false)
				t.expect(has(code, "git rev-parse")).toBe(false)
				t.expect(has(code, "rev-parse")).toBe(false)
			end

			local cmds = read("z-nile/go/cmd/zn/commands.go")
			t.expect(has(cmds, '"hook"')).toBe(true)
			t.expect(has(cmds, '"guard-bash"')).toBe(true)

			local front = read("z-nile/go/cmd/zn/front.go")
			local wants = string.match(front, "func wantsFrontDoor%(.-" .. "\n}") or ""
			t.assert(wants ~= "", "missing wantsFrontDoor in cmd/zn/front.go")
			t.expect(has(wants, '"hook"')).toBe(true)

			local zn = buildZn(`{BASE}/build1`)
			local help = process.exec(zn, { "hook", "--help" }, { cwd = TOP })
			t.expect(help.code).toBe(0)
			t.expect(has(help.stdout, "pre-bash")).toBe(true)
			t.expect(has(help.stdout, "post-edit")).toBe(true)
			t.expect(has(help.stdout, "post-steps")).toBe(true)
			t.expect(has(help.stdout, "session-end")).toBe(true)

			local bad = process.exec(zn, { "hook", "no-such-hook" }, { cwd = TOP })
			t.expect(bad.code).toBe(2)
			t.expect(has(bad.stderr, "usage:")).toBe(true)
		end
	)

	it(
		"zn hook pre-bash and post-edit enforce bounded-command and worktree-scoped Luau lint rules with zero git spawns",
		function()
			local zn = buildZn(`{BASE}/build2`)

			-- pre-bash: Claude exit 2 + stderr on unbounded probe, silent exit 0 on bounded command
			local claudeDeny = process.exec(zn, { "hook", "pre-bash" }, {
				cwd = "/",
				env = { ZN_CHECKOUT = TOP },
				stdio = {
					stdin = serde.encode("json", {
						tool_name = "Bash",
						tool_input = { command = "lune run probe.luau" },
					}),
				},
			})
			t.expect(claudeDeny.code).toBe(2)
			t.expect(has(claudeDeny.stderr, "run --time")).toBe(true)

			local claudeOk = process.exec(zn, { "hook", "pre-bash" }, {
				cwd = "/",
				env = { ZN_CHECKOUT = TOP },
				stdio = {
					stdin = serde.encode("json", {
						tool_name = "Bash",
						tool_input = { command = "./zn run --time 10 -- lune run probe.luau" },
					}),
				},
			})
			t.expect(claudeOk.code).toBe(0)
			t.expect(claudeOk.stdout).toBe("")
			t.expect(claudeOk.stderr).toBe("")

			-- pre-bash: Antigravity JSON deny on WaitMsBeforeAsync <= 500, empty stdout on bounded pass
			local agyDeny = process.exec(zn, { "hook", "pre-bash" }, {
				cwd = "/",
				env = { ZN_CHECKOUT = TOP },
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PreToolUse",
						toolCall = {
							name = "run_command",
							args = { CommandLine = "make build", WaitMsBeforeAsync = 500 },
						},
					}),
				},
			})
			t.expect(agyDeny.code).toBe(0)
			t.expect((serde.decode("json", agyDeny.stdout) :: any).decision).toBe("deny")

			local agyOk = process.exec(zn, { "hook", "pre-bash" }, {
				cwd = "/",
				env = { ZN_CHECKOUT = TOP },
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PreToolUse",
						toolCall = {
							name = "run_command",
							args = { CommandLine = "git status", WaitMsBeforeAsync = 5000 },
						},
					}),
				},
			})
			t.expect(agyOk.code).toBe(0)
			t.expect(agyOk.stdout).toBe("")

			-- post-edit: real git repo + linked worktree with different selene.toml, invoked with failing git stub on PATH
			local repo = `{BASE}/pe-repo`
			local wt = `{BASE}/pe-wt`
			local outside = `{BASE}/pe-outside`
			local stateDir = `{BASE}/pe-state`
			local stubDir = `{BASE}/pe-gitstub`
			local gitLog = `{BASE}/pe-git.log`
			fs.writeDir(repo)
			fs.writeDir(outside)
			fs.writeDir(stateDir)
			t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init pe-repo")
			fixture.git(repo, { "config", "user.name", "c0611" })
			fixture.git(repo, { "config", "user.email", "c0611@example.invalid" })
			fs.writeFile(`{repo}/selene.toml`, 'std = "roblox"\n\n[rules]\nunused_variable = "deny"\n')
			fixture.git(repo, { "add", "selene.toml" })
			fixture.git(repo, { "commit", "-q", "-m", "seed" })
			fixture.git(repo, { "worktree", "add", "-q", "--detach", wt })
			fs.writeFile(`{wt}/selene.toml`, 'std = "roblox"\n\n[rules]\nunused_variable = "allow"\n')

			local badCode = "--!strict\nlocal unused = 1\nreturn nil\n"
			fs.writeFile(`{repo}/bad.luau`, badCode)
			fs.writeFile(`{wt}/bad.luau`, badCode)
			fs.writeFile(`{outside}/bad.luau`, badCode)
			fs.writeFile(`{repo}/good.luau`, "--!strict\nreturn 1\n")

			writeFailingGitStub(stubDir, gitLog)
			local noGitEnv = {
				PATH = `{stubDir}:{basePath()}`,
				XDG_STATE_HOME = stateDir,
			}

			-- Claude: worktree selene.toml allows unused, main checkout denies it; outside repo ignored
			local wtRes = process.exec(zn, { "hook", "post-edit" }, {
				cwd = "/",
				env = noGitEnv,
				stdio = { stdin = serde.encode("json", { tool_input = { file_path = `{wt}/bad.luau` } }) },
			})
			t.expect(wtRes.code).toBe(0)

			local mainRes = process.exec(zn, { "hook", "post-edit" }, {
				cwd = "/",
				env = noGitEnv,
				stdio = { stdin = serde.encode("json", { tool_input = { file_path = `{repo}/bad.luau` } }) },
			})
			t.expect(mainRes.code).toBe(2)
			t.expect(has(mainRes.stderr, "unused")).toBe(true)

			local outRes = process.exec(zn, { "hook", "post-edit" }, {
				cwd = "/",
				env = noGitEnv,
				stdio = {
					stdin = serde.encode("json", { tool_input = { file_path = `{outside}/bad.luau` } }),
				},
			})
			t.expect(outRes.code).toBe(0)

			-- Agy: PostToolUse queues error -> PreInvocation drains once into injectSteps -> second returns {}
			local agyQueue = process.exec(zn, { "hook", "post-edit" }, {
				cwd = "/",
				env = noGitEnv,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						conversationId = "conv-c0611-1",
						cwd = repo,
						toolCall = { name = "edit_file", args = { Path = "bad.luau" } },
					}),
				},
			})
			t.expect(agyQueue.code).toBe(0)
			t.expect(trim(agyQueue.stdout)).toBe("{}")

			local agyDrain = process.exec(zn, { "hook", "post-edit" }, {
				cwd = "/",
				env = noGitEnv,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PreInvocation",
						conversationId = "conv-c0611-1",
					}),
				},
			})
			t.expect(agyDrain.code).toBe(0)
			local decoded = serde.decode("json", agyDrain.stdout) :: any
			t.expect(type(decoded.injectSteps)).toBe("table")
			t.expect(has(decoded.injectSteps[1].systemMessage.systemMessage or "", "unused")).toBe(true)

			local agyDrain2 = process.exec(zn, { "hook", "post-edit" }, {
				cwd = "/",
				env = noGitEnv,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PreInvocation",
						conversationId = "conv-c0611-1",
					}),
				},
			})
			t.expect(agyDrain2.code).toBe(0)
			t.expect(trim(agyDrain2.stdout)).toBe("{}")

			-- Unsafe conversationId and malformed JSON
			local unsafeRes = process.exec(zn, { "hook", "post-edit" }, {
				cwd = "/",
				env = noGitEnv,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						conversationId = "../escape",
						toolCall = { name = "write_file", args = { Path = `{repo}/bad.luau` } },
					}),
				},
			})
			t.expect(unsafeRes.code).toBe(2)
			t.expect(fs.isFile(`{stateDir}/z-nile/escape.txt`)).toBe(false)

			local badJson = process.exec(zn, { "hook", "post-edit" }, {
				cwd = "/",
				env = noGitEnv,
				stdio = { stdin = "{not json" },
			})
			t.expect(badJson.code).toBe(0)

			-- Zero git subprocess spawns across every post-edit call
			t.expect(fs.isFile(gitLog)).toBe(false)
		end
	)

	it(
		"zn hook post-steps and session-end parse JSON in Go, forward znlive progress without git, and preserve Claude and Agy stop semantics",
		function()
			local zn = buildZn(`{BASE}/build3`)
			local repo = `{BASE}/ps-repo`
			local wt = `{BASE}/ps-wt`
			local stubDir = `{BASE}/ps-gitstub`
			local gitLog = `{BASE}/ps-git.log`
			local liveLog = `{BASE}/ps-live.log`
			fs.writeDir(repo)
			t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init ps-repo")
			fixture.git(repo, { "config", "user.name", "c0611" })
			fixture.git(repo, { "config", "user.email", "c0611@example.invalid" })
			fixture.git(repo, { "commit", "-q", "--allow-empty", "-m", "seed" })
			fixture.git(repo, { "worktree", "add", "-q", "--detach", wt })

			fs.writeDir(`{repo}/.cache/bin`)
			fs.writeFile(
				`{repo}/.cache/bin/znlive`,
				"#!/usr/bin/env bash\n" .. `printf '%s\\n' "$@" >> "{liveLog}"\n` .. 'printf "{}\\n"\n'
			)
			t.assert(process.exec("chmod", { "+x", `{repo}/.cache/bin/znlive` }).ok, "chmod fake znlive")

			writeFailingGitStub(stubDir, gitLog)
			local psEnv = {
				PATH = `{stubDir}:{basePath()}`,
				ZN_LIVE = "",
				ZN_LIVE_BIN = "",
				ZN_DISPATCH = "",
				PICKMAN_FENCE_SPECS = "",
				PICKMAN_TEST_FENCE = "",
				ZN_BOUNDED_DEADLINE = "",
			}

			-- post-steps from linked worktree resolves main checkout without git and calls znlive
			local psRes = process.exec(zn, { "hook", "post-steps" }, {
				cwd = "/",
				env = psEnv,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						conversationId = "conv-c0611-steps",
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
					}),
				},
			})
			t.expect(psRes.code).toBe(0)
			t.expect(trim(psRes.stdout)).toBe("{}")
			t.assert(fs.isFile(liveLog), "expected post-steps to invoke znlive")
			local logged = fs.readFile(liveLog)
			t.expect(has(logged, "progress")).toBe(true)
			t.expect(has(logged, "--session\nconv-c0611-steps")).toBe(true)
			t.expect(has(logged, "--status\nworking")).toBe(true)
			t.expect(has(logged, "--unit\nc0611")).toBe(true)
			t.expect(has(logged, "--done-count\n1")).toBe(true)
			t.expect(has(logged, "--total\n3")).toBe(true)
			t.expect(fs.isFile(gitLog)).toBe(false)

			-- post-steps skips ZN_LIVE=off and hostile conversationId
			fs.removeFile(liveLog)
			local offEnv = table.clone(psEnv)
			offEnv.ZN_LIVE = "off"
			local offRes = process.exec(zn, { "hook", "post-steps" }, {
				cwd = "/",
				env = offEnv,
				stdio = {
					stdin = serde.encode("json", {
						conversationId = "conv-c0611-steps",
						cwd = wt,
						toolCall = { args = { steps = { { title = "A", status = "in_progress" } } } },
					}),
				},
			})
			t.expect(offRes.code).toBe(0)
			t.expect(trim(offRes.stdout)).toBe("{}")
			t.expect(fs.isFile(liveLog)).toBe(false)

			-- session-end: resume and agy fullyIdle:false skip without creating state dir
			local seState = `{BASE}/se-state`
			local seResume = process.exec(zn, { "hook", "session-end" }, {
				cwd = "/",
				env = { XDG_STATE_HOME = seState, ZN_CHECKOUT = TOP },
				stdio = { stdin = '{"reason":"resume"}' },
			})
			t.expect(seResume.code).toBe(0)
			t.expect(seResume.stdout).toBe("")
			t.expect(fs.isDir(seState)).toBe(false)

			local seNotIdle = process.exec(zn, { "hook", "session-end" }, {
				cwd = "/",
				env = { XDG_STATE_HOME = seState, ZN_CHECKOUT = TOP },
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "Stop",
						conversationId = "conv-c0611-stop",
						fullyIdle = false,
					}),
				},
			})
			t.expect(seNotIdle.code).toBe(0)
			t.expect((serde.decode("json", seNotIdle.stdout) :: any).decision).toBe("allow")
			t.expect(fs.isDir(seState)).toBe(false)

			-- session-end: agy Stop with fullyIdle:true creates state dir, returns allow, exits 0
			local seStop = process.exec(zn, { "hook", "session-end" }, {
				cwd = "/",
				env = { XDG_STATE_HOME = seState, ZN_CHECKOUT = TOP },
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "Stop",
						conversationId = "conv-c0611-nonexistent",
						terminationReason = "NO_TOOL_CALL",
						fullyIdle = true,
					}),
				},
			})
			t.expect(seStop.code).toBe(0)
			t.expect((serde.decode("json", seStop.stdout) :: any).decision).toBe("allow")
			t.expect(fs.isDir(`{seState}/z-nile`)).toBe(true)

			-- Wrapper scripts enforce CPU limits (2s pre-bash, 15s session-end) and pass hook subcommand
			local shimDir = `{BASE}/shim-fix`
			fs.writeDir(`{shimDir}/scripts/hooks`)
			fs.writeDir(`{shimDir}/z-nile/lib`)
			fs.writeFile(`{shimDir}/z-nile/lib/cpu.sh`, read("z-nile/lib/cpu.sh"))
			for _, name in { "pre-bash.sh", "session-end.sh" } do
				fs.writeFile(`{shimDir}/scripts/hooks/{name}`, read(`scripts/hooks/{name}`))
				t.assert(process.exec("chmod", { "+x", `{shimDir}/scripts/hooks/{name}` }).ok, "chmod shim")
			end
			fs.writeFile(
				`{shimDir}/zn`,
				'#!/bin/sh\nprintf "%s|%s|%s\\n" "$*" "$(ulimit -t)" "${ZN_CHECKOUT:-none}" >> "$(dirname "$0")/calls.log"\nexit 0\n'
			)
			t.assert(process.exec("chmod", { "+x", `{shimDir}/zn` }).ok, "chmod fake zn")
			t.expect(process.exec("bash", { `{shimDir}/scripts/hooks/pre-bash.sh` }, { cwd = "/" }).code)
				.toBe(0)
			t.expect(process.exec("bash", { `{shimDir}/scripts/hooks/session-end.sh` }, { cwd = "/" }).code)
				.toBe(0)
			local calls = fs.readFile(`{shimDir}/calls.log`)
			t.expect(has(calls, `hook pre-bash|2|{shimDir}`)).toBe(true)
			t.expect(has(calls, `hook session-end|15|{shimDir}`)).toBe(true)
		end
	)
end)
