--!strict
-- Shared tracker CLI helpers (front), split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("./boardrefresh")
local cliLib = require("./cli")
local fs = require("@lune/fs")
local gitroot = require("./gitroot")
local guardLib = require("./guard")
local layergit = require("./layergit")
local mergerecords = require("./mergerecords")
local originLib = require("./origin")
local pathsLib = require("./paths")
local promotedLib = require("./promoted")
local publish = require("./publish")
local raftplan = require("./raftplan")
local sh = require("../lib/sh")
local statusLib = require("./status")
local stdio = require("@lune/stdio")
local store = require("./store")
local trace = require("./trace")
local trailLib = require("./trail")
local watchLib = require("../lib/watch")

local frontLib = {}

function frontLib.frontOf(text: string): { [string]: string }
	local out: { [string]: string } = {}
	local block = string.match(text, "^%-%-%-\n(.-)\n%-%-%-") or ""
	-- one key per line, anchored at the line start like the writer (store.withFront)
	for line in string.gmatch(block .. "\n", "([^\n]*)\n") do
		local k, v = string.match(line, "^([%w_]+):[ ]*(.*)$")
		if k and v then
			out[k] = sh.trim(v)
		end
	end
	return out
end

function frontLib.withFront(text: string, key: string, value: string): string
	local out = store.withFront(text, key, value)
	if not out then
		cliLib.fail("a tracker document has no frontmatter")
	end
	return out :: string
end

function frontLib.stateOfPath(path: string): store.State
	return if string.find(path, "/active/", 1, true)
		then "active"
		elseif string.find(path, "/done/", 1, true) then "done"
		else "backlog"
end

function frontLib.docPath(paths: { string }, id: string): string?
	for _, p in paths do
		-- the item's own document, never a file of that name nested in another item's directory
		local pid, rel = publish.itemPath(p)
		if pid == id and rel == `{id}.md` then
			return p
		end
	end
	return nil
end

