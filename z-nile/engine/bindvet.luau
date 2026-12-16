--!strict
-- f0612: Sibling `./zn done` `Rxxxx: bind` commit verifier for `dispatcher.vetMain`.
-- Scoped strictly to `dispatcher.vetMain`'s `pass` callback (never `trackerstate.under`, `broker`, or `wrap`).
-- Pure parsing/delta rules + thin git reader (`bindvet.vet`) that fails closed on any git error or mismatch.
-- Uses only bounded `for` loops (zz-arch Rule 9: no `while` or `repeat`).
local paths = require("./paths")
local projects = require("./projects")
local stack = require("./stack")
local store = require("./store")
local trackerstate = require("./trackerstate")

local bindvet = {}

export type BindMsg = {
	raftId: string,
	issueIds: { string },
	verdict: string,
	tracePath: string,
}

local REGULAR: { [string]: boolean } = { ["100644"] = true, ["100755"] = true }
local NONE = "000000"
local CONFIG: { [string]: boolean } = {
	[".gitattributes"] = true,
	[".gitmodules"] = true,
	[".models.toml"] = true,
	[".luaurc"] = true,
	[".config.luau"] = true,
}

local function trim(s: string): string
	return (string.gsub(s, "^%s*(.-)%s*$", "%1"))
end

