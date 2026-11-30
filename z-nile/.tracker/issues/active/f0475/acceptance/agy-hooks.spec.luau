--!strict
-- f0475 AC2: guard-bash.luau, boundcmd.luau, reap.luau, scripts/hooks/post-edit.sh, scripts/hooks/session-end.sh,
-- and .agents/hooks.json support Antigravity camelCase toolCall and hookEventName JSON (neutral silent pass,
-- WaitMsBeforeAsync <= 500 background detection, PostToolUse + PreInvocation lint injection with safe queue
-- handling, and conversation-scoped nested-safe agy/claude session reaping) without changing c0191 Claude hook
-- behavior. Fixture lives under .cache/f0475-hooks.
local boundcmd = require("@znile/engine/boundcmd")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local reap = require("@znile/engine/reap")
local serde = require("@lune/serde")
local sh = require("@znile/lib/sh")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local DIR = `{(string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))}/.cache/f0475-hooks`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function guardBash(payload: string): sh.Result
	return sh.run("lune", { "run", "guard-bash" }, payload)
end

local function setupSessionFixture(): string
	local d = `{DIR}/session`
	if fs.isDir(d) then
		fs.removeDir(d)
	end
	fs.writeDir(`{d}/scripts/hooks`)
	fs.writeDir(`{d}/z-nile/lib`)
	fs.writeFile(`{d}/z-nile/lib/cpu.sh`, fs.readFile(`{TOP}/z-nile/lib/cpu.sh`))
	fs.writeFile(`{d}/scripts/hooks/session-end.sh`, fs.readFile(`{TOP}/scripts/hooks/session-end.sh`))
	process.exec("chmod", { "+x", `{d}/scripts/hooks/session-end.sh` })
	fs.writeFile(`{d}/zn`, '#!/bin/sh\nprintf "%s\\n" "$*" >> "$(dirname "$0")/argv.log"\nexit 0\n')
	process.exec("chmod", { "+x", `{d}/zn` })
	return d
end

type ProcPatch = {
	pid: number?,
	ppid: number?,
	uid: number?,
	age: number?,
	cpu: number?,
	start: string?,
	command: string?,
	cwd: string?,
	deadline: string?,
	conversation: string?,
}

local function proc(over: ProcPatch): reap.Proc
	return {
		pid = over.pid or 100,
		ppid = over.ppid or 1,
		uid = over.uid or 501,
		age = over.age or 10,
		cpu = over.cpu or 1,
		start = over.start or "Mon Nov 30 01:00:00 2026",
		command = over.command or "zsh -c sleep 10",
		cwd = over.cwd or "/Users/me/code/pickman",
		deadline = over.deadline,
		conversation = over.conversation,
	}
end

local function pidsOf(targets: { reap.Target }): { number }
	local out: { number } = {}
	for _, item in targets do
		table.insert(out, item.proc.pid)
	end
	table.sort(out)
	return out
end

