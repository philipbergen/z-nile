--!strict
-- Pure decision logic and PR JSON parsing for `./zn worktree-prune --all-merged` (c0610).
local serde = require("@lune/serde")

local worktreeprune = {}

export type NamedContext = {
	name: string,
	path: string,
	branch: string,
	head: string,
	isCurrent: boolean,
	clean: boolean,
	isAncestorOfBase: boolean,
	cherryAllApplied: boolean,
	originBranchCount: number?,
	upstreamGone: boolean,
	mergedViaMergeCommit: boolean,
	landedOnBranch: boolean,
	originIsGitHub: boolean,
	ghOpenOk: boolean,
	hasOpenPR: boolean,
	prState: string?,
	prHeadOid: string?,
	lastActivity: number?,
	now: number,
}

export type Decision = {
	action: "remove" | "keep" | "skip",
	reason: string,
}

export type PrEntry = {
	headRefName: string,
	headRefOid: string,
	state: string,
}

export type ReflogEntry = {
	oid: string,
	msg: string,
}

local SEVEN_DAYS_SECONDS = 604800

local function hasPrefix(s: string, prefix: string): boolean
	return string.sub(s, 1, #prefix) == prefix
end

-- Returns true for standing worktrees that --all-merged must never remove.
function worktreeprune.isStanding(name: string): boolean
	return name == "watch-net" or name == "zn-dispatch" or hasPrefix(name, ".approve-")
end

-- Returns true for prep-*, capture-*, or raft-* workflow worktrees/branches.
function worktreeprune.isWorkflowName(name: string, branch: string): boolean
	for _, s in { name, branch } do
		if hasPrefix(s, "prep-") or hasPrefix(s, "capture-") or hasPrefix(s, "raft-") then
			return true
		end
	end
	return false
end

-- Parses `gh pr list --json headRefName,headRefOid,state` output into typed PR entries.
function worktreeprune.parsePrList(jsonText: string): ({ PrEntry }?, string?)
	local ok, decoded = pcall(serde.decode, "json" :: "json", jsonText)
	if not ok or type(decoded) ~= "table" then
		return nil, "invalid PR list JSON"
	end
	local arr = decoded :: { any }
	local out: { PrEntry } = {}
	for i = 1, #arr do
		local item = arr[i]
		if type(item) ~= "table" then
			return nil, "malformed PR list element"
		end
		local t = item :: { [string]: any }
		table.insert(out, {
			headRefName = if type(t.headRefName) == "string" then t.headRefName else "",
			headRefOid = if type(t.headRefOid) == "string" then t.headRefOid else "",
			state = if type(t.state) == "string" then string.upper(t.state) else "",
		})
	end
	return out, nil
end

local function isAuthoredAction(msg: string): boolean
	return hasPrefix(msg, "commit:")
		or hasPrefix(msg, "commit (amend):")
		or hasPrefix(msg, "cherry-pick:")
		or hasPrefix(msg, "rebase")
end

-- Pure reflog classifier for R9 landedOnBranch. `entries` is newest-first (@{0} at index 1).
function worktreeprune.classifyLandedReflog(
	head: string,
	entries: { ReflogEntry },
	isAncestorFn: (string, string) -> boolean
): boolean
	if head == "" or #entries == 0 then
		return false
	end
	local oldest = entries[#entries]
	if not hasPrefix(oldest.msg, "branch: Created") or oldest.oid == head then
		return false
	end
	local e0 = entries[1]
	if e0.oid ~= head then
		return false
	end
	if isAuthoredAction(e0.msg) then
		return true
	end
	if #head == 40 and string.match(head, "^[0-9a-f]+$") ~= nil and e0.msg == `reset: moving to {head}` then
		if #entries < 2 then
			return false
		end
		local oidAt1 = entries[2].oid
		local targetMsg: string? = nil
		for idx = 2, #entries do
			local m = entries[idx].msg
			if hasPrefix(m, "merge ") or hasPrefix(m, "merge:") then
				continue
			end
			targetMsg = m
			break
		end
		if targetMsg ~= nil and isAuthoredAction(targetMsg) then
			return head == oidAt1 or not isAncestorFn(head, oidAt1)
		end
	end
	return false
end

-- Evaluates R8 safety invariants strictly before R9 eligibility rules.
function worktreeprune.decideNamed(ctx: NamedContext): Decision
	if ctx.isCurrent then
		return { action = "skip", reason = "it is the current directory" }
	end
	if worktreeprune.isStanding(ctx.name) then
		return { action = "keep", reason = "standing worktree" }
	end
	if not ctx.clean then
		return { action = "keep", reason = "dirty working tree" }
	end
	if ctx.originIsGitHub and not ctx.ghOpenOk then
		return { action = "keep", reason = "could not verify PR state" }
	end
	if ctx.branch ~= "" and ctx.hasOpenPR then
		return { action = "keep", reason = "open PR" }
	end

	local prMatchesHead = ctx.branch ~= ""
		and ctx.head ~= ""
		and (ctx.prState == "MERGED" or ctx.prState == "CLOSED")
		and ctx.prHeadOid == ctx.head
	local pushed = ctx.isAncestorOfBase
		or ctx.cherryAllApplied
		or (ctx.branch ~= "" and ctx.originBranchCount == 0)
		or prMatchesHead
	if not pushed then
		return { action = "keep", reason = "unpushed commits" }
	end

	if ctx.branch ~= "" and worktreeprune.isWorkflowName(ctx.name, ctx.branch) then
		if ctx.originIsGitHub and prMatchesHead and ctx.prState == "MERGED" then
			return { action = "remove", reason = "merged" }
		end
		if ctx.originIsGitHub and prMatchesHead and ctx.prState == "CLOSED" then
			return { action = "remove", reason = "closed PR" }
		end
		if ctx.cherryAllApplied then
			return { action = "remove", reason = "merged" }
		end
		if ctx.mergedViaMergeCommit then
			return { action = "remove", reason = "merged" }
		end
		if ctx.isAncestorOfBase and (ctx.upstreamGone or ctx.landedOnBranch) then
			return { action = "remove", reason = "merged" }
		end
	end

	if ctx.lastActivity ~= nil and (ctx.now - ctx.lastActivity) > SEVEN_DAYS_SECONDS then
		return { action = "remove", reason = "stale scratch >7d" }
	end

	return { action = "keep", reason = "active worktree" }
end

return worktreeprune
