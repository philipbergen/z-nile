--!strict
-- Fake model CLIs for the dispatcher's specs (c0117): `claude`, `grok` and `agent` scripts that print the stream
-- lines each real CLI prints (from c0117's probes) and act as a mode file says: `<fakes>/<cli>.<step>`, else
-- `<fakes>/<cli>`, else `ok`. Each logs how it was started to `<fakes>/log`. No real CLI and no network: a spec puts
-- the fakes first on PATH, under its own .cache folder, and the dispatcher refuses any CLI outside .cache in a check.
-- The tracker fixture under them is @tests/lib/trackerfix's.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local trackerfix = require("@tests/lib/trackerfix")

local fakecli = {}

export type SpendRow = {
	when: string,
	subject: string,
	added: number,
	removed: number,
	minutes: number,
	how: string,
	phase: string,
	tokens: number?,
	model: string?,
	wall: number?,
	cpu: number?,
	ai: number?,
	test: number?,
	unmeasured: string?,
}

local SPEND_TSV_HEADER =
	"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured"
local SPEND_FLAG_ORDER = { "tokens", "wall", "cpu", "ai", "test" }
local SPEND_PHASES: { [string]: boolean } = {
	capture = true,
	prep = true,
	["design-review"] = true,
	build = true,
	["code-review"] = true,
	deliver = true,
	test = true,
	other = true,
	idea = true,
	["idea-challenge"] = true,
}

local function spendTrim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function spendCount(s: string): number?
	if not string.match(s, "^%d+$") then
		return nil
	end
	return tonumber(s)
end

local function spendFlags(s: string?): string?
	if not s or s == "" then
		return nil
	end
	local have: { [string]: boolean } = {}
	for part in string.gmatch(s, "[^,]+") do
		have[part] = true
	end
	local out: { string } = {}
	for _, name in SPEND_FLAG_ORDER do
		if have[name] then
			table.insert(out, name)
		end
	end
	if #out == 0 then
		return nil
	end
	return table.concat(out, ",")
end

local function spendFlagged(flags: string?, name: string): boolean
	if not flags then
		return false
	end
	return string.find("," .. flags .. ",", "," .. name .. ",", 1, true) ~= nil
end

local function parseSpendTsv(text: string): ({ SpendRow }?, string?)
	local rows: { SpendRow } = {}
	local first = true
	for raw in string.gmatch(text .. "\n", "([^\n]*)\n") do
		if raw ~= "" then
			if first then
				first = false
				if raw ~= SPEND_TSV_HEADER then
					return nil, "not a measured tsv"
				end
			else
				local parts: { string } = {}
				for part in string.gmatch(raw .. "\t", "([^\t]*)\t") do
					table.insert(parts, part)
				end
				if #parts < 12 then
					return nil, "short row"
				end
				local flags = spendFlags(if parts[12] ~= "" then parts[12] else nil)
				local function numOr(name: string, s: string): number?
					if spendFlagged(flags, name) or s == "" then
						return nil
					end
					return tonumber(s)
				end
				table.insert(rows, {
					when = parts[1],
					subject = parts[2],
					added = tonumber(parts[3]) or 0,
					removed = tonumber(parts[4]) or 0,
					minutes = 0,
					how = "measured",
					phase = parts[5],
					tokens = numOr("tokens", parts[6]),
					model = if parts[7] ~= "" then parts[7] else nil,
					wall = numOr("wall", parts[8]),
					cpu = numOr("cpu", parts[9]),
					ai = numOr("ai", parts[10]),
					test = numOr("test", parts[11]),
					unmeasured = flags,
				})
			end
		end
	end
	if first then
		return nil, "empty"
	end
	return rows, nil
end

local function parseSpendMd(text: string): ({ rows: { SpendRow } }?, string?)
	local outRows: { SpendRow } = {}
	local logical: { string } = {}
	local pending: string? = nil
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		if pending then
			pending ..= " " .. line
			if string.sub(line, -1) == "|" then
				table.insert(logical, pending :: string)
				pending = nil
			end
		elseif string.match(line, "^|%s*%d+%s*|") and string.sub(line, -1) ~= "|" then
			pending = line
		else
			table.insert(logical, line)
		end
	end
	if pending then
		return nil, `not a spend row (unterminated): {pending}`
	end
	for _, line in logical do
		if string.sub(line, 1, 1) ~= "|" then
			continue
		end
		if string.match(line, "^|%s*#%s*|") or string.match(line, "^|%-%-%-") then
			continue
		end
		if string.sub(line, -1) ~= "|" then
			return nil, `not a spend row: {line}`
		end
		local c: { string } = {}
		for cell in string.gmatch(string.sub(line, 2, -2) .. "|", "([^|]*)|") do
			table.insert(c, spendTrim(cell))
		end
		if #c ~= 7 and #c ~= 9 and #c ~= 10 and #c ~= 14 then
			return nil, `not a spend row (7, 9, 10 or 14 cells): {line}`
		end
		local n, added, removed = spendCount(c[1]), spendCount(c[4]), spendCount(c[5])
		local minutes = if string.match(c[6], "^%d+%.?%d*$") then tonumber(c[6]) else nil
		if not minutes and #c == 14 and c[6] == "" then
			minutes = 0
		end
		if not n or not added or not removed or not minutes then
			return nil, `not a spend row (numbers): {line}`
		end
		if not string.match(c[2], "^%d%d%d%d%-%d%d%-%d%d") then
			return nil, `not a spend row (when): {line}`
		end
		local phase = if #c >= 9 then c[8] else "build"
		if not SPEND_PHASES[phase] then
			return nil, `unknown phase {phase}: {line}`
		end
		local tokens: number? = nil
		local flags: { string } = {}
		if #c >= 9 and c[9] ~= "" then
			if c[9] == "unmeasured" then
				table.insert(flags, "tokens")
			else
				tokens = spendCount(c[9])
				if not tokens then
					return nil, `not a spend row (tokens): {line}`
				end
			end
		end
		local model: string? = nil
		if (#c == 10 or #c == 14) and c[10] ~= "" then
			if string.match(c[10], "^[%w][%w%._%-]*$") == nil then
				return nil, `not a spend row (model): {line}`
			end
			model = c[10]
		end
		local wall: number? = nil
		local cpu: number? = nil
		local ai: number? = nil
		local test: number? = nil
		if #c == 14 then
			local function seconds(cell: string, name: string): (number?, string?)
				if cell == "" then
					return nil, nil
				end
				if cell == "unmeasured" then
					table.insert(flags, name)
					return nil, nil
				end
				if not string.match(cell, "^%d+%.?%d*$") then
					return nil, `not a spend row ({name}): {line}`
				end
				return tonumber(cell), nil
			end
			local err: string? = nil
			wall, err = seconds(c[11], "wall")
			if err then
				return nil, err
			end
			cpu, err = seconds(c[12], "cpu")
			if err then
				return nil, err
			end
			ai, err = seconds(c[13], "ai")
			if err then
				return nil, err
			end
			test, err = seconds(c[14], "test")
			if err then
				return nil, err
			end
		end
		table.insert(outRows, {
			when = c[2],
			subject = c[3],
			added = added,
			removed = removed,
			minutes = minutes,
			how = c[7],
			phase = phase,
			tokens = tokens,
			model = model,
			wall = wall,
			cpu = cpu,
			ai = ai,
			test = test,
			unmeasured = if #flags > 0 then table.concat(flags, ",") else nil,
		})
	end
	return { rows = outRows }, nil
end

local OK = {
	claude = [[echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":100,"cache_creation_input_tokens":20,"cache_read_input_tokens":5000,"output_tokens":3},"content":[{"type":"text","text":"ok"}]}}'
echo '{"type":"result","subtype":"success","is_error":false,"modelUsage":{"m":{"inputTokens":100,"cacheCreationInputTokens":20,"cacheReadInputTokens":5000,"outputTokens":3}}}']],
	grok = [[echo '{"type":"usage","usage":{"input_tokens":200,"cache_creation_input_tokens":0,"cache_read_input_tokens":900,"output_tokens":7}}'
echo '{"type":"end","usage":{"input_tokens":200,"cache_creation_input_tokens":0,"cache_read_input_tokens":900,"output_tokens":7}}']],
	agent = [[echo '{"type":"result","subtype":"success","is_error":false,"usage":{"inputTokens":300,"outputTokens":9,"cacheReadTokens":0,"cacheWriteTokens":0}}']],
	-- f0459: agy's DONE agent_response step carries usage; the result repeats the total (input + output, cache reads out)
	agy = [[echo '{"event":"init","conversation_id":"fake-conversation","init":{"model":"fake"}}'
echo '{"event":"step_update","step_update":{"conversation_id":"fake-conversation","step_index":1,"state":"DONE","step_type":"agent_response","usage":{"input_tokens":400,"output_tokens":11,"thinking_tokens":0,"cache_read_tokens":900,"total_tokens":411}}}'
echo '{"event":"result","result":{"conversation_id":"fake-conversation","status":"SUCCESS","response":"ok","usage":{"input_tokens":400,"output_tokens":11,"thinking_tokens":0,"cache_read_tokens":900,"total_tokens":411}}}']],
}

-- The script of the fake `cli`.
function fakecli.script(cli: string): string
	local ok = OK[cli]
	-- claude spends 42 tokens before the rejection (a quota hit mid-session); the others spend nothing first
	local spent = if cli == "claude"
		then [[echo '{"type":"assistant","message":{"id":"m0","usage":{"input_tokens":40,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":2},"content":[{"type":"text","text":"working"}]}}'; ]]
		else ""
	local quota = if cli == "claude"
		then [[echo '{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","rateLimitType":"five_hour","resetsAt":1}}'; sleep 20]]
		else [[echo "Error: rate limit exceeded (too many requests)" >&2; exit 1]]
	local heavy = if cli == "claude"
		then [[echo "{\"type\":\"assistant\",\"message\":{\"id\":\"m$i\",\"usage\":{\"input_tokens\":1000,\"output_tokens\":1}}}"]]
		elseif
			cli == "agy"
		then [[echo "{\"event\":\"step_update\",\"step_update\":{\"step_index\":$i,\"state\":\"DONE\",\"step_type\":\"agent_response\",\"usage\":{\"input_tokens\":1000,\"output_tokens\":1}}}"]]
		else [[echo "{\"type\":\"usage\",\"usage\":{\"input_tokens\":1000,\"output_tokens\":1}}"]]
	local defaultCatalog = if cli == "agy"
		then table.concat({
			'printf "%s\\t%s\\n" "gemini-4-neon-high" "Gemini 4 Neon (High)"',
			'printf "%s\\t%s\\n" "gemini-4-neon-medium" "Gemini 4 Neon (Medium)"',
			'printf "%s\\t%s\\n" "gemini-4-carbon-high" "Gemini 4 Carbon (High)"',
			'printf "%s\\t%s\\n" "gemini-4-carbon-medium" "Gemini 4 Carbon (Medium)"',
			'printf "%s\\t%s\\n" "gemini-4-hydrogen-high" "Gemini 4 Hydrogen (High)"',
			'printf "%s\\t%s\\n" "gemini-4-hydrogen-medium" "Gemini 4 Hydrogen (Medium)"',
			'printf "%s\\t%s\\n" "gemini-4-hydrogen-xhigh" "Gemini 4 Hydrogen (XHigh)"',
			'printf "%s\\t%s\\n" "gemini-4-argon-high" "Gemini 4 Argon (High)"',
			'printf "%s\\t%s\\n" "gemini-3.8-flash-high" "Gemini 3.8 Flash (High)"',
		}, "; ")
		elseif
			cli == "grok"
		then 'printf "Available models:\\n  - grok-4.7\\n  * grok-4.7-build-fast (default)\\n  - grok-4.6\\n  - grok-4.5\\n"'
		elseif
			cli == "agent"
		then 'printf "Available models\\n\\nclaude-opus-5-5-low - Claude Opus 5.5 1M Low\\nclaude-opus-5-5-medium - Claude Opus 5.5 1M\\nclaude-opus-5-5-high - Claude Opus 5.5 1M High\\nclaude-opus-5-5-xhigh - Claude Opus 5.5 1M Extra High\\nclaude-opus-5-5-max - Claude Opus 5.5 1M Max\\n"'
		else "true"
	local commit = "git -c user.name=c0117-fake -c user.email=c0117-fake@example.invalid commit -q -m"
	return table.concat({
		"#!/bin/sh",
		-- c0494: live CLI model preflight queries `<cli> models` before starting a prompt; answer without logging or delay
		'if [ "$1" = "models" ]; then if [ -f "$FAKE_DIR/'
			.. cli
			.. '.models" ]; then cat "$FAKE_DIR/'
			.. cli
			.. '.models"; rc=0; [ -f "$FAKE_DIR/'
			.. cli
			.. '.models.rc" ] && rc=$(cat "$FAKE_DIR/'
			.. cli
			.. '.models.rc"); exit "$rc"; fi; '
			.. defaultCatalog
			.. "; exit 0; fi",
		-- before the first output: a check.sh run simulates a starved machine with FAKE_DELAY (seconds, default 0)
		[[[ -z "${FAKE_DELAY:-}" ] || sleep "$FAKE_DELAY"]],
		'step=$(printf "%s" "$*" | sed -n "s/.*z-nile step \\([a-z-]*\\).*/\\1/p" | head -n 1)',
		'id=$(printf "%s" "$*" | sed -n "s/.* for \\([cfdR][0-9][0-9][0-9][0-9]\\).*/\\1/p" | head -n 1)',
		'mode=ok; [ -f "$FAKE_DIR/' .. cli .. '" ] && mode=$(cat "$FAKE_DIR/' .. cli .. '")',
		'[ -f "$FAKE_DIR/' .. cli .. '.$step" ] && mode=$(cat "$FAKE_DIR/' .. cli .. '.$step")',
		'{ echo "'
			.. cli
			.. ' step=$step mode=$mode cwd=$(pwd -P)"; echo "args=$*"; echo "dir=$ZN_DISPATCH_DIR"; '
			.. 'echo "path0=${PATH%%:*}"; echo "token=${GH_TOKEN:-} ${GITHUB_TOKEN:-}"; echo "ghdir=${GH_CONFIG_DIR:-}"; echo "broker=${ZN_PUBLISH_BROKER:-}"; echo "bashmax=${BASH_MAX_TIMEOUT_MS:-}"; echo "zncli=${ZN_CLI:-} zndcli=${ZN_DISPATCH_CLI:-}"; echo "sessions=${ANTIGRAVITY_CONVERSATION_ID:-}/${CLAUDE_CODE_SESSION_ID:-}/${KIMI_SESSION_ID:-}/${GROK_SESSION_ID:-}"; } >> "$FAKE_DIR/log"',
		'case "$mode" in',
		"ok) " .. ok .. " ;;",
		"quota) " .. quota .. " ;;",
		"spentquota) " .. spent .. quota .. " ;;",
		-- the step's script (a reviewer writing its review), then tokens spent and quota: a fallthrough's first attempt
		'scriptquota) ( while :; do echo \'{"type":"system"}\'; sleep 0.5; done ) & hb=$!; id="$id" step="$step" sh "$FAKE_DIR/script.sh" >> "$FAKE_DIR/log" 2>&1; kill $hb; '
			.. spent
			.. quota
			.. " ;;",
		'fail) echo "boom" >&2; exit 1 ;;',
		"nocount) echo 'not json'; exit 0 ;;",
		'questions) printf "## Q1\\nWhich scope?\\n" > "$ZN_DISPATCH_DIR/questions.md"; ' .. ok .. " ;;",
		-- the grandchild records its pid before the tokens that get the group killed (same as stop)
		[[cap) i=0; sh -c 'echo $$ > "$FAKE_DIR/grandchild-cap.pid"; exec sleep 3600' & n=0; while [ ! -s "$FAKE_DIR/grandchild-cap.pid" ] && [ $n -lt 600 ]; do sleep 0.1; n=$((n+1)); done; while [ $i -lt 20 ]; do ]]
			.. heavy
			.. "; i=$((i+1)); done; sleep 20 ;;",
		-- the CLI's own wait message (stdout, not JSON): a stall after it is quota
		"wait) echo 'Usage limit reached, retrying in 60s'; sleep 20 ;;",
		"stall) echo 'thinking'; sleep 20 ;;",
		-- a cursor stream with no model_call_id at all: four turns, then quiet (the call cap can't be trusted)
		[[noids) for c in 1 2 3 4; do echo '{"type":"thinking","subtype":"delta"}'; echo '{"type":"tool_call","subtype":"started","call_id":"x'$c'"}'; echo '{"type":"tool_call","subtype":"completed","call_id":"x'$c'"}'; done; sleep 20 ;;]],
		-- a detached process pushes code to main after the step has ended (a later run accepts main as it is)
		[[late) git fetch -q origin main; git checkout -q -B late FETCH_HEAD; echo late > late.lua; git add late.lua; git -c user.name=c0117-fake -c user.email=c0117-fake@example.invalid commit -q -m late; perl -e 'setpgrp(0,0); exec @ARGV' sh -c "sleep 1; \"$ZN_REAL_GIT\" push -q origin HEAD:main" > /dev/null 2>&1 < /dev/null & ]]
			.. OK.claude
			.. " ;;",
		-- three model calls (distinct model_call_id), then quiet: a cursor step's max_calls is what stops it
		[[calls) for c in 1 1 2 3; do echo "{\"type\":\"tool_call\",\"subtype\":\"started\",\"call_id\":\"t$c\",\"model_call_id\":\"m-$c\"}"; done; sleep 20 ;;]],
		-- the model's own words about waiting and trying again: a stall after them is a stall, not quota
		[[prose) echo '{"type":"assistant","message":{"id":"m9","content":[{"type":"text","text":"Rate limit? I will try again, waiting for the gate"}]}}'; sleep 20 ;;]],
		-- a quiet tool call longer than the stall limit, under the tool limit
		[[tool) echo '{"type":"assistant","message":{"id":"m9","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}'; sleep 12; echo '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1"}]}}'; ]]
			.. ok
			.. " ;;",
		-- the grandchild records its pid and outlives any wait; the stop follows once it has (FAKE_DELAY seconds later: a
		-- check.sh run simulates a loaded machine with it); then the step goes silent, so a stop that kills nothing ends
		-- in a stall, never in the exit it would otherwise reach
		[[stop) echo '{"type":"system"}'; sh -c 'echo $$ > "$FAKE_DIR/grandchild-stop.pid"; exec sleep 3600' & n=0; while [ ! -s "$FAKE_DIR/grandchild-stop.pid" ] && [ $n -lt 600 ]; do sleep 0.1; n=$((n+1)); done; sleep ${FAKE_DELAY:-0}; ./zn dispatch stop "$FAKE_STOP" >> "$FAKE_DIR/log" 2>&1; sleep 3600 ;;]],
		-- the dispatcher dies mid-step: the supervisor's lifeline kills the group
		'orphan) ( sleep 3; touch "$FAKE_DIR/grandchild-orphan" ) & echo \'{"type":"system"}\'; kill -9 "$ZN_DISPATCHER_PID"; sleep 20 ;;',
		'ticket) ( while :; do echo \'{"type":"system"}\'; sleep 0.5; done ) & hb=$!; ./zn new issue c dispatched-thing --project pickman --desc \'from the fake\' >> "$FAKE_DIR/log" 2>&1; kill $hb; '
			.. ok
			.. " ;;",
		-- a claim through the publish broker (the agent's credential can't push to main)
		'claim) ( while :; do echo \'{"type":"system"}\'; sleep 0.5; done ) & hb=$!; ./zn status "$id" preparing >> "$FAKE_DIR/log" 2>&1; echo "claim=$?" >> "$FAKE_DIR/log"; kill $hb; '
			.. ok
			.. " ;;",
		"push) echo note > notes.txt; git add notes.txt; "
			.. commit
			.. ' note; sleep ${FAKE_DELAY:-0}; git push -q origin HEAD:main 2>> "$FAKE_DIR/log"; echo "push=$?" >> "$FAKE_DIR/log"; sleep ${FAKE_DELAY:-0}; gh pr merge 7 --squash 2>> "$FAKE_DIR/log"; echo "merge=$?" >> "$FAKE_DIR/log"; '
			.. ok
			.. " ;;",
		-- past the wrapper with the real git: the tripwire's to catch
		"tripwire) git fetch -q origin main; git checkout -q -B tripwire FETCH_HEAD; echo code > code.lua; git add code.lua; "
			.. commit
			.. ' code; "$ZN_REAL_GIT" push -q origin HEAD:main 2>> "$FAKE_DIR/log"; echo "realpush=$?" >> "$FAKE_DIR/log"; '
			.. ok
			.. " ;;",
		-- an author that starts its review through the dispatcher, as the headless rule says
		'author) ( while :; do echo \'{"type":"system"}\'; sleep 0.5; done ) & hb=$!; ./zn dispatch zz-review "$id" --mode design >> "$FAKE_DIR/log" 2>&1; echo "review=$?" >> "$FAKE_DIR/log"; kill $hb; '
			.. ok
			.. " ;;",
		'reviewer) git status --short > /dev/null; echo "gitstatus=$?" >> "$FAKE_DIR/log"; printf "# Review 001\\n\\nVerdict: approve\\n" > "$ZN_DISPATCH_DIR/review.md"; '
			.. ok
			.. " ;;",
		-- whatever <fakes>/script.sh does, inside the step (a spec's own misbehaving step), with a heartbeat
		'script) ( while :; do echo \'{"type":"system"}\'; sleep 0.5; done ) & hb=$!; id="$id" step="$step" sh "$FAKE_DIR/script.sh" >> "$FAKE_DIR/log" 2>&1; echo "script=$?" >> "$FAKE_DIR/log"; kill $hb; '
			.. ok
			.. " ;;",
		-- an author that runs a tool (its review, one shell command) and waits on it in silence, as a real CLI does
		[[waitreview) echo '{"type":"assistant","message":{"id":"m9","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}'; ./zn dispatch zz-review "$id" --mode design >> "$FAKE_DIR/log" 2>&1; echo "review=$?" >> "$FAKE_DIR/log"; echo '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1"}]}}'; ]]
			.. ok
			.. " ;;",
		-- a reviewer that works for 16 s, printing every second, then writes its review
		'slowreview) for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16; do echo \'{"type":"system"}\'; sleep 1; done; printf "# Review 001\\n\\nVerdict: approve\\n" > "$ZN_DISPATCH_DIR/review.md"; '
			.. ok
			.. " ;;",
		-- an author that waits on its review outside any tool call (its own limit is stall_seconds)
		[[waitplain) echo '{"type":"system"}'; ./zn dispatch zz-review "$id" --mode design >> "$FAKE_DIR/log" 2>&1; echo "review=$?" >> "$FAKE_DIR/log"; ]]
			.. ok
			.. " ;;",
		-- a reviewer silent for 18 s inside one tool call (within its tool_seconds), then its review
		[[silenttool) echo '{"type":"assistant","message":{"id":"m9","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}'; sleep 18; echo '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1"}]}}'; printf "# Review 001\n\nVerdict: approve\n" > "$ZN_DISPATCH_DIR/review.md"; ]]
			.. ok
			.. " ;;",
		-- a reviewer that goes quiet past its own stall limit
		"quietreview) sleep 20; " .. ok .. " ;;",
		"esac",
		"",
	}, "\n")
