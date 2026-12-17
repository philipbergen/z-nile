--!strict
-- c0193 AC6: on the real tree, every while and repeat loop in the tooling (z-nile/, scripts/, pickman/scripts/, minus
-- specs, promoted specs, fixtures and vendored code) provably advances or is on the reviewed list, in file order, with
-- a reason; every entry names a file and a loop that are still there and a scanners case that exists.
local loops = require("@tests/lib/loops")
local scanners = require("@tests/lib/scanners")
local t = require("@tests/lib/t")

return t.spec("c0193 the tooling's loops", function(it)
	it(
		"covers the tooling's files and none of the specs, promoted specs, fixtures or vendored code",
		function()
			local files = loops.files()
			-- every root the lint covers contributes files (a rename of one file does not turn this red)
			for _, root in loops.ROOTS do
				local any = false
				for path in files do
					any = any or string.sub(path, 1, #root + 1) == root .. "/"
				end
				t.expect(`{root} {any}`).toBe(`{root} true`)
			end
			for path in files do
				t.expect(string.find(path, ".spec.luau", 1, true) == nil).toBe(true)
				t.expect(string.find(path, "/tests/acceptance/", 1, true) == nil).toBe(true)
				t.expect(string.find(path, "/.tracker/", 1, true) == nil).toBe(true)
				t.expect(string.find(path, "/.cache/", 1, true) == nil).toBe(true)
				t.expect(string.find(path, "/vendor/", 1, true) == nil).toBe(true)
			end
		end
	)

	it(
		"[zz-arch/scanning-loops-advance] has no loop that is neither proven nor listed, and no stale entry",
		function()
			local sweeps = scanners.files()
			local bad: { string } = {}
			local files = loops.files()
			for path, text in files do
				for _, p in loops.problems(path, text, loops.ALLOWED[path], sweeps) do
					table.insert(bad, p)
				end
			end
			for path in loops.ALLOWED do
				if not files[path] then
					table.insert(
						bad,
						`loops.ALLOWED lists {path}, which is not a covered file: remove its entries`
					)
				end
			end
			table.sort(bad)
			t.expect(table.concat(bad, "\n")).toBe("")
		end
	)

	it(
		"lists a scanners case only by a name that exists and whose module is the listed loop's own file",
		function()
			local sweeps = scanners.files()
			local bad: { string } = {}
			for path, list in loops.ALLOWED do
				for _, a in list do
					if type(a.sweep) == "string" and sweeps[a.sweep] ~= path then
						table.insert(
							bad,
							`{path}: "{a.loop}" names the case "{a.sweep}" (module {sweeps[a.sweep]})`
						)
					end
				end
			end
			table.sort(bad)
			t.expect(table.concat(bad, "\n")).toBe("")
		end
	)

	it(
		"has a case for every scanner file that a landed sibling brought (raftcheck, boundcmd), once it exists",
		function()
			-- raftcheck.luau (PR #125) and boundcmd.luau (c0191) read quoted, escaped text: the incident's own class
			-- c0524 override: both are Go now (z-nile/engine is deleted) and tested there, and so is the done-tree check
			-- (owner ruling on R0319 final-review-001 F6); the Luau file that reads git's quoted text since is the spec
			-- cache's readers
			local files = loops.files()
			local swept = scanners.files()
			for _, file in { "z-nile/tests/lib/speccache.luau" } do
				if files[file] then
					local found = false
					for _, f in swept do
						found = found or f == file
					end
					t.expect(`{file} swept {found}`).toBe(`{file} swept true`)
				end
			end
		end
	)

	it(
		"lists the loops of the c0193 incident's file once it exists (PR #125's raftcheck) and sweeps it",
		function()
			-- raftcheck.luau reads the RC lines of a raft's check.sh: the loop that spun on an unquoted backslash. Whichever
			-- of that PR and c0193 lands second adds its case to tests/lib/scanners.luau
			-- c0524 override: raftcheck is Go now (z-nile/engine is deleted), and so is the check.sh lint and the done-tree
			-- check that read a check.sh's lines in Luau (owner ruling on R0319 final-review-001 F6): no covered file reads
			-- them, so none is listed, and no case sweeps a reader that is gone
			local files = loops.files()
			t.expect(files["z-nile/tests/lib/donecheck.luau"] == nil).toBe(true)
			t.expect(loops.ALLOWED["z-nile/tests/lib/donecheck.luau"] == nil).toBe(true)
			local stale: { string } = {}
			for _, c in scanners.CASES do
				if c.name == "raftcheck.judge" or c.name == "donecheck.lintText" then
					table.insert(stale, c.name)
				end
			end
			t.expect(stale).toEqual({})
		end
	)
end)
