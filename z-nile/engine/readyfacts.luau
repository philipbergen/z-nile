--!strict
-- The texts `./zn ready` already has on disk, as the facts readycheck.reason reads. work next builds the
-- same facts from origin/main. Neither path pushes.

local contract = require("./contract")
local fs = require("@lune/fs")
local idea = require("./idea")
local openlist = require("./openlist")
local process = require("@lune/process")
local projects = require("./projects")
local raftplan = require("./raftplan")
local readycheck = require("./readycheck")
local sendback = require("./sendback")
local settings = require("../lib/settings")
local statusLib = require("./status")
local stdio = require("@lune/stdio")
local store = require("./store")
local trail = require("./trail")

local readyfacts = {}

local function walk(dir: string, take: (string) -> boolean): { [string]: string }
	local out: { [string]: string } = {}
	local function rec(rel: string)
		local base = if rel == "" then dir else `{dir}/{rel}`
		if not fs.isDir(base) then
			return
		end
		for _, name in fs.readDir(base) do
			if name ~= "." and name ~= ".." then
				local child = if rel == "" then name else `{rel}/{name}`
				local full = `{dir}/{child}`
				if fs.isDir(full) then
					rec(child)
				elseif fs.isFile(full) and take(child) then
					out[child] = fs.readFile(full)
				end
			end
		end
	end
	rec("")
	return out
end

local function promoted(item: store.Item): { [string]: string }
	local dest = projects.promotedDir(projects.load("."), item.root, item.id)
	return walk(dest, function(rel: string): boolean
		return string.match(rel, "%.spec%.luau$") ~= nil
	end)
end

-- f0465: whether the newest idea rework (sendback.maxIdeaN) has been re-captured on `head` (default origin/main).
-- Walks trail.read newest-first so compaction/renumber cuts are respected; falls back to `not sendback.entryOpen(...)`
-- when neither commit appears in the id's current life (after compact/renumber, or an in-memory snapshot).
function readyfacts.ideaRecaptured(
	id: string,
	entries: { sendback.Entry },
	originDesignReady: boolean,
	originContractHash: string?,
	head: string?
): (boolean, number?)
	local maxIdeaN = sendback.maxIdeaN(entries)
	if maxIdeaN == nil then
		return true, nil
	end
	local maxEntry: sendback.Entry? = nil
	for _, e in entries do
		if e.n == maxIdeaN then
			maxEntry = e
			break
		end
	end
	if maxEntry == nil then
		return true, nil
	end
	local ref = head or "origin/main"
	local commits = trail.read("issues", id, function(name: string): boolean
		return name == `{id}.md` or name == sendback.FILE
	end, ref)
	if commits ~= nil then
		local reworkSubj = `tracker: rework {id} idea W{maxIdeaN}`
		for _, c in commits do
			if c.status ~= "D" and table.find(trail.namedIds(c.subject), id) ~= nil then
				return true, maxIdeaN
			end
			if c.subject == reworkSubj then
				return false, maxIdeaN
			end
		end
	end
	return not sendback.entryOpen(maxEntry, originDesignReady, originContractHash, "backlog", nil), maxIdeaN
end

-- f0465: post-prep idea check for `ready` (where origin/main's doc is design: ready and may hold Guess-mode
-- design-review bullets settled by Guessed): idea: present implies challenged + non-empty idea-review-001.md,
-- openlist.waiting is empty, and openlist.pending holds no idea-review-NNN bullet.
function readyfacts.postPrepIdeaProblem(id: string, doc: string, reviewText: string?): string?
	local key = idea.frontKey(doc)
	if key ~= nil then
		if key ~= "challenged" or reviewText == nil or string.match(reviewText, "^%s*$") ~= nil then
			return `{id}: no idea-review-001.md (the idea was not challenged): ./zn idea {id}`
		end
	end
	local waiting = openlist.waiting(doc)
	if #waiting > 0 then
		return `{id}: open to the human ({table.concat(waiting, ", ")}): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):`
	end
	local badIdea: { string } = {}
	for _, item in openlist.pending(doc) do
		if string.match(item, "^idea%-review%-%d%d%d") ~= nil then
			table.insert(badIdea, item)
		end
	end
	if #badIdea > 0 then
		return `{id}: open idea-review bullet ({table.concat(badIdea, ", ")}): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):`
	end
	return nil
end

-- f0465: refusal when `rework.md` has an idea entry that has not been re-captured or fails post-prep idea validation.
function readyfacts.ideaUnrecaptured(
	id: string,
	doc: string,
	files: { [string]: string },
	specs: { [string]: string },
	head: string?
): string?
	local rwText = files[sendback.FILE]
	if rwText == nil then
		return nil
	end
	local entries = sendback.parse(rwText)
	if not entries then
		return nil -- readycheck.reason reports the parse error directly
	end
	local maxIdeaN = sendback.maxIdeaN(entries)
	if maxIdeaN == nil then
		return nil
	end
	local front = store.frontOf(doc)
	local parts = contract.build(doc, files["check.sh"] or "", specs, files["guesses.md"])
	local hash = if parts then contract.hash(parts) else nil
	local recaptured = readyfacts.ideaRecaptured(id, entries, front.design == "ready", hash, head)
	if not recaptured then
		return `{id}: idea rework W{maxIdeaN} has not been re-captured on origin/main: run ./zn idea {id} --text "<owner note>" and ./zn land -m "tracker: new {id} <title>" first`
	end
	return readyfacts.postPrepIdeaProblem(id, doc, files["idea-review-001.md"])
