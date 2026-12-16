--!strict
-- f0612 AC2: Automatic ordered cross-CLI quota fallback in `zn idea`.
-- Requires only @lune/* and @tests/lib/* (z-design rule).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local MODELS = [[
[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 240

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[clis.grok]
light = { model = "grok-4.7", effort = "high" }

[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "gemini-4-neon" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 5000
all = "heavy"

[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
]]

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function count(text: string, needle: string): number
	local n, i = 0, 1
	while true do
		local a, b = string.find(text, needle, i, true)
		if not a then
			return n
		end
		n += 1
		i = (b :: number) + 1
	end
end

local function fakeIdeaScript(cli: string): string
	local catalog = if cli == "agy"
		then 'printf "gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\ngemini-4-neon-high\\tNH\\ngemini-4-carbon-high\\tCH\\ngemini-4-carbon-medium\\tCM\\n"'
		elseif cli == "grok" then 'printf "Available models:\\n  - grok-4.7\\n"'
		elseif
			cli == "agent"
		then 'printf "Available models\\n\\ngrok-4.7 - Grok\\ngemini-4-neon - Neon\\ngemini-4-carbon - Carbon\\n"'
		else "true"
	local okDraft = if cli == "claude"
		then [[printf '%s\n' '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":50,"output_tokens":10},"content":[{"type":"text","text":"## Problem\n- A broken path exists.\n\n## Solution\n- Fix the broken path.\n\n## Non-goals\n- Leave other paths alone."}]}}'
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"modelUsage":{"m":{"inputTokens":50,"outputTokens":10}}}']]
		elseif
			cli == "agy"
		then [[printf '%s\n' '{"event":"step_update","step_update":{"step_index":1,"state":"DONE","step_type":"agent_response","usage":{"input_tokens":50,"output_tokens":10,"total_tokens":60}}}'
printf '%s\n' '{"event":"result","result":{"status":"SUCCESS","response":"## Problem\n- A broken path exists.\n\n## Solution\n- Fix the broken path.\n\n## Non-goals\n- Leave other paths alone.","usage":{"input_tokens":50,"output_tokens":10,"total_tokens":60}}}']]
		else [[printf '## Problem\n- A broken path exists.\n\n## Solution\n- Fix the broken path.\n\n## Non-goals\n- Leave other paths alone.\n'
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"usage":{"inputTokens":50,"outputTokens":10}}']]
	local okChallenge = if cli == "claude"
		then [[printf '%s\n' '{"type":"assistant","message":{"id":"m2","usage":{"input_tokens":40,"output_tokens":8},"content":[{"type":"text","text":"## Findings\nnone\n\n## Verdict\napprove"}]}}'
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"modelUsage":{"m":{"inputTokens":40,"outputTokens":8}}}']]
		elseif
			cli == "agy"
		then [[printf '%s\n' '{"event":"step_update","step_update":{"step_index":1,"state":"DONE","step_type":"agent_response","usage":{"input_tokens":40,"output_tokens":8,"total_tokens":48}}}'
printf '%s\n' '{"event":"result","result":{"status":"SUCCESS","response":"## Findings\nnone\n\n## Verdict\napprove","usage":{"input_tokens":40,"output_tokens":8,"total_tokens":48}}}']]
		else [[printf '## Findings\nnone\n\n## Verdict\napprove\n'
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"usage":{"inputTokens":40,"outputTokens":8}}']]
	local quota = if cli == "claude"
		then [[echo '{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","rateLimitType":"five_hour","resetsAt":1}}'; sleep 20]]
		else [[echo "Error: rate limit exceeded (too many requests)" >&2; exit 1]]
	return table.concat({
		"#!/bin/sh",
		'if [ "$1" = "models" ]; then ' .. catalog .. "; exit 0; fi",
		"kind=draft",
		'case "$*" in *"Challenge this idea"*) kind=challenge ;; esac',
		"mode=ok",
		'[ -f "$IDEA_FAKE_DIR/' .. cli .. '" ] && mode=$(cat "$IDEA_FAKE_DIR/' .. cli .. '")',
		'[ -f "$IDEA_FAKE_DIR/' .. cli .. '.$kind" ] && mode=$(cat "$IDEA_FAKE_DIR/' .. cli .. '.$kind")',
		'echo "' .. cli .. ' kind=$kind mode=$mode" >> "$IDEA_FAKE_DIR/log"',
		'case "$mode" in',
		"ok)",
		'  if [ "$kind" = "challenge" ]; then',
		okChallenge,
		"  else",
		okDraft,
		"  fi ;;",
		"quota) " .. quota .. " ;;",
		'fail) echo "boom" >&2; exit 1 ;;',
		'badprose) echo "not a valid draft"; exit 0 ;;',
		"esac",
		"",
	}, "\n")
end

local function unchallengedStub(id: string, slug: string): string
	local stub = trackerfix.stub(id, slug, "new-quiet-copper-falcon")
	return (string.gsub(stub, "\nstatus:", "\nidea: unchallenged\nstatus:"))
end

type IdeaFix = { f: trackerfix.Fixture, wt: string, bin: string, fakes: string }
local shared: IdeaFix? = nil

local function setup(): IdeaFix
	if shared ~= nil then
		return shared
	end
	local f = trackerfix.new("f0612-idea-fallback", {
		[".models.toml"] = MODELS,
		[".trackers/pickman/issues/c0010/c0010.md"] = unchallengedStub("c0010", "idea-draft-fb"),
		[".trackers/pickman/issues/c0020/c0020.md"] = unchallengedStub("c0020", "idea-chal-fb"),
		[".trackers/pickman/issues/c0030/c0030.md"] = unchallengedStub("c0030", "idea-skip-miss"),
		[".trackers/pickman/issues/c0040/c0040.md"] = unchallengedStub("c0040", "idea-nonquota"),
	})
	local wt = `{f.main}/.worktree/capture-idea-fb`
	fixture.git(f.main, { "worktree", "add", "-q", "-b", "capture-idea-fb", wt, "origin/main" })
	local bin = `{f.base}/bin`
	local fakes = `{f.base}/fakes`
	fs.writeDir(bin)
	fs.writeDir(fakes)
	for _, cli in { "claude", "grok", "agent", "agy" } do
		fs.writeFile(`{bin}/{cli}`, fakeIdeaScript(cli))
		process.exec("chmod", { "+x", `{bin}/{cli}` })
	end
	shared = { f = f, wt = wt, bin = bin, fakes = fakes }
	return shared :: IdeaFix
end

local function clearFakes(ix: IdeaFix)
	for _, name in fs.readDir(ix.fakes) do
		fs.removeFile(`{ix.fakes}/{name}`)
	end
end

local function setMode(ix: IdeaFix, key: string, mode: string)
	fs.writeFile(`{ix.fakes}/{key}`, mode)
end

local function cleanPath(binDir: string): string
	local kept: { string } = { binDir }
	local raw = process.env.PATH or "/usr/bin:/bin"
	for _, dir in string.split(raw, ":") do
		if dir ~= "" and dir ~= binDir then
			local hasWorker = false
			for _, cli in { "claude", "grok", "agent", "kimi", "agy" } do
				if fs.isFile(`{dir}/{cli}`) then
					hasWorker = true
					break
				end
			end
			if not hasWorker then
				table.insert(kept, dir)
			end
		end
	end
	return table.concat(kept, ":")
end

local function runIdea(ix: IdeaFix, args: { string }): fixture.Result
	local env: { [string]: string } = {
		PATH = cleanPath(ix.bin),
		IDEA_FAKE_DIR = ix.fakes,
	}
	return fixture.exec(ix.wt, "./zn", args, { env = env })
end

local function readLog(ix: IdeaFix): string
	local p = `{ix.fakes}/log`
	return if fs.isFile(p) then fs.readFile(p) else ""
end

return t.spec("f0612 AC2: automatic ordered cross-CLI quota fallback in idea", function(it)
	it(
		"idea draft quota falls back in order to next CLI delivering xlight without downgrading to grok",
		function()
			local ix = setup()
			clearFakes(ix)
			setMode(ix, "agy.draft", "quota")
			setMode(ix, "agy.challenge", "ok")
			setMode(ix, "claude", "ok")
			setMode(ix, "grok", "ok")
			local r = runIdea(ix, { "idea", "c0010", "--text", "fix the broken path", "--cli", "agy" })
			t.assert(r.ok, `idea draft quota fallback failed:\nstdout:\n{r.stdout}\nstderr:\n{r.stderr}`)
			local l = readLog(ix)
			t.expect(count(l, "agy kind=draft mode=quota")).toBe(1)
			t.expect(count(l, "claude kind=draft mode=ok")).toBe(1)
			t.expect(count(l, "grok kind=draft")).toBe(0)
			local doc = fs.readFile(`{ix.wt}/.trackers/pickman/issues/c0010/c0010.md`)
			t.expect(has(doc, "idea: challenged")).toBe(true)
			t.expect(fs.isFile(`{ix.wt}/.trackers/pickman/issues/c0010/idea-review-001.md`)).toBe(true)
		end
	)

	it("idea-challenge quota falls back to next CLI delivering light preferring non-same-model", function()
		local ix = setup()
		clearFakes(ix)
		setMode(ix, "agy.draft", "ok")
		setMode(ix, "agy.challenge", "quota")
		setMode(ix, "claude.challenge", "ok")
		local r = runIdea(ix, { "idea", "c0020", "--text", "fix the broken path", "--cli", "agy" })
		t.assert(r.ok, `idea-challenge quota fallback failed:\nstdout:\n{r.stdout}\nstderr:\n{r.stderr}`)
		local l = readLog(ix)
		t.expect(count(l, "agy kind=draft mode=ok")).toBe(1)
		t.expect(count(l, "agy kind=challenge mode=quota")).toBe(1)
		t.expect(count(l, "claude kind=challenge mode=ok")).toBe(1)
		t.expect(fs.isFile(`{ix.wt}/.trackers/pickman/issues/c0020/idea-review-001.md`)).toBe(true)
	end)

	it("idea quota fallback skips uninstalled sibling CLI and records every attempt", function()
		local ix = setup()
		clearFakes(ix)
		setMode(ix, "claude.draft", "quota")
		setMode(ix, "agy.draft", "ok")
		setMode(ix, "claude.challenge", "ok")
		fs.move(`{ix.bin}/agent`, `{ix.bin}/agent.off`)
		local r = runIdea(ix, { "idea", "c0030", "--text", "fix the broken path", "--cli", "claude" })
		fs.move(`{ix.bin}/agent.off`, `{ix.bin}/agent`)
		t.assert(
			r.ok,
			`idea fallback skipping missing agent failed:\nstdout:\n{r.stdout}\nstderr:\n{r.stderr}`
		)
		local l = readLog(ix)
		t.expect(count(l, "claude kind=draft mode=quota")).toBe(1)
		t.expect(count(l, "agy kind=draft mode=ok")).toBe(1)
		t.expect(has(r.stdout, "idea: calls 3")).toBe(true)
	end)

	it("idea non-quota failures and quota exhaustion never fall back or corrupt ticket files", function()
		local ix = setup()
		local docPath = `{ix.wt}/.trackers/pickman/issues/c0040/c0040.md`
		local beforeDoc = fs.readFile(docPath)

		-- Non-quota failure (fail) never falls back
		clearFakes(ix)
		setMode(ix, "agy.draft", "fail")
		setMode(ix, "claude", "ok")
		local rFail = runIdea(ix, { "idea", "c0040", "--text", "fix it", "--cli", "agy" })
		t.expect(rFail.ok).toBe(false)
		t.expect(count(readLog(ix), "claude kind=")).toBe(0)
		t.expect(fs.readFile(docPath)).toBe(beforeDoc)
		t.expect(fs.isFile(`{ix.wt}/.trackers/pickman/issues/c0040/idea-review-001.md`)).toBe(false)

		-- Malformed prose never falls back
		clearFakes(ix)
		setMode(ix, "agy.draft", "badprose")
		setMode(ix, "claude", "ok")
		local rBad = runIdea(ix, { "idea", "c0040", "--text", "fix it", "--cli", "agy" })
		t.expect(rBad.ok).toBe(false)
		t.expect(count(readLog(ix), "claude kind=")).toBe(0)

		-- Quota exhaustion across all xlight deliverers fails cleanly and leaves ticket untouched
		clearFakes(ix)
		setMode(ix, "agy.draft", "quota")
		setMode(ix, "claude.draft", "quota")
		setMode(ix, "agent.draft", "quota")
		setMode(ix, "grok.draft", "ok")
		local rEx = runIdea(ix, { "idea", "c0040", "--text", "fix it", "--cli", "agy" })
		t.expect(rEx.ok).toBe(false)
		local lex = readLog(ix)
		t.expect(count(lex, "agy kind=draft mode=quota")).toBe(1)
		t.expect(count(lex, "claude kind=draft mode=quota")).toBe(1)
		t.expect(count(lex, "agent kind=draft mode=quota")).toBe(1)
		t.expect(count(lex, "grok kind=draft")).toBe(0)
		t.expect(fs.readFile(docPath)).toBe(beforeDoc)
	end)
end)
