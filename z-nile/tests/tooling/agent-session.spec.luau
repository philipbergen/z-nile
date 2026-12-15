--!strict
-- c0625: an interactive agent session's model is the one line in grok-session-model. A hostile id or home cannot
-- walk out of that folder, and a missing or empty file fails closed. The model command reads it only when the
-- resolved CLI is agent.
local fs = require("@lune/fs")
local modelcmd = require("@znile/engine/modelcmd")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local sessionread = require("@znile/engine/sessionread")
local t = require("@tests/lib/t")
local workerlive = require("@znile/engine/workerlive")

local R: any = sessionread
local M: any = modelcmd

local ID = "27e26b4e-1824-4d9f-ab8b-72610963018a"
local here = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local base = `{here}/.cache/c0625-agent-session`

local AGENT = [[
[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240
[activities.idea]
max_tokens = 1
all = "xlight"
[activities.idea-challenge]
max_tokens = 1
all = "light"
[activities.design]
max_tokens = 1
all = "heavy"
[activities.design-review]
max_tokens = 1
all = "heavy"
[activities.raft]
max_tokens = 1
all = "heavy"
[activities.raft-review]
max_tokens = 1
all = "heavy"
[activities.code]
max_tokens = 1
all = "heavy"
[activities.final-review]
max_tokens = 1
all = "ultra"
[activities.approve]
max_tokens = 1
all = "heavy"
]]

local function layers(): { models.Layer }
	return { models.parse(AGENT, ".models.toml") }
end

local function fixture(name: string, body: string?): { [string]: string? }
	local home = `{base}/{name}`
	local dir = `{home}/.grok/agent-host/sessions/{ID}`
	process.exec("rm", { "-rf", home })
	process.exec("mkdir", { "-p", dir })
	if body ~= nil then
		fs.writeFile(`{dir}/grok-session-model`, body)
	end
	return { HOME = home, GROK_SESSION_ID = ID, ZN_CLI = "agent" }
end

return t.spec("c0625 the agent session reader", function(it)
	it("the model is the one line in grok-session-model", function()
		local env = fixture("ok", "grok-4.7\n")
		local model, why = R.agentModel(env)
		t.expect(why).toBe(nil)
		t.expect(model).toBe("grok-4.7")
		t.expect(M.sessionModel(env, layers(), "agent")).toBe("grok-4.7")
		t.expect(R.delegatingSession(env)).toBe(true)
		t.expect(
			R.delegatingSession({ HOME = env.HOME, GROK_SESSION_ID = ID, ZN_CLI = "agent", ZN_DISPATCH = "1" })
		)
			.toBe(false)
	end)

	it("a missing file, an empty file, a bad id and a relative home fail closed", function()
		local missing, missingWhy = R.agentModel(fixture("missing", nil))
		t.expect(missing).toBe(nil)
		t.expect(string.find(missingWhy or "", "cannot be read", 1, true) ~= nil).toBe(true)

		local empty, emptyWhy = R.agentModel(fixture("empty", "\n"))
		t.expect(empty).toBe(nil)
		t.expect(string.find(emptyWhy or "", "names no model", 1, true) ~= nil).toBe(true)

		local badId, badWhy = R.agentModel({ HOME = "/tmp", GROK_SESSION_ID = "../x", ZN_CLI = "agent" })
		t.expect(badId).toBe(nil)
		t.expect(string.find(badWhy or "", "not a session id", 1, true) ~= nil).toBe(true)
		t.expect(R.agentPath({ HOME = "/tmp", GROK_SESSION_ID = "../x" })).toBe(nil)

		local rel, relWhy = R.agentModel({ HOME = "relative", GROK_SESSION_ID = ID, ZN_CLI = "agent" })
		t.expect(rel).toBe(nil)
		t.expect(string.find(relWhy or "", "absolute folder", 1, true) ~= nil).toBe(true)

		local unset, unsetWhy = R.agentModel({ ZN_CLI = "agent" })
		t.expect(unset).toBe(nil)
		t.expect(string.find(unsetWhy or "", "GROK_SESSION_ID is not set", 1, true) ~= nil).toBe(true)
	end)

	it("a model outside the table is refused, and a grok session is not an agent session", function()
		local env = fixture("outside", "claude-opus-5-5\n")
		local named, problem = M.sessionModel(env, layers(), "agent")
		t.expect(named).toBe(nil)
		t.expect(string.find(problem or "", "is not a model of agent", 1, true) ~= nil).toBe(true)
		t.expect(R.delegatingSession({ GROK_SESSION_ID = ID })).toBe(false)
		t.expect(models.DELEGATES.agent).toBe(true)
		t.expect(models.SESSION_READ.agent).toBe(true)
		t.expect(models.delegated("agent", "code")).toBe(true)
		t.expect(models.delegated("agent", "approve")).toBe(false)
	end)

	it("work next's own environment can read the session file", function()
		local env = fixture("worker", "grok-4.7\n")
		local savedHome, savedCli, savedId = process.env.HOME, process.env.ZN_CLI, process.env.GROK_SESSION_ID
		process.env.HOME = env.HOME
		process.env.ZN_CLI = "agent"
		process.env.GROK_SESSION_ID = ID
		local _, problem, session = workerlive.canFor("agent", nil, function()
			return layers()
		end)
		process.env.HOME = savedHome or ""
		process.env.ZN_CLI = savedCli or ""
		process.env.GROK_SESSION_ID = savedId or ""
		t.expect(problem).toBe(nil)
		t.expect(session).toBe("grok-4.7")
	end)
end)
