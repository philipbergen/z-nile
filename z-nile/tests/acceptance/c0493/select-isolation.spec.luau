--!strict
-- c0493 AC4: lune run z-nile/affected always selects spec-isolation.spec.luau whenever any non-sequestered
-- *.spec.luau file is added or modified (across any project), omits it for sequestered specs and non-spec files,
-- deduplicates when spec-isolation itself changes, updates specs scope accordingly, and zz-test/SKILL.md restates
-- all three updated rules (replacing stale wording).
-- c0524 override: the selector and `specs scope` are the Go zn's (`./zn affected`, `./zn specs scope`); the Luau
-- z-nile/affected.luau, z-nile/specs.luau and z-nile/lib/select.luau are deleted.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixture lives under .cache/c0493-select.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local SPEC = "--!strict\nreturn {}\n"
local NEXT = "issue 1 fixture\nraft 1 fixture\n"
local ISO_HOME_REL = "tests/" .. "acceptance/" .. renamed.id("c0049") .. "/spec-isolation.spec.luau"
local ISO_REPO_REL = `z-nile/{ISO_HOME_REL}`
local ISO_WATCH_REL = "z-nile/tests/" .. "acceptance/" .. renamed.id("c0049") .. "/watch.txt"

local f: trackerfix.Fixture

