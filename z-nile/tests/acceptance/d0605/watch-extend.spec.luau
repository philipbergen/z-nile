--!strict
-- d0605 AC2: watch-net's extend filters current and sources by fs.isFile against the watch-net worktree,
-- never writes or retains deleted files, reports only newly added live paths, refuses to write an empty
-- watch file, and keeps watch-check green.
-- c0524: watch-check is the Go `./zn watch-check` (z-nile/watch-check.luau is gone), run as the fixture's own ./zn.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local NEXT = "issue 1 fixture\nraft 1 fixture\n"
local SPEC = "--!strict\nreturn {}\n"
local FAIL_SUITE = '#!/usr/bin/env bash\necho "FAIL pickman/tests/unit/miss.spec.luau :: holds"\nexit 1\n'

local function write(dir: string, path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{dir}/{parent}`)
	end
	fs.writeFile(`{dir}/{path}`, text)
end

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

local function zn(f: trackerfix.Fixture, args: { string }): string
	local r = trackerfix.tr(f, f.main, args)
	if not r.ok then
		error(`zn {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function suiteRedOnMain(f: trackerfix.Fixture): { string }
	fixture.git(f.main, { "fetch", "-q", "origin", "main" })
	local r =
		fixture.exec(f.main, "git", { "grep", "-l", "-F", "slug: suite-red", "origin/main", "--", "*.md" })
	local out: { string } = {}
	for name in string.gmatch(r.stdout, "[^\n]+") do
		local front = string.match(fixture.git(f.main, { "show", name }), "^%-%-%-\n(.-)\n%-%-%-") or ""
		if
			has("\n" .. front .. "\n", "\ntype: defect\n")
			and has("\n" .. front .. "\n", "\nslug: suite-red\n")
		then
			table.insert(out, name)
		end
	end
	return out
end

local function watchMissDocsOnMain(f: trackerfix.Fixture): { string }
	fixture.git(f.main, { "fetch", "-q", "origin", "main" })
	local r = fixture.exec(f.main, "git", {
		"grep",
		"-l",
		"-F",
		"slug: watch-miss-pickman-tests-unit-miss-spec-luau",
		"origin/main",
		"--",
		"*.md",
	})
	local out: { string } = {}
	for name in string.gmatch(r.stdout, "[^\n]+") do
		table.insert(out, name)
	end
	if #out > 0 then
		return out
	end
	local c = fixture.exec(f.main, "git", {
		"grep",
		"-l",
		"-F",
		"slug: watch-map-miss",
		"origin/main",
		"--",
		"*.md",
	})
	for name in string.gmatch(c.stdout, "[^\n]+") do
		local front = string.match(fixture.git(f.main, { "show", name }), "^%-%-%-\n(.-)\n%-%-%-") or ""
		if
			has("\n" .. front .. "\n", "\ntype: chore\n")
			and has("\n" .. front .. "\n", "\ntributary: gate\n")
			and has("\n" .. front .. "\n", "\nslug: watch-map-miss\n")
		then
			table.insert(out, name)
		end
	end
	return out
end

-- Builds a fixture whose suite fails on pickman/tests/unit/miss.spec.luau, with .trackers/watch-passed
-- recorded right after the seed files and stub suite are committed and pushed to origin/main.
local function seedRedWorld(name: string, files: { [string]: string }): trackerfix.Fixture
	files[".trackers/next"] = NEXT
	files["pickman/src/Other.luau"] = "return {}\n"
	files["pickman/tests/unit/miss.spec.luau"] = SPEC
	local f = trackerfix.new(name, files)
	write(f.main, "z-nile/check.sh", FAIL_SUITE)
	process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-qm", "stub the suite" })
	write(f.main, ".trackers/watch-passed", fixture.git(f.main, { "rev-parse", "HEAD" }) .. "\n")
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-qm", "the suite passed here" })
	fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
	fixture.git(f.other, { "pull", "-q", "--ff-only", "origin", "main" })
	return f
end

return t.spec("d0605 watch-net extend filters missing paths", function(it)
	it(
		"appends and reports only newly added live sources when deleted and already-watched sources also changed",
		function()
			local f = seedRedWorld("d0605-watch-extend-mixed", {
				["pickman/src/Gone.luau"] = "-- deleted module\nlocal Gone = { tag = 'gone-unique-alpha-111' }\nreturn Gone\n",
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
			})
			-- Land a deletion of Gone.luau, an edit to already-watched Other.luau, and an addition of Live.luau
			-- from f.other so f.main's working tree still has Gone.luau on disk while origin/main does not.
			fixture.git(f.other, { "rm", "-q", "pickman/src/Gone.luau" })
			write(f.other, "pickman/src/Other.luau", "return { changed = true }\n")
			write(
				f.other,
				"pickman/src/Live.luau",
				"-- added module\nlocal Live = { id = 'live-different-beta-999', count = 42 }\nreturn Live\n"
			)
			fixture.git(f.other, { "add", "-A" })
			fixture.git(f.other, { "commit", "-qm", "delete Gone, edit Other, and add Live" })
			fixture.git(f.other, { "push", "-q", "origin", "HEAD:main" })
			t.expect(fs.isFile(`{f.main}/pickman/src/Gone.luau`)).toBe(true)

			local out = zn(f, { "watch-net" })
			t.assert(has(out, "watch-net: pushed main"), out)
			t.assert(
				has(
					out,
					"watch-net: pickman/tests/unit/miss.spec.luau now watches pickman/src/Live.luau from "
				),
				out
			)
			t.assert(not has(out, "pickman/src/Gone.luau"), out)
			t.assert(not has(out, "pickman/src/Other.luau"), out)

			fixture.git(f.other, { "pull", "-q", "--ff-only", "origin", "main" })
			local watchText = fs.readFile(`{f.other}/pickman/tests/unit/miss.watch.txt`)
			t.expect(watchText).toBe("pickman/src/Live.luau\npickman/src/Other.luau\n")

			local wc = fixture.exec(f.other, `{f.other}/zn`, { "watch-check" })
			t.assert(wc.ok, `watch-check failed after watch-net: {wc.stderr}{wc.stdout}`)

			local misses = watchMissDocsOnMain(f)
			t.expect(#misses).toBe(1)
			local doc = fixture.git(f.main, { "show", misses[1] })
			t.assert(has(doc, "pickman/src/Live.luau"), doc)
			t.assert(not has(doc, "pickman/src/Gone.luau"), doc)
			t.assert(not has(doc, "pickman/src/Other.luau"), doc)
		end
	)

	it(
		"prunes stale missing entries and opens suite-red without watch-miss when only already-watched or deleted sources changed",
		function()
			local f = seedRedWorld("d0605-watch-extend-prune", {
				["pickman/src/Gone.luau"] = "return {}\n",
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\npickman/src/Stale.luau\n",
			})
			fixture.git(f.other, { "rm", "-q", "pickman/src/Gone.luau" })
			write(f.other, "pickman/src/Other.luau", "return { changed = true }\n")
			fixture.git(f.other, { "add", "-A" })
			fixture.git(f.other, { "commit", "-qm", "delete Gone and edit already-watched Other" })
			fixture.git(f.other, { "push", "-q", "origin", "HEAD:main" })

			local out = zn(f, { "watch-net" })
			t.assert(has(out, "watch-net: pushed main"), out)
			t.assert(
				has(
					out,
					"watch-net: pickman/tests/unit/miss.spec.luau pruned missing entries from its watch file"
				),
				out
			)
			t.assert(not has(out, "now watches"), out)

			fixture.git(f.other, { "pull", "-q", "--ff-only", "origin", "main" })
			local watchText = fs.readFile(`{f.other}/pickman/tests/unit/miss.watch.txt`)
			t.expect(watchText).toBe("pickman/src/Other.luau\n")

			local wc = fixture.exec(f.other, `{f.other}/zn`, { "watch-check" })
			t.assert(wc.ok, `watch-check failed after prune: {wc.stderr}{wc.stdout}`)
			t.expect(#watchMissDocsOnMain(f)).toBe(0)
			t.expect(#suiteRedOnMain(f)).toBe(1)
		end
	)

	it(
		"still runs the suite after a deletion-only commit, leaves a clean watch file unchanged, and opens suite-red",
		function()
			local f = seedRedWorld("d0605-watch-extend-delonly", {
				["pickman/src/Gone.luau"] = "return {}\n",
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
			})
			fixture.git(f.other, { "rm", "-q", "pickman/src/Gone.luau" })
			fixture.git(f.other, { "commit", "-qm", "delete Gone only" })
			fixture.git(f.other, { "push", "-q", "origin", "HEAD:main" })

			local out = zn(f, { "watch-net" })
			t.assert(has(out, "watch-net: the suite failed; pushed defect suite-red"), out)
			t.assert(not has(out, "watch-net: nothing to do"), out)

			fixture.git(f.other, { "pull", "-q", "--ff-only", "origin", "main" })
			local watchText = fs.readFile(`{f.other}/pickman/tests/unit/miss.watch.txt`)
			t.expect(watchText).toBe("pickman/src/Other.luau\n")

			local wc = fixture.exec(f.other, `{f.other}/zn`, { "watch-check" })
			t.assert(wc.ok, `watch-check failed: {wc.stderr}{wc.stdout}`)
			t.expect(#watchMissDocsOnMain(f)).toBe(0)
			t.expect(#suiteRedOnMain(f)).toBe(1)
		end
	)

	it(
		"never writes an empty watch file when filtering drops every entry from current and sources",
		function()
			local f = seedRedWorld("d0605-watch-extend-empty", {
				["pickman/src/Gone.luau"] = "return {}\n",
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/StaleOnly.luau\n",
			})
			fixture.git(f.other, { "rm", "-q", "pickman/src/Gone.luau" })
			fixture.git(f.other, { "commit", "-qm", "delete Gone only" })
			fixture.git(f.other, { "push", "-q", "origin", "HEAD:main" })

			local out = zn(f, { "watch-net" })
			t.assert(has(out, "watch-net: the suite failed; pushed defect suite-red"), out)

			fixture.git(f.other, { "pull", "-q", "--ff-only", "origin", "main" })
			local watchText = fs.readFile(`{f.other}/pickman/tests/unit/miss.watch.txt`)
			t.expect(watchText).toBe("pickman/src/StaleOnly.luau\n")
			t.expect(#suiteRedOnMain(f)).toBe(1)
		end
	)
end)
