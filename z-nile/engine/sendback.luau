--!strict
-- An issue's rework.md (f0465, handed from f0423 §6): append-only record of owner rework rulings.
-- Pure: texts and structs in, parsed entries / verdicts / texts out. No fs, process, sh or git.
-- Format:
--   # rework
--
--   ## W1 (design, 2026-11-20T18:42:00Z, walkthrough 20261120T184000Z-a1b2)
--   - guess: G2
--   - rejected: <64-hex contract hash, or `patch <40-hex>` for code stage>
--   - owner: <the owner's words, one line>
--   - lesson: <rule>
--   - ask: <question?>
--   - into: <skill>/<slug>

local closing = require("./closing")
local contract = require("./contract")
local statusLib = require("./status")

local sendback = {}

sendback.FILE = "rework.md"
sendback.STAGES = { "idea", "design", "code" }

export type LayerState = "backlog" | "unfinished" | "finished"

export type Entry = {
	n: number,
	stage: string,
	when: string,
	run: string?,
	guess: string,
	rejected: string,
	owner: string,
	lesson: string?,
	ask: string?,
	into: string?,
}

export type NewEntry = {
	stage: string,
	when: string,
	run: string?,
	guess: string,
	rejected: string,
	owner: string,
	lesson: string?,
	ask: string?,
	into: string?,
}

export type State = {
	open: boolean,
	openEntries: { Entry },
	openEntry: Entry?,
	needsIdea: boolean,
	maxIdeaN: number?,
	since: number?,
	latest: Entry?,
}

local HEADER = "# rework"
local HEX64 = "^" .. string.rep("[0-9a-f]", 64) .. "$"
local PATCH40 = "^patch " .. string.rep("[0-9a-f]", 40) .. "$"
local RUN_ID = "^%d%d%d%d%d%d%d%dT%d%d%d%d%d%dZ%-%x%x%x%x$"
local GUESS_ID = "^G[1-9]%d*$"
local INTO_ID = "^[a-z][a-z0-9%-]*/[a-z0-9][a-z0-9%-]*$"
local KNOWN_KEYS: { [string]: boolean } = {
	guess = true,
	rejected = true,
	owner = true,
	lesson = true,
	ask = true,
	into = true,
}

local MONTH_DAYS = { 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31 }

local function isLeap(y: number): boolean
	return (y % 4 == 0 and y % 100 ~= 0) or (y % 400 == 0)
end

local function daysInMonth(y: number, mo: number): number
	if mo == 2 and isLeap(y) then
		return 29
	end
	return MONTH_DAYS[mo] or 31
end

local function parseIso(iso: string): (number?, number?, number?, number?, number?, number?)
	local ys, mos, ds, hs, mis, secs = string.match(iso, "^(%d%d%d%d)%-(%d%d)%-(%d%d)T(%d%d):(%d%d):(%d%d)Z$")
	if not ys then
		return nil, nil, nil, nil, nil, nil
	end
	local y = tonumber(ys) :: number
	local mo = tonumber(mos) :: number
	local d = tonumber(ds) :: number
	local h = tonumber(hs) :: number
	local mi = tonumber(mis) :: number
	local sec = tonumber(secs) :: number
	if mo < 1 or mo > 12 or d < 1 or d > daysInMonth(y, mo) or h > 23 or mi > 59 or sec > 59 then
		return nil, nil, nil, nil, nil, nil
	end
	return y, mo, d, h, mi, sec
end

local function validIso(iso: string): boolean
	local y = parseIso(iso)
	return y ~= nil
end

local function isStage(stage: string): boolean
	return table.find(sendback.STAGES, stage) ~= nil
end

local function checkField(name: string, value: string): string?
	if string.match(value, "^%s*$") then
		return `{name} is empty`
	end
	if string.find(value, "[\r\n]") then
		return `{name} has a line break`
	end
	return nil
end

