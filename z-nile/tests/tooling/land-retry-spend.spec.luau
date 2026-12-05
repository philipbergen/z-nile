--!strict
-- d0509: `zn land` restores planned spend.d files and unstages foldedPaths before `take(now)` on a lost-race retry,
-- then re-plans and re-writes them after `take(now)` succeeds so the retried push includes the automatic spend.d rows.
-- Fixture under .cache/d0509-land-retry-spend.
local costrow = require("@znile/engine/costrow")
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local ledger = require("@znile/engine/ledger")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local MODELS = [[
[dispatch]
stall_seconds = 120
tool_seconds = 240

[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 3
max_tokens = 5000
effort = "high"
fallbacks = []
]]

local function issueDoc(id: string, status: string, design: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id}`,
		`slug: {id}`,
		"raft: ",
		"depends_on: []",
		"emergent: false",
		`design: {design}`,
		"created: 2026-01-01",
		`status: {status}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Problem",
		"- one",
		"",
		"## Solution",
		"- two",
		"",
		"## Acceptance criteria",
		"- AC1: ok",
		"",
		"## Regression guard",
		"Overrides: none",
		"",
	}, "\n")
end

local function localRows(dir: string): { ledger.Row }
	return costrow.readMeasured(dir)
end

local function countRows(rows: { ledger.Row }, phase: string, prefix: string): number
	local n = 0
	for _, r in rows do
		if
			r.phase == phase
			and (
				prefix == ""
				or r.subject == prefix
				or string.sub(r.subject, 1, #prefix + 1) == prefix .. " "
			)
		then
			n += 1
		end
	end
	return n
end

local function znIn(
	h: fakecli.Harness,
	cwd: string,
	args: { string },
	extraEnv: { [string]: string }?
): fixture.Result
	local argv = { "scripts/tracker.sh" }
	for _, a in args do
		table.insert(argv, a)
	end
	local env: { [string]: string } = {
		FAKE_DIR = h.fakes,
		PATH = `{h.bin}:{process.env.PATH}`,
		ZN_AGENT_TOKEN_FILE = h.token,
		GH_TOKEN = "the-users-token",
		ZN_CLI = "claude",
	}
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	return fixture.exec(cwd, "bash", argv, { env = env })
end

local function addWorktree(h: fakecli.Harness, name: string): string
	local wt = `{h.f.main}/.worktree/{name}`
	fixture.git(h.f.main, { "fetch", "-q", "origin", "main" })
	fixture.git(h.f.main, { "worktree", "add", "-q", "-b", name, wt, "origin/main" })
	return fixture.physical(wt) :: string
end

return t.spec("d0509 land retry with staged spend.d rows", function(it)
	it("retries land after a lost push race when automatic spend.d rows are staged", function()
		local h = fakecli.new("d0509-land-retry-spend", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "new-a-b-c", "draft"),
		})
		local wt = addWorktree(h, "capture-retry")
		fs.writeFile(
			`{wt}/.trackers/pickman/issues/c0010/c0010.md`,
			issueDoc("c0010", "new-a-b-c", "draft") .. "\n- extra\n"
		)
		fixture.git(wt, { "add", "-A" })
		fixture.git(wt, { "commit", "-qm", "tracker: new c0010 demo" })

		local marker = `{h.f.base}/raced`
		local gate = `{h.f.base}/racing-gate`
		fs.writeFile(
			gate,
			`#!/bin/bash\n[ -e "{marker}" ] && exit 1\ntouch "{marker}"\ncd "{h.f.other}" || exit 1\n`
				.. "git pull -q origin main && echo raced > .trackers/pickman/raced.txt && git add -A && "
				.. "git commit -qm 'race' && git push -q origin HEAD:main\n"
		)
		process.exec("chmod", { "+x", gate })

		local r = znIn(h, wt, { "land" }, { PICKMAN_LAND_GATE = gate })
		t.expect(r.ok).toBe(true)
		t.expect(fs.isFile(marker)).toBe(true)
		fixture.git(h.f.main, { "pull", "-q", "origin", "main" })
		t.expect(countRows(localRows(`{h.f.main}/.trackers/pickman/issues/c0010`), "capture", "capture"))
			.toBe(1)
		t.expect(fixture.git(h.f.origin, { "show", "main:.trackers/pickman/raced.txt" })).toBe("raced")
	end)
end)
