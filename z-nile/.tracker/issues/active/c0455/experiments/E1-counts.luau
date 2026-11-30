--!strict
-- c0455 E1: the Problem's counts at the current main, from the engine's own load and sources (read-only).
local lessons = require("@znile/engine/lessons")
local tree = lessons.load(".")
local sources = lessons.sources(tree.items)
local total, noFromOne, noFromMulti1, from, fromOne = 0, 0, 0, 0, 0
local items3, items5, cit3, cit5 = 0, 0, 0, 0
for id, text in tree.lessons do
	local l = lessons.parse(id, text)
	if not l then
		continue
	end
	total += 1
	local src = sources[id] or {}
	local set: { [string]: boolean } = {}
	local nItems = 0
	for _, s in src do
		local item = string.match(s, "^(%S+)") :: string
		if not set[item] then
			set[item] = true
			nItems += 1
		end
	end
	if l.from then
		from += 1
		if #src == 1 then
			fromOne += 1
		end
	elseif #src == 1 then
		noFromOne += 1
	elseif #src >= 2 and nItems == 1 then
		noFromMulti1 += 1
	end
	if not (not l.from and #src == 1) then
		if #src >= 3 then
			cit3 += 1
		end
		if #src >= 5 then
			cit5 += 1
		end
		if nItems >= 3 then
			items3 += 1
		end
		if nItems >= 5 then
			items5 += 1
		end
	end
end
print(`total {total} from {from} (one cite {fromOne}) noFromOne {noFromOne} noFromSameItem2+ {noFromMulti1}`)
print(`after prune: cit>=3 {cit3} cit>=5 {cit5} items>=3 {items3} items>=5 {items5}`)
