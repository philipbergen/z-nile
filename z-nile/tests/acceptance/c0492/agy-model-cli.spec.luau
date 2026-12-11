--!strict
-- c0492 AC2 (updated by c0500): behavioral verification through `./zn model` in an isolated fixture seeded with
-- the repository's root `.models.toml`: derives expected model IDs from the loaded root `.models.toml`, checks
-- zero xhigh and distinct writer/reviewer families on agy, verifies agy and non-agy CLI resolutions match the
-- loaded table, and verifies retired/unconfigured ids are refused naming the configured agy model list.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local modelcmd = require("@znile/engine/modelcmd")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local rounds = require("@znile/engine/rounds")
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

local function loadRoot(): { models.Layer }
	local layers = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
	models.config(layers)
	return layers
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

local function hasXhigh(text: string): boolean
	return string.find(string.lower(text), "xhigh", 1, true) ~= nil
end

local function expectedLine(
	act: string?,
	lvl: string?,
	cli: string,
	alias: string,
	entry: { model: string, effort: string?, context: number? }
): string
	local effort = entry.effort or "-"
	local ctx = if entry.context then tostring(entry.context) else "-"
	local sub = modelcmd.subagentWord(cli, entry.model)
	return `activity={act or "-"} level={lvl or "-"} cli={cli} alias={alias} model={entry.model} effort={effort} context={ctx} subagent={sub}`
end

return t.spec("c0492 ./zn model behavioral checks", function(it)
	it(
		"AC2: ./zn model resolves agy xlight and review.heavy from root .models.toml with zero xhigh and distinct writer/review families",
		function()
			local layers = loadRoot()
			local agy = layers[1].clis.agy
			t.expect(agy ~= nil and agy.review ~= nil).toBe(true)
			for _, alias in models.ALIASES do
				local entry = (agy :: any)[alias]
				t.expect(entry ~= nil and entry.model ~= "").toBe(true)
				t.expect(entry.effort).toBe(nil)
				t.expect(hasXhigh(entry.model)).toBe(false)
			end
			for _, alias in { "light", "heavy" } do
				local rev = agy.review[alias]
				t.expect(rev ~= nil and rev.model ~= "").toBe(true)
				t.expect(rev.effort).toBe(nil)
				t.expect(hasXhigh(rev.model)).toBe(false)
			end
			for _, pair in
				{
					{ "idea", "idea-challenge" },
					{ "design", "design-review" },
					{ "raft", "raft-review" },
					{ "code", "final-review" },
				}
			do
				for _, lvl in rounds.LEVELS do
					local writer = models.resolveActivity(layers, "agy", pair[1], lvl :: any) :: models.Spec
					local review = models.resolveActivity(layers, "agy", pair[2], lvl :: any) :: models.Spec
					t.expect(models.sameModel(writer.model, review.model)).toBe(false)
				end
			end

			local xlight = agy.xlight
			local hMed = agyOn(xlight.model)
			t.expect(out(zn({ "model", "xlight" }, hMed)))
				.toBe(expectedLine(nil, nil, "agy", "xlight", xlight))
			t.expect(out(zn({ "model", "idea", "--risk", "normal" }, hMed)))
				.toBe(expectedLine("idea", "normal", "agy", "xlight", xlight))
			t.expect(out(zn({ "model", "design", "--risk", "easy" }, hMed)))
				.toBe(expectedLine("design", "easy", "agy", "xlight", xlight))
			t.expect(out(zn({ "model", "raft", "--risk", "easy" }, hMed)))
				.toBe(expectedLine("raft", "easy", "agy", "xlight", xlight))
			t.expect(out(zn({ "model", "code", "--risk", "easy" }, hMed)))
				.toBe(expectedLine("code", "easy", "agy", "xlight", xlight))

			local revHeavy = agy.review.heavy
			local cMed = agyOn(revHeavy.model)
			t.expect(out(zn({ "model", "design-review", "--risk", "normal" }, cMed)))
				.toBe(expectedLine("design-review", "normal", "agy", "heavy", revHeavy))
			t.expect(out(zn({ "model", "raft-review", "--risk", "normal" }, cMed)))
				.toBe(expectedLine("raft-review", "normal", "agy", "heavy", revHeavy))
			t.expect(out(zn({ "model", "final-review", "--risk", "normal" }, cMed)))
				.toBe(expectedLine("final-review", "normal", "agy", "heavy", revHeavy))
		end
	)

	it(
		"AC2: ./zn model preserves configured agy and non-agy resolutions and rejects retired/unconfigured agy ids",
		function()
			local layers = loadRoot()
			local clis = layers[1].clis
			local agy = clis.agy

			-- configured agy entries
			t.expect(out(zn({ "model", "code", "--risk", "normal" }, agyOn(agy.light.model))))
				.toBe(expectedLine("code", "normal", "agy", "light", agy.light))
			t.expect(out(zn({ "model", "code", "--risk", "risky" }, agyOn(agy.heavy.model))))
				.toBe(expectedLine("code", "risky", "agy", "heavy", agy.heavy))
			t.expect(out(zn({ "model", "final-review", "--risk", "easy" }, agyOn(agy.review.light.model))))
				.toBe(expectedLine("final-review", "easy", "agy", "light", agy.review.light))
			local revUltra = agy.review.ultra or agy.ultra
			t.expect(out(zn({ "model", "final-review", "--risk", "risky" }, agyOn(revUltra.model))))
				.toBe(expectedLine("final-review", "risky", "agy", "ultra", revUltra))

			-- non-agy CLIs match their loaded root config
			t.expect(out(zn({ "model", "design", "--risk", "easy", "--cli", "claude" })))
				.toBe(expectedLine("design", "easy", "claude", "xlight", clis.claude.xlight))
			t.expect(out(zn({ "model", "final-review", "--risk", "normal", "--cli", "claude" })))
				.toBe(expectedLine("final-review", "normal", "claude", "heavy", clis.claude.heavy))
			t.expect(out(zn({ "model", "code", "--risk", "normal", "--cli", "grok" })))
				.toBe(expectedLine("code", "normal", "grok", "light", clis.grok.light))
			t.expect(out(zn({ "model", "design", "--risk", "normal", "--cli", "agent" })))
				.toBe(expectedLine("design", "normal", "agent", "heavy", clis.agent.heavy))
			t.expect(out(zn({ "model", "final-review", "--risk", "normal", "--cli", "kimi" })))
				.toBe(expectedLine("final-review", "normal", "kimi", "heavy", clis.kimi.heavy))

			-- retired/unconfigured agy ids are refused with the exact configured agy models list
			local agyModels = models.modelsOf(layers, "agy")
			local wantList = `({table.concat(agyModels, ", ")})`
			for _, retired in { "gemini-3.8-flash-high", "gemini-4-argon-high", "gemini-0-unconfigured-high" } do
				local r = zn({ "model", "final-review", "--risk", "normal" }, agyOn(retired))
				t.expect(r.code).toBe(2)
				t.expect(has(err(r), `{retired} is not a model of agy {wantList}`)).toBe(true)
			end
		end
	)
end)
