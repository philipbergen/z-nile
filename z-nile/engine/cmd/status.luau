--!strict
-- Tracker CLI command `status`, split from z-nile/engine/main.luau (c0441).
local autospend = require("../autospend")
local boardrefresh = require("../boardrefresh")
local checkdesigncmd = require("../checkdesigncmd")
local cliLib = require("../cli")
local contract = require("../contract")
local dispatcherLib = require("../dispatcher")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local guesscheck = require("../guesscheck")
local hb = require("../heartbeatedge")
local heartbeat = require("../heartbeat")
local idea = require("../idea")
local lifecycle = require("../lifecycle")
local liveemit = require("../liveemit")
local modelcmd = require("../modelcmd")
local openlist = require("../openlist")
local originLib = require("../origin")
local process = require("@lune/process")
local publish = require("../publish")
local raftplan = require("../raftplan")
local readyfacts = require("../readyfacts")
local sendback = require("../sendback")
local sh = require("../../lib/sh")
local spend = require("../spend")
local stamps = require("../stamps")
local statusLib = require("../status")
local stdio = require("@lune/stdio")
local store = require("../store")

-- The record's entries whose member now hashes differently (`now`: id -> hash, nil when the member is absent), as
-- "<id> (<recorded> → <now>)" lines.
local function regrouped(map: { [string]: string }, now: { [string]: string? }): { string }
	local out: { string } = {}
	for id, recorded in map do
		local h = now[id]
		if h and h ~= recorded then
			table.insert(out, `{id} ({recorded} → {h})`)
		end
	end
	table.sort(out)
	return out
end

-- c0116: whether a document's `## <heading>` section holds any text beyond the template's comment.
local function sectionWritten(text: string, heading: string): boolean
	local body = string.match(text .. "\n## ", `\n## {heading}\n(.-)\n## `)
	if not body then
		return false
	end
	return string.match((string.gsub(body, "<!%-%-.-%-%->", "")), "%S") ~= nil
end

-- Publishes `to` for `id` (and, for a raft, its members) on origin/main and brings it into this checkout. Shared by
-- `status` and by `stop`'s give-back of a legacy-started raft.
-- The latest `<prefix>-NNN.md` in a folder (design-review or review), or 0 when there is none.
local function latestRound(dir: string, prefix: string): number
	local best = 0
	if not fs.isDir(dir) then
		return 0
	end
	for _, name in fs.readDir(dir) do
		local pattern = "^" .. prefix .. "%-(%d+)%.md$"
		local found = string.match(name, pattern)
		local n = if typeof(found) == "string" then tonumber(found) else nil
		if n and n > best then
			best = n
		end
	end
	return best
end

local function designOpen(item: store.Item): string?
	local n = latestRound(item.dir, "design-review")
	if n == 0 then
		return nil
	end
	local num = string.format("%03d", n)
	local review = fs.readFile(`{item.dir}/design-review-{num}.md`)
	local refutePath = `{item.dir}/design-refute-{num}.md`
	local refute = if fs.isFile(refutePath) then fs.readFile(refutePath) else ""
	return openlist.problem(review, refute, fs.readFile(item.doc), `design-review-{num}.md`)
end

