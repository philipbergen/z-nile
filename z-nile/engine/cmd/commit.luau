--!strict
-- Tracker CLI command `commit`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local gitroot = require("../gitroot")
local modelcmd = require("../modelcmd")
local modelguard = require("../modelguard")
local process = require("@lune/process")
local recording = require("../recording")
local reviewrec = require("../reviewrec")
local sh = require("../../lib/sh")
local stack = require("../stack")
local stdio = require("@lune/stdio")
local store = require("../store")

local function activeRaft(): store.Item
	local raft = gitroot.currentRaft()
	if not raft then
		cliLib.fail(
			`not on an active raft's branch ({sh.git({ "branch", "--show-current" })}): run it in the raft's worktree (./zn worktree <R-id>)`
		)
	end
	return raft :: store.Item
end

return function(_pos: { string }, opts: cliLib.Opts, _usage: string)
	local message = opts["-m"] and opts["-m"][1]
	if not message or message == "" then
		cliLib.fail(
			"usage: commit -m <msg> [--issue <id>]... [--phase build|code-review|deliver] [--model <id>]"
		)
	end
	-- phase and tokens are checked before anything is staged
	local phase = "build"
	if opts["--phase"] then
		phase = opts["--phase"][1]
		if phase == "capture" or phase == "prep" or phase == "design-review" then
			cliLib.fail(`{phase} is recorded with ./zn spend`)
		elseif phase ~= "build" and phase ~= "code-review" and phase ~= "deliver" then
			cliLib.fail("commit --phase is build, code-review or deliver")
		end
	end
	if opts["--tokens"] or opts["--time"] then
		stdio.ewrite("commit: --time and --tokens are ignored; cost is measured\n")
	end
	local model = recording.modelOption("commit", opts)
	local raft = activeRaft()
	-- f0459: the lifecycle model guard, before anything is staged: a layer's commit records its issue's code, a review's
	-- file the final review, any other code-review commit the answer to it
	local addsReview = false
	do
		local parsedLayer = stack.parse(sh.git({ "branch", "--show-current" }))
		local onLayer = parsedLayer ~= nil and parsedLayer.raft == raft.id
		local porcelain = sh.git({ "status", "--porcelain", "--untracked-files=all" })
		-- a commit that adds a final review's file records that review, whatever its phase (design-review-002 F3)
		local reviewFile = modelguard.addedReview(porcelain)
		addsReview = reviewFile ~= nil
		local key = if reviewFile then "commit-final-review" else `commit-{phase}`
		local layerIssue = if onLayer and reviewFile == nil then (parsedLayer :: stack.Layer).issue else nil
		modelcmd.guard(
			key,
			layerIssue or raft.id,
			{ review = reviewFile, flag = model, raft = raft.id, phase = phase }
		)
	end
	if phase == "code-review" and model ~= nil then
		-- a review on the model that wrote the code is allowed, and the record says so (reviewrec, the one note)
		local same = reviewrec.noteFor(raft, "build", model, ".")
		if same ~= nil then
			message = `{message} {same}`
		end
	end
	-- f0421 slice 3: a model the engine neither read nor started is marked on its row
	local declared = modelcmd.declaredNote(model, process.env :: any)
	if declared ~= nil then
		message = `{message} {declared}`
	end
	-- f0459 final-review-001 F1: from an interactive agy session a --model that is not the transcript's is said on the row; a
	-- review's file names the dispatcher's record of the reviewer's model, which the guard has just checked
	local said = if addsReview then nil else modelcmd.sessionNote(model, modelcmd.envNow())
	if said ~= nil then
		message = `{message} {said}`
	end
	recording.recordAndCommit(raft, message, opts["--issue"] or {}, nil, nil, phase, nil, model)
end
