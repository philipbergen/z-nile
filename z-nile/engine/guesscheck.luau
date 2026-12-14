--!strict
-- Shared tracker CLI helpers (guesscheck), split from z-nile/engine/main.luau (c0441).
local approval = require("./approval")
local cliLib = require("./cli")
local contract = require("./contract")
local frontLib = require("./front")
local fs = require("@lune/fs")
local gitroot = require("./gitroot")
local guessesLib = require("./guesses")
local layergit = require("./layergit")
local originLib = require("./origin")
local projects = require("./projects")
local readycheck = require("./readycheck")
local sendback = require("./sendback")
local sh = require("../lib/sh")
local store = require("./store")

local guesscheck = { lib = guessesLib }

function guesscheck.guessedGap(item: store.Item): string?
	local own = item.id
	if item.kind == "raft" then
		local first = layergit.orderedMembers(item)[1]
		own = if first then first.id else ""
	end
	return readycheck.guessedProblem(item.id, fs.readFile(item.doc), own, function(id: string): string?
		local found = if store.isIssueId(id) then store.find(id) else nil
		local path = if found then `{found.dir}/{guesscheck.lib.FILE}` else ""
		return if path ~= "" and fs.isFile(path) then fs.readFile(path) else nil
	end)
end

-- f0399: a guess is only ever added. The refusal when this tree's guesses.md for `issue` no longer holds a guess
-- as `ref` has it (origin/main at any state's path, or a pushed layer branch at this path).
function guesscheck.guessesKept(issue: store.Item, refs: { string }): string?
	local path = `{issue.dir}/{guesscheck.lib.FILE}`
	local now = if fs.isFile(path) then fs.readFile(path) else nil
	for _, ref in refs do
		local places = { path }
		for _, state in { "backlog", "active", "done" } :: { store.State } do
			local at = `{store.dirFor("issue", state, issue.id, issue.root)}/{guesscheck.lib.FILE}`
			if not table.find(places, at) then
				table.insert(places, at)
			end
		end
		for _, at in places do
			local was = sh.run("git", { "show", `{ref}:{at}` })
			if was.ok and not guesscheck.lib.extends(was.stdout, now) then
				local old: { any } = guesscheck.lib.parse(was.stdout) or {}
				local new: { any } = (if now then guesscheck.lib.parse(now) else nil) or {}
				local lost = if old[1] then old[1].id else "G1"
				for i, g in old do
					local n = new[i]
					if
						not n
						or n.step ~= g.step
						or n.when ~= g.when
						or n.open ~= g.open
						or n.chose ~= g.chose
						or n.why ~= g.why
					then
						lost = g.id
						break
					end
				end
				return `{issue.id}: guesses.md no longer holds {lost} as it was pushed: a guess is never removed or changed (add a new one that names it)`
			end
		end
	end
	return nil
end

-- f0399: why `item`'s approval does not hold in this tree ("no approval", "changed: <parts>"), or nil. A contract
-- that cannot be read fails the command.
function guesscheck.approvalGap(item: store.Item): string?
	local found, err = approval.verdict(".", item)
	if not found then
		cliLib.fail(`{item.id}: {err}`)
	end
	local verdict = found :: approval.Verdict
	if verdict.state == "holds" then
		return nil
	end
	if verdict.state == "none" then
		return "no approval"
	end
	if verdict.state == "bad" then
		cliLib.fail(`{item.id}: {approval.file(item)} does not parse: {verdict.err}`)
	end
	return `changed: {table.concat(verdict.changed, ", ")}`
end

-- f0465: read rework.md for an issue from `ref` (default "origin/main"), checking both active/ and backlog paths
-- across all registered roots so a just-stopped or just-readied ticket's rework.md is never missed.
-- Fails closed on a malformed file.
function guesscheck.readOriginRework(id: string, ref: string?): ({ any }, string?)
	local atRef = ref or "origin/main"
	local reg = projects.at(atRef)
	local roots: { string } = if reg then projects.roots(reg) else store.roots()
	for _, r in roots do
		for _, st in { "active", "backlog" } :: { store.State } do
			local d = store.dirFor("issue", st, id, r)
			local got = sh.run("git", { "show", `{atRef}:{d}/{sendback.FILE}` })
			if got.ok then
				local entries, err = sendback.parse(got.stdout)
				if not entries then
					cliLib.fail(`{id}: {sendback.FILE} does not parse: {err}`)
				end
				return entries :: any, got.stdout
			end
		end
	end
	return {}, nil
end

-- f0465: build contract.Parts for an issue folder inside a `publish.commit` tree snapshot (`paths`, `read`).
function guesscheck.treeParts(
	id: string,
	dir: string,
	paths: { string },
	read: (string) -> string?
): contract.Parts?
	local folder = originLib.treeFolderFiles(paths, read, dir)
	local promoted: { [string]: string }? = nil
	local anySpec = false
	for rel in folder do
		if string.match(rel, "^acceptance/.+%.spec%.luau$") then
			anySpec = true
			break
		end
	end
	if not anySpec then
		local reg = projects.at("origin/main")
		if reg then
			local root = projects.rootOf(dir, projects.roots(reg))
			if root then
				local dest = projects.promotedDir(reg, root, id)
				promoted = originLib.treeFolderFiles(paths, read, dest)
			end
		end
	end
	local parts = approval.partsOf(id, folder, promoted)
	return parts
end

-- f0465: evaluate sendback.state for a store.Item against `approvalWhen`, reading rework.md from origin/main
-- (or disk when there is no origin).
function guesscheck.reworkStateFor(item: store.Item, approvalWhen: string?): any
	local entries: { any } = {}
	if gitroot.hasOrigin() then
		entries = guesscheck.readOriginRework(item.id, "origin/main")
	else
		local rwPath = `{item.dir}/{sendback.FILE}`
		if fs.isFile(rwPath) then
			local parsed, err = sendback.parse(fs.readFile(rwPath))
			if not parsed then
				cliLib.fail(`{item.id}: {sendback.FILE} does not parse: {err}`)
			end
			entries = parsed :: any
		end
	end
	if #entries == 0 then
		return sendback.state({}, true, "", "backlog", nil, approvalWhen)
	end
	local front = store.readFront(item.doc)
	local parts = approval.collect(".", item)
	local hash = if parts then contract.hash(parts) else ""
	local layerState: "backlog" | "unfinished" | "finished" = "backlog"
	local finishPatchId: string? = nil
	if item.state == "active" then
		local raftId = front.raft or ""
		if raftId ~= "" then
			layerState, finishPatchId = layergit.layerReworkState(raftId, item.id)
		end
	end
	return sendback.state(entries, front.design == "ready", hash, layerState, finishPatchId, approvalWhen)
end

-- f0465: inspect a backlog issue's rework state strictly from `base` (e.g. origin/main) for land/scope guards.
function guesscheck.backlogReworkAt(id: string, base: string, root: string): any?
	local dir = store.dirFor("issue", "backlog", id, root)
	local shownRw = sh.run("git", { "show", `{base}:{dir}/{sendback.FILE}` })
	if not shownRw.ok then
		return nil
	end
	local entries, err = sendback.parse(shownRw.stdout)
	if not entries then
		cliLib.fail(`{id}: {sendback.FILE} does not parse: {err}`)
	end
	local shownDoc = sh.run("git", { "show", `{base}:{dir}/{id}.md` })
	if not shownDoc.ok then
		return nil
	end
	local listed = sh.run("git", { "ls-tree", "-r", "--name-only", base, "--", dir })
	local folder: { [string]: string } = {}
	if listed.ok then
		local prefix = dir .. "/"
		for relPath in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
			if string.sub(relPath, 1, #prefix) == prefix then
				local body = sh.run("git", { "show", `{base}:{relPath}` })
				if body.ok then
					folder[string.sub(relPath, #prefix + 1)] = body.stdout
				end
			end
		end
	end
	local promoted: { [string]: string } = {}
	local anySpec = false
	for rel in folder do
		if string.match(rel, "^acceptance/.+%.spec%.luau$") then
			anySpec = true
			break
		end
	end
	if not anySpec then
		local reg = projects.at(base)
		if reg then
			local dest = projects.promotedDir(reg, root, id)
			local lp = sh.run("git", { "ls-tree", "-r", "--name-only", base, "--", dest })
			if lp.ok then
				local prefix = dest .. "/"
				for relPath in string.gmatch(lp.stdout .. "\n", "([^\n]*)\n") do
					if
						string.sub(relPath, 1, #prefix) == prefix and string.match(relPath, "%.spec%.luau$")
					then
						local body = sh.run("git", { "show", `{base}:{relPath}` })
						if body.ok then
							promoted[string.sub(relPath, #prefix + 1)] = body.stdout
						end
					end
				end
			end
		end
	end
	local parts = approval.partsOf(id, folder, promoted)
	local hash = if parts then contract.hash(parts) else ""
	local f = frontLib.frontOf(shownDoc.stdout)
	local lastApp = sendback.lastApprovalWhen(folder["approval.md"])
	return sendback.state(entries :: any, f.design == "ready", hash, "backlog", nil, lastApp)
end

return guesscheck
