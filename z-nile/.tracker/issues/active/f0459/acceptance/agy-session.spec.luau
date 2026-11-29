--!strict
-- f0459 AC1: an agy session is named by its conversation, and its model and tokens are read from the live transcript.jsonl
-- (E2: each finished model step is a line with type PLANNER_RESPONSE, status DONE, model, input_tokens, output_tokens and
-- cache_read_tokens; the model of the last such line is the model the session runs now). Pure readers over text, one edge
-- reader over a fixture folder under .cache. Nothing here sets or reads the session-model variable that f0421 had.
local agentenv = require("@znile/engine/agentenv")
local fs = require("@lune/fs")
local modelcmd = require("@znile/engine/modelcmd")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local sessionread = require("@znile/engine/sessionread")
local sessions = require("@znile/engine/sessions")
local t = require("@tests/lib/t")
local workerlive = require("@znile/engine/workerlive")

local S: any = sessions
local R: any = sessionread
local M: any = modelcmd

local function step(at: string, model: string, i: number, o: number, cache: number): string
	return `\{"step_index":{i},"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"{at}","model":"{model}","input_tokens":{i},"output_tokens":{o},"cache_read_tokens":{cache}}`
end
local USER =
	[[{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-11-27T19:30:46Z","content":"hi"}]]
-- a model step with no model field (a tool's result) never names a model
local TOOL =
	[[{"step_index":2,"source":"MODEL","type":"RUN_COMMAND","status":"DONE","created_at":"2026-11-27T19:31:00Z","content":"ls"}]]
local A = step("2026-11-27T19:30:50Z", "gemini-4-carbon-high", 1000, 20, 0) -- 1020
local B = step("2026-11-27T20:00:00Z", "gemini-4-neon-high", 2000, 30, 9999) -- 2030, cache reads left out
local C = step("2026-11-27T21:00:00Z", "gemini-4-hydrogen-high", 3000, 40, 5) -- 3040
local TEXT = table.concat({ USER, A, TOOL, B, C }, "\n") .. "\n"

local CONV = "723a6605-9c75-4b2d-8708-8dff38d66882"
local here = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local base = `{here}/.cache/f0459-session`

local function fixture(name: string, body: string?): { [string]: string? }
	local dir = `{base}/{name}`
	process.exec("rm", { "-rf", dir })
	process.exec("mkdir", { "-p", `{dir}/brain/{CONV}/.system_generated/logs` })
	if body then
		fs.writeFile(`{dir}/brain/{CONV}/.system_generated/logs/transcript.jsonl`, body)
	end
	return { ANTIGRAVITY_APP_DATA_DIR = dir, ANTIGRAVITY_CONVERSATION_ID = CONV }
end

local function layers(): { models.Layer }
	return {
		models.parse(
			[[
[clis.agy]
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-hydrogen-xhigh" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-high" }
[activities.idea]
max_tokens = 300000
all = "heavy"
[activities.idea-challenge]
max_tokens = 300000
all = "ultra"
[activities.design]
max_tokens = 3000000
all = "light"
[activities.design-review]
max_tokens = 3000000
all = "heavy"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "heavy"
[activities.code]
max_tokens = 12000000
all = "light"
[activities.final-review]
max_tokens = 2000000
all = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
]],
			".models.toml"
		),
	}
end

return t.spec("f0459 the agy session reader", function(it)
	it("AC1: the model of a session is the model of the last finished model step", function()
		t.expect(S.agyModel(TEXT)).toBe("gemini-4-hydrogen-high")
		t.expect(S.agyModel(USER .. "\n" .. TOOL .. "\n")).toBe(nil)
		t.expect(S.agyModel("")).toBe(nil)
	end)

	it("AC1: a half-written last line is not a model step: the one before it names the model", function()
		local cut = string.sub(C, 1, #C - 30)
		t.expect(S.agyModel(table.concat({ USER, A, B }, "\n") .. "\n" .. cut)).toBe("gemini-4-neon-high")
	end)

	it("AC1: tokens are input + output of the model steps inside the span, cache reads left out", function()
		local all = S.agy(TEXT, "1970-01-01T00:00:00.000Z", "9999-12-31T23:59:59.999Z")
		t.expect(all.tokens).toBe(1020 + 2030 + 3040)
		t.expect(all.model).toBe("gemini-4-hydrogen-high")
		local mid = S.agy(TEXT, "2026-11-27T19:59:00.000Z", "2026-11-27T20:30:00.000Z")
		t.expect(mid.tokens).toBe(2030)
		t.expect(mid.model).toBe("gemini-4-neon-high")
		t.expect(S.agy(USER .. "\n", "1970-01-01T00:00:00.000Z", "9999-12-31T23:59:59.999Z")).toBe(nil)
	end)

	it(
		"AC1: the transcript path is built from the two session variables, and refuses an id that is a path",
		function()
			t.expect(R.agyPath({ ANTIGRAVITY_APP_DATA_DIR = "/d", ANTIGRAVITY_CONVERSATION_ID = CONV }))
				.toBe(`/d/brain/{CONV}/.system_generated/logs/transcript.jsonl`)
			t.expect(R.agyPath({ ANTIGRAVITY_CONVERSATION_ID = CONV })).toBe(nil)
			t.expect(R.agyPath({ ANTIGRAVITY_APP_DATA_DIR = "/d" })).toBe(nil)
			t.expect(
				R.agyPath({ ANTIGRAVITY_APP_DATA_DIR = "/d", ANTIGRAVITY_CONVERSATION_ID = "../../etc" })
			)
				.toBe(nil)
			t.expect(R.agyPath({ ANTIGRAVITY_APP_DATA_DIR = "d", ANTIGRAVITY_CONVERSATION_ID = CONV }))
				.toBe(nil)
		end
	)

	it(
		"AC1: the edge reader gives the live model, and says why it cannot when the file is missing or names none",
		function()
			local env = fixture("live", TEXT)
			local model, why = R.agyModel(env)
			t.expect(model).toBe("gemini-4-hydrogen-high")
			t.expect(why).toBe(nil)
			local none, why2 = R.agyModel(fixture("missing", nil))
			t.expect(none).toBe(nil)
			t.expect(string.find(why2 :: string, "transcript.jsonl", 1, true) ~= nil).toBe(true)
			local empty, why3 = R.agyModel(fixture("nomodel", USER .. "\n"))
			t.expect(empty).toBe(nil)
			t.expect(string.find(why3 :: string, "names no model", 1, true) ~= nil).toBe(true)
			local unset, why4 = R.agyModel({})
			t.expect(unset).toBe(nil)
			t.expect(string.find(why4 :: string, "ANTIGRAVITY_CONVERSATION_ID", 1, true) ~= nil).toBe(true)
		end
	)

	it("AC1: a /model change in the middle of the session is seen at the next read", function()
		local env = fixture("switch", table.concat({ USER, A }, "\n") .. "\n")
		t.expect((R.agyModel(env))).toBe("gemini-4-carbon-high")
		fs.writeFile(
			`{env.ANTIGRAVITY_APP_DATA_DIR}/brain/{CONV}/.system_generated/logs/transcript.jsonl`,
			TEXT
		)
		t.expect((R.agyModel(env))).toBe("gemini-4-hydrogen-high")
	end)

	it(
		"AC1: ANTIGRAVITY_CONVERSATION_ID names agy, the markers stay, and agy is a CLI whose session file is read",
		function()
			t.expect(M.cliOf(nil, { ANTIGRAVITY_CONVERSATION_ID = CONV })).toBe("agy")
			-- a claude session started from an agy shell inherits both: a problem naming them, never a guess
			local cli, problem =
				M.cliOf(nil, { ANTIGRAVITY_CONVERSATION_ID = CONV, CLAUDE_CODE_SESSION_ID = "x" })
			t.expect(cli).toBe(nil)
			t.expect(string.find(problem :: string, "ANTIGRAVITY_CONVERSATION_ID", 1, true) ~= nil).toBe(true)
			t.expect(M.cliOf(nil, { ANTIGRAVITY_CONVERSATION_ID = CONV, ZN_CLI = "claude" })).toBe("claude")
			t.expect(models.SESSION_READ.agy).toBe(true)
			t.expect(agentenv.firstSet({ ANTIGRAVITY_AGENT = "1" }, agentenv.MARKERS))
				.toBe("ANTIGRAVITY_AGENT")
		end
	)

	it(
		"AC1: sessionModel reads the transcript for agy, and a model outside the table is refused with the table's own ids",
		function()
			local env = fixture("table", TEXT)
			local model, why = M.sessionModel(env, layers(), "agy")
			t.expect(model).toBe("gemini-4-hydrogen-high")
			t.expect(why).toBe(nil)
			local carbon = fixture("carbon", table.concat({ USER, A }, "\n") .. "\n")
			t.expect((M.sessionModel(carbon, layers(), "agy"))).toBe("gemini-4-carbon-high")
			local off = fixture("off", step("2026-11-27T19:30:50Z", "gemini-4-neon-medium", 1, 1, 0) .. "\n")
			local named, problem = M.sessionModel(off, layers(), "agy")
			t.expect(named).toBe(nil)
			t.expect(
				string.find(problem :: string, "gemini-4-neon-medium is not a model of agy", 1, true) ~= nil
			)
				.toBe(true)
			t.expect(string.find(problem :: string, "gemini-4-hydrogen-xhigh", 1, true) ~= nil).toBe(true)
			-- a CLI whose table holds one model needs no reading
			t.expect(M.sessionModel(env, layers(), "claude")).toBe(nil)
		end
	)

	it("AC1: the worker's registration carries the transcript's model bare, never marked declared", function()
		local env = fixture("worker", TEXT)
		local can, problem, session = workerlive.canFor("agy", env, function()
			return layers()
		end)
		t.expect(problem).toBe(nil)
		t.expect(session).toBe("gemini-4-hydrogen-high")
		t.expect(#can > 0).toBe(true)
		local args = workerlive.registerArgs({ cli = "agy", pid = 4242 }, can, session)
		local at = table.find(args, "--model")
		t.expect(at ~= nil).toBe(true)
		t.expect(args[(at :: number) + 1]).toBe("gemini-4-hydrogen-high")
		-- kimi's model is only what the person's command line named: its mark stays
		local kimi = workerlive.registerArgs({ cli = "kimi", pid = 1 }, {}, "kimi-code-k3.1-pro")
		t.expect(kimi[(table.find(kimi, "--model") :: number) + 1]).toBe("kimi-code-k3.1-pro (declared)")
	end)

	it("AC1: a row whose model the engine read from the transcript carries no declared mark", function()
		local env: { [string]: string? } = { ANTIGRAVITY_CONVERSATION_ID = CONV }
		t.expect(M.declaredNote("gemini-4-hydrogen-high", env)).toBe(nil)
		t.expect(M.declaredNote("kimi-code-k3.1-pro", { KIMI_SESSION_ID = "k" })).toBe("(declared)")
	end)
end)
