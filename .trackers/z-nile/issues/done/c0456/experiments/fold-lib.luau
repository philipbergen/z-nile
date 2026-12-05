--!strict
-- c0456: pure rules for verifying the top-20 lesson graduation against a merge base.
-- Parses graduated.tsv in c0455's exact 4-column TSV format so the spec runs before and after c0455 lands.
local lessons = require("@znile/engine/lessons")

local fold = {}

fold.TARGET_COUNT = 20
fold.GRADUATE_MIN_ITEMS = 5
fold.LEDGER_PATH = "z-nile/skills/graduated.tsv"

fold.SKILLS = {
	["z-design"] = true,
	["zz-arch"] = true,
	["zz-test"] = true,
}

fold.EXCLUDED = {
	["z-design/experiments-record-their-bounded-command"] = true,
	["zz-test/no-vacuous-pass"] = true,
	["z-design/check-paths-from-the-home"] = true,
	["z-design/checks-read-only-what-the-branch-cannot-rewrite"] = true,
	["z-design/checks-run-as-done-runs-them"] = true,
}

-- Lessons among the top 20 whose rules are already stated in their destination on main.
fold.ALREADY_STATED = {
	["z-design/restated-rules-move-together"] = true,
	["z-design/new-rules-migrate-existing-work"] = true,
	["z-design/design-the-execution-window"] = true,
	["zz-arch/one-reader-per-format"] = true,
	["zz-arch/guard-no-is-explicit"] = true,
}

fold.SKILL_FILES = {
	"z-nile/skills/z-design/SKILL.md",
	"z-nile/skills/z-design/checklists/chore.md",
	"z-nile/skills/z-design/checklists/defect.md",
	"z-nile/skills/z-design/checklists/feature.md",
	"z-nile/skills/zz-arch/SKILL.md",
	"z-nile/skills/zz-test/SKILL.md",
}

local DESIGN_CHECKLISTS: { [string]: string } = {
	["z-nile/skills/z-design/checklists/chore.md"] = "# Design checklist: chore",
	["z-nile/skills/z-design/checklists/defect.md"] = "# Design checklist: defect",
	["z-nile/skills/z-design/checklists/feature.md"] = "# Design checklist: feature",
}

export type Candidate = {
	id: string,
	skill: string,
	title: string,
	items: { string },
}

export type LedgerRow = {
	id: string,
	title: string,
	reason: string,
	items: { string },
}

