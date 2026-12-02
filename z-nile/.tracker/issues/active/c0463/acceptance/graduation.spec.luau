--!strict
-- c0463 AC7: the four enforced lessons are graduated into z-nile/skills/graduated.tsv, their lesson files are
-- deleted, z-design/proofs-run-only-by-check-are-pinned is removed from z-nile/skills/legacy-lessons.txt, and
-- z-design/checks-run-as-done-runs-them.md stays (runtime layout check, outside static lint Non-goals).
local fs = require("@lune/fs")
local lessons = require("@znile/engine/lessons")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local GRADUATED = {
	{
		id = "z-design/check-paths-from-the-home",
		file = "z-nile/skills/z-design/lessons/check-paths-from-the-home.md",
	},
	{
		id = "z-design/checks-read-only-what-the-branch-cannot-rewrite",
		file = "z-nile/skills/z-design/lessons/checks-read-only-what-the-branch-cannot-rewrite.md",
	},
	{
		id = "zz-test/check-sh-executes-only-sequestered-files",
		file = "z-nile/skills/zz-test/lessons/check-sh-executes-only-sequestered-files.md",
	},
	{
		id = "z-design/proofs-run-only-by-check-are-pinned",
		file = "z-nile/skills/z-design/lessons/proofs-run-only-by-check-are-pinned.md",
	},
}

return t.spec("c0463 lesson graduation into graduated.tsv", function(it)
	it("deletes the four enforced lesson files and keeps checks-run-as-done-runs-them.md", function()
		for _, g in GRADUATED do
			t.expect(fs.isFile(`{TOP}/{g.file}`)).toBe(false)
		end
		t.expect(fs.isFile(`{TOP}/z-nile/skills/z-design/lessons/checks-run-as-done-runs-them.md`)).toBe(true)
	end)

	it(
		"records a valid graduated row for each enforced lesson in z-nile/skills/graduated.tsv covering every citing item",
		function()
			local ledgerPath = `{TOP}/z-nile/skills/graduated.tsv`
			t.expect(fs.isFile(ledgerPath)).toBe(true)
			local text = fs.readFile(ledgerPath)
			local rows: { [string]: { title: string, reason: string, items: { [string]: boolean } } } = {}
			local counts: { [string]: number } = {}
			for line in string.gmatch(text, "[^\n]+") do
				local cols = string.split(line, "\t")
				if #cols == 4 then
					counts[cols[1]] = (counts[cols[1]] or 0) + 1
					local itemSet: { [string]: boolean } = {}
					for item in string.gmatch(cols[4], "[^,]+") do
						itemSet[item] = true
					end
					rows[cols[1]] = { title = cols[2], reason = cols[3], items = itemSet }
				end
			end
			local tree = lessons.load(TOP)
			local sources = lessons.sources(tree.items)
			for _, g in GRADUATED do
				local row = rows[g.id]
				t.expect(row ~= nil).toBe(true)
				t.expect(counts[g.id]).toBe(1)
				if row then
					t.expect(string.sub(row.reason, 1, 11)).toBe("graduated: ")
					t.expect(string.find(row.reason, "checkpaths", 1, true) ~= nil).toBe(true)
					local list: { string } = sources[g.id] or {}
					for _, src in list do
						local itemId = string.match(src, "^(%S+)") :: string
						t.expect(row.items[itemId]).toBe(true)
					end
				end
			end
		end
	)

	it("removes z-design/proofs-run-only-by-check-are-pinned from legacy-lessons.txt", function()
		local legacyPath = `{TOP}/z-nile/skills/legacy-lessons.txt`
		t.expect(fs.isFile(legacyPath)).toBe(true)
		local text = fs.readFile(legacyPath)
		t.expect(string.find(text, "z-design/proofs-run-only-by-check-are-pinned", 1, true) == nil).toBe(true)
	end)
end)
