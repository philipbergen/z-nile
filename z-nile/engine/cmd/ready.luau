--!strict
-- Tracker CLI command `ready`, split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local hb = require("../heartbeatedge")
local idalloc = require("../idalloc")
local layergit = require("../layergit")
local lightready = require("../lightready")
local liveemit = require("../liveemit")
local mainguards = require("../mainguards")
local originLib = require("../origin")
local pathsLib = require("../paths")
local process = require("@lune/process")
local projects = require("../projects")
local promotedLib = require("../promoted")
local publish = require("../publish")
local readycheck = require("../readycheck")
local readyfacts = require("../readyfacts")
local renderLib = require("../render")
local sh = require("../../lib/sh")
local skillsLib = require("../skills")
local stack = require("../stack")
local statusLib = require("../status")
local stdio = require("@lune/stdio")
local store = require("../store")
local wsplan = require("../wsplan")

-- The project whose current root is `root`, from the working tree's registry; nil when none is.
local function projectOfRoot(root: string): string?
	local ok, reg = pcall(projects.load, ".")
	if not ok then
		return nil
	end
	local p = projects.projectOf(reg :: projects.Registry, root)
	return p and p.name
end

-- The raft's project's architecture map (c0120, c0489, f0490): the path, not the text. A project without one gets a line saying so.
local function architectureOf(raft: store.Item): string
	local home = promotedLib.homeOf(raft)
	local path = promotedLib.inHome(home, "architecture.md")
	local label = projectOfRoot(raft.root) or (if home == "." then raft.root else home)
	return if fs.isFile(path)
		then `Read \`{path}\` before you change a dependency.`
		else `({label} has no architecture.md: this project has none)`
end

-- The SKILL.md files a raft's prompt names (c0115, c0184): skills.inlined over the skills found. The prompt
-- gives the path and when to read it; it pastes none of the text.
local function namedSkills(project: string?): { string }
	return skillsLib.inlined((skillsLib.plan((skillsLib.load(".")))), project)
end

local SKILL_WHEN: { [string]: string } = {
	["zz-execute"] = "Read it first and follow it step by step. It is the protocol.",
	["zz-rules"] = "Read it before creating, moving, committing or finishing tracked work.",
	["zz-arch"] = "Read it before designing or writing tooling code.",
	["zz-test"] = "Read it before writing a spec or running the gate.",
	["zz-review"] = "Read it before the adversarial review, and give it to the reviewer.",
}

local function skillLine(path: string): string
	local name = string.match(path, "([^/]+)/SKILL%.md$") or path
	local when = SKILL_WHEN[name]
	if not when then
		if string.match(name, "%-arch$") then
			when = "Read it before designing or writing that project's code."
		elseif string.match(name, "%-test$") then
			when = "Read it before writing that project's specs."
		else
			when = "Read it before the work it governs."
		end
	end
	return `- \`{path}\` — {when}`
end

-- One `## ` section of a raft document, without the heading. Missing sections are named, not invented.
local function raftSection(text: string, heading: string): string
	local hay = "\n" .. text
	local mark = "\n## " .. heading
	local s = string.find(hay, mark, 1, true)
	if not s then
		return `(no ## {heading} section)`
	end
	local body = s + #mark
	local nxt = string.find(hay, "\n## ", body, true)
	local chunk = if nxt then string.sub(hay, body, nxt - 1) else string.sub(hay, body)
	return (string.gsub(chunk, "^%s*(.-)%s*$", "%1"))
end

