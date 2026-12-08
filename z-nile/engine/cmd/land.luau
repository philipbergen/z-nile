--!strict
-- Tracker CLI command `land`, split from z-nile/engine/main.luau (c0441).
local approval = require("../approval")
local autospend = require("../autospend")
local brokerLib = require("../broker")
local cliLib = require("../cli")
local closing = require("../closing")
local costrow = require("../costrow")
local dispatcherLib = require("../dispatcher")
local frontLib = require("../front")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local guesscheck = require("../guesscheck")
local ledger = require("../ledger")
local liveemit = require("../liveemit")
local mergerecords = require("../mergerecords")
local originLib = require("../origin")
local process = require("@lune/process")
local projects = require("../projects")
local sh = require("../../lib/sh")
local spend = require("../spend")
local stdio = require("@lune/stdio")
local store = require("../store")
local trailLib = require("../trail")
local watchcmd = require("../watchcmd")

-- What a capture may change, from `git diff --name-status --no-renames origin/main HEAD`: edits (M) to backlog
-- issue documents `<root>/issues/<ID>/<ID>.md`, under a root of `base`'s registry (c0114), that say `design: draft` on
-- both sides, with the status line unchanged, and an added or edited `spend.md` in that same issue's folder (the
-- capture row committed on the branch before land). A spend.md whose issue document this land does not change is refused.
-- Returns the first refusal (naming the path), or nil.
-- The frontmatter keys in order, or nil when one repeats: frontOf reads the last copy of a key, store.withFront
-- rewrites the first, so a document with two is refused rather than read two ways.
local function frontKeys(text: string): { string }?
	local block = string.match(text, "^%-%-%-\n(.-)\n%-%-%-") or ""
	local keys: { string } = {}
	for line in string.gmatch(block .. "\n", "([^\n]*)\n") do
		local k = string.match(line, "^([%w_]+):")
		if k then
			if table.find(keys, k) then
				return nil
			end
			table.insert(keys, k)
		end
	end
	return keys
end

-- what a capture may change in an issue's frontmatter: its title, its dependencies, its tributary (f0422) and what a defect fixes (f0453); everything else stays
local CAPTURE_KEYS: { [string]: boolean } =
	{ title = true, depends_on = true, tributary = true, fixes = true }