-- Moves whole item directories (every file of each id) to state `to` as one tracker-only commit on origin/main: the
-- document gets `status`, check.sh goes through paths.rewrite for every id moved here, every other file is unchanged.
-- `verify` may refuse an id from its effective status on origin/main. A string result is a refusal, as publish.commit's.
function frontLib.moveOnOrigin(
	ids: { string },
	to: store.State,
	status: string,
	message: string,
	verify: ((id: string, st: string) -> string?)?,
	whole: ((paths: { string }, read: (string) -> string?) -> string?)?,
	edits: { [string]: { [string]: string } }?, -- c0435: front-matter keys a raise-stop sets on a moved document
	options: publish.Options?
): publish.Result
	originLib.refuseStale()
	return boardrefresh.published(publish.commit(".", function(paths, read)
		-- c0116 (review 004 F1): a check of the tree being published, in the same build
		if whole then
			local refusal = whole(paths, read)
			if refusal then
				return refusal
			end
		end
		local dirs: { [string]: string } = {}
		local sources: { [string]: string } = {}
		for _, id in ids do
			local doc = frontLib.docPath(paths, id)
			if not doc then
				return `{id} is not on origin/main`
			end
			sources[id] = string.sub(doc, 1, #doc - #id - 4) -- ".../<ID>/<ID>.md" -> ".../<ID>"
			-- a published move stays under the item's own root (c0114)
			local _, _, root = publish.itemPath(doc)
			dirs[id] = store.dirFor(if store.isRaftId(id) then "raft" else "issue", to, id, root :: string)
			if verify then
				local text = read(doc) :: string
				local refusal =
					verify(id, statusLib.effective(frontLib.frontOf(text), frontLib.stateOfPath(doc)))
				if refusal then
					return refusal
				end
			end
		end
		local changes: { publish.Change } = {}
		for _, p in paths do
			local fid, rel = publish.itemPath(p)
			if not fid or not rel or sources[fid] ~= string.sub(p, 1, #p - #rel - 1) then
				continue
			end
			local text = read(p)
			if not text then
				return `cannot read {p} on origin/main`
			end
			if rel == `{fid}.md` then
				text = frontLib.withFront(text, "status", status)
				for key, value in (if edits then edits[fid] else nil) or {} :: { [string]: string } do
					text = frontLib.withFront(text, key, value)
				end
			elseif rel == "check.sh" then
				text = pathsLib.rewrite(text, dirs)
			end
			table.insert(changes, { path = `{dirs[fid]}/{rel}`, from = p, content = text })
		end
		return changes
	end, message, nil, options))
end

-- Adds to the raft document's `grouped:` record each issue's record hash as it is on origin/main now, or (`forget`)
-- drops their entries. The record rides in the rafting PR with the members' raft: lines.
function frontLib.recordGrouped(raftDoc: string, ids: { string }, forget: boolean?)
	local map, problem = raftplan.parseGrouped(store.readFront(raftDoc).grouped)
	if problem then
		cliLib.fail(`{raftDoc}: {problem}`)
	end
	for _, id in ids do
		if forget then
			map[id] = nil
		else
			map[id] = raftplan.recordHash(id, originLib.originFolderFiles(store.get(id).dir))
		end
	end
	store.setFront(raftDoc, "grouped", raftplan.renderGrouped(map))
end

-- c0116 (z-raft): an issue's raft is its own `raft:` line, written in a worktree and carried by the rafting PR, so two
-- PRs that raft one issue edit one line and the second cannot merge cleanly. The published claim stamps rafts only
-- (`preparing-…`); a prepared issue is never restamped. These commands share the start: a worktree with an origin, a
-- clean tree, and origin/main merged in first, so the local tree holds everything origin/main does.
function frontLib.raftingStart(what: string)
	gitroot.refuseInMainCheckout(what)
	if not guardLib.publishing() then
		cliLib.fail(`{what} needs an origin remote (PICKMAN_PUBLISH=0 disables it)`)
	end
	if sh.git({ "status", "--porcelain" }) ~= "" then
		cliLib.fail(
			`working tree is not clean: commit first ({what} merges origin/main before and after it claims)`
		)
	end
	originLib.refuseStale()
	local ok, why, aborted = mergerecords.mergeRef("origin/main")
	if not ok then
		cliLib.fail(
			`{what}: merging origin/main failed{if aborted
				then " (merge aborted)"
				else " (nothing was aborted)"}: {why}`
		)
	end
end

-- A raft's member list as a frontmatter value.
function frontLib.listValue(ids: { string }): string
	return `[{table.concat(ids, ", ")}]`
end

-- Refuses an issue that can't be rafted by z-raft: not a prepared backlog issue with a ready design, or one that
-- already names a raft (`raft:` is the lock) or is of another type or project than `raft`.
function frontLib.refuseUnraftable(issue: store.Item, raft: store.Item)
	local front = store.readFront(issue.doc)
	local st = statusLib.effective(frontLib.frontOf(fs.readFile(issue.doc)), issue.state)
	if issue.state ~= "backlog" then
		cliLib.fail(`{issue.id} is {st} in {issue.dir}: a raft takes backlog issues only`)
	end
	if st == "closed" then
		cliLib.fail(`{issue.id} is closed (won't do): nothing moves a closed issue`)
	end
	if st ~= "prepared" or front.design ~= "ready" then
		cliLib.fail(
			`{issue.id} is {st} (design: {front.design or "none"}): z-raft groups prepared issues only (z-design first)`
		)
	end
	if store.typeOf(issue) ~= store.typeOf(raft) then
		cliLib.fail(`{issue.id} is a {store.typeOf(issue)}; a {store.typeOf(raft)} raft cannot contain it`)
	end
	if issue.root ~= raft.root then
		cliLib.fail(`a raft holds issues of one project: {issue.id} is in {issue.root}, not {raft.root}`)
	end
end

function frontLib.traceProblems(raft: store.Item, printSkeletonOnly: boolean?): { string }
	local watch = watchLib

	local function diffNamesBetween(base: string, tip: string): { string }
		local names = sh.git({ "diff", "--name-only", base, tip })
		local out: { string } = {}
		for path in string.gmatch(names .. "\n", "([^\n]*)\n") do
			if path ~= "" then
				table.insert(out, path)
			end
		end
		return out
	end

	local function gitFileTextAt(atCommit: string, path: string): string?
		local shown = sh.run("git", { "show", `{atCommit}:{path}` })
		if shown.ok then
			return shown.stdout
		end
		return nil
	end

	local function fileTextAt(atCommit: string, path: string, useWorktree: boolean): string?
		if useWorktree and fs.isFile(path) then
			return fs.readFile(path)
		end
		return gitFileTextAt(atCommit, path)
	end

	local function capturedDocText(issue: store.Item, atCommit: string): string
		local head = if sh.run("git", { "rev-parse", "--verify", "-q", "origin/main" }).ok
			then "origin/main"
			else atCommit
		local commits, _ = trailLib.read("issues", issue.id, trailLib.isDoc, head)
		local found = if commits then (trailLib.capture(commits)) else nil
		if found then
			local shown = sh.run("git", { "show", `{found.sha}:{found.path}` })
			if shown.ok then
				return shown.stdout
			end
		end
		return fileTextAt(atCommit, issue.doc, sh.git({ "rev-parse", "HEAD" }) == atCommit) or ""
	end

	local function buildTraceIssueDocs(issues: { store.Item }, atCommit: string): { trace.IssueDoc }
		local useWorktree = sh.git({ "rev-parse", "HEAD" }) == atCommit
		local out: { trace.IssueDoc } = {}
		for _, issue in issues do
			local checkPath = `{issue.dir}/check.sh`
			local resultsPath = `{issue.dir}/results.txt`
			local docText = fileTextAt(atCommit, issue.doc, useWorktree) or ""
			local checkText = gitFileTextAt(atCommit, checkPath)
			local resultsText = gitFileTextAt(atCommit, resultsPath)
			local captured = capturedDocText(issue, atCommit)
			table.insert(out, {
				id = issue.id,
				docPath = issue.doc,
				checkPath = checkPath,
				dirPath = issue.dir,
				home = promotedLib.homeOf(issue),
				capturedText = if captured ~= "" then captured else docText,
				docText = docText,
				checkText = checkText,
				resultsPath = resultsPath,
				resultsText = resultsText,
			})
		end
		return out
	end

	local localOrOriginTip = layergit.localOrOriginTip

	local function collectLayerCommits(base: string, tip: string): { trace.LayerCommit }
		local raw =
			sh.git({ "log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", `{base}..{tip}` })
		local out: { trace.LayerCommit } = {}
		for line in string.gmatch(raw .. "\n", "([^\n]+)\n") do
			local sha, parents, subject = string.match(line, "^(%x+)\t([^\t]*)\t(.*)$")
			if sha then
				local firstParent = string.match(parents or "", "^(%x+)") or ""
				local isSync, syncExtra = layergit.syncMergePaths(sha, parents or "")
				local files: { string } = {}
				local syncMerge = false
				if isSync then
					syncMerge = true
					files = syncExtra :: { string }
				elseif string.find(parents or "", " ", 1, true) == nil then
					local changed = if firstParent ~= ""
						then sh.git({ "diff-tree", "--no-commit-id", "--name-only", "-r", firstParent, sha })
						else sh.git({ "diff-tree", "--no-commit-id", "--name-only", "-r", sha })
					for path in string.gmatch(changed .. "\n", "([^\n]+)\n") do
						if path ~= "" then
							table.insert(files, path)
						end
					end
				end
				table.insert(out, {
					sha = sha,
					parent = firstParent,
					subject = subject or "",
					files = files,
					syncMerge = syncMerge,
				})
			end
		end
		return out
	end

	local function traceDiffBase(baseTip: string, basePr: string, topTip: string): string
		if basePr ~= "main" then
			return baseTip
		end
		local mainSha = layergit.mainTip()
		if mainSha == "" then
			return baseTip
		end
		local mb = sh.run("git", { "merge-base", mainSha, topTip })
		local mbSha = if mb.ok then sh.trim(mb.stdout) else ""
		if
			mbSha ~= ""
			and mbSha ~= baseTip
			and sh.run("git", { "merge-base", "--is-ancestor", baseTip, mbSha }).ok
		then
			return mbSha
		end
		return baseTip
	end

	local issues = layergit.orderedMembers(raft)
	local layers = layergit.layersOf(raft.id)
	if printSkeletonOnly then
		if #layers == 0 then
			cliLib.fail(`{raft.id} has no layers: ./zn start {raft.id}`)
		end
		if #layers ~= #issues then
			cliLib.fail(`{raft.id} has {#layers} layer(s) for {#issues} issue(s)`)
		end
		local baseTip, basePr = layergit.layerOneBase(raft.id, localOrOriginTip(layers[1]))
		local onto = baseTip
		local topFinishSha = ""
		local topTip = ""
		for i, layer in layers do
			if layer.position ~= i or layer.issue ~= issues[i].id then
				cliLib.fail(`{raft.id} layer {i} is {layer.name}, expected {issues[i].id}`)
			end
			local tip = localOrOriginTip(layer) or cliLib.fail(`{layer.name} has no tip`)
			if not sh.run("git", { "merge-base", "--is-ancestor", onto, tip }).ok then
				cliLib.fail(`{layer.name} is not stacked on the layer below: ./zn restack {raft.id}`)
			end
			local finishSha = layergit.layerFinishSha(layer, onto, tip)
			if not finishSha then
				cliLib.fail(`{layer.issue} is not finished: ./zn finish {layer.issue}`)
			end
			if i == #layers then
				topFinishSha = finishSha :: string
				topTip = tip
			end
			onto = tip
		end
		local issueDocs = buildTraceIssueDocs(issues, topTip)
		local diffBase = traceDiffBase(baseTip, basePr, topTip)
		local changedSources = watch.sourceOf(diffNamesBetween(diffBase, topTip))
		local claims, claimErrors = trace.deriveClaims(issueDocs)
		if #claimErrors > 0 then
			cliLib.fail(table.concat(claimErrors, "\n"))
		end
		stdio.write(trace.skeleton(raft.id, topFinishSha, claims, changedSources))
		return {}
	end

	if #layers == 0 then
		return { `{raft.id} has no layers: ./zn start {raft.id}` }
	end
	local topLayer = layers[#layers]
	local topTip = localOrOriginTip(topLayer)
	if not topTip then
		return { `{topLayer.name} has no tip` }
	end
	local useWorktree = sh.git({ "rev-parse", "HEAD" }) == topTip
	local tracePath = `{raft.dir}/trace.md`
	local tableText = fileTextAt(topTip, tracePath, useWorktree)
	if tableText == nil then
		return { `no {tracePath}: run ./zn trace {raft.id} and fill the table` }
	end

	local baseTip, basePr = layergit.layerOneBase(raft.id, localOrOriginTip(layers[1]))
	local onto = baseTip
	local layerHistories: { trace.LayerHistory } = {}
	for _, layer in layers do
		local tip = localOrOriginTip(layer)
		local stacked = if tip ~= nil
			then sh.run("git", { "merge-base", "--is-ancestor", onto, tip }).ok
			else false
		local commits: { trace.LayerCommit } = if tip ~= nil and stacked
			then collectLayerCommits(onto, tip)
			else {}
		local issueItem = store.find(layer.issue)
		local layerTitle = if issueItem then layergit.issueTitle(issueItem) else layer.issue
		table.insert(layerHistories, {
			name = layer.name,
			issue = layer.issue,
			title = layerTitle,
			base = onto,
			tip = tip,
			stackedOnBelow = stacked,
			commits = commits,
		})
		if tip ~= nil then
			onto = tip
		end
	end

	local issueDocs = buildTraceIssueDocs(issues, topTip)
	local diffBase = traceDiffBase(baseTip, basePr, topTip)
	local diffList = diffNamesBetween(diffBase, topTip)
	local changedSources = watch.sourceOf(diffList)

	local candidatePaths: { [string]: boolean } = {}
	for _, idoc in issueDocs do
		candidatePaths[idoc.docPath] = true
		candidatePaths[idoc.checkPath] = true
	end
	for _, src in changedSources do
		candidatePaths[src] = true
	end
	for refPath in string.gmatch(tableText, "([A-Za-z0-9_./%-]+):%d+") do
		candidatePaths[refPath] = true
	end

	local filesAtCommit: { [string]: trace.FileMeta } = {}
	for path in candidatePaths do
		local text = gitFileTextAt(topTip, path)
		if text ~= nil then
			filesAtCommit[path] = { lines = trace.splitLines(text) }
		end
	end

	local raftDocText = fileTextAt(topTip, raft.doc, useWorktree) or ""
	return trace.check({
		raftId = raft.id,
		raftDir = raft.dir,
		tableText = tableText,
		layers = layerHistories,
		issues = issueDocs,
		raftDocText = raftDocText,
		changedSources = changedSources,
		filesAtCommit = filesAtCommit,
	})
end

return frontLib
