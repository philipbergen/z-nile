--!strict
-- c0492 AC2: behavioral verification through `./zn model` in an isolated fixture seeded with the
-- repository's root `.models.toml`: xlight resolves to gemini-4-hydrogen-medium, review.heavy
-- resolves to gemini-4-carbon-medium, unchanged agy and non-agy resolutions stay intact, and the
-- retired ids gemini-3.8-flash-high and gemini-4-argon-high are refused.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local CONV = "c0492-agy-model-cli"

local NONE: { [string]: string } = {
	ZN_CLI = "",
	ZN_DISPATCH = "",
	CLAUDECODE = "",
	AI_AGENT = "",
	CLAUDE_CODE_SESSION_ID = "",
	CURSOR_AGENT = "",
	GROK_SESSION_ID = "",
	KIMI_SESSION_ID = "",
	KIMI_CODE_SESSION_ID = "",
	ANTIGRAVITY_AGENT = "",
	ANTIGRAVITY_CONVERSATION_ID = "",
	ANTIGRAVITY_APP_DATA_DIR = "",
}

local f: trackerfix.Fixture = nil :: any

local function setup(): trackerfix.Fixture
	if f == nil then
		f = trackerfix.new("c0492-agy-model-cli", {
			[".models.toml"] = fs.readFile(`{TOP}/.models.toml`),
		})
	end
	return f
end

local function agyOn(model: string): { [string]: string }
	local fx = setup()
	local dir = `{fx.base}/agy-data/{model}`
	local logs = `{dir}/brain/{CONV}/.system_generated/logs`
	fs.writeDir(logs)
	fs.writeFile(
		`{logs}/transcript.jsonl`,
		`\{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T10:00:00Z","model":"{model}","input_tokens":10,"output_tokens":2,"cache_read_tokens":0}\n`
	)
	return { ANTIGRAVITY_APP_DATA_DIR = dir, ANTIGRAVITY_CONVERSATION_ID = CONV }
end

local function zn(args: { string }, env: { [string]: string }?): fixture.Result
	local fx = setup()
	local merged: { [string]: string } = table.clone(NONE)
	for k, v in (env or {}) :: { [string]: string } do
		merged[k] = v
	end
	return trackerfix.tr(fx, fx.main, args, merged)
end

