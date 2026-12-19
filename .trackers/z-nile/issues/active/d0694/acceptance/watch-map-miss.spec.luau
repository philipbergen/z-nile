--!strict
-- d0694 AC1: watch-net extends every failing spec whose watch file missed landed source files
-- and files exactly one type: chore ticket (cNNNN, slug: watch-map-miss, tributary: gate)
-- summarizing the commit SHA and every missed spec with its added live source files, with a
-- non-vacuous check.sh running "$ZN_ROOT/zn" watch-check.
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

local function seedWorld(
	name: string,
	files: { [string]: string },
	failingSpecs: { string }
): (trackerfix.Fixture, string)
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
	write(f.main, "pickman/src/PlantA.luau", "return { a = 1 }\n")
	write(f.main, "pickman/src/PlantB.luau", "return { b = 2 }\n")
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-qm", "land two new sources" })
	local head = fixture.git(f.main, { "rev-parse", "HEAD" })
	fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
	return f, head
end

return t.spec("d0694 AC1: watch-net files one watch-map-miss chore per run", function(it)
	it("multi-spec miss extends every watch file and files one gate chore summarizing all misses", function()
		local f, head = seedWorld("d0694-ac1-multi", {
			["pickman/tests/unit/miss-a.spec.luau"] = SPEC,
			["pickman/tests/unit/miss-a.watch.txt"] = "pickman/src/Other.luau\n",
			["pickman/tests/unit/miss-b.spec.luau"] = SPEC,
			["pickman/tests/unit/miss-b.watch.txt"] = "pickman/src/Other.luau\n",
		}, { "pickman/tests/unit/miss-a.spec.luau", "pickman/tests/unit/miss-b.spec.luau" })

		local out = zn(f, { "watch-net" })
		t.assert(has(out, "watch-net: pushed main"), out)
		t.assert(
			has(out, "miss-a.spec.luau now watches pickman/src/PlantA.luau pickman/src/PlantB.luau"),
			out
		)
		t.assert(
			has(out, "miss-b.spec.luau now watches pickman/src/PlantA.luau pickman/src/PlantB.luau"),
			out
		)

		-- Both watch files extended on origin/main
		local watchA = fixture.git(f.main, { "show", "origin/main:pickman/tests/unit/miss-a.watch.txt" })
		local watchB = fixture.git(f.main, { "show", "origin/main:pickman/tests/unit/miss-b.watch.txt" })
		t.assert(has(watchA, "pickman/src/PlantA.luau") and has(watchA, "pickman/src/PlantB.luau"), watchA)
		t.assert(has(watchB, "pickman/src/PlantA.luau") and has(watchB, "pickman/src/PlantB.luau"), watchB)

		-- No legacy per-spec watch-miss defects filed
		local legacy = fixture.exec(
			f.main,
			"git",
			{ "grep", "-l", "-F", "slug: watch-miss-", "origin/main", "--", "*.md" }
		)
		t.expect(legacy.stdout).toBe("")

		-- Exactly one watch-map-miss chore filed under cNNNN with tributary: gate
		local docs = docsWithSlug(f, "watch-map-miss")
		t.expect(#docs).toBe(1)
		local ref = docs[1]
		local id = string.match(ref, "/(c%d%d%d%d)/c%d%d%d%d%.md$")
		t.assert(id ~= nil, `expected chore ID path cNNNN, got {ref}`)

		local docText = fixture.git(f.main, { "show", ref })
		t.assert(has(docText, "type: chore\n"), docText)
		t.assert(has(docText, "slug: watch-map-miss\n"), docText)
		t.assert(has(docText, "tributary: gate\n"), docText)
		t.assert(has(docText, head), `chore missing commit {head}:\n{docText}`)
		t.assert(has(docText, "pickman/tests/unit/miss-a.spec.luau"), docText)
		t.assert(has(docText, "pickman/tests/unit/miss-b.spec.luau"), docText)
		t.assert(has(docText, "pickman/src/PlantA.luau"), docText)
		t.assert(has(docText, "pickman/src/PlantB.luau"), docText)
		t.assert(has(docText, "- `pickman/tests/unit/miss-a.spec.luau`"), docText)
		t.assert(has(docText, "- `pickman/tests/unit/miss-b.spec.luau`"), docText)

		-- Non-vacuous check.sh running "$ZN_ROOT/zn" watch-check
		local checkRef = (string.gsub(ref, "[^/]+%.md$", "check.sh"))
		local checkText = fixture.git(f.main, { "show", checkRef })
		t.assert(has(checkText, '"$ZN_ROOT/zn" watch-check'), checkText)
		t.assert(not has(checkText, '" true\n'), checkText)

		-- No suite-red defect opened for pure watch misses
		t.expect(#docsWithSlug(f, "suite-red")).toBe(0)
	end)

	it("single-spec miss also files a watch-map-miss chore rather than a watch-miss defect", function()
		local f, head = seedWorld("d0694-ac1-single", {
			["pickman/tests/unit/miss-one.spec.luau"] = SPEC,
			["pickman/tests/unit/miss-one.watch.txt"] = "pickman/src/Other.luau\n",
		}, { "pickman/tests/unit/miss-one.spec.luau" })

		local out = zn(f, { "watch-net" })
		t.assert(has(out, "watch-net: pushed main"), out)
		t.assert(has(out, "(watch-map-miss)"), out)

		local docs = docsWithSlug(f, "watch-map-miss")
		t.expect(#docs).toBe(1)
		local id = string.match(docs[1], "/(c%d%d%d%d)/")
		t.assert(id ~= nil, `expected chore cNNNN, got {docs[1]}`)
		local docText = fixture.git(f.main, { "show", docs[1] })
		t.assert(has(docText, "type: chore\n"), docText)
		t.assert(has(docText, "tributary: gate\n"), docText)
		t.assert(has(docText, head), docText)
		t.assert(has(docText, "pickman/tests/unit/miss-one.spec.luau"), docText)
	end)
end)
