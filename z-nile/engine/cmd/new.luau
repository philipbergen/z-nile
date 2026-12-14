--!strict
-- Tracker CLI command `new`, split from z-nile/engine/main.luau (c0441).
local autospend = require("../autospend")
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local dispatcherLib = require("../dispatcher")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local hb = require("../heartbeatedge")
local idalloc = require("../idalloc")
local idsLib = require("../ids")
local lifecycle = require("../lifecycle")
local originLib = require("../origin")
local process = require("@lune/process")
local projects = require("../projects")
local projroot = require("../projroot")
local publish = require("../publish")
local renderLib = require("../render")
local sh = require("../../lib/sh")
local spend = require("../spend")
local stamps = require("../stamps")
local statusLib = require("../status")
local store = require("../store")
local tributaries = require("../tributaries")

local function raftIsActiveHere(): boolean
	return gitroot.currentRaft() ~= nil
end

-- Offline: the local counter when there is one (never written), else the old rule.
local function localNumber(space: string, legacy: () -> number): number
	local c = idalloc.localCounters()
	if c then
		return idsLib.nextFree(cliLib.asSpace(space), c, idalloc.localIds(space))
	end
	return legacy()
end

-- The issue document with `--desc` (when given) in place of the Problem section's comment, and with `--fixes <id>[,<id>...]`
-- (f0453, a defect only; an emergent defect defaults to its `--raft`) as its `fixes:` list, which rework counting reads.
local function withDesc(doc: string, opts: { [string]: { string } }): string
	local isDefect = string.find(doc, "\ntype: defect\n", 1, true) ~= nil
	local fixes = opts["--fixes"] and opts["--fixes"][1]
	if fixes and not isDefect then
		cliLib.fail("--fixes names what a defect fixes: it is for `new issue d`")
	end
	-- an emergent defect is found inside its raft's open work, so it fixes that raft unless told otherwise (f0453)
	if not fixes and isDefect and opts["--raft"] and opts["--raft"][1] then
		fixes = opts["--raft"][1]
	end
	if fixes then
		local named: { string } = {}
		for part in string.gmatch(fixes, "[^,]+") do
			local id = sh.trim(part)
			if not string.match(id, "^[fdcR]%d%d%d%d$") then
				cliLib.fail(`--fixes: {id} is not an issue or raft id (--fixes f0033,R0044)`)
			end
			table.insert(named, id)
		end
		if #named == 0 then
			cliLib.fail("--fixes needs at least one id")
		end
		doc = frontLib.withFront(doc, "fixes", `[{table.concat(named, ", ")}]`)
	end
	local desc = opts["--desc"] and opts["--desc"][1]
	if not desc then
		return doc
	end
	return (string.gsub(doc, "## Problem\n<!%-%-.-%-%->", function()
		return "## Problem\n" .. desc
	end, 1))
end

-- c0114's execution window: origin/main can be read but has no registry (c0114 has not landed). The branch's engine
-- then makes no item, offline (PICKMAN_PUBLISH=0) included: it would number from the local tracker/next, the number
-- main's next capture takes. Captures come from the main checkout, whose engine predates the registry. Called after
-- refuseStale, which fetches when publishing; offline, origin/main is as last fetched, and the message says so.
local function refuseInWindow(what: string)
	if not gitroot.hasOrigin() or not sh.run("git", { "rev-parse", "--verify", "-q", "origin/main" }).ok then
		return
	end
	local _, why = projects.at("origin/main")
	if why and string.find(why, `has no {projects.FILE}`, 1, true) then
		if not guardLib.publishing() then
			cliLib.fail(
				`{what}: origin/main as last fetched has no {projects.FILE}: fetch (./zn sync --fetch) if c0114 has landed; otherwise capture from the main checkout until it does, never offline here`
			)
		end
		cliLib.fail(
			`{what}: origin/main has no {projects.FILE} (c0114 has not landed): capture from the main checkout until it does, never offline here`
		)
	end
