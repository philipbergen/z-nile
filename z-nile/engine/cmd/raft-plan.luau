--!strict
-- Tracker CLI command `raft-plan`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local statusLib = require("../status")
local store = require("../store")

-- `raft-plan [--apply]` (f0464): plans no raft by default; prints one `skip <id>:` line naming `./zn ready <id>` for
-- every prepared, design: ready, raftless issue in the backlog (in id order), and `--apply` (still refused in the
-- main checkout) runs nothing. A raft of several is made only from members a person names (z-raft <ids>).
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	if #pos > 0 then
		cliLib.fail("usage: raft-plan [--apply]")
	end
	if opts["--apply"] then
		gitroot.refuseInMainCheckout("raft-plan --apply")
	end
	local ids: { string } = {}
	for _, it in store.all("issue") do
		local front = frontLib.frontOf(fs.readFile(it.doc))
		local status = statusLib.effective(front, it.state)
		if
			it.state == "backlog"
			and status == "prepared"
			and front.design == "ready"
			and (front.raft or "") == ""
		then
			table.insert(ids, it.id)
		end
	end
	table.sort(ids)
	for _, id in ids do
		print(
			`skip {id}: no default raft (f0464): ./zn ready {id} readies it alone; a raft of several is made only from members a person names (z-raft <ids>)`
		)
	end
	if #ids == 0 then
		print("raft-plan: nothing to raft (no prepared issue without a raft)")
	end
end