local function validateFields(
	stage: string,
	when: string,
	run: string?,
	guess: string?,
	rejected: string?,
	owner: string?,
	lesson: string?,
	ask: string?,
	into: string?
): string?
	if not isStage(stage) then
		return `unknown stage "{stage}" (expected idea, design or code)`
	end
	if not validIso(when) then
		return `invalid UTC timestamp "{when}"`
	end
	if run ~= nil and not string.match(run, RUN_ID) then
		return `invalid walkthrough run id "{run}"`
	end
	if guess == nil then
		return "missing - guess:"
	end
	local gErr = checkField("guess", guess)
	if gErr then
		return gErr
	end
	if guess ~= "none" and not string.match(guess, GUESS_ID) then
		return `invalid guess "{guess}" (expected G<n> or none)`
	end
	if rejected == nil then
		return "missing - rejected:"
	end
	local rErr = checkField("rejected", rejected)
	if rErr then
		return rErr
	end
	if stage == "code" then
		if not string.match(rejected, PATCH40) then
			return `code rework rejected must be "patch <40-hex>", got "{rejected}"`
		end
	else
		if not string.match(rejected, HEX64) then
			return `{stage} rework rejected must be a 64-hex contract hash, got "{rejected}"`
		end
	end
	if owner == nil then
		return "missing - owner:"
	end
	local oErr = checkField("owner", owner)
	if oErr then
		return oErr
	end
	if lesson ~= nil then
		local lErr = checkField("lesson", lesson)
		if lErr then
			return lErr
		end
	end
	if ask ~= nil then
		local aErr = checkField("ask", ask)
		if aErr then
			return aErr
		end
	end
	if (lesson ~= nil) ~= (ask ~= nil) then
		return "lesson and ask must be given together"
	end
	if ask ~= nil and not string.find(ask, "?", 1, true) then
		return `ask must be a question containing "?"`
	end
	if into ~= nil then
		local iErr = checkField("into", into)
		if iErr then
			return iErr
		end
		if not string.match(into, INTO_ID) then
			return `invalid into "{into}" (expected <skill>/<slug>)`
		end
	end
	return nil
end

function sendback.parse(text: string): ({ Entry }?, string?)
	local norm = (string.gsub((string.gsub(text, "\r\n", "\n")), "\r", "\n"))
	local lines: { string } = {}
	for line in string.gmatch(norm .. "\n", "(.-)\n") do
		table.insert(lines, line)
	end
	for at = #lines, 1, -1 do
		if lines[at] ~= "" then
			break
		end
		lines[at] = nil
	end
	if lines[1] ~= HEADER then
		return nil, `the first line must be "{HEADER}"`
	end
	local out: { Entry } = {}
	type Draft = {
		n: number,
		stage: string,
		when: string,
		run: string?,
		fields: { [string]: string },
	}
	local cur: Draft? = nil

	local function finishCur(): string?
		if cur == nil then
			return nil
		end
		local c = cur :: Draft
		local f = c.fields
		local err =
			validateFields(c.stage, c.when, c.run, f.guess, f.rejected, f.owner, f.lesson, f.ask, f.into)
		if err then
			return `W{c.n}: {err}`
		end
		table.insert(out, {
			n = c.n,
			stage = c.stage,
			when = c.when,
			run = c.run,
			guess = f.guess,
			rejected = f.rejected,
			owner = f.owner,
			lesson = f.lesson,
			ask = f.ask,
			into = f.into,
		})
		cur = nil
		return nil
	end

	for i = 2, #lines do
		local line = lines[i]
		if line == "" then
			continue
		end
		if string.sub(line, 1, 3) == "## " then
			local ferr = finishCur()
			if ferr then
				return nil, ferr
			end
			local nStr, stage, when, rest = string.match(line, "^## W(%d+) %(([^,]+), ([^,%)]+)(.*)%)$")
			if not nStr or not stage or not when or rest == nil then
				return nil, `line {i}: malformed rework heading "{line}"`
			end
			local expected = #out + 1
			if nStr ~= tostring(expected) then
				return nil, `line {i}: expected W{expected}, got W{nStr}`
			end
			local run: string? = nil
			if rest ~= "" then
				local r = string.match(rest, "^, walkthrough ([^,%)]+)$")
				if not r then
					return nil, `line {i}: malformed walkthrough suffix "{rest}"`
				end
				run = r
			end
			cur = { n = expected, stage = stage, when = when, run = run, fields = {} }
		elseif string.sub(line, 1, 2) == "- " then
			if cur == nil then
				return nil, `line {i}: field before any rework heading`
			end
			local key, value = string.match(line, "^%- ([a-z]+): (.*)$")
			if not key or value == nil then
				return nil, `line {i}: malformed field "{line}"`
			end
			if not KNOWN_KEYS[key] then
				return nil, `line {i}: unknown key "{key}"`
			end
			local c = cur :: Draft
			if c.fields[key] ~= nil then
				return nil, `W{c.n}: repeated key "{key}"`
			end
			local ferr = checkField(key, value)
			if ferr then
				return nil, `W{c.n}: {ferr}`
			end
			c.fields[key] = value
		else
			return nil, `line {i}: unexpected line "{line}"`
		end
	end
	local ferr = finishCur()
	if ferr then
		return nil, ferr
	end
	if #out == 0 then
		return nil, "rework.md has no entries"
	end
	return out, nil