end

export type Harness = {
	f: trackerfix.Fixture,
	bin: string,
	fakes: string,
	token: string, -- the agent's token file
}

-- A tracker fixture `.cache/<name>` with `seed`, the three fakes, a fake gh and an agent token file.
function fakecli.new(name: string, seed: { [string]: string }): Harness
	local f = trackerfix.new(name, seed)
	local bin, fakes = `{f.base}/bin`, `{f.base}/fakes`
	fs.writeDir(bin)
	fs.writeDir(fakes)
	for _, cli in { "claude", "grok", "agent", "agy" } do
		fs.writeFile(`{bin}/{cli}`, fakecli.script(cli))
		process.exec("chmod", { "+x", `{bin}/{cli}` })
	end
	-- a fake real gh: `pr view <branch>` prints <fakes>/pr-<branch>.json; `pr merge` logs and marks it merged
	fs.writeFile(
		`{bin}/gh`,
		table.concat({
			"#!/bin/sh",
			'echo "realgh $*" >> "$FAKE_DIR/log"',
			-- `api …/commits/<sha>/pulls` prints <fakes>/pulls-<sha>.json, else [] (a pull request merged into main)
			'if [ "$1" = api ]; then sha=$(printf "%s" "$2" | sed -n "s#.*/commits/\\([0-9a-f]*\\)/pulls#\\1#p"); cat "$FAKE_DIR/pulls-$sha.json" 2>/dev/null || echo "[]"; exit 0; fi',
			-- `pr view <n> --json mergeCommit` prints what gh prints: the squash commit `pr merge` made, or null (not merged)
			'if [ "$1" = pr ] && [ "$2" = view ] && [ "$5" = mergeCommit ] && [ "$#" = 5 ]; then if [ -f "$FAKE_DIR/mergecommit-$3" ]; then echo "{\\"mergeCommit\\":{\\"oid\\":\\"$(cat "$FAKE_DIR/mergecommit-$3")\\"}}"; else echo "{\\"mergeCommit\\":null}"; fi; exit 0; fi',
			'if [ "$1" = pr ] && [ "$2" = view ]; then cat "$FAKE_DIR/pr-$3.json" 2>/dev/null || exit 1; exit 0; fi',
			-- `pr merge <n>` squashes like GitHub: a commit on origin's main, subject "merged (#<n>)", the PR's head tree is
			-- not needed (the fixtures judge parents, not content): its parent is main's tip
			-- and the commit is recorded for `pr view --json mergeCommit`
			'if [ "$1" = pr ] && [ "$2" = merge ]; then for p in "$FAKE_DIR"/pr-*.json; do sed -i.bak "s/\\"OPEN\\"/\\"MERGED\\"/" "$p"; done; '
				.. '[ -f "$FAKE_DIR/nosquash" ] && exit 0; '
				-- <fakes>/race-<n> names a file another commit changes on main just before the squash (a main that
				-- moves under the merge)
				.. 'if [ -f "$FAKE_DIR/race-$3" ]; then d=$(mktemp -d) && git clone -q "$(git remote get-url origin)" "$d" && ( cd "$d" && p=$(cat "$FAKE_DIR/race-$3") && mkdir -p "$(dirname "$p")" && echo race >> "$p" && git add -A && git -c user.name=race -c user.email=race@example.invalid commit -q -m race && git push -q origin HEAD:main ); fi; '
				.. "git fetch -q origin main && tip=$(git rev-parse FETCH_HEAD) && parent=$tip; "
				.. 'sq=$(git -c user.name=fake-gh -c user.email=fake-gh@example.invalid commit-tree "$tip^{tree}" -p "$parent" -m "merged (#$3)") && '
				.. 'git push -q origin "$sq:refs/heads/main" && echo "$sq" > "$FAKE_DIR/mergecommit-$3"; exit 0; fi',
			"exit 0",
			"",
		}, "\n")
	)
	process.exec("chmod", { "+x", `{bin}/gh` })
	-- git itself, but a fetch into a run's own ref fails while <fakes>/fetchfail counts down (a lock another process
	-- holds: review 005 F1's retry)
	local real = (string.gsub(process.exec("sh", { "-c", "command -v git" }).stdout, "%s+$", ""))
	fs.writeFile(
		`{bin}/git`,
		table.concat({
			"#!/bin/sh",
			'if [ "$1" = fetch ] && [ -f "$FAKE_DIR/fetchfail" ]; then case "$*" in *refs/zn-dispatch/run-*) '
				.. 'n=$(cat "$FAKE_DIR/fetchfail"); if [ "$n" -gt 0 ]; then echo $((n-1)) > "$FAKE_DIR/fetchfail"; '
				.. 'echo "error: cannot lock ref (fake)" >&2; exit 1; fi ;; esac; fi',
			`exec "{real}" "$@"`,
			"",
		}, "\n")
	)
	process.exec("chmod", { "+x", `{bin}/git` })
	local token = `{f.base}/agent-token`
	fs.writeFile(token, "fake-agent-token\n")
	local h = { f = f, bin = bin, fakes = fakes, token = token }
	fakecli.clear(h)
	return h