local ITEM_PAT = "^[fdcR]%d%d%d%d$"

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function splitLines(text: string): { string }
	if text == "" then
		return {}
	end
	local lines = string.split(text, "\n")
	if lines[#lines] == "" then
		table.remove(lines)
	end
	return lines
end

function fold.itemsOf(sourceList: { string }?): { string }
	local out: { string } = {}
	for _, s in sourceList or {} do
		local item = string.match(s, "^(%S+)")
		if item and not table.find(out, item) then
			table.insert(out, item)
		end
	end
	table.sort(out)
	return out
end

-- Exact 4-column TSV format defined by c0455 (no header: id, title, reason, comma-separated item ids).
function fold.parseLedger(text: string): ({ LedgerRow }, { string })
	local rows: { LedgerRow } = {}
	local problems: { string } = {}
	local seen: { [string]: boolean } = {}
	local lines = splitLines(text)
	for n, line in lines do
		local who = `graduated.tsv line {n}`
		if line == "" then
			table.insert(problems, `{who}: blank line`)
			continue
		end
		local cols = string.split(line, "\t")
		if #cols ~= 4 then
			table.insert(problems, `{who}: expected 4 tab-separated columns`)
			continue
		end
		local id, title, reason, itemText = cols[1], cols[2], cols[3], cols[4]
		local ok = true
		if not string.match(id, "^[%w%-]+/[a-z0-9%-]+$") then
			table.insert(problems, `{who}: invalid lesson id "{id}"`)
			ok = false
		elseif seen[id] then
			table.insert(problems, `{who}: duplicate lesson id "{id}"`)
			ok = false
		end
		if trim(title) == "" then
			table.insert(problems, `{who}: empty title`)
			ok = false
		end
		if reason ~= "pruned" and not string.match(reason, "^graduated: %S") then
			table.insert(problems, `{who}: invalid reason "{reason}"`)
			ok = false
		end
		local items: { string } = {}
		for item in string.gmatch(itemText, "[^,]+") do
			if not string.match(item, ITEM_PAT) then
				table.insert(problems, `{who}: invalid item id "{item}"`)
				ok = false
			end
			table.insert(items, item)
		end
		if #items == 0 then
			table.insert(problems, `{who}: no citing items`)
			ok = false
		end
		if ok then
			seen[id] = true
			table.insert(rows, { id = id, title = title, reason = reason, items = items })
		end
	end
	return rows, problems
end

function fold.headingMatches(line: string, section: string): boolean
	if line == section then
		return true
	end
	local prefix = section .. " ("
	return string.sub(line, 1, #prefix) == prefix
end

function fold.hasHeading(text: string, section: string): boolean
	for _, line in splitLines(text) do
		if fold.headingMatches(line, section) then
			return true
		end
	end
	return false
end

function fold.validDestination(skill: string, reason: string): (string?, string?, string?)
	local dest, section = string.match(reason, "^graduated: (%S+) (.+)$")
	if not dest or not section then
		return nil, nil, `reason "{reason}" must be "graduated: <destination file> <section>"`
	end
	if skill == "z-design" then
		local wantHeading = DESIGN_CHECKLISTS[dest]
		if not wantHeading then
			return nil,
				nil,
				`z-design destination "{dest}" must be one of z-design/checklists/\{chore,defect,feature\}.md`
		end
		if section ~= wantHeading then
			return nil, nil, `z-design section "{section}" must be "{wantHeading}" for {dest}`
		end
		return dest, section, nil
	elseif skill == "zz-arch" then
		if dest ~= "z-nile/skills/zz-arch/SKILL.md" then
			return nil, nil, `zz-arch destination "{dest}" must be z-nile/skills/zz-arch/SKILL.md`
		end
		if section ~= "## Rules" and section ~= "## Design checklist" then
			return nil, nil, `zz-arch section "{section}" must be "## Rules" or "## Design checklist"`
		end
		return dest, section, nil
	elseif skill == "zz-test" then
		if dest ~= "z-nile/skills/zz-test/SKILL.md" then
			return nil, nil, `zz-test destination "{dest}" must be z-nile/skills/zz-test/SKILL.md`
		end
		if string.sub(section, 1, 3) ~= "## " or #section <= 3 then
			return nil, nil, `zz-test section "{section}" must name a "## <section>" heading`
		end
		return dest, section, nil
	end
	return nil, nil, `skill "{skill}" is not in scope (z-design, zz-arch, zz-test)`
end

function fold.selectTop(tree: lessons.Tree, limit: number?): { Candidate }
	local cap = limit or fold.TARGET_COUNT
	local sources = lessons.sources(tree.items)
	local candidates: { Candidate } = {}
	for id, text in tree.lessons do
		local skill = string.match(id, "^([^/]+)/")
		if not skill or not fold.SKILLS[skill] then
			continue
		end
		if fold.EXCLUDED[id] then
			continue
		end
		local parsed = lessons.parse(id, text)
		if not parsed then
			continue
		end
		local items = fold.itemsOf(sources[id])
		if #items >= fold.GRADUATE_MIN_ITEMS then
			table.insert(candidates, {
				id = id,
				skill = skill,
				title = parsed.title,
				items = items,
			})
		end
	end
	table.sort(candidates, function(a, b)
		if #a.items ~= #b.items then
			return #a.items > #b.items
		end
		return a.id < b.id
	end)
	local out: { Candidate } = {}
	for i = 1, math.min(cap, #candidates) do
		table.insert(out, candidates[i])
	end
	return out
end

local function sortedCopy(list: { string }): { string }
	local out = table.clone(list)
	table.sort(out)
	return out
end

local function listsEqual(a: { string }, b: { string }): boolean
	if #a ~= #b then
		return false
	end
	for i = 1, #a do
		if a[i] ~= b[i] then
			return false
		end
	end
	return true
end

-- AC2: exact set of 20 folded lessons and their graduated.tsv rows against the merge base.
function fold.auditLessons(
	baseTree: lessons.Tree,
	headTree: lessons.Tree,
	baseLedgerText: string,
	headLedgerText: string,
	deletedIds: { string },
	headSkillFiles: { [string]: string },
	limit: number?
): { string }
	local problems: { string } = {}
	local cap = limit or fold.TARGET_COUNT
	local expected = fold.selectTop(baseTree, cap)
	if #expected ~= cap then
		table.insert(problems, `expected {cap} eligible lessons at merge base, found {#expected}`)
		return problems
	end
	local wantById: { [string]: Candidate } = {}
	local wantIds: { string } = {}
	for _, c in expected do
		wantById[c.id] = c
		table.insert(wantIds, c.id)
	end
	table.sort(wantIds)

	local delSet: { [string]: boolean } = {}
	for _, id in deletedIds do
		delSet[id] = true
		if not wantById[id] then
			table.insert(problems, `deleted lesson {id} is not among the first {cap} eligible lessons`)
		end
	end
	for _, id in wantIds do
		if not delSet[id] then
			table.insert(problems, `eligible lesson {id} was not deleted`)
		end
		if headTree.lessons[id] ~= nil then
			table.insert(problems, `folded lesson {id} still has a lesson file on disk`)
		end
	end

	local baseRows, baseErr = fold.parseLedger(baseLedgerText)
	for _, e in baseErr do
		table.insert(problems, `base {e}`)
	end
	local headRows, headErr = fold.parseLedger(headLedgerText)
	for _, e in headErr do
		table.insert(problems, `head {e}`)
	end
	local baseById: { [string]: LedgerRow } = {}
	for _, r in baseRows do
		baseById[r.id] = r
	end
	local headById: { [string]: LedgerRow } = {}
	for _, r in headRows do
		headById[r.id] = r
	end

	for _, br in baseRows do
		local hr = headById[br.id]
		if not hr then
			table.insert(problems, `existing ledger row {br.id} was removed`)
		elseif
			hr.title ~= br.title
			or hr.reason ~= br.reason
			or not listsEqual(sortedCopy(hr.items), sortedCopy(br.items))
		then
			table.insert(problems, `existing ledger row {br.id} was modified`)
		end
	end

	local headSources = lessons.sources(headTree.items)
	for _, hr in headRows do
		if not baseById[hr.id] then
			local want = wantById[hr.id]
			if not want then
				table.insert(
					problems,
					`added ledger row {hr.id} is not among the first {cap} eligible lessons`
				)
				continue
			end
			if hr.title ~= want.title then
				table.insert(problems, `ledger row {hr.id}: title "{hr.title}" does not match "{want.title}"`)
			end
			local dest, section, err = fold.validDestination(want.skill, hr.reason)
			if err or not dest or not section then
				table.insert(problems, `ledger row {hr.id}: {err}`)
			else
				local destText = headSkillFiles[dest]
				if not destText then
					table.insert(problems, `ledger row {hr.id}: destination file {dest} is missing`)
				elseif not fold.hasHeading(destText, section) then
					table.insert(problems, `ledger row {hr.id}: {dest} has no heading matching "{section}"`)
				end
			end
			local wantItems = fold.itemsOf(headSources[hr.id])
			if not listsEqual(sortedCopy(hr.items), wantItems) then
				table.insert(
					problems,
					`ledger row {hr.id}: items "{table.concat(sortedCopy(hr.items), ",")}" do not match citing items "{table.concat(
						wantItems,
						","
					)}"`
				)
			end
		end
	end

	for _, id in wantIds do
		if not headById[id] then
			table.insert(problems, `eligible lesson {id} has no row in graduated.tsv`)
		end
	end

	return problems
end

-- AC3: add-only skill diffs (bullets only), z-design/SKILL.md untouched, enough added bullets per
-- (destination, section) for every non-already-stated folded lesson, and no other harvest.md touched.
function fold.auditSkillDiff(
	baseSkillFiles: { [string]: string },
	headSkillFiles: { [string]: string },
	addedRows: { LedgerRow },
	changedHarvests: { string },
	exemptItems: { string }
): { string }
	local problems: { string } = {}
	local addedBullets: { [string]: { { heading: string, line: string } } } = {}

	for _, path in fold.SKILL_FILES do
		local baseText = baseSkillFiles[path]
		local headText = headSkillFiles[path]
		if not baseText or not headText then
			table.insert(problems, `missing skill file text for {path}`)
			continue
		end
		if path == "z-nile/skills/z-design/SKILL.md" then
			if baseText ~= headText then
				table.insert(problems, `{path} must not change`)
			end
			continue
		end
		local baseLines = splitLines(baseText)
		local headLines = splitLines(headText)
		local bi = 1
		local currentHeading = ""
		addedBullets[path] = {}
		for hi = 1, #headLines do
			local hline = headLines[hi]
			if string.sub(hline, 1, 2) == "# " or string.sub(hline, 1, 3) == "## " then
				currentHeading = hline
			end
			if bi <= #baseLines and hline == baseLines[bi] then
				bi += 1
			else
				if trim(hline) ~= "" then
					local isBullet = string.match(hline, "^%- ") ~= nil
						or string.match(hline, "^%d+%. ") ~= nil
					if not isBullet then
						table.insert(problems, `{path} line {hi}: added non-bullet line: {hline}`)
					else
						table.insert(addedBullets[path], { heading = currentHeading, line = hline })
					end
				end
			end
		end
		if bi <= #baseLines then
			table.insert(
				problems,
				`{path}: existing line was deleted or modified (first unmatched base line {bi}: {baseLines[bi]})`
			)
		end
	end

	-- Count how many newly folded (not ALREADY_STATED) lessons target each (dest, section).
	local needCounts: { [string]: { dest: string, section: string, count: number } } = {}
	for _, row in addedRows do
		if fold.ALREADY_STATED[row.id] then
			continue
		end
		local skill = string.match(row.id, "^([^/]+)/") or ""
		local dest, section, err = fold.validDestination(skill, row.reason)
		if err or not dest or not section then
			table.insert(problems, `added row {row.id}: {err}`)
			continue
		end
		local key = `{dest}\t{section}`
		if not needCounts[key] then
			needCounts[key] = { dest = dest, section = section, count = 0 }
		end
		needCounts[key].count += 1
	end

	local needKeys: { string } = {}
	for k in needCounts do
		table.insert(needKeys, k)
	end
	table.sort(needKeys)
	for _, k in needKeys do
		local need = needCounts[k]
		local got = 0
		for _, entry in addedBullets[need.dest] or {} do
			if fold.headingMatches(entry.heading, need.section) then
				got += 1
			end
		end
		if got < need.count then
			table.insert(
				problems,
				`{need.dest} ({need.section}): expected at least {need.count} added bullet(s) for newly folded lessons, found {got}`
			)
		end
	end

	for _, hpath in changedHarvests do
		local ok = false
		for _, id in exemptItems do
			if string.sub(hpath, -#`/{id}/harvest.md`) == `/{id}/harvest.md` then
				ok = true
				break
			end
		end
		if not ok then
			table.insert(problems, `harvest.md edited outside c0456 and its raft: {hpath}`)
		end
	end

	return problems
end

return fold
