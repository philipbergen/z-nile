--!strict
-- Tracker CLI command `finish`, split from z-nile/engine/main.luau (c0441).
local approval = require("../approval")
local checks = require("../checks")
local cliLib = require("../cli")
local contract = require("../contract")
local costrow = require("../costrow")
local fs = require("@lune/fs")
local gateLib = require("../gate")
local gitroot = require("../gitroot")
local guesscheck = require("../guesscheck")
local layergit = require("../layergit")
local ledger = require("../ledger")
local liveemit = require("../liveemit")
local modelcmd = require("../modelcmd")
local mutantsLib = require("../mutants")
local preflight = require("../preflight")
local process = require("@lune/process")
local projects = require("../projects")
local proofcache = require("../../lib/proofcache")
local sel = require("../../lib/select")
local sessionread = require("../sessionread")
local settings = require("../../lib/settings")
local sh = require("../../lib/sh")
local stack = require("../stack")
local stdio = require("@lune/stdio")
local store = require("../store")
local watchcmd = require("../watchcmd")

local function envMap(): { [string]: string }
	local out: { [string]: string } = {}
	for k, v in process.env do
		if type(v) == "string" then
			out[k] = v
		end
	end
	return out
end

local function pickedForGate(
	reg: projects.Registry,
	diffFiles: { string },
	fallbackProject: string?
): { string }
	local rules = sel.rules(reg)
	local sp = sel.staticProjects(rules, diffFiles)
	if sp == "ALL" then
		local all: { string } = {}
		for _, p in reg.projects do
			table.insert(all, p.name)
		end
		return all
	end
	local list = sp :: { string }
	if #list == 0 and fallbackProject ~= nil and fallbackProject ~= "" then
		return { fallbackProject }
	end
	return list
end

-- The slow tier, through the gate's own reader (z-nile/tests/lib/slow.luau, which z-nile/specs.luau and the runner's
-- --exclude-slow use): nil when the manifest does not parse. A tree without z-nile's tests (a fixture's copy of the
-- engine) has none.
local function slowTier(): { [string]: number }?
	if not fs.isFile("z-nile/tests/lib/slow.luau") then
		return {}
	end
	local slow = require("../../tests/lib/slow")
	local ok, tier = pcall(slow.load, ".")
	return if ok then tier else nil
end