local function setStatus(id: string, to: string, opts: { [string]: { string } }?)
	-- c0282: a give-back (`status <id> new`) names who unblocked each issue it changes
	local unblocker = if to == "new" then (lifecycle.who(opts)) else nil
	local moved: { { id: string, from: string } } = {}
	local carried = false
	local told: { [string]: any } = { unit = id } -- f0424: what the design-started / design-filed event carries
	originLib.refuseStale()
	-- c0274: a claim someone holds is taken over only when it is lost. The verdicts are judged here, once, before the
	-- publish (they need the network), and only when the item is a stamped claim already; the publish re-checks the
	-- stamp origin holds at that moment, because the push is the lock.
	local judged: { [string]: heartbeat.Verdict } = {}
	local judgedWhy: string? = nil
	local takeover: { old: string }? = nil -- set by the publish when it takes a lost claim over
	local givenBack: string? = nil -- c0275: the stamp of the claim a give-back ends (its heartbeat branch goes)
	local claimValue = ""
	local carrierRafts: { string } = {}
	if to == "preparing" then
		-- a failure to read anything leaves no verdict, and a claim that needs one is then refused with the reason
		local ok, err = pcall(function()
			local listed = hb.beatPaths() -- nil where origin/main's project roots cannot be read (a tree from before c0114)
			local lp = if listed then frontLib.docPath(listed, id) else nil
			local lf = if lp then frontLib.frontOf(sh.git({ "show", `origin/main:{lp}` })) else nil
			if listed and lf and string.match(lf.status or "", "^preparing%-") then
				local j = hb.judgeAll(listed)
				for _, v in j.verdicts do
					judged[v.id] = v
				end
				judgedWhy = if j.beatsError
					then `heartbeats unreadable: {j.beatsError}`
					elseif j.problems[1] then j.problems[1]
					elseif j.prsError then `pull requests unreadable: {j.prsError}`
					else nil
			end
		end)
		if not ok then
			judgedWhy = tostring(err)
		end
		originLib.refuseStale()
	end
	local r = boardrefresh.published(publish.commit(".", function(paths, read)
		moved = {}
		takeover = nil
		givenBack = nil
		local path = frontLib.docPath(paths, id)
		local text = path and read(path)
		if not path or not text then
			return `{id} is not on origin/main`
		end
		local front = frontLib.frontOf(text)
		told = {
			unit = id,
			tributary = front.tributary,
			risk = front.risk,
			project = liveemit.projectOfPath(path),
		}
		local from = statusLib.effective(front, frontLib.stateOfPath(path))
		carried = statusLib.carriedByPr(from, to)
		-- c0274 ("refuse"): the old claimant's carried move is refused once the claim's stamp has changed. It comes
		-- before every other check (a raft move whose member is still design: draft is refused as taken over first)
		-- the stamp this checkout remembers for `id`: its own, else (a member of a rafting claim) the memory of the raft on
		-- origin that carries the same stamp, because the claim is the stamp
		local function memoryOf(): string
			local own = stamps.stampMemory(id)
			if own ~= "" or store.isRaftId(id) or not string.match(front.status or "", "^preparing%-") then
				return own
			end
			for _, rid in originLib.idsOf(paths, "raft") do
				local rp = frontLib.docPath(paths, rid)
				local rt = rp and read(rp)
				if rt and frontLib.frontOf(rt).status == front.status and stamps.stampMemory(rid) ~= "" then
					return stamps.stampMemory(rid)
				end
			end
			return ""
		end
		if carried then
			local at = if from == "preparing" and statusLib.phrase(front.status) then front.status else nil
			local held = heartbeat.holds(memoryOf(), at)
			if held == "taken" or held == "ended" then
				return `{heartbeat.lostText(id, at)}: this checkout's work is no longer the claim's; stop here (./zn lost lists lost work to pick up)`
			end
		end
		-- the old owner's late give-back is refused too: it would end the taker's live claim. Only a checkout with proof
		-- that it lost the claim (a remembered different stamp) is refused; one that remembers nothing gives back as today
		if not carried and to ~= "preparing" and string.match(front.status or "", "^preparing%-") then
			givenBack = front.status
			if heartbeat.holds(memoryOf(), front.status) == "taken" then
				return `{heartbeat.lostText(id, front.status)}: this checkout's claim is gone; do not give it back (./zn lost lists lost work to pick up)`
			end
		end
		-- a carried move lands with the prep PR, so it follows the member list that PR will carry
		local list = front.issues
		if carried and store.isRaftId(id) then
			list = store.readFront(store.get(id).doc).issues
		end
		local targets = { id }
		if store.isRaftId(id) then
			for _, m in store.idList(list) do
				table.insert(targets, m)
			end
		end
		local value = if to == "preparing" then boardrefresh.freshStamp(to) else stamps.stamp(to)
		claimValue = value
		local changes: { publish.Change } = {}
		local following = false
		local rafted = false -- c0116: a member that was prepared on origin (z-raft grouped it)
		local originHashes: { [string]: string? } = {} -- c0116 (review 002 F1, 003 F1): each member's record on origin
		local groupedHere: { string } = {} -- c0116 (review 003 F5): prepared members this rafting grouped
		for _, t in targets do
			local tp = frontLib.docPath(paths, t)
			local tt = tp and read(tp)
			if not tp or not tt then
				return `{t} is not on origin/main`
			end
			local tf = frontLib.frontOf(tt)
			if frontLib.stateOfPath(tp) == "active" then
				local raftId = if store.isRaftId(id) then id else (tf.raft or "")
				return `{t} is readied (in active/): use ./zn stop {if raftId ~= "" then raftId else "<R-id>"}`
			end
			local cur = statusLib.effective(tf, frontLib.stateOfPath(tp))
			-- c0278: closed (won't do) is final; checked after the active/ refusal, before every other
			if cur == "closed" then
				return `{t} is closed (won't do): nothing moves a closed issue`
			end
			local tDir = string.sub(tp, 1, #tp - #t - 4)
			local rwText = read(`{tDir}/{sendback.FILE}`)
			local rwEntries: { any }? = nil
			local rwState: any = nil
			local rwOriginHash = ""
			if rwText then
				local parsed, perr = sendback.parse(rwText)
				if not parsed then
					return `{t}: {sendback.FILE} does not parse: {perr}`
				end
				rwEntries = parsed
				local op = guesscheck.treeParts(t, tDir, paths, read)
				rwOriginHash = if op then contract.hash(op) else ""
				rwState = sendback.state(
					parsed,
					tf.design == "ready",
					rwOriginHash,
					"backlog",
					nil,
					sendback.lastApprovalWhen(read(`{tDir}/approval.md`))
				)
			end
			following = false
			if cur == "preparing" and to == "preparing" and string.match(tf.status or "", "^preparing%-") then
				if t == id and not store.isRaftId(id) then
					-- an issue whose stamp a raft on origin also holds is taken over through that raft
					for _, rid in originLib.idsOf(paths, "raft") do
						local rp = frontLib.docPath(paths, rid)
						local rt = rp and read(rp)
						if rt and frontLib.frontOf(rt).status == tf.status then
							return `{t} is preparing on origin/main: cannot move to preparing; {t} holds {rid}'s claim: take it over with ./zn status {rid} preparing`
						end
					end
				end
				if t == id then
					local v = judged[t]
					if v and v.stamp ~= tf.status then
						return `{t} is preparing on origin/main: cannot move to preparing; {heartbeat.lostText(
							t,
							tf.status
						)} since it was judged: read it again with ./zn lost`
					elseif v and heartbeat.canTakeOver(v.kind, v.stamp, tf.status or "") then
						takeover = { old = tf.status :: string }
						following = true
					else
						local why = heartbeat.takeoverRefusal(
							t,
							if v then v.kind else "unknown",
							if v then v.silent else 0,
							judgedWhy
						)
						return `{t} is preparing on origin/main: cannot move to preparing; {why}`
					end
				elseif takeover and tf.status == takeover.old then
					following = true -- a member of the lost rafting claim follows it
				elseif takeover then
					return `{t} is preparing on origin/main under a claim of its own ({tf.status}): take it over (./zn status {t} preparing, when ./zn lost lists it) or let its owner give it back, then ./zn status {id} preparing`
				end
			end
			if t ~= id and carried and store.isRaftId(id) then
				originHashes[t] = raftplan.recordHash(t, originLib.treeFolderFiles(paths, read, tDir))
			end
			-- c0116 (review 001 F1): an issue in a raft is redesigned through its raft, never claimed past it
			-- f0465: an issue with an open idea/design rework on origin/main is claimed in place while keeping raft:
			if
				t == id
				and not store.isRaftId(id)
				and to == "preparing"
				and (tf.raft or "") ~= ""
				and not (rwState ~= nil and rwState.open)
			then
				return `{id} is in {tf.raft} on origin/main: z-raft takes it out first (./zn unfold {tf.raft} {id}), then z-design claims it`
			end
			if t ~= id then
				-- c0116: an issue belongs to the raft its own `raft:` line names on origin/main. A member another raft
				-- holds there is refused, unless that raft carries this raft's own claim stamp (recombine's other raft).
				local owner = tf.raft or ""
				if owner ~= "" and owner ~= id then
					local op = frontLib.docPath(paths, owner)
					local ot = op and read(op)
					local same = carried
						and front.status ~= nil
						and ot ~= nil
						and frontLib.frontOf(ot).status == front.status
					if not same then
						return `{t} belongs to {owner} on origin/main, not {id}`
					end
				end
				-- a prepared member is never restamped: a published move leaves it as it is, the carried move takes it
				if cur == "prepared" then
					if carried then
						if store.readFront(store.get(t).doc).design ~= "ready" then
							return `{t} is not design: ready: set it (z-design) before status {id} prepared`
						end
						rafted = true
						if owner ~= id then
							table.insert(groupedHere, t)
						end
					end
					continue
				end
				-- c0116 (review 001 F1): a preparing member is this raft's own claim (its stamp) or one this
				-- checkout made (`status <id> preparing` here); any other is another terminal's live claim
				if
					carried
					and cur == "preparing"
					and tf.status ~= front.status
					and not (tf.status ~= nil and tf.status == stamps.rememberedClaim(t))
				then
					return `{t} is claimed by another terminal ({tf.status}): drop it from {id} or release (if it is this checkout's own claim and its claim file was cleared: ./zn status {t} new, then claim it again)`
				end
			end
			if carried and t ~= id and cur ~= "preparing" then
				return `{t} is {cur} on origin/main: claim it first with ./zn status {t} preparing`
			end
			if carried then
				-- the move to `prepared` ties the two fields together: designs are ready first, and the one
				-- review's open list is empty or ruled (a refutation or an unclosed high waits for the human)
				local localItem = store.get(t)
				if store.readFront(localItem.doc).design ~= "ready" then
					return `{t} is not design: ready: set it (z-design) before status {id} prepared`
				end
				local gap = designOpen(localItem)
				if gap then
					return `{t}: {gap}`
				end
				local bad = checkdesigncmd.refusal(localItem)
				if bad then
					return `{t}: {bad}`
				end
				local unnamed = guesscheck.guessedGap(localItem)
				if unnamed then
					return unnamed
				end
				-- f0465: carried prepared enforces ideaRecaptured + idea.designRefusal and rework.md-guess presence
				if rwEntries and not store.isRaftId(t) then
					local maxIdea = sendback.maxIdeaN(rwEntries)
					if maxIdea ~= nil then
						if
							not readyfacts.ideaRecaptured(
								t,
								rwEntries,
								tf.design == "ready",
								rwOriginHash,
								"origin/main"
							)
						then
							return `{t}: idea rework W{maxIdea} has not been re-captured yet. Run ./zn idea {t} --text "..." and ./zn land -m "tracker: new {t} <title>" first.`
						end
						local ideaWhy = idea.designRefusal(tt, read(`{tDir}/idea-review-001.md`), t)
						if ideaWhy then
							return ideaWhy
						end
					end
					local localGuessPath = `{localItem.dir}/{guesscheck.lib.FILE}`
					local localGuessText = if fs.isFile(localGuessPath)
						then fs.readFile(localGuessPath)
						else nil
					for _, e in rwEntries do
						if e.guess ~= "none" and not guesscheck.lib.has(localGuessText, e.guess) then
							return `{t}: rework W{e.n} cites {e.guess}, which is missing from {localGuessPath}: carry {e.guess} into {guesscheck.lib.FILE} before status {id} prepared`
						end
					end
				end
			end
			if
				not (
					following
					or statusLib.canMove(cur, to)
					or statusLib.canClaim(cur, to, tf.status ~= nil, store.isRaftId(id))
				)
			then
				return `{t} is {cur} on origin/main: cannot move to {to}`
			end
			if t == id and not store.isRaftId(id) and to == "preparing" then
				if rwEntries then
					local maxIdea = sendback.maxIdeaN(rwEntries)
					if maxIdea ~= nil then
						if
							not readyfacts.ideaRecaptured(
								t,
								rwEntries,
								tf.design == "ready",
								rwOriginHash,
								"origin/main"
							)
						then
							return `{t}: idea rework W{maxIdea} has not been re-captured yet. Run ./zn idea {t} --text "..." and ./zn land -m "tracker: new {t} <title>" first.`
						end
					end
				end
				local suffix = `/{t}.md`
				local reviewPath = if string.sub(tp, -#suffix) == suffix
					then string.sub(tp, 1, #tp - #suffix) .. "/idea-review-001.md"
					else ""
				local why = idea.designRefusal(tt, if reviewPath ~= "" then read(reviewPath) else nil, t)
				if why then
					return why
				end
			end
			table.insert(moved, { id = t, from = cur :: string })
			table.insert(changes, { path = tp, content = frontLib.withFront(tt, "status", value) })
			if unblocker and not store.isRaftId(t) then
				-- c0282: the row is built from origin's file, in the same published commit as the status line
				local rec = string.gsub(tp, "[^/]+$", "provenance.md")
				local row, why =
					lifecycle.prov().record(read(rec), t, "unblocked", unblocker, "", lifecycle.now())
				if not row then
					return `{rec}: {why or "not a record"}`
				end
				table.insert(changes, { path = rec, content = row })
			end
		end
		-- c0116 (review 002 F1): a member redesigned on origin/main since z-raft grouped it (a claim and a landing inside
		-- the rafting window) leaves the rafting: its coherence review read the old design
		if carried and store.isRaftId(id) then
			local raftItem = store.get(id)
			local map, problem = raftplan.parseGrouped(store.readFront(raftItem.doc).grouped)
			if problem then
				return `{raftItem.doc}: {problem}`
			end
			local redesigned = regrouped(map, originHashes)
			if #redesigned > 0 then
				return `{table.concat(redesigned, ", ")}: changed on origin/main since {id} grouped it: drop it (./zn unfold {id} <id>), then fold it again and rerun the coherence review`
			end
			-- review 003 F5: only an old-flow member (stamped with the raft's value) goes without a record
			for _, t in groupedHere do
				if not map[t] then
					return `{t} has no grouped: record in {id}: fold it again (only a member stamped with {id}'s value is exempt)`
				end
			end
		end
		if carried and rafted then
			-- z-raft wrote the raft's own design, and a raft of several issues had its coherence review in this rafting
			local raftItem = store.get(id)
			local doc = fs.readFile(raftItem.doc)
			for _, heading in { "Theme", "Order & dependencies" } do
				if not sectionWritten(doc, heading) then
					return `{id} has no {heading}: z-raft writes it before status {id} prepared`
				end
			end
		end
		-- review 003 F2: a raft of several issues needs a coherence review of the record it now holds (after its Theme)
		if carried and store.isRaftId(id) and #targets > 2 then
			local raftItem = store.get(id)
			local map = raftplan.parseGrouped(store.readFront(raftItem.doc).grouped)
			if not raftplan.reviewCovers(originLib.gitFolderFiles(raftItem.dir), map) then
				local ids: { string } = {}
				for mid in map do
					table.insert(ids, mid)
				end
				table.sort(ids)
				return `{id}'s coherence review predates its record ({table.concat(ids, ", ")}): run a new raft-mode round (zz-review); never edit a review that is already written`
			end
		end
		if carried then
			return {}
		end
		-- c0274: the claim is the stamp, not the raft id: every other backlog item that carries the old stamp (a
		-- recombine's other raft, a member claimed with it) is restamped in the same commit, so there is one claim, one
		-- branch and one swap. `release` gives back the same set
		carrierRafts = {}
		if takeover then
			local restamped: { [string]: boolean } = {}
			for _, ch in changes do
				restamped[ch.path] = true
			end
			for _, cp in paths do
				local cid, rel = publish.itemPath(cp)
				if
					cid
					and rel == `{cid}.md`
					and not restamped[cp]
					and frontLib.stateOfPath(cp) == "backlog"
				then
					local ctext = read(cp)
					if ctext and frontLib.frontOf(ctext).status == takeover.old then
						table.insert(
							changes,
							{ path = cp, content = frontLib.withFront(ctext, "status", value) }
						)
						if store.isRaftId(cid) then
							table.insert(carrierRafts, cid)
						end
					end
				end
			end
		end
		return changes
	end, function()
		-- c0274: the takeover is recorded in the claim commit's subject (c0263), where git log shows it
		return if takeover then `tracker: {id} {to} (takes over {takeover.old})` else `tracker: {id} {to}`
	end))
	if not r.ok then
		cliLib.fail(r.reason or "publish failed")
	end
	if carried then
		-- a preparing stamp is also the identity of its heartbeat branch, so the local write is drawn fresh too
		local value = if to == "preparing" then boardrefresh.freshStamp(to) else stamps.stamp(to)
		for _, m in moved do
			store.setFront(store.get(m.id).doc, "status", value)
		end
	else
		-- c0274: every claim publish remembers its stamp here, and a takeover swaps the heartbeat branches, before the
		-- merge of origin/main (which can fail and exit): both depend only on the published value. A taken-over rafting
		-- claim makes the taker its c0116 owner too, so it can fold, unfold and release it; giving a claim back ends it
		if to == "preparing" then
			if takeover and store.isRaftId(id) then
				stamps.rememberClaim(id, claimValue)
				for _, rid in carrierRafts do
					stamps.rememberClaim(rid, claimValue)
				end
			else
				stamps.rememberStamp(id, claimValue)
			end
		else
			stamps.dropStamp(id)
			hb.ended(id, givenBack) -- c0275: the claim is given back: its mark and its heartbeat branch go
		end
		local t = takeover
		if t then
			hb.swapBranches(id, t.old, claimValue)
		end
		if to == "preparing" then
			-- c0275: every claim publish gives the first beat, after the swap (a takeover's taker already has its branch)
			hb.firstBeat(id, claimValue)
		end
		originLib.mergeOrigin()
		-- c0116: an issue claimed here is remembered, so this checkout's carried raft move may take it
		if not store.isRaftId(id) then
			if to == "preparing" then
				-- in a host's tracker the worktree has not merged what was published: read it from that commit (f0428)
				local doc = store.get(id).doc
				local text = if process.env.ZN_FRONT_DOOR == "1" and r.sha
					then sh.git({ "show", `{r.sha}:{doc}` })
					else fs.readFile(doc)
				stamps.rememberClaim(id, frontLib.frontOf(text).status or "")
			elseif fs.isFile(stamps.claimFile(id)) then
				fs.removeFile(stamps.claimFile(id))
			end
		end
	end
	-- giving a claim back ends this worktree's ownership of it
	if store.isRaftId(id) and moved[1].from == "active" and fs.isFile(stamps.claimFile(id)) then
		fs.removeFile(stamps.claimFile(id))
	end
	-- f0424: told last, after the carried local writes above, so an event never names a step the tree has not taken
	if to == "preparing" or to == "prepared" then
		liveemit.emit(if to == "preparing" then "design-started" else "design-filed", told)
	end
end

-- `status` lists what origin/main says about every item that is not done; `status <id>` prints one
-- item's status; `status <id> <to>` moves it (checked against origin/main, not the local file).
-- A move of a raft moves its members too. Published moves are pushed at once; the move to
-- `prepared` is carried by the prep PR and only edits the local documents. A readied item (in active/) is not
-- moved here: `stop` gives it back.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local id, to = pos[1], pos[2]
	if to then
		gitroot.refuseInMainCheckout("status")
	end
	if not guardLib.publishing() then
		cliLib.fail("status needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	end
	if not id then
		local listed = originLib.originPaths()
		local roots = originLib.originRoots() :: { string }
		local lines: { { id: string, text: string } } = {}
		for _, p in listed do
			-- the item's own document only: spend.md sits beside it and must not list the item twice
			local fid, file = string.match(p, "/([fdcR]%d%d%d%d)/([^/]+)$")
			if
				fid
				and file == `{fid}.md`
				and publish.allowed(p, roots)
				and frontLib.stateOfPath(p) ~= "done"
			then
				local front = frontLib.frontOf(sh.git({ "show", `origin/main:{p}` }))
				local st = statusLib.effective(front, frontLib.stateOfPath(p))
				-- c0278: a closed issue is finished, like a done one
				if st ~= "closed" then
					table.insert(lines, {
						id = fid,
						text = `{fid} {st} {front.title or ""}`,
					})
				end
			end
		end
		-- heartbeat markers (c0265): lost claims first, longest silent first; parked and unconfirmed ones tagged
		local j = hb.judgeAll(listed)
		if j.beatsError then
			stdio.ewrite("status: heartbeats unreadable\n")
		end
		for _, p in j.problems do
			stdio.ewrite(`status: {p}\n`)
		end
		local by: { [string]: heartbeat.Verdict } = {}
		for _, v in j.verdicts do
			by[v.id] = v
		end
		local firsts: { string } = {}
		for _, v in heartbeat.order(j.verdicts) do
			if v.kind == "lost" then
				table.insert(firsts, v.id)
			end
		end
		local function mark(l: { id: string, text: string }): string
			local v = by[l.id]
			if v == nil then
				return l.text
			elseif v.kind == "lost" then
				return `{l.text} [lost {hb.silentMinutes(v)}m]`
			elseif v.kind == "parked" then
				return `{l.text} [parked]`
			elseif v.kind == "nobeat" then
				return `{l.text} [no beat]`
			elseif v.kind == "stale" or v.kind == "unknown" then
				return `{l.text} [stale?]`
			end
			return l.text
		end
		for _, first in firsts do
			for _, l in lines do
				if l.id == first then
					print(mark(l))
				end
			end
		end
		for _, l in lines do
			if table.find(firsts, l.id) == nil then
				print(mark(l))
			end
		end
		return
	end
	if not to then
		local p = frontLib.docPath(originLib.originPaths(), id)
		if not p then
			cliLib.fail(`{id} is not on origin/main`)
		end
		print(
			statusLib.effective(
				frontLib.frontOf(sh.git({ "show", `origin/main:{p :: string}` })),
				frontLib.stateOfPath(p :: string)
			)
		)
		return
	end
	if not statusLib.parse(to) then
		cliLib.fail(`unknown status {to} (new, preparing, prepared, active, done)`)
	end
	if to == "closed" then
		cliLib.fail(`only ./zn close closes an issue: ./zn close {id} --reason "<why>"`)
	end
	if to == "active" then
		cliLib.fail(
			"only ./zn start or ./zn ready claims active: it checks the tree, the designs and the dependencies first"
		)
	end
	if to == "prepared" and process.env.ZN_FRONT_DOOR == "1" then -- f0428: it edits tracked files in this worktree
		cliLib.fail(
			`status {id} prepared: not yet available in a host repository (it edits tracked files in zn's worktree, and the tracker merge that would carry them is not built yet)`
		)
	end
	if to == "preparing" or to == "prepared" then -- f0459: the lifecycle model guard (engine/modelguard.luau)
		modelcmd.guard(if store.isRaftId(id) then `status-raft-{to}` else `status-{to}`, id)
	end
	setStatus(id, to, opts)
	if to == "preparing" then
		autospend.mark(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), id)
	elseif to == "prepared" then
		autospend.row(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), id, "prep", "")
	end
end
