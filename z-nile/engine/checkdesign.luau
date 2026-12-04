--!strict
-- f0461: pure design linter over a ticket's texts. Checks (a) Checked AC vs check.sh 1:1 pairing,
-- (b) Test plan own acceptance specs and exact it("...") case names, (c) Regression guard Overrides:
-- via light.overridesOf, and (d) Unknowns & experiments state words and bounded/exempt commands.
local boundcmd = require("./boundcmd")
local easy = require("./easy")
local light = require("./light")
local scan = require("./scan")

local checkdesign = {}

export type Input = {
	id: string,
	doc: string,
	checkSh: string,
	acceptance: { [string]: string },
	basePaths: { string },
	pending: { string },
	home: string,
	homes: { string },
}

local ESCAPES: { [string]: string } = { n = "\n", t = "\t" }

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function isFence(line: string): boolean
	return string.match(line, "^%s*```") ~= nil or string.match(line, "^%s*~~~") ~= nil
end

local function frontField(doc: string, key: string): string?
	local block = string.match(doc, "^%-%-%-\n(.-)\n%-%-%-")
	if not block then
		return nil
	end
	local v = string.match("\n" .. block .. "\n", `\n{key}:[ ]*([^\n]-)[ ]*\n`)
	return if v and v ~= "" then v else nil
end

-- Removes `<!-- ... -->` segments from `line` outside code fences, carrying `inComment` across lines.
local function stripCommentsFromLine(line: string, inComment: boolean): (string, boolean)
	local out: { string } = {}
	local i = 1
	local n = #line
	for _ = 1, n + 1 do
		if i > n then
			break
		end
		if inComment then
			local closeAt = string.find(line, "-->", i, true)
			if not closeAt then
				break
			end
			inComment = false
			i = scan.advance(i, closeAt + 3)
		else
			local openAt = string.find(line, "<!--", i, true)
			if not openAt then
				table.insert(out, string.sub(line, i))
				break
			end
			if openAt > i then
				table.insert(out, string.sub(line, i, openAt - 1))
			end
			inComment = true
			i = scan.advance(i, openAt + 4)
		end
	end
	return table.concat(out), inComment
end

type Sections = {
	checked: { string }?,
	acTop: { string }?,
	plan: { string }?,
	unknowns: { string }?,
}

-- Walks `doc` once, skipping fenced blocks and HTML comments, and captures the first occurrence of each section.
local function extractSections(doc: string): Sections
	local checked: { string }? = nil
	local acTop: { string }? = nil
	local plan: { string }? = nil
	local unknowns: { string }? = nil

	local checkedState, checkedLevel = "before", 0
	local acState = "before"
	local planState, planLevel = "before", 0
	local unknownsState, unknownsLevel = "before", 0

	local inFence = false
	local inComment = false

	for raw in string.gmatch(doc .. "\n", "([^\n]*)\n") do
		if inFence then
			if isFence(raw) then
				inFence = false
			end
			continue
		end
		if not inComment and isFence(raw) then
			inFence = true
			continue
		end
		local line, nextComment = stripCommentsFromLine(raw, inComment)
		inComment = nextComment
		if not inComment and isFence(line) then
			inFence = true
			continue
		end

		local hashes, rawTitle = string.match(line, "^(#+)%s+(.-)%s*$")
		if hashes and rawTitle then
			local lvl = #hashes
			local title = string.lower(trim(rawTitle))

			if checkedState == "in" and lvl <= checkedLevel then
				checkedState = "done"
			end
			if acState == "in" then
				acState = "done"
			end
			if planState == "in" and lvl <= planLevel then
				planState = "done"
			end
			if unknownsState == "in" and lvl <= unknownsLevel then
				unknownsState = "done"
			end

			if checkedState == "before" and title == "checked" then
				checkedState = "in"
				checkedLevel = lvl
				checked = {}
			elseif acState == "before" and lvl == 2 and title == "acceptance criteria" then
				acState = "in"
				acTop = {}
			elseif planState == "before" and lvl == 2 and title == "test plan" then
				planState = "in"
				planLevel = lvl
				plan = {}
			elseif unknownsState == "before" and lvl == 2 and title == "unknowns & experiments" then
				unknownsState = "in"
				unknownsLevel = lvl
				unknowns = {}
			end
		else
			if checkedState == "in" and checked then
				table.insert(checked, line)
			end
			if acState == "in" and acTop then
				table.insert(acTop, line)
			end
			if planState == "in" and plan then
				table.insert(plan, line)
			end
		end
		if unknownsState == "in" and unknowns then
			-- Keep sub-headings in `unknowns` so entry parsing closes the current `E<n>` at any heading.
			if not hashes or #hashes > unknownsLevel then
				table.insert(unknowns, line)
			end
		end
	end

	return {
		checked = checked,
		acTop = acTop,
		plan = plan,
		unknowns = unknowns,
	}
end

