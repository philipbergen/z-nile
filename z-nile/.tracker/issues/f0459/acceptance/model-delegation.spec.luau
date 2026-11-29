--!strict
-- f0459 AC7 (design-review-001 F1): an interactive agy session whose model is not the activity's hands the activity to
-- `./zn dispatch <step> <id> --cli agy` instead of waiting. `./zn model <activity> --for <id>` exits 0 with the activity's own
-- line and `session=<its model> run=dispatch`, and names the dispatch line on stderr; on the session's own model the line is
-- as before; an activity no dispatch step delivers (idea-challenge) and an alias still exit 1 with the waiting line. `work`
-- hands agy every activity it delivers on any of its models. Through the real command in a tracker fixture under .cache.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")
local workcan = require("@znile/engine/workcan")

local CONV = "0f459000-0000-4000-8000-000000000002"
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

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local f: trackerfix.Fixture? = nil
local function fx(): trackerfix.Fixture
	if f == nil then
		f = trackerfix.new("f0459-delegation", {
			[".models.toml"] = AGY,
			["pickman/.tracker/issues/c0010/c0010.md"] = trackerfix.stub(
				"c0010",
				"thing",
				"new-quiet-copper-falcon"
			),
		})
	end
	return f :: trackerfix.Fixture
end

-- An agy session's environment whose transcript's last model step is `model`.
local function agy(model: string, extra: { [string]: string }?): { [string]: string }
	local dir = `{fx().base}/agy-data`
	local logs = `{dir}/brain/{CONV}/.system_generated/logs`
	fs.writeDir(logs)
	fs.writeFile(
		`{logs}/transcript.jsonl`,
		`\{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T10:00:00Z","model":"{model}","input_tokens":10,"output_tokens":2}\n`
	)
	local env = { ANTIGRAVITY_CONVERSATION_ID = CONV, ANTIGRAVITY_APP_DATA_DIR = dir }
	local more: { [string]: string } = extra or {}
	for k, v in more do
		env[k] = v
	end
	return env
end

local function model(args: { string }, env: { [string]: string })
	local argv = { "model" }
	for _, a in args do
		table.insert(argv, a)
	end
	return trackerfix.tr(fx(), fx().main, argv, env)
end

return t.spec("f0459 an agy session hands a mismatched activity to a dispatch", function(it)
	it(
		"AC7: on another of agy's models, ./zn model exits 0 with the activity's line, the session's model and run=dispatch",
		function()
			local r = model({ "design", "--for", "c0010" }, agy("gemini-4-carbon-high"))
			t.expect(r.ok).toBe(true)
			local line = string.gsub(r.stdout, "%s+$", "")
			t.expect(
				has(line, "activity=design level=normal cli=agy alias=light model=gemini-4-hydrogen-high")
			)
				.toBe(true)
			t.expect(string.sub(line, -#" session=gemini-4-carbon-high run=dispatch"))
				.toBe(" session=gemini-4-carbon-high run=dispatch")
			t.expect(has(r.stderr, "run ./zn dispatch z-design c0010 --cli agy in the background")).toBe(true)
			t.expect(has(r.stderr, "./zn dispatch status c0010")).toBe(true)
			-- a review the same way, with its mode
			local review = model({ "design-review", "--for", "c0010" }, agy("gemini-4-hydrogen-high"))
			t.expect(review.ok).toBe(true)
			t.expect(has(review.stdout, "model=gemini-4-argon-high")).toBe(true)
			t.expect(has(review.stdout, "run=dispatch")).toBe(true)
			t.expect(has(review.stderr, "./zn dispatch zz-review c0010 --mode design --cli agy")).toBe(true)
		end
	)

	it("AC7: on the session's own model the line is as before, with no hand-off", function()
		local r = model({ "design", "--for", "c0010" }, agy("gemini-4-hydrogen-high"))
		t.expect(r.ok).toBe(true)
		t.expect(has(r.stdout, "model=gemini-4-hydrogen-high")).toBe(true)
		t.expect(has(r.stdout, "session=")).toBe(false)
		t.expect(has(r.stdout, "run=dispatch")).toBe(false)
		t.expect(has(r.stderr, "./zn dispatch")).toBe(false)
	end)

	it(
		"AC7: a dispatched agy step on another model is told the activity's line, never to dispatch again",
		function()
			local r =
				model({ "design", "--for", "c0010" }, agy("gemini-4-carbon-high", { ZN_DISPATCH = "1" }))
			t.expect(r.ok).toBe(true)
			t.expect(has(r.stdout, "run=dispatch")).toBe(false)
		end
	)

	it(
		"AC7: an activity no dispatch step delivers, and an alias, still wait for a worker on that model",
		function()
			local idea = model({ "idea-challenge", "--for", "c0010" }, agy("gemini-4-hydrogen-high"))
			t.expect(idea.ok).toBe(false)
			t.expect(idea.code).toBe(1)
			t.expect(has(idea.stderr, "waiting for a worker with idea-challenge/normal")).toBe(true)
			local alias = model({ "heavy" }, agy("gemini-4-hydrogen-high"))
			t.expect(alias.code).toBe(1)
		end
	)

	it(
		"AC7: --can lists every activity agy delivers on any of its models, and those no dispatch delivers on its own only",
		function()
			local r = model({ "--can" }, agy("gemini-4-hydrogen-high"))
			t.expect(r.ok).toBe(true)
			local can = string.split((string.gsub(r.stdout, "%s+$", "")), ",")
			for _, pair in
				{ "design/risky", "design-review/normal", "raft/easy", "code/risky", "final-review/risky" }
			do
				t.expect(table.find(can, pair) ~= nil).toBe(true)
			end
			t.expect(table.find(can, "idea/normal")).toBe(nil)
			t.expect(table.find(can, "approve/normal")).toBe(nil)
		end
	)

	it(
		"AC7: work's capability for an agy session hands it a review while it runs a writer's model",
		function()
			local layers = { models.parse(AGY, ".models.toml") }
			local cap = workcan.of(layers, "agy", "gemini-4-hydrogen-high")
			t.expect(cap.lacks("final-review", "normal")).toBe(nil)
			t.expect(cap.lacks("design", "risky")).toBe(nil)
			t.expect(cap.lacks("idea-challenge", "normal") ~= nil).toBe(true)
			-- and the waiting line names agy plain: what it waits for is agy, on whichever model
			t.expect(has(models.waiting(layers, "final-review", "normal"), "agy running")).toBe(false)
		end
	)
end)