end

local function memberFacts(members: { store.Item }): { readycheck.Member }
	local isMember: { [string]: boolean } = {}
	for _, m in members do
		isMember[m.id] = true
	end
	local built: { readycheck.Member } = {}
	for _, m in members do
		local mf = store.readFront(m.doc)
		local files = walk(m.dir, function(rel: string): boolean
			return raftplan.isDesignFile(rel, m.id)
				or rel == "approval.md"
				or rel == "guesses.md"
				or rel == sendback.FILE
				or rel == "idea-review-001.md"
		end)
		local docText = if fs.isFile(m.doc) then fs.readFile(m.doc) else ""
		local specs = readycheck.specs(files, promoted(m))
		table.insert(built, {
			id = m.id,
			design = mf.design or "",
			doc = docText,
			deps = readycheck.deps(mf.depends_on, function(id: string): string
				if isMember[id] then
					return "member"
				end
				local found = store.find(id)
				return if found then found.state else "missing"
			end),
			files = files,
			specs = specs,
			approval = files["approval.md"],
			approvalFile = `{m.dir}/approval.md`,
			ideaUnrecaptured = readyfacts.ideaUnrecaptured(m.id, docText, files, specs),
		})
	end
	return built
end

export type SingleOpts = {
	light: boolean?,
	requireApproval: boolean?,
	preCodeApproval: boolean?,
	onMembers: { string }?,
}

-- f0420 step 3: the first reason `./zn ready <issue>` would refuse the single raft it is about to make for an easy
-- ticket in no raft, judged as ready judges a prepared raft: the raft is made of the ticket and the raft's check.sh
-- text it would have. Nil when it would accept.
function readyfacts.lightReason(issue: store.Item, raftId: string, checkText: string): string?
	return readyfacts.lightFrom(memberFacts({ issue })[1], raftId, checkText)
end

-- f0464: the first reason `./zn ready <issue>` would refuse the single raft it is about to make for any prepared
-- ticket in no raft, from member facts the caller built (ready builds them from the snapshot it publishes).
function readyfacts.singleFrom(
	member: readycheck.Member,
	raftId: string,
	checkText: string,
	opts: SingleOpts?
): string?
	local o: SingleOpts = opts or {}
	local why = readycheck.reason({
		id = raftId,
		where = "backlog",
		status = "prepared",
		dir = "",
		design = "ready",
		doc = "",
		grouped = nil,
		questions = false,
		listed = { member.id },
		members = { member },
		files = { ["check.sh"] = checkText },
		loaded = true,
		requireApproval = o.requireApproval == true,
		preCodeApproval = o.preCodeApproval,
		light = o.light == true,
		onMembers = o.onMembers,
	})
	return why
end

-- The same judgement for the light path (`light = true`, outside the dispatcher, no `--on`).
function readyfacts.lightFrom(member: readycheck.Member, raftId: string, checkText: string): string?
	return readyfacts.singleFrom(member, raftId, checkText, { light = true })
end

-- The first reason ready would refuse this raft, from the working tree. Nil when it would accept.
-- `requireApproval` is ready's rule under ./zn dispatch; `onMembers` the members of the raft `--on` names (f0399).
function readyfacts.reason(
	raft: store.Item,
	members: { store.Item },
	requireApproval: boolean?,
	onMembers: { string }?
): string?
	local front = store.readFront(raft.doc)
	local built = memberFacts(members)
	local files = walk(raft.dir, function(rel: string): boolean
		return rel == "check.sh"
			or rel == "questions.md"
			or string.match(rel, "^design%-review%-%d+%.md$") ~= nil
			or string.match(rel, "^design%-refute%-%d+%.md$") ~= nil
	end)
	local why = readycheck.reason({
		id = raft.id,
		where = raft.state,
		status = statusLib.effective(front, raft.state),
		dir = raft.dir,
		design = front.design or "",
		doc = if fs.isFile(raft.doc) then fs.readFile(raft.doc) else "",
		grouped = front.grouped,
		questions = fs.isFile(`{raft.dir}/questions.md`),
		listed = store.idList(front.issues),
		members = built,
		files = files,
		loaded = true,
		requireApproval = requireApproval,
		preCodeApproval = (process.env.ZN_PRE_CODE_APPROVAL or "") ~= "" or (function(): boolean
			local g, gerr = settings.readOrigin(".")
			if gerr then
				stdio.ewrite(`{gerr}\n`)
			end
			return g.pre_code_approval ~= "off"
		end)(),
		light = front.light == "true",
		onMembers = onMembers,
	})
	return why
end

return readyfacts
