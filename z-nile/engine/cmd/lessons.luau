--!strict
-- Tracker CLI command `lessons`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local fs = require("@lune/fs")
local lessonsLib = require("../lessons")
local process = require("@lune/process")
local settings = require("../../lib/settings")
local stdio = require("@lune/stdio")

-- The parsed lessons of a loaded tree; a lesson that fails to parse is left out and named on stderr.
local function parsedLessons(tree: lessonsLib.Tree): { lessonsLib.Lesson }
	local ids = {}
	for id in tree.lessons do
		table.insert(ids, id)
	end
	table.sort(ids)
	local out = {}
	for _, id in ids do
		local l, err = lessonsLib.parse(id, tree.lessons[id])
		if l then
			table.insert(out, l)
		else
			stdio.ewrite(`warning: {err}\n`)
		end
	end
	return out
end

local LESSONS_USAGE = "usage: ./zn lessons [--skill <s>]... [--when design|build] [--tag <t>]... [--full] [<word>...]\n"
	.. "       ./zn lessons --tags | --check | --graduate | --check-review <review.md> | --uncovered [<id>...] | --unattributed [<id>...]"

-- `lessons`: list, show, search, validate and report harvest coverage (c0111). Read-only. Usage errors exit 2.
return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local function usage(why: string): never
		stdio.ewrite(`{why}\n{LESSONS_USAGE}\n`)
		return process.exit(2)
	end
	local KNOWN = {
		["--skill"] = true,
		["--when"] = true,
		["--tag"] = true,
		["--full"] = true,
		["--tags"] = true,
		["--check"] = true,
		["--graduate"] = true,
		["--uncovered"] = true,
		["--unattributed"] = true,
		["--check-review"] = true,
	}
	local n = 0
	for k, values in opts do
		if not KNOWN[k] then
			usage(`unknown option {k}`)
		end
		for _, v in values do
			if v == "" then
				usage(`{k} needs a value`)
			end
		end
		n += 1
	end
	local modes = 0
	for _, k in { "--tags", "--check", "--graduate", "--uncovered", "--unattributed", "--check-review" } do
		if opts[k] then
			modes += 1
		end
	end
	if modes > 0 and (n > 1 or (not opts["--uncovered"] and not opts["--unattributed"] and #pos > 0)) then
		usage(
			"--tags, --check, --graduate, --check-review, --uncovered and --unattributed take no other option"
		)
	end
	local when = opts["--when"] and opts["--when"][1]
	if opts["--when"] and (#opts["--when"] > 1 or (when ~= "design" and when ~= "build")) then
		usage("--when is design or build")
	end
	local harvestFlag = if opts["--check"]
		then "--check"
		elseif opts["--uncovered"] then "--uncovered"
		elseif opts["--unattributed"] then "--unattributed"
		else nil
	if harvestFlag and (process.env.ZN_LESSONS_HARVEST or "") == "" then
		local gate, gateErr = settings.readOrigin(".")
		if gateErr then
			stdio.ewrite(`{gateErr}\n`)
		end
		if gate.lessons_harvest == "suspended" then
			print(
				`SKIP harvest ({harvestFlag}): lessons harvest is suspended (origin/main:z-nile/settings.toml)`
			)
			return
		end
	end
	local tree = lessonsLib.load(".")
	local sources = lessonsLib.sources(tree.items)
	if opts["--check"] then
		local problems = lessonsLib.check(tree)
		if #problems > 0 then
			print(table.concat(problems, "\n"))
			process.exit(1)
		end
		local lessonCount, entries = 0, 0
		for _ in tree.lessons do
			lessonCount += 1
		end
		for _, item in tree.items do
			if item.harvest then
				local e = lessonsLib.parseHarvest(item.id, item.harvest)
				entries += #e
			end
		end
		print(`lessons: {lessonCount} lessons, {entries} harvest entries, ok`)
		return
	end
	if opts["--check-review"] then
		-- c0136: the step lines of one review file, wherever it is (an interactive reviewer's file, a dispatcher's state
		-- folder, a stream reviewer's text a lead holds): read-only, before the file is committed and never edited
		local path = opts["--check-review"][1]
		if not fs.isFile(path) then
			usage(`{path}: no such file`)
		end
		local stem = string.match(path, "([^/]+)%.md$") or ""
		local text = fs.readFile(path)
		local out: { string } = {}
		for _, p in lessonsLib.checkNewReview(stem, text, tree.skills) do
			table.insert(out, `{path} {p}`)
		end
		if #out > 0 then
			print(table.concat(out, "\n"))
			process.exit(1)
		end
		print(`{path}: step lines ok`)
		return
	end
	if opts["--uncovered"] or opts["--unattributed"] then
		local items = tree.items
		if #pos > 0 then
			items = {}
			for _, id in pos do
				local found = false
				for _, item in tree.items do
					if item.id == id then
						table.insert(items, item)
						found = true
					end
				end
				if not found and tree.found[id] then
					print(`{id}: no reviews`)
				elseif not found then
					usage(`{id}: no such item`)
				end
			end
		end
		local gaps = if opts["--uncovered"]
			then lessonsLib.uncovered(items)
			else lessonsLib.unattributed(items)
		if #gaps > 0 then
			print(table.concat(gaps, "\n"))
			process.exit(1)
		end
		print(
			if opts["--uncovered"]
				then "harvest: every finding is covered"
				else "harvest: every entry names its step"
		)
		return
	end
	local all = parsedLessons(tree)
	if opts["--graduate"] then
		-- c0455: the lessons cited by 5 or more different items, most first (a `from:` key adds nothing)
		local rows = lessonsLib.graduate(all, sources)
		if #rows == 0 then
			print("(none)")
			return
		end
		for _, row in rows do
			print(`- {row.lesson.id} ({row.lesson.when}, {row.items} items): {row.lesson.check}`)
		end
		return
	end
	if opts["--tags"] then
		local counts: { [string]: number } = {}
		for _, l in all do
			for _, tag in l.tags do
				counts[tag] = (counts[tag] or 0) + 1
			end
		end
		local tags = {}
		for tag in counts do
			table.insert(tags, tag)
		end
		table.sort(tags, function(a, b)
			if counts[a] ~= counts[b] then
				return counts[a] > counts[b]
			end
			return a < b
		end)
		for _, tag in tags do
			print(`{tag} {counts[tag]}`)
		end
		return
	end
	local chosen = lessonsLib.select(all, sources, {
		skills = opts["--skill"],
		when = when :: any,
		tags = opts["--tag"],
		words = pos,
	})
	if not opts["--full"] then
		stdio.write(lessonsLib.index(chosen, sources))
		return
	end
	for i, l in chosen do
		if i > 1 then
			print("")
		end
		local src = table.clone(sources[l.id] or {})
		if l.from then
			table.insert(src, l.from)
		end
		print(`== {lessonsLib.folderOf(tree, l.skill)}/lessons/{l.slug}.md`)
		print(`sources: {if #src > 0 then table.concat(src, ", ") else "none"}`)
		stdio.write(tree.lessons[l.id])
	end
	if #chosen == 0 then
		print("(none)")
	end
end