end

function sendback.render(entries: { Entry }): string
	local lines: { string } = { HEADER }
	for _, e in entries do
		table.insert(lines, "")
		local tail = if e.run then `, walkthrough {e.run}` else ""
		table.insert(lines, `## W{e.n} ({e.stage}, {e.when}{tail})`)
		table.insert(lines, `- guess: {e.guess}`)
		table.insert(lines, `- rejected: {e.rejected}`)
		table.insert(lines, `- owner: {e.owner}`)
		if e.lesson then
			table.insert(lines, `- lesson: {e.lesson}`)
		end
		if e.ask then
			table.insert(lines, `- ask: {e.ask}`)
		end
		if e.into then
			table.insert(lines, `- into: {e.into}`)
		end
	end
	return table.concat(lines, "\n") .. "\n"
end

function sendback.append(existing: string?, item: NewEntry): (string?, number?, string?)
	local entries: { Entry } = {}
	if existing and existing ~= "" then
		local parsed, err = sendback.parse(existing)
		if not parsed then
			return nil, nil, `{sendback.FILE} does not parse: {err}`
		end
		entries = parsed
	end
	local err = validateFields(
		item.stage,
		item.when,
		item.run,
		item.guess,
		item.rejected,
		item.owner,
		item.lesson,
		item.ask,
		item.into
	)
	if err then
		return nil, nil, err
	end
	local n = #entries + 1
	table.insert(entries, {
		n = n,
		stage = item.stage,
		when = item.when,
		run = item.run,
		guess = item.guess,
		rejected = item.rejected,
		owner = item.owner,
		lesson = item.lesson,
		ask = item.ask,
		into = item.into,
	})
	return sendback.render(entries), n, nil
end

local function sameEntry(a: Entry, b: Entry): boolean
	return a.n == b.n
		and a.stage == b.stage
		and a.when == b.when
		and a.run == b.run
		and a.guess == b.guess
		and a.rejected == b.rejected
		and a.owner == b.owner
		and a.lesson == b.lesson
		and a.ask == b.ask
		and a.into == b.into
end

