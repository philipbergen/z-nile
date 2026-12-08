--!strict
-- Tracker CLI command `provenance`, split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local frontLib = require("../front")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local lifecycle = require("../lifecycle")
local originLib = require("../origin")
local provenance = require("../provenance")
local publish = require("../publish")
local store = require("../store")

-- c0263: `provenance <subcommand>`; today only `record`.
return function(positional: { string }, options: cliLib.Opts, _usage: string)
	local liveActor = lifecycle.actor

	-- c0263: `provenance record <id> <event> [--actor A] [--detail k=v]` publishes one row of an item's provenance.md
	-- for the events other tickets call (unblocked, confirmed, ranked), built from origin/main's file. An active item
	-- takes unblocked only (the validator). (`record` alone is the measured-cost row writer; this lives under `provenance`.)
	local function recordRow(pos: { string }, opts: { [string]: { string } })
		gitroot.refuseInMainCheckout("provenance record")
		if not guardLib.publishing() then
			cliLib.fail("provenance record needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
		end
		local id, event = pos[1], pos[2]
		if not id or not event or not (store.isIssueId(id) or store.isRaftId(id)) then
			cliLib.fail(
				`usage: provenance record <id> <{table.concat(provenance.PUBLISHED, "|")}> [--actor <actor>] [--detail <k=v>]`
			)
		end
		if not table.find(provenance.PUBLISHED, event) then
			cliLib.fail(
				`record publishes {table.concat(provenance.PUBLISHED, ", ")} only, not {event}: the other events are written by their own commands`
			)
		end
		local actor = liveActor(opts)
		local detail = if opts["--detail"] then opts["--detail"][1] else ""
		local when = os.date("!%Y-%m-%d %H:%M", os.time()) :: string
		originLib.refuseStale()
		local r = boardrefresh.published(publish.commit(".", function(paths, read)
			local doc = frontLib.docPath(paths, id)
			if not doc then
				return `{id} is not on origin/main`
			end
			-- backlog: unblocked, confirmed, ranked; active (an issue or a raft): unblocked; done: written in a PR
			if string.find(doc, "/done/", 1, true) then
				return `record refuses {id}: it is done, and a done item's record is written in a pull request, never published`
			elseif string.find(doc, "/active/", 1, true) and event ~= "unblocked" then
				return `record refuses {id}: it is active, and only an unblocked row is published for it, not {event}`
			end
			local rec = string.gsub(doc, "[^/]+$", "provenance.md")
			local text, why = provenance.record(read(rec), id, event, actor, detail, when)
			if not text then
				return why or "not a record"
			end
			return { { path = rec, content = text } }
		end, function()
			return `tracker: {id} record {event}`
		end))
		if not r.ok then
			cliLib.fail(r.reason or "publish failed")
		end
		originLib.mergeOrigin()
	end

	local sub = positional[1]
	if sub ~= "record" then
		cliLib.fail(
			"usage: provenance record <id> unblocked|confirmed|ranked [--actor <actor>] [--detail <k=v>]"
		)
	end
	local rest: { string } = {}
	for i = 2, #positional do
		table.insert(rest, positional[i])
	end
	recordRow(rest, options)
end
