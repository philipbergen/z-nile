--!strict
-- c0456 E1: rank lessons in z-design, zz-arch and zz-test in `./zn lessons --graduate` order
-- (most distinct citing items first, then id), applying c0456's Non-goals exclusions and checking
-- against c0455's frozen legacy-ids.txt. Read-only.
local fs = require("@lune/fs")
local lessons = require("@znile/engine/lessons")

local SKILLS = { ["z-design"] = true, ["zz-arch"] = true, ["zz-test"] = true }
local EXCLUDED = {
	["z-design/experiments-record-their-bounded-command"] = true,
	["zz-test/no-vacuous-pass"] = true,
	["z-design/check-paths-from-the-home"] = true,
	["z-design/checks-read-only-what-the-branch-cannot-rewrite"] = true,
	["z-design/checks-run-as-done-runs-them"] = true,
}

local legacy: { [string]: boolean } = {}
local legacyPath = "z-nile/.tracker/issues/active/c0455/experiments/legacy-ids.txt"
if fs.isFile(legacyPath) then
	for _, line in string.split(fs.readFile(legacyPath), "\n") do
		if line ~= "" then
			legacy[line] = true
		end
	end
end

local tree = lessons.load(".")
local sources = lessons.sources(tree.items)

local function itemsOf(src: { string }?): { string }
	local out: { string } = {}
	for _, s in src or {} do
		local item = string.match(s, "^(%S+)") :: string
		if not table.find(out, item) then
			table.insert(out, item)
		end
	end
	table.sort(out)
	return out
end

type Row =
	{ id: string, title: string, items: { string }, excluded: boolean, inLegacy: boolean, from: string? }
local rows: { Row } = {}
for id, text in tree.lessons do
	local skill = string.match(id, "^([^/]+)/")
	if not skill or not SKILLS[skill] then
		continue
	end
	local parsed = lessons.parse(id, text)
	if not parsed then
		continue
	end
	local items = itemsOf(sources[id])
	if #items >= 5 then
		table.insert(rows, {
			id = id,
			title = parsed.title,
			items = items,
			excluded = EXCLUDED[id] == true,
			inLegacy = legacy[id] == true,
			from = parsed.from,
		})
	end
end

table.sort(rows, function(a, b)
	if #a.items ~= #b.items then
		return #a.items > #b.items
	end
	return a.id < b.id
end)

local rank = 0
for _, r in rows do
	local tag = ""
	if r.excluded then
		tag = " [EXCLUDED]"
	else
		rank += 1
		tag = ` [#{rank}]`
	end
	local leg = if r.inLegacy then " [IN-LEGACY]" else ""
	local fr = if r.from then " [HAS-FROM]" else ""
	print(`{#r.items} items\t{r.id}{tag}{leg}{fr}\t{r.title}`)
end
print(`total >=5 items in 3 skills: {#rows}, eligible: {rank}`)