local function captureScope(diff: string, base: string): string?
	local reg, regErr = projects.at(base)
	if not reg then
		return `cannot read the project roots at {base}: {regErr}`
	end
	local roots = projects.roots(reg :: projects.Registry)
	local seen = false
	local captured: { [string]: boolean } = {}
	local spends: { { id: string, path: string } } = {}
	local ideaFiles: { { id: string, path: string } } = {}
	local ideaReworkCache: { [string]: boolean } = {}
	local function hasOpenIdeaRework(id: string, itemRoot: string): boolean
		local key = `{itemRoot}:{id}`
		if ideaReworkCache[key] == nil then
			local rw = guesscheck.backlogReworkAt(id, base, itemRoot)
			ideaReworkCache[key] = rw ~= nil and rw.open == true and rw.needsIdea == true
		end
		return ideaReworkCache[key]
	end
	for line in string.gmatch(diff, "[^\n]+") do
		seen = true
		local kind, path = string.match(line, "^(%a)\t(.+)$")
		if not kind or not path then
			return `cannot read the diff line "{line}"`
		end
		local root, rest = projects.rootOf(path, roots)
		local spendId = if root and rest then string.match(rest, "^issues/([^/]+)/spend%.md$") else nil
		local tsvId = if root and rest
			then string.match(rest, "^issues/([^/]+)/spend%.d/[%w._%-]+%.tsv$")
			else nil
		spendId = spendId or tsvId
		if spendId and store.isIssueId(spendId) and (kind == "A" or kind == "M") then
			local mode = sh.run("git", { "ls-tree", "HEAD", "--", path })
			if not mode.ok or string.sub(mode.stdout, 1, 7) ~= "100644 " then
				return `not a capture change: {path} must stay a plain file (mode 100644)`
			end
			table.insert(spends, { id = spendId, path = path })
			continue
		end
		-- f0465: an issue with an open idea rework on base may add/edit/delete idea-review-NNN.md / idea-refute-NNN.md
		local ideaId = if root and rest
			then string.match(rest, "^issues/([^/]+)/idea%-review%-%d%d%d%.md$") or string.match(
				rest,
				"^issues/([^/]+)/idea%-refute%-%d%d%d%.md$"
			)
			else nil
		if
			ideaId
			and root
			and store.isIssueId(ideaId)
			and (kind == "A" or kind == "M" or kind == "D")
			and hasOpenIdeaRework(ideaId, root)
		then
			if kind == "A" or kind == "M" then
				local mode = sh.run("git", { "ls-tree", "HEAD", "--", path })
				if not mode.ok or string.sub(mode.stdout, 1, 7) ~= "100644 " then
					return `not a capture change: {path} must stay a plain file (mode 100644)`
				end
			end
			table.insert(ideaFiles, { id = ideaId, path = path })
			continue
		end
		local a, b = nil, nil
		if root and rest then
			a, b = string.match(rest, "^issues/([^/]+)/([^/]+)%.md$")
		end
		if kind ~= "M" or not a or a ~= b or not store.isIssueId(a) then
			return `not a capture change: {kind} {path} (a capture changes only backlog issue documents; land that through a pull request)`
		end
		captured[a] = true
		local theirs = sh.run("git", { "show", `{base}:{path}` })
		local mine = sh.run("git", { "show", `HEAD:{path}` })
		if not theirs.ok or not mine.ok then
			return `cannot read {path} on both sides`
		end
		local mode = sh.run("git", { "ls-tree", "HEAD", "--", path })
		if not mode.ok or string.sub(mode.stdout, 1, 7) ~= "100644 " then
			return `not a capture change: {path} must stay a plain file (mode 100644)`
		end
		local wasKeys, nowKeys = frontKeys(theirs.stdout), frontKeys(mine.stdout)
		if not wasKeys or not nowKeys then
			return `not a capture change: {path} repeats a frontmatter key`
		end
		local was, now = frontLib.frontOf(theirs.stdout), frontLib.frontOf(mine.stdout)
		if now.id ~= a then
			return `not a capture change: {path} must keep id: {a}`
		end
		local allowIdeaMove = root ~= nil and hasOpenIdeaRework(a, root)
		for _, keys in { wasKeys, nowKeys } do
			for _, k in keys do
				if not CAPTURE_KEYS[k] and was[k] ~= now[k] then
					if k == "idea" and allowIdeaMove and now.idea == "challenged" then
						continue
					end
					return `not a capture change: {path} changes {k}: (a capture edits only the title, depends_on, tributary, fixes and the sections)`
				end
			end
		end
		if was.design ~= "draft" or now.design ~= "draft" then
			return `not a capture change: {path} is not design: draft on both sides (design moves only through prep)`
		end
		if was.status ~= now.status then
			return `not a capture change: {path} changes its status line (./zn status moves it)`
		end
		-- c0278: after every existing refusal, a closed issue's document is never published again, and a capture never
		-- adds a closed issue to a depends_on (one definition of closed: closing.closedDoc)
		if closing.closedDoc(theirs.stdout) then
			return `not a capture change: {path} is closed (won't do): its document is never published again`
		end
		local before = store.idList(was.depends_on)
		for _, dep in store.idList(now.depends_on) do
			if not table.find(before, dep) and store.isIssueId(dep) then
				for _, r in roots do
					local depDoc = `{r}/issues/{dep}/{dep}.md`
					local listed = sh.run("git", { "ls-tree", base, "--", depDoc })
					local shown = if listed.ok and sh.trim(listed.stdout) ~= ""
						then sh.run("git", { "show", `{base}:{depDoc}` })
						else nil
					local refusedDep = closing.addedDependency(path, dep, depDoc, listed, shown)
					if refusedDep then
						return refusedDep
					end
				end
			end
		end
	end
	for _, entry in spends do
		if not captured[entry.id] then
			return `not a capture change: {entry.path} (a capture's spend record belongs to an issue document this land changes)`
		end
	end
	for _, entry in ideaFiles do
		if not captured[entry.id] then
			return `not a capture change: {entry.path} (an idea rework's review/refute file must land alongside {entry.id}.md)`
		end
	end
	if not seen then
		return "nothing to land: this branch has no change against origin/main"
	end
	return nil
end

-- An issue the landed diff touches, that already has an approval, whose contract no longer matches.
-- An issue with no approval.md is left alone (a capture, or an item prepared before approval).
local function approvedDrift(base: string): string?
	local names = sh.git({ "diff", "--name-only", base, "HEAD" })
	local seen: { [string]: boolean } = {}
	for path in string.gmatch(names, "[^\n]+") do
		local id = string.match(path, "/issues/active/([fdc]%d%d%d%d)/")
			or string.match(path, "/issues/done/([fdc]%d%d%d%d)/")
			or string.match(path, "/issues/([fdc]%d%d%d%d)/")
			or string.match(path, "/tests/acceptance/([fdc]%d%d%d%d)/")
		if id then
			seen[id] = true
		end
	end
	local ids = {}
	for id in seen do
		table.insert(ids, id)
	end
	table.sort(ids)
	for _, id in ids do
		-- A deleted document leaves the directory (check.sh remains) and store.find throws. That is
		-- captureScope's refusal, which names the path; the approval check has nothing left to read.
		local ok, found = pcall(store.find, id)
		if not ok then
			local why = tostring(found)
			if string.find(why, "has no ", 1, true) then
				continue
			end
			return why
		end
		local item = found :: store.Item?
		if item and item.kind == "issue" then
			-- f0465: an issue with an open idea/design rework on base is intentionally editing its design/idea past an older approval.md
			local rw = guesscheck.backlogReworkAt(item.id, base, item.root)
			if rw and rw.open then
				continue
			end
			local problem = approval.refusal(".", item, false)
			if problem then
				return problem
			end
		end
	end
	return nil