-- The execution prompt of a raft: theme, order and interfaces inline; every other file named by path.
local function renderPrompt(raft: store.Item): string
	local ids = {}
	local issues = {}
	for _, m in store.members(raft.id) do
		table.insert(ids, m.id)
		local issueTitle = store.readFront(m.doc).title or m.id
		local acc = `{m.dir}/acceptance`
		local accNote = if fs.isDir(acc) then `, acceptance \`{acc}/\`` else ""
		table.insert(
			issues,
			`- {m.id} {issueTitle}: document \`{m.doc}\`, checks \`{m.dir}/check.sh\`{accNote}`
		)
	end
	local project = projectOfRoot(raft.root)
	local skills = {}
	for _, path in namedSkills(project) do
		table.insert(skills, skillLine(path))
	end
	local plan, _, planError = wsplan.workstreamPlan(raft)
	local planText = if planError then `plan unavailable: {planError}\nparallel: no` else plan
	local raftDoc = fs.readFile(raft.doc)
	local text = renderLib.render(`{renderLib.TEMPLATES}/prompt.md`, {
		RAFT_ID = raft.id,
		RAFT_TITLE = store.readFront(raft.doc).title or raft.slug,
		RAFT_TYPE = store.typeOf(raft),
		ISSUE_IDS = table.concat(ids, ", "),
		ISSUES = table.concat(issues, "\n"),
		SKILLS = table.concat(skills, "\n"),
		ARCHITECTURE = architectureOf(raft),
		ARCHITECTURE_PATH = promotedLib.inHome(promotedLib.homeOf(raft), "architecture.md"),
		RAFT_DOC = raft.doc,
		RAFT_CHECK = `{raft.dir}/check.sh`,
		THEME = raftSection(raftDoc, "Theme"),
		ORDER = raftSection(raftDoc, "Order & dependencies"),
		INTERFACES = raftSection(raftDoc, "Whole-raft design"),
		WORKSTREAMS = planText,
		PROJECT = project or raft.root,
	})
	for _, m in store.members(raft.id) do
		if store.readFront(m.doc).design ~= "ready" then
			stdio.ewrite(`warning: {m.id} is not design: ready\n`)
		end
	end
	return text
end

-- f0399, `ready <R> --on <D>`: the members of the active raft D that R may be built on, or the refusal.
local function readyOnMembers(raft: store.Item, members: { store.Item }, onId: string): { string }
	local base = store.find(onId)
	if
		not base
		or base.state ~= "active"
		or statusLib.effective(store.readFront(base.doc), base.state) ~= "active"
	then
		cliLib.fail(`--on {onId}: {onId} is not an active raft`)
	end
	local baseIssues = layergit.orderedMembers(base :: store.Item)
	local inBase: { [string]: boolean } = {}
	for _, b in baseIssues do
		inBase[b.id] = true
	end
	local isMember: { [string]: boolean } = {}
	for _, m in members do
		isMember[m.id] = true
	end
	local any = false
	local stray: string? = nil
	for _, m in members do
		for _, dep in store.idList(store.readFront(m.doc).depends_on) do
			if isMember[dep] then
				continue
			end
			if inBase[dep] then
				any = true
			else
				local found = store.find(dep)
				if not (found and found.state == "done") and not stray then
					stray =
						`--on {onId}: {m.id} depends on {dep}, which is not done and not in {onId} (a raft is built on one raft)`
				end
			end
		end
	end
	if not any then
		cliLib.fail(`--on {onId}: nothing in {raft.id} depends on {onId}`)
	end
	if stray then
		cliLib.fail(stray)
	end
	if gitroot.hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "origin" })
	end
	local have: { [number]: stack.Layer } = {}
	for _, layer in layergit.layersOf(onId) do
		have[layer.position] = layer
	end
	local below = (layergit.layerOneBase(onId, if have[1] then layergit.layerTip(have[1]) else nil))
	local ids: { string } = {}
	for i, b in baseIssues do
		local layer = have[i]
		if not layer or layer.issue ~= b.id or not layergit.layerFinished(layer, below) then
			cliLib.fail(
				`--on {onId}: {onId}'s layer for {b.id} is not finished: {raft.id} can be built on {onId} once every layer of {onId} is finished`
			)
		end
		below = layergit.layerTip(layer) or below
		table.insert(ids, b.id)
	end
	return ids
end

