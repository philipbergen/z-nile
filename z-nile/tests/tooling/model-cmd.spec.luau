--!strict
-- f0421 slice 2, step 5 (A): `./zn model`. Real git in a fixture under .cache (a bare origin, a main checkout), as
-- rounds-work-next does. The fixture's .models.toml is the design's seed text: claude has all four aliases, grok only light,
-- agent and kimi only heavy. The command reads it as pinned on origin/main, prints one line, and exits 1 when the CLI cannot
-- deliver the activity and 2 on a usage or configuration error.
local fence = require("@tests/lib/fence")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local ledger = require("@znile/engine/ledger")
local legacyroot = require("@tests/lib/legacyroot")
local modelcmd = require("@znile/engine/modelcmd")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ROOT = ".trackers/pickman"
local PREPARED = "prepared-quiet-copper-falcon"

local CLIS = [[
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "xhigh", context = 1000000 }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agent]
heavy = { model = "claude-opus-5-5", effort = "high" }
max_calls = 200
max_minutes = 240
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
[clis.agy]
xlight = { model = "gemini-4-neon-low" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
[clis.agy.review]
light = { model = "gemini-4-argon-medium" }
heavy = { model = "gemini-4-argon-high" }
]]
local ACTIVITIES = [[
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
local SEED = CLIS .. ACTIVITIES

local function issue(id: string, risk: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {id} title\nslug: {id}\nraft: \ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-11-16\n{risk}status: {PREPARED}\n---\n\n# {id}\n\n## Problem\nx\n`
end

local function raftDoc(id: string, issues: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {id} raft\nslug: {id}\nsingle: false\nissues: [{issues}]\ndesign: ready\ncreated: 2026-11-16\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Order & dependencies\n{string.gsub(
		issues,
		", ",
		"\n"
	)}\n`
end

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

local f: trackerfix.Fixture = nil :: any
local NONE: { [string]: string } = {
	ZN_CLI = "",
	CLAUDE_CODE_SESSION_ID = "",
	KIMI_SESSION_ID = "",
	GROK_SESSION_ID = "",
	ANTIGRAVITY_CONVERSATION_ID = "",
	ANTIGRAVITY_APP_DATA_DIR = "",
}

-- f0459: an agy session's model is read from its transcript.jsonl, never declared. An agy session on `model` is a
-- conversation under .cache whose last finished model step names it (no transcript at all when `model` is nil).
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local CONV = "f0459-model-cmd"
local function agyOn(model: string?): { [string]: string }
	local dir = `{HERE}/.cache/f0459-model-cmd-agy/{model or "none"}`
	local logs = `{dir}/brain/{CONV}/.system_generated/logs`
	process.exec("rm", { "-rf", dir })
	fs.writeDir(logs)
	if model ~= nil then
		fs.writeFile(
			`{logs}/transcript.jsonl`,
			`\{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T10:00:00Z","model":"{model}","input_tokens":10,"output_tokens":2,"cache_read_tokens":0}\n`
		)
	end
	return { ANTIGRAVITY_APP_DATA_DIR = dir, ANTIGRAVITY_CONVERSATION_ID = CONV }
end

local function setup()
	if f ~= nil then
		return
	end
	f = trackerfix.new("f0421-model-cmd", {
		[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
		[".models.toml"] = SEED,
		[`{ROOT}/issues/c0010/c0010.md`] = issue("c0010", "risk: risky\n"),
		[`{ROOT}/issues/c0011/c0011.md`] = issue("c0011", ""),
		[`{ROOT}/issues/c0012/c0012.md`] = issue("c0012", "risk: easy\n"),
		[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", "c0011, c0012"),
		[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", "c0012, c0010"),
	})
end

local function zn(args: { string }, env: { [string]: string }?): fixture.Result
	setup()
	local merged: { [string]: string } = table.clone(NONE)
	for k, v in (env or {}) :: { [string]: string } do
		merged[k] = v
	end
	return trackerfix.tr(f, f.main, args, merged)
end

local function out(r: fixture.Result): string
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function err(r: fixture.Result): string
	return (string.gsub(r.stderr, "%s+$", ""))
end

return t.spec("f0421 slice 2: ./zn model", function(it)
	it("AC23: prints the design's one line and exits 0", function()
		local r = zn({ "model", "final-review", "--risk", "normal", "--cli", "claude" })
		t.expect(r.code).toBe(0)
		t.expect(out(r)).toBe(
			"activity=final-review level=normal cli=claude alias=heavy model=claude-opus-5-5 effort=high context=- subagent=opus"
		)
		local ultra = zn({ "model", "final-review", "--risk", "risky", "--cli", "claude" })
		t.expect(out(ultra)).toBe(
			"activity=final-review level=risky cli=claude alias=ultra model=claude-fable-5-2 effort=xhigh context=1000000 subagent=fable"
		)
		-- another CLI's model has no Agent-tool word, and an unset effort is a dash
		local kimi = zn({ "model", "approve", "--cli", "kimi" })
		t.expect(out(kimi)).toBe(
			"activity=approve level=normal cli=kimi alias=heavy model=kimi-code-k3.1-pro effort=- context=- subagent=-"
		)
		t.expect(select("#", string.gsub(out(r), "\n", ""))).toBe(2)
	end)

	it("AC23: a CLI that cannot deliver exits 1, naming the need and the waiting line, on stderr", function()
		local r = zn({ "model", "final-review", "--risk", "normal", "--cli", "grok" })
		t.expect(r.code).toBe(1)
		t.expect(out(r)).toBe("")
		t.expect(err(r)).toBe(
			"model: grok cannot deliver final-review/normal (heavy): grok does not define heavy; waiting for a worker with final-review/normal (heavy: claude, agent, kimi, agy)"
		)
	end)

	it(
		"AC23: with no --cli, no ZN_CLI and no session variable it exits 2; ZN_CLI and the session variables name it",
		function()
			local r = zn({ "model", "design" })
			t.expect(r.code).toBe(2)
			t.expect(err(r))
				.toBe("model: which CLI is this? pass --cli <name> or set ZN_CLI (claude, grok, agent, kimi, agy)")
			t.expect(has(out(zn({ "model", "design" }, { ZN_CLI = "grok" })), "cli=grok")).toBe(true)
			t.expect(has(out(zn({ "model", "design" }, { CLAUDE_CODE_SESSION_ID = "abc" })), "cli=claude"))
				.toBe(true)
			t.expect(zn({ "model", "approve" }, { KIMI_SESSION_ID = "abc" }).code).toBe(0)
			t.expect(has(out(zn({ "model", "design" }, { GROK_SESSION_ID = "abc" })), "cli=grok")).toBe(true)
			-- --cli beats ZN_CLI
			t.expect(
				has(out(zn({ "model", "design", "--cli", "claude" }, { ZN_CLI = "grok" })), "cli=claude")
			)
				.toBe(true)
		end
	)

	it("AC23: --for uses the item's risk, and a raft's highest member", function()
		t.expect(
			has(
				out(zn({ "model", "code", "--for", "c0010", "--cli", "claude" })),
				"level=risky cli=claude alias=heavy"
			)
		).toBe(true)
		t.expect(
			has(
				out(zn({ "model", "code", "--for", "c0012", "--cli", "claude" })),
				"level=easy cli=claude alias=xlight"
			)
		).toBe(true)
		-- no risk is normal
		t.expect(
			has(
				out(zn({ "model", "code", "--for", "c0011", "--cli", "claude" })),
				"level=normal cli=claude alias=light"
			)
		).toBe(true)
		-- R0010 is normal and easy: normal. R0020 is easy and risky: risky.
		t.expect(
			has(out(zn({ "model", "final-review", "--for", "R0010", "--cli", "claude" })), "level=normal")
		)
			.toBe(true)
		t.expect(
			has(
				out(zn({ "model", "final-review", "--for", "R0020", "--cli", "claude" })),
				"level=risky cli=claude alias=ultra"
			)
		).toBe(true)
		-- an unknown id is a usage error
		t.expect(zn({ "model", "code", "--for", "c9999", "--cli", "claude" }).code).toBe(2)
	end)

	it(
		"f0421 agy: a fifth CLI that writes with Neon and reviews with Argon, its session's model read from its transcript (f0459)",
		function()
			local function modelOf(args: { string }, session: string): string
				local r = zn(args, agyOn(session))
				t.expect(r.code).toBe(0)
				return string.match(out(r), "model=(%S+)") :: string
			end
			t.expect(modelOf({ "model", "code", "--risk", "normal" }, "gemini-4-neon-medium"))
				.toBe("gemini-4-neon-medium")
			t.expect(modelOf({ "model", "design", "--risk", "easy" }, "gemini-4-neon-low"))
				.toBe("gemini-4-neon-low")
			t.expect(modelOf({ "model", "final-review", "--risk", "normal" }, "gemini-4-argon-high"))
				.toBe("gemini-4-argon-high")
			t.expect(modelOf({ "model", "design-review", "--risk", "easy" }, "gemini-4-argon-medium"))
				.toBe("gemini-4-argon-medium")
			t.expect(out(zn({ "model", "code", "--risk", "normal" }, agyOn("gemini-4-neon-medium")))).toBe(
				"activity=code level=normal cli=agy alias=light model=gemini-4-neon-medium effort=- context=- subagent=-"
			)
			t.expect(out(zn({ "model", "light", "--cli", "agy" }, agyOn("gemini-4-neon-medium")))).toBe(
				"activity=- level=- cli=agy alias=light model=gemini-4-neon-medium effort=- context=- subagent=-"
			)
			-- no ultra anywhere: these wait for another worker
			for _, c in
				{
					{ { "model", "idea-challenge" }, "idea-challenge/normal (ultra: claude)" },
					{ { "model", "final-review", "--risk", "risky" }, "final-review/risky (ultra: claude)" },
				} :: { { any } }
			do
				local r = zn(c[1] :: { string }, agyOn("gemini-4-neon-medium"))
				t.expect(r.code).toBe(1)
				t.expect(out(r)).toBe("")
				t.expect(has(err(r), `waiting for a worker with {c[2]}`)).toBe(true)
			end
			t.expect(zn({ "model", "code", "--cli", "agi" }).code).toBe(2)
		end
	)

	it(
		"f0421: a review whose writer is unknown has no same-model field, and one that is known says yes or no",
		function()
			local plain = zn({ "model", "final-review", "--for", "c0011", "--cli", "claude" })
			t.expect(plain.code).toBe(0)
			t.expect(has(out(plain), "same-model")).toBe(false)
			local spec = require("@znile/engine/models").resolveReview
			t.expect(spec ~= nil).toBe(true)
			local line = modelcmd.line("final-review", "normal", {
				cli = "claude",
				model = "claude-opus-5-5",
				effort = "high",
				rank = 3,
				runtime = "claude-cli",
				maxTokens = 1,
			}, true)
			t.expect(line).toBe(
				"activity=final-review level=normal cli=claude alias=- model=claude-opus-5-5 effort=high context=- subagent=opus same-model=yes"
			)
			t.expect(has(
				modelcmd.line(nil, nil, {
					cli = "claude",
					model = "claude-opus-5-5",
					rank = 3,
					runtime = "claude-cli",
					maxTokens = 1,
				}, false),
				"same-model=no"
			)).toBe(true)
		end
	)

	it(
		"f0421, f0459: a CLI without subagents that runs several models reads its session's model from the transcript, and hands on what that model does not run",
		function()
			local function agy(args: { string }, model: string?): fixture.Result
				return zn(args, agyOn(model))
			end
			local HELD =
				"agy runs more than one model (gemini-4-argon-high, gemini-4-argon-medium, gemini-4-neon-high, gemini-4-neon-low, gemini-4-neon-medium)"
			-- no conversation named: one plain line naming the models, exit 2
			local bare = zn({ "model", "code", "--risk", "normal" }, { ZN_CLI = "agy" })
			t.expect(bare.code).toBe(2)
			t.expect(err(bare)).toBe(
				`model: {HELD}: ANTIGRAVITY_CONVERSATION_ID is not set, so no agy transcript names this session's model`
			)
			-- a conversation with no transcript: the same, naming the file
			local missing = agy({ "model", "code", "--risk", "normal" }, nil)
			t.expect(missing.code).toBe(2)
			t.expect(has(err(missing), `model: {HELD}: agy's transcript.jsonl cannot be read (`)).toBe(true)
			-- a model the table does not hold is refused, and the way out names the table's own models (review-005 F11)
			local wrong = agy({ "model", "code", "--risk", "normal" }, "gemini-4-nope")
			t.expect(wrong.code).toBe(2)
			t.expect(err(wrong)).toBe(
				"model: gemini-4-nope is not a model of agy (gemini-4-argon-high, gemini-4-argon-medium, gemini-4-neon-high, gemini-4-neon-low, gemini-4-neon-medium): switch this session with /model to one of them (`agy models` prints the ids), or place the model in .models.toml"
			)
			-- a neon-medium session writes at normal, on its own model: no hand-off
			local neon = agy({ "model", "code", "--risk", "normal" }, "gemini-4-neon-medium")
			t.expect(neon.code).toBe(0)
			t.expect(out(neon)).toBe(
				"activity=code level=normal cli=agy alias=light model=gemini-4-neon-medium effort=- context=- subagent=-"
			)
			t.expect(err(neon)).toBe("")
			-- it is offered every activity agy delivers on any of its models (each has a dispatch step), and no idea or
			-- approve, which have none and run on heavy (gemini-4-neon-high)
			t.expect(out(agy({ "model", "--can" }, "gemini-4-neon-medium"))).toBe(
				"design/easy,design/normal,design/risky,design-review/easy,design-review/normal,raft/easy,raft/normal,raft/risky,raft-review/easy,raft-review/normal,code/easy,code/normal,code/risky,final-review/easy,final-review/normal"
			)
			-- a review on another of agy's models is handed to ./zn dispatch: exit 0, the line names both models
			local review = agy({ "model", "final-review", "--risk", "normal" }, "gemini-4-neon-medium")
			t.expect(review.code).toBe(0)
			t.expect(out(review)).toBe(
				"activity=final-review level=normal cli=agy alias=heavy model=gemini-4-argon-high effort=- context=- subagent=- session=gemini-4-neon-medium run=dispatch"
			)
			t.expect(
				has(
					err(review),
					"model: this session runs gemini-4-neon-medium: run ./zn dispatch zz-review <id> --mode final --cli agy in the background"
				)
			).toBe(true)
			-- an activity with no dispatch step keeps the one-model answer: exit 1 and the worker that is needed
			local idea = agy({ "model", "idea" }, "gemini-4-neon-medium")
			t.expect(idea.code).toBe(1)
			t.expect(
				has(
					err(idea),
					"waiting for a worker with idea/normal (heavy: claude, agent, kimi, agy running gemini-4-neon-high)"
				)
			).toBe(true)
			-- an argon-high session reviews at normal on its own model and hands the writing on
			-- idea and approve run on heavy (Neon high), so an argon session is offered what it hands on and nothing else
			t.expect(out(agy({ "model", "--can" }, "gemini-4-argon-high")))
				.toBe(out(agy({ "model", "--can" }, "gemini-4-neon-medium")))
			t.expect(out(agy({ "model", "--can" }, "gemini-4-neon-high"))).toBe(
				"idea/easy,idea/normal,idea/risky,design/easy,design/normal,design/risky,design-review/easy,design-review/normal,raft/easy,raft/normal,raft/risky,raft-review/easy,raft-review/normal,code/easy,code/normal,code/risky,final-review/easy,final-review/normal,approve/easy,approve/normal,approve/risky"
			)
			local argonReview = agy({ "model", "final-review", "--risk", "normal" }, "gemini-4-argon-high")
			t.expect(argonReview.code).toBe(0)
			t.expect(has(out(argonReview), "run=dispatch")).toBe(false)
			local argonCode = agy({ "model", "code", "--risk", "normal" }, "gemini-4-argon-high")
			t.expect(argonCode.code).toBe(0)
			t.expect(
				has(out(argonCode), "model=gemini-4-neon-medium") and has(out(argonCode), "run=dispatch")
			)
				.toBe(true)
			-- the four other CLIs are as they were, with an agy conversation in the environment and without it
			for _, cli in { "claude", "grok", "agent", "kimi" } do
				local without = zn({ "model", "--can", "--cli", cli })
				local with = zn({ "model", "--can", "--cli", cli }, agyOn("gemini-4-neon-medium"))
				t.expect(with.code).toBe(without.code)
				t.expect(out(with)).toBe(out(without))
			end
			t.expect(
				out(
					zn(
						{ "model", "code", "--risk", "normal", "--cli", "claude" },
						agyOn("gemini-4-neon-medium")
					)
				)
			).toBe(
				"activity=code level=normal cli=claude alias=light model=claude-sonnet-5-5 effort=medium context=- subagent=sonnet"
			)
		end
	)

	it(
		"f0459 final-review-001 F2: a table that gives agy one model still has the guard judge the transcript's model; a CLI whose model z-nile cannot read names the table as the way out",
		function()
			local one = string.gsub(
				SEED,
				"%[clis%.agy%].-%[activities%.idea%]",
				'[clis.agy]\nlight = { model = "gemini-4-neon-high" }\nheavy = { model = "gemini-4-neon-high" }\nxlight = { model = "gemini-4-neon-high" }\nultra = { model = "gemini-4-neon-high" }\n[activities.idea]'
			)
			local g = trackerfix.new("f0459-model-cmd-one-agy", {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				[".models.toml"] = one,
				[`{ROOT}/issues/c0011/c0011.md`] = issue("c0011", ""),
			})
			local wt = trackerfix.trOk(g, g.main, { "worktree", "one-agy" })
			trackerfix.trOk(g, wt, { "sync" })
			local function as(model: string, args: { string }): fixture.Result
				local merged: { [string]: string } = table.clone(NONE)
				for k, v in agyOn(model) do
					merged[k] = v
				end
				return trackerfix.tr(g, wt, args, merged)
			end
			-- ./zn model needs no session model for a one-model table
			t.expect(out(as("gemini-4-neon-medium", { "model", "design", "--for", "c0011" }))).toBe(
				"activity=design level=normal cli=agy alias=light model=gemini-4-neon-high effort=- context=- subagent=-"
			)
			-- the guard reads the transcript's model all the same: another model is a plain mismatch, with the dispatch line
			local wrong = as("gemini-4-neon-medium", { "status", "c0011", "preparing" })
			t.expect(wrong.code).toBe(1)
			t.expect(err(wrong)).toBe(
				"status preparing: this agy session runs gemini-4-neon-medium, and design for c0011 runs on gemini-4-neon-high: nothing is claimed; run ./zn dispatch z-design c0011 --cli agy, which claims it and does the design on gemini-4-neon-high"
			)
			-- and the session on that one model passes the guard and claims
			local right = as("gemini-4-neon-high", { "status", "c0011", "preparing" })
			t.expect(has(err(right), "agy session")).toBe(false)
			t.expect(right.code).toBe(0)
			-- a CLI that runs several models and whose session z-nile cannot read: the refusal names the table
			local two = require("@znile/engine/models").parse(
				string.gsub(SEED, "%[clis%.kimi%]\n", '[clis.kimi]\nlight = { model = "kimi-code-k3.1" }\n'),
				".models.toml"
			)
			local none, why = modelcmd.sessionModel({ ZN_CLI = "kimi" }, { two }, "kimi")
			t.expect(none).toBe(nil)
			t.expect(why).toBe(
				"kimi runs more than one model (kimi-code-k3.1, kimi-code-k3.1-pro) and z-nile cannot read which one this session runs: give kimi one model in .models.toml"
			)
		end
	)

	it(
		"f0459 final-review-001 F7: a claim is the front matter's status, never a stamp quoted in the body",
		function()
			local function doc(status: string, body: string): string
				return `---\nid: c0099\nstatus: {status}\n---\n\n# c0099\n\n{body}\n`
			end
			t.expect(modelcmd.claimIn(doc("preparing-loud-green-heron", "x")))
				.toBe("preparing-loud-green-heron")
			t.expect(modelcmd.claimIn(doc("new-quiet-copper-falcon", "status: preparing-loud-green-heron")))
				.toBe(nil)
			t.expect(modelcmd.claimIn(doc("prepared-quiet-copper-falcon", "x"))).toBe(nil)
			t.expect(modelcmd.claimIn("no front matter\nstatus: preparing-loud-green-heron\n")).toBe(nil)
		end
	)

	it("f0421: the writer's recorded model decides same-model, through ./zn model --for", function()
		setup()
		local dir = `{f.main}/{ROOT}/issues/c0011`
		local function row(model: string): string
			return ledger.append(nil, "c0011", "c0011", {
				when = "2026-11-21 10:00",
				subject = "build",
				added = 0,
				removed = 0,
				minutes = 0,
				how = "explicit",
				phase = "build",
				tokens = 10,
				model = model,
			})
		end
		-- final-review at normal is heavy: claude-opus-5-5 at high
		fs.writeFile(`{dir}/spend.md`, row("claude-opus-5-5-high"))
		local same = zn({ "model", "final-review", "--for", "c0011", "--cli", "claude" })
		fs.removeFile(`{dir}/spend.md`)
		t.expect(same.code).toBe(0)
		t.expect(has(out(same), " same-model=yes")).toBe(true)
		fs.writeFile(`{dir}/spend.md`, row("claude-sonnet-5-5-medium"))
		local other = zn({ "model", "final-review", "--for", "c0011", "--cli", "claude" })
		fs.removeFile(`{dir}/spend.md`)
		t.expect(other.code).toBe(0)
		t.expect(has(out(other), " same-model=no")).toBe(true)
		-- no row: the writer is unknown, and the line has no such field
		local none = zn({ "model", "final-review", "--for", "c0011", "--cli", "claude" })
		t.expect(has(out(none), "same-model")).toBe(false)
	end)

	it("AC23: --can prints canList comma-separated on one line", function()
		local r = zn({ "model", "--can", "--cli", "grok" })
		t.expect(r.code).toBe(0)
		t.expect(out(r))
			.toBe("design/normal,design-review/easy,raft/normal,raft-review/easy,code/normal,final-review/easy")
		local all = out(zn({ "model", "--can", "--cli", "claude" }))
		t.expect(#string.split(all, ",")).toBe(27)
		t.expect((string.find(all, "\n", 1, true))).toBe(nil)
		t.expect(zn({ "model", "--can", "--cli", "kimi" }).code).toBe(0)
	end)

	it(
		"an alias argument prints the alias with no activity or level; usage errors exit 2 on stderr",
		function()
			t.expect(out(zn({ "model", "light", "--cli", "grok" })))
				.toBe("activity=- level=- cli=grok alias=light model=grok-4.7 effort=high context=- subagent=-")
			local lacking = zn({ "model", "heavy", "--cli", "grok" })
			t.expect(lacking.code).toBe(1)
			t.expect(has(err(lacking), "grok does not define heavy")).toBe(true)
			for _, bad in
				{
					{ "model" },
					{ "model", "nap", "--cli", "claude" },
					{ "model", "code", "--risk", "high", "--cli", "claude" },
					{ "model", "code", "--risk", "easy", "--for", "c0010", "--cli", "claude" },
					{ "model", "code", "--cli", "gemini" },
					{ "model", "--can", "design", "--cli", "claude" },
				}
			do
				local r = zn(bad)
				if r.code ~= 2 or out(r) ~= "" then
					error(
						`{table.concat(bad, " ")}: wanted exit 2 and no stdout, got {r.code}: {out(r)} {err(r)}`
					)
				end
			end
		end
	)

	it("a configuration error exits 2 naming the file and the rule", function()
		setup()
		trackerfix.elsewhere(
			f,
			{ [".models.toml"] = '[clis.claude]\nlight = { model = "gpt-4" }\n' },
			"bad models"
		)
		fixture.git(f.main, { "pull", "-q", "origin", "main" })
		local r = zn({ "model", "design", "--cli", "claude" })
		t.expect(r.code).toBe(2)
		t.expect(err(r))
			.toBe("model: .models.toml: clis.claude.light.model is gpt-4, not a model of cli claude")
	end)

	it("it reads origin/main's copy, never the working tree, and writes nothing", function()
		setup()
		trackerfix.elsewhere(f, { [".models.toml"] = SEED }, "good models again")
		fixture.git(f.main, { "fetch", "-q", "origin" })
		fs.writeFile(`{f.main}/.models.toml`, "[nope]\n")
		local before = fixture.git(f.main, { "status", "--porcelain" })
		local r = zn({ "model", "design", "--risk", "easy", "--cli", "claude" })
		t.expect(r.code).toBe(0)
		t.expect(has(out(r), "alias=xlight")).toBe(true)
		t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe(before)
		fixture.git(f.main, { "checkout", "--", ".models.toml" })
	end)

	it("./zn help still prints the usage (main.luau got no top-level local), with the model lines", function()
		local r = zn({ "help" })
		t.expect(r.code).toBe(1)
		local text = r.stdout .. r.stderr
		t.expect(has(text, "usage:")).toBe(true)
		t.expect(has(text, "model <activity|alias>")).toBe(true)
		t.expect(has(text, "Out of local registers")).toBe(false)
	end)

	it(
		"F1: more than one session variable and no --cli or ZN_CLI exits 2 naming them; exactly one is that CLI",
		function()
			local two = zn({ "model", "design" }, { CLAUDE_CODE_SESSION_ID = "a", GROK_SESSION_ID = "b" })
			t.expect(two.code).toBe(2)
			t.expect(out(two)).toBe("")
			t.expect(err(two)).toBe(
				"model: CLAUDE_CODE_SESSION_ID and GROK_SESSION_ID are both set (a CLI started from another's shell): pass --cli <name> or set ZN_CLI"
			)
			local three = zn(
				{ "model", "--can" },
				{ CLAUDE_CODE_SESSION_ID = "a", KIMI_SESSION_ID = "k", GROK_SESSION_ID = "b" }
			)
			t.expect(three.code).toBe(2)
			t.expect(
				has(err(three), "CLAUDE_CODE_SESSION_ID, KIMI_SESSION_ID and GROK_SESSION_ID are all set")
			)
				.toBe(true)
			-- --cli and ZN_CLI still settle it
			t.expect(
				zn(
					{ "model", "design", "--cli", "grok" },
					{ CLAUDE_CODE_SESSION_ID = "a", GROK_SESSION_ID = "b" }
				).code
			).toBe(0)
			t.expect(
				zn(
					{ "model", "design" },
					{ ZN_CLI = "claude", CLAUDE_CODE_SESSION_ID = "a", GROK_SESSION_ID = "b" }
				).code
			).toBe(0)
			t.expect(has(out(zn({ "model", "design" }, { KIMI_SESSION_ID = "k" })), "cli=kimi")).toBe(false) -- kimi has no light/design: exit 1, no line
		end
	)

	it("F9: on a legacy walk a role the file lacks exits 1 naming the need, not 2", function()
		setup()
		trackerfix.elsewhere(f, {
			[".models.toml"] = '[roles.design]\nmodel = "claude-opus-5-5"\ncli = "claude"\nruntime = "claude-cli"\nrank = 1\nmax_tokens = 5\n',
		}, "legacy models without approve")
		fixture.git(f.main, { "pull", "-q", "origin", "main" })
		local r = zn({ "model", "approve", "--cli", "claude" })
		t.expect(r.code).toBe(1)
		t.expect(has(err(r), "claude cannot deliver approve/normal (role approve)")).toBe(true)
		t.expect(has(err(r), "waiting for a worker with approve/normal (role approve: none)")).toBe(true)
		t.expect(zn({ "model", "design", "--cli", "claude" }).code).toBe(0)
		trackerfix.elsewhere(f, { [".models.toml"] = SEED }, "seed again")
		fixture.git(f.main, { "pull", "-q", "origin", "main" })
	end)

	it(
		"F3 (step 6): on a legacy walk ./zn model light answers from the implementation role, and says so",
		function()
			setup()
			local models = require("@znile/engine/models")
			local legacyText = legacyroot.text(TOP)
			local legacyLayer = models.parse(legacyText, ".models.toml")
			local impl = legacyLayer.roles.implementation
			t.expect(impl ~= nil and impl.model ~= "").toBe(true)
			trackerfix.elsewhere(f, {
				[".models.toml"] = legacyText,
			}, "the legacy root file")
			fixture.git(f.main, { "pull", "-q", "origin", "main" })
			local r = zn({ "model", "light", "--cli", "claude" })
			t.expect(r.code).toBe(0)
			t.expect(has(out(r), `alias=light model={impl.model} effort={impl.effort or "-"}`)).toBe(true)
			t.expect(has(err(r), "no [activities] yet: light is the implementation role's model")).toBe(true)
			t.expect(zn({ "model", "heavy", "--cli", "claude" }).code).toBe(1)
			trackerfix.elsewhere(f, { [".models.toml"] = SEED }, "seed again")
			fixture.git(f.main, { "pull", "-q", "origin", "main" })
		end
	)

	it(
		"a spec never sees the caller's CLI: no CLI variable, no account label, and an unnamed CLI exits 2",
		function()
			for _, name in { "ZN_CLI", "ZN_ACCOUNT", table.unpack(fence.CLI_VARS) } do
				t.expect(`{name}={process.env[name] or "<unset>"}`).toBe(`{name}=<unset>`)
			end
			setup()
			-- the process's own environment, not NONE's empty strings: what a spec that forgets --cli gets
			local r = trackerfix.tr(f, f.main, { "model", "design", "--risk", "easy" }, nil)
			t.expect(r.code).toBe(2)
			t.expect(err(r))
				.toBe("model: which CLI is this? pass --cli <name> or set ZN_CLI (claude, grok, agent, kimi, agy)")
		end
	)

	it(
		"the runner clears every session variable modelcmd reads (one list there, one here, they agree)",
		function()
			local theirs: { string } = {}
			for _, pair in modelcmd.SESSION_VARS do
				table.insert(theirs, pair[1])
			end
			-- every session variable is cleared, and the rest of the runner's list is exactly the account label, agy's agent
			-- marker (cleared for the terminal fixtures, agentenv.spec) and the folder agy's transcript is read from (f0459)
			local rest: { string } = {}
			for _, name in fence.CLI_VARS do
				if table.find(theirs, name) == nil then
					table.insert(rest, name)
				end
			end
			for _, name in theirs do
				t.expect(`{name} cleared: {table.find(fence.CLI_VARS, name) ~= nil}`)
					.toBe(`{name} cleared: true`)
			end
			table.sort(rest)
			t.expect(table.concat(rest, " ")).toBe("ANTIGRAVITY_AGENT ANTIGRAVITY_APP_DATA_DIR ZN_ACCOUNT")
			t.expect(table.find(fence.STEP_VARS, "ZN_CLI") ~= nil).toBe(true)
		end
	)

	it("F8: with no origin/main to read it says so, not 'no .models.toml on the walk'", function()
		setup()
		fixture.git(f.main, { "branch", "-dr", "origin/main" })
		local r = zn({ "model", "design", "--cli", "claude" })
		t.expect(r.code).toBe(2)
		t.expect(err(r)).toBe("model: cannot read .models.toml from origin/main: fetch, or check the remote")
		fixture.git(f.main, { "fetch", "-q", "origin" })
		t.expect(zn({ "model", "design", "--cli", "claude" }).code).toBe(0)
	end)

	it("f0459 agy: the live root .models.toml runs a valid zero-xhigh agy lineup", function()
		setup()
		local models = require("@znile/engine/models")
		local liveRaw = fs.readFile(`{TOP}/.models.toml`)
		local liveLayers = { models.parse(liveRaw, ".models.toml") }
		models.config(liveLayers)
		local agy = liveLayers[1].clis.agy
		t.expect(agy ~= nil and agy.review ~= nil).toBe(true)
		local agyModels = models.modelsOf(liveLayers, "agy")
		t.expect(#agyModels >= 2).toBe(true)
		for _, m in agyModels do
			t.expect(string.find(string.lower(m), "xhigh", 1, true) == nil).toBe(true)
		end
		local xlight = agy.xlight.model
		local light = agy.light.model
		local heavy = agy.heavy.model
		local ultra = agy.ultra.model
		local revUltra = if agy.review.ultra ~= nil then agy.review.ultra.model else ultra
		local revLight = agy.review.light.model
		local revHeavy = agy.review.heavy.model
		local handoffSession = if ultra ~= heavy
			then ultra
			elseif agyModels[1] ~= heavy then agyModels[1]
			else agyModels[2]
		local wantList = `({table.concat(agyModels, ", ")})`

		trackerfix.elsewhere(f, { [".models.toml"] = liveRaw }, "live root")
		fixture.git(f.main, { "pull", "-q", "origin", "main" })
		local ok, failErr = pcall(function()
			local ultraEnv = agyOn(ultra)
			local revUltraEnv = agyOn(revUltra)
			t.expect(out(zn({ "model", "final-review", "--risk", "risky" }, revUltraEnv))).toBe(
				`activity=final-review level=risky cli=agy alias=ultra model={revUltra} effort=- context=- subagent=-`
			)
			t.expect(out(zn({ "model", "ultra" }, ultraEnv)))
				.toBe(`activity=- level=- cli=agy alias=ultra model={ultra} effort=- context=- subagent=-`)
			-- a risky build is heavy: a session on another agy model hands it on
			local handoffEnv = agyOn(handoffSession)
			local heavyRes = zn({ "model", "code", "--risk", "risky" }, handoffEnv)
			t.expect(heavyRes.code).toBe(0)
			t.expect(out(heavyRes)).toBe(
				`activity=code level=risky cli=agy alias=heavy model={heavy} effort=- context=- subagent=- session={handoffSession} run=dispatch`
			)
			-- approve has no dispatch step: a session on another model waits for agy on heavy
			local approve = zn({ "model", "approve" }, handoffEnv)
			t.expect(approve.code).toBe(1)
			t.expect(has(err(approve), `agy running {heavy}`)).toBe(true)
			t.expect(out(zn({ "model", "code", "--risk", "normal" }, agyOn(light))))
				.toBe(`activity=code level=normal cli=agy alias=light model={light} effort=- context=- subagent=-`)
			t.expect(out(zn({ "model", "design", "--risk", "easy" }, agyOn(xlight))))
				.toBe(
					`activity=design level=easy cli=agy alias=xlight model={xlight} effort=- context=- subagent=-`
				)
			t.expect(out(zn({ "model", "final-review", "--risk", "easy" }, agyOn(revLight)))).toBe(
				`activity=final-review level=easy cli=agy alias=light model={revLight} effort=- context=- subagent=-`
			)
			t.expect(out(zn({ "model", "final-review", "--risk", "normal" }, agyOn(revHeavy)))).toBe(
				`activity=final-review level=normal cli=agy alias=heavy model={revHeavy} effort=- context=- subagent=-`
			)
			-- retired xhigh id is not agy's any more
			local old = zn({ "model", "final-review" }, agyOn("gemini-4-hydrogen-xhigh"))
			t.expect(old.code).toBe(2)
			t.expect(has(err(old), `gemini-4-hydrogen-xhigh is not a model of agy {wantList}`)).toBe(true)
		end)
		trackerfix.elsewhere(f, { [".models.toml"] = SEED }, "seed again")
		fixture.git(f.main, { "pull", "-q", "origin", "main" })
		if not ok then
			error(failErr, 0)
		end
	end)
end)
