--!strict
-- f0459: the lifecycle model guard. From an agy session, the five commands that record an activity (`status <id> preparing`,
-- `status <id> prepared`, `commit`, `finish`, `done`) refuse when the model the session's transcript names is not the model
-- `./zn model <activity> --for <id>` prints for the activity they record, or when the transcript cannot be read. Every other
-- CLI's session, a dispatched step (already on its model) and a terminal with no AI session run as they always did. Pure:
-- facts in, a refusal text or nil out. A check of the environment, not a lock (AGENTS.md says whose variables those are).
local modelguard = {}

-- The activity each guarded command records: a design for the two statuses, the builder for a build or deliver commit,
-- `finish` and `done`, and the one final review for a code-review commit.
modelguard.ACTIVITY = {
	["status-preparing"] = "design",
	["status-prepared"] = "design",
	["commit-build"] = "code",
	["commit-deliver"] = "code",
	["commit-code-review"] = "final-review",
	finish = "code",
	done = "code",
} :: { [string]: string }

export type Facts = {
	command: string, -- a key of ACTIVITY
	id: string, -- the item the command is about
	cli: string?, -- the session's CLI, when one is named
	dispatched: boolean, -- a ./zn dispatch step
	session: string?, -- the model the session's transcript names
	sessionWhy: string?, -- why it could not be read
	expected: string?, -- the model the activity needs
	expectedWhy: string?, -- why no model can deliver it on this CLI
}

-- The dispatch step that does an activity on agy, written as the command line to paste.
local function dispatchLine(activity: string, id: string): string
	if activity == "design" then
		return `./zn dispatch z-design {id} --cli agy`
	elseif activity == "final-review" then
		return `./zn dispatch zz-review {id} --mode final --cli agy`
	end
	return `./zn dispatch z-code {id} --cli agy`
end

function modelguard.check(facts: Facts): string?
	if facts.cli ~= "agy" or facts.dispatched then
		return nil
	end
	local activity = modelguard.ACTIVITY[facts.command]
	if activity == nil then
		return nil
	end
	if facts.session == nil or facts.sessionWhy ~= nil then
		return `{facts.command}: this agy session's model cannot be read: {facts.sessionWhy or "its transcript names none"}`
	end
	if facts.expected == nil or facts.expectedWhy ~= nil then
		return `{facts.command}: {facts.expectedWhy or `no model delivers {activity} on agy`}`
	end
	if facts.session == facts.expected then
		return nil
	end
	return `{facts.command}: this agy session runs {facts.session}, and {activity} for {facts.id} needs {facts.expected}: do it with {dispatchLine(
		activity,
		facts.id
	)}`
end

return modelguard