end

return function(pos: { string }, opts: cliLib.Opts, usage: string)
	gitroot.refuseInMainCheckout("new")
	local what = pos[1]
	if what == "issue" then
		local prefix, slug = pos[2], pos[3]
		if not (prefix and store.TYPES[prefix] and slug) then
			cliLib.fail("usage: new issue <f|d|c> <slug> [--raft R0010] [--project <name>]")
		end
		if not string.match(slug, "^[a-z][a-z0-9%-]*$") then
			cliLib.fail(`invalid slug: {slug} (lowercase words joined by hyphens)`)
		end
		originLib.refuseStale()
		refuseInWindow("new issue")
		local raftId = opts["--raft"] and opts["--raft"][1]
		-- an emergent issue's raft gives its project; any other issue's comes from --project or the directory
		local root = if raftId and not opts["--project"] then "" else projroot.projectRoot(opts, "new issue")
		if raftId then
			local raft = store.get(raftId) -- an unknown raft fails here
			-- an emergent issue lives beside its raft, in the raft's project
			if opts["--project"] and root ~= raft.root then
				cliLib.fail(
					`--raft {raftId} is in {raft.root}: an emergent issue is made in its raft's project`
				)
			end
			root = raft.root
			local current = gitroot.currentRaft()
			if not current or current.id ~= raftId then
				cliLib.fail(
					`--raft {raftId}: an emergent issue is made on the raft's own branch, in its worktree (./zn worktree {raftId})`
				)
			end
		end
		local state: store.State = if raftId then "active" else "backlog"
		-- c0282: an emergent issue is rafted from the start, so its `rafted` row names who made it
		local actor: string?, via: string? = nil, nil
		if raftId then
			actor, via = lifecycle.who(opts)
		end
		if state == "backlog" and guardLib.publishing() then
			local chosen = ""
			originLib.refuseStale()
			local r = boardrefresh.published(publish.commit(".", function(paths, read, roots, counter)
				if not table.find(roots, root) then
					return `{root} is not a project root in origin/main's {projects.FILE}`
				end
				local ids = originLib.idsOf(paths, "issue")
				for _, id in idalloc.localIds("issue") do
					table.insert(ids, id)
				end
				local n, raise, err = idalloc.reserve("issue", ids, read, counter)
				if err then
					return err
				end
				chosen = store.formatId(prefix, n or statusLib.nextNumber(ids))
				local vars = {
					ID = chosen,
					TYPE = store.TYPES[prefix],
					TITLE = cliLib.title(slug),
					SLUG = slug,
					RAFT = "",
					EMERGENT = "false",
					DATE = cliLib.today(),
				}
				local doc = withDesc(renderLib.render(`{renderLib.TEMPLATES}/issue/doc.md`, vars), opts)
				local changes: { publish.Change } = {
					{
						path = `{root}/issues/{chosen}/{chosen}.md`,
						content = frontLib.withFront(
							frontLib.withFront(doc, "idea", "unchallenged"),
							"status",
							stamps.stamp("new")
						),
					},
					{
						path = `{root}/issues/{chosen}/check.sh`,
						content = renderLib.render(`{renderLib.TEMPLATES}/issue/check.sh`, vars),
						mode = "100755",
					},
				}
				if raise then
					table.insert(changes, raise)
				end
				return changes
			end, function()
				return `tracker: new {chosen} {slug}`
			end))
			if not r.ok then
				cliLib.fail(
					-- in a host (f0428) no hint: a ticket made locally there leaves untracked files that stop the next command
					if string.find(r.reason or "", `has no {projects.FILE}`, 1, true)
							or process.env.ZN_FRONT_DOOR == "1"
						then `new: could not publish to origin/main: {r.reason}`
						else `new: could not publish to origin/main: {r.reason}\n(PICKMAN_PUBLISH=0 creates it locally instead)`
				)
			end
			-- inside a raft's worktree the stub reaches the branch with the final merge of origin/main
			if not raftIsActiveHere() then
				originLib.mergeOrigin()
			end
			autospend.mark(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), chosen)
			-- started by a host's front door (ZN_ABSOLUTE_PATHS), the caller is not in this checkout: print where the file is
			print(
				`{if process.env.ZN_ABSOLUTE_PATHS == "1"
					then string.gsub(process.cwd, "/+$", "") .. "/"
					else ""}{root}/issues/{chosen}/{chosen}.md`
			)
			return
		end
		-- an emergent issue reserves its number on origin/main (only the counter is pushed); offline, the local counter
		local reserved = if guardLib.publishing()
			then idalloc.reserveOnOrigin("issue", idalloc.localIds("issue"))
			else nil
		local n = reserved
			or localNumber("issue", function()
				return store.nextNumber("issue", originLib.originIds("issue"))
			end)
		local id = store.formatId(prefix, n)
		local dir = store.dirFor("issue", state, id, root)
		fs.writeDir(dir)
		local vars = {
			ID = id,
			TYPE = store.TYPES[prefix],
			TITLE = cliLib.title(slug),
			SLUG = slug,
			RAFT = raftId or "",
			EMERGENT = if state == "active" then "true" else "false",
			DATE = cliLib.today(),
		}
		fs.writeFile(
			`{dir}/{id}.md`,
			frontLib.withFront(
				withDesc(renderLib.render(`{renderLib.TEMPLATES}/issue/doc.md`, vars), opts),
				"idea",
				"unchallenged"
			)
		)
		fs.writeFile(`{dir}/check.sh`, renderLib.render(`{renderLib.TEMPLATES}/issue/check.sh`, vars))
		sh.must("chmod", { "+x", `{dir}/check.sh` })
		if raftId and actor then
			lifecycle.append(dir, id, "rafted", actor, lifecycle.prov().raftDetail(raftId, via))
		end
		autospend.mark(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), id)
		print(
			`{if process.env.ZN_ABSOLUTE_PATHS == "1" then string.gsub(process.cwd, "/+$", "") .. "/" else ""}{dir}/{id}.md`
		)
	elseif what == "raft" then
		local rtype, slug = pos[2], pos[3]
		if not (rtype and store.PREFIX[rtype] and slug) then
			cliLib.fail(
				"usage: new raft <feature|defect|chore> <slug> <issue>... [--single] [--project <name>]"
			)
		end
		-- the raft's project comes from --project or the directory, and holds every member (c0114)
		local wanted = projroot.projectRoot(opts, "new raft")
		originLib.refuseStale()
		refuseInWindow("new raft")
		if not string.match(slug, "^[a-z][a-z0-9%-]*$") then
			cliLib.fail(`invalid slug: {slug} (lowercase words joined by hyphens)`)
		end
		-- c0282: each member gets a `rafted` row; who is read before anything is published
		local actor, via = lifecycle.who(opts)
		for i = 4, #pos do
			local member = store.find(pos[i])
			if member then
				lifecycle.check(member.dir)
			end
		end
		if guardLib.publishing() then
			if sh.git({ "status", "--porcelain" }) ~= "" then
				cliLib.fail(
					"working tree is not clean: commit or stash first (new raft merges origin/main right after it claims)"
				)
			end
			local ids: { string } = {}
			for i = 4, #pos do
				table.insert(ids, pos[i])
			end
			if #ids == 0 then
				cliLib.fail("a raft needs at least one issue")
			end
			local chosen = ""
			local root = ""
			-- c0116: one fresh value, so `release` and the same-claim test never mistake another raft's claim for it
			local claim = boardrefresh.freshStamp("preparing")
			originLib.refuseStale()
			local r = boardrefresh.published(publish.commit(".", function(paths, read, roots, counter)
				-- a raft lives in its members' project, and never spans two (c0114)
				root = ""
				for _, id in ids do
					local path = frontLib.docPath(paths, id)
					local at: string? = nil
					if path then
						at = select(3, publish.itemPath(path))
					end
					if at then
						if root ~= "" and at ~= root then
							return `a raft holds issues of one project: {id} is in {at}, not {root}`
						end
						if at ~= wanted then
							return `the raft is made in {wanted}: {id} is in {at}`
						end
						root = at
					end
				end
				if root ~= "" and not table.find(roots, root) then
					return `{root} is not a project root in origin/main's {projects.FILE}`
				end
				local known = originLib.idsOf(paths, "raft")
				for _, raft in store.all("raft") do
					table.insert(known, raft.id)
				end
				local n, raise, err = idalloc.reserve("raft", known, read, counter)
				if err then
					return err
				end
				chosen = store.formatId("R", n or statusLib.nextNumber(known))
				local changes: { publish.Change } = {}
				-- c0116: the members are all `new` (the old prep: each is claimed with the raft's stamp) or all
				-- `prepared` with a ready design (z-raft: the stamp claims the raft only, and a prepared member is never
				-- restamped). Membership itself is each issue's `raft:` line, written in this worktree and carried by the
				-- rafting PR: two PRs that raft one issue edit that one line, so the second cannot merge cleanly.
				local kinds: { [string]: boolean } = {}
				local solo: string? = nil
				local lines: { string? } = {}
				for _, id in ids do
					local path = frontLib.docPath(paths, id)
					local text = path and read(path)
					if not path or not text then
						return `{id} is not on origin/main`
					end
					local front = frontLib.frontOf(text)
					table.insert(lines, front.tributary)
					local owner = front.raft
					if owner and owner ~= "" then
						return `{id} already belongs to {owner}`
					end
					local st = statusLib.effective(front, frontLib.stateOfPath(path))
					if frontLib.stateOfPath(path) ~= "backlog" then
						return `{id} is {st} on origin/main: a raft takes backlog issues only`
					end
					if st == "prepared" and front.design ~= "ready" then
						return `{id} is prepared on origin/main without design: ready`
					end
					if st ~= "new" and st ~= "prepared" then
						return `{id} is {st} on origin/main, not new or prepared`
					end
					kinds[st] = true
					if front.solo == "true" then
						solo = id
					end
					if store.TYPES[string.sub(id, 1, 1)] ~= rtype then
						return `{id} is a {store.TYPES[string.sub(id, 1, 1)]}; a {rtype} raft cannot contain it`
					end
					-- only `status:` is written: `raft:` sits beside `depends_on:`, which a capture PR may be editing
					if st == "new" then
						table.insert(
							changes,
							{ path = path, content = frontLib.withFront(text, "status", claim) }
						)
					end
				end
				if kinds.new and kinds.prepared then
					return "a raft is made of new issues (claimed with it) or of prepared ones (z-raft), not both"
				end
				if solo and #ids > 1 then
					return `{solo} is solo: true (a recorded user decision): it is rafted alone`
				end
				local vars = {
					ID = chosen,
					TYPE = rtype,
					TITLE = cliLib.title(slug),
					SLUG = slug,
					SINGLE = if opts["--single"] then "true" else "false",
					ISSUES = table.concat(ids, ", "),
					DATE = cliLib.today(),
					PROJECT = renderLib.projectNameOf(root),
				}
				-- f0420: the raft carries its members' common tributary (empty when they differ)
				local raftText = frontLib.withFront(
					renderLib.render(`{renderLib.TEMPLATES}/raft/doc.md`, vars),
					"status",
					claim
				)
				local common = tributaries.common(lines)
				if common then
					raftText = frontLib.withFront(raftText, "tributary", common)
				end
				table.insert(changes, {
					path = `{root}/rafts/{chosen}/{chosen}.md`,
					content = raftText,
				})
				table.insert(changes, {
					path = `{root}/rafts/{chosen}/check.sh`,
					content = renderLib.render(`{renderLib.TEMPLATES}/raft/check.sh`, vars),
					mode = "100755",
				})
				if raise then
					table.insert(changes, raise)
				end
				return changes
			end, function()
				return `tracker: new raft {chosen} {slug}`
			end))
			if not r.ok then
				cliLib.fail(`new raft: {r.reason}`)
			end
			-- this checkout's claim: a re-run here resumes it, and `release` gives back only a claim it finds here
			stamps.rememberClaim(chosen, claim)
			hb.firstBeat(chosen, claim)
			originLib.mergeOrigin()
			-- membership is written locally and committed, so later merges of origin/main stay clean
			local grouped: { string } = {}
			for _, id in ids do
				local item = store.get(id)
				store.setFront(item.doc, "raft", chosen)
				sh.git({ "add", item.doc })
				lifecycle.append(item.dir, id, "rafted", actor, lifecycle.prov().raftDetail(chosen, via))
				if statusLib.effective(frontLib.frontOf(fs.readFile(item.doc)), item.state) == "prepared" then
					table.insert(grouped, id)
				end
			end
			if #grouped > 0 then
				local raftDoc = store.get(chosen).doc
				frontLib.recordGrouped(raftDoc, grouped)
				sh.git({ "add", raftDoc })
			end
			sh.git({ "commit", "--quiet", "-m", `tracker: {chosen} members` })
			autospend.mark(spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt), chosen)
			print(`{root}/rafts/{chosen}/{chosen}.md`)
			return
		end
		local members: { store.Item } = {}
		for i = 4, #pos do
			local issue = store.get(pos[i])
			if store.typeOf(issue) ~= rtype then
				cliLib.fail(`{issue.id} is a {store.typeOf(issue)}; a {rtype} raft cannot contain it`)
			end
			local current = store.readFront(issue.doc).raft
			if current and current ~= "" then
				cliLib.fail(`{issue.id} already belongs to {current}`)
			end
			table.insert(members, issue)
		end
		if #members == 0 then
			cliLib.fail("a raft needs at least one issue")
		end
		local root = members[1].root
		for _, m in members do
			if m.root ~= root then
				cliLib.fail(`a raft holds issues of one project: {m.id} is in {m.root}, not {root}`)
			end
		end
		if root ~= wanted then
			cliLib.fail(`the raft is made in {wanted}: {members[1].id} is in {root}`)
		end
		local id = store.formatId(
			"R",
			localNumber("raft", function()
				return store.nextNumber("raft", originLib.originIds("raft"))
			end)
		)
		local dir = store.dirFor("raft", "backlog", id, root)
		fs.writeDir(dir)
		local ids: { string } = {}
		for _, m in members do
			table.insert(ids, m.id)
			store.setFront(m.doc, "raft", id)
			lifecycle.append(m.dir, m.id, "rafted", actor, lifecycle.prov().raftDetail(id, via))
		end
		local vars = {
			ID = id,
			TYPE = rtype,
			TITLE = cliLib.title(slug),
			SLUG = slug,
			SINGLE = if opts["--single"] then "true" else "false",
			ISSUES = table.concat(ids, ", "),
			DATE = cliLib.today(),
			PROJECT = renderLib.projectNameOf(root),
		}
		local localLines: { string? } = {}
		for _, m in members do
			table.insert(localLines, store.readFront(m.doc).tributary)
		end
		local localCommon = tributaries.common(localLines)
		local localText = renderLib.render(`{renderLib.TEMPLATES}/raft/doc.md`, vars)
		if localCommon then
			localText = frontLib.withFront(localText, "tributary", localCommon)
		end
		fs.writeFile(`{dir}/{id}.md`, localText)
		fs.writeFile(`{dir}/check.sh`, renderLib.render(`{renderLib.TEMPLATES}/raft/check.sh`, vars))
		sh.must("chmod", { "+x", `{dir}/check.sh` })
		print(`{dir}/{id}.md`)
	else
		cliLib.fail(usage)
	end
end