local function checkA(lines: { string }, checkSh: string, out: { string })
	local acOrder: { string } = {}
	local acSeen: { [string]: boolean } = {}
	for _, line in lines do
		local rest = string.match(line, "^%s*[-*+]%s+(.*)$")
		if rest then
			local ac = string.match(rest, "^%*%*(AC%d+)%*%*%s*:")
				or string.match(rest, "^%*%*(AC%d+):%*%*")
				or string.match(rest, "^(AC%d+)%s*:")
			if ac and not acSeen[ac] then
				acSeen[ac] = true
				table.insert(acOrder, ac)
			end
		end
	end

	local shOrder: { string } = {}
	local shSeen: { [string]: boolean } = {}
	for line in string.gmatch(checkSh .. "\n", "([^\n]*)\n") do
		local ac = string.match(line, '^%s*check%s+"(AC%d+):')
		if ac and not shSeen[ac] then
			shSeen[ac] = true
			table.insert(shOrder, ac)
		end
	end

	for _, ac in acOrder do
		if not shSeen[ac] then
			table.insert(out, `(a) {ac} is under ### Checked but check.sh has no check "{ac}: ..." line`)
		end
	end
	for _, ac in shOrder do
		if not acSeen[ac] then
			table.insert(out, `(a) check.sh has check "{ac}: ..." but ### Checked has no {ac}`)
		end
	end
end

local function ownSpecKey(span: string): string?
	if string.sub(span, -10) ~= ".spec.luau" then
		return nil
	end
	if string.sub(span, 1, 11) == "acceptance/" then
		return string.sub(span, 12)
	end
	if not string.find(span, "/", 1, true) then
		return span
	end
	return nil
end

local function extractItCases(src: string): { [string]: boolean }
	local out: { [string]: boolean } = {}
	local pos = 1
	local len = #src
	for _ = 1, len + 1 do
		if pos > len then
			break
		end
		local a, b = string.find(src, '%f[%w_]it%s*%(%s*"', pos)
		if not a or not b then
			break
		end
		local j = b + 1
		local chars: { string } = {}
		local closed = false
		for _ = 1, len - b + 1 do
			if j > len then
				break
			end
			local ch = string.sub(src, j, j)
			if ch == "\\" and j < len then
				local nxt = string.sub(src, j + 1, j + 1)
				table.insert(chars, ESCAPES[nxt] or nxt)
				j = scan.advance(j, j + 2)
			elseif ch == '"' then
				closed = true
				j = scan.advance(j, j + 1)
				break
			else
				table.insert(chars, ch)
				j = scan.advance(j, j + 1)
			end
		end
		if closed then
			out[table.concat(chars)] = true
		end
		pos = scan.advance(pos, j)
	end
	return out
end

local function checkB(lines: { string }, acceptance: { [string]: string }, out: { string })
	local caseCache: { [string]: { [string]: boolean } } = {}
	local function casesOf(key: string): { [string]: boolean }
		local cached = caseCache[key]
		if not cached then
			cached = extractItCases(acceptance[key] or "")
			caseCache[key] = cached
		end
		return cached
	end

	for _, line in lines do
		local entry = string.match(line, "^%s*[-*+]%s+(.*)$")
		if not entry then
			continue
		end
		local sep = string.find(entry, " :: ", 1, true)
		if not sep then
			continue
		end
		local before = string.sub(entry, 1, sep - 1)
		local after = string.sub(entry, sep + 4)

		local lastArrow: number? = nil
		for _, arrow in { " -> ", " → " } do
			local pos = 1
			for _ = 1, #after + 1 do
				local found = string.find(after, arrow, pos, true)
				if not found then
					break
				end
				if not lastArrow or found > lastArrow then
					lastArrow = found
				end
				pos = scan.advance(pos, found + 1)
			end
		end
		local caseText = trim(if lastArrow then string.sub(after, 1, lastArrow - 1) else after)

		local existing: { { span: string, key: string } } = {}
		local missingCount = 0
		for span in string.gmatch(before, "`([^`]+)`") do
			local key = ownSpecKey(span)
			if key then
				if acceptance[key] == nil then
					missingCount += 1
					table.insert(out, `(b) Test plan: {span} is not in the ticket's acceptance/ folder`)
				else
					table.insert(existing, { span = span, key = key })
				end
			end
		end

		if missingCount == 0 and #existing > 0 and caseText ~= "" then
			for rawPart in string.gmatch(caseText, "[^;]+") do
				local part = trim(rawPart)
				if part ~= "" then
					local matched = false
					for _, spec in existing do
						if casesOf(spec.key)[part] then
							matched = true
							break
						end
					end
					if not matched then
						table.insert(out, `(b) Test plan: {existing[1].span} has no case "{part}"`)
					end
				end
			end
		end
	end
end

