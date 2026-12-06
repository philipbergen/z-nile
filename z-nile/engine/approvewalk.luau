--!strict
-- f0423 step 1: the walkthrough forms of `./zn approve` (the edge; the rules are waiting.luau's and the run folder's
-- are approverun.luau's). A scope (`R0050`, `--walk <id>`, or none) becomes a run: what waits, in order, and a brief.
-- The person's session reads the brief and writes rulings with `--ruling`; only `--apply`, typed on the real terminal,
-- records anything, one `y` per ruling, and only on the design that was walked. `main.luau` hands over the parsed
-- arguments and the few helpers it owns (`Ctx`); this module never requires it.
local agentenv = require("./agentenv")
local approvalLib = require("./approval")
local approvalfacts = require("./approvalfacts")
local approveplace = require("./approveplace")
local approverun = require("./approverun")
local closing = require("./closing")
local contract = require("./contract")
local depgraph = require("./depgraph")
local dispatcher = require("./dispatcher")
local fs = require("@lune/fs")
local guesses = require("./guesses")
local layergit = require("./layergit")
local livecall = require("./livecall")
local models = require("./models")
local openlist = require("./openlist")
local process = require("@lune/process")
local projects = require("./projects")
local publish = require("./publish")
local questionsLib = require("./questions")
local rounds = require("./rounds")
local sendback = require("./sendback")
local serde = require("@lune/serde")
local sh = require("../lib/sh")
local spend = require("./spend")
local stdio = require("@lune/stdio")
local store = require("./store")
local tributaries = require("./tributaries")
local waiting = require("./waiting")

local approvewalk = {}

export type Ctx = {
	fail: (string) -> never,
	terminal: () -> boolean, -- a controlling terminal opens
	hasOrigin: () -> boolean,
	worktrees: () -> { approveplace.Tree },
	projectRoot: () -> string?, -- the folder's project root, for no scope (read only when it is asked for)
	refreshThemes: ((root: string) -> ())?, -- f0437: made again after the approval facts, in a pcall: it never fails the queue
	refuseStale: (() -> ())?,
	pullMain: (() -> string?)?,
	publishing: (() -> boolean)?,
}

local RULING_OPTS = {
	["--ruling"] = true,
	["--stage"] = true,
	["--guess"] = true,
	["--note"] = true,
	["--lesson"] = true,
	["--ask"] = true,
	["--into"] = true,
}

local function say(text: string)
	stdio.write(text .. "\n")
end

-- ---------------------------------------------------------------- the refusals

-- The guard every form that starts a walk or records runs first: not under the dispatcher, not inside a walkthrough
-- session, not inside an agent session (any marker agentenv lists), and only on a terminal. `hint` is the command the
-- person runs themselves; `what` leads the message (empty for none). The engine's refusal is the real guard: the
-- hook refuses only the obvious forms.
-- The refusal for a shell that carries an agent marker: the one place the message is built.
function approvewalk.markerRefusalFor(lead: string, cmdName: string, marker: string): string
	if cmdName == "approve" then
		return `{lead}approve is refused inside an agent session ({marker} is set): only the person records an approval, in their own terminal. If this is your own terminal, open a new one that no agent CLI started.`
	end
	return `{lead}{cmdName} is refused inside an agent session ({marker} is set): only the person records a {cmdName}, in their own terminal. If this is your own terminal, open a new one that no agent CLI started.`
end

function approvewalk.markerRefusal(lead: string, marker: string): string
	return approvewalk.markerRefusalFor(lead, "approve", marker)
end

function approvewalk.refuseOwnerEnv(ctx: Ctx, cmdName: string, what: string, hint: string)
	local lead = if what ~= "" then `{what}: ` else ""
	local dispatched = process.env.ZN_DISPATCH
	if dispatched and dispatched ~= "" then
		ctx.fail(`{lead}{cmdName} is refused while ZN_DISPATCH is set. Run {hint} yourself, in a terminal.`)
	end
	local session = process.env.ZN_APPROVE_SESSION
	if session and session ~= "" then
		if cmdName == "approve" then
			ctx.fail(
				`{lead}approve is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records an approval. Write rulings with ./zn approve --ruling, then ask the person to run ./zn approve --apply {session} in a terminal.`
			)
		end
		ctx.fail(
			`{lead}{cmdName} is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records a {cmdName}. Write rulings with ./zn approve --ruling, then ask the person to run ./zn approve --apply {session} in a terminal.`
		)
	end
	local marker = agentenv.firstSet(process.env :: any, agentenv.MARKERS)
	if marker then
		ctx.fail(approvewalk.markerRefusalFor(lead, cmdName, marker))
	end
end

function approvewalk.refuseAgentFor(ctx: Ctx, cmdName: string, what: string, hint: string)
	approvewalk.refuseOwnerEnv(ctx, cmdName, what, hint)
	local lead = if what ~= "" then `{what}: ` else ""
	if not ctx.terminal() then
		ctx.fail(
			`{lead}{cmdName} is refused without a terminal on stdin. Run {hint} yourself, in a terminal.`
		)
	end
end

function approvewalk.refuseAgent(ctx: Ctx, what: string, hint: string)
	approvewalk.refuseAgentFor(ctx, "approve", what, hint)
end
local refuseAgent = approvewalk.refuseAgent

-- ---------------------------------------------------------------- reading the facts

type Facts = {
	copy: approveplace.Copy,
	place: string,
	where: string?, -- the worktree path when the design is there, nil for origin/main
	fact: waiting.Fact,
	verdict: waiting.Verdict,
	reworkEntries: { sendback.Entry }?,
}

local function landsOf(front: { [string]: string }): boolean
	local raft = front.raft or ""
	return raft ~= "" and layergit.readyRecord(raft).lands
end

-- f0465: read rework.md from origin/main across backlog and active/ folders (it is published only to origin/main).
local function originReworkText(item: store.Item): string?
	local altState: store.State = if item.state == "active" then "backlog" else "active"
	local altDir = store.dirFor("issue", altState, item.id, item.root)
	for _, dir in { item.dir, altDir } do
		local shown = sh.run("git", { "show", `origin/main:{dir}/{sendback.FILE}` })
		if shown.ok then
			return shown.stdout
		end
	end
	return nil
end

-- `built`: this ticket's own layer exists (the caller knows its position in the raft).
local function factOf(item: store.Item, lands: boolean, ctx: Ctx, built: boolean): Facts?
	local id = item.id
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local trees = ctx.worktrees()
	local scratch = `{trees[1].path}/.worktree/.approve-{id}`
	local main, seen = approveplace.load(id, top, scratch, trees)
	local rwText = originReworkText(item)
	local rwEntries: { sendback.Entry }? = nil
	if rwText ~= nil then
		local parsed, rwErr = sendback.parse(rwText)
		if not parsed then
			ctx.fail(`{id}: {sendback.FILE} on origin/main does not parse: {rwErr}`)
		end
		rwEntries = parsed
	end
	local layerState: sendback.LayerState = "backlog"
	local finishPatchId: string? = nil
	if main and main.active then
		local raftId = main.raft or ""
		if raftId ~= "" then
			layerState, finishPatchId = layergit.layerReworkState(raftId, id)
		end
	end
	if rwEntries ~= nil then
		local entries = rwEntries :: { sendback.Entry }
		if main then
			local st =
				sendback.state(entries, main.ready, main.hash, layerState, finishPatchId, main.approvalWhen)
			if st.since ~= nil or st.open then
				main.reworked = true
			end
		end
		for _, w in seen do
			local st = sendback.state(
				entries,
				w.copy.ready,
				w.copy.hash,
				layerState,
				finishPatchId,
				w.copy.approvalWhen
			)
			if st.since ~= nil or st.open then
				w.copy.reworked = true
			end
		end
	end
	local choice = approveplace.choose(id, main, seen, false)
	local copy: approveplace.Copy? = main
	local place = "origin/main"
	local where: string? = nil
	local approved = false
	if choice then
		local c = choice :: approveplace.Choice
		if c.kind == "worktree" then
			for _, w in seen do
				if w.path == c.path then
					copy, place, where = w.copy, w.name, w.path
				end
			end
		elseif c.kind == "approved" or c.kind == "pushed" then
			approved = true
			place = c.name
		end
	end
	if not copy then
		return nil
	end
	local c = copy :: approveplace.Copy
	local standing: waiting.Approval = "none"
	if approved or c.state == "holds" then
		standing = "holds"
	elseif c.state == "bad" then
		standing = "bad"
	elseif c.state == "changed" then
		local diff = c.changed or {}
		standing = if #diff == 1 and diff[1] == "guesses" then "guesses" else "stale"
	end
	local rwState = if rwEntries ~= nil
		then sendback.state(
			rwEntries :: { sendback.Entry },
			c.ready,
			c.hash,
			layerState,
			finishPatchId,
			c.approvalWhen
		)
		else nil
	local level = rounds.level(c.risk)
	local fact: waiting.Fact = {
		stage = if not c.ready then "draft" elseif built then "built" else "designed",
		approval = standing,
		changed = if approved then {} else c.changed or {},
		guesses = c.guesses or 0,
		lands = lands,
		reworkOpen = if rwState then rwState.open else false,
		reworkSince = if rwState then rwState.since else nil,
		preCode = level ~= "easy",
	}
	return {
		copy = c,
		place = place,
		where = where,
		fact = fact,
		verdict = waiting.of(fact),
		reworkEntries = rwEntries,
	}
end

-- A file as the place the approval records holds it: the worktree's checkout, or origin/main. Nil when it is not there.
local function readAt(f: Facts, rel: string): string?
	if f.where then
		local path = `{f.where}/{rel}`
		return if fs.isFile(path) then fs.readFile(path) else nil
	end
	local shown = sh.run("git", { "show", `origin/main:{rel}` })
	return if shown.ok then shown.stdout else nil
end

-- f0437 step 6 (G41, review F3): the comments of the issue and raft templates, as origin/main of the checkout this command runs in
-- holds them: never as the ticket's own worktree has them, so a ticket cannot define what is hidden from the approver. Read once.
local templatesCache: approvalfacts.Templates? = nil
local function templatesOfMain(): approvalfacts.Templates
	if templatesCache then
		return templatesCache
	end
	local texts: { string } = {}
	for _, rel in { "z-nile/templates/issue/doc.md", "z-nile/templates/raft/doc.md" } do
		local shown = sh.run("git", { "show", `origin/main:{rel}` })
		if shown.ok then
			table.insert(texts, shown.stdout)
		end
	end
	local made = approvalfacts.templateComments(texts)
	templatesCache = made
	return made
end

-- The revision of the place (short sha).
local function revAt(f: Facts): string
	local r = if f.where
		then sh.run("git", { "-C", f.where, "rev-parse", "--short", "HEAD" })
		else sh.run("git", { "rev-parse", "--short", "origin/main" })
	return if r.ok then sh.trim(r.stdout) else "?"
end

local function sectionOf(doc: string, heading: string): string
	return (string.gsub(contract.section(contract.normalize(doc), heading), "^%s*(.-)%s*$", "%1"))
end

local function titleOf(doc: string): string
	return string.match(doc, "\ntitle:[ ]*([^\n]*)") or "?"
end

-- One guess as one line: G<n> (step, day): open. Chose: ... Why: ...
local function guessLine(g: guesses.Guess): string
	return `{g.id} ({g.step}, {g.when}): {g.open} Chose: {g.chose} Why: {g.why}`
end

local function guessesAt(f: Facts, dir: string): { guesses.Guess }
	local text = readAt(f, `{dir}/{guesses.FILE}`)
	local list = if text then guesses.parse(text) else nil
	return list or {}
end

type Issue = { item: store.Item, front: { [string]: string }, unit: string, deps: { string } }

-- Every open ticket of the checkout, with its unit (its raft, else itself) and the units it waits on.
local function universe(): { Issue }
	local list: { Issue } = {}
	local unitOf: { [string]: string } = {}
	for _, item in store.all("issue") do
		local front = store.readFront(item.doc)
		if item.state ~= "done" and not closing.isClosed(front) then
			local raft = front.raft or ""
			local unit = if raft ~= "" then raft else item.id
			unitOf[item.id] = unit
			table.insert(list, { item = item, front = front, unit = unit, deps = {} })
		end
	end
	for _, i in list do
		local seen: { [string]: boolean } = {}
		for _, dep in store.idList(i.front.depends_on) do
			local unit = if string.sub(dep, 1, 1) == "R" then dep else unitOf[dep]
			if unit and unit ~= i.unit and not seen[unit] then
				seen[unit] = true
				table.insert(i.deps, unit)
			end
		end
	end
	return list
end

-- The units `start` waits on, directly or not, and `start` itself.
local function closure(start: string, list: { Issue }): { [string]: boolean }
	local edges: { [string]: { string } } = {}
	for _, i in list do
		local into = edges[i.unit] or {}
		for _, d in i.deps do
			table.insert(into, d)
		end
		edges[i.unit] = into
	end
	local seen: { [string]: boolean } = { [start] = true }
	local function visit(unit: string)
		local below: { string } = edges[unit] or {}
		for _, nextUnit in below do
			if not seen[nextUnit] then
				seen[nextUnit] = true
				visit(nextUnit)
			end
		end
	end
	visit(start)
	return seen
end

type Gathered = {
	rows: { approverun.QueueRow },
	entries: { approverun.Entry },
	notes: { string },
	waits: number,
	working: number,
	drafts: number,
	facts: { approvalfacts.Entry }, -- what the app's Approvals view shows (f0437), in queue order
	themes: { approvalfacts.ThemeDef },
	questions: { approvalfacts.QuestionEntry },
	projects: { string },
}

-- A raft's members when its Order section cannot be read: by depends_on depth, then by id.
local function byDependsThenId(raftId: string): { store.Item }
	local members = store.members(raftId)
	local inRaft: { [string]: boolean } = {}
	for _, m in members do
		inRaft[m.id] = true
	end
	local deps: { [string]: { string } } = {}
	for _, m in members do
		local own: { string } = {}
		for _, d in store.idList(store.readFront(m.doc).depends_on) do
			if inRaft[d] and d ~= m.id then
				table.insert(own, d)
			end
		end
		deps[m.id] = own
	end
	local depth: { [string]: number } = {}
	local function of(id: string, trail: { [string]: boolean }): number
		if depth[id] then
			return depth[id]
		end
		if trail[id] then
			return 1
		end
		trail[id] = true
		local best = 1
		for _, d in deps[id] do
			best = math.max(best, of(d, trail) + 1)
		end
		trail[id] = nil
		depth[id] = best
		return best
	end
	table.sort(members, function(a, b)
		local da, db = of(a.id, {}), of(b.id, {})
		if da ~= db then
			return da < db
		end
		return a.id < b.id
	end)
	return members
end

local function onGitHub(): boolean
	local r = sh.run("git", { "config", "--get", "remote.origin.url" })
	return r.ok and string.find(r.stdout, "github.com", 1, true) ~= nil
end

-- The pull request of a layer branch, when `gh` finds one (never raises; nil when not on GitHub or none found).
local function prOf(layer: string): string?
	if not onGitHub() then
		return nil
	end
	local ok, r = pcall(sh.run, "gh", { "pr", "view", layer, "--json", "url", "-q", ".url" })
	if ok and r.ok and sh.trim(r.stdout) ~= "" then
		return sh.trim(r.stdout)
	end
	return nil
end

-- The review files of a ticket's folder in this checkout: each file's name and its `Verdict:` word (f0437). Never raises.
local function reviewsOf(dir: string): { approvalfacts.Review }
	local out: { approvalfacts.Review } = {}
	if not fs.isDir(dir) then
		return out
	end
	local names = fs.readDir(dir)
	table.sort(names)
	for _, name in names do
		local stem = string.match(name, "^(.*review.*)%.md$")
		if stem and string.match(name, "%-%d%d%d%.md$") then
			local ok, text = pcall(fs.readFile, `{dir}/{name}`)
			table.insert(out, { name = stem, verdict = (ok and rounds.verdict(text :: string)) or "none" })
		end
	end
	return out
end

-- The tributary definitions of every project root among the picked tickets, in file order, each with its project (f0437).
local function themesOf(roots: { string }): { approvalfacts.ThemeDef }
	local out: { approvalfacts.ThemeDef } = {}
	for _, root in roots do
		local path = tributaries.pathOf(root)
		local defs: { tributaries.Tributary } = {}
		if fs.isFile(path) then
			local parsed = tributaries.parse(fs.readFile(path))
			if parsed then
				defs = parsed
			end
		end
		for _, tr in defs do
			table.insert(out, { project = root, name = tr.name, purpose = tr.purpose })
		end
	end
	return out
end

-- What waits in the scope, the bottom of a stack first. `scope` is a raft id, a ticket id (`--walk`) or "" (the
-- folder's project). Refuses (exits) when this checkout's copy of a waiting ticket is not the copy the approval will
-- record, so the owner is never shown one design and the approval recorded on another.
local function collectQuestions(root: string): { approvalfacts.QuestionEntry }
	local out: { approvalfacts.QuestionEntry } = {}
	for _, qf in dispatcher.questionFiles(root) do
		local parsed = questionsLib.parse(qf.raw)
		local item = store.find(qf.id)
		local title = qf.id
		local project = ""
		local trib = ""
		if item then
			local front = store.readFront(item.doc)
			title = front.title or qf.id
			project = item.root
			trib = front.tributary or ""
		end
		table.insert(out, {
			id = qf.id,
			title = title,
			project = project,
			tributary = trib,
			source = "dispatch",
			path = qf.rel,
			sha256 = parsed.sha256,
			raw = qf.raw,
			sections = parsed.sections,
			answered = parsed.answered,
		})
	end
	for _, kind in { "issue", "raft" } :: { store.Kind } do
		local items = store.all(kind)
		table.sort(items, function(a, b)
			return a.id < b.id
		end)
		for _, item in items do
			if item.state == "done" then
				continue
			end
			local front = store.readFront(item.doc)
			if closing.isClosed(front) then
				continue
			end
			local qRel = `{item.dir}/questions.md`
			local qFull = `{root}/{qRel}`
			local target = if fs.isFile(qFull) then qFull elseif fs.isFile(qRel) then qRel else nil
			if target then
				local ok, raw = pcall(fs.readFile, target)
				if ok then
					local parsed = questionsLib.parse(raw :: string)
					table.insert(out, {
						id = item.id,
						title = front.title or item.id,
						project = item.root,
						tributary = front.tributary or "",
						source = "tracker",
						path = qRel,
						sha256 = parsed.sha256,
						raw = raw :: string,
						sections = parsed.sections,
						answered = parsed.answered,
					})
				end
			end
		end
	end
	return out
end

local function registeredProjects(root: string): { string }
	local ok, reg = pcall(projects.load, root)
	if not ok or not reg then
		return {}
	end
	local out: { string } = {}
	for _, p in (reg :: projects.Registry).projects do
		if p.name and p.name ~= "" then
			table.insert(out, p.name)
		end
	end
	table.sort(out)
	return out
end

local function gather(scope: string, ctx: Ctx, opts: { allowPlaceDiff: boolean? }?): Gathered
	if ctx.hasOrigin() then
		sh.run("git", { "fetch", "-q", "origin", "main" })
	end
	local list = universe()
	local picked: { Issue } = {}
	if string.match(scope, "^R%d%d%d%d$") then
		local units = closure(scope, list)
		for _, i in list do
			if units[i.unit] then
				table.insert(picked, i)
			end
		end
		local own = false
		for _, i in picked do
			own = own or i.unit == scope
		end
		if not own then
			ctx.fail(`approve {scope}: no open ticket belongs to {scope} in this checkout`)
		end
	elseif scope ~= "" then
		for _, i in list do
			if i.item.id == scope then
				table.insert(picked, i)
			end
		end
		if #picked == 0 then
			ctx.fail(`approve --walk {scope}: {scope} is not an open ticket in this checkout`)
		end
	else
		local root = ctx.projectRoot()
		for _, i in list do
			if root == nil or i.item.root == root then
				table.insert(picked, i)
			end
		end
	end
	local notes: { string } = {}
	-- the raft's ticket order is its layer order; a raft whose Order section is inconsistent falls back to depends_on
	local layerOf: { [string]: number } = {}
	local layersOfRaft: { [string]: { any } } = {}
	local landsOfRaft: { [string]: boolean } = {}
	local ordered: { [string]: boolean } = {}
	for _, i in picked do
		if i.unit ~= i.item.id and not ordered[i.unit] then
			ordered[i.unit] = true
			local raft = store.find(i.unit)
			if raft then
				local members, problem = layergit.tryOrderedMembers(raft)
				if not members then
					table.insert(
						notes,
						`{i.unit}'s Order section is inconsistent ({problem}): its tickets are ordered by depends_on, then by id`
					)
					members = byDependsThenId(i.unit)
				end
				for n, m in members :: { store.Item } do
					layerOf[m.id] = n
				end
				layersOfRaft[i.unit] = layergit.layersOf(i.unit) :: { any }
				landsOfRaft[i.unit] = layergit.readyRecord(i.unit).lands
			end
		end
	end
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local byId: { [string]: Facts } = {}
	local placed: { waiting.Placed } = {}
	local working: { string } = {}
	local drafts = 0
	for _, i in picked do
		local layers = layersOfRaft[i.unit]
		local built = i.item.state == "active"
			and layers ~= nil
			and #layers >= (layerOf[i.item.id] or math.huge)
		local f = factOf(i.item, landsOfRaft[i.unit] == true, ctx, built)
		if f then
			byId[i.item.id] = f
			if f.verdict.state == "waits" then
				if not (opts and opts.allowPlaceDiff) then
					local mine = approveplace.inTree(top, i.item.id)
					if mine and mine.hash == nil then
						local _, _, why = approvalLib.collect(top, i.item)
						ctx.fail(
							`{i.item.id}: this checkout's copy of the contract cannot be built: {why or "unknown"}`
						)
					end
					if mine and mine.hash ~= f.copy.hash then
						local way = if f.where
							then `walk from {f.place}`
							else `run ./zn sync, or walk from {f.place}`
						ctx.fail(`{i.item.id}: this checkout's copy differs from {f.place}: {way}`)
					end
				end
				table.insert(placed, { id = i.item.id, unit = i.unit, layer = layerOf[i.item.id] or 1 })
			elseif f.verdict.state == "working" then
				if f.fact.stage == "draft" then
					drafts += 1
				else
					table.insert(working, i.item.id)
				end
			end
		end
	end
	table.sort(working)
	local units: { depgraph.Unit } = {}
	local inScope: { [string]: boolean } = {}
	for _, i in picked do
		inScope[i.unit] = true
	end
	local edges: { [string]: { string } } = {}
	for _, i in picked do
		local into = edges[i.unit] or {}
		for _, d in i.deps do
			if inScope[d] then
				table.insert(into, d)
			end
		end
		edges[i.unit] = into
	end
	for unit, deps in edges do
		table.insert(units, { id = unit, waitsOn = deps })
	end
	local bands = depgraph.bands(units)
	local order = waiting.order(placed, bands)
	for _, id in working do
		table.insert(order, id)
	end
	local issueOf: { [string]: Issue } = {}
	for _, i in picked do
		issueOf[i.item.id] = i
	end
	local out: Gathered = {
		rows = {},
		entries = {},
		notes = notes,
		waits = #placed,
		working = #working,
		drafts = drafts,
		facts = {},
		themes = {},
		questions = {},
		projects = {},
	}
	for _, id in order do
		local f, i = byId[id], issueOf[id]
		local parts = if f.copy.partHashes then contract.encodeParts(f.copy.partHashes) else nil
		table.insert(out.rows, {
			id = id,
			place = f.place,
			hash = f.copy.hash or "-",
			state = f.verdict.state :: string,
			parts = parts or "-",
			why = f.verdict.why,
		})
		local doc = readAt(f, i.item.doc)
		if doc == nil then
			ctx.fail(
				`{id}: its document {i.item.doc} is not at {f.place}: run ./zn sync, or walk from {f.place}`
			)
		end
		local guessLines: { string } = {}
		for _, g in guessesAt(f, i.item.dir) do
			table.insert(guessLines, guessLine(g))
		end
		local marks: { string } = {}
		for line in string.gmatch(doc :: string, "[^\n]+") do
			if string.find(line, "Guess (prep)", 1, true) then
				table.insert(marks, if #line > 300 then string.sub(line, 1, 300) .. "..." else line)
				if #marks == 5 then
					break
				end
			end
		end
		local layer: string? = nil
		if f.fact.stage == "built" then
			local found = (layersOfRaft[i.unit] or {})[layerOf[id] or 0]
			layer = if found then (found :: any).name else nil
		end
		local unitDoc = if i.unit == id
			then doc
			else (store.find(i.unit) and readAt(f, (store.find(i.unit) :: store.Item).doc))
		local raftTributary = ""
		if i.unit ~= id then
			local raftItem = store.find(i.unit)
			raftTributary = if raftItem then store.readFront(raftItem.doc).tributary or "" else ""
		end
		local ownLine = store.readFront(i.item.doc).tributary or ""
		local own = approvalfacts.themeOf(raftTributary, ownLine)
		-- f0437: every theme the unit belongs to: the raft's own line and each member's, as the themes overview counts it
		local lines: { string } = { raftTributary, ownLine }
		if i.unit ~= id then
			local raftItem = store.find(i.unit)
			local members = if raftItem then store.readFront(raftItem.doc).issues or "" else ""
			for member in string.gmatch(members, "[%w%-_]+") do
				local m = store.find(member)
				if m then
					table.insert(lines, store.readFront(m.doc).tributary or "")
				end
			end
		end
		local okSpend, totals = pcall(spend.readTotals, i.item.dir)
		local sections = approvalfacts.sections(doc :: string, templatesOfMain())
		local layerName: string? = nil
		if f.fact.stage == "built" then
			local found = (layersOfRaft[i.unit] or {})[layerOf[id] or 0]
			layerName = if found then (found :: any).name else nil
		end
		table.insert(out.facts, {
			project = i.item.root,
			hash = f.copy.hash or "-",
			id = id,
			title = titleOf("\n" .. (doc :: string)),
			unit = i.unit,
			unitTitle = titleOf("\n" .. ((unitDoc or "") :: string)),
			tributary = own,
			lines = lines,
			state = f.verdict.state :: string,
			why = f.verdict.why,
			place = f.place,
			problem = sections.problem,
			solution = sections.solution,
			design = sections.design,
			acceptance = sections.acceptance,
			testplan = sections.testplan,
			comments = sections.comments,
			fenced = sections.fenced,
			guesses = guessesAt(f, i.item.dir),
			reviews = reviewsOf(i.item.dir),
			tokens = if okSpend and (totals :: spend.Totals).tokens > 0
				then (totals :: spend.Totals).tokens
				else nil,
			minutes = if okSpend and (totals :: spend.Totals).minutes > 0
				then (totals :: spend.Totals).minutes
				else nil,
			pr = nil,
			branch = layerName,
		})
		local reworkLines: { string } = {}
		if f.reworkEntries then
			for _, e in f.reworkEntries :: { sendback.Entry } do
				table.insert(reworkLines, sendback.formatSummary(e))
			end
		end
		table.insert(out.entries, {
			id = id,
			title = titleOf("\n" .. (doc :: string)),
			unit = i.unit,
			state = f.verdict.state :: string,
			why = f.verdict.why,
			stage = f.fact.stage :: string,
			doc = i.item.doc,
			place = f.place,
			rev = revAt(f),
			hash = f.copy.hash or "-",
			problem = sectionOf(doc :: string, "Problem"),
			solution = sectionOf(doc :: string, "Solution"),
			guesses = guessLines,
			places = marks,
			layer = layer,
			pr = if layer then prOf(layer) else nil,
			rework = reworkLines,
			lessons = {},
		})
		out.facts[#out.facts].pr = out.entries[#out.entries].pr
	end
	local roots: { string } = {}
	local seenRoot: { [string]: boolean } = {}
	for _, i in picked do
		if not seenRoot[i.item.root] then
			seenRoot[i.item.root] = true
			table.insert(roots, i.item.root)
		end
	end
	out.themes = themesOf(roots)
	local mainRoot = ctx.worktrees()[1].path
	out.questions = collectQuestions(mainRoot)
	out.projects = registeredProjects(mainRoot)
	return out
end

-- ---------------------------------------------------------------- the forms

local function scopeText(scope: string): string
	if scope == "" then
		return "the folder's project"
	end
	return scope
end

-- The folder the facts go to: an absolute ZN_LIVE_DIR, else <root>/.cache/live. Where the live layer is off (ZN_LIVE=off,
-- which the fence sets for every spec and check.sh: livecall.off is the one place that decides it) facts are written only
-- to a folder that was named, never to the repository's own state.
local function factsDir(root: string): string?
	local given = process.env.ZN_LIVE_DIR
	if given ~= nil and string.sub(given, 1, 1) == "/" then
		return given
	end
	if livecall.off() then
		return nil
	end
	return `{root}/.cache/live`
end

approvewalk.liveDir = factsDir -- f0437 step 5: themewrite writes themes.json into the same folder, by the same rule

-- Writes the facts the app's Approvals view reads, and wakes the daemon's listeners. When it cannot, the old file is removed
-- (the view must never show earlier facts as current) and one line says so; the queue stands without it.
local function writeFacts(root: string, run: string, scope: string, g: Gathered)
	local dir = factsDir(root)
	if not dir then
		return
	end
	local ok, err = pcall(function()
		fs.writeDir(dir)
		local facts = approvalfacts.build({
			at = os.time(),
			run = run,
			scope = scope,
			themes = g.themes,
			entries = g.facts,
			questions = g.questions,
			projects = g.projects,
		})
		sh.writeReplacing(`{dir}/{approvalfacts.FILE}`, approvalfacts.encode(facts))
	end)
	if ok then
		livecall.poke("approvals", "")
		return
	end
	pcall(fs.removeFile, `{dir}/{approvalfacts.FILE}`)
	local first = string.match(tostring(err), "[^\n]+") or "unknown"
	stdio.ewrite(
		`approval facts not written ({first}): the app's Approvals view shows none until ./zn approve --queue succeeds\n`
	)
end

local inThemesAfterFlag = false

-- True while `themesAfter` is refreshing themes from a walkthrough `--queue` call.
function approvewalk.inThemesAfter(): boolean
	return inThemesAfterFlag
end

-- The themes facts hold the approval counts, so they are made again after the approval facts. Never fails the command.
local function themesAfter(root: string, ctx: Ctx)
	local refresh = ctx.refreshThemes
	if refresh == nil then
		return
	end
	local was = inThemesAfterFlag
	inThemesAfterFlag = true
	local ok, err = pcall(function(): boolean
		refresh(root)
		return true
	end)
	inThemesAfterFlag = was
	if not ok then
		local first = string.match(tostring(err), "[^\n]+") or "unknown"
		stdio.ewrite(`warning: theme facts not refreshed ({first})\n`)
	end
end

type Pair = { id: string, hash: string }

local MAX_PRIOR = 8 * 1024 * 1024

local function pairsOfThemes(themes: any): { Pair }?
	if type(themes) ~= "table" then
		return nil
	end
	local out: { Pair } = {}
	for _, th in themes :: { any } do
		if type(th) ~= "table" or type(th.rafts) ~= "table" then
			return nil
		end
		for _, rf in th.rafts :: { any } do
			if type(rf) ~= "table" or type(rf.tickets) ~= "table" then
				return nil
			end
			for _, tk in rf.tickets :: { any } do
				if type(tk) ~= "table" or type(tk.id) ~= "string" or type(tk.hash) ~= "string" then
					return nil
				end
				table.insert(out, { id = tk.id, hash = tk.hash })
			end
		end
	end
	return out
end

local function pairsOfQuestions(qs: any): { Pair }
	local out: { Pair } = {}
	if type(qs) ~= "table" then
		return out
	end
	for _, q in qs :: { any } do
		if type(q) == "table" and type(q.id) == "string" then
			local key = `{q.id}|{q.source or ""}|{q.path or ""}`
			local val = `{q.sha256 or ""}|{if q.answered == true then "1" else "0"}`
			table.insert(out, { id = key, hash = val })
		end
	end
	return out
end

local function combinedPairs(themes: any, qs: any): { Pair }?
	local tp = pairsOfThemes(themes)
	if not tp then
		return nil
	end
	local out: { Pair } = {}
	for _, p in tp do
		table.insert(out, p)
	end
	for _, p in pairsOfQuestions(qs) do
		table.insert(out, p)
	end
	return out
end

local function priorPairs(path: string): { Pair }?
	if sh.run("test", { "-L", path }).ok or not fs.isFile(path) then
		return nil
	end
	local okRead, text = pcall(fs.readFile, path)
	if not okRead or #text > MAX_PRIOR then
		return nil
	end
	local okDec, got = pcall(serde.decode, "json" :: "json", text)
	if not okDec or type(got) ~= "table" then
		return nil
	end
	local doc = got :: { [string]: any }
	if doc.version ~= approvalfacts.VERSION or doc.scope ~= "" then
		return nil
	end
	if doc.questions == nil or doc.projects == nil then
		return nil
	end
	return combinedPairs(doc.themes, doc.questions)
end

local function samePairs(a: { Pair }, b: { Pair }): boolean
	if #a ~= #b then
		return false
	end
	for i = 1, #a do
		if a[i].id ~= b[i].id or a[i].hash ~= b[i].hash then
			return false
		end
	end
	return true
end

local function worktreesOf(root: string): { approveplace.Tree }
	local out: { approveplace.Tree } = {}
	local cur: approveplace.Tree? = nil
	local r = sh.run("git", { "-C", root, "worktree", "list", "--porcelain" })
	if not r.ok then
		return { { path = root, branch = nil } }
	end
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local p = string.match(line, "^worktree (.+)$")
		if p then
			cur = { path = p, branch = nil }
			table.insert(out, cur :: approveplace.Tree)
		elseif cur then
			local b = string.match(line, "^branch refs/heads/(.+)$")
			if b then
				(cur :: approveplace.Tree).branch = b
			end
		end
	end
	if #out == 0 then
		table.insert(out, { path = root, branch = nil })
	end
	return out
end

-- Refreshes unscoped `approvals.json` for every project without fetching. Returns true when rewritten, false when skipped.
function approvewalk.refreshAll(root: string): boolean
	local dir = factsDir(root)
	if not dir then
		return false
	end
	local ctx: Ctx = {
		fail = function(msg: string): never
			return error(msg, 0)
		end,
		terminal = function(): boolean
			return false
		end,
		hasOrigin = function(): boolean
			return false
		end,
		worktrees = function(): { approveplace.Tree }
			return worktreesOf(root)
		end,
		projectRoot = function(): string?
			return nil
		end,
	}
	local g = gather("", ctx, { allowPlaceDiff = true })
	local facts = approvalfacts.build({
		at = os.time(),
		run = "",
		scope = "",
		themes = g.themes,
		entries = g.facts,
		questions = g.questions,
		projects = g.projects,
	})
	local nextPairs = combinedPairs(facts.themes, facts.questions) :: { Pair }
	local path = `{dir}/{approvalfacts.FILE}`
	local existing = priorPairs(path)
	if existing and samePairs(existing, nextPairs) then
		return false
	end
	-- Encode before creating a run folder or touching the existing file, so an encode error preserves prior facts.
	local encoded = approvalfacts.encode(facts)
	if g.waits > 0 then
		approverun.prune(root, os.time(), 14)
		local run = approverun.newRun(root, os.date("!%Y%m%dT%H%M%SZ") :: string, function()
			return math.random(0, 65535)
		end)
		if not run then
			ctx.fail("approve: could not draw a free run id")
		end
		local failed = approverun.write(
			root,
			run :: string,
			g.rows,
			approverun.brief(run :: string, scopeText(""), g.entries, g.notes, g.drafts)
		)
		if failed then
			ctx.fail(`approve: {failed}`)
		end
		facts.run = run :: string
		encoded = approvalfacts.encode(facts)
	end
	fs.writeDir(dir)
	sh.writeReplacing(path, encoded)
	livecall.poke("approvals", "")
	return true
end

dispatcher.onQuestionPause = function(root: string)
	approvewalk.refreshAll(root)
end

local function writeRun(root: string, scope: string, ctx: Ctx): (string?, Gathered)
	local g = gather(scope, ctx)
	if g.waits == 0 then
		writeFacts(root, "", scope, g) -- the view must stop showing what no longer waits
		themesAfter(root, ctx)
		return nil, g
	end
	approverun.prune(root, os.time(), 14)
	local run = approverun.newRun(root, os.date("!%Y%m%dT%H%M%SZ") :: string, function()
		return math.random(0, 65535)
	end)
	if not run then
		ctx.fail("approve: could not draw a free run id")
	end
	local failed = approverun.write(
		root,
		run :: string,
		g.rows,
		approverun.brief(run :: string, scopeText(scope), g.entries, g.notes, g.drafts)
	)
	if failed then
		ctx.fail(`approve: {failed}`)
	end
	writeFacts(root, run :: string, scope, g)
	themesAfter(root, ctx)
	return run, g
end

local function printQueue(run: string, root: string, g: Gathered)
	local dir = approverun.dir(root, run) :: string
	say(`approval run {run}: {g.waits} waiting for the owner, {g.working + g.drafts} still being worked`)
	local n = 0
	for _, row in g.rows do
		if row.state == "waits" then
			n += 1
			local title = ""
			for _, e in g.entries do
				if e.id == row.id then
					title = e.title
				end
			end
			say(`  {n}. {row.id} {title}: {row.why}`)
		end
	end
	say(`brief: {dir}/{approverun.BRIEF}`)
end

-- Reads one line from the controlling terminal; "" when it cannot.
local function readTerminal(): string
	local r = process.exec("perl", {
		"-e",
		"open(my $f, q{<}, q{/dev/tty}) or exit 1; my $l = <$f>; print $l // q{}",
	})
	return if r.ok then sh.trim(r.stdout) else ""
end

-- The parts that differ between two encodings of part hashes, in contract order.
local function changedParts(walked: string, now: contract.Parts?): { string }
	local before: contract.Parts = {}
	if walked ~= "-" then
		before = contract.decodeParts(walked) or {}
	end
	local after: contract.Parts = now or {}
	local all: contract.Parts = table.clone(before)
	for name, hash in after do
		all[name] = hash
	end
	local out: { string } = {}
	for _, name in contract.order(all) do
		if before[name] ~= after[name] then
			table.insert(out, name)
		end
	end
	return out
end

-- "2026-11-20 18:40:00Z" from a run id.
local function runTime(run: string): string
	local y, mo, d, h, mi, sec = string.match(run, "^(%d%d%d%d)(%d%d)(%d%d)T(%d%d)(%d%d)(%d%d)Z")
	return `{y}-{mo}-{d} {h}:{mi}:{sec}Z`
end

-- `--apply <run>`: for each ruling, works out what is true now, shows it, asks y/N on the real terminal and records an
-- approval only for a `y`, only for a ticket that waits now, and only on the design the walk showed. `shown` is the
-- queue the walk form just built (the folder's queue.tsv is read only by a separate --apply).
local function apply(run: string, root: string, ctx: Ctx, shown: { approverun.QueueRow }?)
	refuseAgent(ctx, run, `./zn approve --apply {run}`)
	local found, err = approverun.read(root, run)
	if not found then
		ctx.fail(`approve --apply: {err}`)
	end
	local current = found :: approverun.Run
	local queue = shown or current.queue
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local recorded, already, reworked, waited, refused, todo = 0, 0, 0, 0, 0, 0
	local keys: { [string]: boolean } = {}
	local unapplied: { approverun.Ruling } = {}
	for _, r in current.rulings do
		-- a duplicate row of the folder (hand-edited) is asked once
		local key = `{r.ticket} {r.guess} {r.action}`
		if keys[key] then
			continue
		end
		keys[key] = true
		local done = false
		for _, a in current.applied do
			done = done or (a.ticket == r.ticket and a.guess == r.guess)
		end
		if done then
			continue
		end
		table.insert(unapplied, r)
	end
	-- f0465: when one ticket has multiple unapplied change rulings in the same pass, order `code` before
	-- `idea`/`design` so stopping an active raft for idea/design never breaks a code ruling on the same ticket.
	local ordered: { approverun.Ruling } = {}
	local emitted: { [number]: boolean } = {}
	for i, r in unapplied do
		if emitted[i] then
			continue
		end
		if r.action == "change" then
			for j = i, #unapplied do
				local cand = unapplied[j]
				if
					not emitted[j]
					and cand.ticket == r.ticket
					and cand.action == "change"
					and cand.stage == "code"
				then
					emitted[j] = true
					table.insert(ordered, cand)
				end
			end
			for j = i, #unapplied do
				local cand = unapplied[j]
				if not emitted[j] and cand.ticket == r.ticket and cand.action == "change" then
					emitted[j] = true
					table.insert(ordered, cand)
				end
			end
		else
			emitted[i] = true
			table.insert(ordered, r)
		end
	end
	local reworkedInPass: { [string]: boolean } = {}
	for _, r in ordered do
		todo += 1
		local row: approverun.QueueRow? = nil
		for _, q in queue do
			if q.id == r.ticket then
				row = q
			end
		end
		if not row then
			stdio.ewrite(`{r.ticket}: not in the queue of {run}; skipped\n`)
			refused += 1
			continue
		end
		local queued = row :: approverun.QueueRow
		local item = store.find(r.ticket)
		if not item then
			stdio.ewrite(`{r.ticket}: not recorded: it is not an open ticket in this checkout\n`)
			refused += 1
			continue
		end
		local front = store.readFront((item :: store.Item).doc)
		local now = factOf(item :: store.Item, landsOf(front), ctx, false)
		if not now then
			stdio.ewrite(`{r.ticket}: not recorded: no design of it was found\n`)
			refused += 1
			continue
		end
		local facts = now :: Facts
		local doc = readAt(facts, (item :: store.Item).doc) or ""
		local title = titleOf("\n" .. doc)
		if r.action == "change" then
			local continuing = reworkedInPass[r.ticket] == true
			if not continuing then
				local hadApplied = false
				for _, a in current.applied do
					if a.ticket == r.ticket and a.outcome == "reworked" then
						hadApplied = true
						break
					end
				end
				if hadApplied and facts.reworkEntries ~= nil then
					for _, e in facts.reworkEntries :: { sendback.Entry } do
						if
							e.run == run
							and (
								(e.stage ~= "code" and e.rejected == queued.hash)
								or (e.stage == "code" and facts.copy.hash == queued.hash)
							)
						then
							continuing = true
							break
						end
					end
				end
			end
			if not continuing then
				if facts.verdict.state ~= "waits" then
					stdio.ewrite(
						`{r.ticket}: not reworked: it does not wait for approval now ({facts.verdict.why}); ./zn approve --walk {r.ticket} shows what is open\n`
					)
					refused += 1
					continue
				end
				if queued.hash == "-" or facts.copy.hash ~= queued.hash then
					local parts = changedParts(queued.parts, facts.copy.partHashes)
					local named = if #parts > 0 then table.concat(parts, ", ") else "the design"
					stdio.ewrite(
						`{r.ticket}: not reworked: its contract changed since the walkthrough {run} ({named}). Walk it again: ./zn approve --walk {r.ticket}\n`
					)
					refused += 1
					continue
				end
			end
			local isActive = (item :: store.Item).state == "active" or facts.copy.active == true
			local raftName = if front.raft and front.raft ~= "" then front.raft else (facts.copy.raft or "")
			if isActive and (r.stage == "idea" or r.stage == "design") and top ~= root then
				local stopHint = if raftName ~= "" then `./zn stop {raftName}` else "./zn stop <R-id>"
				stdio.ewrite(
					`{r.ticket}: not reworked: active {r.stage} rework must run from the main checkout (run ./zn approve --apply {run} from the main checkout, or {stopHint} first)\n`
				)
				refused += 1
				continue
			end
			local guessText = if r.guess == "-" then "none" else r.guess
			local effect = if isActive and (r.stage == "idea" or r.stage == "design")
				then `{if raftName ~= "" then raftName else "its raft"} goes back to the backlog (./zn stop {if raftName
						~= ""
					then raftName
					else "<R-id>"} runs first), then {r.ticket} moves to {r.stage} rework`
				else `{r.ticket} moves to {r.stage} rework`
			say(
				`{r.ticket}: {title}; change ruling ({r.stage}, guess {guessText}): "{r.note}"; effect: {effect}`
			)
			stdio.write(`Rework {r.ticket} ({title}) at {r.stage} stage? [y/N] `)
			local answer = readTerminal()
			say("")
			if answer ~= "y" and answer ~= "Y" then
				waited += 1
				say(`{r.ticket}: nothing changed; the ruling waits for a later ./zn approve --apply {run}`)
				continue
			end
			local argv: { string } = {
				"-c",
				'top=$1; shift; exec lune run "$top/z-nile/engine/main" -- "$@" </dev/tty',
				"sh",
				top,
				"rework",
				r.ticket,
				"--stage",
				r.stage,
				"--guess",
				guessText,
				"--note",
				r.note,
			}
			if r.lesson ~= "-" and r.ask ~= "-" then
				table.insert(argv, "--lesson")
				table.insert(argv, r.lesson)
				table.insert(argv, "--ask")
				table.insert(argv, r.ask)
			end
			if r.into ~= "-" then
				table.insert(argv, "--into")
				table.insert(argv, r.into)
			end
			local ran = process.exec("sh", argv, {
				cwd = top,
				env = { ZN_TOP = top, ZN_CWD = "", ZN_APPROVE_RUN = run },
				stdio = "inherit",
			})
			if not ran.ok then
				stdio.ewrite(
					`{r.ticket}: ./zn rework {r.ticket} failed ({ran.code}); nothing is marked applied: fix it, then ./zn approve --apply {run}\n`
				)
				refused += 1
				continue
			end
			reworkedInPass[r.ticket] = true
			approverun.addApplied(root, run, {
				ticket = r.ticket,
				guess = r.guess,
				outcome = "reworked",
				when = os.date("!%Y-%m-%dT%H:%M:%SZ") :: string,
			})
			reworked += 1
			continue
		end
		if facts.verdict.state ~= "waits" then
			if facts.verdict.state == "clear" and facts.fact.approval == "holds" then
				say(`{r.ticket} ({title}): already approved; nothing to record`)
				approverun.addApplied(root, run, {
					ticket = r.ticket,
					guess = r.guess,
					outcome = "already-approved",
					when = os.date("!%Y-%m-%dT%H:%M:%SZ") :: string,
				})
				already += 1
			else
				stdio.ewrite(
					`{r.ticket}: not recorded: it does not wait for approval now ({facts.verdict.why}); ./zn approve --walk {r.ticket} shows what is open\n`
				)
				refused += 1
			end
			continue
		end
		-- an approval is recorded only on the design that was walked
		if queued.hash == "-" or facts.copy.hash ~= queued.hash then
			local parts = changedParts(queued.parts, facts.copy.partHashes)
			local named = if #parts > 0 then table.concat(parts, ", ") else "the design"
			stdio.ewrite(
				`{r.ticket}: not recorded: its contract changed since the walkthrough {run} ({named}). Walk it again: ./zn approve --walk {r.ticket}\n`
			)
			refused += 1
			continue
		end
		-- what this command works out itself, before the question: one line, at most 5 guesses, a pointer to the rest
		local list = guessesAt(facts, (item :: store.Item).dir)
		say(
			`{r.ticket}: {title}; waits because: {facts.verdict.why}; {#list} guess(es); will be recorded in {facts.place}, unchanged since the walkthrough {runTime(
				run
			)}`
		)
		say(`  contract {string.sub(queued.hash, 1, 12)}: the app shows the same; if they differ, answer n`)
		for n, g in list do
			if n > 5 then
				break
			end
			local chose = if #g.chose > 80 then string.sub(g.chose, 1, 80) .. "…" else g.chose
			say(`  {g.id} chose: {chose}`)
		end
		if #list > 5 then
			say(`  and {#list - 5} more: see {approverun.dir(root, run) :: string}/{approverun.BRIEF}`)
		end
		stdio.write(`Approve {r.ticket} ({title})? [y/N] `)
		local answer = readTerminal()
		say("")
		if answer ~= "y" and answer ~= "Y" then
			waited += 1
			say(`{r.ticket}: nothing recorded; the ruling waits for a later ./zn approve --apply {run}`)
			continue
		end
		local ran = process.exec("sh", {
			"-c",
			'exec lune run "$1/z-nile/engine/main" -- approve "$2" </dev/tty',
			"sh",
			top,
			r.ticket,
		}, {
			cwd = top,
			env = { ZN_TOP = top, ZN_CWD = "", ZN_APPROVE_RUN = run },
			stdio = "inherit",
		})
		if not ran.ok then
			stdio.ewrite(
				`{r.ticket}: ./zn approve {r.ticket} failed ({ran.code}); nothing is marked applied: fix it, then ./zn approve --apply {run}\n`
			)
			refused += 1
			continue
		end
		approverun.addApplied(root, run, {
			ticket = r.ticket,
			guess = r.guess,
			outcome = "recorded",
			when = os.date("!%Y-%m-%dT%H:%M:%SZ") :: string,
		})
		recorded += 1
	end
	if todo == 0 then
		say(`{run}: no rulings waiting to be applied`)
		return
	end
	say(
		`{run}: {recorded} approved, {already} already approved, {reworked} reworked, {waited} left waiting, {refused} refused`
	)
	if refused > 0 then
		process.exit(1)
	end
end

-- `--ruling <run> <id> approve | change ...`: one row in the run's rulings.tsv, written by approverun and nowhere else.
local function ruling(pos: { string }, opts: { [string]: { string } }, root: string, ctx: Ctx)
	local usage =
		"usage: approve --ruling <run> <issue-id> approve | change --stage idea|design|code [--guess G<n>|none] --note <owner's words> [--lesson <rule> --ask <question?>] [--into <skill>/<slug>]"
	local run = (opts["--ruling"] or {})[1] or ""
	local dispatched = process.env.ZN_DISPATCH
	if dispatched and dispatched ~= "" then
		ctx.fail(
			`{run}: --ruling is refused while ZN_DISPATCH is set: only a person's session writes a ruling.`
		)
	end
	for k in opts do
		if not RULING_OPTS[k] then
			ctx.fail(`{usage} (unknown option {k})`)
		end
	end
	if #pos ~= 2 or (pos[2] ~= "approve" and pos[2] ~= "change") then
		ctx.fail(usage)
	end
	local function value(name: string): string
		local got = opts[name]
		return if got and got[#got] then approverun.cell(got[#got]) else "-"
	end
	local guess = value("--guess")
	if guess == "none" then
		guess = "-"
	end
	local new: approverun.Ruling = {
		ticket = pos[1],
		guess = guess,
		action = pos[2],
		stage = value("--stage"),
		note = value("--note"),
		lesson = value("--lesson"),
		ask = value("--ask"),
		into = value("--into"),
	}
	if
		new.action == "approve"
		and (new.note ~= "-" or new.lesson ~= "-" or new.ask ~= "-" or new.into ~= "-")
	then
		ctx.fail(
			`{pos[1]}: an approval takes no --note, --lesson, --ask or --into; the owner approves, nothing else`
		)
	end
	local refused = approverun.addRuling(root, run, new)
	if refused then
		ctx.fail(`approve --ruling: {refused}`)
	end
	say(
		`ruling written for {new.ticket} in {run}: {new.action}{if new.guess == "-"
			then ""
			else " " .. new.guess}. Nothing is recorded until the person runs ./zn approve --apply {run}.`
	)
end

-- Starts the owner's CLI on the run, on the terminal, and returns when it exits, with its exit code.
local function launch(run: string, root: string, scopeArgs: string, ctx: Ctx): number
	local dir = approverun.dir(root, run) :: string
	local help =
		`The run is written: ./zn approve{if scopeArgs == "" then "" else " " .. scopeArgs} --queue prints it, and /z-approve {run} in a session walks it; then ./zn approve --apply {run}.`
	local ok, layers = pcall(models.walk, ".", "")
	local spec: models.Spec? = nil
	local reason = "it is not there"
	local where = "[roles.approve]"
	if ok and not models.config(layers :: { models.Layer }).legacy then
		where = "[activities.approve]"
	end
	if not ok then
		reason = tostring(layers)
	else
		-- f0421 step 6: the same resolution as every activity: the one CLI (ZN_CLI, then on a legacy walk the role's
		-- own), and what that CLI delivers for approve
		local found, problem =
			models.cliFor(layers :: { models.Layer }, "approve", nil, process.env.ZN_CLI, "approve")
		if found == nil then
			reason = problem :: string
		else
			local got, why =
				models.resolveActivity(layers :: { models.Layer }, found, "approve", "normal", nil)
			if got ~= nil then
				spec = got
			else
				reason = models.refusal(layers :: { models.Layer }, found, "approve", "normal", why)
			end
		end
	end
	if not spec then
		ctx.fail(`approve: .models.toml names no usable {where} ({reason}). {help}`)
	end
	local chosen = spec :: models.Spec
	if chosen.cli ~= "claude" then
		ctx.fail(
			`approve: the walkthrough is started interactively only on claude, and {where} names {chosen.cli}. {help}`
		)
	end
	if not sh.run("sh", { "-c", "command -v claude" }).ok then
		ctx.fail(`approve: claude is not on PATH. {help}`)
	end
	local opening =
		`Use the z-approve skill for approval run {run}. The brief is {dir}/{approverun.BRIEF}: read it first, then walk me through the tickets.`
	say(
		`starting claude ({chosen.model}) on run {run}; exit it when the walk is done, and the command asks you to confirm each ruling`
	)
	-- the CLI is a child with its own environment: nothing it sets comes back to this process, which records
	local ran = process.exec(
		"sh",
		{ "-c", 'exec "$@" </dev/tty', "sh", "claude", "--model", chosen.model, opening },
		{
			cwd = root,
			env = { ZN_APPROVE_SESSION = run },
			stdio = "inherit",
		}
	)
	return ran.code
end

local function ownerConflict(msg: string): never
	stdio.ewrite(msg .. "\n")
	process.exit(3)
	return error(msg, 0)
end

local function originPartsOf(id: string, item: store.Item): (contract.Parts?, string?)
	local function show(rel: string): string?
		local got = sh.run("git", { "show", `origin/main:{rel}` })
		return if got.ok then got.stdout else nil
	end
	local doc = show(item.doc)
	if not doc then
		return nil, `{id}: {item.doc} not found on origin/main`
	end
	local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main", "--", item.dir })
	local folder: { [string]: string } = {}
	if listed.ok then
		local prefix = item.dir .. "/"
		for relPath in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
			if string.sub(relPath, 1, #prefix) == prefix then
				local rel = string.sub(relPath, #prefix + 1)
				local body = show(relPath)
				if body then
					folder[rel] = body
				end
			end
		end
	end
	local anySpec = false
	for rel in folder do
		if string.match(rel, "^acceptance/.+%.spec%.luau$") then
			anySpec = true
		end
	end
	local promoted: { [string]: string } = {}
	if not anySpec then
		local dest = projects.promotedDir(projects.load("."), item.root, item.id)
		local listedPromoted = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main", "--", dest })
		if listedPromoted.ok then
			local prefix = dest .. "/"
			for relPath in string.gmatch(listedPromoted.stdout .. "\n", "([^\n]*)\n") do
				if string.sub(relPath, 1, #prefix) == prefix and string.match(relPath, "%.spec%.luau$") then
					local body = show(relPath)
					if body then
						promoted[string.sub(relPath, #prefix + 1)] = body
					end
				end
			end
		end
	end
	return approvalLib.partsOf(id, folder, promoted)
end

function approvewalk.ownerApply(root: string, id: string, wantHash: string, run: string?, ctx: Ctx)
	approvewalk.refuseOwnerEnv(ctx, "approve", id, `./zn approve {id}`)
	if not store.isIssueId(id) then
		ctx.fail(`usage: approve --owner-apply <issue-id> --hash <64-hex>`)
	end
	if not string.match(wantHash, "^" .. string.rep("[0-9a-f]", 64) .. "$") then
		ctx.fail(`{id}: --hash must be a 64-character lowercase hex digest`)
	end
	if run and run ~= "" and not approverun.validRun(run) then
		ctx.fail(`{id}: --run must be a valid run id`)
	end
	if ctx.hasOrigin() then
		sh.run("git", { "fetch", "-q", "origin" })
	end
	local item = store.find(id)
	if not item then
		ownerConflict(`{id}: issue not found in this checkout`)
	end
	local issue = item :: store.Item
	if issue.state == "done" then
		ownerConflict(`{id}: done issue cannot be approved`)
	end
	local trees = ctx.worktrees()
	local mainRoot = trees[1].path
	local scratch = `{mainRoot}/.worktree/.approve-{id}`
	local mainCopy, seen = approveplace.load(id, root, scratch, trees)

	local rwText = originReworkText(issue)
	local rwEntries: { sendback.Entry }? = nil
	if rwText ~= nil then
		local parsed, rwErr = sendback.parse(rwText)
		if not parsed then
			ctx.fail(`{id}: {sendback.FILE} on origin/main does not parse: {rwErr}`)
		end
		rwEntries = parsed
	end
	local layerState: sendback.LayerState = "backlog"
	local finishPatchId: string? = nil
	if mainCopy and mainCopy.active and mainCopy.raft and mainCopy.raft ~= "" then
		layerState, finishPatchId = layergit.layerReworkState(mainCopy.raft, id)
	end
	if rwEntries ~= nil then
		local entries = rwEntries :: { sendback.Entry }
		local function markCopy(c: approveplace.Copy?)
			if not c then
				return
			end
			local st = sendback.state(
				entries,
				c.ready,
				c.hash,
				if c.active then layerState else "backlog",
				if c.active then finishPatchId else nil,
				c.approvalWhen
			)
			if st.since ~= nil or st.open then
				c.reworked = true
			end
		end
		markCopy(mainCopy)
		for _, w in seen do
			markCopy(w.copy)
		end
	end

	local choice, refusal = approveplace.choose(id, mainCopy, seen, false)
	if not choice then
		if mainCopy and not mainCopy.ready then
			ownerConflict(`{id}: cannot approve draft design ({refusal or "not design: ready"})`)
		end
		ownerConflict(`{id}: {refusal or "not eligible for approval"}`)
	end
	local chosen = choice :: approveplace.Choice
	if chosen.kind == "approved" or chosen.kind == "pushed" then
		ownerConflict(`{id}: already approved`)
	end

	local targetCopy: approveplace.Copy? = mainCopy
	local targetPath: string? = nil
	if chosen.kind == "worktree" then
		for _, w in seen do
			if w.path == chosen.path then
				targetCopy = w.copy
				targetPath = w.path
				break
			end
		end
	end
	if not targetCopy then
		ownerConflict(`{id}: no design found at {chosen.name}`)
	end
	local copy = targetCopy :: approveplace.Copy
	if not copy.ready then
		ownerConflict(`{id}: cannot approve draft design`)
	end

	local targetDoc = ""
	if targetPath then
		local fullDoc = `{targetPath}/{issue.doc}`
		if not fs.isFile(fullDoc) then
			ownerConflict(`{id}: {issue.doc} not found in {chosen.name}`)
		end
		targetDoc = fs.readFile(fullDoc)
	else
		local shown = sh.run("git", { "show", `origin/main:{issue.doc}` })
		if not shown.ok then
			ownerConflict(`{id}: {issue.doc} not found on origin/main`)
		end
		targetDoc = shown.stdout
	end

	if closing.closedDoc(targetDoc) then
		ownerConflict(`{id}: closed issue cannot be approved`)
	end
	local waitingOpen = openlist.waiting(targetDoc)
	if #waitingOpen > 0 then
		ownerConflict(
			`{id}: cannot approve while Open to the human has unruled items ({table.concat(waitingOpen, ", ")}): record a ruling first`
		)
	end
	if rwEntries ~= nil then
		local rwState = sendback.state(
			rwEntries :: { sendback.Entry },
			copy.ready,
			copy.hash,
			if copy.active then layerState else "backlog",
			if copy.active then finishPatchId else nil,
			copy.approvalWhen
		)
		if rwState.open then
			ownerConflict(`{id}: open rework must be resolved before approval`)
		end
	end

	local branchName = ""
	local parts: contract.Parts? = nil
	if targetPath then
		local wt = targetPath :: string
		local sym = sh.run("git", { "-C", wt, "symbolic-ref", "--short", "-q", "HEAD" })
		if not sym.ok or sh.trim(sym.stdout) == "" then
			ownerConflict(`{id}: worktree {chosen.name} is on a detached HEAD`)
		end
		branchName = sh.trim(sym.stdout)
		if copy.active then
			local st = sh.run("git", { "-C", wt, "status", "--porcelain" })
			if not st.ok or sh.trim(st.stdout) ~= "" then
				ownerConflict(`{id}: active raft worktree {chosen.name} has uncommitted changes`)
			end
			local raftId = copy.raft or ""
			local layers = layergit.layersOf(raftId)
			local topLayer = layers[#layers]
			if not topLayer or topLayer.name ~= branchName then
				ownerConflict(
					`{id}: active raft worktree must be on top layer {if topLayer then topLayer.name else "?"}`
				)
			end
		end
		local collected, paths, cErr = approvalLib.collect(wt, issue)
		if not collected then
			ownerConflict(`{id}: cannot build contract in {chosen.name}: {cErr or "unknown"}`)
		end
		local statusArgs = { "-C", wt, "status", "--porcelain", "--" }
		for _, p in paths do
			table.insert(statusArgs, p)
		end
		local dirty = sh.run("git", statusArgs)
		if not dirty.ok or sh.trim(dirty.stdout) ~= "" then
			ownerConflict(`{id}: contract files have uncommitted changes in {chosen.name}`)
		end
		parts = collected
	else
		local collected, cErr = originPartsOf(id, issue)
		if not collected then
			ownerConflict(`{id}: cannot build contract on origin/main: {cErr or "unknown"}`)
		end
		parts = collected
	end

	local liveParts = parts :: contract.Parts
	local liveHash = contract.hash(liveParts)
	if liveHash ~= wantHash then
		ownerConflict(`{id}: contract hash mismatch (page showed {wantHash}, live is {liveHash})`)
	end

	local gitName = sh.run("git", { "config", "--get", "user.name" })
	local whoBase = contract.who(if gitName.ok then sh.trim(gitName.stdout) else "")
	if whoBase == "" then
		ctx.fail("approve needs a git identity (git config user.name)")
	end
	local who = if run and run ~= "" then `{whoBase} (walkthrough {run})` else whoBase
	local when = os.date("!%Y-%m-%dT%H:%M:%SZ") :: string
	local newRow: contract.Row = {
		when = when,
		who = who,
		hash = liveHash,
		parts = contract.partHashes(liveParts),
	}

	if targetPath then
		local wt = targetPath :: string
		local appRel = approvalLib.file(issue)
		local appFull = `{wt}/{appRel}`
		local rows: { contract.Row } = {}
		if fs.isFile(appFull) then
			local parsed = contract.parse(fs.readFile(appFull))
			if parsed then
				rows = parsed
			end
		end
		table.insert(rows, newRow)
		sh.writeReplacing(appFull, contract.render(rows))
		local added = sh.run("git", { "-C", wt, "add", "--", appRel })
		if not added.ok then
			ctx.fail(`{id}: git add failed: {sh.trim(added.stderr)}`)
		end
		local committed = sh.run("git", { "-C", wt, "commit", "-q", "-m", `tracker: approve {id}` })
		if not committed.ok then
			ctx.fail(`{id}: git commit failed: {sh.trim(committed.stderr)}`)
		end
		if ctx.publishing and not ctx.publishing() then
			ctx.fail(`{id}: publishing is off`)
		end
		local pushed = sh.run("git", { "-C", wt, "push", "-q", "origin", `HEAD:refs/heads/{branchName}` })
		if not pushed.ok then
			ctx.fail(`{id}: git push origin {branchName} failed: {sh.trim(pushed.stderr)}`)
		end
	else
		if ctx.publishing and not ctx.publishing() then
			ctx.fail(`{id}: publishing is off`)
		end
		if ctx.refuseStale then
			ctx.refuseStale()
		end
		local appRel = approvalLib.file(issue)
		local pubRes = publish.commit(mainRoot, function(_paths, read)
			local existing = read(appRel)
			local rows: { contract.Row } = {}
			if existing then
				local parsed = contract.parse(existing)
				if parsed then
					rows = parsed
				end
			end
			table.insert(rows, newRow)
			return { { path = appRel, content = contract.render(rows) } }
		end, `tracker: approve {id}`)
		if not pubRes.ok then
			ctx.fail(`{id}: publish failed: {pubRes.reason or "unknown"}`)
		end
		if ctx.pullMain then
			local pullErr = ctx.pullMain()
			if pullErr then
				ctx.fail(`{id}: cannot fast-forward main checkout: {pullErr}`)
			end
		end
	end

	if run and run ~= "" then
		pcall(approverun.addApplied, mainRoot, run, {
			ticket = id,
			guess = "-",
			outcome = "recorded",
			when = when,
		})
	end
	pcall(approvewalk.refreshAll, mainRoot)
	themesAfter(mainRoot, ctx)
	livecall.poke("approvals", "")
	livecall.poke("themes", "")
	say(`approved {id} {liveHash}`)
end

function approvewalk.ownerAnswer(
	_root: string,
	id: string,
	wantHash: string,
	source: string,
	answersJson: string,
	ctx: Ctx
)
	approvewalk.refuseOwnerEnv(ctx, "approve", id, `./zn approve --owner-answer {id}`)
	if not (store.isIssueId(id) or store.isRaftId(id)) then
		ctx.fail(`usage: approve --owner-answer <id> --hash <64-hex> [--source dispatch|tracker]`)
	end
	if not string.match(wantHash, "^" .. string.rep("[0-9a-f]", 64) .. "$") then
		ctx.fail(`{id}: --hash must be a 64-character lowercase hex digest`)
	end
	if source ~= "" and source ~= "dispatch" and source ~= "tracker" then
		ctx.fail(`{id}: --source must be empty, dispatch, or tracker`)
	end
	local okDec, decoded = pcall(serde.decode, "json" :: "json", answersJson)
	if not okDec or type(decoded) ~= "table" or #(decoded :: { any }) == 0 then
		ctx.fail(`{id}: stdin must be a non-empty JSON array of answers`)
	end
	local inputs: { questionsLib.AnswerInput } = {}
	for _, entry in decoded :: { any } do
		if type(entry) == "table" then
			table.insert(inputs, {
				key = if type(entry.key) == "string" then entry.key else nil,
				choice = if type(entry.choice) == "string" then entry.choice else nil,
				note = if type(entry.note) == "string" then entry.note else nil,
			})
		end
	end
	local mainRoot = ctx.worktrees()[1].path
	type Cand = { source: string, path: string, rel: string, raw: string }
	local cands: { Cand } = {}
	if source == "" or source == "dispatch" then
		for _, qf in dispatcher.questionFiles(mainRoot) do
			if qf.id == id then
				table.insert(cands, { source = "dispatch", path = qf.path, rel = qf.rel, raw = qf.raw })
			end
		end
	end
	if source == "" or source == "tracker" then
		local item = store.find(id)
		if item then
			if item.state == "done" then
				if source == "tracker" then
					ownerConflict(`{id}: done item cannot be answered`)
				end
			else
				local front = store.readFront(item.doc)
				if closing.isClosed(front) then
					if source == "tracker" then
						ownerConflict(`{id}: closed item cannot be answered`)
					end
				else
					local qRel = `{item.dir}/questions.md`
					local qFull = `{mainRoot}/{qRel}`
					if fs.isFile(qFull) then
						table.insert(
							cands,
							{ source = "tracker", path = qFull, rel = qRel, raw = fs.readFile(qFull) }
						)
					end
				end
			end
		end
	end
	if #cands == 0 then
		ownerConflict(`{id}: no open questions.md found`)
	end
	local matched: { Cand } = {}
	for _, c in cands do
		if serde.hash("sha256", c.raw) == wantHash then
			table.insert(matched, c)
		end
	end
	if #matched == 0 then
		ownerConflict(`{id}: questions.md hash mismatch: reload before answering`)
	end
	if #matched > 1 then
		ownerConflict(`{id}: multiple questions.md match; specify --source`)
	end
	local target = matched[1]
	local updated, aErr = questionsLib.applyAnswers(target.raw, inputs)
	if not updated then
		ctx.fail(`{id}: {aErr or "failed to apply answers"}`)
	end
	local nextHint = ""
	if target.source == "dispatch" then
		sh.writeReplacing(target.path, updated :: string)
		nextHint = `./zn dispatch retry {id}`
	else
		if ctx.publishing and not ctx.publishing() then
			ctx.fail(`{id}: publishing is off`)
		end
		if ctx.refuseStale then
			ctx.refuseStale()
		end
		local hashMismatch = false
		local pubRes = publish.commit(mainRoot, function(_paths, read)
			local existing = read(target.rel)
			if not existing or serde.hash("sha256", existing) ~= wantHash then
				hashMismatch = true
				return `{id}: questions.md hash mismatch on origin/main`
			end
			return { { path = target.rel, content = updated :: string } }
		end, `tracker: answer {id} questions.md`)
		if not pubRes.ok then
			if hashMismatch then
				ownerConflict(pubRes.reason or `{id}: questions.md hash mismatch`)
			end
			ctx.fail(`{id}: publish failed: {pubRes.reason or "unknown"}`)
		end
		if ctx.pullMain then
			local pullErr = ctx.pullMain()
			if pullErr then
				ctx.fail(`{id}: cannot fast-forward main checkout: {pullErr}`)
			end
		end
		nextHint = `answered {target.rel}`
	end
	pcall(approvewalk.refreshAll, mainRoot)
	themesAfter(mainRoot, ctx)
	livecall.poke("approvals", "")
	livecall.poke("themes", "")
	say(serde.encode("json" :: "json", { source = target.source, nextHint = nextHint }))
end

-- Handles the forms the walkthrough adds. True when it handled the call, false for the old forms (a bare issue id,
-- or --check/--publish with one), which `cmd.approve` keeps.
function approvewalk.run(pos: { string }, opts: { [string]: { string } }, ctx: Ctx): boolean
	if opts["--help"] then
		say(
			"usage: approve <issue-id> [--check|--publish] | [<R-id>] [--walk <issue-id>] [--queue] | --ruling <run> <issue-id> approve|change ... | --apply <run>"
		)
		return true
	end
	if opts["--owner-apply"] then
		if #pos ~= 1 then
			ctx.fail("usage: approve --owner-apply <issue-id> --hash <64-hex> [--run <run>]")
		end
		for k in opts do
			if k ~= "--owner-apply" and k ~= "--hash" and k ~= "--run" then
				ctx.fail(
					`usage: approve --owner-apply <issue-id> --hash <64-hex> [--run <run>] (unknown option {k})`
				)
			end
		end
		local wantHash = (opts["--hash"] or {})[1] or ""
		local run = (opts["--run"] or {})[1]
		local trees = ctx.worktrees()
		approvewalk.ownerApply(trees[1].path, pos[1], wantHash, run, ctx)
		return true
	end
	if opts["--owner-answer"] then
		if #pos ~= 1 then
			ctx.fail("usage: approve --owner-answer <id> --hash <64-hex> [--source dispatch|tracker]")
		end
		for k in opts do
			if k ~= "--owner-answer" and k ~= "--hash" and k ~= "--source" then
				ctx.fail(
					`usage: approve --owner-answer <id> --hash <64-hex> [--source dispatch|tracker] (unknown option {k})`
				)
			end
		end
		local wantHash = (opts["--hash"] or {})[1] or ""
		local source = (opts["--source"] or {})[1] or ""
		local stdinText = stdio.readToEnd()
		local trees = ctx.worktrees()
		approvewalk.ownerAnswer(trees[1].path, pos[1], wantHash, source, stdinText, ctx)
		return true
	end
	local asked = pos[1]
	local walks = opts["--walk"] ~= nil
	local isNew = opts["--queue"] ~= nil
		or opts["--ruling"] ~= nil
		or opts["--apply"] ~= nil
		or walks
		or #pos == 0
		or (asked ~= nil and string.sub(asked, 1, 1) ~= "-" and not store.isIssueId(asked))
	if not isNew then
		return false
	end
	local trees = ctx.worktrees()
	local root = trees[1].path
	local forms = (if opts["--ruling"] then 1 else 0) + (if opts["--apply"] then 1 else 0)
	if
		forms > 1
		or (
			(opts["--ruling"] or opts["--apply"])
			and (opts["--check"] or opts["--publish"] or opts["--queue"] or walks)
		)
	then
		ctx.fail(
			"usage: approve [<R-id>] [--walk <issue-id>] [--queue] | --ruling <run> <issue-id> approve|change ... | --apply <run>"
		)
	end
	if opts["--ruling"] then
		ruling(pos, opts, root, ctx)
		return true
	end
	if opts["--apply"] then
		if #pos ~= 1 then
			ctx.fail("usage: approve --apply <run>")
		end
		for k in opts do
			if k ~= "--apply" then
				ctx.fail(`usage: approve --apply <run> (unknown option {k})`)
			end
		end
		apply(pos[1], root, ctx, nil)
		return true
	end
	if opts["--check"] or opts["--publish"] then
		ctx.fail("usage: approve <issue-id> [--check|--publish] (a scope takes --queue, or no option)")
	end
	for k in opts do
		if k ~= "--queue" and k ~= "--walk" then
			ctx.fail(`usage: approve [<R-id>] [--walk <issue-id>] [--queue] (unknown option {k})`)
		end
	end
	local scope = ""
	if walks then
		scope = (opts["--walk"] or {})[1] or ""
		if #pos > 0 or not store.isIssueId(scope) then
			ctx.fail("usage: approve --walk <issue-id> [--queue]")
		end
	elseif asked then
		if store.isIssueId(asked) then
			ctx.fail(`approve: {asked} is a ticket: use ./zn approve --walk {asked} [--queue]`)
		end
		if #pos > 1 or not string.match(asked, "^R%d%d%d%d$") then
			ctx.fail(
				`approve: {asked} is not a raft or a ticket. Scopes are a raft id (R0050), --walk <issue-id> and none (the folder's project); tributaries come with the board's reader.`
			)
		end
		scope = asked
	end
	local queueOnly = opts["--queue"] ~= nil
	if not queueOnly then
		local hint = if walks
			then `./zn approve --walk {scope}`
			elseif scope == "" then "./zn approve"
			else `./zn approve {scope}`
		refuseAgent(ctx, scope, hint)
	end
	local run, g = writeRun(root, scope, ctx)
	if not run then
		say(`nothing waits for approval in {scopeText(scope)} ({g.working + g.drafts} still being worked)`)
		return true
	end
	printQueue(run, root, g)
	if queueOnly then
		say(
			`In a session, run /z-approve {run}; it writes rulings, then the person runs ./zn approve --apply {run} in a terminal.`
		)
		return true
	end
	local code = launch(run, root, if walks then `--walk {scope}` else scope, ctx)
	if code ~= 0 then
		local found = approverun.read(root, run)
		local count = if found then #(found :: approverun.Run).rulings else 0
		say(`claude exited with code {code}`)
		if count == 0 then
			say(
				`the session wrote no rulings; nothing to apply. ./zn approve --apply {run} applies any written later`
			)
			return true
		end
		stdio.write(`the session ended with an error; apply the {count} rulings it wrote? [y/N] `)
		local answer = readTerminal()
		say("")
		if answer ~= "y" and answer ~= "Y" then
			say(`not applied: ./zn approve --apply {run} applies them later`)
			return true
		end
	end
	apply(run, root, ctx, g.rows)
	return true
end

return approvewalk