-- Publish validator: ensures `content` is valid rework.md with strictly +1 entry appended to `existing`
-- and every prior entry preserved unchanged. Returns the appended stage on success, or nil and reason.
function sendback.appendOnly(existing: string?, content: string): (string?, string?)
	local old: { Entry } = {}
	if existing and existing ~= "" then
		local parsed, err = sendback.parse(existing)
		if not parsed then
			return nil, `existing {sendback.FILE} does not parse: {err}`
		end
		old = parsed
	end
	local now, err = sendback.parse(content)
	if not now then
		return nil, `new {sendback.FILE} does not parse: {err}`
	end
	local nextEntries = now :: { Entry }
	if #nextEntries ~= #old + 1 then
		return nil, `rework.md must append exactly one entry (had {#old}, got {#nextEntries})`
	end
	for i = 1, #old do
		if not sameEntry(old[i], nextEntries[i]) then
			return nil, `rework.md entry W{i} changed: rework.md is append-only`
		end
	end
	return nextEntries[#nextEntries].stage, nil
end

type Front = { keys: { [string]: string }, body: string, lines: { string } }

local function frontParts(text: string): Front?
	local block, body = string.match(text, "^%-%-%-\n(.-)\n%-%-%-\n(.*)$")
	if not block or body == nil then
		return nil
	end
	local byKey: { [string]: string } = {}
	local all: { string } = {}
	for line in string.gmatch(block .. "\n", "([^\n]*)\n") do
		table.insert(all, line)
		local k = string.match(line, "^([%w_]+):")
		if k then
			if byKey[k] ~= nil then
				return nil
			end
			byKey[k] = (string.gsub(string.match(line, "^[%w_]+:[ ]*(.-)[ ]*$") or "", "%s+$", ""))
		end
	end
	return { keys = byKey, body = body, lines = all }
end

-- Publish validator for an existing issue document edited in the same commit as an idea/design rework.md append:
-- body byte-identical, only `design:` (-> draft) and `status:` (unchanged if preparing, else new-<three words>) change,
-- and neither version is closed.
function sendback.docGuard(existing: string, content: string): string?
	if closing.closedDoc(existing) then
		return "a closed issue's document is never reworked"
	end
	if closing.closedDoc(content) then
		return "a rework never closes an issue"
	end
	local before = frontParts(existing)
	local after = frontParts(content)
	if not before or not after then
		return "rework document has malformed frontmatter"
	end
	if before.body ~= after.body then
		return "a rework changes only design: and status: in the frontmatter (body must stay identical)"
	end
	local function nonStatusDesign(lines: { string }): { string }
		local kept: { string } = {}
		for _, line in lines do
			if not string.match(line, "^status:") and not string.match(line, "^design:") then
				table.insert(kept, line)
			end
		end
		return kept
	end
	local bRest = nonStatusDesign(before.lines)
	local aRest = nonStatusDesign(after.lines)
	if #bRest ~= #aRest then
		return "a rework changes only design: and status: in the frontmatter"
	end
	for i = 1, #bRest do
		if bRest[i] ~= aRest[i] then
			return "a rework changes only design: and status: in the frontmatter"
		end
	end
	if after.keys.design ~= "draft" then
		return `rework must set design: draft, got "{after.keys.design or ""}"`
	end
	local prevState = statusLib.parse(before.keys.status)
	local nextStatus = after.keys.status or ""
	if prevState == "preparing" then
		if nextStatus ~= (before.keys.status or "") then
			return "rework must preserve an existing preparing status stamp"
		end
	else
		if not string.match(nextStatus, "^new%-%l+%-%l+%-%l+$") then
			return `rework must stamp status: new-<three words>, got "{nextStatus}"`
		end
	end
	return nil
end

-- Rewrites `rejected: <oldHash>` to `rejected: <newHash>` on idea/design entries during compact/renumber/remap.
-- Returns nil when text does not parse or no entry matched `oldHash`.
function sendback.reseal(text: string, oldHash: string, newHash: string): string?
	if oldHash == "" or newHash == "" or oldHash == newHash then
		return nil
	end
	if not string.match(newHash, HEX64) then
		return nil
	end
	local entries = sendback.parse(text)
	if not entries then
		return nil
	end
	local changed = false
	for _, e in entries do
		if (e.stage == "idea" or e.stage == "design") and e.rejected == oldHash then
			e.rejected = newHash
			changed = true
		end
	end
	if not changed then
		return nil
	end
	return sendback.render(entries)
end

-- Highest W<n> across all entries with stage == "idea", or nil if none.
function sendback.maxIdeaN(entries: { Entry }): number?
	local best: number? = nil
	for _, e in entries do
		if e.stage == "idea" then
			if best == nil or e.n > (best :: number) then
				best = e.n
			end
		end
	end
	return best
end

-- Pure UTC +1 second step for YYYY-MM-DDTHH:MM:SSZ.
function sendback.nextIso(iso: string): string
	local y, mo, d, h, mi, sec = parseIso(iso)
	if not y or not mo or not d or not h or not mi or not sec then
		return iso
	end
	sec += 1
	if sec >= 60 then
		sec = 0
		mi += 1
		if mi >= 60 then
			mi = 0
			h += 1
			if h >= 24 then
				h = 0
				d += 1
				if d > daysInMonth(y, mo) then
					d = 1
					mo += 1
					if mo > 12 then
						mo = 1
						y += 1
					end
				end
			end
		end
	end
	return string.format("%04d-%02d-%02dT%02d:%02d:%02dZ", y, mo, d, h, mi, sec)
end

-- Monotonic UTC timestamp strictly greater than `floor` (when provided).
function sendback.afterIso(now: string, floor: string?): string
	if floor == nil or floor == "" then
		return now
	end
	if now > floor then
		return now
	end
	return sendback.nextIso(floor)
end

function sendback.entryOpen(
	entry: Entry,
	designReady: boolean,
	contractHash: string?,
	layerState: LayerState,
	finishPatchId: string?
): boolean
	if entry.stage == "idea" or entry.stage == "design" then
		return (not designReady) or (contractHash == nil) or (contractHash == entry.rejected)
	end
	if entry.stage == "code" then
		if layerState == "backlog" then
			return false
		end
		if layerState == "unfinished" then
			return true
		end
		local wanted = string.match(entry.rejected, "^patch ([0-9a-f]+)$")
		if not wanted or not finishPatchId or finishPatchId == "" then
			return true
		end
		return finishPatchId == wanted
	end
	return false
end

function sendback.lastApprovalWhen(approvalText: string?): string?
	if not approvalText or approvalText == "" then
		return nil
	end
	local rows = contract.parse(approvalText)
	if not rows or #rows == 0 then
		return nil
	end
	return rows[#rows].when
end

function sendback.state(
	entries: { Entry },
	designReady: boolean,
	contractHash: string?,
	layerState: LayerState,
	finishPatchId: string?,
	lastApprovalWhen: string?
): State
	local openEntries: { Entry } = {}
	local needsIdea = false
	local maxIdea = sendback.maxIdeaN(entries)
	local latest: Entry? = nil
	for _, e in entries do
		if e.stage == "code" and layerState == "backlog" then
			continue
		end
		local newer = lastApprovalWhen == nil or e.when > lastApprovalWhen
		if newer then
			latest = e
		end
		local isEntryOpen = false
		if e.stage == "code" then
			if layerState == "finished" then
				-- Matching a rejected patch on a finished layer is ALWAYS open, even if a newer pre-code approval exists.
				isEntryOpen = sendback.entryOpen(e, designReady, contractHash, layerState, finishPatchId)
			elseif layerState == "unfinished" and newer then
				isEntryOpen = true
			end
		else
			if newer then
				isEntryOpen = sendback.entryOpen(e, designReady, contractHash, layerState, finishPatchId)
			elseif contractHash ~= nil and contractHash == e.rejected then
				-- Reverting back to an already-rejected contract hash reopens the rework even if approved later.
				isEntryOpen = true
			end
		end
		if isEntryOpen then
			table.insert(openEntries, e)
			if e.stage == "idea" then
				needsIdea = true
			end
		end
	end
	local isOpen = #openEntries > 0
	local since: number? = nil
	if not isOpen and latest ~= nil then
		since = (latest :: Entry).n
	end
	return {
		open = isOpen,
		openEntries = openEntries,
		openEntry = if isOpen then openEntries[#openEntries] else nil,
		needsIdea = needsIdea,
		maxIdeaN = maxIdea,
		since = since,
		latest = latest,
	}
end

function sendback.formatSummary(entry: Entry): string
	local runPart = if entry.run then `, walkthrough {entry.run}` else ""
	return `W{entry.n} ({entry.stage}, {entry.when}{runPart}, guess {entry.guess}): {entry.owner}`
end

function sendback.formatOpenList(entries: { Entry }): string
	local parts: { string } = {}
	for _, e in entries do
		table.insert(parts, sendback.formatSummary(e))
	end
	return table.concat(parts, "; ")
end

return sendback
