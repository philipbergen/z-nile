--!strict
-- Reads git and the tracker into the facts work.luau decides on. The decision is not made here.
--
-- One `ls-tree` of origin/main, one `cat-file --batch` of the files that decision needs, and one
-- `git log` for every ready commit. Done rafts are not read unless one is named. Layer tips are
-- read only for active rafts (the status line and the layer action). A cold `work next` used to
-- take minutes because it built a fact for every raft, done ones included, and each of those ran
-- `git for-each-ref`, `git show` per file and `git log --grep` over all of main. `work status`
-- is that same function, so a later call only looked faster once the page cache was warm.
local approval = require("./approval")
local contract = require("./contract")
local easy = require("./easy")
local fs = require("@lune/fs")
local gateLib = require("./gate")
local guesses = require("./guesses")
local idea = require("./idea")
local layergit = require("./layergit")
local lightgit = require("./lightgit")
local lightready = require("./lightready")
local models = require("./models")
local process = require("@lune/process")
local projects = require("./projects")
local raftplan = require("./raftplan")
local readycheck = require("./readycheck")
local readyfacts = require("./readyfacts")
local restackplan = require("./restackplan")
local rounds = require("./rounds")
local sendback = require("./sendback")
local sessionread = require("./sessionread")
local sh = require("../lib/sh")
local stack = require("./stack")
local stageproof = require("./stageproof")
local statusLib = require("./status")
local store = require("./store")
local work = require("./work")

local workread = {}

local function trim(s: string): string
	return (string.gsub(s, "%s+$", ""))
end

local function rootOfDir(dir: string): string
	return string.match(dir, "^(%.trackers/[^/]+)/")
		or string.match(dir, "^([^/]+/%.tracker)/")
		or (if string.sub(dir, 1, 8) == "tracker/" then "tracker" else "")
end

local function section(text: string, heading: string): string
	local hay = "\n" .. text
	local mark = "\n## " .. heading
	local s = string.find(hay, mark, 1, true)
	if not s then
		return ""
	end
	local body = s + #mark
	local nxt = string.find(hay, "\n## ", body, true)
	local chunk = if nxt then string.sub(hay, body, nxt - 1) else string.sub(hay, body)
	return (string.gsub(chunk, "^%s*(.-)%s*$", "%1"))
end

local function frontText(text: string): { [string]: string }
	local block = string.match(text, "^%-%-%-\n(.-)\n%-%-%-")
	local out: { [string]: string } = {}
	if block then
		for line in string.gmatch(block, "[^\n]+") do
			local k, v = string.match(line, "^([%w_]+):%s*(.-)%s*$")
			if k and v then
				out[k] = v
			end
		end
	end
	return out
end

-- state, directory, id, from a document path on origin/main. Retired rafts are not a place a worker reads.
local function slot(path: string): (string?, string?, string?)
	local root, id, file = string.match(path, "^(.*)/rafts/active/(R%d%d%d%d)/(R%d%d%d%d)%.md$")
	if root and id == file then
		return "active", `{root}/rafts/active/{id}`, id
	end
	root, id, file = string.match(path, "^(.*)/rafts/done/(R%d%d%d%d)/(R%d%d%d%d)%.md$")
	if root and id == file then
		return "done", `{root}/rafts/done/{id}`, id
	end
	root, id, file = string.match(path, "^(.*)/rafts/(R%d%d%d%d)/(R%d%d%d%d)%.md$")
	if root and id == file then
		return "backlog", `{root}/rafts/{id}`, id
	end
	root, id, file = string.match(path, "^(.*)/issues/active/([fdc]%d%d%d%d)/([fdc]%d%d%d%d)%.md$")
	if root and id == file then
		return "active", `{root}/issues/active/{id}`, id
	end
	root, id, file = string.match(path, "^(.*)/issues/done/([fdc]%d%d%d%d)/([fdc]%d%d%d%d)%.md$")
	if root and id == file then
		return "done", `{root}/issues/done/{id}`, id
	end
	root, id, file = string.match(path, "^(.*)/issues/([fdc]%d%d%d%d)/([fdc]%d%d%d%d)%.md$")
	if root and id == file then
		return "backlog", `{root}/issues/{id}`, id
	end
	return nil, nil, nil
end

type At = { path: string, state: string, dir: string }

local function sideFile(name: string): boolean
	return name == "questions.md"
		or name == "trace.md"
		or string.match(name, "^review%-%d+%.md$") ~= nil
		or string.match(name, "^final%-review%-%d+%.md$") ~= nil
		or string.match(name, "^refute%-%d+%.md$") ~= nil
		or string.match(name, "^final%-refute%-%d+%.md$") ~= nil
end

-- f0421: one kind of review as the worker's states: "none" (file round 1), "open" (answer the latest), "due" (file the
-- next round), "rule" (answered, settling, but what is refuted or open still needs its ruling), "malformed" (no review)
-- or `settled` (the review is settled), the latest round's number (nil when there is none) and a note: the reason of
-- a rule or malformed state, or what a review that settled at the maximum with serious findings asks for (F9).
local function reviewState(
	sides: { [string]: string },
	kind: string,
	doc: string,
	isBacklog: (string) -> boolean,
	max: number,
	settled: string
): (string, number?, string?)
	local latest = rounds.latest(sides, kind, doc, isBacklog)
	local step = rounds.next(latest, max)
	if step.kind == "settled" then
		local note: string? = nil
		if step.atMaximum and latest then
			note =
				`{latest.file} settled at the maximum (round {step.number} of {step.max}) with {step.atMaximum} serious findings answered: record it as a guess (./zn guess <issue> --step build) so the owner sees it at approval.`
		end
		return settled, step.number, note
	elseif step.kind == "answer" then
		return "open", step.number, nil
	elseif step.kind == "malformed" or step.kind == "rule" then
		return step.kind, step.number, step.reason
	elseif latest == nil then
		return "none", nil, nil
	end
	return "due", latest.number, nil
end

local catBatch = layergit.catBatch

type Tip = { name: string, sha: string, position: number, issue: string }

local function tipsFor(raftId: string, refs: { { sha: string, ref: string } }): { [number]: Tip }
	local byPos: { [number]: Tip } = {}
	local localAt: { [number]: boolean } = {}
	for _, row in refs do
		local layer = stack.parse(row.ref)
		if layer and layer.raft == raftId and row.sha ~= "" then
			local origin = string.sub(row.ref, 1, 7) == "origin/"
			if not byPos[layer.position] or (not origin and not localAt[layer.position]) then
				byPos[layer.position] = {
					name = layer.name,
					sha = row.sha,
					position = layer.position,
					issue = layer.issue,
				}
				if not origin then
					localAt[layer.position] = true
				end
			end
		end
	end
	return byPos
end

