--!strict
-- c0455: the one-time prune, run once by the executor at the checkout's top: `lune run <this file> -- --dry|--write`.
-- --dry prints the counts and the ids and touches nothing; --write deletes each pruned lesson file and writes
-- z-nile/skills/graduated.tsv and z-nile/skills/legacy-lessons.txt. It is computed from the engine's own load and
-- sources at the moment it runs, so the counts are that day's (E1 records the day this was written).
local fs = require("@lune/fs")
local lessons = require("@znile/engine/lessons")
local process = require("@lune/process")

local write = process.args[1] == "--write"
if process.args[1] ~= "--dry" and not write then
	error("usage: prune.luau --dry|--write")
end

local tree = lessons.load(".")
local sources = lessons.sources(tree.items)
local pruned: { { id: string, title: string, items: { string } } } = {}
local legacy: { string } = {}
for id, text in tree.lessons do
	local l = lessons.parse(id, text)
	if not l then
		error(`{id}: does not parse`)
	end
	local src = sources[id] or {}
	local items: { string } = {}
	for _, s in src do
		local item = string.match(s, "^(%S+)") :: string
		if not table.find(items, item) then
			table.insert(items, item)
		end
	end
	table.sort(items)
	if l.from then
		table.insert(legacy, id)
	elseif #src == 1 then
		table.insert(pruned, { id = id, title = l.title, items = items })
	elseif #src >= 2 and #items == 1 then
		table.insert(legacy, id)
	end
end
table.sort(pruned, function(a, b)
	return a.id < b.id
end)
table.sort(legacy)
print(`pruned {#pruned}, legacy {#legacy}`)
if not write then
	for _, p in pruned do
		print(`prune {p.id} {table.concat(p.items, ",")}`)
	end
	return
end
local rows: { string } = {}
for _, p in pruned do
	table.insert(rows, `{p.id}\t{p.title}\tpruned\t{table.concat(p.items, ",")}`)
end
fs.writeFile("z-nile/skills/graduated.tsv", table.concat(rows, "\n") .. "\n")
fs.writeFile("z-nile/skills/legacy-lessons.txt", table.concat(legacy, "\n") .. "\n")
for _, p in pruned do
	local skill, slug = string.match(p.id, "^([^/]+)/(.+)$")
	local path = `{(tree.folders :: { [string]: string })[skill :: string]}/lessons/{slug}.md`
	fs.removeFile(path)
end
print("written")
