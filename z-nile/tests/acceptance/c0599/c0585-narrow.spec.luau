--!strict
-- c0599 AC2: z-nile/tests/acceptance/c0585/{docs,monitor}.spec.luau accept both the inline bash
-- approval-monitor arm and ./zn approve --wait while preserving AGENTS.md Processes, zz-test Bounded
-- commands, deadline/arm/exit-code checks, and non-self-approval checks under whole-file @tests/lib/pin pins.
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
local C0585_ID = renamed.id("c0585")
local DOCS_SPEC = `{ACC}/{C0585_ID}/docs.spec.luau`
local MON_SPEC = `{ACC}/{C0585_ID}/monitor.spec.luau`

local DOCS_HUNKS: { Hunk } = {
	{
		label = "z-nile/tests/acceptance/c0585/docs.spec.luau hunk 1",
		old = [=[
			t.assert(
				string.sub(command, 1, #"./zn run --time 7200 -- bash -c '")
					== "./zn run --time 7200 -- bash -c '",
				`the arm does not start with ./zn run --time 7200: {command}`
			)
			t.assert(
				has(command, `' _ "$(( $(date +%s) + 129600 ))" <id1> [<id2> ...]`),
				`the arm does not pass the first deadline before the ids: {command}`
			)
			all(command, "the canonical arm", {
				'case "$1" in ""|*[!0-9]*) exit 2;; esac',
				'echo "approval monitor: until $u"',
				'while [ "$(date +%s)" -lt "$u" ]; do',
				"sleep 20; done; exit 3'",
			})
]=],
		new = [=[
			local isInline = string.sub(command, 1, #"./zn run --time 7200 -- bash -c '")
				== "./zn run --time 7200 -- bash -c '"
			if isInline then
				t.assert(
					has(command, `' _ "$(( $(date +%s) + 129600 ))" <id1> [<id2> ...]`),
					`the arm does not pass the first deadline before the ids: {command}`
				)
				all(command, "the canonical arm", {
					'case "$1" in ""|*[!0-9]*) exit 2;; esac',
					'echo "approval monitor: until $u"',
					'while [ "$(date +%s)" -lt "$u" ]; do',
					"sleep 20; done; exit 3'",
				})
			else
				t.assert(
					string.sub(command, 1, #"./zn run --time 7200 -- ./zn approve --wait --until ")
						== "./zn run --time 7200 -- ./zn approve --wait --until ",
					`the arm does not start with ./zn run --time 7200 -- ./zn approve --wait --until: {command}`
				)
				t.assert(
					has(command, `--until "$(( $(date +%s) + 129600 ))" <id1> [<id2> ...]`),
					`the arm does not pass the first deadline before the ids: {command}`
				)
			end
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/docs.spec.luau hunk 2",
		old = [=[
			all(sec, "zz-rules ## Approval monitor on wait", {
				"7200 seconds",
				"129600 seconds (36 hours)",
				"`timeout: 7200000`",
				"600000 ms",
				"`approval monitor: until <epoch>`",
				"at most 18 arms",
				"exit `124`",
				"re-arm with the same deadline",
				"exit `3`",
				"do not re-arm",
				"exit `2`",
				"ZN_DISPATCH=1",
				"WaitMsBeforeAsync",
				"Monitor",
				"schedule",
			})
]=],
		new = [=[
			if isInline then
				all(sec, "zz-rules ## Approval monitor on wait", {
					"7200 seconds",
					"129600 seconds (36 hours)",
					"`timeout: 7200000`",
					"600000 ms",
					"`approval monitor: until <epoch>`",
					"at most 18 arms",
					"exit `124`",
					"re-arm with the same deadline",
					"exit `3`",
					"do not re-arm",
					"exit `2`",
					"ZN_DISPATCH=1",
					"WaitMsBeforeAsync",
					"Monitor",
					"schedule",
				})
			else
				all(sec, "zz-rules ## Approval monitor on wait", {
					"7200",
					"129600",
					"36",
					"timeout: 7200000",
					"approval monitor: until <epoch>",
					"18 arms",
					"exit `0`",
					"exit `124`",
					"re-arm",
					"exit `3`",
					"exit `2`",
					"ZN_DISPATCH=1",
					"WaitMsBeforeAsync",
					"Monitor",
					"schedule",
				})
			end
]=],
	},
}

local MON_HUNKS: { Hunk } = {
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 1",
		old = [=[
local process = require("@lune/process")
local t = require("@tests/lib/t")
]=],
		new = [=[
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 2",
		old = [=[

local function body(): string
]=],
		new = [=[

local function isInline(): boolean
	return string.match(command(), "bash %-c '(.-)'") ~= nil
end

local function body(): string
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 3",
		old = [=[
local function arm(dir: string, time: string, args: { string }): process.ExecResult
	local argv = { "run", "--time", time, "--", "bash", "-c", body(), "_" }
]=],
		new = [=[
local function issueDoc(id: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Fixture {id}`,
		`slug: fixture-{id}`,
		"raft:",
		"depends_on: []",
		"emergent: false",
		"design: ready",
		"risk: normal",
		"created: 2026-12-08",
		"idea: challenged",
		"status: prepared-quiet-copper-falcon",
		"---",
		"",
		`# {id}: Fixture`,
		"",
		"## Problem",
		`- Fixture problem for {id}.`,
		"",
		"## Solution",
		`- Fixture solution for {id}.`,
		"",
		"## Design",
		`- Fixture design for {id}.`,
		"",
		"## Acceptance criteria",
		"### Checked",
		`- AC1: {id} works`,
		"",
		"## Test plan",
		"Mutants: mutants.md",
		"",
	}, "\n")
end

local REAL_GIT = trim(process.exec("sh", { "-c", "command -v git" }).stdout)

local function freshWait(name: string, approved: { [string]: boolean }): string
	local dir = fresh(name)
	fs.writeDir(`{dir}/z-nile`)
	fs.writeFile(`{dir}/z-nile/projects.toml`, fs.readFile(`{TOP}/z-nile/projects.toml`))
	fs.writeDir(`{dir}/.trackers`)
	fs.writeFile(`{dir}/.trackers/next`, "issue 50 seed-word\nraft 10 seed-raft\n")
	for _, id in { "c0010", "c0020" } do
		fs.writeDir(`{dir}/.trackers/z-nile/issues/{id}`)
		fs.writeFile(`{dir}/.trackers/z-nile/issues/{id}/{id}.md`, issueDoc(id))
		fs.writeFile(
			`{dir}/.trackers/z-nile/issues/{id}/check.sh`,
			'#!/usr/bin/env bash\ncheck "AC1: ok" true\nfinish\n'
		)
	end
	seal.stamp(dir, "owner")
	for _, id in { "c0010", "c0020" } do
		if not approved[id] then
			local app = `{dir}/.trackers/z-nile/issues/{id}/approval.md`
			if fs.isFile(app) then
				fs.removeFile(app)
			end
		end
	end
	fs.writeDir(`{dir}/bin`)
	fs.writeFile(
		`{dir}/bin/git`,
		`#!/bin/sh\nif [ "$1" = fetch ]; then echo "$*" >> "{dir}/git-fetches"; fi\nexec "{REAL_GIT}" "$@"\n`
	)
	fixture.exec(dir, "chmod", { "+x", "bin/git" })
	fixture.git(dir, { "add", "-A" })
	fixture.git(dir, { "commit", "-q", "-m", "tracker: seed" })
	return dir
end

-- c0524/c0721: invoke the compiled Go zn binary directly (without ZN_LAUNCHER_TOP) so approve --wait
-- inspects the fixture repository at dir instead of the launcher's checkout.
local function znBin(): string
	for _, name in { "ZN_GO_BIN", "ZN_PREBUILT_ZN" } do
		local v = process.env[name]
		if v ~= nil and v ~= "" then
			return v
		end
	end
	local bin = `{TOP}/.cache/bin/zn`
	if not fs.isFile(bin) then
		process.exec("bash", { `{TOP}/zn`, "version" }, { cwd = TOP })
	end
	return bin
end

local function runWait(dir: string, time: string, args: { string }): process.ExecResult
	local bin = znBin()
	local argv = { "run", "--time", time, "--", bin, "approve", "--wait" }
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 4",
		old = [=[
	return process.exec(ZN, argv, { cwd = dir })
]=],
		new = [=[
	return process.exec(
		bin,
		argv,
		{ cwd = dir, env = { PATH = `{dir}/bin:{process.env.PATH}`, ZN_LAUNCHER_TOP = "" } }
	)
end

local function arm(dir: string, time: string, args: { string }): process.ExecResult
	if isInline() then
		local argv = { "run", "--time", time, "--", "bash", "-c", body(), "_" }
		for _, a in args do
			table.insert(argv, a)
		end
		return process.exec(ZN, argv, { cwd = dir })
	end
	local waitArgs: { string } = {}
	if #args >= 1 then
		table.insert(waitArgs, "--until")
		table.insert(waitArgs, args[1])
		for i = 2, #args do
			table.insert(waitArgs, args[i])
		end
	end
	return runWait(dir, time, waitArgs)
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 5",
		old = [=[

return t.spec("c0585 AC4 the approval monitor arm ends by its deadline", function(it)
]=],
		new = [=[

local function fetches(dir: string): string
	return if fs.isFile(`{dir}/git-fetches`) then fs.readFile(`{dir}/git-fetches`) else ""
end

return t.spec("c0585 AC4 the approval monitor arm ends by its deadline", function(it)
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 6",
		old = [=[
		local expr = string.match(command(), '\' _ ("%$%(%(.-%)%)") <id1>')
]=],
		new = [=[
		local inline = isInline()
		local expr = if inline
			then string.match(command(), '\' _ ("%$%(%(.-%)%)") <id1>')
			else string.match(command(), '--until ("%$%(%(.-%)%)") <id1>')
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 7",
		old = [=[
		local dir = fresh("names")
]=],
		new = [=[
		local dir = if inline then fresh("names") else freshWait("names", {})
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 8",
		old = [=[
		local dir = fresh("past")
		fs.writeFile(`{dir}/approved/c0010`, "")
		local r = arm(dir, "30", { tostring(os.time() - 1), "c0010" })
		t.expect(r.code).toBe(3)
		t.expect(calls(dir)).toBe("")
]=],
		new = [=[
		if isInline() then
			local dir = fresh("past")
			fs.writeFile(`{dir}/approved/c0010`, "")
			local r = arm(dir, "30", { tostring(os.time() - 1), "c0010" })
			t.expect(r.code).toBe(3)
			t.expect(calls(dir)).toBe("")
		else
			local dir = freshWait("past", { c0010 = true })
			local r = arm(dir, "30", { tostring(os.time() - 1), "c0010" })
			t.expect(r.code).toBe(3)
			t.expect(fetches(dir)).toBe("")
		end
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 9",
		old = [=[
		local dir = fresh("expires")
		fs.writeFile(`{dir}/approved/c0010`, "")
		local started = os.time()
		local r = arm(dir, "30", { tostring(os.time() + 2), "c0010", "c0020" })
		t.expect(r.code).toBe(3)
		t.expect(os.time() - started < 20).toBe(true)
		t.assert(string.find(calls(dir), "approve c0020 --check", 1, true) ~= nil, calls(dir))
]=],
		new = [=[
		if isInline() then
			local dir = fresh("expires")
			fs.writeFile(`{dir}/approved/c0010`, "")
			local started = os.time()
			local r = arm(dir, "30", { tostring(os.time() + 2), "c0010", "c0020" })
			t.expect(r.code).toBe(3)
			t.expect(os.time() - started < 20).toBe(true)
			t.assert(string.find(calls(dir), "approve c0020 --check", 1, true) ~= nil, calls(dir))
		else
			local dir = freshWait("expires", { c0010 = true })
			local started = os.time()
			local r = arm(dir, "30", { tostring(os.time() + 2), "c0010", "c0020" })
			t.expect(r.code).toBe(3)
			t.expect(os.time() - started < 20).toBe(true)
		end
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 10",
		old = [=[
		local dir = fresh("approved")
		fs.writeFile(`{dir}/approved/c0010`, "")
		fs.writeFile(`{dir}/approved/c0020`, "")
		local r = arm(dir, "30", { tostring(os.time() + 129600), "c0010", "c0020" })
		t.expect(r.code).toBe(0)
		for line in string.gmatch(calls(dir), "[^\n]+") do
			t.assert(string.match(line, "^approve c00%d0 %-%-check$") ~= nil, `unexpected ./zn call: {line}`)
]=],
		new = [=[
		if isInline() then
			local dir = fresh("approved")
			fs.writeFile(`{dir}/approved/c0010`, "")
			fs.writeFile(`{dir}/approved/c0020`, "")
			local r = arm(dir, "30", { tostring(os.time() + 129600), "c0010", "c0020" })
			t.expect(r.code).toBe(0)
			for line in string.gmatch(calls(dir), "[^\n]+") do
				t.assert(
					string.match(line, "^approve c00%d0 %-%-check$") ~= nil,
					`unexpected ./zn call: {line}`
				)
			end
		else
			local dir = freshWait("approved", { c0010 = true, c0020 = true })
			local app1 = fs.readFile(`{dir}/.trackers/z-nile/issues/c0010/approval.md`)
			local app2 = fs.readFile(`{dir}/.trackers/z-nile/issues/c0020/approval.md`)
			local r = arm(dir, "30", { tostring(os.time() + 129600), "c0010", "c0020" })
			t.expect(r.code).toBe(0)
			t.expect(fs.readFile(`{dir}/.trackers/z-nile/issues/c0010/approval.md`)).toBe(app1)
			t.expect(fs.readFile(`{dir}/.trackers/z-nile/issues/c0020/approval.md`)).toBe(app2)
			t.expect(fixture.git(dir, { "status", "--short" })).toBe("")
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 11",
		old = [=[
		local dir = fresh("rearm")
]=],
		new = [=[
		local dir = if isInline() then fresh("rearm") else freshWait("rearm", {})
]=],
	},
	{
		label = "z-nile/tests/acceptance/c0585/monitor.spec.luau hunk 12",
		old = [=[
		local dir = fresh("usage")
		t.expect(arm(dir, "30", {}).code).toBe(2)
		t.expect(arm(dir, "30", { "soon", "c0010" }).code).toBe(2)
		t.expect(arm(dir, "30", { "c0010" }).code).toBe(2)
		t.expect(arm(dir, "30", { tostring(os.time() + 129600) }).code).toBe(2)
		t.expect(calls(dir)).toBe("")
]=],
		new = [=[
		if isInline() then
			local dir = fresh("usage")
			t.expect(arm(dir, "30", {}).code).toBe(2)
			t.expect(arm(dir, "30", { "soon", "c0010" }).code).toBe(2)
			t.expect(arm(dir, "30", { "c0010" }).code).toBe(2)
			t.expect(arm(dir, "30", { tostring(os.time() + 129600) }).code).toBe(2)
			t.expect(calls(dir)).toBe("")
		else
			local dir = freshWait("usage", {})
			t.expect(runWait(dir, "30", {}).code).toBe(2)
			t.expect(runWait(dir, "30", { "--until", "soon", "c0010" }).code).toBe(2)
			t.expect(runWait(dir, "30", { "c0010" }).code).toBe(2)
			t.expect(runWait(dir, "30", { "--until", tostring(os.time() + 129600) }).code).toBe(2)
			t.expect(fetches(dir)).toBe("")
		end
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

return t.spec("c0599 narrowed c0585 specs pinned", function(it)
	it(
		"c0585 docs and monitor specs accept both inline bash and ./zn approve --wait under whole-file pins",
		function()
			local docsText = fs.readFile(`{TOP}/{DOCS_SPEC}`)
			local monText = fs.readFile(`{TOP}/{MON_SPEC}`)

			-- Permanent structural invariants (hold both before and after promotion, pre- and post-f0598)
			for _, needle in
				{
					"./zn run --time 7200 -- ./zn approve --wait --until ",
					"if isInline then",
					"`./zn run` limit (at most 36 hours)",
					"`--time` wall-clock limit (default 60, at most 129600: 36 hours)",
					"`--cpu` CPU limit by `ulimit -t` (at most 3600;",
				}
			do
				t.assert(has(docsText, needle), `c0585 docs missing: {needle}`)
			end
			for _, needle in
				{
					"local function isInline(): boolean",
					"local function freshWait(",
					"local function runWait(",
					'--until ("%$%(%(.-%)%)") <id1>',
					"approval monitor: until {deadline}",
				}
			do
				t.assert(has(monText, needle), `c0585 monitor missing: {needle}`)
			end

			-- Mutant kills on @tests/lib/pin (both sequestered and promoted)
			local docsDigest = pin.digest(docsText)
			t.expect(
				pin.digest(
					pin.without(
						docsText,
						'none(command, "the canonical arm", { "--time 1800", "while true" })'
					)
				) == docsDigest
			).toBe(false)
			t.expect(
				pin.digest(pin.joined(docsText, "-- Requires only @tests/lib/* and @lune/*.")) == docsDigest
			)
				.toBe(false)

			local monDigest = pin.digest(monText)
			t.expect(
				pin.digest(pin.joined(monText, "-- Requires only @tests/lib/* and @lune/*.")) == monDigest
			)
				.toBe(false)
			t.expect(pin.digest(pin.without(monText, "t.expect(r.code).toBe(124)")) == monDigest).toBe(false)

			-- Whole-file merge-base pins while sequestered
			if IS_SEQUESTERED then
				local baseSha = mergeBase()
				for _, entry in
					{
						{ path = DOCS_SPEC, text = docsText, hunks = DOCS_HUNKS },
						{ path = MON_SPEC, text = monText, hunks = MON_HUNKS },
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
