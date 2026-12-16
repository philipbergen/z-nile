--!strict
-- f0421 slice 2: `./zn model <activity|alias> [--risk <level> | --for <id>] [--cli <name>]` and `./zn model --can [--cli <name>]`.
-- The model an activity runs on for one CLI, in one line a shell or an agent can parse. Read-only: it publishes, locks and
-- writes nothing. It reads `.models.toml` as pinned on origin/main (models.walkAt), as `./zn rounds`, the dispatcher and
-- `work next` do, to the item's folder with `--for`. Exit 0 prints the line, exit 1 means the CLI cannot deliver (stderr
-- says why and what is waiting), exit 2 is a usage or configuration error.
local autospend = require("./autospend")
local fs = require("@lune/fs")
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

-- the CLIs that print the ids they run (`<cli> models`): a refusal names that command
local LISTS: { [string]: boolean } = { agent = true, agy = true, grok = true }

-- The model this session runs, or nil, and the one plain line when it must be known and cannot be (or is not the CLI's).
-- A CLI with one model, or with subagents, needs nothing. agy's is read from its live transcript (f0459) and agent's
-- from grok-session-model, so a /model change is seen at the next command; no variable names it.
function modelcmd.sessionModel(
	env: { [string]: string? },
	layers: { models.Layer },
	cli: string
): (string?, string?)
	if not models.needsSession(layers, cli) then
		return nil, nil
	end
	local held = models.modelsOf(layers, cli)
	local named: string? = nil
	local why: string? = nil
	if cli == "agy" then
		named, why = sessionread.agyModel(env)
	elseif cli == "agent" then
		named, why = sessionread.agentModel(env)
	else
		-- final-review-001 F2: the engine reads no session model for this CLI, so the way out is the table
		return nil,
			`{cli} runs more than one model ({table.concat(held, ", ")}) and z-nile cannot read which one this session runs: give {cli} one model in .models.toml`
	end
	if named == nil then
		return nil, `{cli} runs more than one model ({table.concat(held, ", ")}): {why}`
	end
	if not table.find(held, named) then
		return nil,
			`{named} is not a model of {cli} ({table.concat(held, ", ")}): switch this session with /model to one of them{if LISTS[cli]
				then ` (\`{cli} models\` prints the ids)`
				else ""}, or place the model in .models.toml`
	end
	return named, nil
end

-- The session variables that name a CLI, the one definition (the spec runner clears them, tests/lib/fence.luau CLI_VARS).
modelcmd.SESSION_VARS = sessionread.SESSION_VARS

-- The CLI: `--cli`, then ZN_CLI, then the session's own variable (CLAUDE_CODE_SESSION_ID is claude, KIMI_SESSION_ID is
-- kimi, GROK_SESSION_ID is grok, ANTIGRAVITY_CONVERSATION_ID is agy). A CLI started from another's shell inherits that one's variable too, so with more than
-- one set the answer is a problem naming them, never a guess. Returns the CLI, or nil and why not.
modelcmd.cliOf = sessionread.cliOf

-- f0421 slice 3 (review-005 F4): the mark a row carries when the engine neither started nor read its model: the row's CLI is
-- not one whose session file the engine reads (models.SESSION_READ) and no ./zn dispatch step started it. `(declared)`; nil
-- for a row whose CLI nothing names. `env` is the command's environment; `model` the row's.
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

-- f0459 final-review-001 F1: the note a row carries when an interactive agy session records another model than the one its
-- transcript names (what `(declared; the session declared …)` said of the variable before f0459), or nil: no model given,
-- another session, a dispatched step, the same model, or a transcript that cannot be read (the guard has refused that one).
function modelcmd.sessionNote(model: string?, env: { [string]: string? }): string?
	if model == nil or model == "" or not modelcmd.agySession(env) then
		return nil
	end
	local named = sessionread.agyModel(env)
	if named == nil or string.lower(named) == string.lower(model) then
		return nil
	end
	return `(agy's transcript names {named})`
end

-- f0459: whether this command runs in an interactive agy session: the environment names agy (modelcmd.cliOf) and no
-- ./zn dispatch step started it. Only then is agy's transcript read for a row or judged by the guard.
modelcmd.agySession = sessionread.agySession

local function die(code: number, message: string): never
	stdio.ewrite(`{message}\n`)
	return process.exit(code)
end

-- The variables the command reads: the CLI's, the session's and whether a dispatched step runs it.
modelcmd.envNow = sessionread.envNow
local envNow = modelcmd.envNow

-- `.models.toml` as pinned on origin/main, walked to `dir` (an item's folder, or "." for the root alone).
function modelcmd.layersAt(dir: string): { models.Layer }
	return models.walkAt(dir, function(rel: string): string?
		local shown = sh.run("git", { "show", `origin/main:{rel}` })
		return if shown.ok then shown.stdout else nil
	end, function(): boolean
		return false
	end)
end

-- The spec `cli` runs `activity` on at `level` for a text `authors` wrote, or nil and the refusal's words (what it
-- needs and who it waits for). The one resolution: `./zn model` prints it and the lifecycle guard (modelguard) judges a
-- session against it, so the two never differ. `session` filters only a CLI that cannot hand the activity on.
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
		local waiting = models.waiting(layers, activity, level)
		return nil,
			`{cli} cannot deliver {activity}/{level} ({need}): {why}; waiting for a worker with {waiting}`
	end
	return spec, nil
end

-- The claim stamp (`preparing-…`) of a document's text, or nil. Pure. final-review-001 F7: the status is the front
-- matter's (store.frontOf, the one reader), never a body line that quotes a stamp; a prepared item is not claimed.
function modelcmd.claimIn(text: string): string?
	local status = store.frontOf(text).status or ""
	return string.match(status, "^(preparing%-[%w%-]+)$")
end

-- f0459: whether `item` is claimed (`preparing`) on origin/main, so a dispatched step that claims must be given it.
function modelcmd.claimOf(item: store.Item): string?
	local shown = sh.run("git", { "show", `origin/main:{item.doc}` })
	if not shown.ok then
		return nil
	end
	return modelcmd.claimIn(shown.stdout)
end

-- f0459 (design-review-003 F1, F2): what a hand-off to a step that claims first (z-design, z-raft) must say. The step
-- works in the worktree the dispatcher gives it (`.worktree/prep-<slug>`, `.worktree/raft-<r>`); its own claim succeeds only
-- when the item is unclaimed, so a claim that worktree remembers (`.cache/tracker-claim-<id>` holding origin/main's stamp)
-- is given back first, after what that worktree holds is committed; a claim it does not remember (another terminal's, or a
-- raft's that `status <R> preparing` made, which nothing remembers) blocks the hand-off. Returns the words to put before
-- the dispatch line (nil: none), or the reason the hand-off cannot be made, and the worktree's name.
function modelcmd.handOffFirst(activity: string, item: store.Item, raft: string?): (string?, string?, string?)
	local step = models.DISPATCH_STEP[models.writerOf(activity)]
	local giveBack = modelguard.giveBack(activity, item.id, raft)
	if step == nil or giveBack == nil then
		return nil, nil, nil
	end
	local targetId = modelguard.target(activity, item.id, raft)
	local target = store.get(targetId)
	local name = if step.step == "z-design" then `prep-{target.slug}` else `raft-{string.lower(targetId)}`
	local stamp = modelcmd.claimOf(target)
	if stamp == nil then
		return nil, nil, name
	end
	local common = sh.run("git", { "rev-parse", "--path-format=absolute", "--git-common-dir" })
	local top = if common.ok then (string.gsub(sh.trim(common.stdout), "/%.git$", "")) else "."
	local dir = `{top}/.worktree/{name}`
	local memo = `{dir}/.cache/tracker-claim-{targetId}`
	local held = if fs.isFile(memo) then sh.trim(fs.readFile(memo)) else ""
	if held ~= stamp then
		local why =
			`{targetId} is claimed on origin/main ({stamp}) and {name}, where a dispatched {step.step} works, does not hold that claim, so the step could not claim it`
		if step.step == "z-raft" then
			return nil,
				`{why}: if this worktree claimed it with ./zn status {targetId} preparing (which no worktree remembers), give it back with ./zn status {targetId} new and ask again; else it waits for the claim's holder`,
				name
		end
		return nil, `{why}: it waits for the claim's holder`, name
	end
	local dirty = fs.isDir(dir) and sh.run("git", { "-C", dir, "status", "--porcelain" }).stdout ~= ""
	local commit = if dirty
		then `commit what {name} holds (git -C {dir} add -A && git -C {dir} commit -m "{targetId}: draft before the hand-off"), `
		else ""
	local back = if step.step == "z-raft" then `./zn release {targetId}` else giveBack
	return `{commit}give the claim back with {back}, then `, nil, name
end

-- The raft an item belongs to: itself, or the raft its document names (nil when it has none).
function modelcmd.raftOf(item: store.Item): string?
	if item.kind == "raft" then
		return item.id
	end
	local raft = store.readFront(item.doc).raft
	return if type(raft) == "string" and raft ~= "" then raft else nil
end

-- The models that wrote the text a review of `item` reads (its spend rows), and the note when they cannot be read.
function modelcmd.authorsOf(item: store.Item?, activity: string): ({ string }, string?)
	local phase = reviewrec.WRITER_PHASE[activity]
	if item == nil or phase == nil then
		return {}, nil
	end
	local wrote, unread = reviewrec.spendWriters(item, phase, ".")
	if unread ~= nil then
		return wrote, `model: the writer's model could not be read ({unread}): same-model is not reported`
	end
	return wrote, nil
end

-- f0459: the lifecycle model guard at the edge. `command` is a key of modelguard.ACTIVITY and `id` the item `./zn model
-- --for` takes for it. Gathers the facts (the environment, the transcript's model, the model the activity needs as
-- `./zn model` resolves it from origin/main's .models.toml at the item's level, and for a review's file the model the
-- dispatcher recorded for it) and exits 1 with the refusal when modelguard.check gives one. Nothing else is read for a
-- session that is not agy's or agent's.
function modelcmd.guard(
	command: string,
	id: string,
	extra: { review: string?, flag: string?, raft: string?, phase: string? }?
)
	local env = envNow()
	local dispatched = (env.ZN_DISPATCH or "") ~= ""
	local cli, clash = modelcmd.cliOf(nil, env)
	local agyClash = if cli == nil
			and clash ~= nil
			and (env.ANTIGRAVITY_CONVERSATION_ID or "") ~= ""
		then clash
		else nil
	local watched = cli == "agy" or cli == "agent"
	if dispatched or (not watched and agyClash == nil) then
		return
	end
	local facts: modelguard.Facts =
		{ command = command, id = id, cli = cli, clash = agyClash, dispatched = false }
	if watched then
		local who = cli :: string
		local activity = modelguard.ACTIVITY[command]
		local ok, err = pcall(function()
			if not sh.run("git", { "rev-parse", "--verify", "-q", "origin/main" }).ok then
				error("cannot read .models.toml from origin/main: fetch, or check the remote", 0)
			end
			local item = store.get(id)
			local layers = modelcmd.layersAt(item.dir)
			facts.raft = (extra and extra.raft) or modelcmd.raftOf(item)
			facts.session, facts.sessionWhy = modelcmd.sessionModel(env, layers, who)
			if facts.session == nil and facts.sessionWhy == nil then
				-- a table that gives this CLI one model needs no session model to pick an answer, but the guard still
				-- judges the session's own: the file's model, or why it cannot be read. Call each reader on its own
				-- branch: luau-lsp will not call a union of the two function types.
				if who == "agent" then
					facts.session, facts.sessionWhy = sessionread.agentModel(env)
				else
					facts.session, facts.sessionWhy = sessionread.agyModel(env)
				end
			end
			local authors = modelcmd.authorsOf(item, activity)
			local spec, why =
				modelcmd.expected(layers, who, activity, roundscmd.levelOf(item, "."), authors, nil)
			facts.expected = if spec then spec.model else nil
			facts.expectedWhy = why
			facts.phase = extra and extra.phase
			facts.review = extra and extra.review
			if command == "status-prepared" or command == "status-raft-prepared" then
				facts.handOff, facts.blocked, facts.worktree =
					modelcmd.handOffFirst(activity, item, facts.raft)
			end
			-- design-review-002 F5: work committed on a layer branch is the layer issue's (zz-execute's --for <issue>) or
			-- the raft's (what a dispatched z-code runs on): the same activity at the raft's level is accepted too
			if
				facts.raft ~= nil
				and facts.raft ~= id
				and item.kind == "issue"
				and command ~= "commit-final-review"
			then
				local raftItem = store.get(facts.raft :: string)
				local raftSpec = modelcmd.expected(
					layers,
					who,
					activity,
					roundscmd.levelOf(raftItem, "."),
					modelcmd.authorsOf(raftItem, activity),
					nil
				)
				facts.also = if raftSpec then raftSpec.model else nil
			end
			if extra and extra.review and facts.raft then
				local buffer = require("./buffer")
				local costrow = require("./costrow")
				local path = costrow.bufferFile(".")
				local body = if fs.isFile(path) then fs.readFile(path) else ""
				facts.recorded =
					modelguard.recordedModel(buffer.parse(body) :: any, facts.raft :: string, extra.review)
				facts.flag = extra.flag
			end
		end)
		if not ok then
			die(1, `{command}: the model guard cannot judge this {cli} session: {err}`)
		end
	end
	local why = modelguard.check(facts)
	if why ~= nil then
		die(1, why)
	end
end

function modelcmd.run(pos: { string }, opts: { [string]: { string } }, spendIO: autospend.IO?)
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
		if not sh.run("git", { "rev-parse", "--verify", "-q", "origin/main" }).ok then
			die(2, "model: cannot read .models.toml from origin/main: fetch, or check the remote")
		end
		local layers = modelcmd.layersAt(dir)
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
		local authors, authorNote = modelcmd.authorsOf(forItem, activity)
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
		local line =
			modelcmd.line(activity, level, spec2, if #authors > 0 then spec2.sameAsAuthor == true else nil)
		-- f0459: an interactive agy session on another of agy's models hands the activity to a dispatched step
		local handOff = session ~= nil
			and spec2.model ~= session
			and models.delegated(cli, activity)
			and sessionread.delegatingSession(envNow())
		local note: string? = nil
		if handOff then
			-- built before anything is printed: a line that cannot be built prints no run=dispatch (design-review-002 F1)
			local id = if forItem ~= nil then forItem.id else "<id>"
			local raft = if forItem then modelcmd.raftOf(forItem) else nil
			local command = modelguard.dispatchLine(activity, id, raft, cli)
			local stepFor = modelguard.target(activity, id, raft)
			-- design-review-002 F4, design-review-003 F1, F2: a step that claims first is handed only a claim it can take
			local first, blocked = nil, nil
			if forItem ~= nil then
				first, blocked = modelcmd.handOffFirst(activity, forItem, raft)
			end
			if blocked then
				die(1, `model: {blocked}`)
			end
			line = `{line} session={session} run=dispatch`
			note =
				`model: this session runs {session}: {first or ""}run {command} in the background and follow it with ./zn dispatch status {stepFor}`
		end
		print(line)
		if note then
			stdio.ewrite(note .. "\n")
		end
		if authorNote then
			stdio.ewrite(authorNote .. "\n")
		end
		if spendIO ~= nil and forItem ~= nil and forItem.state ~= "done" then
			local io = spendIO :: autospend.IO
			if activity == "design-review" and forItem.kind == "issue" then
				local roundNum = 0
				for _, f in io.readFiles(forItem.dir) do
					local n = tonumber(string.match(f, "^design%-review%-(%d+)%.md$"))
					if n and n > roundNum then
						roundNum = n
					end
				end
				if roundNum == 0 then
					autospend.row(io, forItem.id, "prep-piece", "")
				else
					autospend.row(io, forItem.id, "design-review", autospend.closesAs(roundNum))
				end
			elseif activity == "raft-review" and forItem.kind == "raft" then
				autospend.row(io, forItem.id, "prep-piece", "")
			elseif activity == "design-answer" then
				local info = io.readItem(forItem.id)
				if info then
					local existing: { any } = {}
					if info.kind == "raft" then
						local dirs: { [string]: string } = info.memberDirs or {}
						for _, mdir in dirs do
							for _, r in io.readRows(mdir) do
								table.insert(existing, r)
							end
						end
					else
						existing = io.readRows(info.dir) :: { any }
					end
					local raftId = if info.kind == "raft" then forItem.id else nil
					local pending = autospend.unrowed(
						io.readFiles(info.dir),
						existing,
						io.readFiledLog(forItem.id),
						raftId
					)
					if #pending > 0 then
						autospend.row(io, forItem.id, "design-review", pending[1])
					end
				end
			end
		end
	end
	local ok, err = pcall(go :: () -> any)
	if not ok then
		die(2, `model: {err}`)
	end
end

return modelcmd
