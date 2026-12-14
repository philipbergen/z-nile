--!strict
-- Tracker CLI command `work`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local livecall = require("../livecall")
local liveview = require("../liveview")
local process = require("@lune/process")
local projects = require("../projects")
local projroot = require("../projroot")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local tributaries = require("../tributaries")
local workLib = require("../work")
local workerlive = require("../workerlive")
local workgraph = require("../workgraph")
local workread = require("../workread")

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	for k in opts do
		if k ~= "--released" and k ~= "--one" and k ~= "--gave" and k ~= "--ui" then
			cliLib.fail(
				`usage: work [<R-id>|<issue-id>|<tributary>] | next [--released <n>] [--gave <unit>] [--one] [<R-id>|<issue-id>|<tributary>] | graph <R-id> | queue | status (unknown option {k})`
			)
		end
	end
	local released = 0
	if opts["--released"] then
		local raw = opts["--released"][1]
		local n = tonumber(raw)
		if not n or n < 0 or not string.match(raw, "^%d+$") then
			cliLib.fail("usage: work next --released <n>")
		end
		released = n :: number
	end
	local function skillBody(text: string): string
		if string.sub(text, 1, 4) ~= "---\n" then
			return text
		end
		local close = string.find(text, "\n---\n", 5, true)
		if not close then
			return text
		end
		return string.sub(text, close + 5)
	end
	local sub = pos[1]
	-- The folder ./zn was run from (ZN_CWD). A project folder keeps that project's tracker root;
	-- the checkout root, and any other folder, keeps nil and the queue is every project.
	local function scopeOf(): string?
		local here = gitroot.hereDir()
		if here == "" then
			return nil
		end
		local p = projects.inDir(projects.load(), here)
		return if p then p.root else nil
	end
	-- f0420: a theme at a time. A word that is no raft or ticket id must name a tributary of the project the folder holds
	-- (or of every project); one that does not is refused, naming the valid ones.
	local function themeOf(word: string): string
		local names: { string } = {}
		for _, name in projroot.listTributaries(scopeOf()) do
			if name ~= tributaries.EARLIER then
				table.insert(names, name)
			end
		end
		if word == tributaries.EARLIER then
			cliLib.fail(
				`work: {word} holds only finished units, so there is nothing to work in it; tributaries: {table.concat(
					names,
					", "
				)}`
			)
		end
		if not table.find(names, word) then
			cliLib.fail(
				`work: {word} is not a raft, a ticket or a tributary here; tributaries: {table.concat(
					names,
					", "
				)}`
			)
		end
		return word
	end
	if sub == "queue" then
		if #pos ~= 1 or opts["--released"] or opts["--one"] or opts["--ui"] then
			cliLib.fail("usage: ./zn work queue")
		end
		if gitroot.hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
		end
		local queued = workread.collect(nil)
		queued.scope = scopeOf()
		for _, line in workLib.queue(queued) do
			print(line)
		end
		return
	end
	if sub == "status" then
		if #pos ~= 1 or opts["--released"] or opts["--one"] or opts["--ui"] then
			cliLib.fail("usage: ./zn work status")
		end
		if gitroot.hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
		end
		local statusRafts = workLib.kept(workread.collect(nil).rafts, scopeOf())
		local lines = workLib.status(statusRafts)
		if #lines == 0 then
			print("nobody holds a raft")
		else
			for _, line in lines do
				print(line)
			end
		end
		-- f0424: the live layer's workers, when its daemon answers and has any (a read: it never starts one)
		local live = liveview.slim(livecall.snapshot())
		if live and #live.workers > 0 then
			for _, line in liveview.workerLines(live) do
				print(line)
			end
			-- f0421 step 8b: a unit whose next activity no registered worker's CLI can deliver, and what it waits for
			for _, line in workerlive.waitingLines(statusRafts, live.workers) do
				print(line)
			end
			-- a unit held by a quiet worker: who holds it, and the command that frees it when that worker is gone
			for _, line in liveview.heldLines(live, nil, true) do
				print(line)
			end
		end
		return
	end
	if sub == "graph" then
		if
			#pos ~= 2
			or opts["--released"]
			or opts["--one"]
			or opts["--ui"]
			or not string.match(pos[2], "^R%d%d%d%d$")
		then
			cliLib.fail("usage: ./zn work graph <R-id>")
		end
		if gitroot.hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
		end
		print(workgraph.of(workread.collect(nil), pos[2]))
		return
	end
	if sub == "next" then
		local asked: string? = pos[2]
		local theme: string? = nil
		if #pos > 2 or opts["--ui"] then
			cliLib.fail("usage: ./zn work next [--released <n>] [--one] [<R-id>|<issue-id>|<tributary>]")
		end
		if asked and not (string.match(asked, "^R%d%d%d%d$") or string.match(asked, "^[fdc]%d%d%d%d$")) then
			if opts["--one"] then
				cliLib.fail("usage: ./zn work next --one [<R-id>|<issue-id>]")
			end
			theme = themeOf(asked)
			asked = nil
		end
		if gitroot.hasOrigin() then
			sh.git({ "fetch", "--quiet", "origin", "main" })
		end
		local input = workread.collect(asked)
		input.scope = scopeOf()
		input.tributary = theme
		input.released = released
		input.givenBack = if opts["--gave"] then opts["--gave"][1] else nil
		-- f0420: a named raft is walked with its dependencies, unless --one asks for its own next action, and always
		-- under ZN_DISPATCH=1: the dispatcher runs one raft at a time
		input.one = opts["--one"] ~= nil or (process.env.ZN_DISPATCH or "") ~= ""
		-- f0420: a worker of the live layer leaves the units other workers hold to them and claims the one it is given
		local decision = workerlive.decide(workLib, input)
		-- f0399: who carries what, so another session of this person does not resume it unnamed
		local session = input.session or ""
		if session ~= "" then
			local checkout = workread.mainCheckout()
			local item = if decision.raft ~= "" then decision.raft else decision.ticket
			local idle = decision.action == "end" or decision.action == "wait" or decision.action == "none"
			if asked then
				workread.carry(
					checkout,
					if item ~= "" then item else asked,
					if idle then nil else session,
					session
				)
			elseif item ~= "" and not idle and decision.action ~= "release" then
				workread.carry(checkout, item, session)
			end
		end
		print(workLib.report(input, decision, projects.load()))
		return
	end
	local isId = sub ~= nil
		and (string.match(sub, "^R%d%d%d%d$") or string.match(sub, "^[fdc]%d%d%d%d$")) ~= nil
	if opts["--released"] or opts["--one"] or #pos > 1 then
		cliLib.fail(
			"usage: ./zn work [<R-id>|<issue-id>|<tributary>] | next [--released <n>] [--one] [<R-id>|<issue-id>|<tributary>] | graph <R-id> | queue | status"
		)
	end
	local themed: string? = if sub ~= nil and not isId then themeOf(sub) else nil
	if opts["--ui"] and (process.env.ZN_WORK_UI_OPENED or "") ~= "1" then
		if process.env.ZN_LIVE == "off" then
			stdio.ewrite("zn work --ui: live UI disabled (ZN_LIVE=off)\n")
		else
			local znBin = `{workread.mainCheckout()}/zn`
			if fs.isFile(znBin) then
				local appRes = process.exec("bash", { znBin, "app", "--open", "--url-stderr" })
				if appRes.stderr ~= "" then
					stdio.ewrite(appRes.stderr)
				end
			end
		end
	end
	workerlive.register() -- f0420: the session is a worker from the moment it starts (silent, best effort)
	local path = "z-nile/skills/z-work/SKILL.md"
	if not fs.isFile(path) then
		cliLib.fail(`no {path}`)
	end
	stdio.write(skillBody(fs.readFile(path)))
	if themed then
		print(
			`This session's theme is the tributary {themed}. Pass it to every ./zn work next: ./zn work next {themed}.`
		)
	elseif sub then
		local what = if string.match(sub, "^R") then "raft" else "issue"
		print(`This session's {what} is {sub}. Pass it to every ./zn work next.`)
		if what == "raft" then
			if gitroot.hasOrigin() then
				sh.git({ "fetch", "--quiet", "origin", "main" })
			end
			print(workgraph.of(workread.collect(nil), sub))
		end
	end
end
