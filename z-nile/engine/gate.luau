--!strict
-- What `tracker.sh done` does about the gate. Pure, no I/O. See c0074, c0239.
local gate = {}

-- "promoted" inside a spec run (PICKMAN_FENCE_SPECS=1, set by the runner's fence) unless PICKMAN_DONE_GATE=1 asks
-- for the gate anyway; "affected" otherwise (c0239: the one full gate is the merge's). The switch can only add the gate, never skip it.
function gate.doneGate(env: { [string]: string? }): string
	if env.PICKMAN_FENCE_SPECS == "1" and env.PICKMAN_DONE_GATE ~= "1" then
		return "promoted"
	end
	return "affected"
end

-- Inside a spec run (PICKMAN_FENCE_SPECS=1), finish skips preflight unless PICKMAN_PREFLIGHT=1 asks for it.
function gate.preflightGate(env: { [string]: string? }): string
	if env.PICKMAN_FENCE_SPECS == "1" and env.PICKMAN_PREFLIGHT ~= "1" then
		return "promoted"
	end
	return "affected"
end

return gate
