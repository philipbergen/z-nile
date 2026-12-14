--!strict
-- One adapter per runtime (c0117): the command line that starts a model step headless and unattended, the reader of
-- its output stream (a token count as it runs, the final count, a quota or error signal), and the outcome. Pure: the
-- runner (runner.luau) starts the process and feeds this module its lines.
--
-- The token count is the same for every CLI: input + cache writes + output (reasoning included), cache reads left
-- out. Probed 2026-10-21 (c0117 E1, E2): `claude -p --output-format stream-json --verbose` gives `usage` on each
-- assistant message, a `rate_limit_event` per call and a final `result` with `modelUsage`; `grok -p --output-format
-- streaming-json` gives a `usage` line per model call and an `end` line with the total; `agent -p --output-format
-- stream-json` gives usage only on its final `result` line, so its step is capped by model calls instead.
-- Kimi Code 2.5.2 (`kimi --help`): `kimi -p <prompt> --output-format stream-json -m <model>`.
-- `--auto` (Never Ask) cannot be combined with `--prompt`; `-p` is the non-interactive run.
-- A session wire's `usage.record` counts inputOther + inputCacheCreation + output and leaves inputCacheRead out.
-- The ledger id `kimi-code-<rest>` is the CLI's `kimi-code/<rest>`.
-- A headless kimi stream prints no usage. It does print `session.resume_hint` with a session id; the runner
-- reads that session's wire and feeds its `usage.record` lines here. Claude, grok and agent still report a
-- count on a successful stream (the probes above). An exit 0 with no count from any of them is ok and
-- unmeasured (`finish` says "no token count"): missing measurement is not a failed stage.
local serde = require("@lune/serde")

local adapters = {}