end

-- c0072: lands a capture without a pull request. Merge origin/main, check the scope, run the static stages (not the
-- full gate: a capture is a draft backlog document), push one commit made on top of origin/main (never a force).
-- A lost push race merges the new main and retries the push, not the gate (up to 3 tries).
return function(_pos: { string }, opts: cliLib.Opts, _usage: string)
	local branch = sh.trim(sh.run("git", { "branch", "--show-current" }).stdout)
	if string.sub(branch, 1, 8) ~= "capture-" then
		cliLib.fail("land is for capture worktrees (capture-<slug>)")
	end
	if sh.trim(sh.must("git", { "status", "--porcelain" })) ~= "" then
		cliLib.fail("the tree is not clean: commit everything first")
	end
	if not guardLib.publishing() then
		cliLib.fail("land needs publishing: an origin, and PICKMAN_PUBLISH not 0")
	end
	local root = sh.git({ "rev-parse", "--show-toplevel" })
	local raw = process.env.PICKMAN_LAND_GATE
	local override = if raw and string.match(raw, "%S") then raw else nil
	local gate = override or "z-nile/check.sh --static"
	local given = opts["-m"]
	local function take(base: string)
		local merged, why, aborted = mergerecords.mergeRef(base)
		if not merged then
			cliLib.fail(
				`merging origin/main failed{if aborted then " (merge aborted)" else " (nothing was aborted)"}: {why}\nthen run land again`
			)
		end
		originLib.refuseStale()
		local drift = approvedDrift(base)
		if drift then
			cliLib.fail(drift)
		end
		local diff = sh.must("git", { "diff", "--name-status", "--no-renames", base, "HEAD" })
		local refusal = captureScope(diff, base)
		if refusal then
			cliLib.fail(refusal)
		end
		-- f0465: landing a re-captured idea during open idea rework requires a `tracker: new <id> ...` subject
		-- checked BEFORE running the gate or pushing so a non-capture subject never pushes
		local plannedMsg = if given and given[1] and given[1] ~= "" then given[1] else nil
		local plannedSubject: string
		if plannedMsg then
			plannedSubject = string.match(plannedMsg, "^[^\n]*") or ""
		else
			local subjects = sh.git({ "log", "--reverse", "--no-merges", "--format=%s", `{base}..HEAD` })
			plannedSubject = string.match(subjects, "^[^\n]*") or "tracker: capture"
		end
		local regAt = projects.at(base)
		if regAt then
			local rootsAt = projects.roots(regAt)
			local checked: { [string]: boolean } = {}
			for line in string.gmatch(diff, "[^\n]+") do
				local _, path = string.match(line, "^(%a)\t(.+)$")
				if path then
					local itemRoot, rest = projects.rootOf(path, rootsAt)
					local id = if itemRoot and rest then string.match(rest, "^issues/([^/]+)/") else nil
					if id and itemRoot and store.isIssueId(id) and not checked[id] then
						checked[id] = true
						local rw = guesscheck.backlogReworkAt(id, base, itemRoot)
						if rw and rw.open and rw.needsIdea then
							local named = trailLib.namedIds(plannedSubject)
							if not table.find(named, id) then
								cliLib.fail(
									`{id}: has an open idea rework: land its re-capture with ./zn land -m "tracker: new {id} <title>" (got "{plannedSubject}")`
								)
							end
						end
					end
				end
			end
		end
	end
	sh.git({ "fetch", "--quiet", "origin", "main" })
	-- the merge, the scope and the first push all name this sha, so a push during the gate cannot become the
	-- parent of a tree it isn't in
	local base = sh.git({ "rev-parse", "--verify", "origin/main^{commit}" })
	take(base)
	print(`gate: {gate}{if override then " (gate overridden: PICKMAN_LAND_GATE)" else ""}`)
	if not sh.stream("bash", { "-c", gate }) then
		sh.exitIfNotStarted()
		cliLib.fail("the gate failed: nothing was pushed")
	end
	-- The gate appended its row to the cache. Fold it into the landed tree without an extra commit on the branch.
	local names = sh.git({ "diff", "--name-only", base, "HEAD" })
	local homes: { [string]: string } = {}
	for path in string.gmatch(names, "[^\n]+") do
		local id = string.match(path, "/issues/([fdc]%d%d%d%d)/[fdc]%d%d%d%d%.md$")
		if id then
			local item = store.find(id)
			if item then
				homes[id] = item.dir
			end
		end
	end
	local landIds: { string } = {}
	for id in homes do
		table.insert(landIds, id)
	end
	table.sort(landIds)
	local extra: { [string]: { ledger.Row } } = {}
	local landIO = spend.autospendIO(nil, "filed.log", dispatcherLib.homeAt)
	for _, id in landIds do
		autospend.row(landIO, id, "capture", "", { into = extra, skipMark = true })
	end
	local planned: costrow.Planned? = nil
	local foldedPaths: { string } = {}
	local function planSpend()
		planned = nil
		foldedPaths = {}
		local plannedOk, plannedOrErr = pcall(costrow.plan, root, homes, extra, false)
		if plannedOk then
			local ready = plannedOrErr :: costrow.Planned
			planned = ready
			local wroteOk, wrote = pcall(costrow.writeFiles, ready)
			if wroteOk and wrote then
				foldedPaths = wrote
			else
				planned = nil
			end
		end
	end
	local function restoreSpend()
		if planned then
			pcall(costrow.restore, planned)
			pcall(function()
				sh.git({ "reset", "--quiet" })
			end)
		end
	end
	planSpend()
	local function treeNow(): string
		if #foldedPaths == 0 then
			return sh.git({ "rev-parse", "HEAD^{tree}" })
		end
		local args = { "add", "--" }
		for _, path in foldedPaths do
			table.insert(args, path)
		end
		sh.git(args)
		return sh.git({ "write-tree" })
	end
	local message = if given and given[1] and given[1] ~= "" then given[1] else nil
	if not message then
		local subjects = sh.git({ "log", "--reverse", "--no-merges", "--format=%s", `{base}..HEAD` })
		local bodies = sh.git({ "log", "--reverse", "--no-merges", "--format=%b", `{base}..HEAD` })
		local subject = string.match(subjects, "^[^\n]*") or "tracker: capture"
		message = if bodies ~= "" then `{subject}\n\n{bodies}` else subject
	end
	local parent = base
	for _ = 1, 3 do
		local tree = treeNow()
		local sha = sh.git({ "commit-tree", tree, "-p", parent, "-m", message :: string })
		local pushed: sh.Result
		if process.env.ZN_PUBLISH_BROKER and process.env.ZN_PUBLISH_BROKER ~= "" then
			-- inside a dispatched step the agent's credential can't push to main: the dispatcher pushes it (c0117)
			local ok, said = brokerLib.request(
				process.env.ZN_PUBLISH_BROKER :: string,
				process.env.ZN_PUBLISH_TOKEN or "",
				sha,
				nil
			)
			pushed = { ok = ok, code = if ok then 0 else 1, stdout = "", stderr = said }
		else
			pushed = sh.run("git", { "push", "origin", `{sha}:refs/heads/main` })
		end
		if pushed.ok then
			if planned then
				pcall(costrow.writeBuffer, root, planned)
			end
			for _, id in landIds do
				autospend.mark(landIO, id)
			end
			sh.git({ "reset", "--hard", "--quiet", sha })
			sh.run("git", { "fetch", "--quiet", "origin", "main" })
			local suffix = if override then " (gate overridden)" else ""
			liveemit.emit("merged", { ref = sha })
			print(
				`landed {sha} on main; remove this worktree: git -C {gitroot.mainRoot()} worktree remove {root} && git -C {gitroot.mainRoot()} branch -D {branch}{suffix}`
			)
			local kickErr: any = nil
			local kicked = xpcall(watchcmd.kick, function(e)
				kickErr = e
			end)
			if not kicked then
				stdio.ewrite(`watch-net: not started ({kickErr})\n`)
			end
			return
		end
		sh.run("git", { "fetch", "--quiet", "origin", "main" })
		local now = sh.git({ "rev-parse", "--verify", "origin/main^{commit}" })
		if now == parent then
			restoreSpend()
			cliLib.fail(`the push failed (origin/main did not move): {pushed.stderr}{pushed.stdout}`)
		end
		-- origin/main moved: restore and unstage spend.d files before merging, then re-plan on the merged tree.
		restoreSpend()
		take(now)
		planSpend()
		parent = now
	end
	restoreSpend()
	cliLib.fail("lost the race to main 3 times: run land again")
end
