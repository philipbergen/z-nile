--!strict
-- Pushes a tracker-only commit to origin/main with git plumbing (mktree, no index). Never touches the caller's working
-- tree, index, HEAD or branch. See c0510.
local broker = require("./broker")
local closing = require("./closing")
local ids = require("./ids")
local ledger = require("./ledger")
local pathsLib = require("./paths")
local process = require("@lune/process")
local projects = require("./projects")
local provenance = require("./provenance")
local sendback = require("./sendback")
local task = require("@lune/task")

local publish = {}

export type Change = { path: string, content: string, mode: string?, from: string? }
-- `subject` is the pushed commit's first line, `sha` its id: the poke that follows a publish names them (f0424)
export type Result = { ok: boolean, sha: string?, reason: string?, subject: string? }
-- `roots`: origin/main's project roots (its z-nile/projects.toml), the only roots this publish may write under;
-- `counter`: origin/main's live id counter, z-nile/next, or tracker/next while origin/main has no registry (c0114's
-- execution window: the branch has moved the counter, origin has not yet); `base`: the origin/main sha every read
-- names, so a build that greps the tree (close's dependents, c0278) sees the same one
export type Build = (
	paths: { string },
	read: (string) -> string?,
	roots: { string },
	counter: string,
	base: string
) -> { Change } | string

-- f0420 step 3, generalised by f0464: the one publish that may fill an empty `raft:` of a moved ticket is
-- `ready <issue>` (any prepared ticket in no raft readied alone), which passes `lightClaim`; validateMoves then judges
-- the exception on the whole change set. Nothing else passes it.
-- c0458: the stop of a raft whose final review raised tickets: `raised` maps each raised ticket to its raised level, `released`
-- lists the other members, and `raft` is the raft that is emptied.
export type Raise = { raft: string, raised: { [string]: string }, released: { string } }
export type Options = { lightClaim: boolean?, raise: Raise? }

local function isIssue(id: string): boolean
	return string.match(id, "^[fdc]%d%d%d%d$") ~= nil
end

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

-- The project root at the start of `path` and the rest after it, by shape alone: `.trackers/<name>`, `<name>/.tracker`,
-- or the legacy `tracker`. Whether the root is registered on origin/main is `allowed`'s question, not this one's.
local function splitRoot(path: string): (string?, string?)
	local rest = string.match(path, "^tracker/(.+)$")
	if rest then
		return "tracker", rest
	end
	local uroot, umore = string.match(path, "^(%.trackers/[^/]+)/(.+)$")
	if uroot and umore and projects.shapeOk(uroot) then
		return uroot, umore
	end
	local root, more = string.match(path, "^([^/]+/%.tracker)/(.+)$")
	if root and more and projects.shapeOk(root) then
		return root, more
	end
	return nil, nil
end

-- The id, the path relative to the item directory, and the root, of any file inside an item directory,
-- <root>/(issues|rafts)/[active/ | done/]<ID>/<rel>; nil for anything else. `rel` is one or more segments of
-- [%w._-] that are not `.` or `..`.
function publish.itemPath(path: string): (string?, string?, string?)
	if string.sub(path, 1, 1) == "/" then
		return nil, nil, nil
	end
	local root, under = splitRoot(path)
	if not root or not under then
		return nil, nil, nil
	end
	local kind, rest = string.match(under, "^(%a+)/(.+)$")
	if not kind or not rest or (kind ~= "issues" and kind ~= "rafts") then
		return nil, nil, nil
	end
	local stripped: string = string.match(rest, "^active/(.+)$") or string.match(rest, "^done/(.+)$") or rest
	local id, rel = string.match(stripped, "^(%w+)/(.+)$")
	if not id or not rel then
		return nil, nil, nil
	end
	local okId = if kind == "issues"
		then string.match(id, "^[fdc]%d%d%d%d$") ~= nil
		else string.match(id, "^R%d%d%d%d$") ~= nil
	if not okId then
		return nil, nil, nil
	end
	for _, seg in string.split(rel, "/") do
		if seg == "." or seg == ".." or not string.match(seg, "^[%w%._%-]+$") then
			return nil, nil, nil
		end
	end
	return id, rel, root
end

-- The live id counter of a base, from the base alone (never the working tree), and whether this publish moves it there
-- (c0114), for a base that has the registry (publish.commit refuses one without it, so before c0114 lands only the
-- main checkout's older engine numbers, on tracker/next). The branch that lands c0114 never touches the counter;
-- origin moves it once:
-- - the base has z-nile/next: that is the counter;
-- - the base has no z-nile/next, and tracker/next parses (c0114 has just landed): z-nile/next is the counter and
--   `migrate` is true: this publish writes z-nile/next from tracker/next's counters and the tombstone at tracker/next,
--   in its one lease push.
function publish.counterOf(hasNew: boolean, oldText: string?): (string, boolean)
	if hasNew then
		return ids.FILE, false
	end
	return ids.FILE, oldText ~= nil and ids.parse(oldText) ~= nil
end

-- <root>/(issues|rafts)/[active/ | done/]<ID>/(<ID>.md | check.sh), the id's prefix matching the kind, under a root
-- that `roots` (origin/main's registry, never the working tree's; no default, c0114) lists. Also the live counter
-- `counter` (default z-nile/next; publish.counterOf).
function publish.allowed(path: string, roots: { string }, counter: string?): boolean
	local within: { string } = roots
	if path == (counter or ids.FILE) then
		return true
	end
	if path == ids.FILE or table.find(ids.LEGACY_COUNTERS, path) ~= nil then
		return false -- a non-live or legacy counter file: never written except via atomic migrate tombstone
	end
	if string.find(path, "..", 1, true) or string.sub(path, 1, 1) == "/" then
		return false
	end
	local id, rel, root = publish.itemPath(path)
	if not id or not rel or not root or not table.find(within, root) then
		return false
	end
	if string.find(rel, "/", 1, true) then
		return false
	end
	-- an issue's spend.md, approval.md and rework.md and an item's provenance.md and questions.md are published; a raft's summary stays on its branch
	return rel == `{id}.md`
		or rel == "check.sh"
		or rel == "provenance.md"
		or rel == "questions.md"
		or (isIssue(id) and (rel == "spend.md" or rel == "approval.md" or rel == sendback.FILE))
end

-- The directory of an item file: `path` without its `/<rel>`.
local function itemDir(path: string, rel: string): string
	return string.sub(path, 1, #path - #rel - 1)
end

-- The document with its single `status:` frontmatter line removed, or nil when it has no well-formed
-- frontmatter. A published edit of an existing document may differ from origin's only in that line, or be exactly a
-- close (`closing.guard`, c0278).
local function withoutStatus(text: string): string?
	local head, block, rest = string.match(text, "^(%-%-%-\n)(.-\n)(%-%-%-\n.*)$")
	if not head or not block or not rest then
		return nil
	end
	local lines = 0
	local kept = string.gsub("\n" .. block, "\nstatus:[^\n]*", function()
		lines += 1
		return ""
	end)
	if lines > 1 then
		return nil
	end
	return head .. kept .. rest
end

-- Why a published edit to an open item's `questions.md` refuses, or nil: no carriage returns, and every existing `## `
-- heading line must remain present in `content` so questions are never dropped when recording answers.
function publish.questionsEdit(existing: string?, content: string): string?
	if string.find(content, "\r", 1, true) then
		return "carriage returns are not allowed in questions.md"
	end
	if existing and existing ~= "" then
		local normOld = (string.gsub(string.gsub(existing, "\r\n", "\n"), "\r", "\n"))
		local haveHead: { [string]: boolean } = {}
		for line in string.gmatch(content .. "\n", "(.-)\n") do
			if string.sub(line, 1, 3) == "## " then
				haveHead[trim(line)] = true
			end
		end
		for line in string.gmatch(normOld .. "\n", "(.-)\n") do
			if string.sub(line, 1, 3) == "## " then
				local h = trim(line)
				if not haveHead[h] then
					return `questions.md must preserve existing heading "{h}"`
				end
			end
		end
	end
	return nil
end

-- Why a published edit of an existing item document `existing` into `content` refuses, or nil. A closed document is
-- never published again; new content that is closed (or carries wont_do) is only ever exactly one close, as
-- closing.guard recomputes it, so a status-only edit can't stamp `closed-…` without its reason (R0115 review 001 F1);
-- anything else changes only the status: line.
function publish.existingEdit(id: string, existing: string, content: string): string?
	if closing.closedDoc(existing) then
		return `{id} is closed on origin/main: a closed issue's document is never published again`
	end
	if closing.closedDoc(content) then
		local why = closing.guard(existing, content)
		if why then
			return `a published change to an existing document may only edit its status: line (or be one close: ./zn close): {why}`
		end
		return nil
	end
	local before, after = withoutStatus(existing), withoutStatus(content)
	if not before or not after or before ~= after then
		return "a published change to an existing document may only edit its status: line (or be one close: ./zn close)"
	end
	return nil
end

-- Why a moved item document (`old` on origin/main, `content` at its new path) refuses, or nil: a closed issue never
-- moves, a move never closes one (only ./zn close does, in place: R0115 review 001 F1), and a move changes only the
-- status: line.
function publish.movedEdit(id: string, old: string, content: string): string?
	if closing.closedDoc(old) then
		return `{id} is closed on origin/main: a closed issue's document is never published again`
	end
	if closing.closedDoc(content) then
		return `{id}: a move never closes an issue (./zn close closes it where it is)`
	end
	local before, after = withoutStatus(old), withoutStatus(content)
	if not before or not after or before ~= after then
		return "a moved document may only change its status: line"
	end
	return nil
end

local function git(
	cwd: string,
	args: { string },
	env: { [string]: string }?,
	stdin: string?
): process.ExecResult
	return process.exec(
		"git",
		args,
		{ cwd = cwd, env = env, stdio = if stdin then { stdin = stdin } else nil }
	)
end

local function fail(reason: string): Result
	return { ok = false, reason = reason }
end

type Node = { blob: string?, mode: string?, remove: boolean?, children: { [string]: Node } }
type Step = (args: { string }, stdin: string?) -> (string?, string?)

-- The tree `treeish` (nil for none) with `node`'s changes applied, as a new tree object; each level is one
-- `ls-tree -z` and one `mktree -z`, and only the trees on a changed path are rebuilt. A removed entry is dropped, and
-- a subtree left with no entries is dropped from its parent (the third result says the tree is empty).
local function makeTree(
	step: Step,
	treeish: string?,
	node: Node,
	prefix: string
): (string?, string?, boolean?)
	local entries: { [string]: string } = {} -- name -> "<mode> <type> <object>"
	if treeish then
		local listed, le = step({ "ls-tree", "-z", treeish })
		if not listed then
			return nil, le
		end
		for _, rec in string.split(listed, "\0") do
			if rec ~= "" then
				-- "<mode> <type> <object>\t<name>": the name may hold spaces, tabs, anything but NUL
				local meta, name = string.match(rec, "^(%d+ %a+ %x+)\t(.+)$")
				if not meta or not name then
					return nil, `cannot read the tree at {prefix}: {rec}`
				end
				entries[name] = meta
			end
		end
	end
	for name, child in node.children do
		if child.remove then
			entries[name] = nil
		elseif child.blob then
			entries[name] = `{child.mode} blob {child.blob}`
		else
			local existing = entries[name]
			local sub = if existing then string.match(existing, "^040000 tree (%x+)$") else nil
			if existing and not sub then
				return nil, `{prefix}{name} is a file on origin/main, not a folder`
			end
			local made, me, emptied = makeTree(step, sub, child, `{prefix}{name}/`)
			if not made then
				return nil, me
			end
			if emptied then
				entries[name] = nil
			else
				entries[name] = `040000 tree {made}`
			end
		end
	end
	local input: { string } = {}
	for name, meta in entries do
		table.insert(input, `{meta}\t{name}\0`)
	end
	local tree, te = step({ "mktree", "-z" }, table.concat(input))
	tree = if tree then trim(tree) else nil
	if not tree or not string.match(tree, "^%x+$") then
		return nil, te or "mktree failed"
	end
	return tree, nil, #input == 0
end

-- The front matter of a document as lines by key, and its body byte for byte; nil when it has no front matter.
type Front = { keys: { [string]: string }, body: string, lines: { string } }
local function frontParts(text: string): Front?
	local block, body = string.match(text, "^%-%-%-\n(.-)\n%-%-%-\n(.*)$")
	if not block or not body then
		return nil
	end
	local byKey: { [string]: string } = {}
	local all: { string } = {}
	for line in string.gmatch(block .. "\n", "([^\n]*)\n") do
		table.insert(all, line)
		local k = string.match(line, "^([%w_]+):")
		if k then
			if byKey[k] ~= nil then
				return nil
			end
			byKey[k] = (string.gsub(string.match(line, "^[%w_]+:[ ]*(.-)[ ]*$") or "", "%s+$", ""))
		end
	end
	return { keys = byKey, body = body, lines = all }
end

-- f0420 step 3, generalised by f0464: the single-raft claim (`ready <issue>`): a moved ticket document whose `raft:`
-- front-matter key goes from empty to a new single raft that this same publish adds. Returns accepted, then the refusal
-- (a sentence naming what is wrong) when the document tried to change `raft:` and broke a rule; (false, nil) when
-- `raft:` is not what differs, so movedEdit's own refusal stands. Rules, all judged here on the whole change set:
--   1 only the front-matter raft: key (and status:) differs, empty on origin, the body equal byte for byte;
--   2 the raft R is a document ADDED here at <root>/rafts/active/<R>/<R>.md (single: true, light: absent or true,
--     issues: [<id>], the same status: claim stamp) with its check.sh;
--   3 the ticket moves to <root>/issues/active/<id>/;
--   4 R is new on origin (no rafts/**/<R>/) and the counter raise is in the change set when origin has a counter;
--   5 at most one such document per publish (the caller counts).
local function lightClaim(
	id: string,
	old: string,
	c: Change,
	out: { Change },
	onOrigin: { [string]: string },
	counter: string,
	read: (string) -> string?
): (boolean, string?)
	local beforeFront, afterFront = frontParts(old), frontParts(c.content)
	if not beforeFront or not afterFront then
		return false, nil
	end
	local before, after = beforeFront.keys, afterFront.keys
	local beforeBody, afterBody = beforeFront.body, afterFront.body
	if before.raft == nil or after.raft == nil or before.raft == after.raft then
		return false, nil
	end
	local why = `light claim: {c.path}`
	if before.raft ~= "" then
		return false,
			`{why}: {id} already names {before.raft} on origin/main: a document that has a raft never changes it`
	end
	local raftId = after.raft
	if not string.match(raftId, "^R%d%d%d%d$") then
		return false, `{why}: raft: {raftId} is not a raft id`
	end
	-- the whole front-matter block, line by line (a list item or a comment too), but the status: and raft: lines
	local function rest(lines: { string }): { string }
		local kept: { string } = {}
		for _, line in lines do
			if not string.match(line, "^status:") and not string.match(line, "^raft:") then
				table.insert(kept, line)
			end
		end
		return kept
	end
	local beforeRest, afterRest = rest(beforeFront.lines), rest(afterFront.lines)
	for i = 1, math.max(#beforeRest, #afterRest) do
		if beforeRest[i] ~= afterRest[i] then
			local line = afterRest[i] or beforeRest[i]
			local key = string.match(line, "^([%w_]+):")
			return false,
				`{why}: besides status: and raft:, the front matter differs in {if key
					then key
					else "a line without a key"} ({line})`
		end
	end
	if beforeBody ~= afterBody then
		return false,
			`{why}: the body differs from origin/main: only the front-matter raft: line may be filled`
	end
	local _, rel, root = publish.itemPath(c.path)
	if c.path ~= `{root}/issues/active/{id}/{id}.md` or rel ~= `{id}.md` then
		return false, `{why}: {id} must move to {root}/issues/active/{id}/`
	end
	local raftPath = `{root}/rafts/active/{raftId}/{raftId}.md`
	local added: Change? = nil
	local checkAdded = false
	for _, other in out do
		if other.path == raftPath and not other.from then
			added = other
		elseif other.path == `{root}/rafts/active/{raftId}/check.sh` and not other.from then
			checkAdded = true
		end
	end
	if not added or onOrigin[raftPath] then
		return false, `{why}: {raftId} is not added by this publish at {raftPath}`
	end
	local rfront = frontParts((added :: Change).content)
	if not rfront then
		return false, `{why}: {raftPath} has no front matter`
	end
	local rf = rfront.keys
	if rf.single ~= "true" then
		return false, `{why}: {raftId} is not single: true`
	end
	if rf.light ~= nil and rf.light ~= "true" then
		local value = if rf.light == "" then "empty" else rf.light
		return false,
			`{why}: {raftId}'s light: is {value}: a single raft ready makes says light: true or has no light: line`
	end
	if rf.issues ~= `[{id}]` then
		return false, `{why}: {raftId} must list exactly [{id}] in issues:, not {rf.issues or "nothing"}`
	end
	if rf.status == nil or rf.status ~= after.status then
		return false, `{why}: {raftId} must carry the same status: claim stamp as {id}`
	end
	if not checkAdded then
		return false, `{why}: {raftId}'s check.sh is not added with it`
	end
	for p in onOrigin do
		if string.find(p, `/{raftId}/`, 1, true) then
			return false, `{why}: {raftId} is not new: origin/main already has {p}`
		end
	end
	if onOrigin[counter] ~= nil then
		local raised = false
		local text = read(counter)
		local was = if text then ids.parse(text) else nil
		for _, other in out do
			if other.path == counter then
				local now = ids.parse(other.content)
				if now and was and now.raft > was.raft and now.raft > ids.number(raftId) then
					raised = true
				end
			end
		end
		if not raised then
			return false, `{why}: the counter raise past {raftId} ({counter}) is not in this publish`
		end
	end
	return true, nil
end

local LEVEL_RANK = { easy = 0, normal = 1, risky = 2 } :: { [string]: number }

-- c0435, c0458: the stop of a raft whose final review raised tickets. Each moved raised ticket document may also change
-- `risk:` (to its raised level, never lower than before), `design:` (to draft) and `raft:` (this raft to empty); each
-- released member only `status:` and `raft:` (this raft to empty); the moved raft document `status:` and `issues:`
-- (exactly the raised and released ids to []). Everything else, the body included, is byte for byte. False when the
-- document is none of them, differs in anything else, or the raise raises no ticket.
function publish.raiseEdit(id: string, old: string, new: string, raise: Raise): boolean
	local before, after = frontParts(old), frontParts(new)
	if not before or not after or before.body ~= after.body then
		return false
	end
	if closing.closedDoc(old) or closing.closedDoc(new) then
		return false
	end
	if next(raise.raised) == nil then
		return false -- a raise raises a ticket: with none, stop is the plain stop
	end
	local level = raise.raised[id]
	local isReleased = table.find(raise.released, id) ~= nil
	local keys: { [string]: boolean }
	if level ~= nil then
		keys = { status = true, risk = true, design = true, raft = true }
	elseif isReleased then
		keys = { status = true, raft = true }
	elseif id == raise.raft then
		keys = { status = true, issues = true }
	else
		return false
	end
	local function rest(lines: { string }): { string }
		local kept: { string } = {}
		for _, line in lines do
			local k = string.match(line, "^([%w_]+):")
			if not (k and keys[k]) then
				table.insert(kept, line)
			end
		end
		return kept
	end
	local b, a = rest(before.lines), rest(after.lines)
	if #b ~= #a then
		return false
	end
	for i = 1, #b do
		if b[i] ~= a[i] then
			return false
		end
	end
	if level ~= nil then
		local was = LEVEL_RANK[before.keys.risk or "normal"]
		local now = LEVEL_RANK[after.keys.risk or ""]
		return before.keys.raft == raise.raft
			and after.keys.raft == ""
			and after.keys.design == "draft"
			and after.keys.risk == level
			and level ~= "easy"
			and was ~= nil
			and now ~= nil
			and now >= was
	end
	if isReleased then
		return before.keys.raft == raise.raft and after.keys.raft == ""
	end
	-- the raft: its `issues:` list is exactly the raised and the released ids before, and empty after
	local want: { string } = {}
	for ticket in raise.raised do
		table.insert(want, ticket)
	end
	for _, member in raise.released do
		table.insert(want, member)
	end
	table.sort(want)
	local listed: { string } = {}
	for member in string.gmatch(before.keys.issues or "", "[fdc]%d%d%d%d") do
		table.insert(listed, member)
	end
	table.sort(listed)
	return table.concat(listed, ",") == table.concat(want, ",") and after.keys.issues == "[]"
end

-- c0458: a raise moves the raft and every raised and released member together, each judged a raise, or none of them is.
-- `judged` maps a document id to true when it was judged a raise. Nil when whole, otherwise the refusal.
function publish.raiseWhole(raise: Raise, judged: { [string]: boolean }): string?
	local listed: { string } = { raise.raft }
	for ticket in raise.raised do
		table.insert(listed, ticket)
	end
	for _, member in raise.released do
		table.insert(listed, member)
	end
	local any, all = false, true
	for _, id in listed do
		any = any or judged[id] == true
		all = all and judged[id] == true
	end
	if any and not all then
		return `raise: the raft {raise.raft} and every raised and released member move together, each as a raise`
	end
	return nil
end

-- Checks every move (a change with `from`) in `out` against origin: whole item directories between the backlog and
-- active/, files carried byte for byte (the document may change its status, check.sh its item paths). Returns the
-- source directories of the moves, or a reason. A move's mode is set to its source's. See c0067.
local function validateMoves(
	out: { Change },
	onOrigin: { [string]: string },
	read: (string) -> string?,
	roots: { string },
	counter: string,
	claims: boolean?,
	raise: Raise?
): ({ string }, string?)
	local lightClaims = 0
	local raised: { [string]: boolean } = {}
	local sources: { string } = {}
	local targets: { [string]: boolean } = {}
	local froms: { [string]: boolean } = {}
	local dirs: { [string]: string } = {} -- every id this publish moves -> its target directory
	local srcOf: { [string]: string } = {}
	for _, c in out do
		if targets[c.path] then
			return sources, `{c.path} is written twice in one publish`
		end
		targets[c.path] = true
		local from = c.from
		if from then
			if froms[from] then
				return sources, `{from} is moved twice in one publish`
			end
			froms[from] = true
			local fid, frel, froot = publish.itemPath(from)
			local pid, prel, proot = publish.itemPath(c.path)
			if not fid or not frel or not pid or not prel then
				return sources, `{from} -> {c.path}: both sides of a move must be item files`
			end
			if not table.find(roots, froot :: string) or not table.find(roots, proot :: string) then
				return sources,
					`{from} -> {c.path}: a move stays under a project root that origin/main's registry lists`
			end
			if fid ~= pid or frel ~= prel or froot ~= proot then
				return sources, `{from} -> {c.path}: a move keeps the id, the root and the relative path`
			end
			if not onOrigin[from] then
				return sources, `{from} does not exist on origin/main`
			end
			local src, dst = itemDir(from, frel), itemDir(c.path, prel)
			if src == dst then
				return sources, `{from} -> {c.path}: a move changes the directory`
			end
			if string.find(src .. "/", "/done/", 1, true) or string.find(dst .. "/", "/done/", 1, true) then
				return sources, `{from} -> {c.path}: published moves never touch done/`
			end
			if (srcOf[fid] and srcOf[fid] ~= src) or (dirs[fid] and dirs[fid] ~= dst) then
				return sources, `{fid} is moved between different directories in one publish`
			end
			srcOf[fid], dirs[fid] = src, dst
			if not table.find(sources, src) then
				table.insert(sources, src)
			end
		end
	end
	if #sources == 0 then
		return sources, nil
	end
	for _, c in out do
		local from = c.from
		if not from then
			continue
		end
		local id, rel = publish.itemPath(from)
		local dir = itemDir(c.path, rel :: string)
		if table.find(sources, dir) then
			return sources, `{c.path} is inside {dir}, which this publish moves away`
		end
		if onOrigin[c.path] then
			return sources, `{c.path} already exists on origin/main`
		end
		local old = read(from)
		if not old then
			return sources, `cannot read {from} on origin/main`
		end
		local want = old
		if rel == `{id}.md` then
			local why = publish.movedEdit(id :: string, old, c.content)
			if why and raise and publish.raiseEdit(id :: string, old, c.content, raise) then
				why = nil
				raised[id :: string] = true
			end
			if why and claims then
				local ok, refusal = lightClaim(id :: string, old, c, out, onOrigin, counter, read)
				if refusal then
					return sources, refusal
				end
				if ok then
					lightClaims += 1
					if lightClaims > 1 then
						return sources,
							"light claim: at most one document per publish may fill its raft: line"
					end
					why = nil
				end
			end
			if why then
				return sources, `{c.path}: {why}`
			end
			want = c.content
		elseif rel == "check.sh" then
			want = pathsLib.rewrite(old, dirs)
		end
		if c.content ~= want then
			return sources,
				`{c.path}: a moved file must equal {from} on origin/main (check.sh: with its item paths rewritten)`
		end
		local mode = onOrigin[from]
		if c.mode and c.mode ~= mode then
			return sources, `{c.path}: a move keeps the mode of {from} ({mode})`
		end
		c.mode = mode
	end
	if raise then
		local why = publish.raiseWhole(raise, raised)
		if why then
			return sources, why
		end
	end
	-- whole directories: every file on origin under a source directory moves in this publish
	for _, src in sources do
		for p in onOrigin do
			if string.sub(p, 1, #src + 1) == src .. "/" and not froms[p] then
				return sources, `{src}: {p} is not moved with it (a move carries the whole directory)`
			end
		end
	end
	-- and into a new directory: nothing on origin under a target, so a move never merges into another copy
	for _, dst in dirs do
		for p in onOrigin do
			if string.sub(p, 1, #dst + 1) == dst .. "/" then
				return sources, `{dst} already holds {p} on origin/main: a move goes to a new directory`
			end
		end
	end
	return sources, nil
end

-- Replaces every occurrence of `old` in `text` with `new`, as plain text (string.split takes its separator plainly).
local function replacePlain(text: string, old: string, new: string): string
	if old == "" then
		return text
	end
	return table.concat(string.split(text, old), new)
end

-- git's own words with the tracker's address replaced by "<the tracker's address>", in a host's tracker (f0428: the
-- front door never prints a remote's address); as they are anywhere else. Every fetch and push address of origin is
-- replaced, longest first, in the forms git prints it: as configured, without a trailing slash and without ".git".
function publish.redact(cwd: string, text: string): string
	if process.env.ZN_FRONT_DOOR ~= "1" then
		return text
	end
	local forms: { string } = {}
	for _, args in
		{ { "remote", "get-url", "--all", "origin" }, { "remote", "get-url", "--push", "--all", "origin" } }
	do
		local r = git(cwd, args)
		if r.ok then
			for _, url in string.split(trim(r.stdout), "\n") do
				url = trim(url)
				if url ~= "" then
					-- the forms git prints: as configured; without the user part (git@host:path prints host:path,
					-- ssh://git@host/path prints ssh://host/path); a file address as its bare path; each also without a
					-- trailing slash and without .git
					local variants = { url }
					local scheme, rest = string.match(url, "^([%a][%w+.-]*://)(.*)$")
					if scheme and rest then
						local noUser = string.match(rest, "^[^/@]*@(.*)$")
						if noUser then
							table.insert(variants, scheme .. noUser)
						end
						if string.lower(scheme) == "file://" then
							table.insert(variants, rest)
						end
					else
						-- scp form: [user@]host:path, which git may also print as ssh://host/path
						local host, path = string.match(url, "^[^/@:]*@?([^/@:]+):(.*)$")
						if host and path then
							table.insert(variants, host .. ":" .. path)
							table.insert(variants, "ssh://" .. host .. "/" .. string.gsub(path, "^/+", ""))
						end
					end
					for _, v in variants do
						table.insert(forms, v)
						table.insert(forms, (string.gsub(v, "/+$", "")))
						table.insert(forms, (string.gsub(string.gsub(v, "/+$", ""), "%.git$", "")))
					end
				end
			end
		end
	end
	table.sort(forms, function(a: string, b: string): boolean
		return #a > #b
	end)
	for _, f in forms do
		text = replacePlain(text, f, "<the tracker's address>")
	end
	return text
end

-- git's words for a remote's failure, for a person: redacted (publish.redact), and when zn has no terminal to hand
-- the engine (ZN_NO_TERMINAL, f0428 round 6: git's prompts off, ssh's askpass a program that fails) words of a
-- refused login get what to do, as zn's own git says it (host.LoginHint).
function publish.remoteWords(cwd: string, text: string): string
	text = publish.redact(cwd, text)
	if process.env.ZN_FRONT_DOOR ~= "1" or process.env.ZN_NO_TERMINAL ~= "1" then
		return text
	end
	local lower = string.lower(text)
	for _, w in
		{
			"permission denied",
			"host key verification failed",
			"terminal prompts disabled",
			"could not read username",
			"could not read password",
			"authentication failed",
			"passphrase",
			"askpass",
		}
	do
		if string.find(lower, w, 1, true) then
			return text
				.. " (if the tracker's remote needs a login, it could not be asked for here (zn has no terminal): run the command"
				.. " from a terminal, or load the key into an ssh agent (ssh-add), or use a stored credential (a git credential helper))"
		end
	end
	return text
end

function publish.commit(
	cwd: string,
	build: Build,
	message: string | () -> string,
	tries: number?,
	options: Options?
): Result
	local max = tries or 5
	local last = ""
	local subject: string? = nil
	for attempt = 1, max do
		-- main by its full name: a tag named main upstream would otherwise be fetched in its place (f0428)
		local fetched = git(cwd, { "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main" })
		if not fetched.ok then
			-- a lock held by a sibling worktree: back off, retry. In a host's tracker (f0428) git's words are kept with the
			-- remote's address replaced (publish.redact)
			last = "fetch failed: " .. publish.remoteWords(cwd, trim(fetched.stderr))
			task.wait(0.15 * attempt)
			continue
		end
		-- every later step names this sha, never `origin/main`: sibling worktrees share that ref
		local rev = git(cwd, { "rev-parse", "--verify", "origin/main^{commit}" })
		local base = trim(rev.stdout)
		if not rev.ok or not string.match(base, "^%x+$") then
			return fail("cannot resolve origin/main: " .. trim(rev.stderr))
		end
		local function read(p: string): string?
			local r = git(cwd, { "show", `{base}:{p}` })
			return if r.ok then r.stdout else nil
		end
		-- the roots this publish may write under come from origin/main alone: a branch that edits its own registry
		-- can't widen them (lesson zz-arch/guards-trust-only-origin). An origin/main without the registry (before
		-- c0114 lands) or with one that does not parse publishes nothing: the main checkout's engine, which predates the
		-- registry, publishes until then.
		local regText = read(projects.FILE)
		if not regText then
			return fail(
				`origin/main has no {projects.FILE} (c0114 has not landed): publish from the main checkout until it does`
			)
		end
		local reg, regErr = projects.parse(regText)
		if not reg then
			return fail(`origin/main's {regErr}`)
		end
		local roots = projects.roots(reg)
		local hasNew = read(ids.FILE) ~= nil
		local oldFile: string? = nil
		local oldText: string? = nil
		if not hasNew then
			for _, legacy in ids.LEGACY_COUNTERS do
				local txt = read(legacy)
				if txt and ids.parse(txt) ~= nil then
					oldFile, oldText = legacy, txt
					break
				end
			end
		end
		local counter, migrate = publish.counterOf(hasNew, oldText)
		-- while it moves the counter, this publish reads the old counters as .trackers/next
		local buildRead = read
		if migrate then
			buildRead = function(p: string): string?
				return if p == ids.FILE then oldText else read(p)
			end
		end
		local listArgs = { "ls-tree", "-r", "-z", "--full-tree", base, "--" }
		for _, r in roots do
			table.insert(listArgs, r .. "/")
		end
		table.insert(listArgs, counter)
		local listing = git(cwd, listArgs)
		if not listing.ok then
			return fail("cannot list origin/main: " .. trim(listing.stderr))
		end
		local paths: { string } = {}
		local onOrigin: { [string]: string } = {} -- every file under the roots (and the counter) -> its mode
		for _, rec in string.split(listing.stdout, "\0") do
			local mode, p = string.match(rec, "^(%d+) %a+ %x+\t(.+)$")
			if mode and p then
				onOrigin[p] = mode
				local _, _, root = publish.itemPath(p)
				if publish.allowed(p, roots, counter) or (root and table.find(roots, root)) then
					table.insert(paths, p)
				end
			end
		end
		local out = build(paths, buildRead, roots, counter, base)
		if type(out) == "string" then
			return fail(out)
		end
		local moved, why = validateMoves(
			out,
			onOrigin,
			read,
			roots,
			counter,
			options ~= nil and options.lightClaim == true,
			if options then options.raise else nil
		)
		if why then
			return fail(why)
		end
		-- f0465: validate rework.md appends first so companion <id>.md edits (idea/design) can check reworkStageByDir
		local reworkStageByDir: { [string]: string } = {}
		local rwSuffix = "/" .. sendback.FILE
		for _, c in out do
			if c.from or string.sub(c.path, -#rwSuffix) ~= rwSuffix then
				continue
			end
			if not publish.allowed(c.path, roots, counter) then
				return fail(`{c.path} is not a tracker item file under a project root of origin/main`)
			end
			for _, dir in moved do
				if string.sub(c.path, 1, #dir + 1) == dir .. "/" then
					return fail(`{c.path} is inside {dir}, which this publish moves away`)
				end
			end
			if string.find(c.content, "\r", 1, true) then
				return fail(`{c.path}: carriage returns are not allowed in a published change`)
			end
			if string.find(c.path, "/done/", 1, true) then
				return fail(`{c.path}: a done issue is never reworked`)
			end
			local rid, rrel = publish.itemPath(c.path)
			if not rid or not rrel or not isIssue(rid) or rrel ~= sendback.FILE then
				return fail(`{c.path}: rework.md belongs only in an issue folder`)
			end
			local dir = itemDir(c.path, rrel)
			local docPath = `{dir}/{rid}.md`
			local docExisting = buildRead(docPath)
			if not docExisting then
				return fail(`{c.path}: no {rid}.md beside it on origin/main`)
			end
			if closing.closedDoc(docExisting) then
				return fail(`{c.path}: {rid} is closed on origin/main: a closed issue is never reworked`)
			end
			local stage, rwErr = sendback.appendOnly(buildRead(c.path), c.content)
			if not stage then
				return fail(`{c.path}: {rwErr}`)
			end
			local isActive = string.find(c.path, "/active/", 1, true) ~= nil
			if (stage == "idea" or stage == "design") and isActive then
				return fail(`{c.path}: {stage} rework is refused for an active issue (stop its raft first)`)
			end
			if stage == "code" and not isActive then
				return fail(`{c.path}: code rework is refused for a backlog issue`)
			end
			reworkStageByDir[dir] = stage
		end
		for _, c in out do
			if c.from then
				continue -- validated above, byte for byte against origin
			end
			if string.sub(c.path, -#rwSuffix) == rwSuffix then
				continue -- validated above
			end
			if not publish.allowed(c.path, roots, counter) then
				return fail(`{c.path} is not a tracker item file under a project root of origin/main`)
			end
			for _, dir in moved do
				if string.sub(c.path, 1, #dir + 1) == dir .. "/" then
					return fail(`{c.path} is inside {dir}, which this publish moves away`)
				end
			end
			local existing = buildRead(c.path)
			if existing and string.sub(c.path, -9) == "/check.sh" then
				return fail(`{c.path} already exists on origin/main: check.sh is never rewritten`)
			end
			if c.path == counter then
				-- the counter only goes up: a lower value would hand out numbers already given
				local new = ids.parse(c.content)
				local old = if existing then ids.parse(existing) else nil
				if not new then
					return fail(`{c.path}: not two counter lines (issue <n> <phrase>, raft <n> <phrase>)`)
				end
				if existing and not old then
					return fail(`{c.path} on origin/main does not parse; fix it by pull request`)
				end
				if old and (new.issue < old.issue or new.raft < old.raft) then
					return fail(`{c.path}: a published counter may only go up`)
				end
				continue
			end
			if string.find(c.content, "\r", 1, true) then
				return fail(`{c.path}: carriage returns are not allowed in a published change`)
			end
			if string.sub(c.path, -13) == "/questions.md" then
				local qid, qrel = publish.itemPath(c.path)
				if not qid or qrel ~= "questions.md" then
					return fail(`{c.path}: not an item's questions.md`)
				end
				if string.find(c.path, "/done/", 1, true) then
					return fail(`{c.path}: a done item's questions.md is never published`)
				end
				local qdir = itemDir(c.path, qrel)
				local docPath = `{qdir}/{qid}.md`
				local docExisting = buildRead(docPath)
				if not docExisting then
					return fail(`{c.path}: no {qid}.md beside it on origin/main`)
				end
				if closing.closedDoc(docExisting) then
					return fail(
						`{c.path}: {qid} is closed on origin/main: a closed item's questions.md is never published`
					)
				end
				local qWhy = publish.questionsEdit(existing, c.content)
				if qWhy then
					return fail(`{c.path}: {qWhy}`)
				end
				continue
			end
			if string.sub(c.path, -14) == "/provenance.md" then
				-- moves (c.from) already continued: a ready/stop carries the file byte for byte
				local pid = string.match(c.path, "/([fdcR]%d%d%d%d)/provenance%.md$")
				if not pid then
					return fail(`{c.path}: not an item's provenance.md`)
				end
				local doc = string.gsub(c.path, "/provenance%.md$", `/{pid}.md`)
				if not onOrigin[doc] then
					return fail(`{c.path}: no {pid}.md beside it on origin/main`)
				end
				if string.find(c.path, "/done/", 1, true) then
					return fail(
						`{c.path}: a done item's record is written in a pull request, never published`
					)
				end
				-- an active item takes `unblocked` rows only (a worker blocks while it holds a raft)
				local allowed = if string.find(c.path, "/active/", 1, true)
					then { "unblocked" }
					else provenance.PUBLISHED
				local reason = provenance.publishProblem(existing, c.content, pid, allowed)
				if reason then
					return fail(`{c.path}: {reason}`)
				end
				continue
			end
			if string.sub(c.path, -12) == "/approval.md" then
				-- an approval is not a status document. ready and work next read it from origin/main, so
				-- `./zn approve --publish` may add it or replace it. The caller checks the contract.
				local approved = string.match(c.path, "/([fdc]%d%d%d%d)/approval%.md$")
				local beside = if approved
					then string.gsub(c.path, "/approval%.md$", `/{approved}.md`)
					else ""
				if not approved or not onOrigin[beside] then
					return fail(`{c.path}: no issue document beside it on origin/main`)
				end
				continue
			end
			if string.sub(c.path, -9) == "/spend.md" then
				-- moves (c.from) already continued: a ready/stop carries the file byte for byte
				local id = string.match(c.path, "/([fdc]%d%d%d%d)/spend%.md$")
				if not id or string.find(c.path, "/active/", 1, true) then
					return fail(`{c.path}: an active item's spend.md is recorded on its raft branch`)
				end
				local doc = string.gsub(c.path, "/spend%.md$", `/{id}.md`)
				if not onOrigin[doc] then
					return fail(`{c.path}: no {id}.md beside it on origin/main`)
				end
				local reason = ledger.appendOnly(existing, c.content, id)
				if reason then
					return fail(`{c.path}: {reason}`)
				end
				continue
			end
			if existing then
				local pid, prel = publish.itemPath(c.path)
				local dir = if pid and prel then itemDir(c.path, prel) else ""
				local rwStage = reworkStageByDir[dir]
				if pid and prel == `{pid}.md` and (rwStage == "idea" or rwStage == "design") then
					local docWhy = sendback.docGuard(existing, c.content)
					if docWhy then
						return fail(`{c.path}: {docWhy}`)
					end
				else
					-- c0278: a closed document is never published again, a status-only edit included
					local editWhy = publish.existingEdit(pid or c.path, existing, c.content)
					if editWhy then
						return fail(`{c.path}: {editWhy}`)
					end
				end
			end
		end
		if migrate then
			-- the counter moves with this publish: .trackers/next holds the legacy counter's values (or the raise the
			-- build made of them), and that legacy counter becomes the tombstone, in this one commit and lease push
			local raised = false
			for _, c in out do
				raised = raised or c.path == ids.FILE
			end
			if not raised then
				table.insert(out, { path = ids.FILE, content = oldText :: string })
			end
			table.insert(out, { path = oldFile or ids.OLD_FILE, content = ids.TOMBSTONE })
		end
		if #out == 0 then
			return { ok = true }
		end
		-- The new tree is built with mktree, from the base tree down each changed path: no index at all, neither
		-- the caller's nor a private one, so nothing here names git's index variable (R0210's guards ban it).
		local function step(args: { string }, stdin: string?): (string?, string?)
			local r = git(cwd, args, nil, stdin)
			if not r.ok then
				return nil, trim(r.stderr .. r.stdout)
			end
			return r.stdout
		end
		local rootNode: Node = { children = {} }
		local err = ""
		local sha: string? = nil
		repeat
			local bad = false
			for _, c in out do
				local blob, be = step({ "hash-object", "-w", "--stdin" }, c.content)
				blob = if blob then trim(blob) else nil
				if not blob or not string.match(blob, "^%x+$") then
					err, bad = be or "hash-object failed", true
					break
				end
				local node = rootNode
				local parts = string.split(c.path, "/")
				for i = 1, #parts - 1 do
					local child = node.children[parts[i]] or { children = {} }
					node.children[parts[i]] = child
					node = child
				end
				node.children[parts[#parts]] = { blob = blob, mode = c.mode or "100644", children = {} }
				if c.from then
					local fromNode = rootNode
					local fromParts = string.split(c.from, "/")
					for i = 1, #fromParts - 1 do
						local child = fromNode.children[fromParts[i]] or { children = {} }
						fromNode.children[fromParts[i]] = child
						fromNode = child
					end
					fromNode.children[fromParts[#fromParts]] = { remove = true, children = {} }
				end
			end
			if bad then
				break
			end
			local rt = git(cwd, { "rev-parse", "--verify", base .. "^{tree}" })
			local baseTree = trim(rt.stdout)
			if not rt.ok or not string.match(baseTree, "^%x+$") then
				err = "cannot resolve origin/main's tree: " .. trim(rt.stderr)
				break
			end
			local tree, te = makeTree(step, baseTree, rootNode, "")
			if not tree then
				err = te or "mktree failed"
				break
			end
			-- the new tree differs from the base in the change's paths only: anything else is a bug that would
			-- delete or rewrite files on main
			local diff, de = step({ "diff-tree", "-r", "--no-renames", "-z", "--name-only", baseTree, tree })
			if not diff then
				err = de or "diff-tree failed"
				break
			end
			local wanted: { [string]: boolean } = {}
			for _, c in out do
				wanted[c.path] = true
				if c.from then
					wanted[c.from] = true
				end
			end
			for _, p in string.split(diff, "\0") do
				if p ~= "" and not wanted[p] then
					err, bad = `the new tree would also change {p}, which is not in the change`, true
					break
				end
			end
			if bad then
				break
			end
			if tree == baseTree then
				sha = ""
				break
			end
			local text = if type(message) == "function" then message() else message
			subject = string.match(text, "^[^\n]*")
			local made = git(cwd, { "commit-tree", tree, "-p", base, "-m", text })
			local candidate = trim(made.stdout)
			if
				not made.ok
				or not (string.match(candidate, "^%x+$") and (#candidate == 40 or #candidate == 64))
			then
				err = "commit-tree failed: " .. trim(made.stderr)
				break
			end
			sha = candidate
		until true
		if sha == nil then
			return fail(err)
		end
		if sha == "" then
			return { ok = true } -- the change was already there
		end
		local pushed
		if process.env.ZN_PUBLISH_BROKER and process.env.ZN_PUBLISH_BROKER ~= "" then
			-- inside a dispatched step the agent's credential can't push to main: the dispatcher pushes it (c0117)
			local ok, said = broker.request(
				process.env.ZN_PUBLISH_BROKER :: string,
				process.env.ZN_PUBLISH_TOKEN or "",
				sha,
				base
			)
			pushed = { ok = ok, code = if ok then 0 else 1, stdout = "", stderr = said }
		else
			pushed = git(cwd, {
				"push",
				"-q",
				`--force-with-lease=refs/heads/main:{base}`,
				"origin",
				`{sha}:refs/heads/main`,
			})
		end
		if pushed.ok then
			return { ok = true, sha = sha, subject = subject }
		end
		last = publish.remoteWords(cwd, trim(pushed.stderr))
		task.wait(0.05 * attempt)
	end
	return fail(`push rejected after {max} tries: {last}`)
end

return publish
