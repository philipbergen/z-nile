--!strict
-- Tracker CLI command `worktree-prune`, split from z-nile/engine/main.luau (c0441), extended for --all-merged (c0610).
local cliLib = require("../cli")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local process = require("@lune/process")
local projects = require("../projects")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local worktreeprune = require("../worktreeprune")

local USAGE = "usage: worktree-prune [--all-merged]"

local function resolveHere(): string
	local rel = gitroot.hereDir()
	if rel ~= "" then
		local top = process.env.ZN_TOP
		if not top or top == "" then
			local p = sh.run("pwd", { "-P" })
			top = if p.ok then sh.trim(p.stdout) else ""
		end
		if top and top ~= "" then
			local callerDir = `{top}/{rel}`
			if fs.isDir(callerDir) then
				local r = sh.run("git", { "-C", callerDir, "rev-parse", "--show-toplevel" })
				if r.ok then
					local out = sh.trim(r.stdout)
					if out ~= "" then
						return out
					end
				end
			end
		end
	end
	return sh.git({ "rev-parse", "--show-toplevel" })
end

local function isAncestor(root: string, anc: string, desc: string): boolean
	if anc == "" or desc == "" then
		return false
	end
	return sh.run("git", { "-C", root, "merge-base", "--is-ancestor", anc, desc }).ok
end

local function checkCherry(root: string, base: string, head: string): boolean
	if head == "" then
		return false
	end
	local r = sh.run("git", { "-C", root, "cherry", base, head })
	if not r.ok then
		return false
	end
	local minus, plus = 0, 0
	for line in string.gmatch(r.stdout, "[^\n]+") do
		if string.sub(line, 1, 2) == "- " then
			minus += 1
		elseif string.sub(line, 1, 2) == "+ " then
			plus += 1
		end
	end
	return minus >= 1 and plus == 0
end

local function checkMergedViaMerge(root: string, base: string, head: string, isAnc: boolean): boolean
	if not isAnc or head == "" then
		return false
	end
	local r = sh.run("git", { "-C", root, "rev-list", "--merges", "--parents", `{head}..{base}` })
	if not r.ok then
		return false
	end
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local parts = string.split(line, " ")
		if #parts >= 3 then
			if not isAncestor(root, head, parts[2]) then
				for j = 3, #parts do
					if isAncestor(root, head, parts[j]) then
						return true
					end
				end
			end
		end
	end
	return false
end

local function checkLandedReflog(root: string, branch: string, head: string): boolean
	if branch == "" or head == "" then
		return false
	end
	local r = sh.run("git", { "-C", root, "log", "-g", "--format=%H%x09%gs", `refs/heads/{branch}` })
	if not r.ok then
		return false
	end
	local entries: { worktreeprune.ReflogEntry } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local oid, msg = string.match(line, "^([^\t]+)\t(.*)$")
		if oid and msg then
			table.insert(entries, { oid = oid, msg = msg })
		end
	end
	return worktreeprune.classifyLandedReflog(head, entries, function(a: string, b: string): boolean
		return isAncestor(root, a, b)
	end)
end

local function readMtime(path: string): number?
	local ok, meta = pcall(fs.metadata, path)
	if not ok or not meta or not meta.modifiedAt then
		return nil
	end
	return meta.modifiedAt.unixTimestamp
end

local function readLastActivity(wtPath: string): number?
	local ctRes = sh.run("git", { "-C", wtPath, "log", "-1", "--format=%ct", "HEAD" })
	local ct = if ctRes.ok then tonumber(sh.trim(ctRes.stdout)) else nil
	if not ct then
		return nil
	end
	local gdRes = sh.run("git", { "-C", wtPath, "rev-parse", "--git-dir" })
	if not gdRes.ok then
		return nil
	end
	local gd = sh.trim(gdRes.stdout)
	if gd == "" then
		return nil
	end
	local absGd = if string.sub(gd, 1, 1) == "/" then gd else `{wtPath}/{gd}`
	local dirMtime = readMtime(wtPath)
	local headMtime = readMtime(`{absGd}/HEAD`)
	local indexMtime = readMtime(`{absGd}/index`)
	if not dirMtime or not headMtime or not indexMtime then
		return nil
	end
	return math.max(ct, dirMtime, headMtime, indexMtime)
