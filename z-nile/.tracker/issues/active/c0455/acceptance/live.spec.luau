--!strict
-- c0455 AC8: on the real tree after the prune, `lessons.check` finds nothing, every ledger row names no lesson file,
-- every legacy line names a lesson file and the file is no longer than LEGACY_MAX, and no lesson that has no from:
-- key and one citation is left. Reads the real files; writes nothing.
local fs = require("@lune/fs")
local lessons = require("@znile/engine/lessons")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

return t.spec("c0455 the real tree after the prune", function(it)
	local tree = lessons.load(TOP)

	it("lessons --check passes", function()
		t.expect(lessons.check(tree)).toEqual({})
	end)

	it("the ledger exists, every row is pruned or graduated, and no row's lesson file is left", function()
		local rows, problems = lessons.parseLedger(fs.readFile(`{TOP}/{lessons.LEDGER_PATH}`))
		t.expect(problems).toEqual({})
		t.expect(#rows > 0).toBe(true)
		for _, row in rows do
			if tree.lessons[row.id] ~= nil then
				error(`{row.id} is in the ledger and still a file`)
			end
		end
	end)

	it("the legacy list exists, names only lesson files, and is at most LEGACY_MAX lines", function()
		local ids, problems = lessons.parseLegacy(fs.readFile(`{TOP}/{lessons.LEGACY_PATH}`))
		t.expect(problems).toEqual({})
		t.expect(#ids <= lessons.LEGACY_MAX).toBe(true)
		for _, id in ids do
			if tree.lessons[id] == nil then
				error(`{id} is in legacy-lessons.txt and is no lesson file`)
			end
		end
	end)

	it("no lesson with no from: key and one citation is left", function()
		local sources = lessons.sources(tree.items)
		local ids, _ = lessons.parseLegacy(fs.readFile(`{TOP}/{lessons.LEGACY_PATH}`))
		for id, text in tree.lessons do
			local l = lessons.parse(id, text)
			local n = #(sources[id] or {})
			if l and not l.from and n == 1 and not l.cause and not l.recurs and not table.find(ids, id) then
				error(`{id} has one citation and no way past the staging rule`)
			end
		end
	end)
end)
