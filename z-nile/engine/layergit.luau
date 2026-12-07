--!strict
-- Git reads for a raft's layers. The shape (names, finished, order) is stack.luau; this module only asks git.
local fs = require("@lune/fs")
local process = require("@lune/process")
local sh = require("../lib/sh")
local stack = require("./stack")
local stdio = require("@lune/stdio")
local store = require("./store")

local layergit = {}

local function fail(msg: string): never
	stdio.ewrite(msg .. "\n")
	return process.exit(1)
end

local function hasOrigin(): boolean
	return sh.run("git", { "remote", "get-url", "origin" }).ok
end

local function raftSection(text: string, heading: string): string
	local hay = "\n" .. text
	local mark = "\n## " .. heading
	local s = string.find(hay, mark, 1, true)
	if not s then
		return `(no ## {heading} section)`
	end
	local body = s + #mark
	local nxt = string.find(hay, "\n## ", body, true)
	local chunk = if nxt then string.sub(hay, body, nxt - 1) else string.sub(hay, body)
	return (string.gsub(chunk, "^%s*(.-)%s*$", "%1"))
end

-- The raft's issues in layer order, or the problem with the raft's Order section (f0423: the approval queue reads many
-- rafts and must not exit on one whose Order is inconsistent; `orderedMembers` below does exit).
function layergit.tryOrderedMembers(raft: store.Item): ({ store.Item }?, string?)
	local members = store.members(raft.id)
	local byId: { [string]: store.Item } = {}
	local specs: { stack.Member } = {}
	for _, m in members do
		byId[m.id] = m
		table.insert(specs, { id = m.id, dependsOn = store.idList(store.readFront(m.doc).depends_on) })
	end
	local ids, err = stack.order(raft.id, raftSection(fs.readFile(raft.doc), "Order & dependencies"), specs)
	if not ids then
		return nil, err
	end
	local out: { store.Item } = {}
	for _, id in ids :: { string } do
		local item = byId[id]
		if item then
			table.insert(out, item)
		end
	end
	return out, nil
end

function layergit.orderedMembers(raft: store.Item): { store.Item }
	local out, err = layergit.tryOrderedMembers(raft)
	if not out then
		fail(err :: string)
	end
	return out :: { store.Item }
end

function layergit.shaOf(ref: string): string?
	local r = sh.run("git", { "rev-parse", "--verify", "--quiet", ref .. "^{commit}" })
	if not r.ok then
		return nil
	end
	return sh.trim(r.stdout)
end

-- origin/main, or a local main, or (a fixture whose clone is not named main) the branch the layer was cut from.
function layergit.mainTip(): string
	local named = layergit.shaOf("origin/main") or layergit.shaOf("main")
	if named then
		return named
	end
	local current = sh.trim(sh.git({ "branch", "--show-current" }))
	if current == "" or not stack.parse(current) then
		return layergit.shaOf("HEAD") or fail("no main branch")
	end
	local listed = sh.run("git", { "for-each-ref", "--format=%(refname:short)", "refs/heads" })
	if listed.ok then
		for line in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
			if line ~= "" and not stack.parse(line) then
				local sha = layergit.shaOf(line)
				if sha and sh.run("git", { "merge-base", "--is-ancestor", sha, "HEAD" }).ok then
					return sha
				end
			end
		end
	end
	return fail("no main branch")
end

export type ReadyRecord = { lands: boolean, on: string? }

