--!strict
-- d0694 AC2: watch-map-miss deduplicates strictly against an open type: chore with slug: watch-map-miss
-- (outside done/ and retired/, not closed as won't do), logs instead of filing, and does not trigger suite-red.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local NEXT = "issue 10 fixture\nraft 1 fixture\n"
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

local function docsWithSlugAndType(f: trackerfix.Fixture, slug: string, typ: string): { string }
	fixture.git(f.main, { "fetch", "-q", "origin", "main" })
	local r = fixture.exec(f.main, "git", { "grep", "-l", "-F", `slug: {slug}`, "origin/main", "--", "*.md" })
	local out: { string } = {}
	for name in string.gmatch(r.stdout, "[^\n]+") do
		local front = string.match(fixture.git(f.main, { "show", name }), "^%-%-%-\n(.-)\n%-%-%-") or ""
		local lines: { [string]: boolean } = {}
		for line in string.gmatch(front, "[^\n]+") do
			lines[line] = true
		end
		if lines[`slug: {slug}`] and lines[`type: {typ}`] then
			table.insert(out, name)
		end
	end
	return out
end

local function openChoresNamed(f: trackerfix.Fixture, slug: string): { string }
	local out: { string } = {}
	for _, ref in docsWithSlugAndType(f, slug, "chore") do
		local text = fixture.git(f.main, { "show", ref })
		if
			not has(ref, "/done/")
			and not has(ref, "/retired/")
			and not string.find(text, "\nstatus: closed", 1, true)
		then
			table.insert(out, ref)
		end
	end
	return out
end

local function seedWorld(
	name: string,
	files: { [string]: string },
	failingSpecs: { string }
): trackerfix.Fixture
	files[".trackers/next"] = NEXT
	files["pickman/src/Other.luau"] = "return {}\n"
	local f = trackerfix.new(name, files)
	local failLines = {}
	for _, spec in failingSpecs do
		table.insert(failLines, `echo "FAIL {spec} :: holds"`)
	end
	write(f.main, "z-nile/check.sh", "#!/usr/bin/env bash\n" .. table.concat(failLines, "\n") .. "\nexit 1\n")
	process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-qm", "stub the suite" })
	write(f.main, ".trackers/watch-passed", fixture.git(f.main, { "rev-parse", "HEAD" }) .. "\n")
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-qm", "the suite passed here" })
	write(f.main, "pickman/src/Plant.luau", "return {}\n")
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-qm", "land a source" })
	fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
	return f
end

local function choreDoc(id: string, typ: string, slug: string, status: string, body: string?): string
	return "---\n"
		.. `id: {id}\n`
		.. `type: {typ}\n`
		.. "title: Existing item\n"
		.. `slug: {slug}\n`
		.. "raft: \ndepends_on: []\ntributary: gate\nemergent: false\ndesign: draft\ncreated: 2026-12-19\n"
		.. `status: {status}\n`
		.. "---\n\n"
		.. `# {id}: Existing item\n`
		.. (body or "")
end

return t.spec("d0694 AC2: watch-map-miss deduplication rules", function(it)
	it("logs instead of filing a second chore or suite-red when watch-map-miss is already open", function()
		local f = seedWorld("d0694-ac2-open", {
			["pickman/tests/unit/miss.spec.luau"] = SPEC,
			["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
			[".trackers/z-nile/issues/c0005/c0005.md"] = choreDoc(
				"c0005",
				"chore",
				"watch-map-miss",
				"backlog"
			),
		}, { "pickman/tests/unit/miss.spec.luau" })

		local out = zn(f, { "watch-net" })
		t.assert(has(out, "watch-net: chore watch-map-miss is already open"), out)
		t.assert(has(out, "watch-net: pushed main"), out)
		t.assert(not has(out, "captured "), out)

		local watch = fixture.git(f.main, { "show", "origin/main:pickman/tests/unit/miss.watch.txt" })
		t.assert(has(watch, "pickman/src/Plant.luau"), watch)
		t.expect(#openChoresNamed(f, "watch-map-miss")).toBe(1)
		t.expect(#docsWithSlugAndType(f, "suite-red", "defect")).toBe(0)
	end)

	it(
		"files a new watch-map-miss chore when existing matches are done, retired, closed, defect-typed, or body-quoted",
		function()
			local f = seedWorld("d0694-ac2-nonblocking", {
				["pickman/tests/unit/miss.spec.luau"] = SPEC,
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
				[".trackers/z-nile/issues/done/c0001/c0001.md"] = choreDoc(
					"c0001",
					"chore",
					"watch-map-miss",
					"done"
				),
				[".trackers/z-nile/issues/retired/c0002/c0002.md"] = choreDoc(
					"c0002",
					"chore",
					"watch-map-miss",
					"done"
				),
				[".trackers/z-nile/issues/c0003/c0003.md"] = choreDoc(
					"c0003",
					"chore",
					"watch-map-miss",
					"closed-a-b-c"
				),
				[".trackers/z-nile/issues/d0004/d0004.md"] = choreDoc(
					"d0004",
					"defect",
					"watch-map-miss",
					"backlog"
				),
				[".trackers/z-nile/issues/c0005/c0005.md"] = choreDoc(
					"c0005",
					"chore",
					"other-slug",
					"backlog",
					"\nslug: watch-map-miss\n"
				),
			}, { "pickman/tests/unit/miss.spec.luau" })

			local out = zn(f, { "watch-net" })
			t.assert(has(out, "(watch-map-miss-2)"), out)
			t.assert(not has(out, "is already open"), out)
			t.expect(#openChoresNamed(f, "watch-map-miss-2")).toBe(1)
		end
	)

	it("mixed run with a missed spec and a covered spec files both watch-map-miss and suite-red", function()
		local f = seedWorld("d0694-ac2-mixed", {
			["pickman/tests/unit/miss.spec.luau"] = SPEC,
			["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
			["pickman/tests/unit/held.spec.luau"] = SPEC,
			["pickman/tests/unit/held.watch.txt"] = "pickman/src/Other.luau\npickman/src/Plant.luau\n",
		}, { "pickman/tests/unit/miss.spec.luau", "pickman/tests/unit/held.spec.luau" })

		local out = zn(f, { "watch-net" })
		t.assert(has(out, "watch-net: pushed main"), out)
		local chores = openChoresNamed(f, "watch-map-miss")
		t.expect(#chores).toBe(1)
		local choreText = fixture.git(f.main, { "show", chores[1] })
		t.assert(has(choreText, "pickman/tests/unit/miss.spec.luau"), choreText)
		t.assert(not has(choreText, "pickman/tests/unit/held.spec.luau"), choreText)

		local reds = docsWithSlugAndType(f, "suite-red", "defect")
		t.expect(#reds).toBe(1)
		local redText = fixture.git(f.main, { "show", reds[1] })
		t.assert(has(redText, "pickman/tests/unit/miss.spec.luau"), redText)
		t.assert(has(redText, "pickman/tests/unit/held.spec.luau"), redText)
	end)

	it("a done legacy watch-miss-* defect does not suppress watch-map-miss or trigger suite-red", function()
		local f = seedWorld("d0694-ac2-legacy-done", {
			["pickman/tests/unit/miss.spec.luau"] = SPEC,
			["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
			[".trackers/z-nile/issues/done/d0009/d0009.md"] = choreDoc(
				"d0009",
				"defect",
				"watch-miss-pickman-tests-unit-miss-spec-luau",
				"done"
			),
		}, { "pickman/tests/unit/miss.spec.luau" })

		local out = zn(f, { "watch-net" })
		t.assert(has(out, "(watch-map-miss)"), out)
		t.expect(#openChoresNamed(f, "watch-map-miss")).toBe(1)
		t.expect(#docsWithSlugAndType(f, "suite-red", "defect")).toBe(0)
	end)
end)
