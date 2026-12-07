--!strict
-- Tracker CLI command `who`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local fs = require("@lune/fs")
local provenance = require("../provenance")
local store = require("../store")
local trailLib = require("../trail")
local whoLib = require("../who")

-- who <id> (c0280): the item's provenance, oldest first, merging what git says (idea, every change of status:,
-- unblocked, rafted, delivered, merged, plus the worker from spend rows) with provenance.md. Read-only.
return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local id = pos[1]
	if not id or not (store.isIssueId(id) or store.isRaftId(id)) then
		cliLib.fail("usage: who <id>")
	end
	local item = store.find(id)
	if not item then
		cliLib.fail(`who: no such tracker item: {id}`)
	end
	local found = item :: store.Item
	local head = whoLib.head()
	local life, mark, why = whoLib.life(id, head)
	if not life then
		cliLib.fail(`who: {why}`)
	end
	local rows: any = {}
	local recordPath = `{found.dir}/provenance.md`
	if fs.isFile(recordPath) then
		local parsed, err = provenance.parse(fs.readFile(recordPath))
		if not parsed then
			cliLib.fail(`who: {recordPath}: {err}`)
		end
		rows = parsed
	end
	-- an issue's spend.md / spend.d/*.tsv are ledgers (the worker); a raft's spend.md is a roll-up of its issues
	local spendRows: any = {}
	if found.kind == "issue" then
		local loaded, err = whoLib.spendOf(found.dir)
		if not loaded then
			cliLib.fail(`who: {err}`)
		end
		spendRows = loaded
	end
	local commits = life :: { trailLib.Commit }
	local entries =
		whoLib.entries(commits, whoLib.people(head), rows, spendRows, whoLib.fronts(commits), mark)
	for _, e in entries do
		print(provenance.line(e))
	end
end
