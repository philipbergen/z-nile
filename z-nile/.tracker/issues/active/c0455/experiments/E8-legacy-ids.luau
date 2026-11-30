--!strict
local lessons = require("@znile/engine/lessons")
local tree = lessons.load(".")
local sources = lessons.sources(tree.items)
local out: { string } = {}
for id, text in tree.lessons do
	local l = lessons.parse(id, text) :: lessons.Lesson
	local src = sources[id] or {}
	local items: { [string]: boolean } = {}
	local n = 0
	for _, s in src do
		local item = string.match(s, "^(%S+)") :: string
		if not items[item] then
			items[item] = true
			n += 1
		end
	end
	if l.from or (#src >= 2 and n == 1) then
		table.insert(out, id)
	end
end
table.sort(out)
print(table.concat(out, "\n"))
