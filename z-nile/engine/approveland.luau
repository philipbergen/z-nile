--!strict
-- Pure auto-landing precondition gate shared by ./zn approve and ./zn approve --apply (f0512).
local approveland = {}

export type LandFact = {
	active: boolean,
	raftId: string,
	allApproved: boolean,
	hasOpenRework: boolean,
	cleanTree: boolean,
	onTopLayer: boolean,
	reviewOk: boolean,
	traceOk: boolean,
	layersFinished: boolean,
	onUnlanded: boolean,
	deferDone: boolean,
}

export type LandDecision = {
	land: boolean,
	why: string?,
}

function approveland.decide(f: LandFact): LandDecision
	if not f.active then
		return { land = false, why = "issue is not on an active raft" }
	end
	if f.raftId == "" then
		return { land = false, why = "missing raft id" }
	end
	if f.deferDone then
		return { land = false, why = "done deferred for batch apply" }
	end
	if not f.allApproved then
		return { land = false, why = "other raft members still wait for approval" }
	end
	if f.hasOpenRework then
		return { land = false, why = "raft has open rework" }
	end
	if not f.cleanTree then
		return { land = false, why = "raft worktree is not clean" }
	end
	if not f.onTopLayer then
		return { land = false, why = "raft worktree is not on its top layer" }
	end
	if not f.reviewOk then
		return { land = false, why = "final review is not resolved" }
	end
	if not f.traceOk then
		return { land = false, why = "trace verification does not pass" }
	end
	if not f.layersFinished then
		return { land = false, why = "not all layers are finished and stacked" }
	end
	if f.onUnlanded then
		return { land = false, why = "raft is built on an unlanded raft" }
	end
	return { land = true, why = nil }
end

return approveland
