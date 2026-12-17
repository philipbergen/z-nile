--!strict
-- c0489 behavioral acceptance specs (AC1, AC2, AC3, AC8).
-- Requires only @tests/lib/* and @lune/* (c0460); verifies through CLI invocations, git tree hashes, and disk layout.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local EXPECTED_PROJECTS = { "pickman", "z-nile", "arcade", "portal", "snake", "invaders", "asteroids" }
local EXPECTED_CODE_HOMES = { "pickman", "arcade", "portal", "snake", "invaders", "asteroids" }
local EXPECTED_DESIGN_HOMES = { "pickman", "portal", "snake", "invaders", "asteroids" }
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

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

local function escPat(s: string): string
	return (string.gsub(s, "([%^%$%(%)%%%.%[%]%*%+%-%?])", "%%%1"))
end

local function rewriteCheck(text: string, home: string, id: string): string
	if id == "c0183" then
		return text
	end
	local outLines: { string } = {}
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		local trimmed = (string.gsub(line, "^%s+", ""))
		if string.sub(trimmed, 1, 1) == "#" then
			table.insert(outLines, line)
		else
			local prefix, body = "", line
			local p, b = string.match(line, '^(%s*check%s+"[^"]*"%s+)(.*)$')
			if p and b then
				prefix, body = p, b
			end
			body = (
				string.gsub(body, '("%$ZN_ROOT/%$1")/%.tracker/issues/', '"$ZN_ROOT/.trackers/$1"/issues/')
			)
			body = (string.gsub(body, "{tracker,z%-nile/%.tracker}/", "{../tracker,../.trackers/z-nile}/"))
			body = (string.gsub(body, "%*%*/%.tracker/%*%*", "**/.trackers/**"))
			for _, proj in EXPECTED_PROJECTS do
				local ep = escPat(proj)
				body = (
					string.gsub(body, `%.%./{ep}/%.tracker/architecture%.md`, `../{proj}/architecture.md`)
				)
				body = (string.gsub(body, `%.%./{ep}/%.tracker/game%-design%.md`, `../{proj}/game-design.md`))
				body = (string.gsub(body, `%.%./{ep}/%.tracker`, `../.trackers/{proj}`))
				body = (string.gsub(body, `("%$ZN_ROOT")/{ep}/%.tracker`, `"$ZN_ROOT"/.trackers/{proj}`))
				body = (string.gsub(body, `{ep}/%.tracker/architecture%.md`, `{proj}/architecture.md`))
				body = (string.gsub(body, `{ep}/%.tracker/game%-design%.md`, `{proj}/game-design.md`))
			end
			body = (string.gsub(body, "z%-nile/compaction%.txt", ".trackers/compaction.txt"))
			body = (
				string.gsub(body, "%.%./([a-z0-9%-]+)/%.tracker/architecture%.md", "../%1/architecture.md")
			)
			body = (
				string.gsub(body, "%.%./([a-z0-9%-]+)/%.tracker/game%-design%.md", "../%1/game-design.md")
			)
			local padded = " " .. body
			for _, proj in EXPECTED_PROJECTS do
				local ep = escPat(proj)
				padded = (string.gsub(padded, `([%s"'=]){ep}/%.tracker/`, `%1.trackers/{proj}/`))
			end
			padded = (string.gsub(padded, "([%s\"'=])%./%.tracker", `%1../.trackers/{home}`))
			padded = (string.gsub(padded, "([%s\"'=])%.tracker/architecture%.md", "%1architecture.md"))
			padded = (string.gsub(padded, "([%s\"'=])%.tracker/game%-design%.md", "%1game-design.md"))
			padded = (string.gsub(padded, "([%s\"'=])%.tracker/issues/", `%1../.trackers/{home}/issues/`))
			padded = (string.gsub(padded, "([%s\"'=])%.tracker/rafts/", `%1../.trackers/{home}/rafts/`))
			padded = (
				string.gsub(padded, "([%s\"'=])%.tracker/issues([%s\"'])", `%1../.trackers/{home}/issues%2`)
			)
			padded = (
				string.gsub(padded, "([%s\"'=])%.tracker/rafts([%s\"'])", `%1../.trackers/{home}/rafts%2`)
			)
			padded = (string.gsub(padded, "([%s\"'=])%.tracker/(%${?)", `%1../.trackers/{home}/%2`))
			body = string.sub(padded, 2)
			table.insert(outLines, prefix .. body)
		end
	end
	if #outLines > 0 and outLines[#outLines] == "" then
		table.remove(outLines)
	end
	return table.concat(outLines, "\n") .. (if string.sub(text, -1) == "\n" then "\n" else "")
end

local function isSequestered(inner: string): (boolean, boolean, string?)
	local isIssues = string.sub(inner, 1, 7) == "issues/"
	local isRafts = string.sub(inner, 1, 6) == "rafts/"
	if not (isIssues or isRafts) then
		return false, false, nil
	end
	local isCheck = string.sub(inner, -9) == "/check.sh"
	local isAcc = isIssues and string.find(inner, "/acceptance/", 1, true) ~= nil
	if not (isCheck or isAcc) then
		return false, false, nil
	end
	local id = string.match(inner, "^issues/done/([fdc]%d+)/")
		or string.match(inner, "^issues/active/([fdc]%d+)/")
		or string.match(inner, "^issues/([fdc]%d+)/")
		or string.match(inner, "^rafts/done/(R%d+)/")
		or string.match(inner, "^rafts/active/(R%d+)/")
		or string.match(inner, "^rafts/(R%d+)/")
	return true, isCheck, id
end

local function isOwnC0489(inner: string): boolean
	return string.sub(inner, 1, 13) == "issues/c0489/"
		or string.sub(inner, 1, 20) == "issues/active/c0489/"
		or string.sub(inner, 1, 18) == "issues/done/c0489/"
end

local function lsTreeMap(
	cwd: string,
	rev: string,
	pathspecs: { string }
): { [string]: { mode: string, sha: string } }
	local args = { "ls-tree", "-r", "--full-tree", rev, "--" }
	for _, p in pathspecs do
		table.insert(args, p)
	end
	local ok, out = gitOut(cwd, args)
	t.expect(ok).toBe(true)
	local map: { [string]: { mode: string, sha: string } } = {}
	for line in string.gmatch(out, "[^\n]+") do
		local mode, sha, path = string.match(line, "^(%d+) %a+ (%x+)\t(.+)$")
		if mode and sha and path then
			map[path] = { mode = mode, sha = sha }
		end
	end
	return map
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
			-- Docs live in project homes and .trackers/<project>/.luaurc exists with exact target parity
			for _, home in EXPECTED_CODE_HOMES do
				t.expect(fs.isFile(`{TOP}/{home}/architecture.md`)).toBe(true)
				t.expect(fs.isFile(`{TOP}/{home}/.tracker/architecture.md`)).toBe(false)
				t.expect(fs.isFile(`{TOP}/.trackers/{home}/.luaurc`)).toBe(true)
				local cfg =
					serde.decode("json", fs.readFile(`{TOP}/.trackers/{home}/.luaurc`)) :: { [string]: any }
				local aliases = cfg.aliases :: { [string]: string }
				t.expect(aliases.arcade).toBe("../../arcade/src/shared")
				t.expect(aliases.znile).toBe("../../z-nile")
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
			-- Pre-merge bidirectional M-based sequestration check (active while merge-base M still holds z-nile/.tracker, no-op after landing on main;
			-- during `./zn done`'s uncommitted `--no-commit` merge onto detached `origin/main`, `MERGE_HEAD` names the branch tip being landed)
			local okMh, mh = gitOut(TOP, { "rev-parse", "-q", "--verify", "MERGE_HEAD" })
			local tip = if okMh and mh ~= "" then mh else "HEAD"
			local okMb, mb = gitOut(TOP, { "merge-base", tip, "origin/main" })
			if okMb and mb ~= "" then
				local okOldTree = gitOut(TOP, { "cat-file", "-e", `{mb}:z-nile/.tracker` })
				if okOldTree then
					local oldSpecs: { string } = {}
					for _, proj in EXPECTED_PROJECTS do
						table.insert(oldSpecs, `{proj}/.tracker`)
					end
					local atM = lsTreeMap(TOP, mb, oldSpecs)
					local atHead = lsTreeMap(TOP, tip, { ".trackers" })
					-- Detect c0489's own raft id (if c0489's raft check.sh moves active/ -> done/ during done)
					local ownRaft: string? = nil
					for p in atHead do
						if
							string.match(p, "^%.trackers/z%-nile/issues/[^/]+/c0489/c0489%.md$")
							or p == ".trackers/z-nile/issues/c0489/c0489.md"
						then
							local docRes = process.exec("git", { "show", `{tip}:{p}` }, { cwd = TOP })
							if docRes.ok then
								ownRaft = string.match(docRes.stdout, "\nraft:%s*(R%d+)")
							end
						end
					end
					-- Walk HEAD -> M
					for newPath, meta in atHead do
						local proj, inner = string.match(newPath, "^%.trackers/([^/]+)/(.+)$")
						if not proj or not inner then
							continue
						end
						local seq, isCheck, itemId = isSequestered(inner)
						if not seq or isOwnC0489(inner) then
							continue
						end
						if ownRaft and itemId == ownRaft then
							continue
						end
						local oldPath = `{proj}/.tracker/{inner}`
						local prev = atM[oldPath]
						t.expect(prev ~= nil).toBe(true)
						t.expect(meta.mode).toBe((prev :: { mode: string, sha: string }).mode)
						if isCheck then
							local oldRes = process.exec("git", { "show", `{mb}:{oldPath}` }, { cwd = TOP })
							local curRes = process.exec("git", { "show", `{tip}:{newPath}` }, { cwd = TOP })
							t.expect(oldRes.ok and curRes.ok).toBe(true)
							t.expect(curRes.stdout).toBe(rewriteCheck(oldRes.stdout, proj, itemId or ""))
						else
							t.expect(meta.sha).toBe((prev :: { mode: string, sha: string }).sha)
						end
					end
					-- Reverse walk M -> HEAD (catches any deleted sequestered check.sh or acceptance/** file)
					for oldPath in atM do
						local proj, inner = string.match(oldPath, "^([^/]+)/%.tracker/(.+)$")
						if not proj or not inner then
							continue
						end
						local seq, _, itemId = isSequestered(inner)
						if not seq or isOwnC0489(inner) then
							continue
						end
						if ownRaft and itemId == ownRaft then
							continue
						end
						local newPath = `.trackers/{proj}/{inner}`
						t.expect(atHead[newPath] ~= nil).toBe(true)
					end
				end
			end
		end
	)

	it(
		"AC2: git rev-parse REV:<project> is invariant to tracker writes and scoped done skips sibling tracker moves",
		function()
			local gateLog = `{TOP}/z-nile/.cache/c0489-treehash-github.com/gate.log`
			local gateMoves = `{TOP}/z-nile/.cache/c0489-treehash-github.com/moves`
			local gateMode = `{TOP}/z-nile/.cache/c0489-treehash-github.com/gate-mode`
			local stubGate = table.concat({
				"#!/usr/bin/env bash",
				'echo "gate: $*" >> "$GATE_LOG"',
				'bash scripts/tracker.sh record --phase test --wall 1 --subject "stub gate"',
				'left=0; [[ -s "$GATE_MOVES" ]] && left="$(cat "$GATE_MOVES")"',
				"if (( left > 0 )); then",
				'  echo $((left - 1)) > "$GATE_MOVES"',
				'  git -C "$GATE_OTHER" pull -q origin main',
				'  case "${GATE_KIND:-sibling-tracker}" in',
				"    sibling-tracker)",
				'      mkdir -p "$GATE_OTHER/.trackers/pickman/issues/c9901"',
				'      printf "%s\\n" "---" "id: c9901" "type: chore" "title: sibling note" "slug: sibling-note" "raft:" "depends_on: []" "emergent: false" "design: draft" "created: 2026-12-01" "status: open" "---" "" "# c9901 $left-$RANDOM" > "$GATE_OTHER/.trackers/pickman/issues/c9901/c9901.md"',
				"      ;;",
				"    compaction)",
				'      echo "c9001 c0001" >> "$GATE_OTHER/.trackers/compaction.txt"',
				"      ;;",
				"  esac",
				'  git -C "$GATE_OTHER" add -A',
				'  git -C "$GATE_OTHER" commit -q -m "elsewhere: ${GATE_KIND:-sibling-tracker} move"',
				'  git -C "$GATE_OTHER" push -q origin HEAD:main',
				"fi",
				"exit 0",
				"",
			}, "\n")
			local f = trackerfix.new("c0489-treehash-github.com", {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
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
			local bin = `{f.base}/bin`
			fs.writeDir(bin)
			fs.writeFile(
				`{bin}/gh`,
				table.concat({
					"#!/bin/sh",
					'case "$1 $2" in',
					'  "pr list") case "$*" in *number*) echo 1 ;; esac; exit 0 ;;',
					'  "pr create") echo https://github.com/x/y/pull/1; exit 0 ;;',
					'  "pr view") echo layerbase; exit 0 ;;',
					'  "pr edit") exit 0 ;;',
					"esac",
					"exit 0",
					"",
				}, "\n")
			)
			process.exec("chmod", { "+x", `{bin}/gh` })
			local env = { PATH = `{bin}:{process.env.PATH or ""}` }

			local ok1, pickBefore = gitOut(f.origin, { "rev-parse", "main:pickman" })
			local ok2, znBefore = gitOut(f.origin, { "rev-parse", "main:z-nile" })
			t.expect(ok1 and ok2).toBe(true)
			-- Tracker writes under .trackers/ (inside a worktree, as cmd.new requires) must leave REV:pickman and REV:z-nile unchanged
			local capWt = trackerfix.trOk(f, f.main, { "worktree", "cap-pure" })
			local cap = trackerfix.tr(
				f,
				capWt,
				{ "new", "issue", "c", "pure-tracker-write", "--project", "pickman" },
				env
			)
			t.expect(cap.ok).toBe(true)
			local ok3, pickAfter = gitOut(f.origin, { "rev-parse", "main:pickman" })
			local ok4, znAfter = gitOut(f.origin, { "rev-parse", "main:z-nile" })
			t.expect(ok3 and ok4).toBe(true)
			t.expect(pickAfter).toBe(pickBefore)
			t.expect(znAfter).toBe(znBefore)
			-- Editing pickman/architecture.md or pickman/game-design.md MUST change REV:pickman
			trackerfix.elsewhere(
				f,
				{ ["pickman/architecture.md"] = "# Pickman Architecture v2\n" },
				"arch change"
			)
			local ok5, pickArch = gitOut(f.origin, { "rev-parse", "main:pickman" })
			t.expect(ok5).toBe(true)
			t.expect(pickArch ~= pickBefore).toBe(true)
			trackerfix.elsewhere(f, { ["pickman/game-design.md"] = "# Pickman Design v2\n" }, "design change")
			local ok6, pickDesign = gitOut(f.origin, { "rev-parse", "main:pickman" })
			t.expect(ok6).toBe(true)
			t.expect(pickDesign ~= pickArch).toBe(true)

			-- Scoped done on snake: sibling pickman tracker advance -> 1 gate run (skip); .trackers/compaction.txt -> 2 gate runs (re-gate)
			local function landSnake(raftId: string, issueId: string, kind: string): number
				fs.writeFile(gateLog, "")
				fs.writeFile(gateMoves, "1")
				fs.writeFile(gateMode, kind)
				trackerfix.elsewhere(f, {
					[`.trackers/snake/rafts/{raftId}/{raftId}.md`] = `---\nid: {raftId}\ntype: chore\ntitle: {issueId}\nslug: {issueId}\nsingle: true\nissues: [{issueId}]\ndesign: ready\ncreated: 2026-12-01\nstatus: {PREPARED}\n---\n\n# {raftId}\n\n## Order & dependencies\n{issueId}\n`,
					[`.trackers/snake/rafts/{raftId}/check.sh`] = CHECK,
					[`.trackers/snake/issues/{issueId}/{issueId}.md`] = `---\nid: {issueId}\ntype: chore\ntitle: {issueId}\nslug: {issueId}\nraft: {raftId}\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: {PREPARED}\n---\n\n# {issueId}\n\n## Problem\nMissing marker.\n\n## Solution\nAdd marker.\n\n## Acceptance criteria\n- AC1: ok\n`,
					[`.trackers/snake/issues/{issueId}/check.sh`] = CHECK,
					[`.trackers/snake/issues/{issueId}/acceptance/.gitkeep`] = "",
				}, `seed {raftId}`)
				seal.stamp(f.other, "c0489-treehash-github.com")
				fixture.git(f.other, { "add", "-A" })
				fixture.git(f.other, { "commit", "-qm", `approve {issueId}` })
				fixture.git(f.other, { "push", "-q", "origin", "HEAD:main" })
				fixture.git(f.main, { "pull", "-q", "--ff-only" })
				local function trOkEnv(dir: string, args: { string }): string
					local r = trackerfix.tr(f, dir, args, env)
					t.expect(r.ok).toBe(true)
					return trim(r.stdout)
				end
				trOkEnv(f.main, { "ready", raftId })
				local wt = trOkEnv(f.main, { "worktree", raftId })
				trOkEnv(wt, { "start", raftId })
				fs.writeFile(`{wt}/snake/src/{issueId}.luau`, "--!strict\nreturn 2\n")
				fs.writeFile(
					`{wt}/.trackers/snake/rafts/active/{raftId}/final-review-001.md`,
					`# Final Review 001\n\nVerdict: approve\n`
				)
				fixture.git(wt, { "add", "-A" })
				fixture.git(wt, { "commit", "-qm", `{issueId} work` })
				trOkEnv(wt, { "finish", issueId })
				seal.trace(wt, raftId)
				local doneEnv = table.clone(env)
				doneEnv.PICKMAN_DONE_GATE = "1"
				doneEnv.GATE_LOG = gateLog
				doneEnv.GATE_MOVES = gateMoves
				doneEnv.GATE_KIND = kind
				doneEnv.GATE_OTHER = f.other
				local doneRes = trackerfix.tr(f, wt, { "done", raftId }, doneEnv)
				t.expect(doneRes.ok).toBe(true)
				local _, count = string.gsub(fs.readFile(gateLog), "gate: %-%-affected", "")
				return count
			end
			t.expect(landSnake("R0020", "c0020", "sibling-tracker")).toBe(1)
			t.expect(landSnake("R0030", "c0030", "compaction")).toBe(2)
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
				[".trackers/pickman/.luaurc"] = fs.readFile(`{TOP}/.trackers/pickman/.luaurc`),
				[".trackers/pickman/issues/done/.gitkeep"] = "",
				[".trackers/pickman/rafts/done/.gitkeep"] = "",
				[".trackers/z-nile/issues/done/.gitkeep"] = "",
				[".trackers/z-nile/rafts/done/.gitkeep"] = "",
				["pickman/architecture.md"] = "# Pickman Architecture\n",
			})
			if fs.isFile(`{f.main}/.trackers/next`) then
				fixture.git(f.main, { "rm", "-q", ".trackers/next" })
				fixture.git(f.main, { "commit", "-q", "-m", "drop new counter before cutover" })
				fixture.git(f.main, { "push", "-q", "origin", "main" })
			end
			-- Seed z-nile/watch-passed with current HEAD SHA, then commit a source change so watch-net has real work
			local okHead, headSha = gitOut(f.origin, { "rev-parse", "main" })
			t.expect(okHead).toBe(true)
			trackerfix.elsewhere(f, { ["z-nile/watch-passed"] = headSha .. "\n" }, "seed old watch-passed")
			trackerfix.elsewhere(
				f,
				{ ["pickman/src/x.luau"] = "--!strict\nreturn 1\n" },
				"source change for watch-net"
			)
			fixture.git(f.main, { "pull", "-q", "--ff-only" })
			-- First publish (from a worktree, as cmd.new requires) migrates z-nile/next -> .trackers/next and writes tombstone to z-nile/next
			local capWt = trackerfix.trOk(f, f.main, { "worktree", "cap-cutover" })
			local cap = trackerfix.tr(
				f,
				capWt,
				{ "new", "issue", "c", "first-after-cutover", "--project", "pickman" }
			)
			t.expect(cap.ok).toBe(true)
			local okNew, newNext = gitOut(f.origin, { "show", "main:.trackers/next" })
			local okOld, oldNext = gitOut(f.origin, { "show", "main:z-nile/next" })
			t.expect(okNew and okOld).toBe(true)
			t.expect(has(newNext, "issue 43 ")).toBe(true)
			t.expect(has(oldNext, "moved to .trackers/next")).toBe(true)
			fixture.git(f.main, { "pull", "-q", "--ff-only" })
			-- Audit accepts migrated tree cleanly
			local aud = trackerfix.tr(f, f.main, { "audit" })
			t.expect(aud.ok).toBe(true)
			t.expect(has(aud.stdout, "old-counter")).toBe(false)
			-- Behavioral watch-passed cutover: watch-net writes .trackers/watch-passed and removes z-nile/watch-passed
			local wn = trackerfix.tr(f, f.main, { "watch-net" }, { PICKMAN_WATCH_NET = "on" })
			t.expect(wn.ok).toBe(true)
			local okWp, newWp = gitOut(f.origin, { "show", "main:.trackers/watch-passed" })
			t.expect(okWp).toBe(true)
			t.expect(string.match(newWp, "^%x+$") ~= nil).toBe(true)
			local okOldWp = gitOut(f.origin, { "cat-file", "-e", "main:z-nile/watch-passed" })
			t.expect(okOldWp).toBe(false)
			-- Broker / z-nile/bin/git rejects tracker-only pushes modifying .trackers/watch-passed, .trackers/pickman/.luaurc, or post-cutover z-nile/next
			local realGit = trim(process.exec("sh", { "-c", "command -v git" }).stdout)
			local shim = `{f.main}/z-nile/bin/git`
			local shimEnv = { ZN_REAL_GIT = realGit }
			local function expectPushRejected(relPath: string, content: string)
				fixture.git(f.other, { "fetch", "-q", "origin", "main" })
				fixture.git(f.other, { "reset", "-q", "--hard", "origin/main" })
				local tipBefore = fixture.git(f.origin, { "rev-parse", "main" })
				fs.writeFile(`{f.other}/{relPath}`, content)
				fixture.git(f.other, { "add", relPath })
				fixture.git(f.other, { "commit", "-q", "-m", `forged {relPath}` })
				local pushed = fixture.exec(
					f.other,
					shim,
					{ "push", "origin", "HEAD:main" },
					{ env = shimEnv }
				)
				t.expect(pushed.ok).toBe(false)
				t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(tipBefore)
			end
			expectPushRejected(".trackers/watch-passed", "deadbeef\n")
			expectPushRejected(".trackers/pickman/.luaurc", '{ "aliases": { "tests": "../../evil" } }\n')
			expectPushRejected("z-nile/next", "issue 99 forged\nraft 99 forged\n")
			-- Audit refuses if both .trackers/next and z-nile/next parse as counters
			trackerfix.elsewhere(
				f,
				{ ["z-nile/next"] = "issue 99 bad\nraft 99 bad\n" },
				"both counters parse"
			)
			fixture.git(f.main, { "pull", "-q", "--ff-only" })
			local badAud = trackerfix.tr(f, f.main, { "audit" })
			t.expect(badAud.ok).toBe(false)
			t.expect(has(badAud.stdout .. badAud.stderr, "old-counter")).toBe(true)
		end
	)

	it(
		"AC8: CLI inDir, roots, affected selector, and sequestered game aliases work under .trackers/<project>/",
		function()
			-- c0524 override: the registry reader and the affected-spec selector are the Go zn's (z-nile/roots.luau and
			-- z-nile/affected.luau are deleted)
			local rRoots = process.exec(`{TOP}/zn`, { "roots", "--projects" }, { cwd = TOP })
			t.expect(rRoots.ok).toBe(true)
			t.expect(has(rRoots.stdout, "pickman\tpickman\t.trackers/pickman")).toBe(true)
			t.expect(has(rRoots.stdout, "z-nile\tz-nile\t.trackers/z-nile")).toBe(true)
			-- affected maps .trackers/pickman/... to static project pickman without selecting specs
			local rAff = process.exec(
				`{TOP}/zn`,
				{ "affected", "--static", ".trackers/pickman/issues/c0001/c0001.md" },
				{ cwd = TOP }
			)
			t.expect(rAff.ok).toBe(true)
			t.expect(trim(rAff.stdout)).toBe("pickman")
			local rSpecs = process.exec(
				`{TOP}/zn`,
				{ "affected", ".trackers/pickman/issues/c0001/c0001.md" },
				{ cwd = TOP }
			)
			t.expect(rSpecs.ok).toBe(true)
			t.expect(trim(rSpecs.stdout)).toBe("")
			-- projects.inDir works from both <home>/ and .trackers/<name>/ with no --project flag
			local req = "req" .. "uire"
			local aliasProbe = "--!strict\n"
				.. `local logic = {req}("@logic/Probe")\n`
				.. `local coins = {req}("@arcade/Coins")\n`
				.. `local sim = {req}("@tests/lib/sim")\n`
				.. "assert(logic.ok and coins.ok and sim.ok)\n"
				.. 'print("ALIASES_OK")\n'
			local f = trackerfix.new("c0489-indir-aliases", {
				["z-nile/projects.toml"] = 'retired = ["tracker", "pickman/.tracker", "z-nile/.tracker"]\n\n'
					.. '[[project]]\nname = "pickman"\nroot = ".trackers/pickman"\n\n'
					.. '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n',
				[".trackers/next"] = "issue 10 seed\nraft 10 seed\n",
				[".trackers/pickman/.luaurc"] = fs.readFile(`{TOP}/.trackers/pickman/.luaurc`),
				[".trackers/pickman/issues/c0010/c0010.md"] = "---\nid: c0010\ntype: chore\ntitle: pick\nslug: pick\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n",
				[".trackers/pickman/issues/c0010/acceptance/probe.luau"] = aliasProbe,
				[".trackers/pickman/issues/c0010/acceptance/probe.spec.luau"] = "--!strict\nreturn { name = 'p', cases = {} }\n",
				[".trackers/z-nile/issues/c0011/c0011.md"] = "---\nid: c0011\ntype: chore\ntitle: zn\nslug: zn\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n",
				["pickman/architecture.md"] = "# Pickman\n",
				["pickman/src/shared/Logic/Probe.luau"] = "--!strict\nreturn { ok = true }\n",
				["arcade/src/shared/Coins.luau"] = "--!strict\nreturn { ok = true }\n",
				["pickman/tests/lib/sim.luau"] = "--!strict\nreturn { ok = true }\n",
			})
			local listHome = process.exec("bash", { `{f.main}/zn`, "list" }, { cwd = `{f.main}/pickman` })
			t.expect(listHome.ok).toBe(true)
			t.expect(has(listHome.stdout, "c0010")).toBe(true)
			t.expect(has(listHome.stdout, "c0011")).toBe(false)
			local listRoot = process.exec(
				"bash",
				{ `{f.main}/zn`, "list" },
				{ cwd = `{f.main}/.trackers/pickman` }
			)
			t.expect(listRoot.ok).toBe(true)
			t.expect(has(listRoot.stdout, "c0010")).toBe(true)
			t.expect(has(listRoot.stdout, "c0011")).toBe(false)
			-- Sequestered probe under .trackers/pickman/issues/c0010/acceptance/ resolves @logic, @arcade, and @tests via .trackers/pickman/.luaurc
			local aliasRun = process.exec(
				"lune",
				{ "run", ".trackers/pickman/issues/c0010/acceptance/probe.luau" },
				{ cwd = f.main }
			)
			t.expect(aliasRun.ok).toBe(true)
			t.expect(has(aliasRun.stdout, "ALIASES_OK")).toBe(true)
			-- --own-acceptance selects sequestered .trackers/pickman spec home-relatively on a layer branch
			fixture.git(f.main, { "checkout", "-q", "-b", "R0010/1/c0010" })
			local ownAff = process.exec(`{f.main}/zn`, {
				"affected",
				"--project",
				"pickman",
				"--own-acceptance",
				"pickman/src/shared/Logic/Probe.luau",
			}, { cwd = f.main })
			t.expect(ownAff.ok).toBe(true)
			t.expect(trim(ownAff.stdout)).toBe("../.trackers/pickman/issues/c0010/acceptance/probe.spec.luau")
		end
	)
end)