-- `ready <R-id|issue-id>`: claims a prepared raft, moves it and its members to active/ on origin/main (one tracker-only
-- commit, check.sh paths rewritten), pulls the main checkout and writes the ignored prompt.md. On a raft that is
-- already active it only regenerates the prompt.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	for k in opts do
		if k ~= "--on" then
			cliLib.fail(`usage: ready <R-id|issue-id> [--on <R-id>] (unknown option {k})`)
		end
	end
	local dispatched = (process.env.ZN_DISPATCH or "") ~= ""
	local onId: string? = if opts["--on"] then opts["--on"][1] else nil
	if onId and dispatched then
		cliLib.fail("--on is not for ./zn dispatch")
	end
	if onId and not store.isRaftId(onId) then
		cliLib.fail("usage: ready <R-id|issue-id> [--on <R-id>]")
	end
	local target = store.get(pos[1] or cliLib.fail("usage: ready <R-id|issue-id> [--on <R-id>]"))
	local raft = target
	-- f0464 (generalising f0420 step 3): any prepared ticket in no raft is readied alone: ready makes its single raft
	-- in the same claim commit. `light: true` stays limited to what `light.luau` accepts; `--on <R>` (outside dispatch)
	-- builds it on the finished raft that delivers its unmet dependencies.
	local singleId: string? = nil
	local function singleOf(item: store.Item, onMembers: { string }?): lightready.Check
		-- the one decision (lightready.check), made on origin/main as the walk makes it
		sh.run("git", { "fetch", "-q", "origin", "main" })
		local paths, read = lightready.originView()
		return lightready.check(item.id, paths, read, { onMembers = onMembers, dispatched = dispatched })
	end
	if target.kind == "issue" then
		local raftId = store.readFront(target.doc).raft
		if not raftId or raftId == "" then
			if not onId then
				local check = singleOf(target, nil)
				if check.why then
					cliLib.fail(
						`ready: {target.id} has no raft, and ready does not ready it alone: {check.why}`
					)
				end
			end
			singleId = target.id
		else
			raft = store.get(raftId)
		end
	end
	if raft.kind ~= "raft" and not singleId then
		cliLib.fail(`{raft.id} is not a raft`)
	end
	mainguards.mainCheckoutGuards("ready")
	local pulled = mainguards.pullMain()
	if pulled then
		cliLib.fail(`ready: cannot fast-forward the main checkout: {pulled}`)
	end
	local readiedNow = false
	if singleId then
		-- judged again on the tree just pulled (after readyOnMembers when --on was given), then published as ONE
		-- tracker-only commit: the raft's folder is created in active/ and the ticket moves beside it, stamped with
		-- the same claim, raft: line written
		local issue = store.get(singleId)
		local onMembers: { string }? = if onId then readyOnMembers(issue, { issue }, onId) else nil
		local check = singleOf(issue, onMembers)
		if check.why then
			cliLib.fail(`ready: {issue.id} has no raft, and ready does not ready it alone: {check.why}`)
		end
		local chosen = ""
		local isLight = false
		local claim = boardrefresh.claimStamp()
		originLib.refuseStale()
		local lr = boardrefresh.published(publish.commit(".", function(paths, read, _roots, counter)
			local doc = frontLib.docPath(paths, issue.id)
			local text = doc and read(doc)
			if not doc or not text then
				return `{issue.id} is not on origin/main`
			end
			local front = frontLib.frontOf(text)
			-- the one decision ready makes, on the snapshot this publish is built from (lightready.check)
			local verdict =
				lightready.check(issue.id, paths, read, { onMembers = onMembers, dispatched = dispatched })
			if verdict.why then
				return `{issue.id} has no raft, and ready does not ready it alone on origin/main: {verdict.why}`
			end
			isLight = verdict.light == true
			local _, _, root = publish.itemPath(doc)
			local known = originLib.idsOf(paths, "raft")
			for _, other in store.all("raft") do
				table.insert(known, other.id)
			end
			local n, raise, err = idalloc.reserve("raft", known, read, counter)
			if err then
				return err
			end
			chosen = store.formatId("R", n or statusLib.nextNumber(known))
			local dirs = {
				[issue.id] = store.dirFor("issue", "active", issue.id, root :: string),
				[chosen] = store.dirFor("raft", "active", chosen, root :: string),
			}
			local source = string.sub(doc, 1, #doc - #issue.id - 4)
			local changes: { publish.Change } = {}
			for _, p in paths do
				local fid, rel = publish.itemPath(p)
				if not fid or fid ~= issue.id or not rel or source ~= string.sub(p, 1, #p - #rel - 1) then
					continue
				end
				local body = read(p)
				if not body then
					return `cannot read {p} on origin/main`
				end
				if rel == `{fid}.md` then
					body = frontLib.withFront(frontLib.withFront(body, "status", claim), "raft", chosen)
				elseif rel == "check.sh" then
					body = pathsLib.rewrite(body, dirs)
				end
				table.insert(changes, { path = `{dirs[fid :: string]}/{rel}`, from = p, content = body })
			end
			local vars = {
				ID = chosen,
				TYPE = front.type or store.typeOf(issue),
				TITLE = front.title or issue.id,
				SLUG = front.slug or issue.id,
				SINGLE = "true",
				ISSUES = issue.id,
				DATE = cliLib.today(),
				PROJECT = renderLib.projectNameOf(root :: string),
			}
			local rdoc = frontLib.withFront(
				frontLib.withFront(
					renderLib.render(`{renderLib.TEMPLATES}/raft/doc.md`, vars),
					"status",
					claim
				),
				"design",
				"ready"
			)
			if isLight then
				rdoc = frontLib.withFront(rdoc, "light", "true")
			end
			if front.tributary and front.tributary ~= "" then
				rdoc = frontLib.withFront(rdoc, "tributary", front.tributary) -- f0420: the single raft carries its ticket's tributary
			end
			local function fill(heading: string, body: string)
				rdoc = string.gsub(rdoc, `(## {heading}\n)<!%-%-.-%-%->`, function(h: string): string
					return h .. body
				end)
			end
			fill(
				"Theme",
				if isLight
					then `The light path: {issue.id} is one easy ticket in no raft, so ready made this single raft for it in its claim commit (f0420). There is no rafting step: the final review is its one review, as for every raft.`
					else `{issue.id} is one ticket in no raft, so ready made this single raft for it in its claim commit (f0464). There is no rafting step: it is built and reviewed as any raft, on its own branch and pull request.`
			)
			fill("Order & dependencies", issue.id)
			table.insert(changes, { path = `{dirs[chosen]}/{chosen}.md`, content = rdoc })
			table.insert(changes, {
				path = `{dirs[chosen]}/check.sh`,
				content = renderLib.render(`{renderLib.TEMPLATES}/raft/check.sh`, vars),
				mode = "100755",
			})
			if raise then
				table.insert(changes, raise)
			end
			return changes
		end, function()
			return lightready.claimMessage(chosen, issue.id, {
				dispatched = dispatched,
				on = onId,
				light = isLight,
			})
		end, nil, { lightClaim = true }))
		if not lr.ok then
			cliLib.fail(`ready: {lr.reason}`)
		end
		local failedLight = mainguards.pullMain()
		if failedLight then
			cliLib.fail(
				`readied on origin/main, but pulling the main checkout failed: {failedLight}; run ./zn ready again on the raft it made (it regenerates the prompt)`
			)
		end
		raft = store.get(chosen)
		readiedNow = true
		-- c0275: ready is a claim publish: its first beat is a ref push from the main checkout (no mark, no beater there)
		hb.firstBeat(raft.id, frontLib.frontOf(fs.readFile(raft.doc)).status or "")
	end
	raft = store.get(raft.id) -- the tree is now origin/main
	local st = statusLib.effective(frontLib.frontOf(fs.readFile(raft.doc)), raft.state)
	local reissue = raft.state == "active" and st == "active"
	local ids: { string } = {}
	local members = store.members(raft.id)
	for _, m in members do
		table.insert(ids, m.id)
	end
	if not reissue then
		-- d0298: the grouped: record (and its review) is judged before any member's approval, from origin/main (the
		-- tree just pulled), so a member redesigned since grouping is named with both record hashes, what z-raft must
		-- redo, instead of being refused as a stale approval. The carried move below judges it again on the tree it
		-- publishes.
		local function recordRefusal(paths: { string }, read: (string) -> string?): string?
			local rp = frontLib.docPath(paths, raft.id)
			local rt = rp and read(rp)
			if not rp or not rt then
				return `{raft.id} is not on origin/main`
			end
			local built: { readycheck.Member } = {}
			for _, m in members do
				local mp = frontLib.docPath(paths, m.id)
				if mp then
					table.insert(built, {
						id = m.id,
						design = "",
						doc = "",
						deps = {},
						files = originLib.treeFolderFiles(paths, read, string.sub(mp, 1, #mp - #m.id - 4)),
						specs = {},
						approval = nil,
						approvalFile = "",
					})
				end
			end
			return readycheck.record(
				raft.id,
				frontLib.frontOf(rt).grouped,
				built,
				originLib.treeFolderFiles(paths, read, string.sub(rp, 1, #rp - #raft.id - 4))
			)
		end
		if raft.state == "backlog" and st == "prepared" then
			local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main" })
			if not listed.ok then
				cliLib.fail("ready: cannot list origin/main")
			end
			local onOrigin: { string } = {}
			for p in string.gmatch(listed.stdout, "[^\n]+") do
				table.insert(onOrigin, p)
			end
			local early = recordRefusal(onOrigin, function(p: string): string?
				local shown = sh.run("git", { "show", `origin/main:{p}` })
				return if shown.ok then shown.stdout else nil
			end)
			if early then
				cliLib.fail(`ready: {early}`)
			end
		end
		-- The checks work next makes on origin/main (readycheck.reason; work next judges the record first too, in
		-- workread.blockFor), on the tree just pulled. The publish below judges the record again on the snapshot, so a
		-- redesign that lands between the two is still refused. Neither call here is work next.
		local onMembers: { string }? = nil
		if onId then
			onMembers = readyOnMembers(raft, members, onId)
		end
		local refused = readyfacts.reason(raft, members, dispatched, onMembers)
		if refused then
			cliLib.fail(refused)
		end
		-- f0399: how it was readied is recorded where no worktree can edit it, the ready commit's trailers
		local trailers = ""
		if not dispatched then
			trailers = "\n\nLands: approved"
			if onId then
				trailers ..= `\nOn: {onId}`
			end
		end
		local all = { raft.id }
		for _, id in ids do
			table.insert(all, id)
		end
		local r = frontLib.moveOnOrigin(
			all,
			"active",
			boardrefresh.claimStamp(),
			`tracker: ready {raft.id} {store.readFront(raft.doc).title or raft.slug}{trailers}`,
			function(id: string, cur: string): string?
				if not statusLib.canMove(cur, "active") then
					return `{id} is {cur} on origin/main, not prepared`
				end
				return nil
			end,
			-- c0116 (review 002 F1, 004 F1): a member redesigned since z-raft grouped it is never handed out under the
			-- old review; read from the tree being published, so a redesign landing after the pull is seen too
			recordRefusal
		)
		if not r.ok then
			cliLib.fail(`ready: {r.reason}`)
		end
		local failed = mainguards.pullMain()
		if failed then
			cliLib.fail(
				`readied on origin/main, but pulling the main checkout failed: {failed}; fix it and run ready again (it regenerates the prompt)`
			)
		end
		raft = store.get(raft.id)
		hb.firstBeat(raft.id, frontLib.frontOf(fs.readFile(raft.doc)).status or "") -- c0275, as above
	end
	local text = renderPrompt(raft)
	local path = gitroot.promptPath(raft.root, raft.id)
	sh.writeReplacing(path, text)
	local plan, _, planError = wsplan.workstreamPlan(raft)
	local parallel = if planError then "parallel: no" else string.match(plan, "[^\n]*$") :: string
	if readiedNow or not reissue then
		liveemit.emit("readied", { raft = raft.id, project = liveemit.projectOf(raft.root) })
	end
	print(`{if reissue and not readiedNow then "regenerated" else "readied"} {raft.id}`)
	print(`prompt for {raft.id} ({table.concat(ids, ", ")}): {#text} chars -> {path}`)
	print(parallel)
end
