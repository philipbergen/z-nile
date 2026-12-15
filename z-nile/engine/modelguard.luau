--!strict
-- f0459: the lifecycle model guard. From an interactive agy or agent session, the four commands that record an activity
-- (`status <id> preparing`, `status <id> prepared`, `commit` and `finish`) refuse when the model the session file names
-- is not the model `./zn model <activity> --for <id>` prints for that activity, or when that file cannot be read. Every
-- other CLI's session, a dispatched step and a terminal with no AI session run them as before. Pure: the facts are
-- gathered at the edge (modelcmd.guard) and this answers nil or the refusal. A check of the environment, not a lock:
-- the person's ZN_CLI and ZN_DISPATCH are outside it (AGENTS.md).
local models = require("./models")

local modelguard = {}

-- The activity each guarded command records, by command key. The key is the command, the kind of item it names and,
-- for a commit, what it records: a commit that adds a final review's file records that review; any other code-review
-- commit is the answer to it (its refute file, a fix, the trace), which is the writer's.
modelguard.ACTIVITY = {
	["status-preparing"] = "design",
	["status-prepared"] = "design",
	["status-raft-preparing"] = "raft",
	["status-raft-prepared"] = "raft",
	["commit-build"] = "code",
	["commit-deliver"] = "code",
	["commit-final-review"] = "final-review",
	["commit-code-review"] = "final-answer",
	finish = "code",
} :: { [string]: string }

-- How a refusal names the command.
local LABEL: { [string]: string } = {
	["status-preparing"] = "status preparing",
	["status-prepared"] = "status prepared",
	["status-raft-preparing"] = "status preparing",
	["status-raft-prepared"] = "status prepared",
	["commit-build"] = "commit",
	["commit-deliver"] = "commit",
	["commit-final-review"] = "commit",
	["commit-code-review"] = "commit",
	finish = "finish",
}

-- The id `./zn dispatch` takes for `activity`: the raft for a raft's step (z-raft, z-code, a raft or final review),
-- else the item itself. An answer, trace or fix takes its writer's step (models.writerOf, the one map).
function modelguard.target(activity: string, id: string, raft: string?): string
	local step = models.DISPATCH_STEP[models.writerOf(activity)]
	if step ~= nil and step.raft and raft ~= nil and raft ~= "" then
		return raft
	end
	return id
end

-- The command that runs `activity` for `id` headless on `cli` (agy when omitted), on the model the activity needs
-- (models.DISPATCH_STEP).
function modelguard.dispatchLine(activity: string, id: string, raft: string?, cli: string?): string
	local step = models.DISPATCH_STEP[models.writerOf(activity)]
	if step == nil then
		error(`{activity} has no dispatch step`, 0)
	end
	local which = if cli ~= nil and cli ~= "" then cli else "agy"
	local mode = if step.mode then ` --mode {step.mode}` else ""
	return `./zn dispatch {step.step} {modelguard.target(activity, id, raft)}{mode} --cli {which}`
end

-- The command that gives back the claim a dispatched step must take itself (z-design and z-raft claim first), or nil
-- when the activity's step claims nothing.
function modelguard.giveBack(activity: string, id: string, raft: string?): string?
	local step = models.DISPATCH_STEP[models.writerOf(activity)]
	if step == nil then
		return nil
	end
	local target = modelguard.target(activity, id, raft)
	if step.step == "z-design" then
		return `./zn status {target} new`
	elseif step.step == "z-raft" then
		return `./zn release {target}`
	end
	return nil
end

-- The stem of the final review a commit adds (`final-review-NNN`), from `git status --porcelain --untracked-files=all`
-- before the commit stages: a new file (`??`) or one already added (`A`). nil when it adds none.
function modelguard.addedReview(porcelain: string): string?
	for line in string.gmatch(porcelain, "[^\n]+") do
		local state, path = string.match(line, "^(..) (.+)$")
		if (state == "??" or state == "A " or state == "AM") and path ~= nil then
			local stem = string.match(path, "(final%-review%-%d%d%d)%.md$")
			if stem then
				return stem
			end
		end
	end
	return nil
end

