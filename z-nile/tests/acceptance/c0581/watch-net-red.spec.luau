--!strict
-- c0581 AC8 (R19, the owner's round-2 Q5): while the gate skips z-nile's suite, watch-net is where a landed change
-- shows red. When its full run is red and a failing spec's watch file already covers what landed (so no watch file is
-- extended for it), the net writes one defect, slug `suite-red`, naming the commit and every failing spec, commits and
-- pushes it; a second red run while it is open writes nothing. Open means a document whose own frontmatter has
-- `type: defect` and the slug, outside done/ and retired/, and not closed: a ticket that quotes the line is not one.
-- A FAIL line that names no spec file writes none (the netfix stub world, d0383's specs). Each world is a throwaway
-- tracker fixture whose z-nile/check.sh is a stub.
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

local function commit(f: trackerfix.Fixture, msg: string)
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-qm", msg })
end

-- a world whose suite fails with `fails` lines, the last pass recorded before one more source landed
local function world(
	name: string,
	files: { [string]: string },
	fails: { string }
): (trackerfix.Fixture, string)
	files[".trackers/next"] = NEXT
	local f = trackerfix.new(name, files)
	local lines = {}
	for _, spec in fails do
		table.insert(lines, `echo "FAIL {spec} :: holds"`)
	end
	write(f.main, "z-nile/check.sh", "#!/usr/bin/env bash\n" .. table.concat(lines, "\n") .. "\nexit 1\n")
	process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
	commit(f, "stub the suite")
	write(f.main, ".trackers/watch-passed", fixture.git(f.main, { "rev-parse", "HEAD" }) .. "\n")
	commit(f, "the suite passed here")
	write(f.main, "pickman/src/Plant.luau", "return {}\n")
	commit(f, "land a source")
	fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
	return f, fixture.git(f.main, { "rev-parse", "HEAD" })
end

-- the defects on origin/main whose own frontmatter carries the suite-red slug and `type: defect`, as `origin/main:<path>`
-- names; a document that only quotes the line (a design, a review) is not one
local SLUG_LINE = "slug: " .. "suite-red"
local function suiteRed(f: trackerfix.Fixture): { string }
	fixture.git(f.main, { "fetch", "-q", "origin", "main" })
	local r = fixture.exec(f.main, "git", { "grep", "-l", "-F", SLUG_LINE, "origin/main", "--", "*.md" })
	local out: { string } = {}
	for name in string.gmatch(r.stdout, "[^\n]+") do
		local front = string.match(fixture.git(f.main, { "show", name }), "^%-%-%-\n(.-)\n%-%-%-") or ""
		local lines: { [string]: boolean } = {}
		for line in string.gmatch(front, "[^\n]+") do
			lines[line] = true
		end
		if lines[SLUG_LINE] and lines["type: defect"] then
			table.insert(out, name)
		end
	end
	return out
end

local COVERS = "pickman/src/Other.luau\npickman/src/Plant.luau\n"

return t.spec("c0581: watch-net files one suite-red defect for a red the map already covers", function(it)
	it(
		"AC8: a red full run whose spec the map covers files one suite-red defect, and a second run files none",
		function()
			local f, head = world("c0581-red-covered", {
				["pickman/src/Other.luau"] = "return {}\n",
				["pickman/tests/unit/held.spec.luau"] = SPEC,
				["pickman/tests/unit/held.watch.txt"] = COVERS,
			}, { "pickman/tests/unit/held.spec.luau" })
			local first = zn(f, { "watch-net" })
			t.assert(has(first, "pushed defect suite-red"), first)
			local docs = suiteRed(f)
			t.expect(#docs).toBe(1)
			local text = fixture.git(f.main, { "show", docs[1] })
			t.assert(has(text, head), `the defect does not name {head}:\n{text}`)
			t.assert(has(text, "pickman/tests/unit/held.spec.luau"), text)
			t.expect(fixture.git(f.main, { "show", "origin/main:pickman/tests/unit/held.watch.txt" }) .. "\n")
				.toBe(COVERS)
			local second = zn(f, { "watch-net" })
			t.assert(has(second, "suite-red is already open"), second)
			t.expect(#suiteRed(f)).toBe(1)
		end
	)

	it("AC8: in a run that also extends a watch file, suite-red still names every failing spec", function()
		local f = world("c0581-red-mixed", {
			["pickman/src/Other.luau"] = "return {}\n",
			["pickman/tests/unit/held.spec.luau"] = SPEC,
			["pickman/tests/unit/held.watch.txt"] = COVERS,
			["pickman/tests/unit/miss.spec.luau"] = SPEC,
			["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
		}, { "pickman/tests/unit/miss.spec.luau", "pickman/tests/unit/held.spec.luau" })
		local out = zn(f, { "watch-net" })
		t.assert(has(out, "pushed main"), out)
		local docs = suiteRed(f)
		t.expect(#docs).toBe(1)
		local text = fixture.git(f.main, { "show", docs[1] })
		t.assert(has(text, "pickman/tests/unit/held.spec.luau"), text)
		t.assert(has(text, "pickman/tests/unit/miss.spec.luau"), text)
		local watched = fixture.git(f.main, { "show", "origin/main:pickman/tests/unit/miss.watch.txt" })
		t.assert(has(watched, "pickman/src/Plant.luau"), watched)
	end)

	it(
		"AC8: an open ticket that only quotes the slug line does not count as an open suite-red defect",
		function()
			local QUOTE = ".trackers/z-nile/issues/c0900/c0900.md"
			local f = world("c0581-red-quoted", {
				["pickman/src/Other.luau"] = "return {}\n",
				["pickman/tests/unit/held.spec.luau"] = SPEC,
				["pickman/tests/unit/held.watch.txt"] = COVERS,
				[QUOTE] = "---\nid: c0900\ntype: chore\ntitle: Quotes the defect\nslug: quotes-the-defect\nraft: \n"
					.. "depends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-10\nstatus: prepared-amber-otter-lynx\n---\n\n"
					.. "# c0900\n\nThe net writes a defect whose frontmatter has this line:\n\n"
					.. SLUG_LINE
					.. "\n",
			}, { "pickman/tests/unit/held.spec.luau" })
			local first = zn(f, { "watch-net" })
			t.assert(has(first, "pushed defect suite-red"), first)
			t.expect(#suiteRed(f)).toBe(1)
			local second = zn(f, { "watch-net" })
			t.assert(has(second, "suite-red is already open"), second)
			t.expect(#suiteRed(f)).toBe(1)
		end
	)

	it("AC8: a red run whose FAIL lines name no spec file writes no defect", function()
		local f = world(
			"c0581-red-none",
			{ ["pickman/src/Other.luau"] = "return {}\n" },
			{ "none.spec.luau" }
		)
		local out = zn(f, { "watch-net" })
		t.assert(has(out, "nothing to do"), out)
		t.expect(#suiteRed(f)).toBe(0)
	end)
end)
