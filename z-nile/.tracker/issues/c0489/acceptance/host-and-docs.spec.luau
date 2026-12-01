--!strict
-- c0489 behavioral acceptance specs (AC4, AC5, AC6, AC7).
-- Requires only @tests/lib/* and @lune/* (c0460); verifies Go host unification, meta-architecture, historical readers, and docs.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local CODE_HOMES = { "pickman", "arcade", "portal", "snake", "invaders", "asteroids" }
local DESIGN_HOMES = { "pickman", "portal", "snake", "invaders", "asteroids" }

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function issueDoc(problem: string): string
	return "---\nid: c0010\ntype: chore\ntitle: era one\nslug: era-one\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-10-01\nstatus: new-a-b-c\n---\n\n# c0010\n\n## Problem\n"
		.. problem
		.. "\n\n## Non-goals\nnone\n\n## Solution\nEra 1 captured solution.\n"
end

return t.spec("Go host unification, meta-architecture, history compatibility, and docs", function(it)
	it(
		"AC4: Go host uses .trackers folder, reserves next/watch-passed, and supports .trackers/<project> ZN_CWD",
		function()
			local frontGo = fs.readFile(`{TOP}/z-nile/go/internal/host/front.go`)
			t.expect(has(frontGo, 'trackerFolder = ".trackers"')).toBe(true)
			local hostGo = fs.readFile(`{TOP}/z-nile/go/internal/host/host.go`)
			t.expect(has(hostGo, '".trackers"')).toBe(true)
			local initGo = fs.readFile(`{TOP}/z-nile/go/internal/host/init.go`)
			t.expect(has(initGo, '".trackers/"')).toBe(true)
			t.expect(has(initGo, '".trackers/next"')).toBe(true)
			t.expect(has(initGo, '"next": true')).toBe(true)
			t.expect(has(initGo, '"watch-passed": true')).toBe(true)
			local unusualGo = fs.readFile(`{TOP}/z-nile/go/internal/host/unusual.go`)
			t.expect(has(unusualGo, 'spec+".trackers"')).toBe(true)
			local cmdFrontGo = fs.readFile(`{TOP}/z-nile/go/cmd/zn/front.go`)
			t.expect(has(cmdFrontGo, '".trackers"')).toBe(true)
		end
	)

	it(
		"AC5: meta-architecture specs read <home>/architecture.md, home.luau checks .trackers/<name>/.luaurc, and check.sh ignores **/.trackers/**",
		function()
			local meta = fs.readFile(`{TOP}/pickman/tests/meta/architecture.spec.luau`)
			t.expect(has(meta, 'fs.readFile("architecture.md")')).toBe(true)
			t.expect(has(meta, 'fs.readFile(".tracker/architecture.md")')).toBe(false)
			local checkSh = fs.readFile(`{TOP}/z-nile/check.sh`)
			t.expect(has(checkSh, "--ignore='**/.trackers/**'")).toBe(true)
			local homeLib = fs.readFile(`{TOP}/z-nile/tests/lib/home.luau`)
			t.expect(has(homeLib, "{p.home}/architecture.md")).toBe(true)
			t.expect(has(homeLib, ".trackers")).toBe(true)
		end
	)

	it(
		"AC6: historical readers follow items across tracker/, <project>/.tracker/, and .trackers/<project>/ plus .trackers/compaction.txt",
		function()
			local f = trackerfix.new("c0489-history-three-eras", {
				["z-nile/projects.toml"] = 'retired = []\n\n[[project]]\nname = "pickman"\nroot = "tracker"\n',
				["tracker/next"] = "issue 11 seed\nraft 1 seed\n",
				["tracker/compaction.txt"] = "# compaction\nc0099 c0097\n",
			})
			-- Era 1: add c0010.md in its own capture commit separate from tracker/compaction.txt seed so trail.read emits no cut warning
			trackerfix.elsewhere(
				f,
				{ ["tracker/issues/c0010/c0010.md"] = issueDoc("Era 1 captured problem.") },
				"tracker: new c0010 era-one"
			)
			fixture.git(f.main, { "pull", "-q", "--ff-only" })
			-- Era 2: move tracker/ -> pickman/.tracker/, rename compaction.txt via git mv, and edit c0010.md
			fs.writeDir(`{f.main}/pickman/.tracker/issues/c0010`)
			fixture.git(
				f.main,
				{ "mv", "tracker/issues/c0010/c0010.md", "pickman/.tracker/issues/c0010/c0010.md" }
			)
			fixture.git(f.main, { "mv", "tracker/compaction.txt", "z-nile/compaction.txt" })
			fs.writeFile(`{f.main}/pickman/.tracker/issues/c0010/c0010.md`, issueDoc("Era 2 edited problem."))
			fs.writeFile(
				`{f.main}/z-nile/projects.toml`,
				'retired = ["tracker"]\n\n[[project]]\nname = "pickman"\nroot = "pickman/.tracker"\n\n[[project]]\nname = "z-nile"\nroot = "z-nile/.tracker"\n'
			)
			fs.writeFile(`{f.main}/z-nile/next`, "issue 11 era2\nraft 1 era2\n")
			fs.writeFile(`{f.main}/tracker/next`, "moved to z-nile/next\n")
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-q", "-m", "era 2 move" })
			-- Era 3: move pickman/.tracker/ -> .trackers/pickman/, rename compaction.txt via git mv, and edit c0010.md
			fs.writeDir(`{f.main}/.trackers/pickman/issues/c0010`)
			fixture.git(
				f.main,
				{ "mv", "pickman/.tracker/issues/c0010/c0010.md", ".trackers/pickman/issues/c0010/c0010.md" }
			)
			fixture.git(f.main, { "mv", "z-nile/compaction.txt", ".trackers/compaction.txt" })
			fs.writeFile(
				`{f.main}/.trackers/pickman/issues/c0010/c0010.md`,
				issueDoc("Era 3 edited problem.")
			)
			fs.writeFile(
				`{f.main}/z-nile/projects.toml`,
				'retired = ["tracker", "pickman/.tracker", "z-nile/.tracker"]\n\n[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeFile(`{f.main}/.trackers/next`, "issue 11 era3\nraft 1 era3\n")
			fs.writeFile(`{f.main}/z-nile/next`, "moved to .trackers/next\n")
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-q", "-m", "era 3 move" })
			fixture.git(f.main, { "push", "-q", "origin", "main" })
			-- Trail/capture walks across all 3 eras (through Era 2 and Era 3 edits) back to Era 1 with zero cut warnings
			local cap = trackerfix.tr(f, f.main, { "capture", "c0010" })
			t.expect(cap.ok).toBe(true)
			t.expect(has(cap.stdout, "Era 1 captured problem.")).toBe(true)
			t.expect(has(cap.stdout, "Era 3 edited problem.")).toBe(false)
			t.expect(has(cap.stdout .. cap.stderr, "not followed")).toBe(false)
			-- Content edit to .trackers/compaction.txt renaming c0098 -> c0010 cuts trail via ids.MAP_FILES
			fs.writeFile(`{f.main}/.trackers/compaction.txt`, "# compaction\nc0099 c0097\nc0098 c0010\n")
			fs.writeFile(
				`{f.main}/.trackers/pickman/issues/c0010/c0010.md`,
				issueDoc("Era 4 post-compaction problem.")
			)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-q", "-m", "compact c0098 -> c0010" })
			fixture.git(f.main, { "push", "-q", "origin", "main" })
			local capCut = trackerfix.tr(f, f.main, { "capture", "c0010" })
			t.expect(capCut.ok).toBe(true)
			t.expect(has(capCut.stdout, "Era 4 post-compaction problem.")).toBe(true)
			t.expect(has(capCut.stdout, "Era 1 captured problem.")).toBe(false)
			t.expect(has(capCut.stdout .. capCut.stderr, ".trackers/compaction.txt")).toBe(true)
			-- Audit refuses resurrected file under retired pickman/.tracker/
			fs.writeDir(`{f.main}/pickman/.tracker/issues/c0098`)
			fs.writeFile(
				`{f.main}/pickman/.tracker/issues/c0098/c0098.md`,
				"---\nid: c0098\nslug: stray\n---\n"
			)
			fixture.git(f.main, { "add", "pickman/.tracker/issues/c0098/c0098.md" })
			local badAud = trackerfix.tr(f, f.main, { "audit" })
			t.expect(badAud.ok).toBe(false)
			t.expect(has(badAud.stdout .. badAud.stderr, "old-root")).toBe(true)
		end
	)

	it(
		"AC7: AGENTS.md, README, templates, and all skills document .trackers/<project>/ and home docs without stale paths",
		function()
			local agents = fs.readFile(`{TOP}/AGENTS.md`)
			t.expect(has(agents, ".trackers/")).toBe(true)
			t.expect(has(agents, "arcade/architecture.md")).toBe(true)
			t.expect(has(agents, "arcade/.tracker/architecture.md")).toBe(false)
			t.expect(has(agents, "<name>/.tracker/game-design.md")).toBe(false)

			local readme = fs.readFile(`{TOP}/z-nile/README.md`)
			t.expect(has(readme, ".trackers/")).toBe(true)
			t.expect(has(readme, "<project>/.tracker/")).toBe(false)

			local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(rules, ".trackers/")).toBe(true)
			local review = fs.readFile(`{TOP}/z-nile/skills/zz-review/SKILL.md`)
			t.expect(has(review, ".trackers/**/check.sh")).toBe(true)
			local testSkill = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			t.expect(has(testSkill, ".trackers/watch-passed")).toBe(true)
			local designSkill = fs.readFile(`{TOP}/z-nile/skills/z-design/SKILL.md`)
			t.expect(has(designSkill, "pickman/.tracker/architecture.md")).toBe(false)
			t.expect(has(designSkill, "pickman/.tracker/game-design.md")).toBe(false)

			for _, home in CODE_HOMES do
				local skill = fs.readFile(`{TOP}/{home}/skills/{home}-arch/SKILL.md`)
				t.expect(has(skill, `{home}/architecture.md`)).toBe(true)
				t.expect(has(skill, `{home}/.tracker/architecture.md`)).toBe(false)
			end
			for _, home in DESIGN_HOMES do
				local skill = fs.readFile(`{TOP}/{home}/skills/{home}-arch/SKILL.md`)
				t.expect(has(skill, `{home}/game-design.md`)).toBe(true)
				t.expect(has(skill, `{home}/.tracker/game-design.md`)).toBe(false)
			end
		end
	)
end)