local function startsWith(s: string, prefix: string): boolean
	return string.sub(s, 1, #prefix) == prefix
end

local function basename(path: string): string
	return string.match(path, "([^/]+)$") or path
end

local function plainPath(path: string): string?
	local bad = trackerstate.plain(path)
	if bad ~= nil then
		return bad
	end
	if CONFIG[string.lower(basename(path))] then
		return "configuration file"
	end
	return nil
end

-- Parses a `./zn done` binding commit message (`stack.bindMessage` + optional `recording.recordAndCommit` trailers).
-- Fails closed on duplicate issue IDs, missing required trailers, duplicate Verdict/Trace, or unknown lines.
function bindvet.parseMessage(msg: string): BindMsg?
	local normalized = (string.gsub(msg, "\r\n", "\n"))
	local lines = string.split(normalized, "\n")
	if #lines == 0 then
		return nil
	end
	local subject = lines[1]
	local raftId, rest = string.match(subject, "^(R%d%d%d%d): bind (.+)$")
	if not raftId or not rest then
		return nil
	end
	local issueIds: { string } = {}
	local seen: { [string]: boolean } = {}
	for _, token in string.split(rest, ", ") do
		if string.match(token, "^[fdc]%d%d%d%d$") == nil then
			return nil
		end
		if seen[token] then
			return nil
		end
		seen[token] = true
		table.insert(issueIds, token)
	end
	if #issueIds == 0 then
		return nil
	end
	local verdict: string? = nil
	local tracePath: string? = nil
	local traceSuffix = `/rafts/done/{raftId}/trace.md`
	for i = 2, #lines do
		local line = lines[i]
		if line ~= "" then
			local v = string.match(line, "^Verdict: (%a+)$")
			if v ~= nil then
				if verdict ~= nil or (v ~= "approve" and v ~= "changes") then
					return nil
				end
				verdict = v
			elseif startsWith(line, "Trace: ") then
				local tp = string.sub(line, 8)
				if tracePath ~= nil or tp == "" or #tp <= #traceSuffix then
					return nil
				end
				if string.sub(tp, -#traceSuffix) ~= traceSuffix then
					return nil
				end
				tracePath = tp
			elseif
				string.match(line, "^Issue: .+") == nil
				and string.match(line, "^Session: .+") == nil
				and string.match(line, "^Co%-authored%-by: .+") == nil
			then
				return nil
			end
		end
	end
	if verdict == nil or tracePath == nil then
		return nil
	end
	return {
		raftId = raftId,
		issueIds = issueIds,
		verdict = verdict,
		tracePath = tracePath,
	}
end

-- Whether `path` is an allowed post-finish tracker file for `raftId` or one of its members (`memberSet`).
-- Strictly forbids `check.sh`, `acceptance/*`, config files, other items, and non-tracker paths.
function bindvet.isPostFinishPath(path: string, raftId: string, memberSet: { [string]: boolean }): boolean
	if plainPath(path) ~= nil then
		return false
	end
	local raftRel = string.match(path, `/rafts/active/{raftId}/(.+)$`)
	if raftRel ~= nil then
		local low = string.lower(raftRel)
		if low == "check.sh" or startsWith(low, "acceptance/") then
			return false
		end
		if
			raftRel == "trace.md"
			or raftRel == "spend.md"
			or raftRel == "harvest.md"
			or raftRel == `{raftId}.md`
			or string.match(raftRel, "^review%-%d+%.md$") ~= nil
			or string.match(raftRel, "^refute%-%d+%.md$") ~= nil
			or string.match(raftRel, "^final%-review%-%d+%.md$") ~= nil
			or string.match(raftRel, "^final%-refute%-%d+%.md$") ~= nil
			or string.match(raftRel, "^spend%.d/[^/]+$") ~= nil
		then
			return true
		end
		return false
	end
	local issueId, issueRel = string.match(path, "/issues/active/([fdc]%d%d%d%d)/(.+)$")
	if issueId == nil then
		issueId, issueRel = string.match(path, "/issues/([fdc]%d%d%d%d)/(.+)$")
	end
	if issueId ~= nil and issueRel ~= nil and memberSet[issueId] then
		local low = string.lower(issueRel)
		if low == "check.sh" or startsWith(low, "acceptance/") then
			return false
		end
		if
			issueRel == `{issueId}.md`
			or issueRel == "approval.md"
			or issueRel == "provenance.md"
			or issueRel == "guesses.md"
			or issueRel == "rework.md"
			or issueRel == "spend.md"
			or string.match(issueRel, "^spend%.d/[^/]+$") ~= nil
		then
			return true
		end
	end
	return false
end

local function statusOnlyDone(oldText: string, newText: string): boolean
	local oldLines = string.split((string.gsub(oldText, "\r\n", "\n")), "\n")
	local newLines = string.split((string.gsub(newText, "\r\n", "\n")), "\n")
	if #oldLines ~= #newLines or #oldLines < 3 or oldLines[1] ~= "---" or newLines[1] ~= "---" then
		return false
	end
	local inFront = true
	local changed = 0
	for i = 2, #oldLines do
		local ol = oldLines[i]
		local nl = newLines[i]
		if inFront and ol == "---" and nl == "---" then
			inFront = false
		elseif ol ~= nl then
			if not inFront then
				return false
			end
			if string.match(ol, "^status:[ \t]*") == nil or string.match(nl, "^status:[ \t]*done") == nil then
				return false
			end
			changed += 1
		end
	end
	return not inFront and changed == 1
end

local function hasDeliveredRow(text: string, raftId: string): boolean
	local needle = `raft={raftId}`
	for _, line in string.split((string.gsub(text, "\r\n", "\n")), "\n") do
		if
			string.find(line, "| delivered |", 1, true) ~= nil
			and string.find(line, needle, 1, true) ~= nil
		then
			return true
		end
	end
	return false
end

local function spendHeaderOk(text: string, id: string): boolean
	local first = string.match((string.gsub(text, "\r\n", "\n")), "^([^\n]*)") or ""
	local prefix = `# Spend: {id}`
	if first == prefix then
		return true
	end
	return startsWith(first, prefix .. " ") or startsWith(first, prefix .. ":")
end

local function promotedPrefix(home: string, id: string): string
	if home == "." or home == "" then
		return `tests/acceptance/{id}/`
	end
	return `{home}/tests/acceptance/{id}/`
end

-- Pure verification of the `M..sha` bind delta (`M` is the clean mechanical merge-tree of `P1` and `P2`).
-- Returns nil when valid, else the refusal reason.
function bindvet.judgeDelta(
	entries: { trackerstate.Entry },
	baseTree: trackerstate.Tree,
	resultTree: trackerstate.Tree,
	readBlob: (string) -> string?,
	msg: BindMsg,
	raftRoot: string,
	memberRoots: { [string]: string },
	memberHomes: { [string]: string }
): string?
	local raftActivePrefix = `{raftRoot}/rafts/active/{msg.raftId}/`
	local raftDonePrefix = `{raftRoot}/rafts/done/{msg.raftId}/`
	local doneDirs: { [string]: string } = { [msg.raftId] = `{raftRoot}/rafts/done/{msg.raftId}` }
	local memberSet: { [string]: boolean } = {}
	for _, id in msg.issueIds do
		local mr = memberRoots[id]
		local mh = memberHomes[id]
		if not mr or not mh then
			return `missing root or home for member {id}`
		end
		memberSet[id] = true
		doneDirs[id] = `{mr}/issues/done/{id}`
	end
	-- Case-folding collision check on resultTree and ensure no active/ files remain for raft or members.
	local folded: { [string]: number } = {}
	for path in resultTree do
		local low = string.lower(path)
		folded[low] = (folded[low] or 0) + 1
		if startsWith(path, raftActivePrefix) then
			return `active raft file remains after bind: {path}`
		end
		for _, id in msg.issueIds do
			local mp = `{memberRoots[id]}/issues/active/{id}/`
			if startsWith(path, mp) then
				return `active member file remains after bind: {path}`
			end
		end
	end
	if resultTree[`{raftDonePrefix}{msg.raftId}.md`] == nil then
		return `missing done raft doc {raftDonePrefix}{msg.raftId}.md`
	end
	for _, id in msg.issueIds do
		local docPath = `{memberRoots[id]}/issues/done/{id}/{id}.md`
		if resultTree[docPath] == nil then
			return `missing done member doc {docPath}`
		end
	end
	-- Every acceptance spec under active/<id>/acceptance/ in baseTree must be promoted with identical blob SHA.
	for path, blob in baseTree do
		for _, id in msg.issueIds do
			local accPrefix = `{memberRoots[id]}/issues/active/{id}/acceptance/`
			if startsWith(path, accPrefix) then
				local rel = string.sub(path, #accPrefix + 1)
				local dest = `{promotedPrefix(memberHomes[id], id)}{rel}`
				if resultTree[dest] ~= blob then
					return `acceptance spec {path} not promoted identically to {dest}`
				end
				if resultTree[path] ~= nil then
					return `acceptance spec {path} was not removed from active/`
				end
			end
		end
	end

	local function checkDocMove(oldBlob: string?, newBlob: string, path: string): string?
		if oldBlob == nil then
			return `{path} has no active/ source`
		end
		if newBlob == oldBlob then
			return nil
		end
		local oldText, newText = readBlob(oldBlob), readBlob(newBlob)
		if oldText == nil or newText == nil or not statusOnlyDone(oldText, newText) then
			return `{path} changed beyond status: done`
		end
		return nil
	end

	local function checkCheckShMove(oldBlob: string?, newBlob: string, path: string): string?
		if oldBlob == nil then
			return `{path} has no active/ source`
		end
		if newBlob == oldBlob then
			return nil
		end
		local oldText, newText = readBlob(oldBlob), readBlob(newBlob)
		if oldText == nil or newText == nil or paths.rewrite(oldText, doneDirs) ~= newText then
			return `{path} changed beyond paths.rewrite`
		end
		return nil
	end

	for _, e in entries do
		local bad = plainPath(e.path)
		if bad ~= nil then
			return `{e.path} is invalid ({bad})`
		end
		for _, mode in { e.oldMode, e.newMode } do
			if mode ~= NONE and not REGULAR[mode] then
				return `{e.path} has non-regular mode {mode}`
			end
		end
		if e.newMode ~= NONE and (folded[string.lower(e.path)] or 0) > 1 then
			return `{e.path} collides in case with another path`
		end
		local handled = false
		if startsWith(e.path, raftActivePrefix) then
			if e.status ~= "D" then
				return `{e.path}: active raft file must be deleted`
			end
			local rel = string.sub(e.path, #raftActivePrefix + 1)
			if resultTree[`{raftDonePrefix}{rel}`] == nil then
				return `{e.path}: missing moved raft file in done/`
			end
			handled = true
		elseif startsWith(e.path, raftDonePrefix) then
			if e.status ~= "A" then
				return `{e.path}: done raft file must be newly added`
			end
			local rel = string.sub(e.path, #raftDonePrefix + 1)
			local oldBlob = baseTree[`{raftActivePrefix}{rel}`]
			if rel == `{msg.raftId}.md` then
				local err = checkDocMove(oldBlob, e.newBlob, e.path)
				if err ~= nil then
					return err
				end
			elseif rel == "check.sh" then
				local err = checkCheckShMove(oldBlob, e.newBlob, e.path)
				if err ~= nil then
					return err
				end
			elseif rel == "spend.md" then
				local newText = readBlob(e.newBlob)
				if newText == nil or not spendHeaderOk(newText, msg.raftId) then
					return `{e.path}: invalid raft spend.md header`
				end
			elseif string.match(rel, "^spend%.d/[^/]+%.tsv$") ~= nil then
				if oldBlob ~= nil and oldBlob ~= e.newBlob then
					local oldText, newText = readBlob(oldBlob), readBlob(e.newBlob)
					if oldText == nil or newText == nil or not startsWith(newText, oldText) then
						return `{e.path}: raft spend.d file was not appended`
					end
				end
			elseif oldBlob == nil or e.newBlob ~= oldBlob then
				return `{e.path}: unexpected or modified raft file`
			end
			handled = true
		end
		if not handled then
			for _, id in msg.issueIds do
				local activePfx = `{memberRoots[id]}/issues/active/{id}/`
				local donePfx = `{memberRoots[id]}/issues/done/{id}/`
				local promPfx = promotedPrefix(memberHomes[id], id)
				if startsWith(e.path, activePfx) then
					if e.status ~= "D" then
						return `{e.path}: active member file must be deleted`
					end
					local rel = string.sub(e.path, #activePfx + 1)
					if startsWith(rel, "acceptance/") then
						local accRel = string.sub(rel, 12)
						if resultTree[`{promPfx}{accRel}`] ~= e.oldBlob then
							return `{e.path}: acceptance spec not promoted identically`
						end
					elseif resultTree[`{donePfx}{rel}`] == nil then
						return `{e.path}: missing moved member file in done/`
					end
					handled = true
					break
				elseif startsWith(e.path, donePfx) then
					if e.status ~= "A" then
						return `{e.path}: done member file must be newly added`
					end
					local rel = string.sub(e.path, #donePfx + 1)
					if startsWith(rel, "acceptance/") then
						return `{e.path}: acceptance specs must be promoted, not moved to done/`
					end
					local oldBlob = baseTree[`{activePfx}{rel}`]
					if rel == `{id}.md` then
						local err = checkDocMove(oldBlob, e.newBlob, e.path)
						if err ~= nil then
							return err
						end
					elseif rel == "check.sh" then
						local err = checkCheckShMove(oldBlob, e.newBlob, e.path)
						if err ~= nil then
							return err
						end
					elseif rel == "provenance.md" then
						local newText = readBlob(e.newBlob)
						if newText == nil then
							return `{e.path}: unreadable provenance.md`
						end
						local added = newText
						if oldBlob ~= nil then
							local oldText = readBlob(oldBlob)
							if oldText == nil or not startsWith(newText, oldText) then
								return `{e.path}: provenance.md must only append`
							end
							added = string.sub(newText, #oldText + 1)
						end
						if not hasDeliveredRow(added, msg.raftId) then
							return `{e.path}: missing delivered provenance row for {msg.raftId}`
						end
					elseif rel == "spend.md" or string.match(rel, "^spend%.d/[^/]+%.tsv$") ~= nil then
						if oldBlob ~= nil and oldBlob ~= e.newBlob then
							local oldText, newText = readBlob(oldBlob), readBlob(e.newBlob)
							if oldText == nil or newText == nil or not startsWith(newText, oldText) then
								return `{e.path}: member spend file must only append`
							end
						end
					elseif oldBlob == nil or e.newBlob ~= oldBlob then
						return `{e.path}: unexpected or modified member file`
					end
					handled = true
					break
				elseif startsWith(e.path, promPfx) then
					if e.status ~= "A" then
						return `{e.path}: promoted acceptance spec must be newly added`
					end
					local accRel = string.sub(e.path, #promPfx + 1)
					local srcPath = `{activePfx}acceptance/{accRel}`
					if baseTree[srcPath] ~= e.newBlob then
						return `{e.path}: promoted blob does not match {srcPath}`
					end
					if resultTree[srcPath] ~= nil then
						return `{e.path}: {srcPath} still present in active/`
					end
					handled = true
					break
				end
			end
		end
		if not handled then
			return `{e.path}: outside allowed bind delta`
		end
	end
	return nil
end

local function traceCommitMatches(traceText: string, finishSha: string): boolean
	local normalized = "\n" .. (string.gsub(traceText, "\r\n", "\n"))
	local commitHex = string.match(normalized, "\nCommit:[ \t]*([0-9a-fA-F]+)")
	if not commitHex or #commitHex < 7 then
		return false
	end
	return startsWith(string.lower(finishSha), string.lower(commitHex))
end

local function highestReviewVerdict(
	resultTree: trackerstate.Tree,
	donePrefix: string,
	readBlob: (string) -> string?
): string?
	local bestNum = 0
	local bestBlob: string? = nil
	for path, blob in resultTree do
		if startsWith(path, donePrefix) then
			local rel = string.sub(path, #donePrefix + 1)
			local digits = string.match(rel, "^final%-review%-(%d+)%.md$")
			if digits ~= nil then
				local n = tonumber(digits) or 0
				if n > bestNum then
					bestNum = n
					bestBlob = blob
				end
			end
		end
	end
	if bestBlob == nil then
		return nil
	end
	local text = readBlob(bestBlob)
	if text == nil then
		return nil
	end
	local v = string.match("\n" .. (string.gsub(text, "\r\n", "\n")), "\n[Vv]erdict:[ \t]*(%a+)")
	return if v then string.lower(v) else nil
end

-- Verifies whether `sha` is a valid sibling `./zn done` `Rxxxx: bind` 2-parent merge commit.
-- Fails closed on any git error or violated invariant.
function bindvet.vet(
	git: trackerstate.Git,
	sha: string,
	regAtParent: (ref: string) -> projects.Registry?
): (boolean, string?)
	-- 1. Exact 2 parents: `sha P1 P2`
	local okPar, parOut = git({ "rev-list", "--parents", "-n", "1", sha })
	if not okPar then
		return false, "could not read parents"
	end
	local parts: { string } = {}
	for tok in string.gmatch(parOut, "%x+") do
		table.insert(parts, tok)
	end
	if #parts ~= 3 then
		return false, "not a 2-parent merge commit"
	end
	local p1, p2 = parts[2], parts[3]

	-- 2. Bind commit message grammar + registered raftRoot from P1's registry
	local okMsg, rawMsg = git({ "log", "-1", "--format=%B", sha })
	if not okMsg then
		return false, "could not read commit message"
	end
	local msg = bindvet.parseMessage(rawMsg)
	if msg == nil then
		return false, "commit message is not a valid bind message"
	end
	local reg = regAtParent(p1)
	if reg == nil then
		return false, "registry at P1 could not be read"
	end
	local traceSuffix = `/rafts/done/{msg.raftId}/trace.md`
	local raftRoot = string.sub(msg.tracePath, 1, #msg.tracePath - #traceSuffix)
	local rootToHome: { [string]: string } = {}
	for _, proj in reg.projects do
		rootToHome[proj.root] = proj.home
	end
	if rootToHome[raftRoot] == nil then
		return false, `raft root {raftRoot} is not registered in P1`
	end

	-- 3. Active raft in P1 & P2, member verification, emergent member support
	local raftActiveDoc = `{raftRoot}/rafts/active/{msg.raftId}/{msg.raftId}.md`
	local okP1Raft, p1RaftText = git({ "show", `{p1}:{raftActiveDoc}` })
	if not okP1Raft then
		return false, `raft {msg.raftId} is not active in P1`
	end
	local okP2Raft = git({ "show", `{p2}:{raftActiveDoc}` })
	if not okP2Raft then
		return false, `raft {msg.raftId} is not active in P2`
	end
	local p1Issues = store.idList(store.frontOf(p1RaftText).issues)
	local msgSet: { [string]: boolean } = {}
	for _, id in msg.issueIds do
		msgSet[id] = true
	end
	local p1Set: { [string]: boolean } = {}
	for _, id in p1Issues do
		if not msgSet[id] then
			return false, `P1 raft member {id} missing from bind subject`
		end
		p1Set[id] = true
	end

	local memberRoots: { [string]: string } = {}
	local memberHomes: { [string]: string } = {}
	local memberTitles: { [string]: string } = {}
	for _, id in msg.issueIds do
		local foundRoot: string? = nil
		local foundText: string? = nil
		for _, proj in reg.projects do
			local docPath = `{proj.root}/issues/active/{id}/{id}.md`
			local okDoc, docText = git({ "show", `{p2}:{docPath}` })
			if okDoc then
				foundRoot = proj.root
				foundText = docText
				break
			end
		end
		if foundRoot == nil or foundText == nil then
			return false, `member {id} not active in P2`
		end
		local fm = store.frontOf(foundText)
		if fm.raft ~= msg.raftId then
			return false, `member {id} does not name raft {msg.raftId}`
		end
		if not p1Set[id] and fm.emergent ~= "true" then
			return false, `new member {id} is not an emergent member of {msg.raftId}`
		end
		memberRoots[id] = foundRoot
		memberHomes[id] = rootToHome[foundRoot]
		memberTitles[id] = if fm.title and fm.title ~= "" then fm.title else id
	end

	-- 4. Finished layer ancestors, post-finish commits/sync merges, trace Commit:, highest final-review Verdict:
	local okLog, logOut =
		git({ "log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", `{p1}..{p2}` })
	if not okLog or trim(logOut) == "" then
		return false, "empty or unreadable P1..P2 history"
	end
	type CommitInfo = { sha: string, parents: { string }, subject: string }
	local commits: { CommitInfo } = {}
	for _, line in string.split((string.gsub(logOut, "\r\n", "\n")), "\n") do
		if line ~= "" then
			local csha, parStr, subj = string.match(line, "^(%x+)\t([^\t]*)\t(.*)$")
			if not csha then
				return false, "malformed log line in P1..P2"
			end
			local cpars: { string } = {}
			for p in string.gmatch(parStr or "", "%x+") do
				table.insert(cpars, p)
			end
			table.insert(commits, { sha = csha, parents = cpars, subject = subj or "" })
		end
	end
	if #commits == 0 then
		return false, "no commits in P1..P2"
	end
	local wantSubjects: { string } = {}
	for i, id in msg.issueIds do
		wantSubjects[i] = stack.finishSubject(id, memberTitles[id])
	end
	if commits[1].subject ~= wantSubjects[1] or #commits[1].parents ~= 1 then
		return false, `first commit is not layer 1 finish commit ({wantSubjects[1]})`
	end
	local nextLayer = 2
	local lastFinishSha = commits[1].sha
	for i = 2, #commits do
		local c = commits[i]
		if nextLayer <= #wantSubjects and c.subject == wantSubjects[nextLayer] and #c.parents == 1 then
			lastFinishSha = c.sha
			nextLayer += 1
		elseif #c.parents == 1 then
			local okDiff, diffOut =
				git({ "diff-tree", "--no-commit-id", "--name-only", "-r", "--root", c.sha })
			if not okDiff then
				return false, `could not read post-finish commit {c.sha}`
			end
			local count = 0
			for _, p in string.split((string.gsub(diffOut, "\r\n", "\n")), "\n") do
				if p ~= "" then
					count += 1
					if not bindvet.isPostFinishPath(p, msg.raftId, msgSet) then
						return false, `post-finish commit {c.sha} touches disallowed path {p}`
					end
				end
			end
			if count == 0 then
				return false, `empty post-finish commit {c.sha}`
			end
		elseif #c.parents == 2 then
			local okAnc = git({ "merge-base", "--is-ancestor", c.parents[2], p1 })
			if not okAnc then
				return false, `side merge {c.sha} parent {c.parents[2]} is not an ancestor of P1`
			end
			local okMt, mtOut = git({ "merge-tree", "--write-tree", c.parents[1], c.parents[2] })
			if not okMt then
				return false, `sync merge {c.sha} did not merge cleanly`
			end
			local mt = string.match(mtOut, "^(%x+)")
			if not mt then
				return false, `could not parse merge-tree for {c.sha}`
			end
			local okExtra, extraOut = git({ "diff-tree", "-r", "--name-only", mt, c.sha })
			if not okExtra then
				return false, `could not diff sync merge {c.sha}`
			end
			for _, p in string.split((string.gsub(extraOut, "\r\n", "\n")), "\n") do
				if p ~= "" and not bindvet.isPostFinishPath(p, msg.raftId, msgSet) then
					return false, `sync merge {c.sha} carries disallowed extra path {p}`
				end
			end
		else
			return false, `commit {c.sha} has unsupported parent count {#c.parents}`
		end
	end
	if nextLayer <= #wantSubjects then
		return false, `missing finish commit for {msg.issueIds[nextLayer]}`
	end

	-- 5. Mechanical merge M = merge-tree(P1, P2), diff M..sha, trace.md & final-review verdict
	local okM, mOut = git({ "merge-tree", "--write-tree", p1, p2 })
	if not okM then
		return false, "P1 and P2 do not merge cleanly"
	end
	local mTree = string.match(mOut, "^(%x+)")
	if not mTree then
		return false, "could not parse merge-tree SHA"
	end
	local okRaw, rawDiff = git({ "diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", mTree, sha })
	if not okRaw then
		return false, "could not diff M..sha"
	end
	local entries, parseErr = trackerstate.parseRaw(rawDiff)
	if entries == nil then
		return false, parseErr or "could not parse raw diff"
	end
	local okBase, baseOut = git({ "ls-tree", "-r", "--full-tree", mTree })
	local okRes, resOut = git({ "ls-tree", "-r", "--full-tree", sha })
	if not okBase or not okRes then
		return false, "could not list M or sha trees"
	end
	local baseTree = trackerstate.parseTree(baseOut)
	local resultTree = trackerstate.parseTree(resOut)
	local function readBlob(blob: string): string?
		local okRead, text = git({ "cat-file", "blob", blob })
		return if okRead then text else nil
	end
	local traceBlob = resultTree[msg.tracePath]
	if traceBlob == nil then
		return false, `missing trace file {msg.tracePath} in sha`
	end
	local traceText = readBlob(traceBlob)
	if traceText == nil or not traceCommitMatches(traceText, lastFinishSha) then
		return false, `trace.md Commit: does not match last finish commit {lastFinishSha}`
	end
	local doneRaftPrefix = `{raftRoot}/rafts/done/{msg.raftId}/`
	local revVerdict = highestReviewVerdict(resultTree, doneRaftPrefix, readBlob)
	if revVerdict == nil or revVerdict ~= msg.verdict then
		return false, `highest final-review verdict does not match {msg.verdict}`
	end
	local deltaErr =
		bindvet.judgeDelta(entries, baseTree, resultTree, readBlob, msg, raftRoot, memberRoots, memberHomes)
	if deltaErr ~= nil then
		return false, deltaErr
	end
	return true, nil
end

return bindvet