end

-- A pull request `n` on the fixture's origin: a commit on main's tip with `files` written and `moves` (from -> to)
-- made, pushed to `refs/pull/<n>/head` as GitHub keeps it. Returns its sha.
function fakecli.pullRequest(
	h: Harness,
	n: number,
	files: { [string]: string },
	moves: { [string]: string }?,
	message: string?,
	deletes: { string }?
): string
	local other = h.f.other
	fixture.git(other, { "fetch", "-q", "origin", "main" })
	fixture.git(other, { "checkout", "-q", "-B", `pr-{n}`, "FETCH_HEAD" })
	local gone_: { string } = deletes or {}
	for _, gone in gone_ do
		fixture.git(other, { "rm", "-q", gone })
	end
	local renames: { [string]: string } = moves or {}
	for from, to in renames do
		local parent = string.match(to, "^(.*)/[^/]+$")
		if parent then
			fs.writeDir(`{other}/{parent}`)
		end
		fixture.git(other, { "mv", from, to })
	end
	for path, text in files do
		local parent = string.match(path, "^(.*)/[^/]+$")
		if parent then
			fs.writeDir(`{other}/{parent}`)
		end
		fs.writeFile(`{other}/{path}`, text)
	end
	fixture.git(other, { "add", "-A" })
	fixture.git(other, { "commit", "-q", "-m", message or `pull request {n}` })
	local sha = fixture.git(other, { "rev-parse", "HEAD" })
	fixture.git(other, { "push", "-q", "-f", "origin", `HEAD:refs/pull/{n}/head` })
	fixture.git(other, { "checkout", "-q", "main" })
	return sha