local function out(r: fixture.Result): string
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function err(r: fixture.Result): string
	return (string.gsub(r.stderr, "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0492 ./zn model behavioral checks", function(it)
	it(
		"AC2: ./zn model resolves agy xlight to gemini-4-hydrogen-medium and review.heavy to gemini-4-carbon-medium",
		function()
			local hMed = agyOn("gemini-4-hydrogen-medium")
			t.expect(out(zn({ "model", "xlight" }, hMed))).toBe(
				"activity=- level=- cli=agy alias=xlight model=gemini-4-hydrogen-medium effort=- context=- subagent=-"
			)
			t.expect(out(zn({ "model", "idea", "--risk", "normal" }, hMed))).toBe(
				"activity=idea level=normal cli=agy alias=xlight model=gemini-4-hydrogen-medium effort=- context=- subagent=-"
			)
			t.expect(out(zn({ "model", "design", "--risk", "easy" }, hMed))).toBe(
				"activity=design level=easy cli=agy alias=xlight model=gemini-4-hydrogen-medium effort=- context=- subagent=-"
			)
			t.expect(out(zn({ "model", "raft", "--risk", "easy" }, hMed))).toBe(
				"activity=raft level=easy cli=agy alias=xlight model=gemini-4-hydrogen-medium effort=- context=- subagent=-"
			)
			t.expect(out(zn({ "model", "code", "--risk", "easy" }, hMed))).toBe(
				"activity=code level=easy cli=agy alias=xlight model=gemini-4-hydrogen-medium effort=- context=- subagent=-"
			)

			local cMed = agyOn("gemini-4-carbon-medium")
			t.expect(out(zn({ "model", "design-review", "--risk", "normal" }, cMed))).toBe(
				"activity=design-review level=normal cli=agy alias=heavy model=gemini-4-carbon-medium effort=- context=- subagent=-"
			)
			t.expect(out(zn({ "model", "raft-review", "--risk", "normal" }, cMed))).toBe(
				"activity=raft-review level=normal cli=agy alias=heavy model=gemini-4-carbon-medium effort=- context=- subagent=-"
			)
			t.expect(out(zn({ "model", "final-review", "--risk", "normal" }, cMed))).toBe(
				"activity=final-review level=normal cli=agy alias=heavy model=gemini-4-carbon-medium effort=- context=- subagent=-"
			)
		end
	)

	it(
		"AC2: ./zn model preserves unchanged agy and non-agy resolutions and rejects retired flash-high and argon-high",
		function()
			-- unchanged agy entries
			t.expect(out(zn({ "model", "code", "--risk", "normal" }, agyOn("gemini-4-hydrogen-high")))).toBe(
				"activity=code level=normal cli=agy alias=light model=gemini-4-hydrogen-high effort=- context=- subagent=-"
			)
			t.expect(out(zn({ "model", "code", "--risk", "risky" }, agyOn("gemini-4-neon-high")))).toBe(
				"activity=code level=risky cli=agy alias=heavy model=gemini-4-neon-high effort=- context=- subagent=-"
			)
			t.expect(out(zn({ "model", "final-review", "--risk", "easy" }, agyOn("gemini-4-neon-medium"))))
				.toBe(
					"activity=final-review level=easy cli=agy alias=light model=gemini-4-neon-medium effort=- context=- subagent=-"
				)
			t.expect(out(zn({ "model", "final-review", "--risk", "risky" }, agyOn("gemini-4-carbon-high"))))
				.toBe(
					"activity=final-review level=risky cli=agy alias=ultra model=gemini-4-carbon-high effort=- context=- subagent=-"
				)

			-- non-agy CLIs unchanged
			t.expect(out(zn({ "model", "design", "--risk", "easy", "--cli", "claude" }))).toBe(
				"activity=design level=easy cli=claude alias=xlight model=claude-haiku-5-5 effort=low context=- subagent=haiku"
			)
			t.expect(out(zn({ "model", "final-review", "--risk", "normal", "--cli", "claude" }))).toBe(
				"activity=final-review level=normal cli=claude alias=heavy model=claude-opus-5-5 effort=high context=- subagent=opus"
			)
			t.expect(out(zn({ "model", "code", "--risk", "normal", "--cli", "grok" }))).toBe(
				"activity=code level=normal cli=grok alias=light model=grok-4.7 effort=high context=- subagent=-"
			)
			t.expect(out(zn({ "model", "design", "--risk", "normal", "--cli", "agent" }))).toBe(
				"activity=design level=normal cli=agent alias=heavy model=claude-opus-5-5 effort=high context=- subagent=-"
			)
			t.expect(out(zn({ "model", "final-review", "--risk", "normal", "--cli", "kimi" }))).toBe(
				"activity=final-review level=normal cli=kimi alias=heavy model=kimi-code-k3.1-pro effort=- context=- subagent=-"
			)

			-- retired agy ids are refused with the exact six configured models
			local wantList =
				"(gemini-4-carbon-high, gemini-4-carbon-medium, gemini-4-hydrogen-high, gemini-4-hydrogen-medium, gemini-4-neon-high, gemini-4-neon-medium)"
			for _, retired in { "gemini-3.8-flash-high", "gemini-4-argon-high" } do
				local r = zn({ "model", "final-review", "--risk", "normal" }, agyOn(retired))
				t.expect(r.code).toBe(2)
				t.expect(has(err(r), `{retired} is not a model of agy {wantList}`)).toBe(true)
			end
		end
	)
end)
