--!strict
-- f0526: the rules of scripts/hooks/post-steps.sh (agy's update_steps hook) and z-nile/scripts/agy-status.sh that the
-- acceptance spec does not reach: the statuses, the unit, the clipping, a headless run, and a worktree's main checkout.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local DIR = `{fixture.physical(".")}/.cache/f0526-agy-progress`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

-- A fixture repository, a linked worktree of it, and a fake znlive in the main checkout that records its arguments,
-- one per line, and fails for `term` when `fail` is set.
local function setup(fail: boolean): (string, string, string)
	if fs.isDir(DIR) then
		fs.removeDir(DIR)
	end
	local repo = `{DIR}/repo`
	fs.writeDir(repo)
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init failed")
	fixture.git(repo, { "config", "user.name", "f0526" })
	fixture.git(repo, { "config", "user.email", "f0526@example.invalid" })
	fixture.git(repo, { "commit", "-q", "--allow-empty", "-m", "x" })
	local wt = `{DIR}/wt`
	fixture.git(repo, { "worktree", "add", "-q", "--detach", wt })
	local log = `{DIR}/calls.log`
	fs.writeDir(`{repo}/.cache/bin`)
	fs.writeFile(
		`{repo}/.cache/bin/znlive`,
		"#!/usr/bin/env bash\n"
			.. `printf '%s\\n' "$@" >> "{log}"\n`
			.. (if fail then "exit 2\n" else "echo OK\n")
	)
	process.exec("chmod", { "+x", `{repo}/.cache/bin/znlive` })
	return repo, wt, log
end

local ENV = {
	ZN_LIVE = "",
	ZN_LIVE_BIN = "",
	ZN_DISPATCH = "",
	PICKMAN_FENCE_SPECS = "",
	PICKMAN_TEST_FENCE = "",
	ZN_BOUNDED_DEADLINE = "",
}

local function hook(cwd: string, steps: { any }, key: string?, extra: { [string]: string }?): string
	local args = { steps = steps }
	local payload: { [string]: any } = { conversationId = "conv-1", cwd = cwd }
	if key == "tool_input" then
		payload.tool_input = args
	else
		payload.toolCall = { args = args }
	end
	local env = table.clone(ENV)
	local more: { [string]: string } = extra or {}
	for k, v in more do
		env[k] = v
	end
	local r = fixture.exec(cwd, "bash", { `{TOP}/scripts/hooks/post-steps.sh` }, {
		env = env,
		stdin = serde.encode("json", payload),
	})
	t.expect(r.code).toBe(0)
	t.expect(trim(r.stdout)).toBe("{}")
	return ""
end

-- The arguments of the last recorded call, as one " | "-joined line.
local function called(log: string): string
	if not fs.isFile(log) then
		return ""
	end
	local out = (string.gsub(trim(fs.readFile(log)), "\n", " | "))
	fs.removeFile(log)
	return out
end

return t.spec("f0526: the agy hook and status command", function(it)
	it("the hook derives blocked, waiting and done, and the unit, from the steps", function()
		local repo, _, log = setup(false)
		hook(repo, {
			{ title = "Claim xf1234", status = "done" },
			{ title = "Implement f0526", status = "failed" },
			{ title = "Also", status = "in_progress" },
			{ title = "Review", status = "pending" },
		})
		local got = called(log)
		t.assert(has(got, "--status | blocked"), got)
		t.assert(has(got, "--now | Implement f0526"), got)
		t.assert(has(got, "--unit | f0526"), got)

		hook(repo, { { title = "A", status = "done" }, { title = "B", status = "pending" } }, "tool_input")
		got = called(log)
		t.assert(has(got, "--status | waiting"), got)
		t.assert(has(got, "--next | B"), got)
		t.assert(not has(got, "--unit"), got)

		hook(repo, { { title = "A", status = "done" }, { title = "B", status = "skipped" } })
		got = called(log)
		t.assert(has(got, "--status | done"), got)
		t.assert(has(got, "--done-count | 2"), got)

		hook(repo, { { title = "A", status = "in_progress" }, { title = "B", status = "in_progress" } })
		got = called(log)
		t.assert(has(got, "--now | A, B"), got)
	end)

	it("the hook clips a title to what the live layer takes and drops control characters", function()
		local repo, _, log = setup(false)
		hook(repo, { { title = `a\nb{string.rep("é", 400)}`, status = "in_progress" } })
		local got = called(log)
		local now = string.match(got, "%-%-now | ([^|]*)") :: string
		t.assert(has(now, "a b"), got)
		t.expect(#trim(now) <= 480).toBe(true)
		t.expect(#trim(now) > 400).toBe(true)
	end)

	it(
		"the hook does nothing headless or with no steps, and finds the main checkout from a worktree",
		function()
			local repo, wt, log = setup(false)
			local steps = { { title = "A", status = "in_progress" } }
			hook(repo, steps, nil, { ZN_DISPATCH = "1" })
			t.expect(called(log)).toBe("")
			hook(repo, steps, nil, { PICKMAN_TEST_FENCE = "/x" })
			t.expect(called(log)).toBe("")
			hook(repo, steps, nil, { ZN_BOUNDED_DEADLINE = "1" })
			t.expect(called(log)).toBe("")
			hook(repo, {})
			t.expect(called(log)).toBe("")
			hook(wt, steps)
			t.assert(has(called(log), "--session | conv-1"), "no call from the worktree")
		end
	)

	it(
		"the status command reads a worktree's main checkout and falls back when term fails or is off",
		function()
			local repo, wt, log = setup(false)
			local function status(mode: string, cwd: string, extra: { [string]: string }?): string
				local env = table.clone(ENV)
				local more: { [string]: string } = extra or {}
				for k, v in more do
					env[k] = v
				end
				local r = fixture.exec(cwd, "bash", { `{TOP}/z-nile/scripts/agy-status.sh`, mode }, {
					env = env,
					stdin = serde.encode("json", { cwd = cwd }),
				})
				t.expect(r.code).toBe(0)
				return trim(r.stdout)
			end
			t.expect(status("title", wt)).toBe("OK")
			t.assert(has(called(log), "term | --mode | title"), "no term call")
			t.expect(status("bogus", repo)).toBe("OK")
			t.assert(has(called(log), "--mode | statusline"), "an unknown mode is the status line")
			t.expect(status("title", wt, { ZN_LIVE = "off" })).toBe("wt — idle")
			t.expect(called(log)).toBe("")
			repo, wt = setup(true)
			t.expect(status("statusline", wt)).toBe("wt | idle")
		end
	)
end)
