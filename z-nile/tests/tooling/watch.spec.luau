--!strict
-- The watch map: parse and render, what counts as a source file, which specs a change selects, and how a
-- rename rewrites a list. Pure tables and strings.
local t = require("@tests/lib/t")
local watch = require("@znile/lib/watch")

return t.spec("the watch map", function(it)
	it("parses a sorted list and refuses a broken one", function()
		local paths, perr = watch.parse("a/b.luau\nz.luau\n")
		t.expect(perr).toBe(nil)
		t.expect(paths).toEqual({ "a/b.luau", "z.luau" })
		local empty, eerr = watch.parse("")
		t.expect(eerr).toBe(nil)
		t.expect(empty).toEqual({})
		t.expect(watch.render({ "z.luau", "a/b.luau", "a/b.luau" })).toBe("a/b.luau\nz.luau\n")
		local _, dup = watch.parse("a.luau\na.luau\n")
		t.expect(dup).toBe("line 2: a.luau is duplicated")
		local _, order = watch.parse("z.luau\na.luau\n")
		t.expect(order).toBe("line 2: a.luau is out of order")
		local _, abs = watch.parse("/etc/passwd\n")
		t.expect(string.find(abs :: string, "repository-relative", 1, true) ~= nil).toBe(true)
	end)

	it("leaves out tracker files, docs, skills, lessons, specs and watch files", function()
		t.expect(watch.sourceOf({
			"pickman/src/A.luau",
			".trackers/pickman/issues/f0001/f0001.md",
			"z-nile/skills/zz-test/SKILL.md",
			"z-nile/skills/zz-test/lessons/x.md",
			"README.md",
			"pickman/tests/unit/a.spec.luau",
			"pickman/tests/unit/a.watch.txt",
			"pickman/tests/lib/t.luau",
			"z-nile/tests/run.luau",
			"z-nile/check.sh",
			".trackers/watch-passed",
		})).toEqual({
			"pickman/src/A.luau",
			"pickman/tests/lib/t.luau",
			"z-nile/check.sh",
			"z-nile/tests/run.luau",
		})
	end)

	it("keeps a tooling spec on tooling paths and a game spec on game and library paths", function()
		local mixed = { "pickman/src/A.luau", "arcade/src/B.luau", "z-nile/lib/watch.luau", "zn" }
		t.expect(watch.forSuite("z-nile/tests/tooling/a.spec.luau", mixed)).toEqual({
			"z-nile/lib/watch.luau",
			"zn",
		})
		t.expect(watch.forSuite("pickman/tests/unit/a.spec.luau", mixed)).toEqual({
			"arcade/src/B.luau",
			"pickman/src/A.luau",
		})
	end)

	it("names a spec with no watch file and an empty watch file", function()
		local files: { [string]: string } = {
			["pickman/tests/unit/bare.spec.luau"] = "return {}\n",
			["pickman/tests/unit/empty.spec.luau"] = "return {}\n",
			["pickman/tests/unit/empty.watch.txt"] = "",
		}
		local dirs: { [string]: { string } } = {
			["pickman/tests"] = { "unit" },
			["pickman/tests/unit"] = { "bare.spec.luau", "empty.spec.luau", "empty.watch.txt" },
		}
		local reader: watch.Reader = {
			isDir = function(p: string): boolean
				return dirs[p] ~= nil
			end,
			isFile = function(p: string): boolean
				return files[p] ~= nil
			end,
			readDir = function(p: string): { string }
				return dirs[p] or {}
			end,
			readFile = function(p: string): string
				return files[p] or ""
			end,
		}
		local _, problems = watch.collect(reader, "pickman/")
		t.expect(problems).toEqual({
			"pickman/tests/unit/empty.watch.txt is empty",
			"pickman/tests/unit/bare.spec.luau has no watch file",
		})
	end)

	it("selects the spec that watches a path, the spec a change edits, and no other", function()
		local bindings = {
			{
				spec = "pickman/tests/acceptance/f0001/a.spec.luau",
				watch = "pickman/tests/acceptance/f0001/watch.txt",
				paths = { "pickman/src/A.luau" },
			},
			{
				spec = "pickman/tests/unit/b.spec.luau",
				watch = "pickman/tests/unit/b.watch.txt",
				paths = { "pickman/src/B.luau" },
			},
		}
		t.expect(watch.select(bindings, { "pickman/src/A.luau" }, nil)).toEqual({
			"pickman/tests/acceptance/f0001/a.spec.luau",
		})
		t.expect(watch.select(bindings, { "z-nile/skills/zz-test/SKILL.md" }, nil)).toEqual({})
		t.expect(watch.select(bindings, { ".trackers/pickman/x.md" }, nil)).toEqual({})
		t.expect(watch.select(bindings, { "pickman/tests/unit/c.spec.luau" }, nil)).toEqual({
			"pickman/tests/unit/c.spec.luau",
		})
		t.expect(watch.fileFor("pickman/tests/acceptance/f0001/a.spec.luau"))
			.toBe("pickman/tests/acceptance/f0001/watch.txt")
		t.expect(watch.fileFor("pickman/tests/unit/b.spec.luau")).toBe("pickman/tests/unit/b.watch.txt")
	end)

	it("a source commit that names two issues shares the raft's list; a start commit does not", function()
		local shared = {
			{ message = "start\n", files = {} },
			{
				message = "both\n\nIssue: f0001 +1/-0 1.0m\nIssue: f0002 +1/-0 1.0m\n",
				files = { "pickman/src/A.luau", "README.md" },
			},
		}
		local per, isShared = watch.assign(shared, { "f0001", "f0002" })
		t.expect(isShared).toBe(true)
		t.expect(per.f0001).toEqual({ "pickman/src/A.luau" })
		t.expect(per.f0002).toEqual({ "pickman/src/A.luau" })
		local split = {
			{
				message = "tracker: start R0001\n",
				files = { ".trackers/pickman/rafts/active/R0001/R0001.md" },
			},
			{ message = "maze\n\nIssue: f0001 +1/-0 1.0m\n", files = { "pickman/src/A.luau" } },
		}
		local own, mixed = watch.assign(split, { "f0001", "f0002" })
		t.expect(mixed).toBe(false)
		t.expect(own.f0001).toEqual({ "pickman/src/A.luau" })
		t.expect(own.f0002).toEqual({})
	end)

	it("rewrites a renamed path and drops a deleted one", function()
		local nextp = watch.rewrite(
			{ "pickman/src/A.luau", "pickman/src/B.luau" },
			{ ["pickman/src/A.luau"] = "pickman/src/C.luau" },
			{ ["pickman/src/B.luau"] = true }
		)
		t.expect(nextp).toEqual({ "pickman/src/C.luau" })
		t.expect(watch.missing({ "pickman/src/C.luau", "gone.luau" }, function(p: string)
			return p == "pickman/src/C.luau"
		end)).toEqual({ "gone.luau" })
	end)

	it("reads a failing spec path out of a suite log", function()
		t.expect(watch.failingSpecs("ok\nFAIL pickman/tests/unit/a.spec.luau :: holds\n")).toEqual({
			"pickman/tests/unit/a.spec.luau",
		})
	end)
end)