local function pathExists(p: string, home: string, basePaths: { string }, pending: { string }): boolean
	local candidates = { p }
	if home ~= "" and home ~= "." and string.sub(p, 1, #home + 1) ~= home .. "/" then
		table.insert(candidates, `{home}/{p}`)
	end
	local isPrefix = string.sub(p, -1) == "/"
	for _, list in { basePaths, pending } do
		for _, entry in list do
			for _, cand in candidates do
				if if isPrefix then string.sub(entry, 1, #cand) == cand else entry == cand then
					return true
				end
			end
		end
	end
	return false
end

local function checkC(input: Input, out: { string })
	local ov = light.overridesOf(input.doc)
	if not ov.ok then
		table.insert(out, `(c) Regression guard: {ov.problem}`)
		return
	end
	if ov.template then
		table.insert(
			out,
			"(c) Regression guard: `Overrides:` still holds the template text `<promoted specs`"
		)
		return
	end
	if ov.none then
		return
	end
	for _, p in ov.paths do
		if not pathExists(p, input.home, input.basePaths, input.pending) then
			table.insert(out, `(c) Regression guard: Overrides names {p}, which does not exist at the base`)
		end
	end
	local hasChore = string.find(ov.rest, "%f[%w]c%d%d%d%d%f[^%w]") ~= nil
	local isChore = frontField(input.doc, "type") == "chore"
	local hasThisChore = isChore and string.find(string.lower(ov.rest), "%f[%w]this%s+chore%f[^%w]") ~= nil
	if not hasChore and not hasThisChore then
		table.insert(out, "(c) Regression guard: Overrides names no chore id")
	end
end

-- Extracts the distinct state words from an `E<n>` entry's first parenthesis outside backticks.
function checkdesign.statesOf(entry: string): { string }
	local firstLine = string.match(entry, "^([^\n]*)") or entry
	local outside = string.gsub(firstLine, "`[^`]*`", "")
	local paren = string.match(outside, "%(([^%)]*)%)")
	if not paren then
		return {}
	end
	local out: { string } = {}
	local seen: { [string]: boolean } = {}
	for rawPart in string.gmatch(paren, "[^,:]+") do
		local low = string.lower(trim(rawPart))
		local st: string? = nil
		if low == "not run" then
			st = "not run"
		elseif low == "read" then
			st = "read"
		elseif low == "reasoned" then
			st = "reasoned"
		elseif low == "phase 1" or string.sub(low, -8) == " phase 1" then
			st = "Phase 1"
		elseif low == "run" or string.sub(low, 1, 4) == "run " then
			st = "run"
		end
		if st and not seen[st] then
			seen[st] = true
			table.insert(out, st)
		end
	end
	return out
end

-- Whether a backticked command span is bounded (`./zn run --time <s> --`) or exempt (`./zn`, `*check.sh`, or tooling `lune run`).
function checkdesign.commandPasses(span: string, homes: { string }): boolean
	local s = trim(span)
	if string.match(s, "^%./zn%s+run%s+%-%-time%s+%d+%s+%-%-") then
		return true
	end
	if string.sub(s, 1, 5) == "./zn " and string.match(s, "^%./zn%s+run%f[^%w%-]") == nil then
		return true
	end
	if string.sub(s, -8) == "check.sh" then
		return true
	end
	local target = string.match(s, "^lune%s+run%s+(%S+)")
	if target then
		return boundcmd.isTooling(target, homes)
	end
	return false
end

local function checkD(lines: { string }, homes: { string }, out: { string })
	local entries: { { id: string, lines: { string } } } = {}
	local current: { id: string, lines: { string } }? = nil
	for _, line in lines do
		if string.match(line, "^#+%s") then
			current = nil
		else
			local eid = string.match(line, "^%s*[-*+]%s+%*%*(E%d+)%f[^%w]")
				or string.match(line, "^%s*[-*+]%s+(E%d+)%f[^%w]")
			if eid then
				local entry = { id = eid, lines = { line } }
				table.insert(entries, entry)
				current = entry
			elseif current then
				table.insert(current.lines, line)
			end
		end
	end

	for _, entry in entries do
		local states = checkdesign.statesOf(entry.lines[1])
		if #states == 0 then
			table.insert(
				out,
				`(d) {entry.id}: no state, open it with (run), (not run), (read), (reasoned) or (Phase 1)`
			)
		elseif #states > 1 then
			table.insert(
				out,
				`(d) {entry.id}: states {table.concat(states, " and ")}, open it with (run), (not run), (read), (reasoned) or (Phase 1)`
			)
		elseif states[1] == "run" then
			local full = table.concat(entry.lines, "\n")
			local passes = false
			for span in string.gmatch(full, "`([^`]+)`") do
				if checkdesign.commandPasses(span, homes) then
					passes = true
					break
				end
			end
			if not passes then
				table.insert(out, `(d) {entry.id}: run, but no backticked command that is bounded or exempt`)
			end
		end
	end
end

-- Returns every check (a)-(d) problem in order. An easy ticket with a short note runs (a) and (c) only.
function checkdesign.problems(input: Input): { string }
	local out: { string } = {}
	local sec = extractSections(input.doc)
	local easyNote = frontField(input.doc, "risk") == "easy" and (easy.note(input.doc))

	checkA(sec.checked or sec.acTop or {}, input.checkSh, out)
	if not easyNote then
		checkB(sec.plan or {}, input.acceptance, out)
	end
	checkC(input, out)
	if not easyNote then
		checkD(sec.unknowns or {}, input.homes, out)
	end
	return out
end

return checkdesign
