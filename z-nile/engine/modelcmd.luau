--!strict
-- f0421 slice 2: `./zn model <activity|alias> [--risk <level> | --for <id>] [--cli <name>]` and `./zn model --can [--cli <name>]`.
-- The model an activity runs on for one CLI, in one line a shell or an agent can parse. Read-only: it publishes, locks and
-- writes nothing. It reads `.models.toml` as pinned on origin/main (models.walkAt), as `./zn rounds`, the dispatcher and
-- `work next` do, to the item's folder with `--for`. Exit 0 prints the line, exit 1 means the CLI cannot deliver (stderr
-- says why and what is waiting), exit 2 is a usage or configuration error.
local modelguard = require("./modelguard")
local models = require("./models")
local process = require("@lune/process")
local reviewrec = require("./reviewrec")
local rounds = require("./rounds")
local roundscmd = require("./roundscmd")
local sessionread = require("./sessionread")
local sh = require("../lib/sh")
local stdio = require("@lune/stdio")
local store = require("./store")

local modelcmd = {}

local USAGE =
	"usage: ./zn model <activity|alias> [--risk easy|normal|risky | --for <id>] [--cli <name>]\n       ./zn model --can [--cli <name>]"

-- The Agent tool's model word on claude: the family of a claude model id.
function modelcmd.subagentWord(cli: string, model: string): string
	if cli ~= "claude" then
		return "-"
	end
	return string.match(model, "^claude%-(haiku)%-")
		or string.match(model, "^claude%-(sonnet)%-")
		or string.match(model, "^claude%-(opus)%-")
		or string.match(model, "^claude%-(fable)%-")
		or "-"
end

-- The one line: every field `key=value`, `-` for none.
-- A review whose writer's model is known ends with `same-model=yes` when it runs on that model (allowed, not preferred) and
-- `same-model=no` when it does not; a line whose writer is unknown has no such field.
function modelcmd.line(activity: string?, level: string?, spec: models.Spec, same: boolean?): string
	local fields = {
		`activity={activity or "-"}`,
		`level={level or "-"}`,
		`cli={spec.cli}`,
		`alias={spec.alias or "-"}`,
		`model={spec.model}`,
		`effort={spec.effort or "-"}`,
		`context={if spec.context then tostring(spec.context) else "-"}`,
		`subagent={modelcmd.subagentWord(spec.cli, spec.model)}`,
	}
	if same ~= nil then
		table.insert(fields, `same-model={if same then "yes" else "no"}`)
	end
	return table.concat(fields, " ")
end

-- f0459: a session's model is read, never declared. agy is the one CLI with no subagents whose table holds several models
-- (agy runs Gemini 4 Neon to write and Gemini 4 Argon to review, but one session runs one model): its model is the last
-- finished model step of its transcript.jsonl (sessionread.agyModel), read at each call so a /model change is seen.

-- The model this session runs, or nil, and the one plain line when it must be named and cannot be. A CLI with one model, or
-- with subagents, needs nothing.
function modelcmd.sessionModel(
	env: { [string]: string? },
	layers: { models.Layer },
	cli: string
): (string?, string?)
	if not models.needsSession(layers, cli) then
		return nil, nil
	end
	local held = models.modelsOf(layers, cli)
	if not models.SESSION_READ[cli] or cli ~= "agy" then
		return nil,
			`{cli} runs more than one model ({table.concat(held, ", ")}) and z-nile reads no session file of {cli} that names the one this session runs`
	end
	local named, why = sessionread.agyModel(env)
	if named == nil then
		return nil,
			`{cli} runs more than one model ({table.concat(held, ", ")}): {why or "its session names none"}`
	end
	if not table.find(held, named) then
		-- the way out names the table's own models
		return nil,
			`{named} is not a model of {cli} ({table.concat(held, ", ")}): switch the session to one of them (/model), or place the model in .models.toml`
	end
	return named, nil
end

-- The session variables that name a CLI, the one definition (the spec runner clears them, tests/lib/fence.luau CLI_VARS).
modelcmd.SESSION_VARS = {
	{ "CLAUDE_CODE_SESSION_ID", "claude" },
	{ "KIMI_SESSION_ID", "kimi" },
	{ "GROK_SESSION_ID", "grok" },
	{ "ANTIGRAVITY_CONVERSATION_ID", "agy" },
}

-- The CLI: `--cli`, then ZN_CLI, then the session's own variable (CLAUDE_CODE_SESSION_ID is claude, KIMI_SESSION_ID is
-- kimi, GROK_SESSION_ID is grok). A CLI started from another's shell inherits that one's variable too, so with more than
-- one set the answer is a problem naming them, never a guess. Returns the CLI, or nil and why not.
function modelcmd.cliOf(flag: string?, env: { [string]: string? }): (string?, string?)
	if flag ~= nil and flag ~= "" then
		return flag, nil
	end
	local named = env.ZN_CLI
	if named ~= nil and named ~= "" then
		return named, nil
	end
	local found: { string } = {}
	local vars: { string } = {}
	for _, pair in modelcmd.SESSION_VARS do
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

