--!strict
-- c0489 behavioral acceptance specs (AC1, AC2, AC3, AC8).
-- Requires only @tests/lib/* and @lune/* (c0460); verifies through CLI invocations, git tree hashes, and disk layout.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local EXPECTED_PROJECTS = { "pickman", "z-nile", "arcade", "portal", "snake", "invaders", "asteroids" }
local EXPECTED_CODE_HOMES = { "pickman", "arcade", "portal", "snake", "invaders", "asteroids" }
local EXPECTED_DESIGN_HOMES = { "pickman", "portal", "snake", "invaders", "asteroids" }

local function trim(s: string): string
	return (string.gsub(s, "^%s*(.-)%s*$", "%1"))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function gitOut(cwd: string, args: { string }): (boolean, string)
	local r = process.exec("git", args, { cwd = cwd })
	return r.ok, trim(r.stdout)
end

local function zn(cwd: string, args: { string }): process.ExecResult
	local full: { string } = { "zn" }
	for _, a in args do
		table.insert(full, a)
	end
	return process.exec("bash", full, { cwd = cwd })
end

return t.spec("unified .trackers/ layout, treehash invariance, and lazy cutover", function(it)
	it(
		"AC1: real repository uses .trackers/<project>/ roots, retired <project>/.tracker, and home docs",
		function()
			local raw = fs.readFile(`{TOP}/z-nile/projects.toml`)
			local doc = serde.decode("toml", raw) :: { [string]: any }
			local list = doc.project :: { { name: string, root: string } }
			local byName: { [string]: string } = {}
			for _, p in list do
				byName[p.name] = p.root
				t.expect(p.root).toBe(`.trackers/{p.name}`)
			end
			for _, name in EXPECTED_PROJECTS do
				t.expect(byName[name]).toBe(`.trackers/{name}`)
			end
			local retired = doc.retired :: { string }
			t.expect(table.find(retired, "tracker") ~= nil).toBe(true)
			for _, name in EXPECTED_PROJECTS do
				t.expect(table.find(retired, `{name}/.tracker`) ~= nil).toBe(true)
				local ok, ls = gitOut(TOP, { "ls-files", "--", `{name}/.tracker` })
				t.expect(ok).toBe(true)
				t.expect(ls).toBe("")
			end
			-- Compaction map moved to .trackers/compaction.txt
			t.expect(fs.isFile(`{TOP}/.trackers/compaction.txt`)).toBe(true)
			t.expect(fs.isFile(`{TOP}/z-nile/compaction.txt`)).toBe(false)
			-- Docs live in project homes and .trackers/<project>/.luaurc exists for every code home (F1)
			for _, home in EXPECTED_CODE_HOMES do
				t.expect(fs.isFile(`{TOP}/{home}/architecture.md`)).toBe(true)
				t.expect(fs.isFile(`{TOP}/{home}/.tracker/architecture.md`)).toBe(false)
				t.expect(fs.isFile(`{TOP}/.trackers/{home}/.luaurc`)).toBe(true)
			end
			for _, home in EXPECTED_DESIGN_HOMES do
				t.expect(fs.isFile(`{TOP}/{home}/game-design.md`)).toBe(true)
				t.expect(fs.isFile(`{TOP}/{home}/.tracker/game-design.md`)).toBe(false)
			end
			-- .gitignore and deploy.yml updated for .trackers/
			local gitignore = fs.readFile(`{TOP}/.gitignore`)
			t.expect(has(gitignore, "/.trackers/*/rafts/active/*/prompt.md")).toBe(true)
			local deploy = fs.readFile(`{TOP}/.github/workflows/deploy.yml`)
			t.expect(has(deploy, ".trackers/pickman/**")).toBe(true)
			t.expect(has(deploy, ".trackers/next")).toBe(true)
			-- Audit clean of old-root and misplaced-spec
			local aud = zn(TOP, { "audit" })
			t.expect(aud.ok).toBe(true)
			t.expect(has(aud.stdout, "old-root")).toBe(false)
			t.expect(has(aud.stdout, "misplaced-spec")).toBe(false)
		end
	)

	it(
		"AC2: git rev-parse REV:<project> is invariant to tracker writes and scoped done skips sibling tracker moves",
		function()
			local gateCount = `{TOP}/z-nile/.cache/c0489-treehash-rev/gate-count`
			local gateMode = `{TOP}/z-nile/.cache/c0489-treehash-rev/gate-mode`
			local stubGate = table.concat({
				"#!/usr/bin/env bash",
				"set -euo pipefail",
				`echo 1 >> '{gateCount}'`,
				`mode="$(cat '{gateMode}' 2>/dev/null || echo none)"`,
				'if [[ "$mode" == "sibling-tracker" && "$(wc -l < \'' .. gateCount .. "')\" -eq 1 ]]; then",
				'  other="${GATE_OTHER:?}"',
				'  mkdir -p "$other/.trackers/pickman/issues/c9901"',
				'  printf "%s\\n" "---" "id: c9901" "type: chore" "title: sibling note" "slug: sibling-note" "raft:" "depends_on: []" "emergent: false" "design: draft" "created: 2026-12-01" "status: open" "---" "" "# c9901" > "$other/.trackers/pickman/issues/c9901/c9901.md"',
				'  git -C "$other" add -A && git -C "$other" commit -q -m "tracker: sibling pickman note" && git -C "$other" push -q origin main',
				"fi",
				'if [[ "$mode" == "compaction" && "$(wc -l < \'' .. gateCount .. "')\" -eq 1 ]]; then",
				'  other="${GATE_OTHER:?}"',
				'  echo "c9001 -> c0001" >> "$other/.trackers/compaction.txt"',
				'  git -C "$other" add -A && git -C "$other" commit -q -m "tracker: compaction map" && git -C "$other" push -q origin main',
				"fi",
				"exit 0",
			}, "\n") .. "\n"
			local f = trackerfix.new("c0489-treehash-rev", {
				["z-nile/projects.toml"] = 'retired = ["tracker", "pickman/.tracker", "z-nile/.tracker", "snake/.tracker"]\n\n'
					.. '[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
					.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n\n'
					.. '[[project]]\nname = "snake"\nroot = ".trackers/snake"\n',
				[".trackers/next"] = "issue 10 seed\nraft 10 seed\n",
				[".trackers/compaction.txt"] = "# map\n",
				[".trackers/pickman/issues/done/.gitkeep"] = "",
				[".trackers/pickman/rafts/done/.gitkeep"] = "",
				[".trackers/z-nile/issues/done/.gitkeep"] = "",
				[".trackers/z-nile/rafts/done/.gitkeep"] = "",
				[".trackers/snake/issues/done/.gitkeep"] = "",
				[".trackers/snake/rafts/done/.gitkeep"] = "",
				["pickman/architecture.md"] = "# Pickman Architecture\n",
				["pickman/game-design.md"] = "# Pickman Design\n",
				["pickman/src/A.luau"] = "--!strict\nreturn 1\n",
				["snake/architecture.md"] = "# Snake Architecture\n",
				["snake/src/S.luau"] = "--!strict\nreturn 1\n",
				["z-nile/check.sh"] = stubGate,
			})
			local ok1, pickBefore = gitOut(f.main, { "rev-parse", "origin/main:pickman" })
			local ok2, znBefore = gitOut(f.main, { "rev-parse", "origin/main:z-nile" })
			t.expect(ok1 and ok2).toBe(true)
			-- Tracker writes under .trackers/ must leave REV:pickman and REV:z-nile unchanged
			local cap = trackerfix.tr(
				f,
				f.main,
				{ "new", "issue", "c", "pure-tracker-write", "--project", "pickman" }
			)
			t.expect(cap.ok).toBe(true)
			local ok3, pickAfter = gitOut(f.main, { "rev-parse", "origin/main:pickman" })
			local ok4, znAfter = gitOut(f.main, { "rev-parse", "origin/main:z-nile" })
			t.expect(ok3 and ok4).toBe(true)
			t.expect(pickAfter).toBe(pickBefore)
			t.expect(znAfter).toBe(znBefore)
			-- Editing pickman/architecture.md or pickman/game-design.md MUST change REV:pickman
			trackerfix.elsewhere(
				f,
				{ ["pickman/architecture.md"] = "# Pickman Architecture v2\n" },
				"arch change"
			)
			local ok5, pickArch = gitOut(f.main, { "rev-parse", "origin/main:pickman" })
			t.expect(ok5).toBe(true)
			t.expect(pickArch ~= pickBefore).toBe(true)
			trackerfix.elsewhere(f, { ["pickman/game-design.md"] = "# Pickman Design v2\n" }, "design change")
			local ok6, pickDesign = gitOut(f.main, { "rev-parse", "origin/main:pickman" })
			t.expect(ok6).toBe(true)
			t.expect(pickDesign ~= pickArch).toBe(true)
			-- F3: verify snake's scoped done skips re-gating on sibling pickman tracker advance and re-gates on .trackers/compaction.txt
			local other = `{f.base}/other`
			fixture.git(f.base, { "clone", "-q", f.origin, other })
			local checkPass = "#!/usr/bin/env bash\nexit 0\n"
			local function landSnake(raftId: string, issueId: string, mode: string): number
				if fs.isFile(gateCount) then
					fs.removeFile(gateCount)
				end
				fs.writeFile(gateMode, mode)
				trackerfix.elsewhere(f, {
					[`.trackers/snake/rafts/{raftId}/{raftId}.md`] = `---\nid: {raftId}\ntype: chore\ntitle: t\nslug: t\nsingle: true\nissues: [{issueId}]\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-one-two-three\n---\n\n## Order & dependencies\n1. {issueId}\n`,
					[`.trackers/snake/rafts/{raftId}/check.sh`] = checkPass,
					[`.trackers/snake/issues/{issueId}/{issueId}.md`] = `---\nid: {issueId}\ntype: chore\ntitle: t\nslug: t\nraft: {raftId}\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\ncreated: 2026-12-01\nstatus: prepared-one-two-three\n---\n\n## Problem\np\n## Non-goals\nn\n## Solution\ns\n## Design\n### Short note\n- Problem: p\n- Change: c\n- Files: snake/src/{issueId}.luau\n- Test: t\n- Risk: easy\n## Acceptance criteria\n### Checked\n- AC1: ok\n### Judged\nnone\n### Observed\nnone\n`,
					[`.trackers/snake/issues/{issueId}/check.sh`] = checkPass,
					[`.trackers/snake/issues/{issueId}/acceptance/.gitkeep`] = "",
				}, `seed {raftId}`)
				fixture.git(f.main, { "pull", "-q", "--ff-only" })
				t.expect(trackerfix.tr(f, f.main, { "ready", raftId }).ok).toBe(true)
				local wtRes = trackerfix.tr(f, f.main, { "worktree", raftId })
				t.expect(wtRes.ok).toBe(true)
				local wt = trim(wtRes.stdout)
				t.expect(trackerfix.tr(f, wt, { "start", raftId }).ok).toBe(true)
				fs.writeFile(`{wt}/snake/src/{issueId}.luau`, "--!strict\nreturn 2\n")
				t.expect(trackerfix.tr(f, wt, { "commit", "-m", `{issueId}: change` }).ok).toBe(true)
				t.expect(trackerfix.tr(f, wt, { "finish", issueId }).ok).toBe(true)
				local trSkel = trackerfix.tr(f, wt, { "trace", raftId })
				t.expect(trSkel.ok).toBe(true)
				fs.writeFile(`{wt}/.trackers/snake/rafts/active/{raftId}/trace.md`, trSkel.stdout)
				fs.writeFile(
					`{wt}/.trackers/snake/rafts/active/{raftId}/final-review-001.md`,
					`# Review 001: {raftId} (final mode)\n\nZero findings.\n\nVerdict: approve\n`
				)
				t.expect(
					trackerfix.tr(
						f,
						wt,
						{ "commit", "-m", `{raftId}: final review`, "--phase", "code-review" }
					).ok
				).toBe(true)
				fixture.git(other, { "pull", "-q", "--ff-only" })
				local doneRes = trackerfix.tr(f, wt, { "done", raftId }, {
					PICKMAN_DONE_GATE = "real",
					GATE_OTHER = other,
				})
				t.expect(doneRes.ok).toBe(true)
				local count = 0
				if fs.isFile(gateCount) then
					for _ in string.gmatch(fs.readFile(gateCount), "[^\n]+") do
						count += 1
					end
				end
				return count
			end
			-- Sibling pickman tracker write during snake done -> 1 gate run (skipped on retry)
			t.expect(landSnake("R0010", "c0010", "sibling-tracker")).toBe(1)
			-- .trackers/compaction.txt change during snake done -> 2 gate runs (fail-closed re-gate)
			t.expect(landSnake("R0020", "c0020", "compaction")).toBe(2)
		end
	)

	it(
		"AC3: lazy counter and watch-passed cutover migrate cleanly and broker rejects watch-passed and post-cutover old counter",
		function()
			local f = trackerfix.new("c0489-lazy-counter", {
				["z-nile/projects.toml"] = 'retired = ["tracker", "pickman/.tracker", "z-nile/.tracker"]\n\n'
					.. '[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
					.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n',
				["z-nile/next"] = "issue 42 legacy\nraft 12 legacy\n",
				["z-nile/watch-passed"] = "",
				["z-nile/check.sh"] = "#!/usr/bin/env bash\nexit 0\n",
				[".trackers/pickman/issues/done/.gitkeep"] = "",
				[".trackers/pickman/rafts/done/.gitkeep"] = "",
				[".trackers/z-nile/issues/done/.gitkeep"] = "",
				[".trackers/z-nile/rafts/done/.gitkeep"] = "",
				["pickman/architecture.md"] = "# Pickman Architecture\n",
			})
			-- Remove .trackers/next if seeded by helper so we start in the exact post-merge pre-cutover state
			if fs.isFile(`{f.main}/.trackers/next`) then
				fixture.git(f.main, { "rm", "-q", ".trackers/next" })
				fixture.git(f.main, { "commit", "-q", "-m", "drop new counter before cutover" })
				fixture.git(f.main, { "push", "-q", "origin", "main" })
			end
			-- Seed z-nile/watch-passed with current HEAD SHA
			local okHead, headSha = gitOut(f.main, { "rev-parse", "origin/main" })
			t.expect(okHead).toBe(true)
			trackerfix.elsewhere(f, { ["z-nile/watch-passed"] = headSha .. "\n" }, "seed old watch-passed")
			fixture.git(f.main, { "pull", "-q", "--ff-only" })
			-- First publish migrates z-nile/next -> .trackers/next and writes tombstone to z-nile/next
			local cap = trackerfix.tr(
				f,
				f.main,
				{ "new", "issue", "c", "first-after-cutover", "--project", "pickman" }
			)
			t.expect(cap.ok).toBe(true)
			local okNew, newNext = gitOut(f.main, { "show", "origin/main:.trackers/next" })
			local okOld, oldNext = gitOut(f.main, { "show", "origin/main:z-nile/next" })
			t.expect(okNew and okOld).toBe(true)
			t.expect(has(newNext, "issue 43 ")).toBe(true)
			t.expect(has(oldNext, "moved to .trackers/next")).toBe(true)
			-- Audit accepts migrated tree cleanly
			local aud = trackerfix.tr(f, f.main, { "audit" })
			t.expect(aud.ok).toBe(true)
			t.expect(has(aud.stdout, "old-counter")).toBe(false)
			-- Behavioral watch-passed cutover: watch-net writes .trackers/watch-passed and removes z-nile/watch-passed
			local wn = trackerfix.tr(f, f.main, { "watch-net", "--quick" }, { PICKMAN_WATCH_NET = "on" })
			t.expect(wn.ok).toBe(true)
			local okWp, newWp = gitOut(f.main, { "show", "origin/main:.trackers/watch-passed" })
			t.expect(okWp).toBe(true)
			t.expect(string.match(newWp, "^%x+$") ~= nil).toBe(true)
			local okOldWp = gitOut(f.main, { "cat-file", "-e", "origin/main:z-nile/watch-passed" })
			t.expect(okOldWp).toBe(false)
			-- Audit refuses if both .trackers/next and z-nile/next parse as counters
			trackerfix.elsewhere(
				f,
				{ ["z-nile/next"] = "issue 99 bad\nraft 99 bad\n" },
				"both counters parse"
			)
			local badAud = trackerfix.tr(f, f.main, { "audit" })
			t.expect(badAud.ok).toBe(false)
			t.expect(has(badAud.stdout .. badAud.stderr, "old-counter")).toBe(true)
		end
	)

	it(
		"AC8: CLI inDir, roots, affected selector, and sequestered game aliases work under .trackers/<project>/",
		function()
			local rRoots = process.exec("lune", { "run", "z-nile/roots", "--", "--projects" }, { cwd = TOP })
			t.expect(rRoots.ok).toBe(true)
			t.expect(has(rRoots.stdout, "pickman\tpickman\t.trackers/pickman")).toBe(true)
			t.expect(has(rRoots.stdout, "z-nile\tz-nile\t.trackers/z-nile")).toBe(true)
			-- affected maps .trackers/pickman/... to static project pickman without selecting specs
			local rAff = process.exec(
				"lune",
				{ "run", "z-nile/affected", "--", "--projects", ".trackers/pickman/issues/c0001/c0001.md" },
				{ cwd = TOP }
			)
			t.expect(rAff.ok).toBe(true)
			t.expect(trim(rAff.stdout)).toBe("pickman")
			local rSpecs = process.exec(
				"lune",
				{ "run", "z-nile/affected", "--", ".trackers/pickman/issues/c0001/c0001.md" },
				{ cwd = TOP }
			)
			t.expect(rSpecs.ok).toBe(true)
			t.expect(trim(rSpecs.stdout)).toBe("")
			-- F8: projects.inDir works from both <home>/ and .trackers/<name>/ with no --project flag
			local req = "req" .. "uire"
			local aliasSpec = "--!strict\n"
				.. `local t = {req}("@tests/lib/t")\n`
				.. `local sim = {req}("@tests/lib/sim")\n`
				.. 'return t.spec("alias check", function(it)\n'
				.. '\tit("resolves pickman aliases from .trackers/pickman", function()\n'
				.. "\t\tt.expect(sim ~= nil).toBe(true)\n"
				.. "\tend)\nend)\n"
			local f = trackerfix.new("c0489-indir-aliases", {
				["z-nile/projects.toml"] = 'retired = ["tracker", "pickman/.tracker", "z-nile/.tracker"]\n\n'
					.. '[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
					.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n',
				[".trackers/next"] = "issue 10 seed\nraft 10 seed\n",
				[".trackers/pickman/.luaurc"] = fs.readFile(`{TOP}/.trackers/pickman/.luaurc`),
				[".trackers/pickman/issues/c0010/c0010.md"] = "---\nid: c0010\ntype: chore\ntitle: pick\nslug: pick\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n",
				[".trackers/pickman/issues/c0010/acceptance/alias.spec.luau"] = aliasSpec,
				[".trackers/z-nile/issues/c0011/c0011.md"] = "---\nid: c0011\ntype: chore\ntitle: zn\nslug: zn\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n",
				["pickman/architecture.md"] = "# Pickman\n",
				["pickman/tests/lib/t.luau"] = fs.readFile(`{TOP}/z-nile/tests/lib/t.luau`),
				["pickman/tests/lib/sim.luau"] = "--!strict\nreturn { ok = true }\n",
			})
			local listHome = trackerfix.tr(f, `{f.main}/pickman`, { "list" })
			t.expect(listHome.ok).toBe(true)
			t.expect(has(listHome.stdout, "c0010")).toBe(true)
			t.expect(has(listHome.stdout, "c0011")).toBe(false)
			local listRoot = trackerfix.tr(f, `{f.main}/.trackers/pickman`, { "list" })
			t.expect(listRoot.ok).toBe(true)
			t.expect(has(listRoot.stdout, "c0010")).toBe(true)
			t.expect(has(listRoot.stdout, "c0011")).toBe(false)
			-- F1: sequestered spec under .trackers/pickman/issues/c0010/acceptance/ resolves @tests/lib/sim via .trackers/pickman/.luaurc
			local aliasRun = process.exec("lune", {
				"run",
				`{TOP}/z-nile/tests/run`,
				"--",
				`../.trackers/pickman/issues/c0010/acceptance/alias.spec.luau`,
			}, { cwd = `{f.main}/pickman` })
			t.expect(aliasRun.ok).toBe(true)
		end
	)
end)
