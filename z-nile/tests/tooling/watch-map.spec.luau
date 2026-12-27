--!strict
-- Capture, upkeep and the net, each driven through ./zn in a throwaway fixture.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local NEXT = "issue 1 fixture\nraft 1 fixture\n"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "RC1: fixture" true\nfinish\n'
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

local function zn(f: trackerfix.Fixture, args: { string }, env: { [string]: string }?)
	local r = trackerfix.tr(f, f.main, args, env)
	if not r.ok then
		error(`zn {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

-- the documents on origin/main whose own frontmatter is a suite-red defect, as `origin/main:<path>`
local function suiteRedOnMain(f: trackerfix.Fixture, expectedSlug: string?): { string }
	local slug = expectedSlug or "suite-red"
	fixture.git(f.main, { "fetch", "-q", "origin", "main" })
	local r = process.exec(
		"git",
		{ "grep", "-l", "-F", `slug: {slug}`, "origin/main", "--", "*.md" },
		{ cwd = f.main }
	)
	local out: { string } = {}
	for name in string.gmatch(r.stdout, "[^\n]+") do
		local front = string.match(fixture.git(f.main, { "show", name }), "^%-%-%-\n(.-)\n%-%-%-") or ""
		if
			has("\n" .. front .. "\n", "\ntype: defect\n")
			and has("\n" .. front .. "\n", `\nslug: {slug}\n`)
		then
			table.insert(out, name)
		end
	end
	return out
end

-- a world whose suite fails on miss.spec.luau, the last pass recorded before Plant.luau landed
local function redWorld(name: string, files: { [string]: string }): trackerfix.Fixture
	files[".trackers/next"] = NEXT
	files["pickman/src/Other.luau"] = "return {}\n"
	files["pickman/tests/unit/miss.spec.luau"] = SPEC
	local f = trackerfix.new(name, files)
	write(
		f.main,
		"z-nile/check.sh",
		'#!/usr/bin/env bash\necho "FAIL pickman/tests/unit/miss.spec.luau :: holds"\nexit 1\n'
	)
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

-- c0581 (final-review-001 F2): a stub suite that, the first time it runs, lands another capture on main from the
-- fixture's second clone (its counter moves to 50), so the net's first push is rejected and the rebase onto the new main
-- conflicts on .trackers/next
local function movingMainSuite(f: trackerfix.Fixture)
	write(
		f.main,
		"z-nile/check.sh",
		"#!/usr/bin/env bash\nO='"
			.. f.other
			.. "'\nM='"
			.. f.base
			.. "/moved'\n"
			.. 'if [ ! -e "$M" ]; then\n'
			.. '  : > "$M"\n'
			.. '  ( cd "$O" && git pull -q --rebase origin main \\\n'
			.. "    && printf 'issue 50 fixture\\nraft 1 fixture\\n' > .trackers/next \\\n"
			.. "    && git -c user.name=c0581 -c user.email=c0581@example.invalid commit -qam 'another capture' \\\n"
			.. "    && git push -q origin HEAD:main ) || exit 3\n"
			.. "fi\n"
			.. 'echo "FAIL pickman/tests/unit/miss.spec.luau :: holds"\nexit 1\n'
	)
	process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-qm", "a suite that moves main" })
	fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
end

return t.spec("the watch map is captured, rewritten and repaired", function(it)
	it("done writes a watch.txt of exactly the source files that issue changed", function()
		local f = trackerfix.new("watchmap-done", { [".trackers/next"] = NEXT })
		fixture.git(f.main, { "remote", "remove", "origin" })
		write(
			f.main,
			"z-nile/check.sh",
			'#!/usr/bin/env bash\necho "args: $*" >> "$GATE_LOG"\nexit "${GATE_EXIT:-0}"\n'
		)
		process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "stub gate" })
		local issue =
			string.match(zn(f, { "new", "issue", "f", "alpha", "--project", "pickman" }), "(f%d%d%d%d)")
		t.expect(issue ~= nil).toBe(true)
		local id = issue :: string
		local raft = string.match(
			zn(f, { "new", "raft", "feature", "demo", id, "--single", "--project", "pickman" }),
			"(R%d%d%d%d)"
		) :: string
		local root = ".trackers/pickman"
		for _, doc in { `{root}/issues/{id}/{id}.md`, `{root}/rafts/{raft}/{raft}.md` } do
			local text = string.gsub(fs.readFile(`{f.main}/{doc}`), "design: draft", "design: ready")
			fs.writeFile(`{f.main}/{doc}`, text)
		end
		write(f.main, `{root}/issues/{id}/acceptance/alpha.spec.luau`, SPEC)
		write(f.main, `{root}/issues/{id}/check.sh`, CHECK)
		write(f.main, `{root}/rafts/{raft}/check.sh`, CHECK)
		seal.prep(f.main)
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "prep" })
		zn(f, { "start", raft })
		write(f.main, "pickman/src/shared/Logic/Maze/init.luau", "return {}\n")
		zn(f, { "commit", "-m", "maze", "--issue", id, "--time", "1" })
		write(f.main, `{root}/rafts/active/{raft}/review-001.md`, "# Review 001\n\nVerdict: approve\n")
		zn(f, { "commit", "-m", "review", "--time", "1" })
		zn(f, { "finish", id })
		seal.trace(f.main, raft)
		zn(f, { "done", raft }, { PICKMAN_DONE_GATE = "1", GATE_LOG = `{f.base}/gate.log`, GATE_EXIT = "0" })
		local watch = fs.readFile(`{f.main}/pickman/tests/acceptance/{id}/watch.txt`)
		t.expect(watch).toBe("pickman/src/shared/Logic/Maze/init.luau\n")
	end)

	it("a rename rewrites the watch file in the same commit", function()
		local f = trackerfix.new("watchmap-rename", {
			[".trackers/next"] = NEXT,
			["pickman/src/Old.luau"] = "return {}\n",
			["pickman/tests/unit/old.spec.luau"] = SPEC,
			["pickman/tests/unit/old.watch.txt"] = "pickman/src/Old.luau\n",
		})
		fixture.git(f.main, { "remote", "remove", "origin" })
		local issue = string.match(
			zn(f, { "new", "issue", "f", "move", "--project", "pickman" }),
			"(f%d%d%d%d)"
		) :: string
		local raft = string.match(
			zn(f, { "new", "raft", "feature", "move", issue, "--single", "--project", "pickman" }),
			"(R%d%d%d%d)"
		) :: string
		local root = ".trackers/pickman"
		for _, doc in { `{root}/issues/{issue}/{issue}.md`, `{root}/rafts/{raft}/{raft}.md` } do
			fs.writeFile(
				`{f.main}/{doc}`,
				(string.gsub(fs.readFile(`{f.main}/{doc}`), "design: draft", "design: ready"))
			)
		end
		write(f.main, `{root}/issues/{issue}/check.sh`, CHECK)
		write(f.main, `{root}/rafts/{raft}/check.sh`, CHECK)
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "prep" })
		zn(f, { "start", raft })
		fixture.git(f.main, { "mv", "pickman/src/Old.luau", "pickman/src/New.luau" })
		zn(f, { "commit", "-m", "rename", "--issue", issue, "--time", "1" })
		local shown = fixture.git(f.main, { "show", "HEAD:pickman/tests/unit/old.watch.txt" })
		t.expect(shown).toBe("pickman/src/New.luau")
		local names = fixture.git(f.main, { "show", "--name-only", "--pretty=format:", "HEAD" })
		t.expect(has(names, "pickman/tests/unit/old.watch.txt")).toBe(true)
		t.expect(has(names, "New.luau")).toBe(true)
	end)

	-- c0581 R19 (E11): the second run's map covers what landed, so its red is the change's, not the map's: one suite-red
	it("watch-net extends the watch file onto main, and a second run files one suite-red defect", function()
		local f = trackerfix.new("watchmap-net", {
			[".trackers/next"] = NEXT,
			["pickman/src/Other.luau"] = "return {}\n",
			["pickman/tests/unit/miss.spec.luau"] = SPEC,
			["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
		})
		write(
			f.main,
			"z-nile/check.sh",
			'#!/usr/bin/env bash\necho "FAIL pickman/tests/unit/miss.spec.luau :: holds"\nexit 1\n'
		)
		process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "stub the suite" })
		local marked = fixture.git(f.main, { "rev-parse", "HEAD" })
		write(f.main, ".trackers/watch-passed", marked .. "\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "the suite passed here" })
		write(f.main, "pickman/src/Plant.luau", "return {}\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "plant a source the map misses" })
		write(f.main, "pickman/src/Second.luau", "return {}\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "a second source since the last pass" })
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
		local first = zn(f, { "watch-net" })
		t.expect(has(first, "pushed main")).toBe(true)
		fixture.git(f.main, { "fetch", "-q", "origin", "main" })
		local onMain = fixture.git(f.main, { "show", "origin/main:pickman/tests/unit/miss.watch.txt" })
		t.expect(onMain).toBe("pickman/src/Other.luau\npickman/src/Plant.luau\npickman/src/Second.luau")
		local listed =
			fixture.git(f.main, { "grep", "-l", "pickman/tests/unit/miss.spec.luau", "origin/main" })
		t.expect(has(listed, ".md")).toBe(true)
		local second = zn(f, { "watch-net" })
		t.expect(has(second, "watch-net: the suite failed; pushed defect suite-red")).toBe(true)
		t.expect(#suiteRedOnMain(f)).toBe(1)
	end)

	it(
		"an open ticket that is not a defect, whose own frontmatter slug is the red slug, does not stop the suite-red defect",
		function()
			local f = redWorld("watchmap-red-chore", {
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\npickman/src/Plant.luau\n",
				[".trackers/z-nile/issues/c0900/c0900.md"] = "---\nid: c0900\ntype: chore\ntitle: Same slug\n"
					.. "slug: suite-red\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-10\n"
					.. "status: backlog\n---\n\n# c0900\n",
			})
			local out = zn(f, { "watch-net" })
			t.assert(has(out, "(suite-red-2)"), out)
			t.assert(has(out, "pushed defect suite-red"), out)
			t.expect(#suiteRedOnMain(f, "suite-red-2")).toBe(1)
		end
	)

	it(
		"an open defect of another slug that quotes the red slug line does not stop the suite-red defect",
		function()
			local f = redWorld("watchmap-red-quote", {
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\npickman/src/Plant.luau\n",
				[".trackers/z-nile/issues/d0901/d0901.md"] = "---\nid: d0901\ntype: defect\ntitle: Quotes the line\n"
					.. "slug: quotes-the-line\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-10\n"
					.. "status: backlog\n---\n\n# d0901\n\nThe net's defect has this line:\n\nslug: suite-red\n",
			})
			local out = zn(f, { "watch-net" })
			t.assert(has(out, "pushed defect suite-red"), out)
			t.expect(#suiteRedOnMain(f)).toBe(1)
		end
	)

	it(
		"a red spec whose watch file is extended while a legacy watch-miss defect sits in done/ files watch-map-miss without suite-red",
		function()
			local f = redWorld("watchmap-red-done", {
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
				[".trackers/z-nile/issues/done/d0400/d0400.md"] = "---\nid: d0400\ntype: defect\n"
					.. "title: Watch map missed pickman/tests/unit/miss.spec.luau\n"
					.. "slug: watch-miss-pickman-tests-unit-miss-spec-luau\nraft: \ndepends_on: []\nemergent: false\n"
					.. "design: draft\ncreated: 2026-12-01\nstatus: done\n---\n\n# d0400\n",
			})
			local out = zn(f, { "watch-net" })
			t.assert(has(out, "pushed main"), out)
			t.assert(has(out, "(watch-map-miss)"), out)
			t.expect(#suiteRedOnMain(f)).toBe(0)
			fixture.git(f.main, { "fetch", "-q", "origin", "main" })
			local listed = fixture.git(f.main, {
				"grep",
				"-l",
				"slug: watch-map-miss",
				"origin/main",
				"--",
				"*.md",
			})
			t.assert(has(listed, "/c0401/"), listed)
			local names = fixture.git(f.main, { "show", "--name-only", "--pretty=format:", "origin/main" })
			t.assert(has(names, "pickman/tests/unit/miss.watch.txt"), names)
			t.assert(has(names, "c0401.md"), names)
		end
	)

	-- c0581 R19 (final-review-001 F5): "covered" also when no landed source reaches the spec (a landed file of
	-- another project only); F3: the defect names the command as the net ran it
	it("a red spec no landed source reaches gets suite-red, which names the command the net ran", function()
		local f = redWorld("watchmap-red-unreached", {
			["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
		})
		fixture.git(f.main, { "pull", "-q", "--rebase", "origin", "main" })
		write(f.main, "z-nile/lib/Elsewhere.luau", "return {}\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "land a tooling source only" })
		-- the last pass moves past Plant.luau, so only the tooling source has landed since
		write(f.main, ".trackers/watch-passed", fixture.git(f.main, { "rev-parse", "HEAD~1" }) .. "\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "the suite passed before the tooling source" })
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
		local out = zn(f, { "watch-net" })
		t.assert(has(out, "watch-net: the suite failed; pushed defect suite-red"), out)
		t.assert(not has(out, "now watches"), out)
		local docs = suiteRedOnMain(f)
		t.expect(#docs).toBe(1)
		local doc = fixture.git(f.main, { "show", docs[1] })
		t.assert(has(doc, "AC1: ZN_LUAU_SPECS=run z-nile/check.sh --full passes."), doc)
		t.assert(has(doc, "`ZN_LUAU_SPECS=run z-nile/check.sh --full`."), doc)
		t.assert(
			has(
				doc,
				"The net ran it with ZN_LUAU_SPECS=run: without it the gate reports z-nile's unchanged suite specs SKIP while they are suspended"
			),
			doc
		)
		local id = string.match(docs[1], "/(d%d%d%d%d)/") :: string
		local check = fixture.git(f.main, { "show", (string.gsub(docs[1], "[^/]+%.md$", "check.sh")) })
		t.assert(
			has(check, 'check "AC1: ZN_LUAU_SPECS=run z-nile/check.sh --full passes" true'),
			`{id}\n{check}`
		)
	end)

	-- c0581 (final-review-001 F2): a push that did not land leaves the first pass's commit as HEAD; the second pass
	-- starts from the newest main, so it neither finds its own unpushed defect nor judges its own extension
	it(
		"a covered red whose push loses to another landing ends with one suite-red on main, from the moved counter",
		function()
			local f = redWorld("watchmap-red-moved", {
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\npickman/src/Plant.luau\n",
			})
			movingMainSuite(f)
			local out = zn(f, { "watch-net" })
			t.assert(has(out, "watch-net: the suite failed; pushed defect suite-red"), out)
			t.assert(not has(out, "already open"), out)
			local docs = suiteRedOnMain(f)
			t.expect(#docs).toBe(1)
			t.assert(string.find(docs[1], "/d0050/", 1, true) ~= nil, docs[1])
		end
	)

	it(
		"a pure watch miss whose push loses to another landing ends extended on main, with no suite-red",
		function()
			local f = redWorld("watchmap-miss-moved", {
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
			})
			movingMainSuite(f)
			local out = zn(f, { "watch-net" })
			t.assert(has(out, "watch-net: pushed main"), out)
			fixture.git(f.main, { "fetch", "-q", "origin", "main" })
			local onMain = fixture.git(f.main, { "show", "origin/main:pickman/tests/unit/miss.watch.txt" })
			t.assert(has(onMain, "pickman/src/Plant.luau"), onMain)
			local listed = fixture.git(f.main, {
				"grep",
				"-l",
				"slug: watch-map-miss",
				"origin/main",
				"--",
				"*.md",
			})
			t.assert(has(listed, "/c0050/"), listed)
			t.expect(#suiteRedOnMain(f)).toBe(0)
		end
	)

	it(
		"a red whose push is rejected and whose fetch then fails stops the net without a second pass",
		function()
			local f = redWorld("watchmap-red-nofetch", {
				["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\npickman/src/Plant.luau\n",
			})
			movingMainSuite(f)
			-- after the suite moves main, the fixture's pushes still reach origin and its fetches cannot
			local suite = fs.readFile(`{f.main}/z-nile/check.sh`)
			local cut = 'git config remote.origin.pushurl "$(git config remote.origin.url)"\n'
				.. 'git config remote.origin.url "$O/no-such-origin.git"\n'
			write(f.main, "z-nile/check.sh", (string.gsub(suite, "\nfi\n", "\nfi\n" .. cut, 1)))
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-qm", "the suite also cuts fetches" })
			fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
			local r = trackerfix.tr(f, f.main, { "watch-net" })
			local shown = `code {r.code}\n{r.stdout}\n{r.stderr}`
			t.assert(not r.ok, shown)
			t.assert(has(r.stderr, "watch-net: could not fetch main after the push was rejected"), shown)
			t.assert(not has(r.stderr, "push rejected twice"), shown)
		end
	)

	it("a green fast suite runs the slow tier, and a slow failure opens one defect", function()
		local f = trackerfix.new("watchmap-slow", { [".trackers/next"] = NEXT })
		write(
			f.main,
			"z-nile/check.sh",
			'#!/usr/bin/env bash\ncase " $* " in\n*" --slow "*) echo "FAIL pickman/tests/unit/miss.spec.luau :: holds"; exit 1 ;;\nesac\nexit 0\n'
		)
		process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "stub the suite" })
		local marked = fixture.git(f.main, { "rev-parse", "HEAD" })
		write(f.main, ".trackers/watch-passed", marked .. "\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "the suite passed here" })
		write(f.main, "pickman/src/More.luau", "return {}\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "a source since the last pass" })
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
		local ran = zn(f, { "watch-net" })
		t.expect(has(ran, "watch-net: slow tier")).toBe(true)
		t.expect(has(ran, "pushed a defect")).toBe(true)
		local listed = process.exec(
			"git",
			{ "grep", "-l", "slug: slow-tier-red", "origin/main", "--", "*.md" },
			{ cwd = f.main }
		)
		t.expect(listed.ok).toBe(true)
		local slowDoc = fixture.git(f.main, { "show", string.match(listed.stdout, "^[^\n]+") :: string })
		t.assert(has(slowDoc, "AC1: ZN_LUAU_SPECS=run z-nile/check.sh --slow passes."), slowDoc)
		t.assert(has(slowDoc, "`ZN_LUAU_SPECS=run z-nile/check.sh --slow`."), slowDoc)
		t.assert(has(slowDoc, "The net ran it with ZN_LUAU_SPECS=run"), slowDoc)
		fixture.git(f.main, { "pull", "-q", "--rebase", "origin", "main" })
		write(f.main, "pickman/src/Second.luau", "return {}\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "another source" })
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
		local again = zn(f, { "watch-net" })
		t.expect(has(again, "already open")).toBe(true)
		local still = process.exec(
			"git",
			{ "grep", "-l", "slug: slow-tier-red", "origin/main", "--", "*.md" },
			{ cwd = f.main }
		)
		t.expect(still.ok).toBe(true)
		local n = 0
		for _ in string.gmatch(still.stdout, "[^\n]+") do
			n += 1
		end
		t.expect(n).toBe(1)
	end)

	-- c0581 R14: the runner's children inherit ZN_LUAU_SPECS=run (R12), so a net started inside a spec run has it already;
	-- this case starts the net with it empty, so only the net's own override can make it run
	it(
		"watch-net's full and slow runs start with ZN_LUAU_SPECS=run when the net is started without it, and with ZN_PROOF_CACHE=off and ZN_STATIC_CACHE=off when it is started with both on",
		function()
			local f = trackerfix.new("watchmap-net-env", { [".trackers/next"] = NEXT })
			local hold = `{f.base}/env-hold`
			fs.writeDir(hold)
			write(
				f.main,
				"z-nile/check.sh",
				"#!/usr/bin/env bash\nH='"
					.. hold
					.. '\'\nm=${1#--}\nprintf \'%s\\n\' "ZN_LUAU_SPECS=${ZN_LUAU_SPECS-unset}" > "$H/env-$m"\n'
					-- R0310 final-review-001 F6: the net's full and slow runs are uncached whatever it was started with
					.. 'printf \'%s\\n\' "ZN_PROOF_CACHE=${ZN_PROOF_CACHE-unset} ZN_STATIC_CACHE=${ZN_STATIC_CACHE-unset}" > "$H/cache-$m"\nexit 0\n'
			)
			process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-qm", "stub the suite" })
			local marked = fixture.git(f.main, { "rev-parse", "HEAD" })
			write(f.main, ".trackers/watch-passed", marked .. "\n")
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-qm", "the suite passed here" })
			write(f.main, "pickman/src/More.luau", "return {}\n")
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-qm", "a source since the last pass" })
			fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
			local ran = zn(
				f,
				{ "watch-net" },
				{ ZN_LUAU_SPECS = "", ZN_PROOF_CACHE = "on", ZN_STATIC_CACHE = "on" }
			)
			t.assert(has(ran, "slow tier passed"), ran)
			t.expect(fs.readFile(`{hold}/env-full`)).toBe("ZN_LUAU_SPECS=run\n")
			t.expect(fs.readFile(`{hold}/env-slow`)).toBe("ZN_LUAU_SPECS=run\n")
			t.expect(fs.readFile(`{hold}/cache-full`)).toBe("ZN_PROOF_CACHE=off ZN_STATIC_CACHE=off\n")
			t.expect(fs.readFile(`{hold}/cache-slow`)).toBe("ZN_PROOF_CACHE=off ZN_STATIC_CACHE=off\n")
		end
	)

	it("a green slow tier records no defect", function()
		local f = trackerfix.new("watchmap-slow-green", { [".trackers/next"] = NEXT })
		write(f.main, "z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n")
		process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "stub the suite" })
		local marked = fixture.git(f.main, { "rev-parse", "HEAD" })
		write(f.main, ".trackers/watch-passed", marked .. "\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "the suite passed here" })
		write(f.main, "pickman/src/More.luau", "return {}\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "a source since the last pass" })
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
		local ran = zn(f, { "watch-net" })
		t.expect(has(ran, "slow tier passed")).toBe(true)
		local listed = process.exec(
			"git",
			{ "grep", "-l", "slug: slow-tier-red", "origin/main", "--", "*.md" },
			{ cwd = f.main }
		)
		t.expect(listed.ok).toBe(false)
	end)

	it("done writes a sidecar for a unit spec, and a later edit of its source selects it", function()
		local f = trackerfix.new("watchmap-unit", { [".trackers/next"] = NEXT })
		fixture.git(f.main, { "remote", "remove", "origin" })
		write(
			f.main,
			"z-nile/check.sh",
			'#!/usr/bin/env bash\necho "args: $*" >> "$GATE_LOG"\nexit "${GATE_EXIT:-0}"\n'
		)
		process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "stub gate" })
		local issue =
			string.match(zn(f, { "new", "issue", "f", "unit", "--project", "pickman" }), "(f%d%d%d%d)")
		local id = issue :: string
		local raft = string.match(
			zn(f, { "new", "raft", "feature", "unit", id, "--single", "--project", "pickman" }),
			"(R%d%d%d%d)"
		) :: string
		local root = ".trackers/pickman"
		for _, doc in { `{root}/issues/{id}/{id}.md`, `{root}/rafts/{raft}/{raft}.md` } do
			fs.writeFile(
				`{f.main}/{doc}`,
				(string.gsub(fs.readFile(`{f.main}/{doc}`), "design: draft", "design: ready"))
			)
		end
		write(f.main, `{root}/issues/{id}/acceptance/alpha.spec.luau`, SPEC)
		write(f.main, `{root}/issues/{id}/check.sh`, CHECK)
		write(f.main, `{root}/rafts/{raft}/check.sh`, CHECK)
		seal.prep(f.main)
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "prep" })
		zn(f, { "start", raft })
		write(f.main, "pickman/src/shared/Logic/Maze/init.luau", "return {}\n")
		write(f.main, "pickman/tests/unit/added.spec.luau", SPEC)
		zn(f, { "commit", "-m", "maze", "--issue", id, "--time", "1" })
		write(f.main, `{root}/rafts/active/{raft}/review-001.md`, "# Review 001\n\nVerdict: approve\n")
		zn(f, { "commit", "-m", "review", "--time", "1" })
		zn(f, { "finish", id })
		seal.trace(f.main, raft)
		zn(f, { "done", raft }, { PICKMAN_DONE_GATE = "1", GATE_LOG = `{f.base}/gate.log`, GATE_EXIT = "0" })
		local watch = fs.readFile(`{f.main}/pickman/tests/unit/added.watch.txt`)
		t.expect(has(watch, "pickman/src/shared/Logic/Maze/init.luau")).toBe(true)
		local selected = fixture.exec(
			f.main,
			`{f.main}/zn`,
			{ "affected", "--", "pickman/src/shared/Logic/Maze/init.luau" }
		)
		if not selected.ok then
			error(`affected failed ({selected.code}): {selected.stderr}{selected.stdout}`, 0)
		end
		t.expect(has(selected.stdout, "pickman/tests/unit/added.spec.luau")).toBe(true)
	end)

	it("watch-check names a spec with no watch file and an empty one", function()
		local f = trackerfix.new("watchmap-check", { [".trackers/next"] = NEXT })
		write(f.main, "pickman/tests/unit/bare.spec.luau", SPEC)
		local missing = fixture.exec(f.main, `{f.main}/zn`, { "watch-check" })
		t.expect(missing.ok).toBe(false)
		t.expect(has(missing.stderr, "pickman/tests/unit/bare.spec.luau has no watch file")).toBe(true)
		write(f.main, "pickman/tests/unit/bare.watch.txt", "")
		local empty = fixture.exec(f.main, `{f.main}/zn`, { "watch-check" })
		t.expect(empty.ok).toBe(false)
		t.expect(has(empty.stderr, "pickman/tests/unit/bare.watch.txt is empty")).toBe(true)
	end)

	it("a landing starts the net, and the repair is on main", function()
		local f = trackerfix.new("watchmap-land", {
			[".trackers/next"] = NEXT,
			["pickman/src/Other.luau"] = "return {}\n",
			["pickman/tests/unit/miss.spec.luau"] = SPEC,
			["pickman/tests/unit/miss.watch.txt"] = "pickman/src/Other.luau\n",
		})
		write(
			f.main,
			"z-nile/check.sh",
			'#!/usr/bin/env bash\necho "FAIL pickman/tests/unit/miss.spec.luau :: holds"\nexit 1\n'
		)
		process.exec("chmod", { "+x", `{f.main}/z-nile/check.sh` })
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "stub the suite" })
		local marked = fixture.git(f.main, { "rev-parse", "HEAD" })
		write(f.main, ".trackers/watch-passed", marked .. "\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "the suite passed here" })
		write(f.main, "pickman/src/Plant.luau", "return {}\n")
		fixture.git(f.main, { "add", "-A" })
		fixture.git(f.main, { "commit", "-qm", "plant a source the map misses" })
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })
		local printed = zn(f, { "worktree", "capture-net" })
		local wt = printed
		for line in string.gmatch(printed, "[^\n]+") do
			wt = line
		end
		fixture.git(wt, { "config", "user.name", "watchmap-land" })
		fixture.git(wt, { "config", "user.email", "watchmap-land@example.invalid" })
		local made = trackerfix.tr(f, wt, {
			"new",
			"issue",
			"c",
			"landed",
			"--desc",
			"First line.",
			"--project",
			"pickman",
		})
		if not made.ok then
			error(`new failed ({made.code}): {made.stderr}{made.stdout}`, 0)
		end
		local id = string.match(made.stdout, "(c%d%d%d%d)") :: string
		local doc = `{wt}/.trackers/pickman/issues/{id}/{id}.md`
		fs.writeFile(doc, fs.readFile(doc) .. "\nMore about landed.\n")
		fixture.git(wt, { "add", ".trackers/pickman" })
		fixture.git(wt, { "commit", "-qm", "capture the issue" })
		local landed = trackerfix.tr(f, wt, { "land" }, {
			PICKMAN_LAND_GATE = "true",
			PICKMAN_WATCH_NET = "on",
		})
		if not landed.ok then
			error(`land failed ({landed.code}): {landed.stderr}{landed.stdout}`, 0)
		end
		-- the kick prints the log's absolute path, in the main checkout's .cache/watch-net/ (the raft worktree is deleted soon after)
		local logPath = string.match(landed.stdout, "watch%-net: started, log at (%S+%.log)")
		t.expect(logPath ~= nil).toBe(true)
		t.expect(string.sub(logPath :: string, 1, #`{fixture.physical(f.main)}/.cache/watch-net/`))
			.toBe(`{fixture.physical(f.main)}/.cache/watch-net/`)
		local onMain = ""
		for _ = 1, 40 do
			process.exec("sleep", { "1" })
			fixture.git(f.main, { "fetch", "-q", "origin", "main" })
			local show = process.exec(
				"git",
				{ "show", "origin/main:pickman/tests/unit/miss.watch.txt" },
				{ cwd = f.main }
			)
			if show.ok and string.find(show.stdout, "pickman/src/Plant.luau", 1, true) then
				onMain = show.stdout
				break
			end
		end
		if onMain == "" then
			local log = ""
			if fs.isFile(logPath :: string) then
				log = fs.readFile(logPath :: string)
			end
			error(`the landing's net did not repair main\n{log}`, 0)
		end
		t.expect(has(onMain, "pickman/src/Plant.luau")).toBe(true)
	end)
end)