return t.spec("f0475 dual-format agy and Claude hooks", function(it)
	it(".agents/hooks.json configures PreToolUse, PostToolUse, flat PreInvocation, and flat Stop", function()
		local path = `{TOP}/.agents/hooks.json`
		t.expect(fs.isFile(path)).toBe(true)
		local cfg = serde.decode("json", fs.readFile(path)) :: { [string]: any }
		t.expect(type(cfg)).toBe("table")

		local foundPre, foundPost, foundPreInv, foundStop = false, false, false, false
		for _, spec in cfg do
			if type(spec) ~= "table" or spec.enabled == false then
				continue
			end
			if type(spec.PreToolUse) == "table" then
				for _, group in spec.PreToolUse do
					if type(group.matcher) == "string" and has(group.matcher, "run_command") then
						for _, h in group.hooks or {} do
							if h.command == "../scripts/hooks/pre-bash.sh" then
								foundPre = true
								t.expect(h.timeout ~= nil and h.timeout >= 1 and h.timeout <= 10).toBe(true)
							end
						end
					end
				end
			end
			if type(spec.PostToolUse) == "table" then
				for _, group in spec.PostToolUse do
					if
						type(group.matcher) == "string"
						and has(group.matcher, "write_to_file")
						and has(group.matcher, "replace_file_content")
						and has(group.matcher, "edit_file")
						and has(group.matcher, "write_file")
					then
						for _, h in group.hooks or {} do
							if h.command == "../scripts/hooks/post-edit.sh" then
								foundPost = true
							end
						end
					end
				end
			end
			if type(spec.PreInvocation) == "table" then
				for _, h in spec.PreInvocation do
					t.expect(h.matcher).toBe(nil)
					t.expect(h.hooks).toBe(nil)
					if h.command == "../scripts/hooks/post-edit.sh" then
						foundPreInv = true
					end
				end
			end
			if type(spec.Stop) == "table" then
				for _, h in spec.Stop do
					t.expect(h.matcher).toBe(nil)
					t.expect(h.hooks).toBe(nil)
					if h.command == "../scripts/hooks/session-end.sh" then
						foundStop = true
						t.expect(h.timeout ~= nil and h.timeout >= 10).toBe(true)
					end
				end
			end
		end
		t.expect(foundPre).toBe(true)
		t.expect(foundPost).toBe(true)
		t.expect(foundPreInv).toBe(true)
		t.expect(foundStop).toBe(true)
	end)

	it(
		"guard-bash denies unbounded, daemon, and WaitMsBeforeAsync<=500 agy run_command via stdout JSON",
		function()
			local parsed = boundcmd.parseHookCall({
				hookEventName = "PreToolUse",
				cwd = "/work",
				toolCall = {
					id = "t1",
					name = "run_command",
					args = { CommandLine = "lune run probe.luau", IsDaemon = false, WaitMsBeforeAsync = 5000 },
				},
			})
			t.expect(parsed.harness).toBe("agy")
			t.expect(parsed.command).toBe("lune run probe.luau")
			t.expect(parsed.background).toBe(false)
			t.expect(parsed.cwd).toBe("/work")

			local deny = guardBash(serde.encode("json", {
				hookEventName = "PreToolUse",
				cwd = TOP,
				toolCall = {
					id = "t1",
					name = "run_command",
					args = { CommandLine = "lune run probe.luau" },
				},
			}))
			t.expect(deny.code).toBe(0)
			t.expect(deny.stderr).toBe("")
			local resp = serde.decode("json", deny.stdout) :: any
			t.expect(resp.decision).toBe("deny")
			t.expect(has(resp.reason or "", "./zn run --time 60 -- lune run probe.luau")).toBe(true)

			local daemon = guardBash(serde.encode("json", {
				hookEventName = "PreToolUse",
				toolCall = {
					id = "t2",
					name = "run_command",
					args = { CommandLine = "make build", IsDaemon = true },
				},
			}))
			t.expect(daemon.code).toBe(0)
			local daemonResp = serde.decode("json", daemon.stdout) :: any
			t.expect(daemonResp.decision).toBe("deny")
			t.expect(has(daemonResp.reason or "", "(background)")).toBe(true)

			local bg500 = guardBash(serde.encode("json", {
				hookEventName = "PreToolUse",
				toolCall = {
					id = "t2b",
					name = "run_command",
					args = { CommandLine = "make build", WaitMsBeforeAsync = 500 },
				},
			}))
			t.expect(bg500.code).toBe(0)
			local bg500Resp = serde.decode("json", bg500.stdout) :: any
			t.expect(bg500Resp.decision).toBe("deny")
			t.expect(has(bg500Resp.reason or "", "(background)")).toBe(true)

			local approve = guardBash(serde.encode("json", {
				hookEventName = "PreToolUse",
				toolCall = {
					id = "t3",
					name = "run_command",
					args = { CommandLine = "./zn approve c0001" },
				},
			}))
			t.expect(approve.code).toBe(0)
			local approveResp = serde.decode("json", approve.stdout) :: any
			t.expect(approveResp.decision).toBe("deny")
		end
	)

	it(
		"guard-bash passes bounded, WaitMsBeforeAsync>500, and fail-open agy calls with empty stdout (never allow)",
		function()
			local code, out, err = boundcmd.formatHookResponse("agy", { ok = true })
			t.expect(code).toBe(0)
			t.expect(out).toBe("")
			t.expect(err).toBe("")

			local ok = guardBash(serde.encode("json", {
				hookEventName = "PreToolUse",
				toolCall = {
					id = "t4",
					name = "run_command",
					args = { CommandLine = "./zn run --time 60 -- make build", WaitMsBeforeAsync = 500 },
				},
			}))
			t.expect(ok.code).toBe(0)
			t.expect(ok.stdout).toBe("")
			t.expect(ok.stderr).toBe("")

			local fg = guardBash(serde.encode("json", {
				hookEventName = "PreToolUse",
				toolCall = {
					id = "t4b",
					name = "run_command",
					args = { CommandLine = "make build", WaitMsBeforeAsync = 10000 },
				},
			}))
			t.expect(fg.code).toBe(0)
			t.expect(fg.stdout).toBe("")
			t.expect(fg.stderr).toBe("")

			local neutral = guardBash(serde.encode("json", {
				hookEventName = "PreToolUse",
				toolCall = {
					id = "t4c",
					name = "run_command",
					args = { CommandLine = "git status", BypassSandbox = true },
				},
			}))
			t.expect(neutral.code).toBe(0)
			t.expect(neutral.stdout).toBe("")
			t.expect(has(neutral.stdout, "allow")).toBe(false)

			local missing = guardBash(serde.encode("json", {
				hookEventName = "PreToolUse",
				toolCall = { id = "t5", name = "run_command", args = {} },
			}))
			t.expect(missing.code).toBe(0)
			t.expect(missing.stdout).toBe("")
			t.expect(missing.stderr).toBe("")
		end
	)

	it("guard-bash preserves Claude tool_input exit codes and silence", function()
		local deny = guardBash(serde.encode("json", {
			tool_name = "Bash",
			tool_input = { command = "lune run probe.luau" },
		}))
		t.expect(deny.code).toBe(2)
		t.expect(deny.stdout).toBe("")
		t.expect(has(deny.stderr, "./zn run --time 60 -- lune run probe.luau")).toBe(true)

		local ok = guardBash(serde.encode("json", {
			tool_name = "Bash",
			tool_input = { command = "./zn run --time 5 -- lune run probe.luau" },
		}))
		t.expect(ok.code).toBe(0)
		t.expect(ok.stdout).toBe("")
		t.expect(ok.stderr).toBe("")
	end)

	it(
		"post-edit.sh delivers agy lint errors via PostToolUse + PreInvocation injectSteps and handles unsafe inputs",
		function()
			local repo = `{DIR}/post-edit-repo`
			local stateDir = `{DIR}/lint-state`
			if fs.isDir(repo) then
				fs.removeDir(repo)
			end
			if fs.isDir(stateDir) then
				fs.removeDir(stateDir)
			end
			fs.writeDir(repo)
			fs.writeDir(stateDir)
			local init = process.exec("git", { "init", "-q", "-b", "main", repo })
			assert(init.ok, init.stderr)
			fixture.git(repo, { "config", "user.name", "f0475" })
			fixture.git(repo, { "config", "user.email", "f0475@example.invalid" })
			fs.writeFile(`{repo}/selene.toml`, 'std = "roblox"\n\n[rules]\nunused_variable = "deny"\n')
			fs.writeFile(`{repo}/bad.luau`, "--!strict\nlocal unused = 1\nreturn nil\n")
			fs.writeFile(`{repo}/good.luau`, "--!strict\nreturn 1\n")
			fs.writeFile(`{repo}/note.md`, "# note\n")
			local hook = `{TOP}/scripts/hooks/post-edit.sh`
			local env = { XDG_STATE_HOME = stateDir }

			-- agy PostToolUse with lint error + decoy Path in ReplacementContent queues error and returns {} exit 0
			local badAgy = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						conversationId = "conv-f0475-1",
						toolCall = {
							name = "replace_file_content",
							args = {
								TargetFile = `{repo}/bad.luau`,
								ReplacementContent = '{"Path":"' .. repo .. '/good.luau"}',
							},
						},
					}),
				},
			})
			t.expect(badAgy.code).toBe(0)
			t.expect((string.gsub(badAgy.stdout, "%s+", ""))).toBe("{}")

			-- PreInvocation for the same conversationId drains the lint error into injectSteps systemMessage
			local preInv1 = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PreInvocation",
						conversationId = "conv-f0475-1",
					}),
				},
			})
			t.expect(preInv1.code).toBe(0)
			local injected = serde.decode("json", preInv1.stdout) :: any
			t.expect(type(injected.injectSteps)).toBe("table")
			t.expect(#injected.injectSteps).toBe(1)
			local msg = injected.injectSteps[1].systemMessage.systemMessage
			t.expect(has(msg or "", "unused")).toBe(true)

			-- Second PreInvocation returns {} (error drained once)
			local preInv2 = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PreInvocation",
						conversationId = "conv-f0475-1",
					}),
				},
			})
			t.expect(preInv2.code).toBe(0)
			t.expect((string.gsub(preInv2.stdout, "%s+", ""))).toBe("{}")

			-- Unsafe conversationId (../escape) falls back to stderr + exit 2 without writing outside pending_dir (F8)
			local escapeAgy = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						conversationId = "../escape",
						toolCall = { name = "write_file", args = { Path = `{repo}/bad.luau` } },
					}),
				},
			})
			t.expect(escapeAgy.code).toBe(2)
			t.expect(has(escapeAgy.stderr, "unused")).toBe(true)
			t.expect(fs.isFile(`{stateDir}/z-nile/escape.txt`)).toBe(false)

			-- Absent conversationId falls back to stderr + exit 2 (F8)
			local noIdAgy = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						toolCall = { name = "write_file", args = { Path = `{repo}/bad.luau` } },
					}),
				},
			})
			t.expect(noIdAgy.code).toBe(2)
			t.expect(has(noIdAgy.stderr, "unused")).toBe(true)

			-- Symlinked lint-pending dir or pending file is refused without writing outside (F8)
			local outsideState = `{DIR}/outside-lint`
			fs.writeDir(outsideState)
			fs.writeFile(`{outsideState}/keep.txt`, "untouched\n")
			local symState = `{DIR}/sym-state`
			fs.writeDir(`{symState}/z-nile`)
			process.exec("ln", { "-s", outsideState, `{symState}/z-nile/lint-pending` })
			local symDirRes = process.exec("bash", { hook }, {
				cwd = "/",
				env = { XDG_STATE_HOME = symState },
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						conversationId = "keep",
						toolCall = { name = "write_file", args = { Path = `{repo}/bad.luau` } },
					}),
				},
			})
			t.expect(symDirRes.code).toBe(2)
			t.expect(fs.readFile(`{outsideState}/keep.txt`)).toBe("untouched\n")

			-- Symlinked pending file inside real lint-pending dir is refused without writing outside
			process.exec("rm", { "-f", `{symState}/z-nile/lint-pending` })
			fs.writeDir(`{symState}/z-nile/lint-pending`)
			process.exec("ln", { "-s", `{outsideState}/keep.txt`, `{symState}/z-nile/lint-pending/keep.txt` })
			local symFileRes = process.exec("bash", { hook }, {
				cwd = "/",
				env = { XDG_STATE_HOME = symState },
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						conversationId = "keep",
						toolCall = { name = "write_file", args = { Path = `{repo}/bad.luau` } },
					}),
				},
			})
			t.expect(symFileRes.code).toBe(2)
			t.expect(fs.readFile(`{outsideState}/keep.txt`)).toBe("untouched\n")

			-- Malformed / empty JSON fails open with exit 0 (F8)
			for _, badIn in { "", "{not json" } do
				local rBad = process.exec("bash", { hook }, {
					cwd = "/",
					env = env,
					stdio = { stdin = badIn },
				})
				t.expect(rBad.code).toBe(0)
			end

			-- agy clean edit with relative Path + cwd outputs {} and queues nothing
			local goodAgy = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						conversationId = "conv-f0475-2",
						cwd = repo,
						toolCall = {
							name = "edit_file",
							args = { Path = "good.luau" },
						},
					}),
				},
			})
			t.expect(goodAgy.code).toBe(0)
			t.expect((string.gsub(goodAgy.stdout, "%s+", ""))).toBe("{}")
			local preClean = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PreInvocation",
						conversationId = "conv-f0475-2",
					}),
				},
			})
			t.expect(preClean.code).toBe(0)
			t.expect((string.gsub(preClean.stdout, "%s+", ""))).toBe("{}")

			-- agy non-luau file skips with {} and exits 0
			local mdAgy = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "PostToolUse",
						conversationId = "conv-f0475-2",
						toolCall = { name = "write_to_file", args = { TargetFile = `{repo}/note.md` } },
					}),
				},
			})
			t.expect(mdAgy.code).toBe(0)
			t.expect((string.gsub(mdAgy.stdout, "%s+", ""))).toBe("{}")

			-- Claude format stays silent on pass and exits 2 with stderr on lint error
			local goodClaude = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = { stdin = serde.encode("json", { tool_input = { file_path = `{repo}/good.luau` } }) },
			})
			t.expect(goodClaude.code).toBe(0)
			t.expect(goodClaude.stdout).toBe("")
			local badClaude = process.exec("bash", { hook }, {
				cwd = "/",
				env = env,
				stdio = { stdin = serde.encode("json", { tool_input = { file_path = `{repo}/bad.luau` } }) },
			})
			t.expect(badClaude.code).toBe(2)
			t.expect(has(badClaude.stderr, "unused")).toBe(true)
		end
	)

	it(
		"session-end.sh and reap isolate agy conversations, nested sessions, execd commands, and MCP servers",
		function()
			-- 0) reap.conversations extracts ANTIGRAVITY_CONVERSATION_ID from ps -E after command prefix only (F1)
			local psProcs = {
				proc({ pid = 501, command = "lune run z-nile/tests/run" }),
				proc({ pid = 502, command = "python3 /repo/work.py" }),
				proc({ pid = 503, command = "echo ANTIGRAVITY_CONVERSATION_ID=fake-in-arg" }),
			}
			local psEnvText = table.concat({
				"  501 lune run z-nile/tests/run PATH=/bin ANTIGRAVITY_CONVERSATION_ID=conv-A HOME=/Users/me",
				"  502 python3 /repo/work.py ANTIGRAVITY_CONVERSATION_ID=conv-A",
				"  503 echo ANTIGRAVITY_CONVERSATION_ID=fake-in-arg PATH=/bin",
			}, "\n")
			local convMap = reap.conversations(psEnvText, psProcs)
			t.expect(convMap[501]).toBe("conv-A")
			t.expect(convMap[502]).toBe("conv-A")
			t.expect(convMap[503]).toBe(nil)

			-- 1) Under macOS SIP, /bin/zsh, /bin/sh, /usr/bin/perl, and /bin/sleep have conversation == nil;
			-- non-SIP descendants (lune, python3) expose ANTIGRAVITY_CONVERSATION_ID.
			-- Sibling C2 stopping spares C1's subtrees and MCP; C1 stopping recovers SIP wrappers 120 (zsh->lune)
			-- and 125 (perl->python3) plus direct exec'd 128 (lune) via ownSubtree, while sparing out-of-scope
			-- 126->129, MCP 130, pure-SIP 135->136 (fail-closed), and nested agy 140->141->142 (R2 F2).
			local sharedAgy: { reap.Proc } = {
				proc({ pid = 100, ppid = 1, command = "agy --dangerously-skip-permissions" }),
				proc({ pid = 110, ppid = 100, command = "sh -c ../scripts/hooks/session-end.sh" }),
				proc({ pid = 120, ppid = 100, command = "zsh -c ./zn check f1" }),
				proc({
					pid = 121,
					ppid = 120,
					command = "lune run z-nile/tests/run",
					conversation = "conv-C1",
				}),
				proc({
					pid = 125,
					ppid = 100,
					command = "perl /repo/z-nile/lib/bounded.pl --time 60 -- python3 work.py",
				}),
				proc({
					pid = 127,
					ppid = 125,
					command = "python3 work.py",
					conversation = "conv-C1",
				}),
				proc({
					pid = 128,
					ppid = 100,
					command = "lune run z-nile/tests/run",
					conversation = "conv-C1",
				}),
				proc({
					pid = 126,
					ppid = 100,
					command = "zsh -c ./zn check other",
					cwd = "/Users/me/other-repo",
				}),
				proc({
					pid = 129,
					ppid = 126,
					command = "lune run other",
					cwd = "/Users/me/other-repo",
					conversation = "conv-C1",
				}),
				proc({ pid = 130, ppid = 100, command = "node /usr/local/lib/mcp-server.js" }),
				proc({ pid = 135, ppid = 100, command = "zsh -c sleep 99" }),
				proc({ pid = 136, ppid = 135, command = "/bin/sleep 99" }),
				proc({ pid = 140, ppid = 100, command = "zsh -c ./zn dispatch z-design f1 --cli agy" }),
				proc({ pid = 141, ppid = 140, command = "agy -p run" }),
				proc({
					pid = 142,
					ppid = 141,
					command = "lune run z-nile/tests/run",
					conversation = "conv-inner",
				}),
			}
			local optsC2: reap.Options = {
				uid = 501,
				now = 1800000000,
				minAge = 60,
				grace = 5,
				roots = { "/Users/me/code/pickman" },
				scratch = {},
				self = { 110, 100 },
				under = 100,
				conversation = "conv-C2",
				sessionAnywhere = true,
			}
			-- C2 stopping kills NOTHING of C1, pure-SIP, nested agy, or MCP
			t.expect(pidsOf(reap.decide(sharedAgy, optsC2))).toEqual({})

			-- C1 stopping kills SIP zsh wrapper (120), SIP perl wrapper (125), and direct exec'd lune (128),
			-- sparing out-of-scope 126->129, MCP 130, pure-SIP 135->136, and nested agy 140->141->142
			local optsC1: reap.Options = {
				uid = 501,
				now = 1800000000,
				minAge = 60,
				grace = 5,
				roots = { "/Users/me/code/pickman" },
				scratch = {},
				self = { 110, 100 },
				under = 100,
				conversation = "conv-C1",
				sessionAnywhere = true,
			}
			local wantC1 = reap.wantCwd(sharedAgy, optsC1)
			t.expect(table.find(wantC1, 120) ~= nil).toBe(true)
			t.expect(table.find(wantC1, 121) ~= nil).toBe(true)
			t.expect(table.find(wantC1, 125) ~= nil).toBe(true)
			t.expect(table.find(wantC1, 127) ~= nil).toBe(true)
			t.expect(table.find(wantC1, 128) ~= nil).toBe(true)
			t.expect(pidsOf(reap.decide(sharedAgy, optsC1))).toEqual({ 120, 125, 128 })

			-- Nested agy boundary: ownSubtree(140) stops at SESSION_CLIS (141 agy), so inner conv-inner (142)
			-- is never attributed back to outer agy's zsh -c wrapper (140) (R2 F2)
			local optsInnerOuter: reap.Options = {
				uid = 501,
				now = 1800000000,
				minAge = 60,
				grace = 5,
				roots = { "/Users/me/code/pickman" },
				scratch = {},
				self = { 110, 100 },
				under = 100,
				conversation = "conv-inner",
				sessionAnywhere = true,
			}
			t.expect(pidsOf(reap.decide(sharedAgy, optsInnerOuter))).toEqual({})

			-- 2) Nested agy inside claude stops at agy (220), recovers SIP zsh 250 via lune 251, keeps claude's shell 300 alive
			local agyInClaude: { reap.Proc } = {
				proc({ pid = 100, ppid = 1, command = "claude --resume" }),
				proc({
					pid = 200,
					ppid = 100,
					command = "/bin/zsh -c source /Users/me/.claude/shell-snapshots/snap.sh && ./zn dispatch z-code R1 --cli agy",
				}),
				proc({
					pid = 210,
					ppid = 200,
					command = "lune run z-nile/engine/main -- dispatch z-code R1 --cli agy",
				}),
				proc({ pid = 220, ppid = 210, command = "agy -p run --output-format stream-json" }),
				proc({
					pid = 230,
					ppid = 220,
					command = "sh -c ../scripts/hooks/session-end.sh",
				}),
				proc({
					pid = 250,
					ppid = 220,
					command = "zsh -c ./zn check R1",
					cwd = "/Users/me/code/pickman/.worktree/R1",
				}),
				proc({
					pid = 251,
					ppid = 250,
					command = "lune run z-nile/tests/run",
					cwd = "/Users/me/code/pickman/.worktree/R1",
					conversation = "conv-inner",
				}),
				proc({
					pid = 300,
					ppid = 100,
					command = "/bin/zsh -c source /Users/me/.claude/shell-snapshots/snap.sh && ./zn check f1",
				}),
			}
			local selfAgy = { 230, 220, 210, 200, 100 }
			local rootAgy = reap.sessionRoot(agyInClaude, selfAgy)
			t.expect(rootAgy).toBe(220)
			local optsAgy: reap.Options = {
				uid = 501,
				now = 1800000000,
				minAge = 60,
				grace = 5,
				roots = { "/Users/me/code/pickman" },
				scratch = {},
				self = selfAgy,
				under = rootAgy,
				conversation = "conv-inner",
				sessionAnywhere = true,
			}
			t.expect(pidsOf(reap.decide(agyInClaude, optsAgy))).toEqual({ 250 })

			-- 3) Nested claude inside agy stops at claude (220), keeps agy's other zsh -c child 300 alive
			local claudeInAgy: { reap.Proc } = {
				proc({ pid = 100, ppid = 1, command = "agy --dangerously-skip-permissions" }),
				proc({ pid = 200, ppid = 100, command = "zsh -c ./zn dispatch z-code R1 --cli claude" }),
				proc({ pid = 220, ppid = 200, command = "claude -p run" }),
				proc({ pid = 230, ppid = 220, command = "sh -c scripts/hooks/session-end.sh" }),
				proc({
					pid = 250,
					ppid = 220,
					command = "/bin/zsh -c source /Users/me/.claude/shell-snapshots/snap.sh && sleep 50",
				}),
				proc({ pid = 300, ppid = 100, command = "zsh -c ./zn check f2" }),
			}
			local selfClaude = { 230, 220, 200, 100 }
			local rootClaude = reap.sessionRoot(claudeInAgy, selfClaude)
			t.expect(rootClaude).toBe(220)
			local optsClaude: reap.Options = {
				uid = 501,
				now = 1800000000,
				minAge = 60,
				grace = 5,
				roots = { "/Users/me/code/pickman" },
				scratch = {},
				self = selfClaude,
				under = rootClaude,
				sessionAnywhere = true,
			}
			t.expect(pidsOf(reap.decide(claudeInAgy, optsClaude))).toEqual({ 250 })

			-- 4) Manual --under <agy-pid> without --conversation uses scoped isAgyToolShell and SESSION_CLIS (F8)
			t.expect(reap.SESSION_CLIS.agy).toBe(true)
			t.expect(reap.SESSION_CLIS.claude).toBe(true)
			t.expect(reap.isAgyToolShell("zsh -c echo hi")).toBe(true)
			t.expect(reap.isAgyToolShell("/bin/bash -c sleep 10")).toBe(true)
			t.expect(reap.isAgyToolShell("-/bin/zsh")).toBe(false)
			t.expect(reap.isAgyToolShell("node mcp.js")).toBe(false)
			t.expect(reap.checkOptions({
				roots = {},
				under = 100,
				underIsClaude = reap.SESSION_CLIS[reap.name("agy --dangerously-skip-permissions")] == true,
				minAge = 60,
				home = "/Users/me",
			})).toBe(nil)
			local optsManual: reap.Options = {
				uid = 501,
				now = 1800000000,
				minAge = 60,
				grace = 5,
				roots = { "/Users/me/code/pickman" },
				scratch = {},
				self = { 110, 100 },
				under = 100,
				sessionAnywhere = true,
			}
			t.expect(pidsOf(reap.decide(sharedAgy, optsManual))).toEqual({ 120, 135, 140 })

			-- 5) session-end.sh agy Stop with fullyIdle: true and conversationId passes --conversation (F1)
			local d1 = setupSessionFixture()
			local r1 = process.exec("bash", { `{d1}/scripts/hooks/session-end.sh` }, {
				cwd = "/",
				env = { XDG_STATE_HOME = `{d1}/state` },
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "Stop",
						conversationId = "conv-stop-1",
						terminationReason = "NO_TOOL_CALL",
						fullyIdle = true,
					}),
				},
			})
			t.expect(r1.code).toBe(0)
			t.expect((serde.decode("json", r1.stdout) :: any).decision).toBe("allow")
			t.expect(fs.readFile(`{d1}/argv.log`)).toBe(
				`reap --session-end --conversation conv-stop-1 --min-age 60 --log {d1}/state/z-nile/reaped.log\n`
			)

			-- 6) agy Stop without conversationId fails closed (orphan/deadline reap only, no --session-end)
			local d1b = setupSessionFixture()
			local r1b = process.exec("bash", { `{d1b}/scripts/hooks/session-end.sh` }, {
				cwd = "/",
				env = { XDG_STATE_HOME = `{d1b}/state` },
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "Stop",
						terminationReason = "NO_TOOL_CALL",
						fullyIdle = true,
					}),
				},
			})
			t.expect(r1b.code).toBe(0)
			t.expect((serde.decode("json", r1b.stdout) :: any).decision).toBe("allow")
			t.expect(fs.readFile(`{d1b}/argv.log`))
				.toBe(`reap --min-age 60 --log {d1b}/state/z-nile/reaped.log\n`)

			-- 7) agy Stop with fullyIdle: false skips reap and returns allow JSON
			local d2 = setupSessionFixture()
			local r2 = process.exec("bash", { `{d2}/scripts/hooks/session-end.sh` }, {
				cwd = "/",
				env = { XDG_STATE_HOME = `{d2}/state` },
				stdio = {
					stdin = serde.encode("json", {
						hookEventName = "Stop",
						conversationId = "conv-stop-2",
						terminationReason = "NO_TOOL_CALL",
						fullyIdle = false,
					}),
				},
			})
			t.expect(r2.code).toBe(0)
			t.expect((serde.decode("json", r2.stdout) :: any).decision).toBe("allow")
			t.expect(fs.isFile(`{d2}/argv.log`)).toBe(false)
			t.expect(fs.isDir(`{d2}/state`)).toBe(false)

			-- 8) Claude SessionEnd stays silent on stdout
			local d3 = setupSessionFixture()
			local r3 = process.exec("bash", { `{d3}/scripts/hooks/session-end.sh` }, {
				cwd = "/",
				env = { XDG_STATE_HOME = `{d3}/state` },
				stdio = { stdin = '{"hook_event_name":"SessionEnd","reason":"clear"}' },
			})
			t.expect(r3.code).toBe(0)
			t.expect(r3.stdout).toBe("")
			t.expect(fs.isFile(`{d3}/argv.log`)).toBe(true)

			fs.removeDir(DIR)
		end
	)
end)
