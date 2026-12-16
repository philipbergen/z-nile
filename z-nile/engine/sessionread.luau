--!strict
-- Reads the session files the CLIs in .models.toml leave on this machine, and reduces them with sessions.luau.
-- Claude Code writes a project jsonl (`~/.claude/projects/<cwd-with-slashes-as-dashes>`). Grok writes
-- `events.jsonl` and `updates.jsonl` under `~/.grok/sessions/<url-encoded cwd>`. The Cursor `agent` CLI writes
-- transcripts under `~/.cursor/projects/<cwd>` that, today, have neither timestamps nor token counts.
-- Kimi's wire is `~/.kimi-code/sessions/<workspace>/<id>/agents/main/wire.jsonl` (or $PICKMAN_KIMI_SESSIONS).
-- A wire belongs to a checkout only when that session's state.json cwd is the checkout. The workspace folder
-- name is not enough to tell, so a wire with no cwd is not counted.
-- `running` is the session executing this command: Claude's `CLAUDE_CODE_SESSION_ID`, or Kimi's session id when
-- one is set. The whole file counts (each Claude message id once). The layer's base commit is not the span:
-- that commit can predate the session, and the project folder holds other sessions.
local autospend = require("./autospend")
local fs = require("@lune/fs")
local process = require("@lune/process")
local sessions = require("./sessions")

local sessionread = {}

local function home(): string
	return process.env.HOME or ""
end

function sessionread.encode(path: string): string
	return (
		string.gsub(path, "([^%w%-%._~])", function(c: string): string
			return string.format("%%%02X", string.byte(c))
		end)
	)
end

-- Lune's metadata timestamp is a DateTime (userdata with a unixTimestamp field). A table with the same
-- field is accepted so a test double can stand in. Nil means unknown, and an unknown time is read.
local function modifiedUnix(path: string): number?
	local ok, meta = pcall(fs.metadata, path)
	if not ok or not meta then
		return nil
	end
	local at = (meta :: any).modifiedAt
	if type(at) ~= "table" and type(at) ~= "userdata" then
		return nil
	end
	local n = (at :: any).unixTimestamp
	if type(n) == "number" then
		return n
	end
	return nil
end