-- The model the dispatcher recorded for the final review `stem` of `raft` (the row it appended to the author's measure
-- buffer, dispatcher.luau, phase code-review), or nil when no such row is pending.
function modelguard.recordedModel(lines: { { [string]: any } }, raft: string, stem: string): string?
	local found: string? = nil
	for _, l in lines do
		-- the subject is the stem, and a same-model note after it when the reviewer ran on the writer's model
		local subject = if type(l.subject) == "string" then l.subject else ""
		local named = subject == stem or string.sub(subject, 1, #stem + 1) == `{stem} `
		if l.kind == "row" and l.phase == "code-review" and l.id == raft and named then
			found = l.model
		end
	end
	return found
end

export type Facts = {
	command: string, -- a key of modelguard.ACTIVITY
	id: string, -- the item `./zn model --for` takes: the issue for status and a layer's commits and finish, else the raft
	raft: string?, -- the raft the item is in
	cli: string?, -- modelcmd.cliOf's answer
	clash: string?, -- cliOf's problem when agy's variable is one of several set (nil otherwise)
	dispatched: boolean, -- ZN_DISPATCH is set
	session: string?, -- the transcript's model (modelcmd.sessionModel)
	sessionWhy: string?, -- why it cannot be read
	expected: string?, -- the model modelcmd.expected resolves for the activity at the item's level
	expectedWhy: string?, -- why agy cannot deliver it at all (the waiting line)
	also: string?, -- on a layer branch: the same activity's model at the raft's level, which the dispatched z-code runs on
	phase: string?, -- a commit's --phase
	review: string?, -- commit-final-review: the stem of the review file the commit adds
	recorded: string?, -- commit-final-review: the model the dispatcher recorded for that review
	flag: string?, -- commit-final-review: the commit's --model
	handOff: string?, -- status prepared: what to do before the dispatch (modelcmd.handOffFirst)
	blocked: string?, -- status prepared: why a dispatched step could not take the claim
	worktree: string?, -- status prepared: the worktree the dispatched step works in
}

-- nil when the command may run, else its one-line refusal.
function modelguard.check(f: Facts): string?
	if f.dispatched then
		return nil
	end
	local label = LABEL[f.command] or f.command
	if f.cli == nil then
		-- agy's variable beside another CLI's: which session this is cannot be told, so it fails closed
		return if f.clash then `{label}: {f.clash}` else nil
	end
	if f.cli ~= "agy" and f.cli ~= "agent" then
		return nil
	end
	local who = f.cli :: string
	local activity = modelguard.ACTIVITY[f.command]
	if activity == nil then
		error(`{f.command} is not a guarded command`, 0)
	end
	local review = f.command == "commit-final-review"
	if review and f.phase ~= "code-review" then
		if f.recorded == nil then
			-- design-review-003 F5: with no record the way out is the removal, named here at once
			return `{label}: a final review's file ({f.review or "final-review-NNN"}.md) is committed with --phase code-review, and no dispatched review recorded it: remove the file, then run {modelguard.dispatchLine(
				"final-review",
				f.id,
				f.raft,
				who
			)}, and commit the review with the line it prints`
		end
		return `{label}: a final review's file ({f.review or "final-review-NNN"}.md) is committed with --phase code-review --model {f.recorded}, the model the dispatcher recorded for it`
	end
	if f.expected == nil then
		return `{label}: {f.expectedWhy or `{who} cannot deliver {activity}`}`
	end
	if f.session == nil then
		return `{label}: {f.sessionWhy or `this {who} session's model cannot be read`}; the command records {activity} for {f.id}, which runs on {f.expected}`
	end
	if f.session == f.expected or (f.also ~= nil and f.session == f.also) then
		return nil
	end
	if review and f.recorded ~= nil and f.flag == f.recorded then
		-- the review file is the dispatched reviewer's: the dispatcher recorded its model (any CLI's), and the commit names it
		return nil
	end
	local line = modelguard.dispatchLine(activity, f.id, f.raft, who)
	local needs = if f.also ~= nil and f.also ~= f.expected
		then `{f.expected} (the layer's) or {f.also} (the raft's)`
		else f.expected
	local head = `{label}: this {who} session runs {f.session}, and {activity} for {f.id} runs on {needs}`
	if f.command == "status-preparing" or f.command == "status-raft-preparing" then
		return `{head}: nothing is claimed; run {line}, which claims it and does the {activity} on {f.expected}`
	elseif f.command == "status-prepared" or f.command == "status-raft-prepared" then
		if f.blocked then
			return `{head}: {f.blocked}`
		end
		local target = modelguard.target(activity, f.id, f.raft)
		return `{head}: {f.handOff or ""}run {line}: the step works in {f.worktree or "its worktree"} and starts from what it holds; if another worker claims {target} in between, the step stops at its claim and the work stays on that branch`
	elseif review then
		if f.recorded ~= nil then
			return `{head}: the dispatcher recorded {f.review} on {f.recorded}: commit it with --model {f.recorded}`
		end
		return `{head}: no dispatched review recorded {f.review}: remove the file, then run {line}, and commit the review with the line it prints`
	end
	return `{head}: nothing is committed; run {line}: the step works in this same worktree and starts from the changes there`
end

return modelguard