local function write(dir: string, rel: string, text: string)
	local parent = string.match(rel, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{dir}/{parent}`)
	end
	fs.writeFile(`{dir}/{rel}`, text)
end

local function affected(args: { string }): { string }
	local argv = { "affected" }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = fixture.exec(f.main, `{f.main}/zn`, argv)
	if not r.ok then
		error(`zn affected {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	local out: { string } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

local function scope(): string
	local r = fixture.exec(f.main, `{f.main}/zn`, { "specs", "scope" })
	if not r.ok then
		error(`zn specs scope failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

return t.spec("c0493 affected selects spec-isolation on non-sequestered spec changes", function(it)
	it("sets up a fixture with pickman and z-nile specs including spec-isolation", function()
		f = trackerfix.new("c0493-select", {
			["z-nile/next"] = NEXT,
			["pickman/src/A.luau"] = "return { v = 1 }\n",
			["pickman/tests/unit/a.spec.luau"] = SPEC,
			["pickman/tests/unit/a.watch.txt"] = "pickman/src/A.luau\n",
			["z-nile/tests/tooling/z.spec.luau"] = SPEC,
			-- c0524 override: a surviving z-nile/lib file (select.luau is deleted)
			["z-nile/tests/tooling/z.watch.txt"] = "z-nile/lib/fence.sh\n",
			[ISO_REPO_REL] = SPEC,
			[ISO_WATCH_REL] = "z-nile/tests/lib/cachepaths.luau\n",
			["z-nile/tests/lib/cachepaths.luau"] = "--!strict\nreturn {}\n",
			["z-nile/tests/lib/fence.luau"] = fs.readFile(`{TOP}/z-nile/tests/lib/fence.luau`),
			["z-nile/tests/lib/schedule.luau"] = fs.readFile(`{TOP}/z-nile/tests/lib/schedule.luau`),
			["z-nile/tests/lib/slow.luau"] = fs.readFile(`{TOP}/z-nile/tests/lib/slow.luau`),
			[".trackers/pickman/issues/f0010/acceptance/seq.spec.luau"] = SPEC,
			[".trackers/z-nile/issues/c0010/acceptance/seq.spec.luau"] = SPEC,
		})
	end)

	it(
		"AC4: selects spec-isolation for modified or added specs in any project and respects --project",
		function()
			-- Modified pickman spec -> selects both pickman spec and z-nile spec-isolation
			t.expect(affected({ "pickman/tests/unit/a.spec.luau" })).toEqual({
				"pickman/tests/unit/a.spec.luau",
				ISO_REPO_REL,
			})
			t.expect(affected({ "--project", "z-nile", "pickman/tests/unit/a.spec.luau" })).toEqual({
				ISO_HOME_REL,
			})
			t.expect(affected({ "--project", "pickman", "pickman/tests/unit/a.spec.luau" })).toEqual({
				"tests/unit/a.spec.luau",
			})

			-- Newly added pickman spec (not yet in watches) -> selects both
			local added = "pickman/tests/unit/new.spec.luau"
			write(f.main, added, SPEC)
			write(f.main, "pickman/tests/unit/new.watch.txt", "pickman/src/A.luau\n")
			t.expect(affected({ added })).toEqual({ added, ISO_REPO_REL })
			t.expect(affected({ "--project", "z-nile", added })).toEqual({ ISO_HOME_REL })
			fs.removeFile(`{f.main}/{added}`)
			fs.removeFile(`{f.main}/pickman/tests/unit/new.watch.txt`)

			-- Modified z-nile spec -> selects both; spec-isolation itself -> printed once (no duplicate)
			t.expect(affected({ "z-nile/tests/tooling/z.spec.luau" })).toEqual({
				ISO_REPO_REL,
				"z-nile/tests/tooling/z.spec.luau",
			})
			t.expect(affected({ ISO_REPO_REL })).toEqual({ ISO_REPO_REL })
		end
	)

	it(
		"AC4: does not select spec-isolation for sequestered specs or non-spec changes, and updates scope",
		function()
			-- Sequestered specs under project roots select nothing (d0297 preserved)
			t.expect(affected({ ".trackers/pickman/issues/f0010/acceptance/seq.spec.luau" })).toEqual({})
			t.expect(affected({ ".trackers/z-nile/issues/c0010/acceptance/seq.spec.luau" })).toEqual({})
			t.expect(
				affected({ "--project", "z-nile", ".trackers/pickman/issues/f0010/acceptance/seq.spec.luau" })
			)
				.toEqual({})

			-- Non-spec source change selects only watching spec, NOT spec-isolation
			t.expect(affected({ "pickman/src/A.luau" })).toEqual({ "pickman/tests/unit/a.spec.luau" })

			-- specs scope: source-only pickman change -> "pickman"; pickman spec edit -> "ALL"
			write(f.main, "pickman/src/A.luau", "return { v = 2 }\n")
			t.expect(scope()).toBe("pickman")
			write(f.main, "pickman/tests/unit/a.spec.luau", "--!strict\nreturn { edited = true }\n")
			t.expect(scope()).toBe("ALL")
			fixture.git(f.main, { "checkout", "--", "." })
		end
	)

	it(
		"AC4: zz-test/SKILL.md restates the updated affected, promotion, and SHARED_BY_DESIGN rules and drops stale text",
		function()
			local skill = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			-- All three updated rule clauses present
			t.expect(
				string.find(
					skill,
					`(plus \`{ISO_REPO_REL}\` whenever any non-sequestered \`*.spec.luau\` is added or modified)`,
					1,
					true
				) ~= nil
			).toBe(true)
			t.expect(
				string.find(
					skill,
					`runs its \`tests/meta\`, \`{ISO_REPO_REL}\` (also run by \`./zn promote-check\`), and the promoted specs`,
					1,
					true
				) ~= nil
			).toBe(true)
			t.expect(
				string.find(
					skill,
					"runtime folders derived from `cachepaths.ALLOWED` plus `cachepaths.EXTERNAL_DIRS` (`sim`, `tests-run`, `zn`) are exempt",
					1,
					true
				) ~= nil
			).toBe(true)
			-- Stale clauses gone
			t.expect(string.find(skill, "and `sim` is exempt", 1, true) == nil).toBe(true)
			t.expect(string.find(skill, "runs its `tests/meta` and the promoted specs", 1, true) == nil)
				.toBe(true)
		end
	)

	it("cleans up", function()
		fs.removeDir(f.base)
	end)
end)