-- At most 200 files, the newest ones modified at or after `sinceUnix`. Directory order is not a time order,
-- so stopping at the first 200 would miss the session that just wrote.
local function filesUnder(dir: string, suffix: string, sinceUnix: number): { string }
	local out: { string } = {}
	if dir == "" or not fs.isDir(dir) then
		return out
	end
	local found: { { path: string, at: number } } = {}
	local function walk(d: string)
		local ok, names = pcall(fs.readDir, d)
		if not ok then
			return
		end
		for _, name in names :: { string } do
			local path = `{d}/{name}`
			if fs.isDir(path) then
				walk(path)
			elseif string.sub(name, -#suffix) == suffix then
				local at = modifiedUnix(path)
				if at == nil or at >= sinceUnix - 1 then
					table.insert(found, { path = path, at = at or 0 })
				end
			end
		end
	end
	walk(dir)
	table.sort(found, function(a, b)
		return a.at > b.at
	end)
	local n = math.min(200, #found)
	for i = 1, n do
		table.insert(out, found[i].path)
	end
	return out
end

local function text(path: string): string?
	local ok, body = pcall(fs.readFile, path)
	return if ok then body :: string else nil
end

local function add(into: sessions.Part, part: sessions.Part)
	if part.tokens ~= nil then
		into.tokens = (into.tokens or 0) + part.tokens
	end
	if part.ai ~= nil then
		into.ai = (into.ai or 0) + part.ai
	end
	if part.inn ~= nil then
		into.inn = (into.inn or 0) + part.inn
	end
	if part.out ~= nil then
		into.out = (into.out or 0) + part.out
	end
	if part.model and not into.model then
		into.model = part.model
	end
end

local function blank(): sessions.Part
	return { tokens = nil, ai = nil }
end

-- The checkout a Kimi session was started in, from its state.json. Nil when the layout does not say.
local function kimiCwd(wire: string): string?
	local dir = string.match(wire, "^(.*)/agents/main/wire%.jsonl$")
	if not dir then
		return nil
	end
	local body = text(`{dir}/state.json`)
	if not body then
		return nil
	end
	local cwd = string.match(body, '"cwd":"([^"]*)"')
	if not cwd or cwd == "" then
		return nil
	end
	return (string.gsub(cwd, "/+$", ""))
end

local function samePath(a: string, b: string): boolean
	return (string.gsub(a, "/+$", "")) == (string.gsub(b, "/+$", ""))
end

-- f0459: the transcript of the agy conversation `env` names, or nil when it names none it may read. Pure. The id must be
-- a plain id (letters, digits and dashes) and the folder absolute, so a hostile variable cannot walk out of the folder.
function sessionread.agyPath(env: { [string]: string? }): string?
	local dir, id = env.ANTIGRAVITY_APP_DATA_DIR, env.ANTIGRAVITY_CONVERSATION_ID
	if dir == nil or id == nil or string.sub(dir, 1, 1) ~= "/" or string.match(id, "^[%w%-]+$") == nil then
		return nil
	end
	return `{(string.gsub(dir, "/+$", ""))}/brain/{id}/.system_generated/logs/transcript.jsonl`
end

-- The model the agy session `env` names runs now (read at each call, so a /model change is seen), or nil and why not.
function sessionread.agyModel(env: { [string]: string? }): (string?, string?)
	local id, dir = env.ANTIGRAVITY_CONVERSATION_ID or "", env.ANTIGRAVITY_APP_DATA_DIR or ""
	if id == "" then
		return nil, "ANTIGRAVITY_CONVERSATION_ID is not set, so no agy transcript names this session's model"
	end
	if dir == "" then
		return nil, "ANTIGRAVITY_APP_DATA_DIR is not set, so agy's transcript.jsonl cannot be found"
	end
	local path = sessionread.agyPath(env)
	if path == nil then
		return nil,
			`ANTIGRAVITY_CONVERSATION_ID {id} or ANTIGRAVITY_APP_DATA_DIR {dir} is not a conversation id and an absolute folder`
	end
	local body = text(path :: string)
	if body == nil then
		return nil, `agy's transcript.jsonl cannot be read ({path})`
	end
	local model = sessions.agyModel(body :: string)
	if model == nil then
		return nil, `agy's transcript.jsonl names no model yet ({path})`
	end
	return model, nil
end

-- The session file of the Cursor `agent` CLI `env` names, or nil when it names none it may read. Pure. The id must be a
-- plain id and HOME absolute, so a hostile variable cannot walk out of the folder. GROK_SESSION_ID alone still names the
-- grok CLI (sessionread.SESSION_VARS); this file is read only once the resolved CLI is agent.
function sessionread.agentPath(env: { [string]: string? }): string?
	local homeDir, id = env.HOME, env.GROK_SESSION_ID
	if
		homeDir == nil
		or id == nil
		or string.sub(homeDir, 1, 1) ~= "/"
		or string.match(id, "^[%w%-]+$") == nil
	then
		return nil
	end
	return `{(string.gsub(homeDir, "/+$", ""))}/.grok/agent-host/sessions/{id}/grok-session-model`
end

-- The model the agent session `env` names runs now (one line in grok-session-model, read at each call), or nil and why not.
function sessionread.agentModel(env: { [string]: string? }): (string?, string?)
	local id, homeDir = env.GROK_SESSION_ID or "", env.HOME or ""
	if id == "" then
		return nil, "GROK_SESSION_ID is not set, so no agent session file names this session's model"
	end
	if homeDir == "" then
		return nil, "HOME is not set, so the agent session file cannot be found"
	end
	local path = sessionread.agentPath(env)
	if path == nil then
		return nil, `GROK_SESSION_ID {id} or HOME {homeDir} is not a session id and an absolute folder`
	end
	local body = text(path :: string)
	if body == nil then
		return nil, `the agent session file cannot be read ({path})`
	end
	local model = string.match(body, "^%s*([%w][%w%._%-]*)%s*$")
	if model == nil or model == "" then
		return nil, `the agent session file names no model yet ({path})`
	end
	return model, nil
end

-- The session variables that name a CLI, the one definition (the spec runner clears them, tests/lib/fence.luau CLI_VARS).
sessionread.SESSION_VARS = {
	{ "CLAUDE_CODE_SESSION_ID", "claude" },
	{ "KIMI_SESSION_ID", "kimi" },
	{ "GROK_SESSION_ID", "grok" },
	{ "ANTIGRAVITY_CONVERSATION_ID", "agy" },
}

-- The CLI: `--cli`, then ZN_CLI, then the session's own variable.
function sessionread.cliOf(flag: string?, env: { [string]: string? }): (string?, string?)
	if flag ~= nil and flag ~= "" then
		return flag, nil
	end
	local named = env.ZN_CLI
	if named ~= nil and named ~= "" then
		return named, nil
	end
	local found: { string } = {}
	local vars: { string } = {}
	for _, pair in sessionread.SESSION_VARS do
		if (env[pair[1]] or "") ~= "" then
			table.insert(vars, pair[1])
			table.insert(found, pair[2])
		end
	end
	if #found == 1 then
		return found[1], nil
	elseif #found > 1 then
		local names = if #vars == 2
			then `{vars[1]} and {vars[2]} are both set`
			else `{table.concat(vars, ", ", 1, #vars - 1)} and {vars[#vars]} are all set`
		return nil, `{names} (a CLI started from another's shell): pass --cli <name> or set ZN_CLI`
	end
	return nil, nil
end

-- f0459: whether this command runs in an interactive agy session: the environment names agy and no dispatch step started it.
function sessionread.agySession(env: { [string]: string? }): boolean
	return sessionread.cliOf(nil, env) == "agy" and (env.ZN_DISPATCH or "") == ""
end

-- Whether this command runs in an interactive session of a CLI that hands another of its models to ./zn dispatch
-- (agy or agent) and no dispatch step started it.
function sessionread.delegatingSession(env: { [string]: string? }): boolean
	local cli = sessionread.cliOf(nil, env)
	return (cli == "agy" or cli == "agent") and (env.ZN_DISPATCH or "") == ""
end

-- The variables the command reads: the CLI's, the session's and whether a dispatched step runs it.
function sessionread.envNow(): { [string]: string? }
	return {
		ZN_CLI = process.env.ZN_CLI,
		ZN_DISPATCH = process.env.ZN_DISPATCH,
		HOME = process.env.HOME,
		CLAUDE_CODE_SESSION_ID = process.env.CLAUDE_CODE_SESSION_ID,
		KIMI_SESSION_ID = process.env.KIMI_SESSION_ID,
		GROK_SESSION_ID = process.env.GROK_SESSION_ID,
		ANTIGRAVITY_CONVERSATION_ID = process.env.ANTIGRAVITY_CONVERSATION_ID,
		ANTIGRAVITY_APP_DATA_DIR = process.env.ANTIGRAVITY_APP_DATA_DIR,
	}
end

-- Current token total per Kimi wire file in `cwd` (used for span deltas in automatic spend rows, c0466).
function sessionread.kimiTotals(cwd: string, env: { [string]: string? }?): { [string]: number }
	local e: { [string]: string? } = env or (process.env :: any)
	local h = home()
	local fromEnv = e.PICKMAN_KIMI_SESSIONS or process.env.PICKMAN_KIMI_SESSIONS
	local kimiRoot = if fromEnv ~= nil and fromEnv ~= "" then fromEnv else `{h}/.kimi-code/sessions`
	local out: { [string]: number } = {}
	for _, path in filesUnder(kimiRoot, "wire.jsonl", 0) do
		local cwdOf = kimiCwd(path)
		if cwdOf ~= nil and samePath(cwdOf, cwd) then
			local body = text(path)
			local part = if body then sessions.kimi(body) else nil
			if part and part.tokens ~= nil then
				out[path] = part.tokens
			end
		end
	end
	return out
end

-- The sessions of every CLI in this checkout within the span (`./zn spend`'s reading). `env` is the command's environment
-- (process.env when nil) and `agy` says the command runs in an interactive agy session (modelcmd.agySession): only then is
-- its transcript read, for the span's finished model steps (f0459 final-review-001 F1), so a step started from an agy shell
-- never counts its parent's conversation.
function sessionread.span(
	cwd: string,
	sinceIso: string,
	sinceUnix: number,
	untilIso: string,
	untilUnix: number,
	env: { [string]: string? }?,
	agy: boolean?,
	withMark: boolean?,
	atMark: { [string]: number }?
): sessions.Read
	local e: { [string]: string? } = env or (process.env :: any)
	local h = home()
	local found: { sessions.Found } = {}
	local claudeDir = `{h}/.claude/projects/{string.gsub(cwd, "/", "-")}`
	local claude = blank()
	local claudeSaw = false
	for _, path in filesUnder(claudeDir, ".jsonl", sinceUnix) do
		local body = text(path)
		local part = if body then sessions.claude(body, sinceIso, untilIso) else nil
		if part then
			claudeSaw = true
			add(claude, part)
		end
	end
	table.insert(found, { cli = "claude", part = if claudeSaw then claude else nil })
	local grokDir = `{h}/.grok/sessions/{sessionread.encode(cwd)}`
	local grok = blank()
	local grokSaw = false
	for _, path in filesUnder(grokDir, "updates.jsonl", sinceUnix) do
		local body = text(path)
		local part = if body then sessions.grokUpdates(body, sinceUnix, untilUnix) else nil
		if part then
			grokSaw = true
			add(grok, part)
		end
	end
	for _, path in filesUnder(grokDir, "events.jsonl", sinceUnix) do
		local body = text(path)
		local part = if body then sessions.grokEvents(body, sinceIso, untilIso) else nil
		if part then
			grokSaw = true
			add(grok, part)
		end
	end
	table.insert(found, { cli = "grok", part = if grokSaw then grok else nil })
	local cursorKey = string.gsub(string.gsub(cwd, "^/", ""), "/", "-")
	local cursorDir = `{h}/.cursor/projects/{cursorKey}/agent-transcripts`
	local cursor = blank()
	local cursorSaw = false
	for _, path in filesUnder(cursorDir, ".jsonl", sinceUnix) do
		local body = text(path)
		local part = if body then sessions.cursor(body) else nil
		if part then
			cursorSaw = true
			add(cursor, part)
		end
	end
	table.insert(found, { cli = "agent", part = if cursorSaw then cursor else nil })
	local fromEnv = e.PICKMAN_KIMI_SESSIONS or process.env.PICKMAN_KIMI_SESSIONS
	local kimiRoot = if fromEnv ~= nil and fromEnv ~= "" then fromEnv else `{h}/.kimi-code/sessions`
	local kimi = blank()
	local kimiSaw = false
	for _, path in filesUnder(kimiRoot, "wire.jsonl", sinceUnix) do
		local cwdOf = kimiCwd(path)
		if cwdOf ~= nil and samePath(cwdOf, cwd) then
			local body = text(path)
			local part = if body then sessions.kimi(body) else nil
			if part then
				kimiSaw = true
				add(kimi, part)
			end
		end
	end
	if withMark then
		if kimiSaw then
			local d = autospend.delta(atMark, sessionread.kimiTotals(cwd, e))
			table.insert(found, {
				cli = "kimi",
				part = if d ~= nil and d > 0 then { tokens = d } else nil,
			})
		else
			table.insert(found, { cli = "kimi", part = nil })
		end
	else
		table.insert(found, { cli = "kimi", part = if kimiSaw then kimi else nil })
	end
	if agy then
		local path = sessionread.agyPath(e)
		local body = if path then text(path) else nil
		table.insert(found, {
			cli = "agy",
			part = if body then sessions.agy(body, sinceIso, untilIso) else nil,
		})
	end
	return sessions.combine(found)
end

-- The session that is running this command, in this checkout. Not a time span, and not every file in the folder.
-- `env` is the command's environment (process.env when nil). `agy` says the command runs in an interactive agy session
-- (modelcmd.agySession): only then is its transcript read, so a step started from an agy shell never counts its parent's
-- conversation (f0459 design-review-001 F6).
function sessionread.running(env: { [string]: string? }?, agy: boolean?): sessions.Read
	local e: { [string]: string? } = env or (process.env :: any)
	local cwd = (string.gsub(process.cwd, "/+$", ""))
	local h = home()
	local found: { sessions.Found } = {}
	local wideSince = "1970-01-01T00:00:00.000Z"
	local wideUntil = "9999-12-31T23:59:59.999Z"
	local claude = blank()
	local claudeSaw = false
	local sid = e.CLAUDE_CODE_SESSION_ID
	if sid ~= nil and sid ~= "" then
		local dir = `{h}/.claude/projects/{string.gsub(cwd, "/", "-")}`
		local path = `{dir}/{sid}.jsonl`
		if not fs.isFile(path) then
			path = `{dir}/{sid}`
		end
		local body = text(path)
		local part = if body then sessions.claude(body, wideSince, wideUntil) else nil
		if part then
			claudeSaw = true
			add(claude, part)
		end
	end
	table.insert(found, { cli = "claude", part = if claudeSaw then claude else nil })
	table.insert(found, { cli = "grok", part = nil })
	table.insert(found, { cli = "agent", part = nil })
	local kimi = blank()
	local kimiSaw = false
	local kid = e.KIMI_SESSION_ID
	if kid == nil or kid == "" then
		kid = e.KIMI_CODE_SESSION_ID
	end
	if kid ~= nil and kid ~= "" then
		local fromEnv = e.PICKMAN_KIMI_SESSIONS
		local kimiRoot = if fromEnv ~= nil and fromEnv ~= "" then fromEnv else `{h}/.kimi-code/sessions`
		local needle = if string.sub(kid, 1, 8) == "session_" then kid else "session_" .. kid
		for _, path in filesUnder(kimiRoot, "wire.jsonl", 0) do
			local dir = string.match(path, "^(.*)/agents/main/wire%.jsonl$")
			local name = if dir then string.match(dir, "([^/]+)$") else nil
			local cwdOf = kimiCwd(path)
			if (name == kid or name == needle) and cwdOf ~= nil and samePath(cwdOf, cwd) then
				local body = text(path)
				local part = if body then sessions.kimi(body) else nil
				if part then
					kimiSaw = true
					add(kimi, part)
				end
			end
		end
	end
	table.insert(found, { cli = "kimi", part = if kimiSaw then kimi else nil })
	if agy then
		local path = sessionread.agyPath(e)
		local body = if path then text(path) else nil
		table.insert(found, {
			cli = "agy",
			part = if body then sessions.agy(body, wideSince, wideUntil) else nil,
		})
	end
	return sessions.combine(found)
end

-- f0399: Claude Code's folder for a checkout: every character outside letters, digits and "-" becomes "-"
-- (a dot too: `.worktree/x` is `--worktree-x`). The older spelling, which keeps dots, is tried second.
function sessionread.claudeDirs(cwd: string): { string }
	local base = `{home()}/.claude/projects/`
	local strict = base .. (string.gsub(cwd, "[^%w%-]", "-"))
	local loose = base .. (string.gsub(cwd, "/", "-"))
	return if strict == loose then { strict } else { strict, loose }
end

-- f0399: a name for the session running this command, or "" when it cannot be named. Claude Code is named only
-- when its transcript for this checkout exists, so an id inherited from another checkout's session names nothing.
function sessionread.id(): string
	local cwd = (string.gsub(process.cwd, "/+$", ""))
	local sid = process.env.CLAUDE_CODE_SESSION_ID
	if sid ~= nil and sid ~= "" then
		for _, dir in sessionread.claudeDirs(cwd) do
			if fs.isFile(`{dir}/{sid}.jsonl`) or fs.isFile(`{dir}/{sid}`) then
				return `claude:{sid}`
			end
		end
	end
	local kid = process.env.KIMI_SESSION_ID
	if kid == nil or kid == "" then
		kid = process.env.KIMI_CODE_SESSION_ID
	end
	if kid ~= nil and kid ~= "" then
		-- the same checkout test as running(): a Kimi id inherited from another checkout names nothing
		local fromEnv = process.env.PICKMAN_KIMI_SESSIONS
		local kimiRoot = if fromEnv ~= nil and fromEnv ~= "" then fromEnv else `{home()}/.kimi-code/sessions`
		local needle = if string.sub(kid, 1, 8) == "session_" then kid else "session_" .. kid
		for _, path in filesUnder(kimiRoot, "wire.jsonl", 0) do
			local dir = string.match(path, "^(.*)/agents/main/wire%.jsonl$")
			local name = if dir then string.match(dir, "([^/]+)$") else nil
			local cwdOf = kimiCwd(path)
			if (name == kid or name == needle) and cwdOf ~= nil and samePath(cwdOf, cwd) then
				return `kimi:{kid}`
			end
		end
	end
	return ""
end

-- This row does not carry wall or cpu (the measure buffer does). The reading says which of tokens and ai it had.
function sessionread.flags(reading: sessions.Read): string
	local have: { [string]: boolean } = { wall = true, cpu = true }
	local out = { "wall", "cpu" }
	if reading.unmeasured then
		for part in string.gmatch(reading.unmeasured, "[^,]+") do
			if not have[part] then
				have[part] = true
				table.insert(out, part)
			end
		end
	end
	return table.concat(out, ",")
end

return sessionread
