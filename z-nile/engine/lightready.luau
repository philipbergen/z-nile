--!strict
-- f0464 (generalising f0420 step 3): the ONE decision whether `./zn ready <issue>` readies a prepared ticket in no
-- raft alone (making its `single: true` raft in the same claim commit) and whether that raft is light (`light.luau`),
-- made from a tree snapshot (`paths`, `read`): the publish's own (what ready publishes against) or origin/main's (what
-- the walk reads). `ready` and `work next` both ask `lightready.check`, so the walk never answers `ready <issue>` for
-- a ticket that `ready` then refuses. It checks the ticket is prepared in the backlog with an empty `raft:` line and a
-- valid `risk:`, not listed by a raft that is not done (z-raft is grouping it), and passes `readyfacts.singleFrom`
-- (with `onMembers` and `dispatched`), while `light` stays limited to what `light.luau` accepts on real dependency
-- states.

local easy = require("./easy")
local fs = require("@lune/fs")
local light = require("./light")
local process = require("@lune/process")
local publish = require("./publish")
local raftplan = require("./raftplan")
local readycheck = require("./readycheck")
local readyfacts = require("./readyfacts")
local rounds = require("./rounds")
local sendback = require("./sendback")
local settings = require("../lib/settings")
local sh = require("../lib/sh")
local statusLib = require("./status")
local stdio = require("@lune/stdio")
local store = require("./store")

local lightready = {}

export type Opts = {
	onMembers: { string }?, -- members of the raft `--on` names, taken as done (f0399)
	dispatched: boolean?, -- ready under ./zn dispatch (every member needs an approval that holds)
	preCodeApproval: boolean?, -- c0609: pre-resolved by caller so bulk scans warn once
}

export type Check = {
	why: string?, -- why ready refuses to ready the ticket alone (nil: it does)
	light: boolean?, -- true only when light.luau accepts the ticket (never when built --on)
	lightWhy: string?, -- light.luau's reason when not light
	reviewed: boolean?, -- c0435: the ticket has a design review on the snapshot (nil: not read)
	groupedBy: string?, -- the raft that lists it and is not done: z-raft is grouping it
}

export type ClaimHow = {
	dispatched: boolean,
	on: string?,
	light: boolean,
}

local function frontOf(text: string): { [string]: string }
	local out: { [string]: string } = {}
	local block = string.match(text, "^%-%-%-\n(.-)\n%-%-%-") or ""
	for line in string.gmatch(block .. "\n", "([^\n]*)\n") do
		local k, v = string.match(line, "^([%w_]+):[ ]*(.*)$")
		if k and v then
			out[k] = (string.gsub(v, "%s+$", ""))
		end
	end
	return out
end

local function stateOf(path: string): string
	return if string.find(path, "/active/", 1, true)
		then "active"
		elseif string.find(path, "/done/", 1, true) then "done"
		else "backlog"
end

local function docPath(paths: { string }, id: string): string?
	for _, p in paths do
		local pid, rel = publish.itemPath(p)
		if pid == id and rel == `{id}.md` then
			return p
		end
	end
	return nil
end

-- origin/main as a snapshot: every path and a reader.
function lightready.originView(): ({ string }, (string) -> string?)
	local listed = sh.run("git", { "ls-tree", "-r", "--name-only", "origin/main" })
	local paths: { string } = {}
	if listed.ok then
		for p in string.gmatch(listed.stdout, "[^\n]+") do
			table.insert(paths, p)
		end
	end
	local cache: { [string]: string? } = {}
	local function read(p: string): string?
		if cache[p] == nil then
			local shown = sh.run("git", { "show", `origin/main:{p}` })
			cache[p] = if shown.ok then shown.stdout else ""
		end
		local got = cache[p] :: string
		return if got == "" then nil else got
	end
	return paths, read
end

local function checkText(): string
	local path = "z-nile/templates/raft/check.sh"
	return if fs.isFile(path) then fs.readFile(path) else 'check "RC0: light"\n'
end

