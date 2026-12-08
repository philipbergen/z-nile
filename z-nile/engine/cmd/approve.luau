--!strict
-- Tracker CLI command `approve`, split from z-nile/engine/main.luau (c0441).
local agentenv = require("../agentenv")
local approval = require("../approval")
local approverun = require("../approverun")
local approvewalk = require("../approvewalk")
local board = require("../board")
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local contract = require("../contract")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local guesscheck = require("../guesscheck")
local layergit = require("../layergit")
local lifecycle = require("../lifecycle")
local liveemit = require("../liveemit")
local openlist = require("../openlist")
local originLib = require("../origin")
local places = require("../approveplace")
local process = require("@lune/process")
local projects = require("../projects")
local projroot = require("../projroot")
local publish = require("../publish")
local readycheck = require("../readycheck")
local sendback = require("../sendback")
local sh = require("../../lib/sh")
local stack = require("../stack")
local store = require("../store")
local themewrite = require("../themewrite")

local function contractDirty(paths: { string }): string?
	local args = { "status", "--porcelain", "--" }
	for _, path in paths do
		table.insert(args, path)
	end
	local out = sh.git(args)
	local line = string.match(out, "^([^\n]+)")
	if not line or line == "" then
		return nil
	end
	return line
end

-- `approve <issue-id>` records the contract hash in the issue's approval.md and makes it count in the same command
-- (c0369): it finds the place (the worktree of the issue's prep branch, the worktree it runs in, or origin/main through
-- a detached worktree of its own), records there, and publishes approval.md to origin/main or pushes the branch.
-- `--publish` only retries a recorded approval. `--check` reads: it says whether the latest row still matches, and
-- which part changed.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	-- f0423: the walkthrough forms (a raft, --walk, no scope, --queue, --ruling, --apply); a bare issue id is the old form
	local handled = approvewalk.run(pos, opts, {
		fail = cliLib.fail,
		terminal = cliLib.stdinIsTerminal,
		hasOrigin = gitroot.hasOrigin,
		worktrees = gitroot.worktrees,
		projectRoot = function(): string?
			return projroot.listedRoot(opts)
		end,
		-- f0437: the themes facts carry the approval counts of the queue just made, so they are made again with it (main checkout only)
		refreshThemes = function(root: string)
			if gitroot.inMainCheckout() then
				themewrite.refresh(
					root,
					board.collect(nil, root),
					sh.git({ "-C", root, "rev-parse", "--short", "HEAD" })
				)
			end
		end,
	})
	if handled then
		return
	end
	for k in opts do
		if k ~= "--check" and k ~= "--publish" then
			cliLib.fail(`usage: approve <issue-id> [--check|--publish] (unknown option {k})`)
		end
	end
	if #pos ~= 1 or (opts["--check"] and opts["--publish"]) then
		cliLib.fail("usage: approve <issue-id> [--check|--publish]")
	end
	local id = pos[1]
	local onlyCheck = opts["--check"] ~= nil
	if not onlyCheck then
		local dispatched = process.env.ZN_DISPATCH
		if dispatched and dispatched ~= "" then
			cliLib.fail(
				`{id}: approve is refused while ZN_DISPATCH is set. Run ./zn approve {id} yourself, in a terminal.`
			)
		end
		local marker = agentenv.firstSet(process.env :: any, agentenv.MARKERS)
		if marker then
			cliLib.fail(approvewalk.markerRefusal(`{id}: `, marker))
		end
		local session = process.env.ZN_APPROVE_SESSION
		if session and session ~= "" then
			cliLib.fail(
				`{id}: approve is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records an approval. Write rulings with ./zn approve --ruling, then ask the person to run ./zn approve --apply {session} in a terminal.`
			)
		end
		if not cliLib.stdinIsTerminal() then
			cliLib.fail(
				`{id}: approve is refused without a terminal on stdin. Run ./zn approve {id} yourself, in a terminal.`
			)
		end
	end
	-- c0369 review 001 F3: a raft id is refused for what it is before placement, which looks only for issues and would
	-- otherwise say there is nothing to approve; the shape is enough, since a prep's design is unknown to this checkout
	if string.match(id, "^R%d+$") then
		cliLib.fail(`approve takes an issue ({id} is a raft)`)
	end
	-- c0369: the command finds the design itself. It acts in the worktree of the issue's prep branch (prep-<slug>) or the
	-- worktree it runs in, when that holds a design of its own, or, for a design that is on origin/main, in a detached
	-- worktree of origin/main it makes and removes. ZN_APPROVE_IN names the checkout a placed run acts in; it skips
	-- placement only: every refusal above has already run in this process, and the main checkout is still refused.
	local top = sh.git({ "rev-parse", "--show-toplevel" })
	local publishOnly = opts["--publish"] ~= nil
	if not onlyCheck and gitroot.hasOrigin() and process.env.ZN_APPROVE_IN ~= top then
		sh.run("git", { "fetch", "-q", "origin", "main" })
		local trees = gitroot.worktrees()
		local root = trees[1].path
		-- a name ./zn worktree cannot make, so no person's worktree is ever in the way
		local scratch = `{root}/.worktree/.approve-{id}`
		local detached = false
		local listed = false
		for _, w in trees do
			if w.path == scratch then
				listed, detached = true, w.branch == nil
			end
		end
		local mainCopy, seen = places.load(id, top, scratch, trees)
		-- f0465: mark any copy whose approval predates a rework so approveplace.choose doesn't skip re-approval
		if mainCopy and mainCopy.active then
			sh.run("git", { "fetch", "-q", "origin" })
		end
		local rwEntriesPlace = guesscheck.readOriginRework(id, "origin/main")
		if #rwEntriesPlace > 0 then
			local sendbackPlace = sendback
			local layerState: "backlog" | "unfinished" | "finished" = "backlog"
			local finishPid: string? = nil
			if mainCopy and mainCopy.active and mainCopy.raft then
				layerState, finishPid = layergit.layerReworkState(mainCopy.raft, id)
			end
			local function markReworked(c: places.Copy?)
				if not c then
					return
				end
				local st = sendbackPlace.state(
					rwEntriesPlace,
					c.ready,
					c.hash or "",
					if c.active then layerState else "backlog",
					if c.active then finishPid else nil,
					c.approvalWhen
				)
				if st.since ~= nil or st.open then
					c.reworked = true
				end
			end
			markReworked(mainCopy)
			for _, w in seen do
				markReworked(w.copy)
			end
		end
		local choice, refusal = places.choose(id, mainCopy, seen, publishOnly)
		if not choice then
			cliLib.fail(refusal :: string)
		end
		local chosen = choice :: places.Choice
		if chosen.kind == "approved" then
			print(`{id} is already approved on origin/main`)
			return
		end
		if chosen.kind == "pushed" then
			-- an issue in active/: its approval is on the raft's pushed top layer and lands with the raft
			if mainCopy and mainCopy.active then
				print(`{id} is approved in {chosen.name}: it lands with {mainCopy.raft or "its raft"}`)
				return
			end
			local older = if mainCopy
					and mainCopy.ready
					and mainCopy.state ~= "holds"
				then "; origin/main's older design stays unapproved: that pull request replaces it"
				else ""
			print(`{id} is approved in {chosen.name}: it counts when its pull request merges{older}`)
			return
		end
		local target = chosen.path or scratch
		if chosen.kind == "main" then
			local sha = sh.git({ "rev-parse", "origin/main" })
			if not listed then
				if fs.isDir(scratch) or fs.isFile(scratch) then
					cliLib.fail(
						`{id}: {scratch} is in the way and is not a worktree: remove it, then ./zn approve {id}`
					)
				end
				sh.git({ "worktree", "add", "-q", "--detach", scratch, sha })
				detached = true
			else
				local dirty = sh.run("git", { "-C", scratch, "status", "--porcelain" })
				if not detached or not dirty.ok or sh.trim(dirty.stdout) ~= "" then
					cliLib.fail(
						`{id}: {scratch} is in the way (a worktree on a branch, or with changes): remove it, then ./zn approve {id}`
					)
				end
				sh.git({ "-C", scratch, "checkout", "-q", "--detach", sha })
			end
		end
		print(`{id}: {if chosen.record then "approving in" else "publishing from"} {chosen.name}`)
		if target ~= top then
			local args = { "run", `{top}/z-nile/engine/main`, "--", "approve", id }
			if not chosen.record then
				table.insert(args, "--publish")
			end
			local ran = process.exec("lune", args, {
				cwd = target,
				env = { ZN_TOP = target, ZN_CWD = "", ZN_APPROVE_IN = target },
				stdio = "inherit",
			})
			if ran.ok and target == scratch and detached then
				sh.run("git", { "worktree", "remove", scratch })
			end
			process.exit(ran.code)
		end
		publishOnly = not chosen.record
	end
	if not onlyCheck then
		gitroot.refuseInMainCheckout("approve")
	end
	local item = store.get(id)
	if item.kind ~= "issue" then
		cliLib.fail(`approve takes an issue ({id} is a {item.kind})`)
	end
	local where = if process.env.ZN_APPROVE_IN == top
			and string.match(top, "/%.worktree/%.approve%-[^/]+$")
		then "a worktree of origin/main"
		else top
	-- Makes a recorded approval count: published to origin/main when the design there is the one approved, otherwise
	-- pushed on its branch, where the prep pull request carries it.
	local function count()
		local function notYet(reason: string)
			cliLib.fail(
				`{id}: approved in {where}, but it does not count yet: {reason}. Retry: ./zn approve {id} --publish`
			)
		end
		local function pushBranch()
			local branch = sh.run("git", { "symbolic-ref", "--short", "-q", "HEAD" })
			if not branch.ok or sh.trim(branch.stdout) == "" then
				notYet(`{top} is on no branch, so there is nothing to push`)
			end
			local name = sh.trim(branch.stdout)
			-- a raft's layer branch: pushed (never forced), so the layer stays finished for ./zn done (approval.md is a
			-- post-finish path) and the approval lands with the raft (the user's ruling of 2026-11-17, f0399's rule)
			local layer = stack.parse(name)
			if layer then
				local layerPush = sh.run("git", { "push", "-q", "origin", `HEAD:refs/heads/{name}` })
				if not layerPush.ok then
					notYet(`git push origin {name} failed: {sh.trim(layerPush.stderr)}`)
				end
				print(`It lands with {layer.raft}: pushed to {name}, nothing to publish.`)
				return
			end
			-- only the prep branch, or a branch already on origin, is pushed: no branch is created on origin for a prototype
			local known = sh.run("git", { "rev-parse", "-q", "--verify", `refs/remotes/origin/{name}` })
			if name ~= `prep-{item.slug}` and not known.ok then
				print(
					`{id}: approved in {where}; {name} is not on origin, so nothing is pushed: it counts when this design reaches origin/main`
				)
				return
			end
			-- never forced: a branch that moved on origin refuses, and the record stays for the retry
			local pushed = sh.run("git", { "push", "-q", "origin", `HEAD:refs/heads/{name}` })
			if not pushed.ok then
				notYet(`git push origin {name} failed: {sh.trim(pushed.stderr)}`)
			end
			print(`pushed {name}: the approval counts when its pull request merges`)
		end
		local path = approval.file(item)
		-- an issue in active/ is approved on its raft's top layer and lands with the raft: never published to main. The
		-- top layer is pushed by its own name, whatever the raft's worktree has checked out (c0369 design review 004 F1)
		if item.state == "active" then
			local raftId = store.readFront(item.doc).raft or ""
			local layers = layergit.layersOf(raftId)
			local topLayer = layers[#layers]
			if not topLayer then
				cliLib.fail(`{id} is active in {raftId}, which has no layer: nothing to push`)
			end
			local name = (topLayer :: stack.Layer).name
			local onHere = sh.run("git", { "rev-parse", "-q", "--verify", `refs/heads/{name}` })
			local ref = if onHere.ok then `refs/heads/{name}` else `refs/remotes/origin/{name}`
			if not sh.run("git", { "cat-file", "-e", `{ref}:{path}` }).ok then
				cliLib.fail(`{id} has no approval on {name}. Run ./zn approve {id} first.`)
			end
			-- f0465: refuse pushing a pre-rework approval past an open or newer rework
			local appShown = sh.run("git", { "show", `{ref}:{path}` })
			if appShown.ok then
				local sendbackPub = sendback
				local rwPub = guesscheck.reworkStateFor(item, sendbackPub.lastApprovalWhen(appShown.stdout))
				if rwPub.open then
					cliLib.fail(`{id}: rework W{rwPub.openEntry.n} ({rwPub.openEntry.stage}) is still open`)
				end
				if rwPub.since ~= nil then
					cliLib.fail(
						`{id}: reworked since approval (W{rwPub.since}). Run ./zn approve {id} again.`
					)
				end
			end
			if not guardLib.publishing() then
				notYet("publishing is off (PICKMAN_PUBLISH=0, or inside a check)")
			end
			-- never forced: a top layer that moved on origin refuses, and the record stays for the retry; a top layer
			-- that is only on origin is already pushed
			if onHere.ok then
				local pushed =
					sh.run("git", { "push", "-q", "origin", `refs/heads/{name}:refs/heads/{name}` })
				if not pushed.ok then
					notYet(`git push origin {name} failed: {sh.trim(pushed.stderr)}`)
				end
			end
			print(`It lands with {raftId}: pushed to {name}, nothing to publish.`)
			return
		end
		if not fs.isFile(path) then
			cliLib.fail(`{id} has no approval in {where}. Run ./zn approve {id} first.`)
		end
		-- with publishing off nothing leaves this machine: the record stays, and the command says so and fails, so
		-- the worktree that holds it is kept for the retry
		if not guardLib.publishing() then
			notYet("publishing is off (PICKMAN_PUBLISH=0, or inside a check)")
		end
		local localText = fs.readFile(path)
		local function show(rel: string): string?
			local got = sh.run("git", { "show", `origin/main:{rel}` })
			return if got.ok then got.stdout else nil
		end
		local doc = show(item.doc)
		-- a draft on origin/main is not the design that was approved, whatever its text
		if not doc or frontLib.frontOf(doc).design ~= "ready" then
			pushBranch()
			return
		end
		local checkRel = `{item.dir}/check.sh`
		local check = show(checkRel) or ""
		local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main", "--", item.dir })
		local folder: { [string]: string } = {}
		if listed.ok then
			local prefix = item.dir .. "/"
			for relPath in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
				if string.sub(relPath, 1, #prefix) == prefix then
					local rel = string.sub(relPath, #prefix + 1)
					local body = show(relPath)
					if body then
						folder[rel] = body
					end
				end
			end
		end
		local promoted: { [string]: string } = {}
		local anySpec = false
		for rel in folder do
			if string.match(rel, "^acceptance/.+%.spec%.luau$") then
				anySpec = true
			end
		end
		if not anySpec then
			local dest = projects.promotedDir(projects.load("."), item.root, item.id)
			local listedPromoted =
				sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main", "--", dest })
			if listedPromoted.ok then
				local prefix = dest .. "/"
				for relPath in string.gmatch(listedPromoted.stdout .. "\n", "([^\n]*)\n") do
					if
						string.sub(relPath, 1, #prefix) == prefix and string.match(relPath, "%.spec%.luau$")
					then
						local body = show(relPath)
						if body then
							promoted[string.sub(relPath, #prefix + 1)] = body
						end
					end
				end
			end
		end
		local specs = readycheck.specs(folder, promoted)
		local parts, err = contract.build(doc :: string, check, specs, folder[guesscheck.lib.FILE])
		if not parts then
			cliLib.fail(`{id}: {err}`)
		end
		local problem = approval.reasonOf(id, path, parts :: contract.Parts, localText, true)
		if problem then
			-- the approval is not of main's design: it is of this branch's own, which its pull request carries
			local mine = approval.refusal(".", item, true)
			if mine then
				cliLib.fail(mine)
			end
			pushBranch()
			return
		end
		-- origin/main's file with this approval's row appended, never the worktree's file: a row main has is never lost
		local mineRows = contract.parse(localText) or {}
		local newest = mineRows[#mineRows]
		-- the same row already last on main: a retry of a publish that landed
		local function landed(text: string?): boolean
			local rows: { contract.Row } = (if text then contract.parse(text) else nil) or {}
			local last = rows[#rows]
			return newest ~= nil
				and last ~= nil
				and last.when == newest.when
				and last.who == newest.who
				and last.hash == newest.hash
		end
		if not newest or landed(show(path)) then
			print(`{id} is already approved on origin/main`)
			return
		end
		-- f0465: refuse publishing a pre-rework approval row past a rework on origin/main
		local rwPubBack = guesscheck.reworkStateFor(item, (newest :: contract.Row).when)
		if rwPubBack.open then
			cliLib.fail(`{id}: rework W{rwPubBack.openEntry.n} ({rwPubBack.openEntry.stage}) is still open`)
		end
		if rwPubBack.since ~= nil then
			cliLib.fail(`{id}: reworked since approval (W{rwPubBack.since}). Run ./zn approve {id} again.`)
		end
		local prov = lifecycle.prov()
		local recPath = `{item.dir}/provenance.md`
		local matchedRow: { when: string, event: string, actor: string, detail: string }? = nil
		if fs.isFile(recPath) then
			local recRows, recErr = prov.parse(fs.readFile(recPath))
			if not recRows then
				cliLib.fail(`{recPath}: {recErr}`)
			else
				local wantActor = prov.human((newest :: contract.Row).who)
				local wantDetail = `design={string.sub((newest :: contract.Row).hash, 1, 12)}`
				for i = #recRows, 1, -1 do
					local r = recRows[i]
					if r.event == "approved" and r.actor == wantActor and r.detail == wantDetail then
						matchedRow = r
						break
					end
				end
			end
		end
		originLib.refuseStale()
		-- built from origin/main's file as each attempt reads it, so a row another machine appended meanwhile is kept
		local result = boardrefresh.published(publish.commit(".", function(_paths, read, _roots, _counter)
			local current = read(path)
			if landed(current) then
				return {}
			end
			local rows: { contract.Row } = (if current then contract.parse(current) else nil) or {}
			table.insert(rows, newest :: contract.Row)
			local out: { publish.Change } = { { path = path, content = contract.render(rows) } }
			if matchedRow then
				local originRec = read(recPath)
				local nextRec, nextErr = prov.record(
					originRec,
					id,
					"approved",
					matchedRow.actor,
					matchedRow.detail,
					matchedRow.when
				)
				if not nextRec then
					return `{recPath}: {nextErr}`
				end
				table.insert(out, { path = recPath, content = nextRec })
			end
			return out
		end, `tracker: approve {id}`))
		if not result.ok then
			notYet(result.reason or "the publish failed")
		end
		print(`published {id} to origin/main: it counts now`)
	end
	if publishOnly then
		count()
		return
	end
	if onlyCheck then
		local found, err = approval.verdict(".", item)
		if not found then
			cliLib.fail(`{id}: {err}`)
		end
		local verdict: approval.Verdict = found :: approval.Verdict
		if verdict.state == "none" then
			cliLib.fail(`{id} has no approval`)
		end
		if verdict.state == "bad" then
			cliLib.fail(`{id}: {approval.file(item)} does not parse: {verdict.err}`)
		end
		if verdict.state == "changed" then
			cliLib.fail(
				`{id}'s contract changed since approval: {table.concat(verdict.changed, ", ")}. Run ./zn approve {id} again.`
			)
		end
		local row = verdict.row :: contract.Row
		local rwCheck = guesscheck.reworkStateFor(item, row.when)
		if rwCheck.open then
			cliLib.fail(`{id}: rework W{rwCheck.openEntry.n} ({rwCheck.openEntry.stage}) is still open`)
		end
		if rwCheck.since ~= nil then
			cliLib.fail(`{id}: reworked since approval (W{rwCheck.since}). Run ./zn approve {id} again.`)
		end
		print(`{id} approved {row.hash} at {row.when} by {row.who}`)
		return
	end
	local front = store.readFront(item.doc)
	if front.design ~= "ready" then
		cliLib.fail(`{id} is not design: ready`)
	end
	-- f0399: a Guessed bullet is not waiting: approving is the person's ruling on every guess the hash covers
	local pending = openlist.waiting(fs.readFile(item.doc))
	if #pending > 0 then
		cliLib.fail(
			`{id} has an unruled open-list bullet ({table.concat(pending, ", ")}): rule each under ## Open to the human, then ./zn approve {id}`
		)
	end
	local unnamed = guesscheck.guessedGap(item)
	if unnamed then
		cliLib.fail(unnamed)
	end
	if gitroot.hasOrigin() then
		sh.run("git", { "fetch", "--quiet", "origin" })
	end
	local kept = { "origin/main" }
	local onBranch = sh.git({ "branch", "--show-current" })
	if onBranch ~= "" then
		table.insert(kept, `origin/{onBranch}`)
	end
	local dropped = guesscheck.guessesKept(item, kept)
	if dropped then
		cliLib.fail(dropped)
	end
	local check = `{item.dir}/check.sh`
	if not fs.isFile(check) then
		cliLib.fail(`{id} has no check.sh`)
	end
	local named = sh.run("git", { "config", "--get", "user.name" })
	local who = if named.ok then contract.who(sh.trim(named.stdout)) else ""
	if who == "" then
		cliLib.fail("approve needs a git identity (git config user.name)")
	end
	-- f0423: an approval the walkthrough's --apply records says so in its `who`
	local walkRun = process.env.ZN_APPROVE_RUN
	if walkRun and walkRun ~= "" then
		if not approverun.validRun(walkRun) then
			cliLib.fail(`{id}: ZN_APPROVE_RUN is not a run id (YYYYMMDDTHHMMSSZ-xxxx)`)
		end
		who = `{who} (walkthrough {walkRun})`
	end
	local _, paths, collectErr = approval.collect(".", item)
	if collectErr then
		cliLib.fail(`{id}: {collectErr}`)
	end
	local dirty = contractDirty(paths)
	if dirty then
		cliLib.fail(`{id}: commit the contract first ({dirty}), then ./zn approve {id}`)
	end
	-- c0369 review 003 F6: a run never records on a detached HEAD (a rebase in progress, an executor's restack) in
	-- someone's worktree, whether it was placed there or acts where it was run (review 001 F1: the in-process run took
	-- no such check and recorded a commit nothing could push); the command's own worktree of origin/main is detached by
	-- design, and a repository with no origin records in place as before
	if gitroot.hasOrigin() and where ~= "a worktree of origin/main" then
		local branch = sh.run("git", { "symbolic-ref", "--short", "-q", "HEAD" })
		if not branch.ok or sh.trim(branch.stdout) == "" then
			cliLib.fail(
				`{id}: {top} is on no branch (a rebase or another operation may be in progress): nothing recorded`
			)
		end
	end
	-- an issue in active/ is recorded only on its raft's top layer with a clean tree (the user's ruling of 2026-11-17,
	-- f0399's rule); the refusal names the branch, never a directory
	if item.state == "active" then
		local raftId = front.raft or ""
		local layers = layergit.layersOf(raftId)
		local topLayer = layers[#layers]
		local topName = if topLayer then topLayer.name else `{raftId}'s top layer`
		local on = sh.run("git", { "symbolic-ref", "--short", "-q", "HEAD" })
		local branch = if on.ok then sh.trim(on.stdout) else ""
		local onName = if branch ~= "" then branch else "no branch"
		if not topLayer or branch ~= topName then
			cliLib.fail(
				`{id} is active in {raftId}: run ./zn approve {id} on {topName}, its top layer; the raft's worktree is on {onName}`
			)
		end
		local status = sh.run("git", { "status", "--porcelain" })
		if not status.ok or sh.trim(status.stdout) ~= "" then
			cliLib.fail(
				`{id} is active in {raftId}: {where} has uncommitted changes; commit them, then ./zn approve {id}`
			)
		end
	end
	-- c0369 review 003 F3: origin/main's approval.md that does not parse is replaced in the command's own worktree of
	-- origin/main (its rows cannot be read, so none is lost); anywhere else it is still refused
	local current = approval.file(item)
	if
		where == "a worktree of origin/main"
		and fs.isFile(current)
		and not contract.parse(fs.readFile(current))
	then
		print(`{id}: origin/main's {current} does not parse: this approval replaces it`)
		fs.removeFile(current)
	end
	local sendbackApp = sendback
	local rwEntriesRec = if gitroot.hasOrigin() then guesscheck.readOriginRework(id, "origin/main") else {}
	if #rwEntriesRec > 0 then
		local curAppWhen =
			sendbackApp.lastApprovalWhen(if fs.isFile(current) then fs.readFile(current) else nil)
		local rwRec = guesscheck.reworkStateFor(item, curAppWhen)
		if rwRec.open then
			cliLib.fail(
				`{id}: rework W{rwRec.openEntry.n} ({rwRec.openEntry.stage}) is still open: finish the rework before approving`
			)
		end
	end
	local latestRwWhen: string? = if #rwEntriesRec > 0 then rwEntriesRec[#rwEntriesRec].when else nil
	local when = sendbackApp.afterIso(os.date("!%Y-%m-%dT%H:%M:%SZ") :: string, latestRwWhen)
	local text, aerr = approval.append(".", item, who, when)
	if not text then
		cliLib.fail(`{id}: {aerr}`)
	end
	local rows = contract.parse(text :: string)
	local hash = if rows then rows[#rows].hash else ""
	local recPath = `{item.dir}/provenance.md`
	local dirtyRec = contractDirty({ recPath })
	if dirtyRec then
		cliLib.fail(`{id}: commit {recPath} first, then ./zn approve {id}`)
	end
	local existingRec = if fs.isFile(recPath) then fs.readFile(recPath) else nil
	local recNow = `{string.sub(when, 1, 10)} {string.sub(when, 12, 16)}`
	local recText, recErr = lifecycle.prov().approved(existingRec, id, who, hash, recNow)
	if not recText then
		cliLib.fail(`{id}: {recErr}`)
	end
	local path = approval.file(item)
	sh.writeReplacing(path, text :: string)
	sh.writeReplacing(recPath, recText :: string)
	sh.git({ "add", "--", path, recPath })
	sh.git({ "commit", "-q", "-m", `tracker: approve {id}`, "--", path, recPath })
	liveemit.emit("approved", { unit = id, raft = front.raft })
	print(`approved {id} {hash} in {where}`)
	if gitroot.hasOrigin() then
		count()
	end
end
