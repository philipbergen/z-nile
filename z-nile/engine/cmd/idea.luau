--!strict
-- Tracker CLI command `idea`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local closing = require("../closing")
local costrow = require("../costrow")
local frontLib = require("../front")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local guardLib = require("../guard")
local idea = require("../idea")
local modelpreflight = require("../modelpreflight")
local models = require("../models")
local modelstep = require("../modelstep")
local process = require("@lune/process")
local reviewrec = require("../reviewrec")
local roundsLib = require("../rounds")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local store = require("../store")

-- idea <id> [--text <rough>]: the idea stage. The author drafts, the challenge role challenges (up to [rounds] idea
-- rounds), and the author answers the findings of each round when there are any. The three calls go through modelstep,
-- the same supervised start the dispatcher uses. Files land in the working tree.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	gitroot.refuseInMainCheckout("idea")
	local id = pos[1]
	if not id or not string.match(id, "^[fdc]%d%d%d%d$") then
		cliLib.fail("usage: idea <id> [--text <rough>] [--cli <name>]")
	end
	local item = store.find(id)
	if not item or item.kind ~= "issue" then
		cliLib.fail(`idea: {id} is not an issue in this checkout`)
	end
	local here = item :: store.Item
	if closing.isClosed(store.readFront(here.doc)) then
		cliLib.fail(`idea: {id} is closed (won't do): nothing to write`)
	end
	local doc = fs.readFile(here.doc)
	local rough = if opts["--text"] and opts["--text"][1] then opts["--text"][1] else doc
	local layers = models.walk(".", here.dir)
	local calls = 0
	-- f0421 step 6: one CLI runs the idea stage (--cli, then ZN_CLI, then on a legacy walk the idea role's own CLI), and a
	-- CLI that cannot deliver an activity is an error, never a move to another CLI
	local cliFlag: string? = if opts["--cli"] then opts["--cli"][1] else nil
	local cli, cliProblem = models.cliFor(layers, "idea", cliFlag, process.env.ZN_CLI, "idea")
	if cli == nil then
		cliLib.fail(cliProblem :: string)
	end
	local ideaCli = cli :: string
	local function specFor(activity: string, author: string?, announce: boolean?): models.Spec
		local spec, why = models.resolveActivity(layers, ideaCli, activity, "normal", author)
		if spec == nil then
			cliLib.fail(`idea: {models.refusal(layers, ideaCli, activity, "normal", why)}`)
		end
		if announce == true and (spec :: models.Spec).sameAsAuthor then
			-- said once, before the draft; each round's challenge row carries it (the row's subject)
			stdio.ewrite(
				`idea: {activity} runs on the model that wrote the text (same-model=yes): another model is preferred and none is free\n`
			)
		end
		return spec :: models.Spec
	end
	local settings = models.settings(layers)
	local function physicalCache(): string
		-- the outermost .cache this checkout lies in, else this checkout's own
		local cwd = sh.trim(process.exec("pwd", { "-P" }).stdout) .. "/"
		local at = string.find(cwd, "/.cache/", 1, true)
		return if at then string.sub(cwd, 1, at + 7) else cwd .. ".cache/"
	end
	local function guard(bin: string): string?
		if not guardLib.checking() then
			return nil
		end
		if string.sub(bin, 1, #physicalCache()) ~= physicalCache() then
			local argv = { bin }
			return `refusing to start {argv[1]}: inside a check run only a CLI under this checkout's .cache may start (found {bin})`
		end
		return nil
	end
	local function run(
		spec: models.Spec,
		activity: string,
		author: string?,
		prompt: string,
		phase: string,
		accept: (string) -> boolean
	): (string, string)
		local runPath = process.env.PATH or "/usr/bin:/bin"
		local function driveAndRecord(callSpec: models.Spec, stateDir: string): modelstep.Driven
			local okDrive, drivenOrErr = pcall(function()
				return modelstep.drive({
					spec = callSpec,
					settings = settings,
					prompt = prompt,
					cwd = process.cwd,
					stateDir = stateDir,
					path = runPath,
					guard = guard,
					accept = function(raw)
						return accept(idea.prose(raw))
					end,
				})
			end)
			if not okDrive then
				cliLib.fail(tostring(drivenOrErr))
			end
			local driven = drivenOrErr :: modelstep.Driven
			local branch, head = costrow.branchOf(".")
			for _, a in driven.attempts do
				calls += 1
				local missing: { string } = {}
				if not a.cpu then
					table.insert(missing, "cpu")
				end
				if a.tokens <= 0 then
					table.insert(missing, "tokens")
				end
				if not a.wall then
					table.insert(missing, "wall")
				end
				costrow.append(".", {
					ms = 0,
					kind = "row",
					phase = phase,
					subject = if a.spec.sameAsAuthor and a.spec.writer ~= nil
						then `{id} {a.outcome} {reviewrec.note(a.spec.writer :: string)}`
						else `{id} {a.outcome}`,
					wall = a.wall,
					cpu = a.cpu,
					tokens = if a.tokens > 0 then a.tokens else nil,
					model = models.id(a.spec),
					unmeasured = if #missing > 0 then table.concat(missing, ",") else nil,
					id = id,
					branch = branch,
					head = head,
				})
				local shown = if a.tokens > 0 then tostring(a.tokens) else "unmeasured"
				local cpuShown = if a.cpu then string.format("%.3f", a.cpu) else "unmeasured"
				local wallShown = if a.wall then string.format("%.1f", a.wall) else "unmeasured"
				local note = if a.outcome == "ok" then "" else ` {a.detail}`
				print(
					`idea: {phase} model {models.id(a.spec)} tokens {shown} wall {wallShown} cpu {cpuShown} {a.outcome}{note}`
				)
			end
			return driven
		end
		local primaryDir = `.cache/idea-run/{id}/{phase}`
		local driven = driveAndRecord(spec, primaryDir)
		if driven.outcome == "ok" then
			return idea.prose(driven.prose), driven.model
		end
		if driven.outcome ~= "quota" then
			cliLib.fail(`idea: {phase}: {driven.detail}`)
			return "", ""
		end
		local lastDetail = driven.detail
		local prevCli = spec.cli
		local authors: { string } = if author ~= nil and author ~= "" then { author } else {}
		for _, fb in models.fallbackSpecs(layers, ideaCli, activity, "normal", authors) do
			stdio.ewrite(`idea: {prevCli} hit quota; falling back to {fb.cli} ({models.id(fb)})\n`)
			local fbBin = modelpreflight.resolveBin(fb.cli, runPath)
			if fbBin == nil then
				continue
			end
			local guardWhy = guard(fbBin)
			if guardWhy ~= nil then
				cliLib.fail(`idea: {phase}: {guardWhy}`)
				return "", ""
			end
			local fbCheck = modelpreflight.preflightCli(fb.cli, fbBin, layers, runPath, guard)
			if modelpreflight.formatRefusal("idea", fbCheck) ~= nil then
				continue
			end
			local fbDir = `.cache/idea-run/{id}/{phase}-{fb.cli}`
			local fbDriven = driveAndRecord(fb, fbDir)
			if fbDriven.outcome == "ok" then
				return idea.prose(fbDriven.prose), fbDriven.model
			end
			if fbDriven.outcome ~= "quota" then
				cliLib.fail(`idea: {phase}: {fbDriven.detail}`)
				return "", ""
			end
			lastDetail = fbDriven.detail
			prevCli = fb.cli
		end
		cliLib.fail(`idea: {phase}: {lastDetail}`)
		return "", ""
	end
	local drafted: idea.Draft? = nil
	local ideaSpec = specFor("idea", nil)
	-- refused before the draft spends a token when this CLI cannot challenge at all, or only on the model that will write the
	-- draft (the author is the draft spec's exact id on a legacy walk, its model on a new-shape one)
	specFor(
		"idea-challenge",
		if models.config(layers).legacy then models.id(ideaSpec) else ideaSpec.model,
		true
	)
	local preflightLib = modelpreflight
	local ideaPath = process.env.PATH or "/usr/bin:/bin"
	local ideaBin = preflightLib.resolveBin(ideaCli, ideaPath)
	if ideaBin ~= nil then
		local preflightCheck = preflightLib.preflightCli(ideaCli, ideaBin, layers, ideaPath, guard)
		local preflightWhy = preflightLib.formatRefusal("idea", preflightCheck)
		if preflightWhy ~= nil then
			cliLib.fail(preflightWhy)
		end
	end
	local prose, wrote = run(ideaSpec, "idea", nil, idea.authorPrompt(rough), "idea", function(text)
		drafted = idea.parseDraft(text)
		return drafted ~= nil
	end)
	-- f0421: the challenge is a loop of rounds up to [rounds] idea; it stops at the first approval with no findings, and a
	-- round whose findings were answered files the next one until the maximum. Finding ids restart at F1 each round, so
	-- every round's open lines go under ## Open to the human, qualified by the round's review file. Nothing is written
	-- until every round has run, so a challenger that fails in a later round leaves the folder as it was.
	local maxRounds = models.rounds(layers).idea
	local findings: { idea.Finding } = {}
	local verdict: string? = nil
	local body = drafted :: idea.Draft
	local answers: { [string]: string } = {}
	local current = prose
	local basis = rough
	local latest: roundsLib.Round? = nil
	local files: { { path: string, text: string } } = {}
	local openLines: { string } = {}
	local reviewPaths: { string } = {}
	local refutePaths: { string } = {}
	local lastRound = 0
	for _ = 1, maxRounds do
		local step = roundsLib.next(latest, maxRounds)
		if step.kind ~= "file" then
			break
		end
		findings = {}
		verdict = nil
		answers = {}
		-- a challenger never challenges its own model's text: the author is whoever wrote what it reads
		run(
			specFor("idea-challenge", wrote),
			"idea-challenge",
			wrote,
			idea.challengePrompt(current),
			"idea-challenge",
			function(text)
				local found, said = idea.parseReview(text)
				findings = found
				verdict = said
				return said == "approve" or said == "revise"
			end
		)
		if not (verdict == "approve" and #findings == 0) then
			local revised: idea.Draft? = nil
			local revisedProse, reviserModel = run(
				ideaSpec,
				"idea",
				nil,
				idea.answerPrompt(basis, findings),
				"idea",
				function(text)
					revised = idea.parseDraft(text)
					answers = idea.parseAnswers(text)
					return revised ~= nil
				end
			)
			body = revised :: idea.Draft
			current = revisedProse
			basis = revisedProse
			wrote = reviserModel
		end
		local num = string.format("%03d", step.number)
		local reviewPath = `{here.dir}/idea-review-{num}.md`
		table.insert(
			files,
			{ path = reviewPath, text = idea.reviewText(findings, verdict or "revise", step.number) }
		)
		table.insert(reviewPaths, reviewPath)
		if #findings > 0 then
			local refutePath = `{here.dir}/idea-refute-{num}.md`
			table.insert(files, { path = refutePath, text = idea.refuteText(findings, answers, step.number) })
			table.insert(refutePaths, refutePath)
		end
		for _, line in idea.openLines(findings, answers, `idea-review-{num}`) do
			table.insert(openLines, line)
		end
		lastRound = step.number
		latest = {
			number = step.number,
			file = `idea-review-{num}.md`,
			verdict = verdict,
			responded = true,
			answered = true,
			serious = #findings > 0,
			seriousCount = #findings,
		}
	end
	fs.writeFile(here.doc, frontLib.withFront(idea.apply(doc, body, openLines), "idea", "challenged"))
	for _, f in files do
		fs.writeFile(f.path, f.text)
	end
	-- a rerun removes the review and refute files an earlier run wrote above, or beside, the rounds this one wrote
	local written: { [string]: boolean } = {}
	for _, f in files do
		written[f.path] = true
	end
	for _, name in fs.readDir(here.dir) do
		local kind, digits = string.match(name, "^idea%-(%a+)%-(%d+)%.md$")
		local path = `{here.dir}/{name}`
		if (kind == "review" or kind == "refute") and digits and not written[path] then
			if kind == "refute" or (tonumber(digits) or 0) > lastRound then
				fs.removeFile(path)
			end
		end
	end
	for _, path in refutePaths do
		print(path)
	end
	print(here.doc)
	for _, path in reviewPaths do
		print(path)
	end
	print(`idea: calls {calls}`)
	print(
		`idea: verdict {verdict}; commit these and push them to origin/main before ./zn status {id} preparing`
	)
end
