--!strict
-- f0661 AC8 (sequestered): the commands resolve a level's list by the ticket, end to end, in a tracker fixture:
-- `./zn model` (an issue, an issue in a raft for a raft step, a raft, --risk with no ticket, a bare alias),
-- `./zn dispatch --dry-run`, an agy session filtered by its ticket's pick, and a grok session handed to dispatch.
-- Requires only @lune/* and @tests/lib/* (z-design rule); every command runs in the fixture under .cache.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/f0661-cli`

local ACTIVITIES = [[
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
]]

-- claude: heavy of three, light of two. agy: review.light of two. grok: heavy of two.
local MODELS = [[
[dispatch]
stall_seconds = 900
tool_seconds = 2400
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = ["claude-sonnet-5-5", "claude-haiku-5-5"]
heavy = ["claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"]
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.grok]
xlight = ["grok-4.7", "gemini-4-hydrogen"]
light = ["grok-4.7-high", "gemini-4-neon"]
heavy = ["claude-opus-5-5", "gemini-4-neon"]
ultra = ["claude-fable-5-2", "gemini-4-carbon"]
[clis.agy]
xlight = ["gemini-4-hydrogen-medium", "claude-sonnet-5-5-low", "gemini-4-hydrogen-medium"]
light = ["claude-sonnet-5-5-medium", "gemini-4-hydrogen-high"]
heavy = ["claude-opus-5-5-high", "gemini-4-neon-high"]
ultra = ["claude-opus-5-5-high", "gemini-4-carbon-high"]
[clis.agy.review]
light = ["claude-sonnet-5-5-medium", "gemini-4-neon-medium"]
heavy = ["claude-opus-5-5-high", "gemini-4-carbon-high"]
]] .. ACTIVITIES

local function doc(id: string, extra: string): string
	return `---\nid: {id}\ntype: feature\ntitle: {id}\nslug: {id}\n{extra}depends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-18\nstatus: new-quiet-copper-falcon\n---\n\n# {id}\n\n## Regression guard\nOverrides: none\n`
end

local f: trackerfix.Fixture

local CLEAN: { [string]: string } = {
	ZN_LIVE = "off",
	ANTIGRAVITY_AGENT = "",
	ANTIGRAVITY_CONVERSATION_ID = "",
	ANTIGRAVITY_APP_DATA_DIR = "",
	CLAUDECODE = "",
	CLAUDE_CODE_SESSION_ID = "",
	AI_AGENT = "",
	CURSOR_AGENT = "",
	GROK_SESSION_ID = "",
	KIMI_SESSION_ID = "",
	KIMI_CODE_SESSION_ID = "",
	ZN_CLI = "",
	ZN_DISPATCH = "",
	ZN_DISPATCH_DIR = "",
	ZN_DISPATCH_CLI = "",
}

local function zn(args: { string }, extra: { [string]: string }?): (boolean, string, string)
	local env: { [string]: string } =
		{ PATH = process.env.PATH or "/usr/bin:/bin", HOME = process.env.HOME or "" }
	for k, v in CLEAN do
		env[k] = v
	end
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	local r = process.exec(`{f.main}/zn`, args, { cwd = f.main, env = env })
	return r.ok, r.stdout, r.stderr
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function ends(text: string, tail: string): boolean
	local line = (string.gsub(text, "%s+$", ""))
	return string.sub(line, -#tail) == tail
end

local function agyOn(m: string): { [string]: string }
	local conv = "f0661-cli"
	local dir = `{BASE}/agy-{m}`
	local logs = `{dir}/brain/{conv}/.system_generated/logs`
	fs.writeDir(logs)
	fs.writeFile(
		`{logs}/transcript.jsonl`,
		`\{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-18T10:00:00Z","model":"{m}","input_tokens":10,"output_tokens":2,"cache_read_tokens":0}\n`
	)
	return { ANTIGRAVITY_APP_DATA_DIR = dir, ANTIGRAVITY_CONVERSATION_ID = conv }
end

local function grokOn(m: string): { [string]: string }
	local sid = "f0661-grok"
	local home = `{BASE}/home-{m}`
	fs.writeDir(`{home}/.grok/agent-host/sessions/{sid}`)
	fs.writeFile(`{home}/.grok/agent-host/sessions/{sid}/grok-session-model`, m .. "\n")
	return { HOME = home, GROK_SESSION_ID = sid }
end

return t.spec("f0661 AC8: the commands rotate a level's list by the ticket", function(it)
	it("sets up a fixture with a rotating table, two issues in raft R0020 and one in none", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		fs.writeDir(BASE)
		f = trackerfix.new("f0661-cli", {
			[".models.toml"] = MODELS,
			[".trackers/z-nile/issues/f0013/f0013.md"] = doc("f0013", "raft: R0020\n"),
			[".trackers/z-nile/issues/c0004/c0004.md"] = doc("c0004", "raft: R0020\n"),
			[".trackers/z-nile/issues/f0021/f0021.md"] = doc("f0021", "raft: \n"),
			-- a closer models file gives grok one model for f0031 alone
			[".trackers/z-nile/issues/f0031/f0031.md"] = doc("f0031", "raft: \n"),
			[".trackers/z-nile/issues/f0031/.models.toml"] = '[clis.grok]\nxlight = "gemini-4-neon"\nlight = "gemini-4-neon"\nheavy = "gemini-4-neon"\nultra = "gemini-4-neon"\n',
			[".trackers/z-nile/rafts/R0020/R0020.md"] = doc("R0020", "issues: [f0013, c0004]\n"),
		})
		fs.writeFile(`{f.main}/.f0661-seeded`, "seeded\n")
		fixture.git(f.main, { "add", ".f0661-seeded" })
		fixture.git(f.main, { "commit", "-q", "-m", "f0661: the seed reaches origin" })
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
		t.expect(fs.isFile(`{f.main}/.trackers/z-nile/rafts/R0020/R0020.md`)).toBe(true)
	end)

	it(
		"./zn model --for an issue picks entry 1 under strict preference order and prints the entry",
		function()
			-- c0801 override: strict preference order always picks entry 1 (claude-opus-5-5) regardless of ticket number
			local ok, out, err = zn({ "model", "design", "--for", "f0013", "--cli", "claude" })
			t.assert(ok, err)
			t.expect(has(out, " model=claude-opus-5-5 ")).toBe(true)
			t.expect(ends(out, " entry=1/3")).toBe(true)
			ok, out, err = zn({ "model", "design", "--for", "f0021", "--cli", "claude" })
			t.assert(ok, err)
			t.expect(has(out, " model=claude-opus-5-5 ")).toBe(true)
			t.expect(ends(out, " entry=1/3")).toBe(true)
			-- design-answer is the writer's: the same entry as design
			ok, out, err = zn({ "model", "design-answer", "--for", "f0021", "--cli", "claude" })
			t.assert(ok, err)
			t.expect(has(out, " model=claude-opus-5-5 ")).toBe(true)
		end
	)

	it("a raft step of an issue in a raft takes the raft's turn, its lowest member's number", function()
		-- code normal, light of two: R0020's turn is 4 (c0004), so (6 + 4) mod 2 = 0; f0013's own would be 1
		local ok, out, err = zn({ "model", "code", "--for", "f0013", "--cli", "claude" })
		t.assert(ok, err)
		t.expect(has(out, " model=claude-sonnet-5-5 ")).toBe(true)
		t.expect(ends(out, " entry=1/2")).toBe(true)
		ok, out, err = zn({ "model", "code", "--for", "R0020", "--cli", "claude" })
		t.assert(ok, err)
		t.expect(has(out, " model=claude-sonnet-5-5 ")).toBe(true)
		-- c0801 override: final-review normal on claude picks entry 1 (claude-opus-5-5) under strict preference order
		ok, out, err = zn({ "model", "final-review", "--for", "R0020", "--cli", "claude" })
		t.assert(ok, err)
		t.expect(has(out, " model=claude-opus-5-5 ")).toBe(true)
	end)

	it("no ticket and a bare alias both pick the first entry", function()
		-- c0801 override: strict preference order picks entry 1 with no ticket as well
		local ok, out, err = zn({ "model", "design", "--risk", "normal", "--cli", "claude" })
		t.assert(ok, err)
		t.expect(has(out, " model=claude-opus-5-5 ")).toBe(true)
		t.expect(ends(out, " entry=1/3")).toBe(true)
		ok, out, err = zn({ "model", "heavy", "--cli", "claude" })
		t.assert(ok, err)
		t.expect(has(out, " model=claude-opus-5-5 ")).toBe(true)
		t.expect(ends(out, " entry=1/3")).toBe(true)
		-- a one-model level prints no entry
		ok, out, err = zn({ "model", "ultra", "--cli", "claude" })
		t.assert(ok, err)
		t.expect(has(out, "entry=")).toBe(false)
	end)

	it("./zn dispatch --dry-run runs the step on entry 1", function()
		-- c0801 override: strict preference order picks claude-opus-5-5 for both f0021 and f0013
		local ok, out, err = zn({ "dispatch", "z-design", "f0021", "--dry-run", "--cli", "claude" })
		t.assert(ok, `{out}{err}`)
		t.expect(has(out .. err, "cli=claude runtime=")).toBe(true)
		t.expect(has(out .. err, " model=claude-opus-5-5 ")).toBe(true)
		ok, out, err = zn({ "dispatch", "z-design", "f0013", "--dry-run", "--cli", "claude" })
		t.assert(ok, `{out}{err}`)
		t.expect(has(out .. err, "cli=claude runtime=")).toBe(true)
		t.expect(has(out .. err, " model=claude-opus-5-5 ")).toBe(true)
	end)

	it("an agy session runs idea-challenge only on the entry its ticket picks", function()
		-- review.light of two: f0021 is (1 + 21) mod 2 = 0 (sonnet-medium)
		local ok, out, err = zn(
			{ "model", "idea-challenge", "--for", "f0021", "--cli", "agy" },
			agyOn("claude-sonnet-5-5-medium")
		)
		t.assert(ok, err)
		t.expect(has(out, " model=claude-sonnet-5-5-medium ")).toBe(true)
		t.expect(ends(out, " entry=1/2")).toBe(true)
		ok, out, err =
			zn({ "model", "idea-challenge", "--for", "f0021", "--cli", "agy" }, agyOn("gemini-4-neon-medium"))
		t.expect(ok).toBe(false)
		t.expect(has(err, "waiting for a worker with idea-challenge/normal")).toBe(true)
		-- the line names the ticket's pick, not turn 0's (which is the session's own model)
		t.expect(has(err, "agy running claude-sonnet-5-5-medium")).toBe(true)
		t.expect(has(err, "agy running gemini-4-neon-medium")).toBe(false)
		-- c0801 override: strict preference order picks entry 1 (sonnet-medium) for c0004 as well
		ok, out, err = zn(
			{ "model", "idea-challenge", "--for", "c0004", "--cli", "agy" },
			agyOn("claude-sonnet-5-5-medium")
		)
		t.assert(ok, err)
		t.expect(has(out, " model=claude-sonnet-5-5-medium ")).toBe(true)
	end)

	it("a grok session on another entry hands the step to ./zn dispatch --cli grok", function()
		-- c0801 override: strict preference order picks entry 1 (claude-opus-5-5) on grok heavy
		local ok, out, err =
			zn({ "model", "design", "--for", "f0021", "--cli", "grok" }, grokOn("gemini-4-neon"))
		t.assert(ok, err)
		t.expect(has(out, " model=claude-opus-5-5 ")).toBe(true)
		t.expect(ends(out, " session=gemini-4-neon run=dispatch")).toBe(true)
		t.expect(has(err, "zn dispatch z-design f0021 --cli grok")).toBe(true)
		ok, out, err = zn({ "model", "design", "--for", "f0021", "--cli", "grok" }, grokOn("claude-opus-5-5"))
		t.assert(ok, err)
		t.expect(has(out, "run=dispatch")).toBe(false)
		ok, out, err = zn({ "model", "--can", "--cli", "grok" }, grokOn("gemini-4-neon"))
		t.assert(ok, err)
		t.expect(has(out, "design/normal")).toBe(true)
		t.expect(has(out, "idea-challenge/normal")).toBe(true)
	end)
	it("the lifecycle guard holds a grok session to entry 1", function()
		local wt = `{f.main}/.worktree/f0661-guard`
		fixture.git(f.main, { "worktree", "add", "-q", "-b", "f0661-guard", wt, "HEAD" })
		local function zw(args: { string }, extra: { [string]: string }): (boolean, string, string)
			local env: { [string]: string } =
				{ PATH = process.env.PATH or "/usr/bin:/bin", HOME = process.env.HOME or "" }
			for k, v in CLEAN do
				env[k] = v
			end
			for k, v in extra do
				env[k] = v
			end
			local r = process.exec(`{wt}/zn`, args, { cwd = wt, env = env })
			return r.ok, r.stdout, r.stderr
		end
		-- c0801 override: design normal on grok heavy [opus, neon] picks entry 1 (claude-opus-5-5)
		local ok, out, err = zw({ "status", "f0021", "preparing" }, grokOn("gemini-4-neon"))
		t.expect(ok).toBe(false)
		t.expect(has(out .. err, "this grok session runs gemini-4-neon")).toBe(true)
		t.expect(has(out .. err, "claude-opus-5-5")).toBe(true)
		t.expect(has(out .. err, "zn dispatch z-design f0021 --cli grok")).toBe(true)
		-- two CLIs' session variables and no ZN_CLI: refused, never waved through
		local clash = grokOn("claude-opus-5-5")
		clash.CLAUDE_CODE_SESSION_ID = "f0661-claude"
		ok, out, err = zw({ "status", "f0021", "preparing" }, clash)
		t.expect(ok).toBe(false)
		t.expect(has(out .. err, "GROK_SESSION_ID")).toBe(true)
		-- grok with one model for f0031: the session file is still read, and a missing one is named as grok's
		local missing = grokOn("gemini-4-neon")
		missing.GROK_SESSION_ID = "f0661-none"
		ok, out, err = zw({ "status", "f0031", "preparing" }, missing)
		t.expect(ok).toBe(false)
		t.expect(has(out .. err, "grok session")).toBe(true)
		t.expect(has(out .. err, "ANTIGRAVITY")).toBe(false)
		-- on the pick the guard says nothing
		ok, out, err = zw({ "status", "f0021", "preparing" }, grokOn("claude-opus-5-5"))
		t.assert(ok, out .. err)
		t.expect(has(out .. err, "grok session runs")).toBe(false)
		t.expect(has(out .. err, "model guard")).toBe(false)
	end)
end)
