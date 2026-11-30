--!strict
-- Git/IO adapter for `./zn salvage <R-id> --from <stopped-R-id>`.
-- Pure planning and filtering rules live in `./salvageplan`.
local fs = require("@lune/fs")
local gateLib = require("./gate")
local layergit = require("./layergit")
local process = require("@lune/process")
local projects = require("./projects")
local salvageplan = require("./salvageplan")
local sh = require("../lib/sh")
local stack = require("./stack")
local store = require("./store")
local watchcmd = require("./watchcmd")

local salvagecmd = {}

export type Deps = {
	fail: (string) -> never,
	hasOrigin: () -> boolean,
	runCheck: (store.Item) -> boolean,
	openDraftPr: (
		raft: store.Item,
		members: { store.Item },
		branch: string,
		prBase: string,
		prTitle: string
	) -> (),
	checkApproval: (raft: store.Item, issue: store.Item) -> string?,
	checkGuesses: (issue: store.Item, branch: string) -> string?,
}

local function splitLines(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		if line ~= "" then
			table.insert(out, line)
		end
	end
	return out
end

local function isAncestor(a: string, b: string): boolean
	return sh.run("git", { "merge-base", "--is-ancestor", a, b }).ok
end

local function showAtAnyRoot(rev: string, rels: { string }, roots: { string }): string?
	for _, root in roots do
		for _, rel in rels do
			local r = sh.run("git", { "show", `{rev}:{root}/{rel}` })
			if r.ok then
				return r.stdout
			end
		end
	end
	return nil
end

local function existsAtAnyRoot(rev: string, rels: { string }, roots: { string }): boolean
	for _, root in roots do
		for _, rel in rels do
			if sh.run("git", { "cat-file", "-e", `{rev}:{root}/{rel}` }).ok then
				return true
			end
		end
	end
	return false
end

local function mainRefOf(fail: (string) -> never): string
	if layergit.shaOf("origin/main") then
		return "origin/main"
	end
	if layergit.shaOf("main") then
		return "main"
	end
	return fail("no main branch")
end

local function readStopInfo(
	fromId: string,
	mainRef: string,
	roots: { string },
	fail: (string) -> never
): salvageplan.StopInfo
	if existsAtAnyRoot(mainRef, { `rafts/active/{fromId}/{fromId}.md` }, roots) then
		fail(`{fromId} is active on {mainRef}, not stopped`)
	end
	if existsAtAnyRoot(mainRef, { `rafts/done/{fromId}/{fromId}.md` }, roots) then
		fail(`{fromId} is done on {mainRef}, not stopped`)
	end
	local found = sh.run("git", {
		"log",
		"--first-parent",
		"-1",
		"-E",
		`--grep=^tracker: (ready|stop) {fromId} `,
		"--format=%H%x09%s",
		mainRef,
	})
	local line = if found.ok then sh.trim(found.stdout) else ""
	local stopShaRaw, subjectRaw = string.match(line, "^(%x+)\t(.*)$")
	if not stopShaRaw or not subjectRaw then
		fail(`{fromId} was not stopped with a raise on {mainRef}`)
	end
	local stopSha = stopShaRaw :: string
	local subject = subjectRaw :: string

	local beforeRaftDoc = showAtAnyRoot(
		`{stopSha}^`,
		{ `rafts/active/{fromId}/{fromId}.md`, `rafts/{fromId}/{fromId}.md` },
		roots
	)
	local afterRaftDoc =
		showAtAnyRoot(stopSha, { `rafts/{fromId}/{fromId}.md`, `rafts/active/{fromId}/{fromId}.md` }, roots)
	local beforeIds: { string } = if beforeRaftDoc
		then store.idList(store.frontOf(beforeRaftDoc).issues)
		else {}
	local members: { salvageplan.StopMember } = {}
	for _, id in beforeIds do
		local bDoc =
			showAtAnyRoot(`{stopSha}^`, { `issues/active/{id}/{id}.md`, `issues/{id}/{id}.md` }, roots)
		local aDoc = showAtAnyRoot(stopSha, { `issues/{id}/{id}.md`, `issues/active/{id}/{id}.md` }, roots)
		table.insert(members, { id = id, beforeDoc = bDoc, afterDoc = aDoc })
	end

	local info, err = salvageplan.parseStopCommit(fromId, subject, beforeRaftDoc, afterRaftDoc, members)
	if not info then
		fail(err :: string)
	end
	return info :: salvageplan.StopInfo
end

local function readOldFinishCommits(
	fromId: string,
	mainTip: string
): { [string]: { branch: string, finishSha: string } }
	local layers = layergit.layersOf(fromId)
	local byPos: { [number]: stack.Layer } = {}
	for _, layer in layers do
		byPos[layer.position] = layer
	end
	local out: { [string]: { branch: string, finishSha: string } } = {}
	for _, layer in layers do
		local tip = layergit.layerTip(layer)
		if not tip then
			continue
		end
		local base: string? = nil
		if layer.position == 1 then
			local baseName = `{fromId}/base`
			local baseRef = layergit.shaOf(`origin/{baseName}`) or layergit.shaOf(baseName)
			if baseRef and isAncestor(baseRef, tip) then
				base = baseRef
			else
				local mb = sh.run("git", { "merge-base", mainTip, tip })
				if mb.ok then
					base = sh.trim(mb.stdout)
				end
			end
		else
			local prev = byPos[layer.position - 1]
			if prev then
				base = layergit.layerTip(prev)
			end
		end
		if base then
			local finishSha = layergit.layerFinishSha(layer, base)
			if finishSha then
				out[layer.issue] = { branch = layer.name, finishSha = finishSha }
			end
		end
	end
	return out
end

local function collectExtraDeps(ordered: { store.Item }): { [string]: { string } }
	local out: { [string]: { string } } = {}
	local visited: { [string]: boolean } = {}
	local function visit(item: store.Item)
		if visited[item.id] then
			return
		end
		visited[item.id] = true
		local deps = store.idList(store.readFront(item.doc).depends_on)
		out[item.id] = deps
		for _, depId in deps do
			if store.isIssueId(depId) then
				local depItem = store.find(depId)
				if depItem then
					visit(depItem)
				end
			end
		end
	end
	for _, item in ordered do
		visit(item)
	end
	return out
end

local function tipFinished(layer: stack.Layer, belowTip: string?, tip: string?): boolean
	return belowTip ~= nil and tip ~= nil and layergit.layerFinishSha(layer, belowTip, tip) ~= nil
end

local function tipHasWork(layer: stack.Layer, belowTip: string?, tip: string?, toRaftId: string): boolean
	if not tip then
		return false
	end
	if not belowTip then
		return true
	end
	local count = tonumber(sh.trim(sh.git({ "rev-list", "--count", `{belowTip}..{tip}` }))) or 0
	if count == 0 then
		return false
	end
	if tipFinished(layer, belowTip, tip) then
		return false
	end
	local subject = sh.trim(sh.git({ "log", "-1", "--format=%s", tip }))
	local diffFiles = splitLines(sh.git({ "diff-tree", "--no-commit-id", "--name-only", "-r", tip }))
	return not salvageplan.isEmptyStartOnly(count, subject, diffFiles, toRaftId)
end

local function buildTargets(
	toRaft: store.Item,
	ordered: { store.Item },
	oldCommits: { [string]: { branch: string, finishSha: string } }
): { salvageplan.TargetMember }
	local existing: { [number]: stack.Layer } = {}
	for _, layer in layergit.layersOf(toRaft.id) do
		existing[layer.position] = layer
	end
	local baseTip = (layergit.raftBase(toRaft.id))
	local below: string? = baseTip
	local out: { salvageplan.TargetMember } = {}
	for i, issue in ordered do
		local branch = stack.branch(toRaft.id, i, issue.id)
		local layerObj: stack.Layer = { raft = toRaft.id, position = i, issue = issue.id, name = branch }
		local localTip = layergit.shaOf(`refs/heads/{branch}`)
		local remoteTip = layergit.shaOf(`refs/remotes/origin/{branch}`)
		local finished = if localTip and remoteTip
			then tipFinished(layerObj, below, localTip) and tipFinished(layerObj, below, remoteTip)
			elseif localTip then tipFinished(layerObj, below, localTip)
			else tipFinished(layerObj, below, remoteTip)
		local hasWork = not finished
			and (
				tipHasWork(layerObj, below, localTip, toRaft.id)
				or tipHasWork(layerObj, below, remoteTip, toRaft.id)
			)
		local old = oldCommits[issue.id]
		table.insert(out, {
			id = issue.id,
			position = i,
			branch = branch,
			finished = finished,
			hasWork = hasWork,
			fromBranch = if old then old.branch else nil,
			fromFinishSha = if old then old.finishSha else nil,
		})
		local ex = existing[i]
		below = if ex then layergit.layerTip(ex) else nil
	end
	return out
end

local function collectChangedPaths(): { string }
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	local commands = {
		{ "diff", "--name-only", "--diff-filter=U" },
		{ "diff", "--cached", "--name-only", "HEAD" },
		{ "diff", "--name-only", "HEAD" },
		{ "ls-files", "--others", "--exclude-standard" },
	}
	for _, argv in commands do
		local r = sh.run("git", argv)
		if r.ok then
			for _, p in splitLines(r.stdout) do
				if not seen[p] then
					seen[p] = true
					table.insert(out, p)
				end
			end
		end
	end
	table.sort(out)
	return out
end

local function stripExcludedPaths(fromId: string, issueId: string, roots: { string })
	for _, p in collectChangedPaths() do
		if salvageplan.isExcludedPath(p, fromId, issueId, roots) then
			if sh.run("git", { "cat-file", "-e", `HEAD:{p}` }).ok then
				sh.git({ "checkout", "HEAD", "--", p })
			else
				sh.run("git", { "rm", "-f", "--quiet", "--", p })
				if fs.isFile(p) then
					fs.removeFile(p)
				end
			end
		end
	end
end

local function runAffectedSpecs(issue: store.Item, paths: { string }): (boolean, number, string?)
	local resultsOut = `{issue.dir}/results.txt`
	sh.writeReplacing(resultsOut, "")
	if gateLib.doneGate(process.env) == "promoted" then
		print(`salvage: inside a spec run, so affected specs are skipped for {issue.id}`)
		return true, 0, nil
	end
	local reg = projects.load(".")
	for _, project in reg.projects do
		local argv = { "run", "z-nile/affected", "--", "--project", project.name, "--own-acceptance" }
		for _, path in paths do
			table.insert(argv, path)
		end
		local listed = sh.run("lune", argv)
		if not listed.ok then
			pcall(fs.removeFile, resultsOut)
			return false, 1, `affected failed: {listed.stderr}`
		end
		local specs = splitLines(listed.stdout)
		if #specs > 0 then
			local run = {
				"run",
				"z-nile/specs",
				"--",
				"run",
				"--project",
				project.name,
				"--out",
				resultsOut,
				"--",
			}
			for _, spec in specs do
				table.insert(run, spec)
			end
			if not sh.stream("lune", run) then
				local code = sh.lastCode
				pcall(fs.removeFile, resultsOut)
				return false, code, `{issue.id}: a spec the watch map selects is red`
			end
		end
	end
	return true, 0, nil
end

function salvagecmd.run(toRaft: store.Item, fromId: string, deps: Deps)
	if toRaft.kind ~= "raft" then
		deps.fail(`{toRaft.id} is not a raft`)
	end
	if toRaft.id == fromId then
		deps.fail(`cannot salvage {toRaft.id} from itself`)
	end
	if not store.isRaftId(fromId) then
		deps.fail(`{fromId} is not a raft id`)
	end
	if sh.git({ "status", "--porcelain" }) ~= "" then
		deps.fail("working tree is not clean")
	end
	local gitDir = sh.trim(sh.git({ "rev-parse", "--absolute-git-dir" }))
	if
		fs.isDir(`{gitDir}/rebase-merge`)
		or fs.isDir(`{gitDir}/rebase-apply`)
		or fs.isFile(`{gitDir}/CHERRY_PICK_HEAD`)
		or fs.isFile(`{gitDir}/MERGE_HEAD`)
	then
		deps.fail("git operation in progress in this worktree")
	end
	if deps.hasOrigin() then
		sh.git({ "fetch", "--quiet", "origin" })
	end
	if toRaft.state ~= "active" then
		deps.fail(`{toRaft.id} is {toRaft.state}, not active: run ./zn ready {toRaft.id} first`)
	end
	local roots = store.roots()
	local mainRef = mainRefOf(deps.fail)
	if
		deps.hasOrigin()
		and not existsAtAnyRoot("origin/main", { `rafts/active/{toRaft.id}/{toRaft.id}.md` }, roots)
	then
		deps.fail(`{toRaft.id} is not active on origin/main: run ./zn ready {toRaft.id} and ./zn sync`)
	end

	local stopInfo = readStopInfo(fromId, mainRef, roots, deps.fail)
	local mainTip = layergit.shaOf(mainRef) or deps.fail(`no {mainRef}`)
	local oldCommits = readOldFinishCommits(fromId, mainTip)
	local ordered = layergit.orderedMembers(toRaft)
	local extraDeps = collectExtraDeps(ordered)
	local targets = buildTargets(toRaft, ordered, oldCommits)
	local plan = salvageplan.plan(toRaft.id, stopInfo, targets, extraDeps)
	if plan.refusal then
		deps.fail(plan.refusal)
	end
	if plan.allFinished then
		print(`{toRaft.id}: all eligible layers already finished; nothing to salvage`)
		return
	end

	if layergit.readyRecord(toRaft.id).on then
		layergit.buildBase(toRaft)
	end
	local startBranch = sh.trim(sh.git({ "branch", "--show-current" }))
	local startSha = sh.trim(sh.git({ "rev-parse", "HEAD" }))
	local onto, prBase = layergit.raftBase(toRaft.id)
	local salvagedLayers: { string } = {}

	for _, step in plan.steps do
		if step.action == "skip-finished" then
			local tip = layergit.layerTip({
				raft = toRaft.id,
				position = step.position,
				issue = step.id,
				name = step.branch,
			})
			onto = tip :: string
			prBase = step.branch
			continue
		end
		if step.action == "stop-blocked" or step.action == "stop-uneligible" then
			print(`skipped {step.id}: {step.reason or "not eligible"}`)
			break
		end

		local origLocal = layergit.shaOf(`refs/heads/{step.branch}`)
		local function rollbackLayer()
			sh.run("git", { "cherry-pick", "--quit" })
			sh.run("git", { "reset", "--hard", "HEAD" })
			sh.run("git", { "clean", "-fd" })
			if origLocal then
				sh.git({ "switch", "--quiet", step.branch })
				sh.git({ "reset", "--hard", origLocal })
			else
				if #salvagedLayers > 0 then
					sh.git({ "switch", "--quiet", salvagedLayers[#salvagedLayers] })
				elseif startBranch ~= "" and startBranch ~= step.branch then
					sh.git({ "switch", "--quiet", startBranch })
				else
					sh.git({ "switch", "--quiet", "--detach", startSha })
				end
				if layergit.shaOf(`refs/heads/{step.branch}`) then
					sh.run("git", { "branch", "-D", step.branch })
				end
			end
		end

		if origLocal then
			sh.git({ "switch", "--quiet", step.branch })
			sh.git({ "reset", "--hard", onto })
		else
			sh.git({ "switch", "--quiet", "-c", step.branch, onto })
		end

		sh.run("git", { "-c", "rerere.enabled=false", "cherry-pick", "--no-commit", step.fromSha :: string })
		stripExcludedPaths(fromId, step.id, roots)

		local unmerged = splitLines(sh.run("git", { "diff", "--name-only", "--diff-filter=U" }).stdout)
		if #unmerged > 0 then
			local keptMsg = if #salvagedLayers > 0
				then ` (already salvaged: {table.concat(salvagedLayers, ", ")})`
				else ""
			rollbackLayer()
			deps.fail(
				`salvage stopped on conflict in {step.branch}: {table.concat(unmerged, ", ")}{keptMsg}; resolve manually with ./zn start {toRaft.id}`
			)
		end

		sh.run("git", { "cherry-pick", "--quit" })
		if sh.git({ "status", "--porcelain" }) == "" then
			rollbackLayer()
			deps.fail(`salvage {step.branch}: cherry-pick of {step.fromSha} produced no changes`)
		end

		local issue = store.get(step.id)
		local dropped = deps.checkGuesses(issue, step.branch)
		if dropped then
			rollbackLayer()
			deps.fail(dropped)
		end
		local drift = deps.checkApproval(toRaft, issue)
		if drift then
			rollbackLayer()
			deps.fail(drift)
		end
		if not deps.runCheck(issue) then
			local code = sh.lastCode
			rollbackLayer()
			if code == sh.NOT_STARTED then
				sh.exitIfNotStarted()
			end
			deps.fail(`{issue.id} check.sh failed; rolled back {step.branch}`)
		end

		sh.git({ "add", "-A" })
		local paths = splitLines(sh.git({ "diff", "--cached", "--name-only", "HEAD" }))
		if #paths == 0 then
			rollbackLayer()
			deps.fail(`{issue.id}: nothing to finish`)
		end
		watchcmd.capture({ id = issue.id, dest = `{issue.dir}/acceptance` }, paths)

		local specOk, specCode, specErr = runAffectedSpecs(issue, paths)
		if not specOk then
			rollbackLayer()
			if specCode == sh.NOT_STARTED then
				sh.exitIfNotStarted()
			end
			deps.fail(specErr :: string)
		end

		sh.git({ "add", "-A" })
		if sh.git({ "diff", "--cached", "--name-only" }) == "" then
			rollbackLayer()
			deps.fail(`{issue.id}: nothing to finish`)
		end
		local message = stack.finishSubject(issue.id, layergit.issueTitle(issue))
		sh.git({ "commit", "--quiet", "-m", message })
		local newTip = sh.trim(sh.git({ "rev-parse", "HEAD" }))
		if deps.hasOrigin() then
			if not stack.owns(step.branch, toRaft.id) then
				deps.fail(`{step.branch} is not a layer of {toRaft.id}`)
			end
			local remote = layergit.shaOf(`origin/{step.branch}`)
			if remote then
				sh.git({
					"push",
					"--quiet",
					`--force-with-lease=refs/heads/{step.branch}:{remote}`,
					"origin",
					step.branch,
				})
			else
				sh.git({ "push", "--quiet", "-u", "origin", step.branch })
			end
			layergit.notePushed(step.branch, newTip)
			deps.openDraftPr(toRaft, store.members(toRaft.id), step.branch, prBase, message)
		end
		require("./liveemit").emit(
			"layer-finished",
			{ unit = issue.id, raft = toRaft.id, round = step.position }
		)
		table.insert(salvagedLayers, step.branch)
		print(`salvaged {step.branch}: {message}`)
		onto = newTip
		prBase = step.branch
	end

	print(`salvaged {#salvagedLayers} layer(s) into {toRaft.id} from {fromId}`)
end

return salvagecmd