export type Request = {
	prompt: string,
	model: string,
	effort: string?,
	cwd: string,
	session: string, -- a fresh UUID: grok's session id, the others' marker in the run state
}
export type Acc = {
	live: number, -- the running count (an estimate for agent)
	final: number?, -- the count the CLI reported at its end
	byMessage: { [string]: number },
	quota: string?, -- why the CLI is out of quota, when it said so
	errorText: string?,
	cliText: string, -- the last text the CLI itself printed (not the model's words): a stall's wait message
	backgroundIdle: boolean, -- agy-cli waiting on background tasks (cleared on next JSON progress event)
	progress: number, -- incremented on each decoded non-error, non-system, non-rate_limit_event JSON progress event
	open: { [string]: boolean }, -- the tool calls started and not finished yet
	calls: number, -- model calls seen (agent: distinct model_call_id values, and turns that carry none)
	callIds: { [string]: boolean },
	turns: number,
	inTurn: boolean,
	turnHasId: boolean,
	noIdTurns: number, -- turns in a row that carried no model_call_id
	unknown: string?, -- why the call cap can't be trusted on this stream (fail closed)
	session: string?,
	note: string, -- one short line for the trail: the tool and its target, or the first words of a message
}
export type Outcome = "ok" | "failed" | "quota"
export type Adapter = {
	cli: string,
	runtime: string,
	callCapped: boolean, -- no running token count: the step stops on max_calls, and the row takes the final total
	argv: (Request) -> { string },
	feed: (Acc, string) -> (),
}

-- What a CLI prints when it is out of quota or rate limited (any of these, case-insensitive).
adapters.QUOTA = {
	"rate limit",
	"rate_limit",
	"rate-limit",
	"usage limit",
	"quota",
	"insufficient credit",
	"insufficient balance",
	"out of credits",
	"limit reached",
	"too many requests",
	"status 429",
	"error 429",
	"http 429",
	-- agy's own words (the 1.5.7 binary's QUOTA_RE; f0459 takes c0175's agy part): no real exhausted quota was recorded
	"resource_exhausted",
	"exhausted your capacity",
}
-- What a CLI prints while it waits for quota instead of failing: a stall after one of these is a quota failure.
adapters.WAITING = { "retrying in", "retry in", "waiting for", "try again", "resets at", "reset at" }

local function mentions(text: string, words: { string }): string?
	local lower = string.lower(text)
	for _, w in words do
		if string.find(lower, w, 1, true) then
			return w
		end
	end
	return nil
end
adapters.mentions = mentions

function adapters.newAcc(): Acc
	return {
		live = 0,
		final = nil,
		byMessage = {},
		quota = nil,
		errorText = nil,
		cliText = "",
		backgroundIdle = false,
		progress = 0,
		open = {},
		calls = 0,
		callIds = {},
		turns = 0,
		inTurn = false,
		turnHasId = false,
		noIdTurns = 0,
		unknown = nil,
		session = nil,
		note = "",
	}
end

local function num(v: any): number
	return if type(v) == "number" then v else 0
end

local function decode(line: string): { [string]: any }?
	if string.sub(line, 1, 1) ~= "{" then
		return nil
	end
	local ok, value = pcall(function()
		return serde.decode("json", line)
	end)
	return if ok and type(value) == "table" then value else nil
end

local function words(s: string, n: number): string
	local flat = (string.gsub(s, "%s+", " "))
	flat = (string.gsub(flat, "^%s+", ""))
	flat = (string.gsub(flat, "%s+$", ""))
	if #flat <= n then
		return flat
	end
	return string.sub(flat, 1, n)
end

local function targetOf(input: any): string
	if type(input) ~= "table" then
		return ""
	end
	for _, key in { "command", "file_path", "path", "pattern", "query", "url", "prompt" } do
		local v = input[key]
		if type(v) == "string" and v ~= "" then
			return words(v, 72)
		end
	end
	return ""
end

-- One line a person can read. A tool wins over prose on the same message.
local function noteFromMessage(message: any): string
	if type(message) ~= "table" or type(message.content) ~= "table" then
		return ""
	end
	local toolNote = ""
	local textNote = ""
	for _, block in message.content do
		if type(block) == "table" then
			if block.type == "tool_use" and type(block.name) == "string" then
				local target = targetOf(block.input)
				toolNote = if target ~= "" then `{block.name} {target}` else block.name
			elseif block.type == "text" and textNote == "" and type(block.text) == "string" then
				textNote = words(block.text, 72)
			end
		end
	end
	if toolNote ~= "" then
		return toolNote
	end
	return textNote
end

-- claude's and grok's usage objects (snake_case): input + cache writes + output.
local function snake(u: any): number
	if type(u) ~= "table" then
		return 0
	end
	return num(u.input_tokens) + num(u["cache_creation_input_tokens"]) + num(u.output_tokens)
end

local function sumLive(acc: Acc)
	local n = 0
	for _, v in acc.byMessage do
		n += v
	end
	acc.live = n
end

-- Whether a tool call is running: the stall timer gives way to the tool ceiling while one is (c0117 review 001 F8).
function adapters.toolRunning(acc: Acc): boolean
	return next(acc.open) ~= nil or acc.backgroundIdle
end

local function markProgress(acc: Acc)
	acc.cliText = ""
	acc.backgroundIdle = false
	acc.progress += 1
end

-- Whether a stderr line is agy-cli's background-task idle notice (d0544), not a quota wait.
function adapters.isAgyBackgroundIdle(line: string): boolean
	local lower = string.lower(line)
	return string.match(lower, "^%s*root agent idle; waiting for %d+ background task%(s%) to finish%s*$")
			~= nil
		or string.match(lower, "^%s*root agent idle; waiting for %d+ background tasks? to finish%s*$")
			~= nil
end

local AGY_IDLE_PREFIX = "root agent idle; waiting for "
local AGY_IDLE_SUFFIXES = {
	" background task(s) to finish",
	" background tasks to finish",
	" background task to finish",
}

-- Whether an incomplete stderr fragment could still complete to an agy-cli background-task idle line.
function adapters.isAgyBackgroundIdlePrefix(text: string): boolean
	local s = string.match(string.lower(text), "^%s*(.*)$") or ""
	if s == "" then
		return true
	end
	if #s <= #AGY_IDLE_PREFIX then
		return string.sub(AGY_IDLE_PREFIX, 1, #s) == s
	end
	if string.sub(s, 1, #AGY_IDLE_PREFIX) ~= AGY_IDLE_PREFIX then
		return false
	end
	local rest = string.sub(s, #AGY_IDLE_PREFIX + 1)
	local digits, after = string.match(rest, "^(%d+)(.*)$")
	if not digits or after == nil then
		return false
	end
	if after == "" then
		return true
	end
	for _, suf in AGY_IDLE_SUFFIXES do
		if #after <= #suf and string.sub(suf, 1, #after) == after then
			return true
		end
	end
	return adapters.isAgyBackgroundIdle(s)
end

-- Strips agy-cli background-task idle lines from stderr text and reports whether any matched.
function adapters.stripAgyBackgroundIdle(text: string): (string, boolean)
	local kept: { string } = {}
	local matched = false
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		if adapters.isAgyBackgroundIdle(line) then
			matched = true
		elseif line ~= "" then
			table.insert(kept, line)
		end
	end
	return table.concat(kept, "\n"), matched
end

-- Processes stderr text for waiting-phrase detection: strips agy-cli background-task idle lines and records the idle state.
function adapters.noteStderr(acc: Acc, runtime: string, text: string): string
	if runtime ~= "agy-cli" then
		return text
	end
	local stripped, matched = adapters.stripAgyBackgroundIdle(text)
	if matched then
		acc.backgroundIdle = true
	end
	return stripped
end

local function isNotice(j: { [string]: any }): boolean
	return j.type == "system"
		or j.type == "rate_limit_event"
		or j.event == "system"
		or j.event == "rate_limit_event"
end

local function noteCliText(acc: Acc, text: string)
	if text ~= "" then
		acc.cliText = if acc.cliText == "" then text else string.sub(acc.cliText .. "\n" .. text, -4096)
	end
end

local function noteCliNotice(acc: Acc, j: { [string]: any })
	local text = if type(j.error) == "string" and j.error ~= ""
		then j.error
		elseif type(j.message) == "string" then j.message
		else ""
	noteCliText(acc, text)
end

local function claudeFeed(acc: Acc, line: string)
	acc.note = ""
	local j = decode(line)
	if not j then
		noteCliText(acc, line)
		return
	end
	if j.session_id then
		acc.session = j.session_id
	end
	if j.type == "assistant" and type(j.message) == "table" then
		markProgress(acc)
		local m = j.message
		local id = if type(m.id) == "string" then m.id else "message"
		-- every content block of one message repeats its usage: count the message once, at its largest
		acc.byMessage[id] = math.max(acc.byMessage[id] or 0, snake(m.usage))
		sumLive(acc)
		local noted = noteFromMessage(m)
		if noted ~= "" then
			acc.note = noted
		end
		if type(m.content) == "table" then
			for _, block in m.content do
				if type(block) == "table" and block.type == "tool_use" and type(block.id) == "string" then
					acc.open[block.id] = true
				end
			end
		end
	elseif j.type == "user" and type(j.message) == "table" and type(j.message.content) == "table" then
		markProgress(acc)
		for _, block in j.message.content do
			if
				type(block) == "table"
				and block.type == "tool_result"
				and type(block.tool_use_id) == "string"
			then
				acc.open[block.tool_use_id] = nil
			end
		end
	elseif j.type == "rate_limit_event" then
		if type(j.rate_limit_info) == "table" then
			local info = j.rate_limit_info
			if info.status == "rejected" then
				acc.quota = `rate limit rejected ({tostring(info.rateLimitType or "?")}, resets {tostring(
					info.resetsAt or "?"
				)})`
			end
		end
	elseif j.type == "system" then
		-- the CLI's own notices (an API retry names its error): text the stall rule may read
		noteCliNotice(acc, j)
	elseif j.type == "result" then
		if type(j.modelUsage) == "table" then
			local n = 0
			for _, u in j.modelUsage do
				if type(u) == "table" then
					n += num(u.inputTokens) + num(u["cacheCreationInputTokens"]) + num(u.outputTokens)
				end
			end
			acc.final = n
		elseif type(j.usage) == "table" then
			acc.final = snake(j.usage)
		end
		if j.is_error == true or (type(j.subtype) == "string" and j.subtype ~= "success") then
			-- an error result is the CLI's report, not the model's prose
			local text = if type(j.result) == "string" and j.result ~= ""
				then j.result
				elseif type(j.subtype) == "string" then j.subtype
				else ""
			acc.errorText = text
			noteCliText(acc, text)
			if mentions(text, adapters.QUOTA) then
				acc.quota = acc.quota or text
			end
		else
			markProgress(acc)
		end
	elseif isNotice(j) or j.type == "error" or j.event == "error" or j.error ~= nil or j.is_error == true then
		if isNotice(j) then
			noteCliNotice(acc, j)
		end
	else
		markProgress(acc)
	end
end

-- Kimi's usage.record (session wire and the stream the same events use). Cache reads stay out.
local function kimiUsage(u: any): number
	if type(u) ~= "table" then
		return 0
	end
	return num(u.inputOther) + num(u.inputCacheCreation) + num(u.output)
end

local function kimiModel(id: string): string
	if string.sub(id, 1, 10) == "kimi-code-" then
		return "kimi-code/" .. string.sub(id, 11)
	end
	return id
end

local function kimiFeed(acc: Acc, line: string)
	acc.note = ""
	local j = decode(line)
	if not j then
		noteCliText(acc, line)
		return
	end
	if type(j.session_id) == "string" and j.session_id ~= "" then
		acc.session = j.session_id
	end
	if j.type == "usage.record" then
		markProgress(acc)
		acc.live += kimiUsage(j.usage)
		acc.final = acc.live
	elseif j.type == "error" or j.error ~= nil then
		local text = tostring(j.message or j.error or line)
		acc.errorText = text
		noteCliText(acc, text)
		if mentions(text, adapters.QUOTA) then
			acc.quota = text
		end
	elseif isNotice(j) then
		noteCliNotice(acc, j)
	elseif not (j.is_error == true) then
		markProgress(acc)
	end
end

local function grokFeed(acc: Acc, line: string)
	acc.note = ""
	local j = decode(line)
	if not j then
		noteCliText(acc, line)
		return
	end
	if j.type == "usage" then
		markProgress(acc)
		acc.live += snake(j.usage)
	elseif j.type == "end" then
		markProgress(acc)
		acc.final = snake(j.usage)
		if type(j.sessionId) == "string" then
			acc.session = j.sessionId
		end
	elseif j.type == "tool_call" and type(j.toolCallId) == "string" then
		markProgress(acc)
		acc.open[j.toolCallId] = true
		local name = if type(j.name) == "string" and j.name ~= "" then j.name else "tool"
		acc.note = `{name} {j.toolCallId}`
	elseif j.type == "tool_call_update" and type(j.toolCallId) == "string" then
		markProgress(acc)
		if j.status == "completed" or j.status == "failed" then
			acc.open[j.toolCallId] = nil
		end
	elseif j.type == "error" or j.error ~= nil then
		local text = tostring(j.message or j.error or j.data or line)
		acc.errorText = text
		noteCliText(acc, text)
		if mentions(text, adapters.QUOTA) then
			acc.quota = text
		end
	elseif isNotice(j) then
		noteCliNotice(acc, j)
	elseif not (j.is_error == true) then
		markProgress(acc)
	end
end

-- agent's line types (probes E1, E3): anything else is a stream the call cap can't be trusted on
local AGENT_TYPES =
	{ system = true, user = true, assistant = true, thinking = true, tool_call = true, result = true }
-- turns in a row with no model_call_id after which the call cap is unknown (fail closed: review 002 F8)
adapters.NO_ID_TURNS = 3

local function agentFeed(acc: Acc, line: string)
	acc.note = ""
	local j = decode(line)
	if not j then
		noteCliText(acc, line)
		acc.unknown = acc.unknown or "a line that is not JSON"
		return
	end
	if not AGENT_TYPES[j.type] then
		acc.unknown = acc.unknown or `a line of type {tostring(j.type)}`
	end
	if j.type == "result" then
		local u = j.usage
		if type(u) == "table" then
			acc.final = num(u.inputTokens) + num(u["cacheWriteTokens"]) + num(u.outputTokens)
		end
		if j.is_error == true then
			local text = tostring(j.result or j.subtype or "error")
			acc.errorText = text
			noteCliText(acc, text)
			if mentions(text, adapters.QUOTA) then
				acc.quota = text
			end
		elseif not ((type(j.subtype) == "string" and j.subtype ~= "success") or j.error ~= nil) then
			markProgress(acc)
		end
		return
	end
	if isNotice(j) then
		noteCliNotice(acc, j)
	elseif not (j.type == "error" or j.event == "error" or j.error ~= nil or j.is_error == true) then
		markProgress(acc)
	end
	if j.type == "user" then
		acc.inTurn = false
	end
	if j.type == "tool_call" and type(j.call_id) == "string" then
		if j.subtype == "started" then
			acc.open[j.call_id] = true
			local name = if type(j.name) == "string" and j.name ~= "" then j.name else "tool"
			local target = targetOf(j.input or j.arguments)
			acc.note = if target ~= "" then `{name} {target}` else name
		elseif j.subtype == "completed" then
			acc.open[j.call_id] = nil
			acc.inTurn = false
		end
	end
	-- a turn starts at the first thinking or assistant line, or tool call started without a model_call_id, after a user
	-- line or a finished tool call: a model call, counted even when it carries no model_call_id (the fallback count;
	-- review 003 F7: a stream of bare tool calls is turns too)
	local bareTool = j.type == "tool_call" and j.subtype == "started" and type(j.model_call_id) ~= "string"
	if j.type == "assistant" then
		local noted = noteFromMessage(j.message)
		if noted ~= "" then
			acc.note = noted
		end
	end
	if (j.type == "thinking" or j.type == "assistant" or bareTool) and not acc.inTurn then
		if acc.turns > 0 and not acc.turnHasId then
			acc.noIdTurns += 1
		elseif acc.turnHasId then
			acc.noIdTurns = 0
		end
		acc.turns += 1
		acc.inTurn = true
		acc.turnHasId = false
		acc.calls += 1
		if acc.noIdTurns >= adapters.NO_ID_TURNS then
			acc.unknown = acc.unknown
				or `{adapters.NO_ID_TURNS} turns with no model_call_id: max_calls can't be enforced`
		end
	end
	-- the calls themselves (probe E3): one per distinct model_call_id; an id inside a turn already counted is that
	-- turn's own. The running token count stays 0 and the row takes the result's real total (the user's decision)
	if type(j.model_call_id) == "string" and not acc.callIds[j.model_call_id] then
		acc.callIds[j.model_call_id] = true
		if acc.inTurn and not acc.turnHasId then
			acc.turnHasId = true
		else
			acc.calls += 1
		end
	elseif type(j.model_call_id) == "string" and acc.inTurn then
		acc.turnHasId = true
	end
end

-- agy's usage object: input + output (output holds the thinking tokens), cache reads left out.
local function agyUsage(u: any): number
	if type(u) ~= "table" then
		return 0
	end
	return num(u.input_tokens) + num(u.output_tokens)
end

-- agy 1.5.7 and 1.5.19 (c0175 E1, f0459 E5): `step_update` events (a tool or subagent step is ACTIVE, then DONE; an
-- agent_response step carries `usage` when DONE) and a final `result` with the total. An error is a `result` whose status
-- is not SUCCESS, with `error`.
local function agyFeed(acc: Acc, line: string)
	acc.note = ""
	local j = decode(line)
	if not j then
		noteCliText(acc, line)
		return
	end
	if j.event == "init" then
		markProgress(acc)
		if type(j.conversation_id) == "string" and j.conversation_id ~= "" then
			acc.session = j.conversation_id
		end
	elseif j.event == "step_update" and type(j.step_update) == "table" then
		markProgress(acc)
		local u = j.step_update
		if type(u.conversation_id) == "string" and u.conversation_id ~= "" and acc.session == nil then
			acc.session = u.conversation_id
		end
		local key = `step{tostring(u.step_index)}`
		if u.step_type == "tool" or u.step_type == "subagent" then
			if u.state == "ACTIVE" then
				acc.open[key] = true
				local name = if type(u.tool_name) == "string" and u.tool_name ~= ""
					then u.tool_name
					else "tool"
				local params = if type(u.tool_info) == "table" then u.tool_info.parameters else nil
				local target = targetOf(params)
				if target == "" and type(params) == "table" then
					for _, k in { "CommandLine", "AbsolutePath", "TargetFile", "Query", "Url" } do
						if type(params[k]) == "string" and params[k] ~= "" then
							target = words(params[k], 72)
							break
						end
					end
				end
				acc.note = if target ~= "" then `{name} {target}` else name
			else
				acc.open[key] = nil
			end
		elseif u.state == "DONE" and type(u.usage) == "table" then
			-- one count per step, however often its event repeats
			acc.byMessage[key] = agyUsage(u.usage)
			sumLive(acc)
		end
	elseif j.event == "result" then
		if type(j.result) == "table" then
			local r = j.result
			if type(r.conversation_id) == "string" and r.conversation_id ~= "" and acc.session == nil then
				acc.session = r.conversation_id
			end
			if type(r.usage) == "table" then
				local n = agyUsage(r.usage)
				if n > 0 then
					acc.final = n
				end
			end
			if r.status ~= "SUCCESS" then
				local text = if type(r.error) == "string" and r.error ~= ""
					then r.error
					else tostring(r.finished_reason or r.status or "error")
				acc.errorText = text
				noteCliText(acc, text)
				if mentions(text, adapters.QUOTA) then
					acc.quota = text
				end
			else
				markProgress(acc)
			end
		end
	elseif isNotice(j) then
		noteCliNotice(acc, j)
	elseif not (j.type == "error" or j.event == "error" or j.error ~= nil or j.is_error == true) then
		markProgress(acc)
	end
end

-- claude's own sandbox off, whatever the user's settings say, so the gate's jail can engage inside the step
-- (programme review E6; macOS can't nest sandboxes)
adapters.CLAUDE_SETTINGS = '{"sandbox":{"enabled":false}}'

-- What a runtime's step environment adds (review 004 F2, 005 F2): Claude Code never allows one shell command more than
-- BASH_MAX_TIMEOUT_MS (600 s by default), but an author waits on its nested review as one command
-- (`./zn dispatch zz-review …`), and reviews here take up to 29 minutes. Only the maximum is raised, to two hours (G22);
-- the default (120 s) stays, so a hung command is still a two-minute tool error the model recovers from, and the
-- headless section tells the author to pass a two-hour timeout on its review command alone. E15 measures the rest.
-- A variable added here goes on fence.STEP_VARS (unset for every spec run) or fence.STEP_HANDLED (d0298).
adapters.STEP_ENV = {
	["claude-cli"] = { BASH_MAX_TIMEOUT_MS = "7200000" },
} :: { [string]: { [string]: string } }

local function withEffort(args: { string }, flag: string, effort: string?): { string }
	if effort then
		table.insert(args, flag)
		table.insert(args, effort)
	end
	return args
end

local ADAPTERS: { [string]: Adapter } = {
	["claude-cli"] = {
		cli = "claude",
		runtime = "claude-cli",
		callCapped = false,
		argv = function(r: Request): { string }
			return withEffort({
				"claude",
				"-p",
				r.prompt,
				"--output-format",
				"stream-json",
				"--verbose",
				"--model",
				r.model,
				"--permission-mode",
				"bypassPermissions",
				"--permission-prompts",
				"none",
				"--session-id",
				r.session,
				"--settings",
				adapters.CLAUDE_SETTINGS,
			}, "--effort", r.effort)
		end,
		feed = claudeFeed,
	},
	["grok-cli"] = {
		cli = "grok",
		runtime = "grok-cli",
		callCapped = false,
		argv = function(r: Request): { string }
			return withEffort({
				"grok",
				"-p",
				r.prompt,
				"--output-format",
				"streaming-json",
				"-m",
				r.model,
				"--always-approve",
				"--cwd",
				r.cwd,
				"-s",
				r.session,
			}, "--reasoning-effort", r.effort)
		end,
		feed = grokFeed,
	},
	["kimi-cli"] = {
		cli = "kimi",
		runtime = "kimi-cli",
		callCapped = false,
		argv = function(r: Request): { string }
			return {
				"kimi",
				"-p",
				r.prompt,
				"--output-format",
				"stream-json",
				"-m",
				kimiModel(r.model),
			}
		end,
		feed = kimiFeed,
	},
	["agy-cli"] = {
		cli = "agy",
		runtime = "agy-cli",
		callCapped = false,
		argv = function(r: Request): { string }
			return withEffort({
				"agy",
				"-p",
				r.prompt,
				"--output-format",
				"stream-json",
				"--model",
				r.model,
				"--dangerously-skip-permissions",
			}, "--effort", r.effort)
		end,
		feed = agyFeed,
	},
	["cursor-cli"] = {
		cli = "agent",
		runtime = "cursor-cli",
		callCapped = true,
		argv = function(r: Request): { string }
			return {
				"agent",
				"-p",
				"--output-format",
				"stream-json",
				"--model",
				if r.effort then `{r.model}[effort={r.effort}]` else r.model,
				"--force",
				"--trust",
				"--sandbox",
				"disabled",
				"--workspace",
				r.cwd,
				r.prompt,
			}
		end,
		feed = agentFeed,
	},
}

function adapters.get(runtime: string): Adapter
	local a = ADAPTERS[runtime]
	if not a then
		error(`no adapter for runtime {runtime}`, 0)
	end
	return a
end

-- The outcome of a step that ended by itself: quota when the CLI said so (in its stream or its stderr), ok when it
-- exited 0 with no error. A count is the final one, or the running count when the stream ended before it. An exit 0
-- with neither is ok and unmeasured ("no token count"): missing measurement is not a failed stage. `runtime` is
-- kept so a caller can still name which CLI ended.
function adapters.finish(acc: Acc, exitOk: boolean, stderr: string, runtime: string): (Outcome, string)
	if acc.quota then
		return "quota", acc.quota
	end
	local w = mentions(stderr, adapters.QUOTA)
	if not exitOk and w then
		return "quota", (string.match(stderr, "[^\n]*$") or w)
	end
	if exitOk and not acc.errorText then
		if acc.final ~= nil or acc.live > 0 then
			return "ok", "done"
		end
		return "ok", `no token count ({runtime})`
	end
	local why = acc.errorText or (string.match(string.gsub(stderr, "%s+$", ""), "[^\n]*$") or "")
	return "failed", if why ~= "" then why else `{runtime} failed`
end

-- The count a step's row records: the CLI's final count when it gave one, else the running count.
function adapters.tokens(acc: Acc): number
	return acc.final or acc.live
end

return adapters