end

local function fetchOpenPRs(root: string): (boolean, { [string]: boolean })
	local r = process.exec(
		"gh",
		{ "pr", "list", "--state", "open", "--limit", "500", "--json", "headRefName,headRefOid,state" },
		{ cwd = root }
	)
	if not r.ok then
		return false, {}
	end
	local list, err = worktreeprune.parsePrList(r.stdout)
	if not list or err ~= nil or #list >= 500 then
		return false, {}
	end
	local openSet: { [string]: boolean } = {}
	for _, pr in list do
		if pr.state == "OPEN" and pr.headRefName ~= "" then
			openSet[pr.headRefName] = true
		end
	end
	return true, openSet
end

local function fetchBranchPR(root: string, branch: string, head: string): (boolean, boolean, string?, string?)
	local r = process.exec("gh", {
		"pr",
		"list",
		"--head",
		branch,
		"--state",
		"all",
		"--limit",
		"10",
		"--json",
		"headRefName,headRefOid,state",
	}, { cwd = root })
	if not r.ok then
		return false, false, nil, nil
	end
	local list, err = worktreeprune.parsePrList(r.stdout)
	if not list or err ~= nil then
		return false, false, nil, nil
	end
	local bestState: string? = nil
	local bestOid: string? = nil
	for _, pr in list do
		if pr.state == "OPEN" then
			return true, true, "OPEN", pr.headRefOid
		end
		if pr.headRefOid == head and head ~= "" then
			if pr.state == "MERGED" then
				bestState, bestOid = "MERGED", pr.headRefOid
			elseif pr.state == "CLOSED" and bestState ~= "MERGED" then
				bestState, bestOid = "CLOSED", pr.headRefOid
			end
		elseif bestState == nil then
			bestState, bestOid = pr.state, pr.headRefOid
		end
	end
	return true, false, bestState, bestOid