-- f0421 slice 3 (review-005 F4): the mark a row carries when the engine neither started nor read its model: the row's CLI is
-- not one whose session file the engine reads (models.SESSION_READ) and no ./zn dispatch step started it. `(declared)`.
-- nil for a row whose CLI nothing names.
-- `env` is the command's environment; `model` the row's, when it was not read from a session file.
function modelcmd.declaredNote(model: string?, env: { [string]: string? }): string?
	if model == nil or model == "" or (env.ZN_DISPATCH or "") ~= "" then
		return nil
	end
	local cli = modelcmd.cliOf(nil, env)
	if cli == nil or table.find(models.CLIS, cli) == nil or models.SESSION_READ[cli] then
		return nil
	end
	return "(declared)"
end

local function die(code: number, message: string): never
	stdio.ewrite(`{message}\n`)
	return process.exit(code)
end

local function envNow(): { [string]: string? }
	return {
		ZN_CLI = process.env.ZN_CLI,
		CLAUDE_CODE_SESSION_ID = process.env.CLAUDE_CODE_SESSION_ID,
		KIMI_SESSION_ID = process.env.KIMI_SESSION_ID,
		GROK_SESSION_ID = process.env.GROK_SESSION_ID,
		ANTIGRAVITY_CONVERSATION_ID = process.env.ANTIGRAVITY_CONVERSATION_ID,
		ANTIGRAVITY_APP_DATA_DIR = process.env.ANTIGRAVITY_APP_DATA_DIR,
	}
end

-- The model an activity needs on `cli` at `level`, resolved as `./zn model` resolves it (one definition: the guard asks
-- here too). `session` is the model the session runs, when it matters. Or nil and the line saying why the CLI cannot
-- deliver it and what waits.
function modelcmd.expected(
	layers: { models.Layer },
	cli: string,
	activity: string,
	level: rounds.Level,
	authors: { string },
	session: string?
): (models.Spec?, string?)
	local spec, why = models.resolveReview(layers, cli, activity, level, authors, session)
	if spec == nil then
		local need = models.need(layers, activity, level)
		local what = `{activity}/{level} ({need})`
		local waiting = models.waiting(layers, activity, level)
		return nil, `{cli} cannot deliver {what}: {why}; waiting for a worker with {waiting}`
	end
	return spec, nil
end

-- `.models.toml` as pinned on origin/main (as `./zn rounds`, the dispatcher and `work next` read it), to the folder `dir`;
-- nil when origin/main cannot be read.
function modelcmd.layersAt(dir: string): { models.Layer }?
	if not sh.run("git", { "rev-parse", "--verify", "-q", "origin/main" }).ok then
		return nil
	end
	return models.walkAt(dir, function(rel: string): string?
		local shown = sh.run("git", { "show", `origin/main:{rel}` })
		return if shown.ok then shown.stdout else nil
	end, function(): boolean
		return false
	end)
end

-- The environment the guard and `./zn model` read to tell the CLI and its session.
function modelcmd.envNow(): { [string]: string? }
	return envNow()
end