local function layerFacts(
	raftId: string,
	issues: { string },
	tips: { [number]: Tip },
	mainSha: string
): { work.LayerFact }
	local base = if tips[1] then layergit.mainFork(tips[1].sha, mainSha) else mainSha
	local out: { work.LayerFact } = {}
	for i, issue in issues do
		local tip = tips[i]
		if tip and tip.issue == issue and base ~= "" then
			local count = 0
			local counted = sh.run("git", { "rev-list", "--count", `{base}..{tip.sha}` })
			if counted.ok then
				count = tonumber(trim(counted.stdout)) or 0
			end
			local finished = false
			local ok, finish = pcall(layergit.layerFinishSha, {
				raft = raftId,
				position = i,
				issue = issue,
				name = tip.name,
			}, base, tip.sha)
			finished = ok and finish ~= nil
			-- f0465: a layer whose commits are only `tracker: start` and `tracker: approve` has zero implementation
			-- commits yet, so pre-code approval stays enforced until the first real code commit.
			local onlyStart = false
			if count > 0 and not finished then
				local logged = sh.run("git", { "log", "--format=%s", `{base}..{tip.sha}` })
				if logged.ok then
					local allMeta = true
					local any = false
					for line in string.gmatch(logged.stdout .. "\n", "([^\n]*)\n") do
						if line ~= "" then
							any = true
							if
								string.sub(line, 1, 14) ~= "tracker: start"
								and string.sub(line, 1, 16) ~= "tracker: approve"
							then
								allMeta = false
								break
							end
						end
					end
					onlyStart = any and allMeta
				end
			end
			table.insert(out, {
				position = i,
				issue = issue,
				name = tip.name,
				commits = count,
				onlyStart = onlyStart,
				finished = finished,
			})
			base = tip.sha
		end
	end
	return out
end

