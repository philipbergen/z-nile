--!strict
-- d0694 AC3: regression guard — pruning-only, deletion-only, and slow-tier failures keep filing
-- type: defect (dNNNN) with suite-red / slow-tier-red and never file a watch-map-miss chore.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local NEXT = "issue 1 fixture\nraft 1 fixture\n"
local SPEC = "--!strict\nreturn {}\n"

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
	return r.stdout
end

local function docsWithSlug(f: trackerfix.Fixture, slug: string): { string }
	fixture.git(f.main, { "fetch", "-q", "origin", "main" })
	local r = fixture.exec(f.main, "git", { "grep", "-l", "-F", `slug: {slug}`, "origin/main", "--", "*.md" })
	local out: { string } = {}
	for name in string.gmatch(r.stdout, "[^\n]+") do
		local front = string.match(fixture.git(f.main, { "show", name }), "^%-%-%-\n(.-)\n%-%-%-") or ""
		local lines: { [string]: boolean } = {}
		for line in string.gmatch(front, "[^\n]+") do
			lines[line] = true
		end
		if lines[`slug: {slug}`] then
			table.insert(out, name)
		end
	end
	return out
end

return t.spec("d0694 AC3: defect kinds stay defects without watch-map-miss", function(it)
	it("pruning-only run files suite-red defect and no watch-map-miss chore", function()
		local f = trackerfix.new("d0694-ac3-prune", {
			[".trackers/next"] = NEXT,
			["pickman/src/Other.luau"] = "return {}\n",
			["pickman/tests/unit/miss.spec.luau"] = SPEC,
			["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\npickman/src/Stale.luau\n",
		})
		write(
			f.main,
			"z-nile/check.sh",
			'#!/usr/bin/env bash\necho "FAIL pickman/tests/unit/miss.spec.luau :: holds"\nexit 1\n'
		)
		process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "stub" })
		write(f.main, ".trackers/watch-passed", fixture.git(f.main, { "rev-parse", "HEAD" }) .. "\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "passed" })
		write(f.main, "pickman/src/Other.luau", "return { changed = true }\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "touch Other" })
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })

		local out = zn(f, { "watch-net" })
		t.assert(has(out, "pruned missing entries from its watch file"), out)
		t.expect(#docsWithSlug(f, "watch-map-miss")).toBe(0)
		local reds = docsWithSlug(f, "suite-red")
		t.expect(#reds).toBe(1)
		t.assert(string.match(reds[1], "/d%d%d%d%d/") ~= nil, reds[1])
		t.assert(has(fixture.git(f.main, { "show", reds[1] }), "type: defect\n"), reds[1])
	end)

	it("slow-tier failure still files slow-tier-red defect", function()
		local f = trackerfix.new("d0694-ac3-slow", {
			[".trackers/next"] = NEXT,
			["pickman/src/Other.luau"] = "return {}\n",
		})
		write(
			f.main,
			"z-nile/check.sh",
			'#!/usr/bin/env bash\n[ "$1" = --slow ] && { echo "FAIL pickman/tests/unit/slow.spec.luau :: holds"; exit 1; }\nexit 0\n'
		)
		process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "stub" })
		write(f.main, ".trackers/watch-passed", fixture.git(f.main, { "rev-parse", "HEAD" }) .. "\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "passed" })
		write(f.main, "pickman/src/More.luau", "return {}\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "land source" })
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })

		local out = zn(f, { "watch-net" })
		t.assert(has(out, "the slow tier failed; pushed a defect"), out)
		local slows = docsWithSlug(f, "slow-tier-red")
		t.expect(#slows).toBe(1)
		t.assert(string.match(slows[1], "/d%d%d%d%d/") ~= nil, slows[1])
		t.assert(has(fixture.git(f.main, { "show", slows[1] }), "type: defect\n"), slows[1])
		t.expect(#docsWithSlug(f, "watch-map-miss")).toBe(0)
	end)
end)
