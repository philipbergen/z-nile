--!strict
-- Shared tracker CLI helpers (recording), split from z-nile/engine/main.luau (c0441).
local cliLib = require("./cli")
local costrow = require("./costrow")
local fs = require("@lune/fs")
local gitroot = require("./gitroot")
local ledger = require("./ledger")
local liveemit = require("./liveemit")
local sessionread = require("./sessionread")
local sessions = require("./sessions")
local sh = require("../lib/sh")
local spend = require("./spend")
local store = require("./store")
local watchcmd = require("./watchcmd")

local recording = {}

recording.FOCUS_FILE = ".cache/tracker-focus"

-- `--model <id>` of commit and spend (c0117): the model that spent the row's tokens; nil when not given.
function recording.modelOption(what: string, opts: { [string]: { string } }): string?
	if not opts["--model"] then
		return nil
	end
	local raw = opts["--model"][1]
	if #opts["--model"] > 1 or not ledger.isModel(raw) then
		cliLib.fail(`{what} --model takes one model id (letters, digits, '.', '_' and '-')`)
	end
	return raw
end

local function recordAndCommit(
	raft: store.Item,
	message: string,
	issueIds: { string },
	explicitMinutes: number?,
	isDone: boolean?,
	phase: string?,
	tokens: number?,
	model: string?,
	reading: sessions.Read?,
	carry: { [string]: { ledger.Row } }?
): { [string]: { ledger.Row } }
	phase = if phase and phase ~= "" then phase else "build"
	-- a conflicted `git merge --squash` leaves unmerged paths; `git add -A` would commit their markers
	if sh.git({ "ls-files", "-u" }) ~= "" then
		cliLib.fail("unmerged paths: resolve the merge first")
	end
	sh.git({ "add", "-A" })
	local filedReviews = liveemit.stagedReviews() -- f0424: the reviews this commit adds, told after it
	local issues: { store.Item } = {}
	local how: string
	if #issueIds > 0 then
		how = "explicit"
		for _, id in issueIds do
			table.insert(issues, store.get(id))
		end
	elseif fs.isFile(recording.FOCUS_FILE) and store.find(sh.trim(fs.readFile(recording.FOCUS_FILE))) then
		how = "focus"
		table.insert(issues, store.get(sh.trim(fs.readFile(recording.FOCUS_FILE))))
	else
		how = "raft"
		issues = store.members(raft.id)
	end
	-- Typed --time and the gap since the last commit are not stored. Line counts are the diff; wall, CPU,
	-- AI time and tokens are unmeasured here (a commit did not run the process it would time).
	local minutes = explicitMinutes or 0
	local shares = spend.attribute(issues, spend.stagedStats(isDone), minutes, how, tokens)
	local foldHomes: { [string]: string } = {}
	local extraRows: { [string]: { ledger.Row } } = {}
	if reading then
		print(`session: {reading.note}`)
	end
	local kept: { spend.Share } = {}
	for _, share in shares do
		-- The ticket is folded whether or not this commit adds a line-count row. A build share that moved no
		-- lines is still not given a row of its own.
		local issue = store.get(share.id)
		foldHomes[share.id] = issue.dir
		if
			phase == "build"
			and share.added + share.removed == 0
			and share.minutes < 0.1
			and (share.tokens or 0) == 0
		then
			continue
		end
		table.insert(kept, share)
	end
	local keptAny = #kept > 0
	-- one call builds every row of the commit: the plain subject, and the session's reading on the first row only
	local rows = ledger.commitRows(
		message,
		os.date("!%Y-%m-%d %H:%M", os.time()) :: string,
		phase :: string,
		kept,
		model,
		reading,
		if reading then sessionread.flags(reading) else ""
	)
	for i, share in kept do
		local list = extraRows[share.id]
		if not list then
			list = {}
			extraRows[share.id] = list
		end
		table.insert(list, rows[i])
	end
	-- rows a discarded attempt of this commit took from the buffer (done's retry, d0331) ride in this one
	local carried: { [string]: { ledger.Row } } = carry or {}
	for id, carriedRows in carried do
		local list = extraRows[id]
		if not list then
			list = {}
			extraRows[id] = list
		end
		for _, row in carriedRows do
			table.insert(list, row)
		end
	end
	-- the session's note is kept with the commit it measured, as its last trailer: its one stored copy
	local trailers = ledger.commitTrailers(phase :: string, kept, rows, if reading then reading.note else nil)
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local planned = costrow.plan(top, foldHomes, extraRows, false)
	local took: { [string]: { ledger.Row } } = {}
	for _, source in { carried, planned.rows } do
		for id, sourceRows in source do
			local list = took[id]
			if not list then
				list = {}
				took[id] = list
			end
			for _, row in sourceRows do
				table.insert(list, row)
			end
		end
	end
	local folded = costrow.writeFiles(planned)
	if keptAny and #folded == 0 then
		cliLib.fail("could not write the measured row")
	end
	spend.writeRaft(raft)
	for _, r in store.roots() do
		if fs.isDir(r) then
			sh.git({ "add", "-A", r })
		end
	end
	watchcmd.upkeep()
	local committed, commitErr = pcall(function()
		sh.git({ "commit", "--quiet", "-m", message, "-m", table.concat(trailers, "\n") })
	end)
	if not committed then
		pcall(costrow.restore, planned)
		error(commitErr, 0)
	end
	costrow.writeBuffer(top, planned)
	print(`committed: {message}\n  {table.concat(trailers, "\n  ")}`)
	local told = liveemit
	told.reviewsFiled(filedReviews)
	for i, share in kept do
		told.spent(
			share.id,
			phase :: string,
			rows[i].model,
			share.tokens,
			if i == 1 and reading then reading.ai else nil
		)
	end
	gitroot.push()
	return took
end
recording.recordAndCommit = recordAndCommit

return recording
