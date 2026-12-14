--!strict
-- Tracker CLI command `beat` (c0265).
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local hb = require("../heartbeatedge")
local heartbeat = require("../heartbeat")
local process = require("@lune/process")
local stamps = require("../stamps")
local stdio = require("@lune/stdio")

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local id = pos[1] or cliLib.fail("usage: beat <id> [--watch] [--adopt] [--stamp <stamp>]")
	if guardLib.guarded(true) then
		cliLib.fail(`beat: not beating {id} from a protected checkout (a check run protects this repository)`)
	end
	if not guardLib.publishing() then
		cliLib.fail("beat needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	end
	local watch = opts["--watch"] ~= nil
	local deadline: number? = nil
	if watch then
		deadline = tonumber(process.env.ZN_BOUNDED_DEADLINE or "")
		if deadline == nil then
			cliLib.fail(`beat --watch must run as ./zn run --time 3600 -- ./zn beat {id} --watch`)
		end
	end
	local adopt = opts["--adopt"] ~= nil
	local named = opts["--stamp"] and opts["--stamp"][1]
	if named ~= nil and not adopt then
		cliLib.fail("beat: --stamp belongs to --adopt (the dispatcher's form)")
	end
	local first, perr = hb.beatPaths()
	if not first then
		cliLib.fail(`beat: {id}: {perr}`)
	end
	-- an item that is not a claim is refused as such first, before any claim-memory refusal
	local current, why = hb.claimStampOf(first :: { string }, id)
	if not current then
		cliLib.fail(`beat: {why}`)
	end
	-- c0274: a beat is bound to the stamp its holder owns, never to whatever main shows now
	local held = heartbeat.holds(stamps.stampMemory(id), current)
	if named ~= nil then
		-- the dispatcher's form names the stamp it read at the step's start: a restamped item is refused, not beaten
		if named ~= current then
			cliLib.fail(hb.lostText(id, current))
		end
	elseif held == "taken" then
		cliLib.fail(hb.lostText(id, current)) -- also for --adopt: an adoption never overrides a remembered different stamp
	elseif held == "unheld" and not adopt then
		cliLib.fail(`beat: this checkout does not hold {id}'s claim (use --adopt to take it on)`)
	end
	-- a worktree that adopts remembers the claim; the main checkout holds no work, and the dispatcher's form writes none
	if adopt and named == nil and held == "unheld" and not gitroot.inMainCheckout() then
		stamps.rememberStamp(id, current :: string)
	end
	local startStamp = current :: string
	if not watch then
		local msg, lost = hb.beatOnce(id, startStamp)
		if msg then
			cliLib.fail(if lost then msg else `beat: {id}: {msg}`)
		end
		return
	end
	local every = heartbeat.setting(process.env, "ZN_BEAT_EVERY", heartbeat.INTERVAL, hb.specRun())
	while true do
		local here, unreadable = hb.stampNow(id)
		-- an unreadable main is a failed tick, not a restamp
		local act = heartbeat.watch(
			startStamp,
			if unreadable then startStamp else here,
			os.time(),
			deadline :: number,
			every
		)
		if act == "stop-restamped" then
			print(hb.lostText(id, here))
			return
		elseif act == "stop-bound" then
			print(`beat: {id}: stopping before its bound`)
			return
		end
		if unreadable then
			stdio.ewrite(`beat: {id}: {unreadable}\n`)
		else
			local ok, msg, lost = pcall(hb.beatOnce, id, startStamp)
			if not ok then
				stdio.ewrite(`beat: {id}: {tostring(msg)}\n`)
			elseif msg and lost then
				print(msg)
				return
			elseif msg then
				stdio.ewrite(`beat: {id}: {msg}\n`)
			end
		end
		require("@lune/task").wait(every)
	end
end
