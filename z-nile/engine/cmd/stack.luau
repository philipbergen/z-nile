--!strict
-- Tracker CLI command `stack`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local layergit = require("../layergit")
local sh = require("../../lib/sh")
local stack = require("../stack")
local store = require("../store")

-- What another clone can see: the layers, from git, after a fetch. No local file is the authority.
return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local raftId = pos[1] or cliLib.fail("usage: stack <R-id>")
	if gitroot.hasOrigin() then
		local fetched = sh.run("git", { "fetch", "--quiet", "origin" })
		if not fetched.ok then
			cliLib.fail(`stack: fetch failed: {sh.trim(fetched.stderr)}`)
		end
	end
	local raft = store.find(raftId) or cliLib.fail(`{raftId} is not in this tree`)
	if raft.kind ~= "raft" then
		cliLib.fail(`{raftId} is not a raft`)
	end
	local issues = layergit.orderedMembers(raft)
	local have: { [number]: stack.Layer } = {}
	for _, layer in layergit.layersOf(raftId) do
		have[layer.position] = layer
	end
	local below = layergit.shaOf("origin/main") or layergit.shaOf("main") or ""
	local builtOn = ""
	local baseTip, basePr = layergit.raftBase(raftId)
	if basePr ~= "main" then
		below = baseTip
		local on = layergit.readyRecord(raftId).on :: string
		local onLayers = layergit.layersOf(on)
		builtOn = `built on {on} ({if #onLayers > 0 then onLayers[#onLayers].name else "no layer"})\n`
	elseif have[1] and below ~= "" then
		below = (layergit.layerOneBase(raftId, layergit.layerTip(have[1] :: stack.Layer), below))
	end
	local rows: { stack.Row } = {}
	for i, issue in issues do
		local name = stack.branch(raftId, i, issue.id)
		local layer = have[i]
		local state = "missing"
		local sha = "-"
		if layer then
			local tip = layergit.layerTip(layer) or ""
			sha = if tip == "" then "-" else string.sub(tip, 1, 12)
			if tip ~= "" and below ~= "" and layergit.layerFinished(layer, below) then
				state = "finished"
			else
				state = "claimed"
			end
			if tip ~= "" then
				below = tip
			end
		end
		table.insert(rows, { position = i, name = name, issue = issue.id, state = state, sha = sha })
	end
	print(builtOn .. stack.render(raftId, rows))
end
