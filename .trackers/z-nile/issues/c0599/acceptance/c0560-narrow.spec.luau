--!strict
-- c0599 AC1: z-nile/tests/acceptance/c0560/{docs,hook,poll-fixture}.spec.luau accept both the inline
-- bash approval-monitor poll loop and ./zn approve --wait while preserving all unretired boundary,
-- placement, hook, and fixture assertions under whole-file @tests/lib/pin checks.
-- Requires only @lune/* and @tests/lib/*.
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

type Hunk = { label: string, old: string, new: string }

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

local ACC = "z-nile/tests/" .. "acceptance"
local C0560_ID = renamed.id("c0560")
local DOCS_SPEC = `{ACC}/{C0560_ID}/docs.spec.luau`
local HOOK_SPEC = `{ACC}/{C0560_ID}/hook.spec.luau`
local POLL_SPEC = `{ACC}/{C0560_ID}/poll-fixture.spec.luau`

local DOCS_HUNKS: { Hunk } = {
	{
		label = "z-nile/tests/acceptance/c0560/docs.spec.luau hunk 1",
		old = [=[
				"git fetch -q origin",
				"20 seconds",
				"exiting 0",
]=],
		new = [=[
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/docs.spec.luau hunk 2",
		old = [=[
		end
	end)
]=],
		new = [=[
		end
		local hasInline = has(para, "git fetch -q origin")
			and has(para, "20 seconds")
			and has(para, "exiting 0")
		local hasWait = has(para, "./zn approve --wait")
			and has(para, "60-second")
			and has(para, "1 second")
			and has(para, "exit 0")
		t.assert(
			hasInline or hasWait,
			"AGENTS.md approval monitor paragraph must document either the 20s inline poll loop or ./zn approve --wait (1s local, 60-second remote)"
		)
	end)
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/docs.spec.luau hunk 3",
		old = [=[
			for _, part in
				{
					"./zn run --time 7200 -- bash -c '",
					"git fetch -q origin",
					"./zn sync",
					"./zn approve",
					"--check",
					"exit 0",
					"sleep 20",
				}
			do
				t.assert(has(command, part), `canonical poll command missing: {part}`)
]=],
		new = [=[
			if has(command, "./zn run --time 7200 -- bash -c '") then
				for _, part in
					{
						"./zn run --time 7200 -- bash -c '",
						"git fetch -q origin",
						"./zn sync",
						"./zn approve",
						"--check",
						"exit 0",
						"sleep 20",
					}
				do
					t.assert(has(command, part), `canonical poll command missing: {part}`)
				end
			else
				for _, part in
					{
						"./zn run --time 7200 -- ./zn approve --wait --until",
						"129600",
						"<id1>",
					}
				do
					t.assert(has(command, part), `canonical wait command missing: {part}`)
				end
				for _, part in { "git fetch -q origin", "./zn sync", "./zn approve", "--check" } do
					t.assert(has(sec, part), `zz-rules ## Approval monitor on wait missing: {part}`)
				end
]=],
	},
}

local HOOK_HUNKS: { Hunk } = {
	{
		label = "z-nile/tests/acceptance/c0560/hook.spec.luau hunk 1",
		old = [=[
local function extractCommand(): (string, string)
]=],
		new = [=[
local function extractCommand(): (string, string, boolean)
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/hook.spec.luau hunk 2",
		old = [=[
	t.assert(body ~= nil and #(body :: string) > 0, "cannot extract bash -c body from canonical command")
	return concrete, body :: string
]=],
		new = [=[
	if body ~= nil and #(body :: string) > 0 then
		return concrete, body :: string, true
	end
	t.assert(
		string.find(trimmed, "./zn run --time 7200 -- ./zn approve --wait --until", 1, true) ~= nil,
		"canonical command must be either bash -c poll loop or ./zn approve --wait"
	)
	local inner = string.match(concrete, "^%./zn run %-%-time %d+ %-%- (.+)$")
	t.assert(
		inner ~= nil and #(inner :: string) > 0,
		"cannot extract inner command from canonical wait command"
	)
	return concrete, inner :: string, false
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/hook.spec.luau hunk 3",
		old = [=[
			local cmd, body = extractCommand()
]=],
		new = [=[
			local cmd, body, isInline = extractCommand()
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/hook.spec.luau hunk 4",
		old = [=[
			-- 3. Claude Code Monitor with the inner loop
			local monitorLoop = (string.gsub(body, '"%$@"', "c0560"))
			monitorLoop = (string.gsub(monitorLoop, '%[ "%$#" %-gt 0 %] || exit 2; ', ""))
]=],
		new = [=[
			-- 3. Claude Code Monitor with the inner loop or wait command
			local monitorLoop = body
			if isInline then
				monitorLoop = (string.gsub(body, '"%$@"', "c0560"))
				monitorLoop = (string.gsub(monitorLoop, '%[ "%$#" %-gt 0 %] || exit 2; ', ""))
			end
]=],
	},
}

local POLL_HUNKS: { Hunk } = {
	{
		label = "z-nile/tests/acceptance/c0560/poll-fixture.spec.luau hunk 1",
		old = [=[
local function extractFastPollBody(): string
]=],
		new = [=[
local function extractFastMonitor(): (boolean, string)
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/poll-fixture.spec.luau hunk 2",
		old = [=[
	t.assert(body ~= nil and #(body :: string) > 0, "cannot extract bash -c body from canonical command")
	t.assert(string.find(body :: string, "sleep 20", 1, true) ~= nil, "canonical poll body must sleep 20")
	return (string.gsub(body :: string, "sleep 20", "sleep 1", 1))
]=],
		new = [=[
	if body ~= nil and #(body :: string) > 0 then
		t.assert(string.find(body :: string, "sleep 20", 1, true) ~= nil, "canonical poll body must sleep 20")
		return true, (string.gsub(body :: string, "sleep 20", "sleep 1", 1))
	end
	t.assert(
		string.find(cmd :: string, "./zn run --time 7200 -- ./zn approve --wait --until", 1, true) ~= nil,
		"canonical command must be either bash -c poll loop or ./zn approve --wait"
	)
	return false, ""
end

local function runMonitor(
	isInline: boolean,
	pollBody: string,
	dir: string,
	timeLimit: string,
	deadline: string?,
	ids: { string }
): fixture.Result
	local argv: { string } = if isInline
		then { "run", "--time", timeLimit, "--", "bash", "-c", pollBody, "_" }
		else { "run", "--time", timeLimit, "--", "./zn", "approve", "--wait" }
	if deadline then
		if isInline then
			table.insert(argv, deadline)
		else
			table.insert(argv, "--until")
			table.insert(argv, deadline)
		end
	end
	for _, id in ids do
		table.insert(argv, id)
	end
	return fixture.exec(dir, "./zn", argv)
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/poll-fixture.spec.luau hunk 3",
		old = [=[
			local pollBody = extractFastPollBody()
]=],
		new = [=[
			local isInline, pollBody = extractFastMonitor()
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/poll-fixture.spec.luau hunk 4",
		old = [=[
				fixture.exec(f.main, "./zn", { "run", "--time", "10", "--", "bash", "-c", pollBody, "_" })
]=],
		new = [=[
				runMonitor(isInline, pollBody, f.main, "10", if isInline then nil else DEADLINE, {})
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/poll-fixture.spec.luau hunk 5",
		old = [=[
			local rNone = fixture.exec(
				f.main,
				"./zn",
				{ "run", "--time", "2", "--", "bash", "-c", pollBody, "_", DEADLINE, "c0010", "c0020" }
			)
]=],
		new = [=[
			local rNone = runMonitor(isInline, pollBody, f.main, "2", DEADLINE, { "c0010", "c0020" })
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/poll-fixture.spec.luau hunk 6",
		old = [=[
			local rPartial = fixture.exec(
				f.main,
				"./zn",
				{ "run", "--time", "4", "--", "bash", "-c", pollBody, "_", DEADLINE, "c0010", "c0020" }
			)
]=],
		new = [=[
			local rPartial = runMonitor(isInline, pollBody, f.main, "4", DEADLINE, { "c0010", "c0020" })
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/poll-fixture.spec.luau hunk 7",
		old = [=[
			local rAll = fixture.exec(
				f.main,
				"./zn",
				{ "run", "--time", "15", "--", "bash", "-c", pollBody, "_", DEADLINE, "c0010", "c0020" }
			)
]=],
		new = [=[
			local rAll = runMonitor(isInline, pollBody, f.main, "15", DEADLINE, { "c0010", "c0020" })
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/poll-fixture.spec.luau hunk 8",
		old = [=[
			local rWtUnapp = fixture.exec(
				wt,
				"./zn",
				{ "run", "--time", "2", "--", "bash", "-c", pollBody, "_", DEADLINE, "c0030" }
			)
]=],
		new = [=[
			local rWtUnapp = runMonitor(isInline, pollBody, wt, "2", DEADLINE, { "c0030" })
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0560/poll-fixture.spec.luau hunk 9",
		old = [=[
			local rWtApp = fixture.exec(
				wt,
				"./zn",
				{ "run", "--time", "15", "--", "bash", "-c", pollBody, "_", DEADLINE, "c0030" }
			)
]=],
		new = [=[
			local rWtApp = runMonitor(isInline, pollBody, wt, "15", DEADLINE, { "c0030" })
]=],
	},
}

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function replaceExactOnce(text: string, old: string, new: string, label: string): string
	local first, last = string.find(text, old, 1, true)
	t.assert(first ~= nil and last ~= nil, `{label}: anchor not found in base blob`)
	local second = string.find(text, old, (last :: number) + 1, true)
	t.assert(second == nil, `{label}: anchor matched more than once in base blob`)
	return string.sub(text, 1, (first :: number) - 1) .. new .. string.sub(text, (last :: number) + 1)
end

local function applyHunks(base: string, hunks: { Hunk }): string
	local cur = base
	for _, h in hunks do
		cur = replaceExactOnce(cur, h.old, h.new, h.label)
	end
	return cur
end

local function mergeBase(): string
	local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
	t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
	return trim(mb.stdout)
end

return t.spec("c0599 narrowed c0560 specs pinned", function(it)
	it(
		"c0560 docs, hook, and poll-fixture specs accept both inline bash and ./zn approve --wait under whole-file pins",
		function()
			local docsText = fs.readFile(`{TOP}/{DOCS_SPEC}`)
			local hookText = fs.readFile(`{TOP}/{HOOK_SPEC}`)
			local pollText = fs.readFile(`{TOP}/{POLL_SPEC}`)

			-- Permanent structural invariants (hold both before and after promotion, pre- and post-f0598)
			for _, needle in
				{
					"hasInline or hasWait",
					"./zn approve --wait",
					"60-second",
					"1 second",
					"ZN_DISPATCH=1",
					"WaitMsBeforeAsync",
				}
			do
				t.assert(has(docsText, needle), `c0560 docs missing: {needle}`)
			end
			for _, needle in
				{
					"./zn run --time 7200 -- ./zn approve --wait --until",
					"if isInline then",
					"while true; do git fetch -q origin",
				}
			do
				t.assert(has(hookText, needle), `c0560 hook missing: {needle}`)
			end
			for _, needle in
				{
					"local function runMonitor(",
					"./zn run --time 7200 -- ./zn approve --wait --until",
					"prep-third-item",
				}
			do
				t.assert(has(pollText, needle), `c0560 poll-fixture missing: {needle}`)
			end

			-- Mutant kills on @tests/lib/pin (both sequestered and promoted)
			local docsDigest = pin.digest(docsText)
			t.expect(pin.digest(pin.joined(docsText, "-- Canonical fenced bash poll command")) == docsDigest)
				.toBe(false)
			t.expect(pin.digest(pin.without(docsText, "hasInline or hasWait")) == docsDigest).toBe(false)

			local hookDigest = pin.digest(hookText)
			t.expect(
				pin.digest(
					pin.joined(hookText, "-- 4. Negative check: an unwrapped while-loop is refused on Bash")
				) == hookDigest
			).toBe(false)
			t.expect(pin.digest(pin.without(hookText, "t.expect(bare.code).toBe(2)")) == hookDigest)
				.toBe(false)

			local pollDigest = pin.digest(pollText)
			t.expect(
				pin.digest(pin.joined(pollText, "-- 1. Empty issue list fails closed with exit 2"))
					== pollDigest
			).toBe(false)
			t.expect(pin.digest(pin.without(pollText, "t.expect(rEmpty.code).toBe(2)")) == pollDigest)
				.toBe(false)

			-- Whole-file merge-base pins while sequestered
			if IS_SEQUESTERED then
				local baseSha = mergeBase()
				for _, entry in
					{
						{ path = DOCS_SPEC, text = docsText, hunks = DOCS_HUNKS },
						{ path = HOOK_SPEC, text = hookText, hunks = HOOK_HUNKS },
						{ path = POLL_SPEC, text = pollText, hunks = POLL_HUNKS },
					}
				do
					local show = process.exec("git", { "show", `{baseSha}:{entry.path}` }, { cwd = TOP })
					t.assert(show.ok, `git show {baseSha}:{entry.path} failed: {show.stderr}`)
					local want = applyHunks(show.stdout, entry.hunks)
					t.expect(pin.digest(entry.text)).toBe(pin.digest(want))
				end
			end
		end
	)
end)