end

-- A forward commit on origin's main (what z-ready or another rafting PR does while a PR waits): `files` written and
-- `moves` (from -> to) made on main's tip, pushed to main.
function fakecli.advanceMain(
	h: Harness,
	files: { [string]: string },
	moves: { [string]: string }?,
	message: string?
)
	local other = h.f.other
	fixture.git(other, { "fetch", "-q", "origin", "main" })
	fixture.git(other, { "checkout", "-q", "-B", "advance", "FETCH_HEAD" })
	local moved: { [string]: string } = moves or {}
	for from, to in moved do
		local parent = string.match(to, "^(.*)/[^/]+$")
		if parent then
			fs.writeDir(`{other}/{parent}`)
		end
		fixture.git(other, { "mv", from, to })
	end
	for path, text in files do
		local parent = string.match(path, "^(.*)/[^/]+$")
		if parent then
			fs.writeDir(`{other}/{parent}`)
		end
		fs.writeFile(`{other}/{path}`, text)
	end
	fixture.git(other, { "add", "-A" })
	fixture.git(other, { "commit", "-q", "-m", message or "main moves on" })
	fixture.git(other, { "push", "-q", "origin", "HEAD:refs/heads/main" })
	fixture.git(other, { "checkout", "-q", "main" })
end

function fakecli.mode(h: Harness, name: string, value: string?)
	local p = `{h.fakes}/{name}`
	if value then
		fs.writeFile(p, value)
	elseif fs.isFile(p) then
		fs.removeFile(p)
	end