-- f0459: the lifecycle guard's edge. Asked first thing by `status <id> preparing|prepared`, `commit`, `finish` and `done`: from
-- an agy session (not a dispatched step) it gathers the facts (the session's model from its transcript, the model the
-- command's activity needs, resolved as `./zn model` resolves it) and dies with modelguard's refusal; every other session
-- and a terminal return at once, before anything is read. `key` is a modelguard.ACTIVITY key; `itemId` the item the activity is
-- for (its level picks the model).
function modelcmd.guardModel(key: string, itemId: string)
	local env = envNow()
	local cli = modelcmd.cliOf(nil, env)
	local dispatched = (process.env.ZN_DISPATCH or "") ~= ""
	if cli ~= "agy" or dispatched then
		return
	end
	local activity = modelguard.ACTIVITY[key]
	local session, sessionWhy = sessionread.agyModel(env)
	local expected: string? = nil
	local expectedWhy: string? = nil
	local layers = modelcmd.layersAt(".")
	if layers == nil then
		expectedWhy = "cannot read .models.toml from origin/main: fetch, or check the remote"
	else
		local item = store.get(itemId)
		local spec, why = modelcmd.expected(layers, cli, activity, roundscmd.levelOf(item, "."), {}, nil)
		expected = if spec then spec.model else nil
		expectedWhy = why
	end
	local refusal = modelguard.check({
		command = key,
		id = itemId,
		cli = cli,
		dispatched = dispatched,
		session = session,
		sessionWhy = sessionWhy,
		expected = expected,
		expectedWhy = expectedWhy,
	})
	if refusal ~= nil then
		die(1, refusal)
	end
end

function modelcmd.run(pos: { string }, opts: { [string]: { string } })
	for k in opts do
		if k ~= "--risk" and k ~= "--for" and k ~= "--cli" and k ~= "--can" then
			die(2, `model: unknown option {k}\n{USAGE}`)
		end
	end
	local can = opts["--can"] ~= nil
	local target = pos[1]
	if
		(can and (target ~= nil or opts["--risk"] ~= nil or opts["--for"] ~= nil))
		or (not can and target == nil)
		or #pos > 1
	then
		die(2, `model: {if can then "--can takes only --cli" else "name an activity or an alias"}\n{USAGE}`)
	end
	if opts["--risk"] ~= nil and opts["--for"] ~= nil then
		die(2, `model: --risk and --for both name the level: pass one\n{USAGE}`)
	end
	local found, clash = modelcmd.cliOf(if opts["--cli"] then opts["--cli"][1] else nil, envNow())
	local cli: string = found
		or die(
			2,
			if clash
				then `model: {clash}`
				else "model: which CLI is this? pass --cli <name> or set ZN_CLI (claude, grok, agent, kimi, agy)"
		)
	if not table.find(models.CLIS, cli) then
		die(2, `model: {cli} is not a supported CLI ({table.concat(models.CLIS, ", ")})`)
	end
	local isAlias = target ~= nil and table.find(models.ALIASES, target) ~= nil
	if target ~= nil and not isAlias and not models.isActivity(target) then
		die(
			2,
			`model: {target} is not an activity or an alias ({table.concat(models.ACTIVITIES, ", ")}; {table.concat(
				models.ALIASES,
				", "
			)})`
		)
	end
	local function go(): ()
		-- the item's folder (the root alone without --for), and the level: --risk, else the item's, else normal
		local dir = "."
		local level: rounds.Level = "normal"
		local forItem: store.Item? = nil
		if opts["--for"] ~= nil then
			local id = opts["--for"][1]
			local item = store.get(id)
			dir = item.dir
			forItem = item
			level = roundscmd.levelOf(item, ".")
		elseif opts["--risk"] ~= nil then
			local lvl, problem = rounds.level(opts["--risk"][1])
			if lvl == nil or opts["--risk"][1] == "" then
				die(2, `model: --risk: {problem or "risk is empty: easy, normal or risky"}`)
			end
			level = lvl :: rounds.Level
		end
		local layers = modelcmd.layersAt(dir)
			or die(2, "model: cannot read .models.toml from origin/main: fetch, or check the remote")
		local session, sessionProblem = modelcmd.sessionModel(envNow(), layers, cli)
		if sessionProblem ~= nil then
			die(2, `model: {sessionProblem}`)
		end
		if can then
			print(table.concat(models.canList(layers, cli, session), ","))
			return
		end
		local name = target :: string
		if isAlias then
			local spec, why = models.resolveAlias(layers, cli, name)
			if spec == nil then
				die(1, `model: {cli} cannot deliver {name}: {why}`)
			end
			if session ~= nil and (spec :: models.Spec).model ~= session then
				die(
					1,
					`model: {cli} cannot deliver {name}: this session runs {session}, and {name} on {cli} is {(
						spec :: models.Spec
					).model}`
				)
			end
			print(modelcmd.line(nil, nil, spec :: models.Spec))
			if models.config(layers).legacy then
				stdio.ewrite(
					`model: this walk has no [activities] yet: {name} is the implementation role's model on {cli}\n`
				)
			end
			return
		end
		local activity = name
		-- the models that wrote the text a review reads: the spend rows of the item `--for` names. Every raft's final review is
		-- its one review of the code (c0458); when no row names its builder, the builder is only guessed and nothing is
		-- reported against the guess
		local authors: { string } = {}
		local authorNote: string? = nil
		local phase = reviewrec.WRITER_PHASE[activity]
		if forItem ~= nil and phase ~= nil then
			local wrote, unread = reviewrec.spendWriters(forItem, phase, ".")
			authors = wrote
			if unread ~= nil then
				authorNote =
					`model: the writer's model could not be read ({unread}): same-model is not reported`
			end
		end
		-- c0458 (R0159 final-review-001 F10): every raft's final review is its one review, so the builder's model is
		-- guessed for every raft with no build row, as the dispatcher does (dispatcher.resolve)
		if forItem ~= nil and forItem.kind == "raft" and activity == "final-review" and #authors == 0 then
			local guess = models.builderGuess(layers, cli, level)
			authorNote = if guess ~= nil
				then `model: the builder's model is a guess ({guess}: what code resolves to on {cli}; no spend row names it): same-model is not reported`
				else `model: the builder's model could not be read: same-model is not reported`
		end
		local spec, why = modelcmd.expected(layers, cli, activity, level, authors, session)
		if spec == nil then
			die(1, `model: {why}`)
		end
		local spec2 = spec :: models.Spec
		print(modelcmd.line(activity, level, spec2, if #authors > 0 then spec2.sameAsAuthor == true else nil))
		if authorNote then
			stdio.ewrite(authorNote .. "\n")
		end
	end
	local ok, err = pcall(go :: () -> any)
	if not ok then
		die(2, `model: {err}`)
	end
end

return modelcmd