-- A gate receipt from finish stands for the affected gate: finish ran its static stages in preflight, so what is left
-- is the gate's tracker stages (the one list, proofcache.TRACKER_STAGES) and every spec the gate runs, each in
-- `results.txt` (R0310 final-review-001 F7; the gate leaves the slow tier out, final-review-002 F2). A spec the gate
-- runs and finish did not writes no receipt, and done then runs the gate.
local function gateReceiptEarned(
	gateInput: proofcache.GateKeyInput,
	reg: projects.Registry,
	resultsText: string
): boolean
	local homes: { [string]: string } = {}
	for _, p in reg.projects do
		homes[p.name] = p.home
	end
	local tier = slowTier()
	if tier == nil then
		print("proof-cache: no gate receipt: z-nile/tests/slow.tsv does not parse")
		return false
	end
	local missing =
		proofcache.specsMissingFromResults(gateInput.selectedSpecs, homes, { ["z-nile"] = tier }, resultsText)
	if #missing > 0 then
		local shown = table.move(missing, 1, math.min(#missing, 5), 1, {})
		if #missing > 5 then
			table.insert(shown, `and {#missing - 5} more`)
		end
		print(
			`proof-cache: no gate receipt: the gate runs {#missing} specs finish did not pass ({table.concat(
				shown,
				", "
			)})`
		)
		return false
	end
	for _, args in proofcache.trackerStageArgs(nil) do
		if not sh.run("lune", args).ok then
			print(`proof-cache: no gate receipt: {args[2]} fails`)
			return false
		end
	end
	return true
end

-- One commit for the layer the working tree is on. Worker commits stay until this.
return function(pos: { string }, _opts: cliLib.Opts, _usage: string)
	local id = pos[1] or cliLib.fail("usage: finish <issue-id>")
	if sh.git({ "status", "--porcelain" }) ~= "" then
		cliLib.fail("commit everything first (./zn commit); finish needs a clean tree")
	end
	local issue = store.get(id)
	if issue.kind ~= "issue" then
		cliLib.fail(`{id} is not an issue`)
	end
	local branch = sh.git({ "branch", "--show-current" })
	local parsed = stack.parse(branch)
	if not parsed or parsed.issue ~= id then
		cliLib.fail(`finish {id} on its layer branch (this is {branch})`)
	end
	local layer = parsed :: stack.Layer
	modelcmd.guard("finish", id) -- f0459: the lifecycle model guard
	if gitroot.hasOrigin() then
		sh.git({ "fetch", "--quiet", "origin" })
	end
	local raft = store.get(layer.raft)
	local dropped = guesscheck.guessesKept(issue, { "origin/main", `origin/{branch}` })
	if dropped then
		cliLib.fail(dropped)
	end
	local issues = layergit.orderedMembers(raft)
	local base, basePr = layergit.layerOneBase(raft.id, "HEAD")
	local belowName = basePr
	if layer.position == 1 and basePr == "main" then
		local mb = sh.run("git", { "merge-base", layergit.mainTip(), "HEAD" })
		local mbSha = if mb.ok then sh.trim(mb.stdout) else ""
		if
			mbSha ~= ""
			and mbSha ~= base
			and sh.run("git", { "merge-base", "--is-ancestor", base, mbSha }).ok
		then
			base = mbSha
		end
	end
	if layer.position > 1 then
		local below = issues[layer.position - 1]
		if not below then
			cliLib.fail(`{raft.id} has no issue at layer {layer.position - 1}`)
		end
		belowName = stack.branch(raft.id, layer.position - 1, below.id)
		base = layergit.layerTip({
			raft = raft.id,
			position = layer.position - 1,
			issue = below.id,
			name = belowName,
		}) or cliLib.fail(`{belowName} does not exist: finish the layer below first`)
	end
	if not sh.run("git", { "merge-base", "--is-ancestor", base, "HEAD" }).ok then
		cliLib.fail(`{branch} is not based on the layer below: ./zn restack {raft.id}`)
	end
	local mainTip = layergit.mainTip()
	if mainTip ~= "" then
		local mbHead = sh.run("git", { "merge-base", mainTip, "HEAD" })
		local mbHeadSha = if mbHead.ok then sh.trim(mbHead.stdout) else ""
		if mbHeadSha ~= "" and not sh.run("git", { "merge-base", "--is-ancestor", mbHeadSha, base }).ok then
			cliLib.fail(
				`{branch} merged origin/main ahead of {belowName}: commit your changes, run ./zn restack {raft.id}, then ./zn finish {id}`
			)
		end
	end
	-- f0399: a raft readied with `Lands: approved` is built before it is approved: finish goes on and says so,
	-- and done asks. Any other raft keeps the rule it was readied under.
	if layergit.readyRecord(raft.id).lands then
		local gap = guesscheck.approvalGap(issue)
		if gap then
			print(
				`note: {id} is not approved ({gap}): {raft.id} will wait for ./zn approve {id} before it lands`
			)
		end
	else
		local onMain =
			sh.run("git", { "cat-file", "-e", `refs/remotes/origin/main:{approval.file(issue)}` }).ok
		local drift = approval.refusal(".", issue, onMain)
		if drift then
			cliLib.fail(drift)
		end
	end
	local layerPaths = layergit.diffPaths(base)
	local issueDocText = fs.readFile(issue.doc)
	local gate, gateErr = settings.readOrigin(".")
	if gateErr then
		stdio.ewrite(`{gateErr}\n`)
	end
	if (process.env.ZN_MUTANTS or "") == "" and gate.mutants == "suspended" then
		print("note: mutants.md check suspended (origin/main:z-nile/settings.toml)")
	else
		local mutantsFile = `{issue.dir}/mutants.md`
		local mutantsWhy = mutantsLib.refusal({
			testPlan = contract.section(issueDocText, "Test plan"),
			risk = store.frontOf(issueDocText).risk,
			paths = layerPaths,
			file = if fs.isFile(mutantsFile) then fs.readFile(mutantsFile) else nil,
			name = id,
		})
		if mutantsWhy then
			cliLib.fail(mutantsWhy)
		end
	end
	if not checks.runCheck(issue) then
		cliLib.fail(`{id} check.sh failed; not finished`)
	end
	local paths = layergit.diffPaths(base)
	if #paths == 0 then
		cliLib.fail(`{id}: nothing to finish`)
	end
	local env = envMap()
	local proofDir = proofcache.proofDir(env)
	local preflightOn = not preflight.skip(gateLib.preflightGate(process.env :: any))
	local specsOn = gateLib.doneGate(process.env :: any) ~= "promoted"
	local canCache = proofDir ~= nil and preflightOn and specsOn
	local preFinishKey: string? = nil
	local preGateKey: string? = nil
	local regForProof = projects.load(".")
	local issueProj = projects.projectOf(regForProof, issue.root)
	local issueProjName = if issueProj then issueProj.name else nil
	if canCache and proofcache.isCleanTree(".") then
		local fIn = proofcache.computeFinishInput(".", id, issue.dir, base, env)
		if fIn ~= nil then
			preFinishKey = proofcache.finishKey(fIn)
		end
		local mbMain = if mainTip ~= "" then layergit.diffPaths(mainTip) else paths
		local gPicked = pickedForGate(regForProof, mbMain, issueProjName)
		local gIn = proofcache.computeGateInput(".", gPicked, nil, nil, env)
		if gIn ~= nil then
			preGateKey = proofcache.gateKey(gIn)
		end
	end
	watchcmd.capture({ id = id, dest = `{issue.dir}/acceptance` }, paths)
	local cleanAfterWatch = canCache and proofcache.isCleanExcept(".", { `{issue.dir}/acceptance/watch.txt` })
	local resultsOut = `{issue.dir}/results.txt`
	local finishHitReceipt: proofcache.Receipt? = nil
	if cleanAfterWatch and preFinishKey ~= nil and proofDir ~= nil then
		finishHitReceipt = proofcache.readReceipt(proofDir :: string, preFinishKey :: string, "finish")
	end
	if finishHitReceipt ~= nil and (finishHitReceipt :: proofcache.Receipt).resultsText ~= nil then
		sh.writeReplacing(resultsOut, (finishHitReceipt :: proofcache.Receipt).resultsText :: string)
		print(
			`proof-cache: hit finish {id} ({string.sub(preFinishKey :: string, 1, 12)}); skipping preflight and affected specs`
		)
	else
		local gateHit = cleanAfterWatch
			and preGateKey ~= nil
			and proofDir ~= nil
			and proofcache.readReceipt(proofDir :: string, preGateKey :: string, "gate-affected") ~= nil
		sh.writeReplacing(resultsOut, "")
		local greenPreflight: { string } = {}
		local preflightOut: string? = nil
		if preflightOn then
			local tmpBase = string.gsub(process.env.TMPDIR or "", "/+$", "")
			local scratchOut = sh.must(
				"mktemp",
				{ `{if tmpBase == "" then "/tmp" else tmpBase}/zn-preflight-results.XXXXXX` }
			)
			preflightOut = scratchOut
			local preflightFailed = preflight.run(function(step)
				local stepOk = false
				sh.lastCode = 0
				if step.kind == "static" then
					if gateHit then
						print(
							`proof-cache: hit gate-affected ({string.sub(preGateKey :: string, 1, 12)}); skipping preflight static and watch-check`
						)
						stepOk = true
					else
						stepOk = sh.stream("bash", { "z-nile/check.sh", "--static" })
					end
				elseif step.kind == "watch-check" then
					if gateHit then
						stepOk = true
					else
						stepOk = sh.stream("lune", { "run", "z-nile/watch-check" })
					end
				elseif step.kind == "zn-help" then
					local r = sh.run("./zn", { "--help" })
					sh.lastCode = r.code
					if not r.ok then
						stdio.ewrite(r.stderr)
					end
					stepOk = r.ok
				elseif step.kind == "spec" and step.path then
					local rel = string.gsub(step.path, "^z%-nile/", "")
					stepOk = sh.stream("lune", {
						"run",
						"z-nile/specs",
						"--",
						"run",
						"--project",
						"z-nile",
						"--out",
						scratchOut,
						"--",
						rel,
					})
				end
				if not stepOk then
					stdio.ewrite(preflight.label(step.name, "failed") .. "\n")
					return false
				end
				table.insert(greenPreflight, step.name)
				return true
			end)
			if preflightFailed then
				pcall(fs.removeFile, resultsOut)
				pcall(fs.removeFile, scratchOut)
				cliLib.fail(`finish: preflight {preflightFailed} failed; not finished`)
			end
		end
		if not specsOn then
			print("finish: inside a spec run, so the affected specs are skipped")
		else
			-- The same path the affected gate uses: one project's home per selection. tests/run from the
			-- repository root is not a project's home, so it refuses every spec.
			local reg = projects.load(".")
			for _, project in reg.projects do
				local argv = { "run", "z-nile/affected", "--", "--project", project.name, "--own-acceptance" }
				for _, path in paths do
					table.insert(argv, path)
				end
				local listed = sh.run("lune", argv)
				if not listed.ok then
					pcall(fs.removeFile, resultsOut)
					if preflightOut then
						pcall(fs.removeFile, preflightOut :: string)
					end
					cliLib.fail(`affected failed: {listed.stderr}`)
				end
				local specs: { string } = {}
				for line in string.gmatch(listed.stdout .. "\n", "([^\n]*)\n") do
					if line ~= "" then
						table.insert(specs, line)
					end
				end
				local homePrefix = if project.home == "." then nil else project.home .. "/"
				local remaining, satisfied = preflight.split(specs, greenPreflight, homePrefix)
				specs = remaining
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
						pcall(fs.removeFile, resultsOut)
						if preflightOut then
							pcall(fs.removeFile, preflightOut :: string)
						end
						cliLib.fail(`{id}: a spec the watch map selects is red`)
					end
				end
				if #satisfied > 0 and preflightOut ~= nil and fs.isFile(preflightOut :: string) then
					local cur = if fs.isFile(resultsOut) then fs.readFile(resultsOut) else ""
					sh.writeReplacing(
						resultsOut,
						preflight.mergeResults(fs.readFile(preflightOut :: string), cur, satisfied)
					)
				end
			end
		end
		if preflightOut then
			pcall(fs.removeFile, preflightOut :: string)
		end
	end
	local saved = sh.git({ "rev-parse", "HEAD" })
	sh.git({ "reset", "--soft", base })
	-- The session running this command. The layer's base commit is not the span: it can predate the
	-- session, and the project folder holds other sessions. A missing record stays unmeasured.
	local reading = sessionread.running(nil, modelcmd.agySession(modelcmd.envNow()))
	print(`session: {reading.note}`)
	local rowWritten = false
	pcall(function()
		local top = sh.git({ "rev-parse", "--show-toplevel" })
		local row: ledger.Row = {
			when = os.date("!%Y-%m-%d %H:%M", os.time()) :: string,
			subject = `finish {reading.note}`,
			added = 0,
			removed = 0,
			minutes = 0,
			how = "measured",
			phase = "build",
			tokens = reading.tokens,
			model = reading.model,
			ai = reading.ai,
			unmeasured = sessionread.flags(reading),
		}
		local planned = costrow.plan(top, { [id] = issue.dir }, { [id] = { row } }, false)
		costrow.writeFiles(planned)
		costrow.writeBuffer(top, planned)
		rowWritten = true
	end)
	sh.git({ "add", "-A" })
	if sh.git({ "diff", "--cached", "--name-only" }) == "" then
		sh.git({ "reset", "--hard", saved })
		cliLib.fail(`{id}: nothing to finish`)
	end
	local message = stack.finishSubject(id, layergit.issueTitle(issue))
	sh.git({ "commit", "--quiet", "-m", message })
	local finishHead = sh.trim(sh.git({ "rev-parse", "HEAD" }))
	if canCache and proofDir ~= nil and proofcache.isCleanTree(".") then
		local finalResults = if fs.isFile(resultsOut) then fs.readFile(resultsOut) else ""
		local postFIn = proofcache.computeFinishInput(".", id, issue.dir, base, env)
		if postFIn ~= nil then
			local postFKey = proofcache.finishKey(postFIn)
			if postFKey ~= nil then
				proofcache.writeReceipt(proofDir :: string, {
					version = proofcache.VERSION,
					key = postFKey,
					kind = "finish",
					ok = true,
					head = finishHead,
					blastSha = postFIn.blastDigest,
					resultsText = finalResults,
				})
			end
		end
		local postIIn = proofcache.computeItemInput(".", id, "issue", issue.dir, nil, nil, env)
		if postIIn ~= nil then
			local postIKey = proofcache.itemCheckKey(postIIn)
			if postIKey ~= nil then
				proofcache.writeReceipt(proofDir :: string, {
					version = proofcache.VERSION,
					key = postIKey,
					kind = "item-check",
					ok = true,
					head = finishHead,
					blastSha = postIIn.blastDigest,
				})
			end
		end
		-- Emit gate-affected ONLY when base == merge-base(HEAD, mainRef) (never Layer 2+ or --on)
		local mbRef = if mainTip ~= "" then mainTip else "main"
		local mbRes = sh.run("git", { "merge-base", "HEAD", mbRef })
		local mbSha = if mbRes.ok then sh.trim(mbRes.stdout) else ""
		if mbSha ~= "" and base == mbSha then
			local postDiff = layergit.diffPaths(mbSha)
			local postPicked = pickedForGate(regForProof, postDiff, issueProjName)
			local postGIn = proofcache.computeGateInput(".", postPicked, nil, nil, env)
			if postGIn ~= nil then
				local postGKey = proofcache.gateKey(postGIn)
				if postGKey ~= nil and gateReceiptEarned(postGIn, regForProof, finalResults) then
					proofcache.writeReceipt(proofDir :: string, {
						version = proofcache.VERSION,
						key = postGKey,
						kind = "gate-affected",
						ok = true,
						head = finishHead,
						blastSha = postGIn.blastDigest,
					})
				end
			end
		end
	end
	if gitroot.hasOrigin() then
		if not stack.owns(branch, raft.id) then
			cliLib.fail(`{branch} is not a layer of {raft.id}`)
		end
		local remote = layergit.shaOf(`origin/{branch}`)
		if remote then
			sh.git({
				"push",
				"--quiet",
				`--force-with-lease=refs/heads/{branch}:{remote}`,
				"origin",
				branch,
			})
		else
			sh.git({ "push", "--quiet", "-u", "origin", branch })
		end
		layergit.notePushed(branch, sh.trim(sh.git({ "rev-parse", "HEAD" })))
	end
	local told = liveemit
	told.emit("layer-finished", { unit = id, raft = raft.id, round = layer.position })
	if rowWritten then
		told.spent(id, "build", reading.model, reading.tokens, reading.ai)
	end
	print(`finished {branch}: {message}`)
end