function lightready.check(id: string, paths: { string }, read: (string) -> string?, opts: Opts?): Check
	local doc = docPath(paths, id)
	local text = if doc then read(doc) else nil
	if not doc or not text then
		return { why = `{id} is not on origin/main` }
	end
	local front = frontOf(text)
	local at = statusLib.effective(front, stateOf(doc))
	if stateOf(doc) ~= "backlog" or at ~= "prepared" then
		return { why = `it is {at} in {stateOf(doc)}, not prepared in the backlog` }
	end
	if (front.raft or "") ~= "" then
		return { why = `{id} already belongs to {front.raft}` }
	end
	for _, p in paths do
		local rid, rrel = publish.itemPath(p)
		if rid and string.match(rid, "^R%d%d%d%d$") and rrel == `{rid}.md` and stateOf(p) ~= "done" then
			local rt = read(p)
			if rt and table.find(store.idList(frontOf(rt).issues), id) then
				return { why = `{id} is listed by {rid}: z-raft is grouping it`, groupedBy = rid }
			end
		end
	end
	local level, badRisk = rounds.level(front.risk)
	if not level then
		return { why = `{id}: {badRisk}` }
	end
	if not light.hasRaftLine(text) then
		return { why = `{id}: its document has no raft: line: add an empty one` }
	end
	local unmet = false
	local deps: { { id: string, state: string } } = {}
	for _, dep in store.idList(front.depends_on) do
		local dp = docPath(paths, dep)
		local state = if dp then stateOf(dp) else "missing"
		if state ~= "done" then
			unmet = true
		end
		table.insert(deps, { id = dep, state = state })
	end
	-- the readiness facts, from the same snapshot
	local folder = string.sub(doc, 1, #doc - #id - 4)
	local files: { [string]: string } = {}
	local prefix = folder .. "/"
	for _, p in paths do
		if string.sub(p, 1, #prefix) == prefix then
			local rel = string.sub(p, #prefix + 1)
			if
				raftplan.isDesignFile(rel, id)
				or rel == "approval.md"
				or rel == "guesses.md"
				or rel == sendback.FILE
				or rel == "idea-review-001.md"
			then
				local body = read(p)
				if body then
					files[rel] = body
				end
			end
		end
	end
	local reviewed = easy.hasDesignReview(files)
	-- the light rule is still judged on real dependency states (so a ticket built --on an unlanded raft is never light)
	local rule = light.reason({
		members = {
			{
				risk = front.risk,
				doc = text,
				designReady = front.design == "ready",
				check = files["check.sh"],
			},
		},
		depsMet = not unmet,
		designReviewed = reviewed,
		reviews = easy.reviewTexts(files),
	})
	local isLight = rule == nil
	local o: Opts = opts or {}
	local preCodeOn: boolean
	if o.preCodeApproval ~= nil then
		preCodeOn = o.preCodeApproval
	elseif (process.env.ZN_PRE_CODE_APPROVAL or "") ~= "" then
		preCodeOn = true
	else
		local g, gerr = settings.parseGate(read(settings.FILE))
		if gerr then
			stdio.ewrite(`{gerr}\n`)
		end
		preCodeOn = g.pre_code_approval ~= "off"
	end
	local specs = readycheck.specs(files, {})
	local refused = readyfacts.singleFrom(
		{
			id = id,
			design = front.design or "",
			doc = text,
			deps = deps,
			files = files,
			specs = specs,
			approval = files["approval.md"],
			approvalFile = `{folder}/approval.md`,
			ideaUnrecaptured = readyfacts.ideaUnrecaptured(id, text, files, specs),
		},
		"R0000",
		checkText(),
		{
			light = isLight,
			requireApproval = o.dispatched,
			preCodeApproval = preCodeOn,
			onMembers = o.onMembers,
		}
	)
	if refused then
		return { why = refused, light = isLight, lightWhy = rule, reviewed = reviewed }
	end
	return { light = isLight, lightWhy = rule, reviewed = reviewed }
end

-- f0464: the claim commit's message for `ready <issue>`: `Lands: approved` outside the dispatcher, `On: <R>` for
-- `--on`, `Light: true` only for a light raft.
function lightready.claimMessage(raftId: string, issueId: string, how: ClaimHow): string
	local trailers: { string } = {}
	if not how.dispatched then
		table.insert(trailers, "Lands: approved")
	end
	if how.on and how.on ~= "" then
		table.insert(trailers, `On: {how.on}`)
	end
	if how.light then
		table.insert(trailers, "Light: true")
	end
	local subject = `tracker: ready {raftId} {issueId}`
	if #trailers == 0 then
		return subject
	end
	return subject .. "\n\n" .. table.concat(trailers, "\n")
end

return lightready