local function stacked(
	issues: { string },
	layers: { work.LayerFact },
	tips: { [number]: Tip },
	mainSha: string,
	onMain: boolean
): boolean
	if #layers < #issues or mainSha == "" then
		return false
	end
	local onto = if tips[1] then layergit.mainFork(tips[1].sha, mainSha) else mainSha
	for i, issue in issues do
		local tip = tips[i]
		if not tip or tip.issue ~= issue then
			return false
		end
		if not sh.run("git", { "merge-base", "--is-ancestor", onto, tip.sha }).ok then
			return false
		end
		onto = tip.sha
	end
	if not onMain then
		return true
	end
	for _, layer in layers do
		if not layer.finished then
			return true
		end
	end
	local top = tips[#issues]
	if not top then
		return false
	end
	return (layergit.canMergeCleanly(mainSha, top.sha))
end

-- d0434: a restack stopped on a conflict in the raft's worktree (`.worktree/<R>` of the main checkout), read from the
-- marker it leaves in that worktree's git directory. Nil when none.
local function restackStopped(id: string): { layer: string, files: { string }, red: boolean? }?
	local main = workread.mainCheckout()
	local wt = `{main}/.worktree/{id}`
	if main == "" or not fs.isDir(wt) then
		return nil
	end
	local dir = sh.run("git", { "-C", wt, "rev-parse", "--absolute-git-dir" })
	if not dir.ok then
		return nil
	end
	local marker = `{trim(dir.stdout)}/zn-restack.state`
	if not fs.isFile(marker) then
		return nil
	end
	local state = restackplan.parseState(fs.readFile(marker))
	if not state or state.raft ~= id then
		return nil
	end
	if not (fs.isDir(`{trim(dir.stdout)}/rebase-merge`) or fs.isDir(`{trim(dir.stdout)}/rebase-apply`)) then
		-- no rebase: a restack that stopped on a red check.sh leaves the layer's restacked tip for the worker to fix;
		-- it is still the open stop while the branch is at that tip
		if state.red == "" then
			return nil
		end
		local tip = sh.run("git", { "-C", wt, "rev-parse", "--verify", "--quiet", `refs/heads/{state.red}` })
		if tip.ok and trim(tip.stdout) == state.redSha then
			return { layer = state.red, files = {}, red = true }
		end
		return nil
	end
	local unmerged = sh.run("git", { "-C", wt, "diff", "--name-only", "--diff-filter=U" })
	local layer = state.conflict
	if layer == "" then -- a marker written before the stop was recorded: the branch git is rebasing
		local head = `{trim(dir.stdout)}/rebase-merge/head-name`
		layer = if fs.isFile(head) then (string.gsub(trim(fs.readFile(head)), "^refs/heads/", "")) else ""
	end
	return { layer = layer, files = restackplan.lines(if unmerged.ok then unmerged.stdout else "") }
end

type Holder = { who: string, when: string, lands: boolean, on: string? }

-- The newest ready commit of each raft: who holds it, since when, and its trailers (f0399: `Lands: approved`,
-- `On: <R>`), from the one log.
local function holdersOf(): { [string]: Holder }
	local out: { [string]: Holder } = {}
	local r = sh.run("git", {
		"log",
		"origin/main",
		"--format=%x1e%s%x09%an <%ae>%x09%cI%x0a%b",
		"--grep=^tracker: ready",
	})
	if not r.ok then
		return out
	end
	for record in string.gmatch(r.stdout, "\30([^\30]*)") do
		local line = string.match(record, "^([^\n]*)") or ""
		local subject, who, when = string.match(line, "^(.-)\t(.-)\t(.+)$")
		local id = if subject then string.match(subject, "^tracker: ready (R%d%d%d%d)") else nil
		if id and who and when and not out[id] then
			local body = "\n" .. record .. "\n"
			out[id] = {
				who = who,
				when = when,
				lands = string.find(body, "\nLands: approved\n", 1, true) ~= nil,
				on = string.match(body, "\nOn: (R%d%d%d%d)\n"),
			}
		end
	end
	return out
end

local function build(
	id: string,
	at: At,
	text: string,
	byId: { [string]: At },
	docs: { [string]: string },
	sides: { [string]: string },
	holder: Holder?,
	tips: { [number]: Tip },
	mainSha: string,
	limits: rounds.Limits,
	limitsProblem: string?
): work.RaftFact
	local front = frontText(text)
	local listed = store.idList(front.issues)
	local specs: { stack.Member } = {}
	local memberFront: { [string]: { [string]: string } } = {}
	local memberDoc: { [string]: string } = {}
	for _, mid in listed do
		local found = byId[mid]
		local raw = if found then docs[found.path] else nil
		if (not raw or raw == "") and found and fs.isFile(found.path) then
			raw = fs.readFile(found.path)
		end
		local mf: { [string]: string } = if raw and raw ~= "" then frontText(raw) else {}
		memberFront[mid] = mf
		memberDoc[mid] = raw or ""
		table.insert(specs, { id = mid, dependsOn = store.idList(mf.depends_on) })
	end
	local ordered = stack.order(id, section(text, "Order & dependencies"), specs)
	local issues: { string } = if ordered and #ordered > 0 then ordered else listed
	local memberIds: { [string]: boolean } = {}
	for _, mid in issues do
		memberIds[mid] = true
	end
	local ready = front.design == "ready"
	local deps = true
	local outside: { string } = {}
	for _, mid in issues do
		local mf: { [string]: string } = memberFront[mid] or {}
		if mf.design ~= "ready" then
			ready = false
		end
		for _, dep in store.idList(mf.depends_on) do
			if not memberIds[dep] then
				if not table.find(outside, dep) then
					table.insert(outside, dep)
				end
				local depAt = byId[dep]
				if not depAt or depAt.state ~= "done" then
					deps = false
				end
			end
		end
	end
	local layers: { work.LayerFact } = if at.state == "active"
		then layerFacts(id, issues, tips, mainSha)
		else {}
	-- f0421: the raft's level is its members' highest; a bad risk: or a bad [rounds] stops the review stage
	local levels: { rounds.Level } = {}
	local roundsProblem = limitsProblem
	for _, mid in issues do
		local mf: { [string]: string } = memberFront[mid] or {}
		local lvl, problem = rounds.level(mf.risk)
		if lvl then
			table.insert(levels, lvl)
		elseif roundsProblem == nil then
			roundsProblem = `{mid}: {problem}`
		end
	end
	local level = rounds.highest(levels)
	local codeMax = rounds.max(limits, "code", level)
	-- f0420 step 3: the light path, judged by the one reader (lightgit.reason) that `done` and the dispatcher use too.
	-- Only a raft whose document says `light: true` is ever light; the diff is read only for an active single raft.
	local single = front.single == "true"
	local marked = lightgit.marked({ text, sides[`{id}.md`] })
	local lightWhy: string? = nil
	if not marked then
		lightWhy = "its raft document does not say light: true"
	elseif at.state ~= "active" then
		lightWhy = "it is not active"
	else
		local members: { { id: string, path: string, originDoc: string? } } = {}
		for _, mid in issues do
			local found = byId[mid]
			table.insert(members, {
				id = mid,
				path = if found then found.path else "",
				originDoc = if (memberDoc[mid] or "") ~= "" then memberDoc[mid] else nil,
			})
		end
		lightWhy = lightgit.reason({
			single = single,
			members = members,
			base = mainSha,
			tip = if #issues > 0 and tips[#issues] then tips[#issues].sha else nil,
			finals = easy.reviewTexts(sides),
		})
	end
	-- c0458: every raft's final reviews may raise its tickets (Level: <ticket> <level>, a bare line for a raft of one),
	-- judged by the one reader (easy.raisedBy) on the maps `stop` and `done` build too (light.levelsOf)
	local docsOf: { { id: string, doc: string } } = {}
	for _, mid in issues do
		table.insert(docsOf, { id = mid, doc = memberDoc[mid] or "" })
	end
	local memberLevels, noted = lightgit.levelsOf(docsOf)
	local raisedBy, levelProblem = easy.raisedBy(easy.reviewTexts(sides), memberLevels, noted)
	local raisedTo: { [string]: string }? = if next(raisedBy) ~= nil then raisedBy else nil
	local isBacklog = function(issueId: string): boolean
		local m = byId[issueId]
		return m ~= nil and m.state == "backlog" and store.isIssueId(issueId)
	end
	local raftDoc = sides[`{id}.md`] or text
	local final, finalRound, finalNote = reviewState(sides, "final", raftDoc, isBacklog, codeMax, "approved")
	local trace = sides["trace.md"] ~= nil
	return {
		id = id,
		title = front.title or id,
		where = at.state,
		status = statusLib.effective(front, at.state),
		designReady = ready,
		depsMet = deps,
		questions = sides["questions.md"] ~= nil,
		issues = issues,
		layers = layers,
		holder = if holder then holder.who else "",
		since = if holder then holder.when else "",
		stacked = if at.state == "active"
			then stacked(
				issues,
				layers,
				tips,
				mainSha,
				holder == nil
					or holder.on == nil
					or (byId[holder.on] ~= nil and byId[holder.on].state == "done")
			)
			else false,
		restackStopped = if at.state == "active" then restackStopped(id) else nil,
		finalReview = final,
		trace = trace,
		traceOk = trace and final == "approved",
		root = rootOfDir(at.dir),
		lands = if holder then holder.lands else false,
		on = if holder then holder.on else nil,
		onLanded = if holder and holder.on
			then byId[holder.on] ~= nil and byId[holder.on].state == "done"
			else nil,
		outside = outside,
		finalNote = finalNote,
		codeMax = codeMax,
		finalRound = finalRound,
		finalMax = codeMax,
		roundsProblem = roundsProblem,
		level = level,
		light = marked and lightWhy == nil,
		lightWhy = if marked then lightWhy else nil, -- c0458: why a raft readied as light is not light now
		raised = raisedTo,
		levelProblem = levelProblem,
	}
end

function workread.author(): string
	local named = sh.run("git", { "config", "--get", "user.name" })
	local mailed = sh.run("git", { "config", "--get", "user.email" })
	local name = if named.ok then trim(named.stdout) else ""
	local email = if mailed.ok then trim(mailed.stdout) else ""
	if name == "" or email == "" then
		return ""
	end
	return `{name} <{email}>`
end

local function filesUnder(
	dir: string,
	under: { [string]: { string } },
	docs: { [string]: string },
	id: string,
	take: (string, string) -> boolean
): { [string]: string }
	local out: { [string]: string } = {}
	local listed = under[dir]
	if not listed then
		return out
	end
	for _, path in listed do
		local rel = string.sub(path, #dir + 2)
		local body = docs[path]
		if body and body ~= "" and take(rel, id) then
			out[rel] = body
		end
	end
	return out
end

local function blockFor(
	id: string,
	at: At,
	text: string,
	byId: { [string]: At },
	docs: { [string]: string },
	under: { [string]: { string } },
	promoted: { [string]: { [string]: string } },
	onMembers: { string }?
): string
	local front = frontText(text)
	local status = statusLib.effective(front, at.state)
	if at.state ~= "backlog" or status ~= "prepared" then
		local why = readycheck.reason({
			id = id,
			where = at.state,
			status = status,
			dir = at.dir,
			design = front.design or "",
			doc = text,
			grouped = front.grouped,
			questions = docs[`{at.dir}/questions.md`] ~= nil,
			listed = {},
			members = {},
			files = {},
			loaded = false,
		})
		return why or ""
	end
	local listed = store.idList(front.issues)
	local members: { readycheck.Member } = {}
	local isMember: { [string]: boolean } = {}
	for mid, mat in byId do
		if store.isIssueId(mid) then
			local raw = docs[mat.path]
			if raw and raw ~= "" and frontText(raw).raft == id then
				isMember[mid] = true
			end
		end
	end
	for mid in isMember do
		local mat = byId[mid]
		local raw = if mat then docs[mat.path] else nil
		local mf: { [string]: string } = if raw and raw ~= "" then frontText(raw) else {}
		local folder = if mat
			then filesUnder(mat.dir, under, docs, mid, function(rel: string, issue: string): boolean
				return raftplan.isDesignFile(rel, issue)
					or rel == "approval.md"
					or rel == "guesses.md"
					or rel == "rework.md"
					or rel == "idea-review-001.md"
			end)
			else {}
		local matPromoted = if mat then promoted[mat.dir] or {} else {}
		local specs = readycheck.specs(folder, matPromoted)
		table.insert(members, {
			id = mid,
			design = mf.design or "",
			doc = raw or "",
			deps = readycheck.deps(mf.depends_on, function(dep: string): string
				if isMember[dep] then
					return "member"
				end
				local depAt = byId[dep]
				return if depAt then depAt.state else "missing"
			end),
			files = folder,
			specs = specs,
			approval = folder["approval.md"],
			approvalFile = if mat then `{mat.dir}/approval.md` else `{mid}/approval.md`,
			ideaUnrecaptured = readyfacts.ideaUnrecaptured(
				mid,
				raw or "",
				folder,
				matPromoted,
				"origin/main"
			),
		})
	end
	local raftFiles = filesUnder(at.dir, under, docs, id, function(rel: string, _issue: string): boolean
		return rel == "check.sh"
			or string.match(rel, "^design%-review%-%d+%.md$") ~= nil
			or string.match(rel, "^design%-refute%-%d+%.md$") ~= nil
	end)
	-- d0298: the record first, as `./zn ready` judges it, on origin/main's tracked files (not the working tree): a member
	-- redesigned since z-raft grouped it is named for what z-raft must redo, ahead of its stale approval, and
	-- work.fixable then treats the raft as it treats any record refusal.
	local recordWhy = readycheck.record(id, front.grouped, members, raftFiles)
	if recordWhy then
		return recordWhy
	end
	local why = readycheck.reason({
		id = id,
		where = at.state,
		status = status,
		dir = at.dir,
		design = front.design or "",
		doc = text,
		grouped = front.grouped,
		questions = docs[`{at.dir}/questions.md`] ~= nil,
		listed = listed,
		members = members,
		files = raftFiles,
		loaded = true,
		light = front.light == "true",
		onMembers = onMembers,
	})
	return why or ""
end

local function readActiveMemberAt(
	ref: string,
	root: string,
	mid: string,
	reg: projects.Registry
): ({ [string]: string }, { [string]: string })
	local dir = `{root}/issues/active/{mid}`
	local dest = projects.promotedDir(reg, root, mid)
	local listed = sh.run("git", { "ls-tree", "-r", "--name-only", ref, "--", dir, dest })
	local paths: { string } = {}
	if listed.ok then
		for path in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
			if path ~= "" then
				table.insert(paths, path)
			end
		end
	end
	local specs: { string } = {}
	for _, path in paths do
		table.insert(specs, `{ref}:{path}`)
	end
	local blobs = catBatch(specs)
	local folder: { [string]: string } = {}
	local promoted: { [string]: string } = {}
	for i, path in paths do
		if string.sub(path, 1, #dir + 1) == dir .. "/" then
			folder[string.sub(path, #dir + 2)] = blobs[i] or ""
		elseif string.match(path, "%.spec%.luau$") then
			promoted[string.sub(path, #dest + 2)] = blobs[i] or ""
		end
	end
	return folder, promoted
end

local function highestTip(tips: { [number]: Tip }): Tip?
	local top: Tip? = nil
	for _, tip in tips do
		if not top or tip.position > (top :: Tip).position then
			top = tip
		end
	end
	return top
end

-- f0465: pre-code approval and open code rework facts for an active raft.
local function activePreAndRework(
	fact: work.RaftFact,
	tips: { [number]: Tip },
	reg: projects.Registry,
	byId: { [string]: At },
	docs: { [string]: string }
): ({ [string]: string }?, { [string]: { summary: string, layer: string } }?)
	local top = highestTip(tips)
	local readRef = if top then (top :: Tip).sha else "origin/main"
	local layerByPos: { [number]: work.LayerFact } = {}
	for _, layer in fact.layers do
		layerByPos[layer.position] = layer
	end
	local preCode: { [string]: string } = {}
	local codeRework: { [string]: { summary: string, layer: string } } = {}
	local tipOverrides: { [number]: string } = {}
	for pos, tip in tips do
		tipOverrides[pos] = tip.sha
	end
	for i, mid in fact.issues do
		local layer = layerByPos[i]
		local mat = byId[mid]
		local originDoc = if mat then docs[mat.path] or "" else ""
		local mf = frontText(originDoc)
		local rwText = if mat then docs[`{mat.dir}/rework.md`] else nil
		if rwText == "" then
			rwText = nil
		end
		if not layer or (not layer.finished and (layer.onlyStart or layer.commits == 0)) then
			local level = rounds.level(mf.risk)
			if level ~= "easy" then
				local folder, promoted = readActiveMemberAt(readRef, fact.root, mid, reg)
				local parts, err = contract.build(
					folder[`{mid}.md`] or "",
					folder["check.sh"] or "",
					readycheck.specs(folder, promoted),
					folder["guesses.md"]
				)
				local why: string? = if not parts then err else approval.shortOf(parts, folder["approval.md"])
				if rwText then
					local entries, perr = sendback.parse(rwText)
					if not entries then
						why = `{sendback.FILE} does not parse: {perr}`
					elseif not why and parts then
						local st = sendback.state(
							entries,
							mf.design == "ready",
							contract.hash(parts),
							"backlog",
							nil,
							sendback.lastApprovalWhen(folder["approval.md"])
						)
						if st.since ~= nil then
							why = `reworked since approval (W{st.since})`
						end
					end
				end
				if why then
					preCode[mid] = why
				end
			end
		elseif layer.finished and rwText then
			local entries = sendback.parse(rwText)
			if entries then
				local finishPid = layergit.finishPatchId(fact.id, mid, tipOverrides)
				local appText: string? = nil
				if top then
					local got = sh.run("git", {
						"show",
						`{(top :: Tip).sha}:{fact.root}/issues/active/{mid}/approval.md`,
					})
					if got.ok then
						appText = got.stdout
					end
				end
				local st = sendback.state(
					entries,
					true,
					"",
					"finished",
					finishPid,
					sendback.lastApprovalWhen(appText)
				)
				if st.open then
					codeRework[mid] = {
						summary = sendback.formatOpenList(st.openEntries),
						layer = layer.name,
					}
				end
			end
		end
	end
	return if next(preCode) ~= nil then preCode else nil, if next(codeRework) ~= nil then codeRework else nil
end

-- f0399, f0465: "<id> (<why>)" for each member whose approval does not hold or was reworked since approval
-- in the top layer's tree.
-- f0512: whether the published top layer carries a matching staged.md proof for the raft's non-approval tree & origin/main
local function stagedOf(fact: work.RaftFact, raftDir: string, tips: { [number]: Tip }): boolean
	local topTip = highestTip(tips)
	local topName = if topTip
		then topTip.name
		elseif #fact.layers > 0 then fact.layers[#fact.layers].name
		else nil
	if not topName then
		return false
	end
	local hasOriginRemote = sh.run("git", { "remote", "get-url", "origin" }).ok
	local pubRef = if hasOriginRemote then `refs/remotes/origin/{topName}` else `refs/heads/{topName}`
	local pubShaRes = sh.run("git", { "rev-parse", "-q", "--verify", pubRef })
	if not pubShaRes.ok then
		return false
	end
	local pubSha = trim(pubShaRes.stdout)
	local shown = sh.run("git", { "show", `{pubSha}:{raftDir}/{stageproof.FILE}` })
	if not shown.ok then
		return false
	end
	local proof = stageproof.parse(shown.stdout)
	if not proof then
		return false
	end
	local listed = sh.run("git", { "ls-tree", "-r", "-z", "--full-tree", pubSha })
	if not listed.ok then
		return false
	end
	local memberDirs = layergit.stagedMemberDirs(pubSha, listed.stdout, fact.root, fact.id)
	local treeHash = stageproof.nonApprovalTreeHash(listed.stdout, raftDir, memberDirs)
	local mainRef = if hasOriginRemote then "refs/remotes/origin/main" else "refs/heads/main"
	local mainRes = sh.run("git", { "rev-parse", "-q", "--verify", mainRef })
	local mainSha = if mainRes.ok then trim(mainRes.stdout) else nil
	local requiredGate: stageproof.GateMode = gateLib.doneGate(process.env) :: any
	return stageproof.matches(proof, fact.id, treeHash, mainSha, requiredGate)
end

local function unapprovedOf(
	fact: work.RaftFact,
	tips: { [number]: Tip },
	reg: projects.Registry,
	byId: { [string]: At },
	docs: { [string]: string }
): { string }
	local top = highestTip(tips)
	local out: { string } = {}
	if not top then
		return out
	end
	local sha = (top :: Tip).sha
	local tipOverrides: { [number]: string } = {}
	for pos, tip in tips do
		tipOverrides[pos] = tip.sha
	end
	for _, mid in fact.issues do
		local mat = byId[mid]
		local rwText = if mat then docs[`{mat.dir}/rework.md`] else nil
		if rwText == "" then
			rwText = nil
		end
		if not fact.lands and not rwText then
			continue
		end
		local folder, promoted = readActiveMemberAt(sha, fact.root, mid, reg)
		local why: string? = nil
		local parts, err = contract.build(
			folder[`{mid}.md`] or "",
			folder["check.sh"] or "",
			readycheck.specs(folder, promoted),
			folder["guesses.md"]
		)
		if fact.lands then
			if not parts then
				why = err
			else
				why = approval.shortOf(parts, folder["approval.md"])
			end
		elseif folder["approval.md"] and parts then
			why = approval.shortOf(parts, folder["approval.md"])
		end
		if not why and rwText then
			local entries, perr = sendback.parse(rwText)
			if not entries then
				why = `{sendback.FILE} does not parse: {perr}`
			else
				local layerState: sendback.LayerState, finishPid =
					layergit.layerReworkState(fact.id, mid, tipOverrides)
				local mf = frontText(folder[`{mid}.md`] or "")
				local hash = if parts then contract.hash(parts) else ""
				local st = sendback.state(
					entries,
					mf.design == "ready",
					hash,
					layerState,
					finishPid,
					sendback.lastApprovalWhen(folder["approval.md"])
				)
				if st.since ~= nil then
					why = `reworked since approval (W{st.since})`
				end
			end
		end
		if why then
			table.insert(out, `{mid} ({why})`)
		end
	end
	return out
end

-- f0420: the state of the pull request of a branch (open, merged, closed or none) and its number. One `gh` call bounded to
-- five seconds by the bounded runner; a timeout, a failure or a missing `gh` is "none". A spec replaces this function, so
-- it needs no network, and counts the calls.
function workread.prLookup(root: string, branch: string): (string, number?)
	local bounded = `{root}/z-nile/lib/bounded.pl`
	if branch == "" or not fs.isFile(bounded) then
		return "none", nil
	end
	local ok, listed = pcall(function()
		return sh.run("perl", {
			bounded,
			"--time",
			"5",
			"--",
			"gh",
			"pr",
			"list",
			"--state",
			"all",
			"--head",
			branch,
			"--json",
			"number,state",
			"--limit",
			"5",
		})
	end)
	if not ok or not listed.ok then
		return "none", nil
	end
	for _, state in { "OPEN", "MERGED", "CLOSED" } do
		local n = string.match(listed.stdout, `"number":(%d+),"state":"{state}"`)
		if n then
			return string.lower(state), tonumber(n)
		end
	end
	return "none", nil
end

-- f0420: a raft being rafted (`preparing`) is this checkout's when some worktree of it remembers that very claim in
-- `.cache/tracker-claim-<R>` (what `new raft`, `fold` and `recombine` leave). Returns the worktree and its branch's pull
-- request, or nil when none remembers it. Called for the units of a named walk only, never for an unnamed pick.
local function rememberedRaft(mainCheckout: string, raftId: string, stamp: string): work.ClaimFact?
	if mainCheckout == "" or stamp == "" then
		return nil
	end
	local dirs = { mainCheckout }
	if fs.isDir(`{mainCheckout}/.worktree`) then
		for _, name in fs.readDir(`{mainCheckout}/.worktree`) do
			table.insert(dirs, `{mainCheckout}/.worktree/{name}`)
		end
	end
	table.sort(dirs)
	for _, dir in dirs do
		local file = `{dir}/.cache/tracker-claim-{raftId}`
		-- a read that fails (no such file, or `dir` is a file under .worktree) is no claim
		local read, claim = pcall(fs.readFile, file)
		if read and sh.trim(claim :: string) == stamp then
			local branch = sh.trim(sh.run("git", { "-C", dir, "branch", "--show-current" }).stdout)
			local pr, number = workread.prLookup(mainCheckout, branch)
			local rel = string.gsub(dir, "^" .. string.gsub(mainCheckout, "%p", "%%%0"), "")
			return {
				worktree = if rel == "" then "the main checkout" else string.gsub(rel, "^/", ""),
				pr = pr,
				number = number,
			}
		end
	end
	return nil
end

-- The main checkout (the first worktree), or "" when git cannot say.
function workread.mainCheckout(): string
	local listed = sh.run("git", { "worktree", "list", "--porcelain" })
	return if listed.ok then string.match(listed.stdout, "^worktree ([^\n]+)") or "" else ""
end

function workread.carriersPath(mainCheckout: string): string
	return `{mainCheckout}/.cache/work/carriers.tsv`
end

-- f0399: who last asked `work next` for each item, and how many seconds ago. One line `<id>\t<session>\t<epoch>`.
function workread.carriers(mainCheckout: string): { [string]: work.Carrier }
	local out: { [string]: work.Carrier } = {}
	local path = workread.carriersPath(mainCheckout)
	if mainCheckout == "" or not fs.isFile(path) then
		return out
	end
	local now = os.time()
	for line in string.gmatch(fs.readFile(path), "[^\n]+") do
		local id, session, at = string.match(line, "^([^\t]+)\t([^\t]+)\t(%d+)$")
		if id and session and at then
			out[id] = { session = session, age = now - (tonumber(at) :: number) }
		end
	end
	return out
end

-- Writes `id`'s line for `session` (now), or removes it when `session` is nil. Other lines stay, sorted by id.
-- `ownSession`: when `session` is nil (this session lets go), the row is removed only if it is this session's own; another
-- session's row for the item stays (a worker told to wait must not erase the holder's row).
function workread.carry(mainCheckout: string, id: string, session: string?, ownSession: string?)
	if mainCheckout == "" then
		return
	end
	local path = workread.carriersPath(mainCheckout)
	local rows: { [string]: string } = {}
	if fs.isFile(path) then
		for line in string.gmatch(fs.readFile(path), "[^\n]+") do
			local was = string.match(line, "^([^\t]+)\t[^\t]+\t%d+$")
			if was then
				rows[was] = line
			end
		end
	end
	if session == nil and rows[id] == nil then
		return
	end
	if session == nil and ownSession ~= nil then
		local was = string.match(rows[id], "^[^\t]+\t([^\t]+)\t%d+$")
		if was ~= ownSession then
			return
		end
	end
	rows[id] = if session then `{id}\t{session}\t{os.time()}` else nil :: any
	local ids: { string } = {}
	for was in rows do
		table.insert(ids, was)
	end
	table.sort(ids)
	local lines: { string } = {}
	for _, was in ids do
		table.insert(lines, rows[was])
	end
	fs.writeDir(`{mainCheckout}/.cache/work`)
	fs.writeFile(path, if #lines == 0 then "" else table.concat(lines, "\n") .. "\n")
end

function workread.held(): string?
	local branch = trim(sh.run("git", { "branch", "--show-current" }).stdout)
	local layer = stack.parse(branch)
	if layer then
		return layer.raft
	end
	local cwd = (string.gsub(process.cwd, "/+$", ""))
	return string.match(cwd, "/%.worktree/(R%d%d%d%d)$")
end

function workread.collect(asked: string?): work.Input
	local rafts: { work.RaftFact } = {}
	local main = trim(sh.run("git", { "rev-parse", "--verify", "--quiet", "origin/main" }).stdout)
	if main == "" then
		return { asked = asked, held = workread.held(), author = workread.author(), rafts = rafts }
	end
	local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main" })
	local names: { string } = {}
	if listed.ok then
		for line in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
			if line ~= "" then
				table.insert(names, line)
			end
		end
	end
	local byId: { [string]: At } = {}
	for _, path in names do
		local state, dir, id = slot(path)
		if state and dir and id then
			byId[id] = { path = path, state = state, dir = dir }
		end
	end
	local keep: { [string]: At } = {}
	for id, at in byId do
		if store.isRaftId(id) and (at.state ~= "done" or id == asked) then
			keep[id] = at
		end
	end
	local want: { string } = {}
	local seenPath: { [string]: boolean } = {}
	local function add(path: string)
		if not seenPath[path] then
			seenPath[path] = true
			table.insert(want, path)
		end
	end
	local inTree: { [string]: boolean } = {}
	for _, path in names do
		inTree[path] = true
	end
	for _, at in keep do
		add(at.path)
	end
	for id, at in byId do
		if store.isIssueId(id) and at.state ~= "done" then
			add(at.path)
			local rwPath = `{at.dir}/rework.md`
			if inTree[rwPath] then
				add(rwPath)
			end
		end
	end
	for _, path in names do
		local slash = string.match(path, "^(.*)/([^/]+)$")
		local base = string.match(path, "([^/]+)$")
		if slash and base and sideFile(base) then
			for _, at in keep do
				if slash == at.dir then
					add(path)
				end
			end
		end
	end
	local refText = sh.run("git", {
		"for-each-ref",
		"--format=%(objectname)%09%(refname:short)",
		"refs/heads",
		"refs/remotes/origin",
	})
	local refs: { { sha: string, ref: string } } = {}
	if refText.ok then
		for line in string.gmatch(refText.stdout .. "\n", "([^\n]*)\n") do
			local sha, ref = string.match(line, "^(%x+)\t(.+)$")
			if sha and ref then
				table.insert(refs, { sha = sha, ref = ref })
			end
		end
	end
	local activeTips: { [string]: { [number]: Tip } } = {}
	local specs: { string } = {}
	for _, path in want do
		table.insert(specs, `origin/main:{path}`)
	end
	local layerKeys: { string } = {}
	for id, at in keep do
		if at.state == "active" then
			local tips = tipsFor(id, refs)
			activeTips[id] = tips
			local ordered: { Tip } = {}
			for _, tip in tips do
				table.insert(ordered, tip)
			end
			table.sort(ordered, function(a, b)
				return a.position < b.position
			end)
			for _, tip in ordered do
				local tree = sh.run("git", { "ls-tree", "-r", "--name-only", tip.sha, "--", at.dir })
				if tree.ok then
					for path in string.gmatch(tree.stdout .. "\n", "([^\n]*)\n") do
						local base = string.match(path, "([^/]+)$")
						if path ~= "" and base and (sideFile(base) or base == `{id}.md`) then
							table.insert(specs, `{tip.sha}:{path}`)
							table.insert(layerKeys, `{id}\t{base}\t{tip.position}`)
						end
					end
				end
			end
		end
	end
	-- f0421: every .models.toml on each active raft's walk, as origin/main has it (only main's file counts)
	local modelPaths: { string } = {}
	local modelSeen: { [string]: boolean } = {}
	local modelBase = #specs
	for _, at in keep do
		if at.state == "active" then
			for _, folder in models.folders(at.dir) do
				local rel = if folder == "." then models.FILE else `{folder}/{models.FILE}`
				if not modelSeen[rel] then
					modelSeen[rel] = true
					table.insert(modelPaths, rel)
					table.insert(specs, `origin/main:{rel}`)
				end
			end
		end
	end
	local blobs = catBatch(specs)
	local modelText: { [string]: string } = {}
	for k, rel in modelPaths do
		modelText[rel] = blobs[modelBase + k] or ""
	end
	local docs: { [string]: string } = {}
	for i, path in want do
		docs[path] = blobs[i] or ""
	end
	local layerBlobs: { [string]: { [string]: string } } = {}
	local layerPos: { [string]: { [string]: number } } = {}
	for n, key in layerKeys do
		local id, base, pos = string.match(key, "^(R%d%d%d%d)\t([^\t]+)\t(%d+)$")
		local position = if pos then tonumber(pos) else nil
		if id and base and position then
			local bag: { [string]: string } = layerBlobs[id] or {}
			local at: { [string]: number } = layerPos[id] or {}
			layerBlobs[id] = bag
			layerPos[id] = at
			local body = blobs[#want + n]
			if body and body ~= "" and (at[base] == nil or position >= at[base]) then
				bag[base] = body
				at[base] = position
			end
		end
	end
	local dirs: { [string]: boolean } = {}
	for _, at in keep do
		if at.state == "backlog" then
			dirs[at.dir] = true
			local body = docs[at.path]
			if body then
				for _, mid in store.idList(frontText(body).issues) do
					local m = byId[mid]
					if m then
						dirs[m.dir] = true
					end
				end
			end
		end
	end
	-- f0465: include backlog issues carrying rework.md so their contract/guesses/approval files load in the same batch
	for id, at in byId do
		if store.isIssueId(id) and at.state == "backlog" and inTree[`{at.dir}/rework.md`] then
			dirs[at.dir] = true
		end
	end
	local under: { [string]: { string } } = {}
	for dir in dirs do
		under[dir] = {}
	end
	for _, path in names do
		for dir in dirs do
			if string.sub(path, 1, #dir + 1) == dir .. "/" then
				table.insert(under[dir], path)
			end
		end
	end
	local more: { string } = {}
	for dir in dirs do
		for _, path in under[dir] do
			if not docs[path] then
				local rel = string.sub(path, #dir + 2)
				local base = string.match(dir, "([fdcR]%d%d%d%d)$")
				if
					base
					and (
						raftplan.isDesignFile(rel, base)
						or rel == "approval.md"
						or rel == "guesses.md"
						or rel == "rework.md"
						or rel == "idea-review-001.md"
						or rel == "check.sh"
					)
				then
					table.insert(more, path)
				end
			end
		end
	end
	-- f0399: the idea review of each new issue in no raft, for z-design's claim gate
	for id, at in byId do
		if store.isIssueId(id) and at.state == "backlog" then
			local body = docs[at.path] or ""
			local front = frontText(body)
			local review = `{at.dir}/idea-review-001.md`
			if
				statusLib.effective(front, at.state) == "new"
				and (front.raft or "") == ""
				and inTree[review]
				and not docs[review]
			then
				table.insert(more, review)
			end
		end
	end
	if #more > 0 then
		local extraSpecs: { string } = {}
		for _, path in more do
			table.insert(extraSpecs, `origin/main:{path}`)
		end
		local extra = catBatch(extraSpecs)
		for i, path in more do
			docs[path] = extra[i] or ""
		end
	end
	local promoted: { [string]: { [string]: string } } = {}
	local reg = projects.load(".")
	local promotePaths: { string } = {}
	local promoteOf: { [string]: { string } } = {}
	for dir in dirs do
		local issue = string.match(dir, "([fdc]%d%d%d%d)$")
		if issue then
			local any = false
			for name in
				filesUnder(dir, under, docs, issue, function(rel: string, item: string): boolean
					return raftplan.isDesignFile(rel, item)
				end)
			do
				if string.match(name, "^acceptance/.+%.spec%.luau$") then
					any = true
				end
			end
			if not any then
				local root = rootOfDir(dir)
				local dest = projects.promotedDir(reg, if root == "" then "." else root, issue)
				local prefix = dest .. "/"
				local paths: { string } = {}
				for _, path in names do
					if string.sub(path, 1, #prefix) == prefix and string.match(path, "%.spec%.luau$") then
						table.insert(paths, path)
						if docs[path] == nil then
							table.insert(promotePaths, path)
						end
					end
				end
				promoteOf[dir] = paths
			end
		end
	end
	if #promotePaths > 0 then
		local specList: { string } = {}
		for _, path in promotePaths do
			table.insert(specList, `origin/main:{path}`)
		end
		local extra = catBatch(specList)
		for i, path in promotePaths do
			docs[path] = extra[i] or ""
		end
	end
	for dir, paths in promoteOf do
		local root = rootOfDir(dir)
		local issue = string.match(dir, "([fdc]%d%d%d%d)$") or ""
		local dest = projects.promotedDir(reg, if root == "" then "." else root, issue)
		local bag: { [string]: string } = {}
		for _, path in paths do
			local body = docs[path]
			if body and body ~= "" then
				bag[string.sub(path, #dest + 2)] = body
			end
		end
		promoted[dir] = bag
	end
	local holders = holdersOf()
	-- f0421: the working tree's copy of a raft's own document counts only in a checkout of that raft's TOP layer branch;
	-- from the main checkout (or another raft's) the main copy would shadow a ruling committed on the layer
	local heldHere = workread.held()
	local heldLayer = stack.parse(trim(sh.run("git", { "branch", "--show-current" }).stdout))
	local function onTopLayer(raftId: string): boolean
		if heldHere ~= raftId then
			return false
		end
		if not heldLayer then
			return true -- a raft worktree with no layer branch name: nothing says it is below the top
		end
		local top = 0
		local tips: { [number]: Tip } = activeTips[raftId] or {}
		for position in tips do
			top = math.max(top, position)
		end
		return (heldLayer :: any).position >= top
	end
	local ats: { [string]: At } = {}
	for id, at in keep do
		local text = docs[at.path]
		if text and text ~= "" then
			local sides: { [string]: string } = {}
			for _, path in want do
				if string.match(path, "^(.*)/[^/]+$") == at.dir then
					local base = string.match(path, "([^/]+)$")
					local body = docs[path]
					if base and body and body ~= "" and sideFile(base) then
						sides[base] = body
					end
				end
			end
			local fromLayer = layerBlobs[id]
			if fromLayer then
				for name, body in fromLayer do
					sides[name] = body
				end
			end
			if fs.isDir(at.dir) then
				for _, name in fs.readDir(at.dir) do
					if
						(sideFile(name) or (name == `{id}.md` and onTopLayer(id)))
						and fs.isFile(`{at.dir}/{name}`)
					then
						sides[name] = fs.readFile(`{at.dir}/{name}`)
					end
				end
			end
			-- f0399: a raft built on an unlanded raft sits on its base commit, not on main
			local base = main
			local holder = holders[id]
			if at.state == "active" and holder and holder.on then
				local onAt = byId[holder.on]
				if not (onAt and onAt.state == "done") then
					for _, row in refs do
						if row.ref == `{id}/base` or (row.ref == `origin/{id}/base` and base == main) then
							base = row.sha
						end
					end
				end
			end
			local limits = rounds.DEFAULT
			local limitsProblem: string? = nil
			if at.state == "active" then
				local ok, got = pcall(function()
					return models.rounds(models.walkAt(at.dir, function(rel: string): string?
						local body = modelText[rel]
						return if body and body ~= "" then body else nil
					end, function(): boolean
						return false
					end))
				end)
				if ok then
					limits = got :: rounds.Limits
				else
					limitsProblem = tostring(got)
				end
			end
			local fact = build(
				id,
				at,
				text,
				byId,
				docs,
				sides,
				holder,
				activeTips[id] or {},
				base,
				limits,
				limitsProblem
			)
			if at.state ~= "done" then
				fact.block = blockFor(id, at, text, byId, docs, under, promoted)
			end
			fact.stamp = frontText(text).status
			fact.kind = frontText(text).type
			fact.tributary = frontText(text).tributary
			-- c0435, f0464: a single raft a raise-stop emptied (`issues: []`, no ticket) is dead: the walk neither offers
			-- nor fixes it, while one with another problem (questions.md, non-prepared status, or a member whose raft:
			-- still disagrees) stays visible
			local front = frontText(text)
			local deadSingle = at.state == "backlog"
				and (front.light == "true" or front.single == "true")
				and #store.idList(front.issues) == 0
				and fact.block == `{id} has no member issues`
			if not deadSingle then
				table.insert(rafts, fact)
			end
			ats[id] = at
		end
	end
	local mainCheckout = workread.mainCheckout()
	local issues: { work.IssueFact } = {}
	type Snapshot = { paths: { string }, read: (string) -> string? }
	local snapshot: Snapshot? = nil
	for id, at in byId do
		local body = if store.isIssueId(id) and at.state ~= "done" then docs[at.path] else nil
		if body and body ~= "" then
			local front = frontText(body)
			local status = statusLib.effective(front, at.state)
			local raftId = front.raft or ""
			local block = ""
			if status == "new" and raftId == "" then
				block = idea.designRefusal(body, docs[`{at.dir}/idea-review-001.md`], id) or ""
			end
			-- f0464: an issue in no raft is readied alone when `ready <issue>` accepts it: the one decision
			-- (lightready.check) on origin/main's snapshot, read once for every prepared, designed, raftless
			-- candidate with its depends_on taken as done (mirroring a raft's blockOn), so the walk never
			-- answers ready for what ready refuses
			local deps = store.idList(front.depends_on)
			local isLight = false
			local lightWhy: string? = "it is in a raft"
			local readyWhy: string? = nil
			local groupedBy: string? = nil
			local designReviewed: boolean? = nil
			if raftId == "" then
				if status == "prepared" and front.design == "ready" then
					if not snapshot then
						local p, r = lightready.originView()
						snapshot = { paths = p, read = r }
					end
					local verdict = lightready.check(
						id,
						(snapshot :: Snapshot).paths,
						(snapshot :: Snapshot).read,
						{ onMembers = deps }
					)
					readyWhy = verdict.why
					isLight = verdict.why == nil and verdict.light == true
					lightWhy = verdict.lightWhy or verdict.why
					groupedBy = verdict.groupedBy
					designReviewed = verdict.reviewed
				else
					local level = rounds.level(front.risk)
					lightWhy = `its risk is {level or "bad"}, or it is not prepared and designed`
				end
			end
			local reworkOpen: work.ReworkOpen? = nil
			if at.state == "backlog" then
				local rwText = docs[`{at.dir}/rework.md`]
				if rwText and rwText ~= "" then
					local entries = sendback.parse(rwText)
					if entries then
						local folder = filesUnder(
							at.dir,
							under,
							docs,
							id,
							function(rel: string, issue: string): boolean
								return raftplan.isDesignFile(rel, issue)
									or rel == "approval.md"
									or rel == "guesses.md"
									or rel == "rework.md"
									or rel == "idea-review-001.md"
							end
						)
						folder[`{id}.md`] = body
						local parts = approval.partsOf(id, folder, promoted[at.dir] or {})
						local hash = if parts then contract.hash(parts) else ""
						local st = sendback.state(
							entries,
							front.design == "ready",
							hash,
							"backlog",
							nil,
							sendback.lastApprovalWhen(folder["approval.md"])
						)
						if st.open then
							local ideaRecaptured = if st.needsIdea
								then readyfacts.ideaRecaptured(
									id,
									entries,
									front.design == "ready",
									hash,
									"origin/main"
								)
								else true
							local notes: { string } = {}
							for _, e in st.openEntries do
								if not st.needsIdea or e.stage == "idea" then
									table.insert(notes, e.owner)
								end
							end
							local missingGuesses: { string } = {}
							for _, e in entries do
								if
									e.guess ~= "none"
									and not guesses.has(folder["guesses.md"], e.guess)
									and not table.find(missingGuesses, e.guess)
								then
									table.insert(missingGuesses, e.guess)
								end
							end
							local layerHint: string? = nil
							if #missingGuesses > 0 and raftId ~= "" then
								for _, row in refs do
									local layer = stack.parse(row.ref)
									if layer and layer.raft == raftId and layer.issue == id then
										layerHint = layer.name
										break
									end
								end
							end
							reworkOpen = {
								summary = sendback.formatOpenList(st.openEntries),
								needsIdea = st.needsIdea,
								ideaRecaptured = ideaRecaptured,
								maxIdeaN = st.maxIdeaN,
								ownerNotes = table.concat(notes, "; "),
								missingGuesses = missingGuesses,
								layerHint = layerHint,
							}
						end
					end
				end
			end
			table.insert(issues, {
				id = id,
				light = isLight,
				lightWhy = lightWhy,
				readyWhy = readyWhy,
				designReviewed = designReviewed,
				groupedBy = groupedBy,
				root = rootOfDir(at.dir),
				status = status,
				raft = raftId,
				designReady = front.design == "ready",
				sized = raftplan.parseSize(front.size) ~= nil,
				deps = deps,
				draftBlock = block,
				added = front.waits ~= nil,
				tributary = front.tributary,
				level = rounds.level(front.risk) :: string?,
				mine = status == "preparing" and mainCheckout ~= "" and fs.isDir(
					`{mainCheckout}/.worktree/prep-{front.slug or ""}`
				),
				reworkOpen = reworkOpen,
			})
		end
	end
	table.sort(issues, function(a, b)
		return a.id < b.id
	end)
	for _, fact in rafts do
		local at = ats[fact.id]
		-- what ready --on would say: only for a prepared backlog raft that waits on issues outside it
		if at and fact.where == "backlog" and fact.status == "prepared" and not fact.depsMet then
			local on = work.baseFor(fact, rafts, issues)
			if on then
				for _, other in rafts do
					if other.id == on then
						fact.blockOn =
							blockFor(fact.id, at, docs[at.path], byId, docs, under, promoted, other.issues)
					end
				end
			end
		end
		-- f0465: pre-code approval and open code rework for active rafts
		if at and fact.where == "active" then
			local preCode, codeRw = activePreAndRework(fact, activeTips[fact.id] or {}, reg, byId, docs)
			fact.preCodeUnapproved = preCode
			fact.codeRework = codeRw
		end
		-- whose approval does not hold (or was reworked since approval) in the tree that would land:
		-- read once the final review is approved (checked even when lands == false if any member has rework.md)
		if at and fact.where == "active" and fact.finalReview == "approved" then
			fact.dispatched = (process.env.ZN_DISPATCH ~= nil and process.env.ZN_DISPATCH ~= "")
			if fact.traceOk then
				fact.staged = stagedOf(fact, at.dir, activeTips[fact.id] or {})
			end
			local anyRework = false
			for _, mid in fact.issues do
				local mat = byId[mid]
				if mat and docs[`{mat.dir}/rework.md`] and docs[`{mat.dir}/rework.md`] ~= "" then
					anyRework = true
					break
				end
			end
			if fact.lands or anyRework then
				fact.unapproved = unapprovedOf(fact, activeTips[fact.id] or {}, reg, byId, docs)
			end
		end
	end
	return {
		keeperProblem = function(r: work.RaftFact): string?
			local ok, problem = pcall(function(): string?
				local item = store.find(r.id)
				if not item then
					return `{r.id} is not in this tree`
				end
				local members, why = layergit.tryOrderedMembers(item)
				return if members then nil else why
			end)
			return if ok then problem else nil
		end,
		claimOf = function(r: work.RaftFact): work.ClaimFact?
			return rememberedRaft(mainCheckout, r.id, r.stamp or "")
		end,
		asked = asked,
		held = workread.held(),
		author = workread.author(),
		rafts = rafts,
		issues = issues,
		session = sessionread.id(),
		carriers = workread.carriers(mainCheckout),
	}
end

return workread