-- f0399: how a raft was readied, from the trailers of its newest ready commit on origin/main's first-parent
-- history. A raft started the legacy way, stopped since, or readied before trailers existed has none. Nothing in a
-- worktree is read, so no edit on a layer changes the answer.
function layergit.readyRecord(raftId: string): ReadyRecord
	local ref = if layergit.shaOf("origin/main")
		then "origin/main"
		elseif layergit.shaOf("main") then "main"
		else nil
	if not ref then
		return { lands = false }
	end
	local found = sh.run("git", {
		"log",
		"--first-parent",
		"-1",
		"-E",
		`--grep=^tracker: (ready|stop) {raftId} `,
		`--grep=^tracker: start {raftId}`,
		"--format=%B",
		ref,
	})
	if not found.ok then
		return { lands = false }
	end
	local subject = string.match(found.stdout, "^([^\n]*)") or ""
	if string.sub(subject, 1, #`tracker: ready {raftId} `) ~= `tracker: ready {raftId} ` then
		return { lands = false }
	end
	local record: ReadyRecord = { lands = false }
	for line in string.gmatch(found.stdout .. "\n", "([^\n]*)\n") do
		if line == "Lands: approved" then
			record.lands = true
		end
		local on = string.match(line, "^On: (R%d%d%d%d)$")
		if on then
			record.on = on
		end
	end
	return record
end

-- f0399: what a raft's lowest layer sits on, as the tip and the pull-request base. A raft readied `--on <D>` sits
-- on its base commit (the branch <R>/base) until D is done on origin/main; every other raft sits on main.
function layergit.raftBase(raftId: string): (string, string)
	local on = layergit.readyRecord(raftId).on
	if not on then
		return layergit.mainTip(), "main"
	end
	for _, root in store.roots() do
		local doc = `{store.dirFor("raft", "done", on, root)}/{on}.md`
		if sh.run("git", { "cat-file", "-e", `origin/main:{doc}` }).ok then
			return layergit.mainTip(), "main"
		end
	end
	local name = `{raftId}/base`
	local tip = layergit.shaOf(`origin/{name}`) or layergit.shaOf(name)
	if not tip then
		return layergit.mainTip(), "main"
	end
	return tip, name
end

-- f0399: the base commit of a raft readied `--on <D>`, on the branch <R>/base: D's top layer tip as its parent,
-- and a tree that differs from it only in R's own tracker folders, which are as on origin/main (R is active there;
-- D's layers were cut before that). Built in this worktree, which must be clean, and pushed. Nil when the raft is
-- not built on another, or that raft has landed. It is current while its parent is D's top layer tip.
function layergit.buildBase(raft: store.Item): string?
	local on = layergit.readyRecord(raft.id).on
	local _, prBase = layergit.raftBase(raft.id)
	local name = `{raft.id}/base`
	if not on then
		return nil
	end
	local layers = layergit.layersOf(on)
	if #layers == 0 then
		-- no layer of the base raft is left: it landed and its branches are gone
		return nil
	end
	local top = layers[#layers]
	local tip = layergit.layerTip(top) or fail(`{top.name} has no tip`)
	local have = layergit.shaOf(`origin/{name}`) or layergit.shaOf(name)
	if have and prBase ~= name then
		return nil -- the base raft is done: the raft sits on main now
	end
	if have and layergit.shaOf(`{have}^`) == tip then
		return have
	end
	local items: { store.Item } = { raft }
	for _, m in layergit.orderedMembers(raft) do
		table.insert(items, m)
	end
	local mainRef = if layergit.shaOf("origin/main") then "origin/main" else "main"
	local branch = sh.trim(sh.git({ "branch", "--show-current" }))
	local back = if branch ~= "" then branch else sh.trim(sh.git({ "rev-parse", "HEAD" }))
	sh.git({ "switch", "--quiet", "--detach", tip })
	for _, item in items do
		for _, state in { "backlog", "active", "done" } :: { store.State } do
			local dir = store.dirFor(item.kind, state, item.id, item.root)
			if sh.run("git", { "ls-files", "--error-unmatch", "--", dir }).ok then
				sh.git({ "rm", "-r", "--quiet", "--", dir })
			end
		end
		sh.git({ "checkout", mainRef, "--", item.dir })
	end
	sh.git({ "commit", "--quiet", "--allow-empty", "-m", stack.baseSubject(raft.id, on :: string) })
	local sha = sh.trim(sh.git({ "rev-parse", "HEAD" }))
	if branch ~= "" then
		sh.git({ "switch", "--quiet", back })
	else
		sh.git({ "switch", "--quiet", "--detach", back })
	end
	sh.git({ "branch", "--force", name, sha })
	if hasOrigin() then
		local remote = layergit.shaOf(`origin/{name}`)
		sh.git({
			"push",
			"--quiet",
			if remote then `--force-with-lease=refs/heads/{name}:{remote}` else "--force-with-lease",
			"origin",
			`refs/heads/{name}:refs/heads/{name}`,
		})
		sh.run("git", { "fetch", "--quiet", "origin", name })
	end
	return sha
end

-- The commit layer 1 is judged against (d0331): where `tip`'s first-parent chain left main, not main's newest
-- commit. Main gaining commits — or `./zn sync` merging main onto the layer (f0465) — does not move this fork;
-- only `restack` (or `finish` squashing onto the merged main commit) moves layer 1 onto main's tip.
-- With no shared commit it is main's tip, so every caller's own check still refuses.
function layergit.mainFork(tip: string, main: string?): string
	local onto = main or layergit.mainTip()
	local walked = sh.run("git", { "rev-list", "--first-parent", `^{onto}`, tip })
	if walked.ok then
		local oldest = ""
		for line in string.gmatch(walked.stdout .. "\n", "([^\n]+)\n") do
			if line ~= "" then
				oldest = line
			end
		end
		if oldest ~= "" then
			local parent = sh.run("git", { "rev-parse", "--verify", `{oldest}^1` })
			if parent.ok then
				local psha = sh.trim(parent.stdout)
				if psha ~= "" then
					return psha
				end
			end
		end
	end
	local r = sh.run("git", { "merge-base", onto, tip })
	local sha = if r.ok then sh.trim(r.stdout) else ""
	return if sha == "" then onto else sha
end

-- The commit layer 1 of a raft is judged against, and its pull request's base (d0331 with f0399). A raft built on
-- a raft that has not landed sits on its base commit. Any other layer 1 is judged against its fork with main
-- (`main` defaults to main's tip), except one that still holds a base commit of the raft (any one, an old one
-- included) above that fork: it is not the layer's own, so it is judged against main's tip and refused until
-- ./zn restack. The commit is known by its subject, never by where `<R>/base` points now.
function layergit.layerOneBase(raftId: string, firstTip: string?, main: string?): (string, string)
	local tip, pr = layergit.raftBase(raftId)
	if pr ~= "main" then
		return tip, pr
	end
	local onto = main or tip
	if not firstTip then
		return onto, pr
	end
	local fork = layergit.mainFork(firstTip, onto)
	local held = sh.run("git", {
		"log",
		"-1",
		"--format=%H",
		"--fixed-strings",
		`--grep={stack.baseSubject(raftId, "")}`,
		`{fork}..{firstTip}`,
	})
	if not held.ok or sh.trim(held.stdout) ~= "" then
		return onto, pr
	end
	return fork, pr
end

-- Read-only three-way merge cleanliness check (c0488): never writes the working tree or index.
-- Fails closed on empty SHA, conflict (exit 1), or git error.
function layergit.canMergeCleanly(ontoSha: string, tipSha: string): (boolean, string)
	if ontoSha == "" or tipSha == "" then
		return false, "missing commit for merge check"
	end
	local r = sh.run("git", { "merge-tree", "--write-tree", ontoSha, tipSha })
	if r.ok then
		return true, ""
	end
	return false, sh.trim(r.stderr .. "\n" .. r.stdout)
end

function layergit.layersOf(raftId: string): { stack.Layer }
	local listed =
		sh.run("git", { "for-each-ref", "--format=%(refname:short)", "refs/heads", "refs/remotes/origin" })
	local byPos: { [number]: stack.Layer } = {}
	if listed.ok then
		for line in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
			local layer = if line == "" then nil else stack.parse(line)
			if layer and layer.raft == raftId then
				byPos[layer.position] = layer
			end
		end
	end
	local out: { stack.Layer } = {}
	for _, layer in byPos do
		table.insert(out, layer)
	end
	table.sort(out, function(a, b)
		return a.position < b.position
	end)
	return out
end

-- d0434: what this clone itself pushed to a layer: `refs/zn/pushed/<layer>`, written by zn after its own push of that
-- layer succeeded (start, finish, restack). It is how a restack tells its own rewrite of origin's layer from somebody
-- else's commit; a fetch, a reset or a reflog says nothing about who wrote a tip.
function layergit.notePushed(branch: string, sha: string)
	if stack.parse(branch) then
		sh.run("git", { "update-ref", `refs/zn/pushed/{branch}`, sha })
	end
end

function layergit.pushedTip(branch: string): string
	return layergit.shaOf(`refs/zn/pushed/{branch}`) or ""
end

function layergit.layerTip(layer: stack.Layer): string?
	return layergit.shaOf(`origin/{layer.name}`) or layergit.shaOf(layer.name)
end

-- Local branch tip when it is a fast-forward of (or equals) origin/<layer>, else origin/<layer>, else whichever exists.
function layergit.localOrOriginTip(layer: stack.Layer): string?
	local loc = layergit.shaOf(layer.name)
	local rem = layergit.shaOf(`origin/{layer.name}`)
	if loc and rem then
		if sh.run("git", { "merge-base", "--is-ancestor", rem, loc }).ok then
			return loc
		end
		return rem
	end
	return loc or rem
end

-- f0465: checks whether commit `sha` (with space-separated `parents`) is a clean 2-parent `./zn sync` merge of an
-- ancestor of `mainSha` (default `origin/main`). Returns `(true, extraPaths)` where `extraPaths` lists any paths
-- where `sha^{tree}` differs from the clean 3-way merge tree `git merge-tree --write-tree p1 p2` (empty on an exact
-- clean sync merge); returns `(false, nil)` for non-merges, octopus merges, merges of non-main branches, or conflicts.
function layergit.syncMergePaths(sha: string, parents: string, mainSha: string?): (boolean, { string }?)
	local ps: { string } = {}
	for p in string.gmatch(parents, "%S+") do
		table.insert(ps, p)
	end
	if #ps ~= 2 then
		return false, nil
	end
	local onto = mainSha or layergit.mainTip()
	if onto == "" then
		return false, nil
	end
	if not sh.run("git", { "merge-base", "--is-ancestor", ps[2], onto }).ok then
		return false, nil
	end
	local mt = sh.run("git", { "merge-tree", "--write-tree", ps[1], ps[2] })
	if not mt.ok then
		return false, nil
	end
	local cleanTree = string.match(mt.stdout, "^(%x+)") or ""
	if cleanTree == "" then
		return false, nil
	end
	local ct = sh.run("git", { "rev-parse", sha .. "^{tree}" })
	if not ct.ok then
		return false, nil
	end
	local commitTree = sh.trim(ct.stdout)
	if commitTree == "" then
		return false, nil
	end
	if cleanTree == commitTree then
		return true, {}
	end
	local diff = sh.run("git", { "diff-tree", "--no-commit-id", "--name-only", "-r", cleanTree, commitTree })
	if not diff.ok then
		return false, nil
	end
	local extra: { string } = {}
	for path in string.gmatch(diff.stdout .. "\n", "([^\n]+)\n") do
		if path ~= "" then
			table.insert(extra, path)
		end
	end
	return true, extra
end

function layergit.issueTitle(item: store.Item): string
	return store.readFront(item.doc).title or item.id
end

-- `git cat-file --batch` in request order. A missing object is an empty slot.
function layergit.catBatch(specs: { string }): { string }
	local out: { string } = {}
	if #specs == 0 then
		return out
	end
	local r = sh.run("git", { "cat-file", "--batch" }, table.concat(specs, "\n") .. "\n")
	if not r.ok then
		return out
	end
	local i = 1
	local text = r.stdout
	for _ = 1, #specs do
		local nl = string.find(text, "\n", i, true)
		if not nl then
			table.insert(out, "")
			continue
		end
		local header = string.sub(text, i, nl - 1)
		i = nl + 1
		local size = string.match(header, "^%x+ %w+ (%d+)$")
		if size then
			local n = tonumber(size) :: number
			table.insert(out, string.sub(text, i, i + n - 1))
			i += n + 1
		else
			table.insert(out, "")
		end
	end
	return out
end

-- f0512: shared single-batch member folder lookup for `cmd.done` and `workread.stagedOf`.
function layergit.stagedMemberDirs(
	rev: string,
	lsTreeText: string,
	raftRoot: string,
	raftId: string
): { string }
	local stageproof = require("./stageproof")
	local candidates = stageproof.candidateDocPaths(lsTreeText, raftRoot)
	if #candidates == 0 then
		return {}
	end
	local specs: { string } = {}
	for _, path in candidates do
		table.insert(specs, `{rev}:{path}`)
	end
	local blobs = layergit.catBatch(specs)
	local docsByPath: { [string]: string } = {}
	for idx, path in candidates do
		if blobs[idx] and blobs[idx] ~= "" then
			docsByPath[path] = blobs[idx]
		end
	end
	return stageproof.memberDirsFromDocs(docsByPath, raftRoot, raftId)
end

function layergit.isPostFinishPath(path: string, raftId: string): boolean
	if string.find(path, "/spend%.d/", 1, false) ~= nil then
		return true
	end
	local raftDirPattern = `/rafts/active/{raftId}/([^/]+)$`
	local name = string.match(path, raftDirPattern)
	if name ~= nil then
		if
			name == "trace.md"
			or name == "staged.md" -- f0512: pre-merge staging proof committed after trace
			or name == "spend.md" -- d0333: every `./zn commit` rewrites the raft's snapshot
			or name == `{raftId}.md`
			or string.match(name, "^review%-%d+%.md$") ~= nil
			or string.match(name, "^refute%-%d+%.md$") ~= nil
			or string.match(name, "^final%-review%-%d+%.md$") ~= nil
			or string.match(name, "^final%-refute%-%d+%.md$") ~= nil
		then
			return true
		end
	end
	-- f0399, f0465, c0283: the person's approval, its provenance row, a guess recorded while answering a review, and rework.md leave a layer finished
	for _, file in { "approval%.md", "provenance%.md", "guesses%.md", "rework%.md" } do
		if
			string.match(path, `/issues/active/[fdc]%d%d%d%d/{file}$`)
			or string.match(path, `/issues/[fdc]%d%d%d%d/{file}$`)
		then
			return true
		end
	end
	local issueDoc = string.match(path, "/issues/active/([fdc]%d%d%d%d)/([fdc]%d%d%d%d)%.md$")
		or string.match(path, "/issues/([fdc]%d%d%d%d)/([fdc]%d%d%d%d)%.md$")
	if issueDoc ~= nil then
		return true
	end
	return false
end

-- Returns the SHA of the layer's "<issue>: <title>" commit on `base` when the layer is finished
-- (either that commit is the tip, or commits above it touch only post-finish review/trace/ruling files
-- and the raft's own `spend.md`, which every `./zn commit` rewrites).
function layergit.layerFinishSha(layer: stack.Layer, base: string, overrideTip: string?): string?
	local tip = overrideTip or layergit.layerTip(layer)
	if not tip or base == "" then
		return nil
	end
	local count = tonumber(sh.trim(sh.git({ "rev-list", "--count", `{base}..{tip}` }))) or 0
	if count == 0 then
		return nil
	end
	local issue = store.find(layer.issue)
	local title = if issue then layergit.issueTitle(issue) else layer.issue
	if count == 1 then
		local subject = sh.trim(sh.git({ "log", "-1", "--format=%s", tip }))
		local parent = sh.trim(sh.git({ "rev-parse", `{tip}^` }))
		if stack.finished(count, subject, parent, base, layer.issue, title) then
			return tip
		end
		return nil
	end
	local raw = sh.git({ "log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", `{base}..{tip}` })
	local commits: { { sha: string, parent: string, parents: string, subject: string } } = {}
	for line in string.gmatch(raw .. "\n", "([^\n]+)\n") do
		local sha, parents, subject = string.match(line, "^(%x+)\t([^\t]*)\t(.*)$")
		if sha then
			local firstParent = string.match(parents or "", "^(%x+)") or ""
			table.insert(
				commits,
				{ sha = sha, parent = firstParent, parents = parents or "", subject = subject or "" }
			)
		end
	end
	if #commits == 0 then
		return nil
	end
	local first = commits[1]
	if not stack.finished(1, first.subject, first.parent, base, layer.issue, title) then
		return nil
	end
	for i = 2, #commits do
		local c = commits[i]
		local isSync, syncExtra = layergit.syncMergePaths(c.sha, c.parents)
		if isSync then
			for _, path in syncExtra :: { string } do
				if not layergit.isPostFinishPath(path, layer.raft) then
					return nil
				end
			end
		else
			if string.find(c.parents, " ", 1, true) ~= nil then
				return nil
			end
			local changed = if c.parent ~= ""
				then sh.git({ "diff-tree", "--no-commit-id", "--name-only", "-r", c.parent, c.sha })
				else sh.git({ "diff-tree", "--no-commit-id", "--name-only", "-r", c.sha })
			local fileCount = 0
			for path in string.gmatch(changed .. "\n", "([^\n]+)\n") do
				if path ~= "" then
					fileCount += 1
					if not layergit.isPostFinishPath(path, layer.raft) then
						return nil
					end
				end
			end
			if fileCount == 0 then
				return nil
			end
		end
	end
	return first.sha
end

-- True when the layer has its "<issue>: <title>" commit on `base` (plus optional review/trace commits).
function layergit.layerFinished(layer: stack.Layer, base: string): boolean
	return layergit.layerFinishSha(layer, base) ~= nil
end

-- f0465: stable patch-id (`git diff-tree -p <sha> | git patch-id --stable`) of commit `sha`, or nil on failure.
function layergit.patchId(sha: string): string?
	if sha == "" then
		return nil
	end
	local diff = sh.run("git", { "diff-tree", "-p", sha })
	if not diff.ok then
		return nil
	end
	local pid = sh.run("git", { "patch-id", "--stable" }, diff.stdout)
	if not pid.ok then
		return nil
	end
	local hex = string.match(pid.stdout, "^([0-9a-f]+)")
	if hex and #hex == 40 then
		return hex
	end
	return nil
end

-- f0465: classify an active issue's layer state (`"backlog"` when no layer or only start/approve commits exist,
-- `"unfinished"` when non-start WIP commits exist without a finish commit, `"finished"` when finished) and return
-- its finish patch-id and finish sha when finished.
function layergit.layerReworkState(
	raftId: string,
	issueId: string,
	tipOverrides: { [number]: string }?
): ("backlog" | "unfinished" | "finished", string?, string?)
	if raftId == "" then
		return "backlog", nil, nil
	end
	local layers = layergit.layersOf(raftId)
	if #layers == 0 then
		return "backlog", nil, nil
	end
	local function tipOf(layer: stack.Layer): string?
		if tipOverrides and tipOverrides[layer.position] then
			return tipOverrides[layer.position]
		end
		return layergit.localOrOriginTip(layer)
	end
	local base = (layergit.layerOneBase(raftId, tipOf(layers[1])))
	for _, layer in layers do
		local tip = tipOf(layer)
		if layer.issue == issueId then
			if not tip or base == "" then
				return "backlog", nil, nil
			end
			local finishSha = layergit.layerFinishSha(layer, base, tip)
			if finishSha then
				return "finished", layergit.patchId(finishSha), finishSha
			end
			local counted = sh.run("git", { "rev-list", "--count", `{base}..{tip}` })
			local count = if counted.ok then tonumber(sh.trim(counted.stdout)) or 0 else 0
			if count == 0 then
				return "backlog", nil, nil
			end
			local logged = sh.run("git", { "log", "--format=%s", `{base}..{tip}` })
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
				if any and allMeta then
					return "backlog", nil, nil
				end
			end
			return "unfinished", nil, nil
		end
		base = tip or ""
	end
	return "backlog", nil, nil
end

-- f0465: stable patch-id and commit sha of `issueId`'s finished layer in `raftId` (ignoring post-finish commits),
-- or (nil, nil) when the layer does not exist or is not finished.
function layergit.finishPatchId(
	raftId: string,
	issueId: string,
	tipOverrides: { [number]: string }?
): (string?, string?)
	local state, pid, sha = layergit.layerReworkState(raftId, issueId, tipOverrides)
	if state ~= "finished" then
		return nil, nil
	end
	return pid, sha
end

-- origin carries the old single branch, and that branch is not merely the worktree branch sitting at main.
function layergit.oldShapeRefusal(raft: store.Item): string?
	if #layergit.layersOf(raft.id) > 0 then
		return nil
	end
	local old = `{raft.id}-{raft.slug}`
	local sha = layergit.shaOf(`origin/{old}`)
	local base = layergit.shaOf("origin/main")
	if not sha or not base or sha == base then
		return nil
	end
	local log = sh.git({ "log", "--format=%s", `{base}..{sha}` })
	if string.find(log, `tracker: start {raft.id}`, 1, true) then
		return stack.oldShapeMessage(raft.id, old)
	end
	return nil
end

-- The next layer to open, or the current unfinished layer to resume (startAt == "").
-- Returns issue, position, branch, startPoint, pull-request base.
function layergit.startLayer(raft: store.Item): (store.Item, number, string, string, string)
	if hasOrigin() then
		-- a fetch URL this sandbox cannot reach (a test that only wants the GitHub-shaped name) is not a reason
		-- to refuse the start; the push still uses the push URL. done and restack do fail when their fetch fails.
		sh.run("git", { "fetch", "--quiet", "origin" })
	end
	local why = layergit.oldShapeRefusal(raft)
	if why then
		fail(why)
	end
	local issues = layergit.orderedMembers(raft)
	if #issues == 0 then
		fail(`{raft.id} has no issues`)
	end
	local have: { [number]: stack.Layer } = {}
	for _, layer in layergit.layersOf(raft.id) do
		have[layer.position] = layer
	end
	local baseTip, basePr =
		layergit.layerOneBase(raft.id, if have[1] then layergit.layerTip(have[1] :: stack.Layer) else nil)
	local current = stack.parse(sh.git({ "branch", "--show-current" }))
	if current and current.raft == raft.id and have[current.position] then
		local below = if current.position == 1
			then baseTip
			else layergit.layerTip(have[current.position - 1] :: stack.Layer)
		if below and not layergit.layerFinished(current, below) then
			local issue = store.get(current.issue)
			local prBase = if current.position == 1
				then basePr
				else stack.branch(raft.id, current.position - 1, issues[current.position - 1].id)
			return issue, current.position, current.name, "", prBase
		end
	end
	for i, issue in issues do
		if not have[i] then
			if i > 1 then
				local below = have[i - 1]
				if not below then
					fail(`{raft.id} is missing layer {i - 1}`)
				end
				if not layergit.layerTip(below) then
					fail(`{below.name} has no tip`)
				end
				local belowBase = if i == 2 then baseTip else layergit.layerTip(have[i - 2] :: stack.Layer)
				if not belowBase or not layergit.layerFinished(below, belowBase) then
					fail(`{below.issue} is not finished: ./zn finish {below.issue}`)
				end
				return issue,
					i,
					stack.branch(raft.id, i, issue.id),
					if layergit.shaOf(`origin/{below.name}`) then `origin/{below.name}` else below.name,
					below.name
			end
			if basePr ~= "main" then
				return issue, 1, stack.branch(raft.id, 1, issue.id), baseTip, basePr
			end
			return issue,
				1,
				stack.branch(raft.id, 1, issue.id),
				if layergit.shaOf("origin/main")
					then "origin/main"
					elseif layergit.shaOf("main") then "main"
					else layergit.mainTip(),
				"main"
		end
	end
	fail(`{raft.id} is already active`)
	return issues[1] :: store.Item, 1, "", "", ""
end

function layergit.diffPaths(base: string): { string }
	local names = sh.git({ "diff", "--name-only", base, "HEAD" })
	local out: { string } = {}
	for path in string.gmatch(names .. "\n", "([^\n]*)\n") do
		if path ~= "" then
			table.insert(out, path)
		end
	end
	return out
end

function layergit.checkoutLayer(layer: stack.Layer)
	if layergit.shaOf(`refs/heads/{layer.name}`) then
		sh.git({ "switch", "--quiet", layer.name })
	else
		local remote = layergit.shaOf(`origin/{layer.name}`) or fail(`{layer.name} is not on origin`)
		sh.git({ "switch", "--quiet", "-c", layer.name, remote })
	end
end

function layergit.latestReview(raft: store.Item): (string, string, number)
	local finalLatest = 0
	if fs.isDir(raft.dir) then
		for _, name in fs.readDir(raft.dir) do
			local fn = tonumber(string.match(name, "^final%-review%-(%d+)%.md$"))
			if fn and fn > finalLatest then
				finalLatest = fn
			end
		end
	end
	return "final-review", "final-refute", finalLatest
end

-- The final review file's Verdict word, or nil when nobody wrote one. Never a default of approve.
function layergit.reviewVerdict(raft: store.Item): string?
	local reviewPrefix, _, latest = layergit.latestReview(raft)
	if latest == 0 then
		return nil
	end
	local review = "\n" .. fs.readFile(`{raft.dir}/{reviewPrefix}-{string.format("%03d", latest)}.md`)
	return string.match(review, "\n[Vv]erdict:%s*(%a+)")
end

return layergit