end

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	if #pos > 0 then
		cliLib.fail(USAGE)
	end
	local allMerged = false
	for k in opts do
		if k == "--all-merged" then
			allMerged = true
		else
			cliLib.fail(USAGE)
		end
	end

	local root = gitroot.mainRoot()
	sh.run("git", { "worktree", "prune" })
	if gitroot.hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "--prune", "origin" })
	end
	local base = if sh.run("git", { "show-ref", "--verify", "--quiet", "refs/remotes/origin/main" }).ok
		then "origin/main"
		else "main"
	local here = resolveHere()
	local prefix = root .. "/.worktree/"
	local failed = false
	-- a raft is finished when it is in done/ under any project root of the base branch (c0114)
	local baseReg, regErr = projects.at(base, root)
	if not baseReg then
		cliLib.fail(`worktree-prune: {regErr}`) -- prune nothing rather than guess which rafts are done (c0114)
	end
	local doneRoots: { string } = projects.allRoots(baseReg :: projects.Registry)
	local function isDone(name: string): boolean
		for _, r in doneRoots do
			if sh.git({ "-C", root, "ls-tree", "-d", base, `{r}/rafts/done/{name}` }) ~= "" then
				return true
			end
		end
		return false
	end

	local originIsGitHub = false
	local ghOpenOk = true
	local openPRs: { [string]: boolean } = {}
	local now = os.time()
	if allMerged then
		originIsGitHub = gitroot.onGitHub()
		if originIsGitHub then
			ghOpenOk, openPRs = fetchOpenPRs(root)
		end
	end

	for _, w in gitroot.worktrees() do
		local name = if string.sub(w.path, 1, #prefix) == prefix then string.sub(w.path, #prefix + 1) else nil
		if name and not string.find(name, "/", 1, true) then
			if not string.match(name, "^R%d%d%d%d$") then
				if not allMerged then
					print(`kept {w.path} (named worktree: remove it when its PR has merged)`)
				else
					local branch = w.branch or ""
					local isCurrent = w.path == here
					local standing = worktreeprune.isStanding(name)
					local clean = false
					local head = ""
					local isAnc = false
					local cherryOk = false
					local originCount: number? = nil
					local upstreamGone = false
					local mergedCommit = false
					local landedReflog = false
					local wtGhOk = ghOpenOk
					local hasOpen = branch ~= "" and openPRs[branch] == true
					local prState: string? = nil
					local prOid: string? = nil
					local lastAct: number? = nil

					if not isCurrent and not standing then
						local st =
							sh.run("git", { "--no-optional-locks", "-C", w.path, "status", "--porcelain" })
						clean = st.ok and st.stdout == ""
						if clean and (not originIsGitHub or ghOpenOk) and not hasOpen then
							local hRes = sh.run("git", { "-C", w.path, "rev-parse", "HEAD" })
							head = if hRes.ok then sh.trim(hRes.stdout) else ""
							isAnc = isAncestor(root, head, base)
							cherryOk = checkCherry(root, base, head)
							if branch ~= "" then
								if
									sh.run("git", {
										"-C",
										root,
										"show-ref",
										"--verify",
										"--quiet",
										`refs/remotes/origin/{branch}`,
									}).ok
								then
									local cRes = sh.run("git", {
										"-C",
										root,
										"rev-list",
										"--count",
										`refs/remotes/origin/{branch}..{head}`,
									})
									if cRes.ok then
										originCount = tonumber(sh.trim(cRes.stdout))
									end
								end
								local trRes = sh.run("git", {
									"-C",
									root,
									"for-each-ref",
									"--format=%(upstream:track)",
									`refs/heads/{branch}`,
								})
								upstreamGone = trRes.ok and sh.trim(trRes.stdout) == "[gone]"
								mergedCommit = checkMergedViaMerge(root, base, head, isAnc)
								landedReflog = checkLandedReflog(root, branch, head)
								local locallyMerged = cherryOk
									or mergedCommit
									or (isAnc and (upstreamGone or landedReflog))
								if
									originIsGitHub
									and worktreeprune.isWorkflowName(name, branch)
									and not locallyMerged
								then
									local okB, openB, stB, oidB = fetchBranchPR(root, branch, head)
									if not okB then
										wtGhOk = false
									else
										if openB then
											hasOpen = true
										end
										prState, prOid = stB, oidB
									end
								end
							end
							lastAct = readLastActivity(w.path)
						end
					end

					local d = worktreeprune.decideNamed({
						name = name,
						path = w.path,
						branch = branch,
						head = head,
						isCurrent = isCurrent,
						clean = clean,
						isAncestorOfBase = isAnc,
						cherryAllApplied = cherryOk,
						originBranchCount = originCount,
						upstreamGone = upstreamGone,
						mergedViaMergeCommit = mergedCommit,
						landedOnBranch = landedReflog,
						originIsGitHub = originIsGitHub,
						ghOpenOk = wtGhOk,
						hasOpenPR = hasOpen,
						prState = prState,
						prHeadOid = prOid,
						lastActivity = lastAct,
						now = now,
					})
					if d.action == "skip" then
						print(`skipped {w.path} ({d.reason})`)
					elseif d.action == "keep" then
						print(`kept {w.path} ({d.reason})`)
					else
						local r = sh.run("git", { "-C", root, "worktree", "remove", w.path })
						if r.ok then
							if branch ~= "" then
								sh.git({ "-C", root, "branch", "-D", branch })
							end
							print(`removed {w.path} ({d.reason})`)
						else
							stdio.ewrite(`kept {w.path}: {sh.trim(r.stderr)}\n`)
							failed = true
						end
					end
				end
			elseif isDone(name) then
				-- finished: the raft is in done/ on the base branch, whatever merge strategy landed it
				if w.path == here then
					print(`skipped {w.path} (it is the current directory)`)
				else
					local r = sh.run("git", { "-C", root, "worktree", "remove", w.path })
					if r.ok then
						if w.branch then
							sh.git({ "-C", root, "branch", "-D", w.branch })
						end
						print(`removed {w.path}`)
					else
						stdio.ewrite(`kept {w.path}: {sh.trim(r.stderr)}\n`)
						failed = true
					end
				end
			end
		end
	end
	-- worktrees belong under .worktree/: flag (never move or remove) any other than the main checkout
	for _, w in gitroot.worktrees() do
		if w.path ~= root and string.sub(w.path, 1, #prefix) ~= prefix then
			stdio.ewrite(
				`warning: {w.path} is outside .worktree/: move it with git worktree move, or remove it\n`
			)
		end
	end
	if failed then
		process.exit(1)
	end
end
