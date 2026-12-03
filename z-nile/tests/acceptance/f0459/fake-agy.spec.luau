--!strict
-- f0459 AC4: the shared fake CLIs (@tests/lib/fakecli) fake `agy` too, so a dispatcher spec can start one without a real
-- binary. The fake prints the stream real agy prints (E1 of c0175, recorded from agy 1.5.7), the agy-cli adapter counts it,
-- and its quota and fail modes end as quota and failed. A dispatched agy step starts it on the activity's model, and no
-- session variable of the shell that started the dispatch reaches it (design-review-001 F6). Fixtures under
-- .cache/f0459-fakes and the harness's own. No real CLI starts.
local adapters = require("@znile/engine/adapters")
local fakecli = require("@tests/lib/fakecli")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local F: any = fakecli

-- agy's decided lineup and the design activity (normal is light: gemini-4-hydrogen-high)
local AGY = [[
[clis.agy]
xlight = { model = "gemini-3.8-flash-high" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-hydrogen-xhigh" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-high" }
heavy = { model = "gemini-4-argon-high" }
[activities.idea]
max_tokens = 300000
all = "heavy"
[activities.idea-challenge]
max_tokens = 300000
all = "ultra"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "light"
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
max_tokens = 2000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
]]

local here = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local base = `{here}/.cache/f0459-fakes`

-- Runs the fake agy in mode `mode` and feeds its stdout to the adapter.
local function run(mode: string?): (any, boolean, string)
	process.exec("mkdir", { "-p", `{base}/fakes` })
	local script = `{base}/agy`
	fs.writeFile(script, F.script("agy"))
	process.exec("chmod", { "+x", script })
	local modeFile = `{base}/fakes/agy`
	if fs.isFile(modeFile) then
		fs.removeFile(modeFile)
	end
	if mode then
		fs.writeFile(modeFile, mode)
	end
	local r = process.exec(
		"sh",
		{ script, "-p", "a prompt" },
		{ env = { FAKE_DIR = `{base}/fakes`, PATH = process.env.PATH :: string } }
	)
	local acc = adapters.newAcc()
	for line in string.gmatch(r.stdout, "[^\n]+") do
		adapters.get("agy-cli").feed(acc, line)
	end
	return acc, r.ok, r.stderr
end

return t.spec("f0459 the fake agy", function(it)
	it(
		"AC4: the fake agy prints a stream its adapter counts (input + output of the step, cache reads out) and names its conversation",
		function()
			local acc, ok = run(nil)
			t.expect(ok).toBe(true)
			t.expect(adapters.tokens(acc)).toBe(411)
			t.expect(acc.session).toBe("fake-conversation")
			t.expect((adapters.finish(acc, ok, "", "agy-cli"))).toBe("ok")
		end
	)

	it("AC4: its quota mode ends as quota and its fail mode ends as failed", function()
		local qa, qok, qerr = run("quota")
		t.expect(qok).toBe(false)
		t.expect((adapters.finish(qa, qok, qerr, "agy-cli"))).toBe("quota")
		local fa, fok, ferr = run("fail")
		t.expect(fok).toBe(false)
		t.expect((adapters.finish(fa, fok, ferr, "agy-cli"))).toBe("failed")
	end)

	it("AC4: its cap mode prints lines the adapter counts at 1001 each", function()
		local line = string.match(F.script("agy"), "cap%) .-; do (echo [^;]+); i=")
		t.expect(line ~= nil).toBe(true)
		local r = process.exec("sh", { "-c", `i=1; {line}` })
		local acc = adapters.newAcc()
		for l in string.gmatch(r.stdout, "[^\n]+") do
			adapters.get("agy-cli").feed(acc, l)
		end
		t.expect(adapters.tokens(acc)).toBe(1001)
	end)

	it(
		"AC4: the harness writes an executable fake agy, and a dispatched agy step starts it on the activity's model with no session variable of the shell that started it",
		function()
			local h = F.new("f0459-fakes-new", {
				[".models.toml"] = AGY,
				[".trackers/pickman/issues/c0010/c0010.md"] = trackerfix.stub(
					"c0010",
					"thing",
					"new-quiet-copper-falcon"
				),
			})
			t.expect(process.exec("test", { "-x", `{h.bin}/agy` }).ok).toBe(true)
			t.expect(fs.readFile(`{h.bin}/agy`)).toBe(F.script("agy"))
			-- design-review-001 F6: the dispatching agy session's conversation (and any other CLI's id) never reaches the step
			local r = F.zn(h, { "dispatch", "z-design", "c0010", "--cli", "agy" }, {
				ANTIGRAVITY_CONVERSATION_ID = "the-parent-conversation",
				CLAUDE_CODE_SESSION_ID = "the-parent-claude",
				KIMI_SESSION_ID = "the-parent-kimi",
				GROK_SESSION_ID = "the-parent-grok",
			})
			local log = F.log(h)
			t.expect(string.find(log, "agy step=z-design", 1, true) ~= nil).toBe(true)
			t.expect(string.find(log, "--model gemini-4-hydrogen-high", 1, true) ~= nil).toBe(true)
			t.expect(string.find(log, "--dangerously-skip-permissions", 1, true) ~= nil).toBe(true)
			t.expect(string.find(log, "sessions=///", 1, true) ~= nil).toBe(true)
			t.expect((string.find(log, "the-parent", 1, true))).toBe(nil)
			t.expect(string.find(r.stdout, "411 tokens", 1, true) ~= nil).toBe(true)
		end
	)
end)
