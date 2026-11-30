--!strict
-- f0475 AC2: guard-bash.luau, scripts/hooks/post-edit.sh, scripts/hooks/session-end.sh, and .agents/hooks.json
-- support Antigravity camelCase toolCall and hookEventName JSON alongside existing Claude tool_input formats
-- without changing c0191 Claude hook behavior. Fixture lives under .cache/f0475-hooks.
local boundcmd = require("@znile/engine/boundcmd")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local sh = require("@znile/lib/sh")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local DIR = `{(string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))}/.cache/f0475-hooks`
local boundAny: any = boundcmd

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

return t.spec("f0475 dual-format agy and Claude hooks", function(it)
	it(".agents/hooks.json configures PreToolUse, PostToolUse, and flat Stop hooks", function()
		local path = `{TOP}/.agents/hooks.json`
		t.expect(fs.isFile(path)).toBe(true)
		local cfg = serde.decode("json", fs.readFile(path)) :: { [string]: any }
		t.expect(type(cfg)).toBe("table")

		local foundPre, foundPost, foundStop = false, false, false
		for _, spec in cfg do
			if type(spec) ~= "table" or spec.enabled == false then
				continue
			end
			if type(spec.PreToolUse) == "table" then
				for _, group in spec.PreToolUse do
					if type(group.matcher) == "string" and has(group.matcher, "run_command") then
						for _, h in group.hooks or {} do
							if
								type(h.command) == "string" and has(h.command, "../scripts/hooks/pre-bash.sh")
							then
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
					then
						for _, h in group.hooks or {} do
							if
								type(h.command) == "string"
								and has(h.command, "../scripts/hooks/post-edit.sh")
							then
								foundPost = true
							end
						end
					end
				end
			end
			if type(spec.Stop) == "table" then
				-- Stop is a flat list of handler objects directly (no matcher/hooks wrapper)
				for _, h in spec.Stop do
					t.expect(h.matcher).toBe(nil)
					t.expect(h.hooks).toBe(nil)
					if type(h.command) == "string" and has(h.command, "../scripts/hooks/session-end.sh") then
						foundStop = true
						t.expect(h.timeout ~= nil and h.timeout >= 10).toBe(true)
					end
				end
			end
		end
		t.expect(foundPre).toBe(true)
		t.expect(foundPost).toBe(true)
		t.expect(foundStop).toBe(true)
	end)

	it("guard-bash denies unbounded and daemon agy run_command via stdout JSON", function()
		local parsed = boundAny.parseHookCall({
			hookEventName = "PreToolUse",
			cwd = "/work",
			toolCall = {
				id = "t1",
				name = "run_command",
				args = { CommandLine = "lune run probe.luau", IsDaemon = false },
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
	end)

	it("guard-bash allows bounded agy run_command and fails open with allow JSON", function()
		local ok = guardBash(serde.encode("json", {
			hookEventName = "PreToolUse",
			toolCall = {
				id = "t4",
				name = "run_command",
				args = { CommandLine = "./zn run --time 5 -- lune run probe.luau" },
			},
		}))
		t.expect(ok.code).toBe(0)
		t.expect(ok.stderr).toBe("")
		t.expect((serde.decode("json", ok.stdout) :: any).decision).toBe("allow")

		local missing = guardBash(serde.encode("json", {
			hookEventName = "PreToolUse",
			toolCall = { id = "t5", name = "run_command", args = {} },
		}))
		t.expect(missing.code).toBe(0)
		t.expect((serde.decode("json", missing.stdout) :: any).decision).toBe("allow")
	end)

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

	it("post-edit.sh lints agy camelCase payloads, ignores decoys, and keeps Claude parity", function()
		local repo = `{DIR}/post-edit-repo`
		if fs.isDir(repo) then
			fs.removeDir(repo)
		end
		fs.writeDir(repo)
		local init = process.exec("git", { "init", "-q", "-b", "main", repo })
		assert(init.ok, init.stderr)
		fixture.git(repo, { "config", "user.name", "f0475" })
		fixture.git(repo, { "config", "user.email", "f0475@example.invalid" })
		fs.writeFile(`{repo}/selene.toml`, 'std = "roblox"\n\n[rules]\nunused_variable = "deny"\n')
		fs.writeFile(`{repo}/bad.luau`, "--!strict\nlocal unused = 1\nreturn nil\n")
		fs.writeFile(`{repo}/good.luau`, "--!strict\nreturn 1\n")
		fs.writeFile(`{repo}/note.md`, "# note\n")
		local hook = `{TOP}/scripts/hooks/post-edit.sh`

		-- agy TargetFile with lint error + decoy Path in ReplacementContent
		local badAgy = process.exec("bash", { hook }, {
			cwd = "/",
			stdio = {
				stdin = serde.encode("json", {
					hookEventName = "PostToolUse",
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
		t.expect(badAgy.code).toBe(2)
		t.expect(has(badAgy.stderr, "unused")).toBe(true)

		-- agy clean edit outputs {} and exits 0
		local goodAgy = process.exec("bash", { hook }, {
			cwd = "/",
			stdio = {
				stdin = serde.encode("json", {
					hookEventName = "PostToolUse",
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

		-- agy non-luau file skips with {} and exits 0
		local mdAgy = process.exec("bash", { hook }, {
			cwd = "/",
			stdio = {
				stdin = serde.encode("json", {
					hookEventName = "PostToolUse",
					toolCall = { name = "write_to_file", args = { TargetFile = `{repo}/note.md` } },
				}),
			},
		})
		t.expect(mdAgy.code).toBe(0)
		t.expect((string.gsub(mdAgy.stdout, "%s+", ""))).toBe("{}")

		-- Claude format stays silent on pass and exits 2 on lint error
		local goodClaude = process.exec("bash", { hook }, {
			cwd = "/",
			stdio = { stdin = serde.encode("json", { tool_input = { file_path = `{repo}/good.luau` } }) },
		})
		t.expect(goodClaude.code).toBe(0)
		t.expect(goodClaude.stdout).toBe("")
		local badClaude = process.exec("bash", { hook }, {
			cwd = "/",
			stdio = { stdin = serde.encode("json", { tool_input = { file_path = `{repo}/bad.luau` } }) },
		})
		t.expect(badClaude.code).toBe(2)
	end)

	it("session-end.sh handles agy Stop fullyIdle true/false and keeps Claude SessionEnd silent", function()
		-- agy Stop with fullyIdle: true runs reap and returns allow JSON
		local d1 = setupSessionFixture()
		local r1 = process.exec("bash", { `{d1}/scripts/hooks/session-end.sh` }, {
			cwd = "/",
			env = { XDG_STATE_HOME = `{d1}/state` },
			stdio = {
				stdin = serde.encode("json", {
					hookEventName = "Stop",
					terminationReason = "NO_TOOL_CALL",
					fullyIdle = true,
				}),
			},
		})
		t.expect(r1.code).toBe(0)
		t.expect((serde.decode("json", r1.stdout) :: any).decision).toBe("allow")
		t.expect(fs.readFile(`{d1}/argv.log`))
			.toBe(`reap --session-end --min-age 60 --log {d1}/state/z-nile/reaped.log\n`)

		-- agy Stop with fullyIdle: false skips reap and returns allow JSON
		local d2 = setupSessionFixture()
		local r2 = process.exec("bash", { `{d2}/scripts/hooks/session-end.sh` }, {
			cwd = "/",
			env = { XDG_STATE_HOME = `{d2}/state` },
			stdio = {
				stdin = serde.encode("json", {
					hookEventName = "Stop",
					terminationReason = "NO_TOOL_CALL",
					fullyIdle = false,
				}),
			},
		})
		t.expect(r2.code).toBe(0)
		t.expect((serde.decode("json", r2.stdout) :: any).decision).toBe("allow")
		t.expect(fs.isFile(`{d2}/argv.log`)).toBe(false)
		t.expect(fs.isDir(`{d2}/state`)).toBe(false)

		-- Claude SessionEnd stays silent on stdout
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
	end)
end)