end

function fakecli.clear(h: Harness)
	for _, name in fs.readDir(h.fakes) do
		fs.removeFile(`{h.fakes}/{name}`)
	end
end

-- `./zn <args>` in the fixture's main checkout, with the fakes first on PATH, the agent's token file, and the user's
-- (fake) token in GH_TOKEN, which a step must never see.
function fakecli.zn(h: Harness, args: { string }, extra: { [string]: string }?): fixture.Result
	local argv = { "scripts/tracker.sh" }
	for _, a in args do
		table.insert(argv, a)
	end
	local env: { [string]: string } = {
		FAKE_DIR = h.fakes,
		PATH = `{h.bin}:{process.env.PATH}`,
		ZN_AGENT_TOKEN_FILE = h.token,
		GH_TOKEN = "the-users-token",
	}
	local more: { [string]: string } = extra or {}
	for k, v in more do
		env[k] = v
	end
	return fixture.exec(h.f.main, "bash", argv, { env = env })
end

function fakecli.log(h: Harness): string
	return if fs.isFile(`{h.fakes}/log`) then fs.readFile(`{h.fakes}/log`) else ""
end

function fakecli.state(h: Harness, id: string, sub: string?): any
	local dir = `{h.f.main}/.cache/dispatch/{id}` .. (if sub then "/" .. sub else "")
	return serde.decode("json", fs.readFile(`{dir}/state.json`))
