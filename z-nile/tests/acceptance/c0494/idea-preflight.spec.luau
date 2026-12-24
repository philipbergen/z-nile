--!strict
-- c0494 AC3: `./zn idea` preflights the selected CLI's live model catalog before the draft spends
-- a token, fails fast naming stale `.models.toml` keys and available replacements without caching
-- or rewriting `.models.toml`, and succeeds when the live catalog contains all configured models.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

local MODELS = [[
[dispatch]
stall_seconds = 30

[rounds]
idea = 1

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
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

local AGY_FULL = table.concat({
	"gemini-4-neon-high\tGemini 4 Neon (High)",
	"gemini-4-neon-medium\tGemini 4 Neon (Medium)",
	"gemini-4-carbon-high\tGemini 4 Carbon (High)",
	"gemini-4-carbon-medium\tGemini 4 Carbon (Medium)",
	"gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)",
	"gemini-4-hydrogen-medium\tGemini 4 Hydrogen (Medium)",
	"gemini-4-hydrogen-low\tGemini 4 Hydrogen (Low)",
	"",
}, "\n")

local AGY_MISSING_XLIGHT = (string.gsub(AGY_FULL, "gemini%-4%-hydrogen%-medium\t[^\n]+\n", "", 1))

local function makeAgyStub(catFile: string, rcFile: string, promptLog: string): string
	return table.concat({
		"#!/bin/bash",
		'if [ "$1" = "models" ]; then',
		`  cat "{catFile}" 2>/dev/null || true`,
		`  rc=0; [ -f "{rcFile}" ] && rc=$(cat "{rcFile}")`,
		'  exit "$rc"',
		"fi",
		`echo "prompt $*" >> "{promptLog}"`,
		'if [[ "$*" == *"Challenge this idea"* ]]; then',
		[[  echo '{"event":"result","result":{"conversation_id":"c-1","status":"SUCCESS","response":"## Findings\n- none\n\n## Verdict\napprove\n","usage":{"input_tokens":5,"output_tokens":3}}}']],
		"else",
		[[  echo '{"event":"result","result":{"conversation_id":"c-1","status":"SUCCESS","response":"## Problem\n- Retired models fail mid-flight.\n\n## Solution\n- Preflight checks live CLI catalogs before starting.\n\n## Non-goals\n- Caching catalogs is out of scope.\n","usage":{"input_tokens":10,"output_tokens":6}}}']],
		"fi",
		"exit 0",
		"",
	}, "\n")
end

local CLAUDE_STUB = [=[#!/bin/bash
if [[ "$*" == *"Challenge this idea"* ]]; then
  cat <<'EOF'
## Findings
- none

## Verdict
approve
EOF
else
  cat <<'EOF'
## Problem
- Retired models fail mid-flight.

## Solution
- Preflight checks live CLI catalogs before starting.

## Non-goals
- Caching catalogs is out of scope.
EOF
fi
echo '{"type":"result","subtype":"success","usage":{"input_tokens":5,"cache_creation_input_tokens":0,"output_tokens":3}}'
exit 0
]=]

return t.spec("c0494 ./zn idea live CLI model preflight", function(it)
	local f = trackerfix.new("c0494-idea-pre", { [".models.toml"] = MODELS })
	local bin = `{f.base}/bin`
	fs.writeDir(bin)
	local catFile = `{f.base}/agy.models`
	local rcFile = `{f.base}/agy.rc`
	local promptLog = `{f.base}/prompt.log`
	fs.writeFile(`{bin}/agy`, makeAgyStub(catFile, rcFile, promptLog))
	fs.writeFile(`{bin}/claude`, CLAUDE_STUB)
	process.exec("chmod", { "+x", `{bin}/agy`, `{bin}/claude` })

	local wt = trackerfix.trOk(f, f.main, { "worktree", "idea-pre" })
	trackerfix.trOk(f, wt, { "sync" })
	local basePath = `{bin}:{process.env.PATH or ""}`

	it(
		"AC3: ./zn idea fails fast before the draft spends a token when any configured model is missing or the catalog fails",
		function()
			local id = string.match(
				trackerfix.trOk(f, wt, { "new", "issue", "c", "stale-idea", "--project", "pickman" }),
				"(c%d+)"
			) :: string
			local docPath = `{wt}/.trackers/pickman/issues/{id}/{id}.md`
			local beforeModels = fs.readFile(`{wt}/.models.toml`)

			fs.writeFile(catFile, AGY_MISSING_XLIGHT)
			if fs.isFile(rcFile) then
				fs.removeFile(rcFile)
			end
			if fs.isFile(promptLog) then
				fs.removeFile(promptLog)
			end

			local r = trackerfix.tr(
				f,
				wt,
				{ "idea", id, "--cli", "agy", "--text", "Retired models fail mid-flight." },
				{ PATH = basePath, ZN_CLI = "" }
			)
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, "[clis.agy].xlight")).toBe(true)
			t.expect(has(r.stderr, "gemini-4-hydrogen-medium")).toBe(true)
			t.expect(has(r.stderr, "gemini-4-hydrogen-low")).toBe(true)
			-- Zero prompt calls, issue stays unchallenged, .models.toml untouched
			t.expect(fs.isFile(promptLog)).toBe(false)
			t.expect(has(fs.readFile(docPath), "idea: unchallenged")).toBe(true)
			t.expect(fs.readFile(`{wt}/.models.toml`)).toBe(beforeModels)

			-- Catalog command error -> fail closed before any prompt call
			fs.writeFile(rcFile, "1")
			local rErr = trackerfix.tr(
				f,
				wt,
				{ "idea", id, "--cli", "agy", "--text", "Retired models fail mid-flight." },
				{ PATH = basePath, ZN_CLI = "" }
			)
			t.expect(rErr.ok).toBe(false)
			t.expect(has(rErr.stderr, "agy models")).toBe(true)
			t.expect(fs.isFile(promptLog)).toBe(false)
			fs.removeFile(rcFile)

			-- Empty catalog -> fail closed before any prompt call
			fs.writeFile(catFile, "Fetching available models...\n")
			local rEmpty = trackerfix.tr(
				f,
				wt,
				{ "idea", id, "--cli", "agy", "--text", "Retired models fail mid-flight." },
				{ PATH = basePath, ZN_CLI = "" }
			)
			t.expect(rEmpty.ok).toBe(false)
			t.expect(fs.isFile(promptLog)).toBe(false)
		end
	)

	it(
		"AC3: ./zn idea does not cache the live catalog across runs, succeeds when valid, and still runs claude",
		function()
			local id1 = string.match(
				trackerfix.trOk(f, wt, { "new", "issue", "c", "valid-idea", "--project", "pickman" }),
				"(c%d+)"
			) :: string
			local id2 = string.match(
				trackerfix.trOk(f, wt, { "new", "issue", "c", "uncached-idea", "--project", "pickman" }),
				"(c%d+)"
			) :: string
			local id3 = string.match(
				trackerfix.trOk(f, wt, { "new", "issue", "c", "claude-idea", "--project", "pickman" }),
				"(c%d+)"
			) :: string

			-- Valid live catalog -> succeeds
			fs.writeFile(catFile, AGY_FULL)
			if fs.isFile(promptLog) then
				fs.removeFile(promptLog)
			end
			local rOk = trackerfix.tr(
				f,
				wt,
				{ "idea", id1, "--cli", "agy", "--text", "Retired models fail mid-flight." },
				{ PATH = basePath, ZN_CLI = "" }
			)
			if not rOk.ok then
				error(`idea valid agy failed ({rOk.code}): {rOk.stderr}{rOk.stdout}`)
			end
			t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/{id1}/idea-review-001.md`)).toBe(true)
			t.expect(has(fs.readFile(`{wt}/.trackers/pickman/issues/{id1}/{id1}.md`), "idea: challenged"))
				.toBe(true)

			-- Live catalog drops gemini-4-neon-medium (review.light) -> second run fails fast (c0754 5-minute TTL cache bypassed)
			fs.removeFile(promptLog)
			local noReviewLight = (string.gsub(AGY_FULL, "gemini%-4%-neon%-medium\t[^\n]+\n", "", 1))
			fs.writeFile(catFile, noReviewLight)
			local rStale = trackerfix.tr(
				f,
				wt,
				{ "idea", id2, "--cli", "agy", "--text", "Retired models fail mid-flight." },
				{ PATH = basePath, ZN_CLI = "", ZN_MODEL_PREFLIGHT_CACHE = "off" }
			)
			t.expect(rStale.ok).toBe(false)
			t.expect(has(rStale.stderr, "[clis.agy.review].light")).toBe(true)
			t.expect(has(rStale.stderr, "gemini-4-neon-medium")).toBe(true)
			t.expect(has(rStale.stderr, "gemini-4-neon-high")).toBe(true)
			t.expect(fs.isFile(promptLog)).toBe(false)

			-- claude (no catalog command) still succeeds
			local rClaude = trackerfix.tr(
				f,
				wt,
				{ "idea", id3, "--cli", "claude", "--text", "Retired models fail mid-flight." },
				{ PATH = basePath, ZN_CLI = "" }
			)
			if not rClaude.ok then
				error(`idea claude failed ({rClaude.code}): {rClaude.stderr}{rClaude.stdout}`)
			end
			t.expect(has(fs.readFile(`{wt}/.trackers/pickman/issues/{id3}/{id3}.md`), "idea: challenged"))
				.toBe(true)
		end
	)
end)
