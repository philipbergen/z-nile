--!strict
-- Pure planning, eligibility, path-exclusion, and empty-start rules for `./zn salvage <R-id> --from <stopped-R-id>`.
-- Zero fs, git, or process calls; uses `store`'s pure frontmatter readers.
local store = require("./store")

local salvageplan = {}

export type StopMember = { id: string, beforeDoc: string?, afterDoc: string? }
export type StopInfo = {
	raftId: string,
	members: { string },
	raised: { [string]: string },
	unraised: { string },
	deps: { [string]: { string } },
}
export type Eligibility = { eligible: boolean, reason: string? }
export type TargetMember = {
	id: string,
	position: number,
	branch: string,
	finished: boolean,
	hasWork: boolean,
	fromBranch: string?,
	fromFinishSha: string?,
}
export type StepAction = "skip-finished" | "salvage" | "stop-blocked" | "stop-uneligible"
export type Step = {
	id: string,
	position: number,
	branch: string,
	action: StepAction,
	fromBranch: string?,
	fromSha: string?,
	reason: string?,
}
export type Plan = {
	steps: { Step },
	salvageCount: number,
	allFinished: boolean,
	refusal: string?,
}

-- Parses a `<stopped-R-id>` stop commit (`beforeRaftDoc` at `<stop>^`, `afterRaftDoc` at `<stop>`) and each
-- pre-stop member's doc before and after the stop. Refuses plain stops, non-stop commits, and missing docs.
function salvageplan.parseStopCommit(
	raftId: string,
	subject: string,
	beforeRaftDoc: string?,
	afterRaftDoc: string?,
	members: { StopMember }
): (StopInfo?, string?)
	local stopPrefix = `tracker: stop {raftId} `
	if string.sub(subject, 1, #stopPrefix) ~= stopPrefix then
		return nil, `{raftId} was not stopped with a raise (newest commit: {subject})`
	end
	if not beforeRaftDoc or not afterRaftDoc then
		return nil, `{raftId}'s stop commit is missing {raftId}.md before or after the stop`
	end
	local beforeFront = store.frontOf(beforeRaftDoc)
	local afterFront = store.frontOf(afterRaftDoc)
	local beforeIds = store.idList(beforeFront.issues)
	local afterIds = store.idList(afterFront.issues)
	if #beforeIds == 0 then
		return nil, `{raftId}'s stop commit had no members before the stop`
	end
	if #afterIds ~= 0 then
		return nil, `{raftId} was not emptied on stop (plain stop, not a final-review raise stop)`
	end

	local byId: { [string]: StopMember } = {}
	for _, m in members do
		byId[m.id] = m
	end

	local raised: { [string]: string } = {}
	local unraised: { string } = {}
	local deps: { [string]: { string } } = {}
	for _, id in beforeIds do
		local m = byId[id]
		if not m or not m.beforeDoc or not m.afterDoc then
			return nil, `{raftId}'s stop commit is missing {id}.md before or after the stop`
		end
		local bFront = store.frontOf(m.beforeDoc)
		local aFront = store.frontOf(m.afterDoc)
		deps[id] = store.idList(bFront.depends_on)
		if aFront.design == "draft" then
			raised[id] = aFront.risk or "normal"
		else
			table.insert(unraised, id)
		end
	end

	if next(raised) == nil then
		return nil, `{raftId}'s stop commit reset no member to design: draft (not a final-review raise stop)`
	end

	return {
		raftId = raftId,
		members = beforeIds,
		raised = raised,
		unraised = unraised,
		deps = deps,
	},
		nil
end

-- Returns the lowest-id raised ticket reachable from `id` through `deps`, or nil. Cycle-safe.
function salvageplan.dependsOnRaised(
	id: string,
	raised: { [string]: string },
	deps: { [string]: { string } }
): string?
	local visited: { [string]: boolean } = {}
	local best: string? = nil
	local function visit(cur: string)
		if visited[cur] then
			return
		end
		visited[cur] = true
		local depList: { string } = deps[cur] or ({} :: { string })
		for _, dep in depList do
			if raised[dep] ~= nil then
				if best == nil or dep < best then
					best = dep
				end
			end
			visit(dep)
		end
	end
	visit(id)
	return best
end

local function mergeDeps(
	base: { [string]: { string } },
	extra: { [string]: { string } }?
): { [string]: { string } }
	local out: { [string]: { string } } = {}
	for k, list in base do
		out[k] = table.clone(list)
	end
	if extra then
		for k, list in extra do
			local merged = out[k] or {}
			for _, dep in list do
				if not table.find(merged, dep) then
					table.insert(merged, dep)
				end
			end
			out[k] = merged
		end
	end
	return out
end

-- Classifies whether `id` is an eligible unraised sibling from `stop` given merged dependency edges.
function salvageplan.classify(id: string, stop: StopInfo, extraDeps: { [string]: { string } }?): Eligibility
	if not table.find(stop.members, id) then
		return { eligible = false, reason = `{id} is not a member of {stop.raftId}` }
	end
	if stop.raised[id] ~= nil then
		return { eligible = false, reason = `{id} was raised to {stop.raised[id]} in {stop.raftId}` }
	end
	local merged = mergeDeps(stop.deps, extraDeps)
	local blocker = salvageplan.dependsOnRaised(id, stop.raised, merged)
	if blocker then
		return { eligible = false, reason = `{id} depends on raised ticket {blocker}` }
	end
	return { eligible = true }
end

-- Plans layer-by-layer salvage for `toRaftId` in target layer order.
function salvageplan.plan(
	toRaftId: string,
	stop: StopInfo,
	targets: { TargetMember },
	extraDeps: { [string]: { string } }?
): Plan
	local steps: { Step } = {}
	local firstStop: Step? = nil
	local salvageAfterStop: Step? = nil
	local salvageCount = 0
	local hasEligible = false
	local allEligibleFinished = true

	for _, target in targets do
		local elig = salvageplan.classify(target.id, stop, extraDeps)
		if elig.eligible then
			hasEligible = true
		end
		local step: Step
		if target.finished then
			step = {
				id = target.id,
				position = target.position,
				branch = target.branch,
				action = "skip-finished",
				fromBranch = target.fromBranch,
				fromSha = target.fromFinishSha,
			}
		elseif target.hasWork then
			if elig.eligible then
				allEligibleFinished = false
			end
			step = {
				id = target.id,
				position = target.position,
				branch = target.branch,
				action = "stop-blocked",
				reason = `{target.branch} already has unfinished worker commits (finish or reset it before salvaging)`,
			}
		elseif not elig.eligible then
			step = {
				id = target.id,
				position = target.position,
				branch = target.branch,
				action = "stop-uneligible",
				reason = elig.reason,
			}
		elseif not target.fromFinishSha or target.fromFinishSha == "" then
			allEligibleFinished = false
			step = {
				id = target.id,
				position = target.position,
				branch = target.branch,
				action = "stop-uneligible",
				reason = `{target.id} has no verified finished layer in {stop.raftId}`,
			}
		else
			allEligibleFinished = false
			step = {
				id = target.id,
				position = target.position,
				branch = target.branch,
				action = "salvage",
				fromBranch = target.fromBranch,
				fromSha = target.fromFinishSha,
			}
		end
		table.insert(steps, step)
		if not firstStop then
			if step.action == "stop-blocked" or step.action == "stop-uneligible" then
				firstStop = step
			elseif step.action == "salvage" then
				salvageCount += 1
			end
		elseif step.action == "salvage" and not salvageAfterStop then
			salvageAfterStop = step
		end
	end

	if #targets == 0 then
		return { steps = steps, salvageCount = 0, allFinished = false, refusal = `{toRaftId} has no members` }
	end
	if not hasEligible then
		local reasons: { string } = {}
		for _, s in steps do
			table.insert(reasons, `{s.id}: {s.reason or "not eligible"}`)
		end
		return {
			steps = steps,
			salvageCount = 0,
			allFinished = false,
			refusal = `no member of {toRaftId} can be salvaged from {stop.raftId}: {table.concat(
				reasons,
				"; "
			)}`,
		}
	end
	if salvageCount == 0 and firstStop and (firstStop :: Step).action == "stop-blocked" then
		return {
			steps = steps,
			salvageCount = 0,
			allFinished = false,
			refusal = (firstStop :: Step).reason,
		}
	end
	if salvageCount == 0 and salvageAfterStop then
		local blocker = firstStop :: Step
		local blocked = salvageAfterStop :: Step
		return {
			steps = steps,
			salvageCount = 0,
			allFinished = false,
			refusal = `cannot salvage {blocked.branch} ({blocked.id}) past unfinished non-salvageable layer {blocker.branch} ({blocker.id}: {blocker.reason or "not eligible"}). Finish {blocker.id} first, then rerun ./zn salvage {toRaftId} --from {stop.raftId}`,
		}
	end
	if salvageCount == 0 and allEligibleFinished then
		return { steps = steps, salvageCount = 0, allFinished = true, refusal = nil }
	end
	if salvageCount == 0 then
		local why = if firstStop then (firstStop :: Step).reason else nil
		return {
			steps = steps,
			salvageCount = 0,
			allFinished = false,
			refusal = `no layer of {toRaftId} could be salvaged from {stop.raftId}: {why or "missing finished layer"}`,
		}
	end
	return { steps = steps, salvageCount = salvageCount, allFinished = false, refusal = nil }
end

-- True when `path` belongs to the old stopped raft, another issue, or this issue's sequestered files.
function salvageplan.isExcludedPath(
	path: string,
	fromRaftId: string,
	issueId: string,
	roots: { string }
): boolean
	for _, root in roots do
		local prefix = root .. "/"
		if string.sub(path, 1, #prefix) == prefix then
			local rel = string.sub(path, #prefix + 1)
			local oldBacklog = `rafts/{fromRaftId}/`
			local oldActive = `rafts/active/{fromRaftId}/`
			if
				string.sub(rel, 1, #oldBacklog) == oldBacklog
				or string.sub(rel, 1, #oldActive) == oldActive
			then
				return true
			end
			local stateIssue, rest = string.match(rel, "^issues/active/([fdc]%d%d%d%d)/(.*)$")
			if not stateIssue then
				stateIssue, rest = string.match(rel, "^issues/done/([fdc]%d%d%d%d)/(.*)$")
			end
			if not stateIssue then
				stateIssue, rest = string.match(rel, "^issues/([fdc]%d%d%d%d)/(.*)$")
			end
			if stateIssue then
				if stateIssue ~= issueId then
					return true
				end
				if rest == "check.sh" or string.sub(rest :: string, 1, #"acceptance/") == "acceptance/" then
					return true
				end
				return false
			end
		end
	end
	return false
end

-- True iff the layer holds only a single empty `tracker: start <toRaftId> ...` commit with zero changed files.
function salvageplan.isEmptyStartOnly(
	count: number,
	subject: string,
	diffFiles: { string },
	toRaftId: string
): boolean
	if count ~= 1 or #diffFiles ~= 0 then
		return false
	end
	local exact = `tracker: start {toRaftId}`
	return subject == exact or string.sub(subject, 1, #exact + 1) == exact .. " "
end

return salvageplan