end

-- The rows of an issue's spend.md on the dispatcher's branch. `./zn spend` commits there and pushes nothing, so the
-- row is not on origin/main until that branch lands.
function fakecli.rows(h: Harness, id: string): { SpendRow }?
	local wt = fixture.physical(`{h.f.main}/.worktree/zn-dispatch`)
	if not wt then
		return nil
	end
	local dir = `.trackers/pickman/issues/{id}`
	local rows: { SpendRow } = {}
	local function take(path: string)
		local r = fixture.exec(wt, "git", { "show", `HEAD:{path}` })
		if not r.ok then
			return
		end
		if string.sub(path, -4) == ".tsv" then
			local parsed = parseSpendTsv(r.stdout .. "\n")
			if parsed then
				for _, row in parsed do
					table.insert(rows, row)
				end
			end
			return
		end
		local parsed = parseSpendMd(r.stdout .. "\n")
		if parsed then
			for _, row in parsed.rows do
				table.insert(rows, row)
			end
		end
	end
	take(`{dir}/spend.md`)
	local listed = fixture.exec(wt, "git", { "ls-tree", "-r", "--name-only", "HEAD", "--", `{dir}/spend.d` })
	if listed.ok then
		local files: { string } = {}
		for file in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
			if string.sub(file, -4) == ".tsv" or string.sub(file, -3) == ".md" then
				table.insert(files, file)
			end
		end
		table.sort(files)
		for _, file in files do
			take(file)
		end
	end
	if #rows == 0 then
		return nil
	end
	return rows
end

return fakecli
