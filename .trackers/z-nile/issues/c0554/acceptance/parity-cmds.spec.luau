--!strict
-- c0554 AC5: Both-form parity spec for all 5 Wave B4 commands (`migrate`, `renumber`,
-- `compact`, `remap`, `board`) plus main-checkout `sync` live-fact refresh (F1). Exercises
-- positive flows, refusal paths, subdirectory invocation, `KeepRecords` resealing (`approval.md`,
-- `rework.md`, raft `grouped:`), `remap` failure rollbacks, `ZN_LIVE_DIR` refresh (`approvals.json`,
-- `themes.json`, `units.json`), and deterministic byte-for-byte `board.html` parity in throwaway
-- fixtures under `.cache/c0554-parity`. Reaches zero engine Luau modules so `c0447`'s
-- `lune run z-nile/go-parity` runs it under both `ZN_GO_BIN=""` (Luau) and `ZN_GO_BIN=<built-go-zn>`.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

-- Spell `tests/acceptance/` in two parts so compactions never rewrite test data.
local TA = "tests/" .. "acceptance/"

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function countOccurrences(text: string, needle: string): number
	local n, at = 0, 1
	while true do
		local s, e = string.find(text, needle, at, true)
		if not s then
			return n
		end
		n += 1
		at = (e :: number) + 1
	end
end

local function write(path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(path, text)
end

local function identity(dir: string)
	fixture.git(dir, { "config", "user.name", "c0554-parity" })
	fixture.git(dir, { "config", "user.email", "c0554-parity@example.invalid" })
end

local function copyTooling(top: string, dst: string)
	local cpZn = process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	if not cpZn.ok then
		error(`cp zn failed: {cpZn.stderr}`, 2)
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in { "engine", "lib", "templates", "vendor" } do
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			local cp = process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` })
			if not cp.ok then
				error(`cp {sub} failed: {cp.stderr}`, 2)
			end
		end
	end
	for _, rootFile in { ".luaurc", ".gitignore", "rokit.toml" } do
		if fs.isFile(`{top}/{rootFile}`) then
			process.exec("cp", { `{top}/{rootFile}`, `{dst}/{rootFile}` })
		end
	end
	fs.writeFile(
		`{dst}/z-nile/projects.toml`,
		table.concat({
			"retired = []",
			"",
			"[[project]]",
			'name = "pickman"',
			'root = ".trackers/pickman"',
			"",
			"[[project]]",
			'name = "z-nile"',
			'root = ".trackers/z-nile"',
			"",
		}, "\n")
	)
end

local function baseZnEnv(extraEnv: { [string]: string }?): { [string]: string }
	local env: { [string]: string } = {
		ZN_LIVE = "off",
		ZN_CLI = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
		AC_LIST = "",
	}
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	return env
end

local function runZn(dir: string, args: { string }, extraEnv: { [string]: string }?): fixture.Result
	return fixture.exec(dir, "./zn", args, { env = baseZnEnv(extraEnv) })
end

local function runZnSubdir(
	repoRoot: string,
	subRel: string,
	args: { string },
	extraEnv: { [string]: string }?
): fixture.Result
	fixture.check(repoRoot)
	return process.exec("../zn", args, { cwd = `{repoRoot}/{subRel}`, env = baseZnEnv(extraEnv) })
end

local function issueDoc(id: string, ty: string, slug: string, extra: string, body: string): string
	return table.concat({
		"---",
		`id: {id}`,
		`type: {ty}`,
		`title: Title {id}`,
		`slug: {slug}`,
		extra .. "design: ready",
		"created: 2026-01-01",
		"---",
		"",
		`# {id}: Title {id}`,
		"",
		"## Problem",
		body,
		"",
		"## Solution",
		`Solve {id}.`,
		"",
		"## Design",
		`Design {id}.`,
		"",
		"## Test plan",
		"Mutants: mutants.md",
		"",
		"## Acceptance criteria",
		"### Checked",
		`- AC1: {id} works`,
		"",
	}, "\n")
end

local function raftDoc(id: string, ty: string, slug: string, issues: string, extra: string): string
	return table.concat({
		"---",
		`id: {id}`,
		`type: {ty}`,
		`title: Raft {id}`,
		`slug: {slug}`,
		`issues: [{issues}]`,
		extra .. "design: ready",
		"created: 2026-01-01",
		"---",
		"",
		`# {id}: Raft {id}`,
		"",
		"## Theme",
		`Deliver {id}.`,
		"",
	}, "\n")
end

local function checkSh(id: string): string
	return table.concat({
		"#!/usr/bin/env bash",
		'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
		'A="$HERE/acceptance"',
		`[[ -d $A ]] || A="$PWD/{TA}{id}"`,
		"",
	}, "\n")
end

-- Pure contract hash helper (matching contract.luau without requiring engine Luau).
local function normText(s: string): string
	local n = (string.gsub(s, "\r\n", "\n"))
	n = (string.gsub(n, "\r", "\n"))
	if n ~= "" and string.sub(n, -1) ~= "\n" then
		n ..= "\n"
	end
	return n
end

local function sectionBody(doc: string, heading: string): string
	local lines: { string } = {}
	for line in string.gmatch(doc .. "\n", "(.-)\n") do
		table.insert(lines, line)
	end
	if #lines > 0 and lines[#lines] == "" then
		table.remove(lines)
	end
	local startIdx: number? = nil
	for i, line in lines do
		if line == "## " .. heading then
			startIdx = i
			break
		end
	end
	if not startIdx then
		return ""
	end
	local acc: { string } = {}
	for i = (startIdx :: number) + 1, #lines do
		if string.sub(lines[i], 1, 3) == "## " then
			break
		end
		table.insert(acc, lines[i])
	end
	return table.concat(acc, "\n")
end

local function contractHash(doc: string, check: string, guessesText: string?): (string, string)
	local text = normText(doc)
	local chunks: { string } = {}
	for _, h in { "Problem", "Solution", "Design", "Acceptance criteria", "Test plan" } do
		table.insert(chunks, `## {h}\n{sectionBody(text, h)}`)
	end
	local design = normText(table.concat(chunks, "\n"))
	local checkNorm = normText(check)
	checkNorm = (string.gsub(checkNorm, "/issues/active/", "/issues/"))
	checkNorm = (string.gsub(checkNorm, "/issues/done/", "/issues/"))
	local partList: { { k: string, v: string } } = {
		{ k = "design", v = design },
		{ k = "check.sh", v = checkNorm },
	}
	if guessesText and normText(guessesText) ~= "" then
		table.insert(partList, { k = "guesses", v = normText(guessesText) })
	end
	local blobParts: { string } = {}
	local partStrings: { string } = {}
	for _, p in partList do
		table.insert(blobParts, `{p.k}\n{tostring(#p.v)}\n{p.v}`)
		table.insert(partStrings, `{p.k}={serde.hash("sha256", p.v)}`)
	end
	local fullHash = serde.hash("sha256", table.concat(blobParts, "\n"))
	return fullHash, table.concat(partStrings, ";")
end

local function approvalMd(hash: string, parts: string): string
	return table.concat({
		"# approval",
		"when\twho\thash\tparts",
		`2026-01-01T00:00:00Z\tc0554-parity\t{hash}\t{parts}`,
		"",
	}, "\n")
end

-- Pure raftplan.recordHash helper (matching raftplan.luau without requiring engine Luau).
local function recordHash(id: string, doc: string, check: string?): string
	local kept: { string } = {}
	local inFront, seen = false, 0
	for line in string.gmatch(doc .. "\n", "([^\n]*)\n") do
		if line == "---" and seen < 2 then
			seen += 1
			inFront = seen == 1
			table.insert(kept, line)
		elseif
			inFront
			and (
				string.match(line, "^status:")
				or string.match(line, "^raft:")
				or string.match(line, "^tributary:")
			)
		then
			continue
		else
			table.insert(kept, line)
		end
	end
	local dHash = string.sub(serde.hash("sha256", table.concat(kept, "\n")), 1, 12)
	local rels: { string } = { `{id}.md` }
	local files: { [string]: string } = { [`{id}.md`] = dHash }
	if check ~= nil then
		table.insert(rels, "check.sh")
		files["check.sh"] = check
	end
	table.sort(rels)
	local parts: { string } = {}
	for _, rel in rels do
		local v = files[rel]
		table.insert(parts, `{rel}\0{#v}\0{v}`)
	end
	return string.sub(serde.hash("sha256", table.concat(parts, "\0")), 1, 12)
end

local function freshRepoWithOrigin(base: string, name: string): (string, string, string)
	local sub = `{base}/{name}`
	if fs.isDir(sub) then
		fs.removeDir(sub)
	end
	local seed, origin, main = `{sub}/seed`, `{sub}/origin.git`, `{sub}/main`
	fs.writeDir(seed)
	t.assert(process.exec("git", { "init", "-q", "-b", "main", seed }).ok, "git init seed")
	identity(seed)
	copyTooling(checkout(), seed)
	write(`{seed}/.trackers/next`, "issue 501 a-b-c\nraft 281 a-b-c\n")
	write(`{seed}/pickman/.keep`, "")
	write(
		`{seed}/.trackers/pickman/tributaries.toml`,
		'[[tributary]]\nname = "core"\npurpose = "Core work."\n'
	)
	write(
		`{seed}/.trackers/z-nile/tributaries.toml`,
		'[[tributary]]\nname = "tooling"\npurpose = "Tooling work."\n'
	)
	return seed, origin, main
end

local function finishSeedAndClone(seed: string, origin: string, main: string, commitDate: string?)
	fixture.git(seed, { "add", "-A" })
	local commitEnv: { [string]: string }? = nil
	if commitDate then
		commitEnv = { GIT_AUTHOR_DATE = commitDate, GIT_COMMITTER_DATE = commitDate }
	end
	fixture.git(seed, { "commit", "-qm", "seed" }, { env = commitEnv })
	t.assert(process.exec("git", { "clone", "-q", "--bare", seed, origin }).ok, "clone bare origin")
	t.assert(process.exec("git", { "clone", "-q", origin, main }).ok, "clone main")
	identity(main)
end

local function makeWorktree(main: string, wtPath: string, branch: string)
	fixture.git(main, { "worktree", "add", "-q", "-b", branch, wtPath, "origin/main" })
	identity(wtPath)
end

local function freshBase(): string
	local rel = ".cache/c0554-parity"
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0554 parity-cmds", function(it)
	local base = freshBase()

	it("./zn migrate converts legacy docs and reports odd files", function()
		local seed, origin, main = freshRepoWithOrigin(base, "migrate")
		write(
			`{seed}/.trackers/pickman/issues/f0010/f0010` .. "-valid.md",
			"---\nid: f0010\ntype: feature\ntitle: Valid\nslug:\ncreated: 2026-01-01\n---\n\nbody\n"
		)
		write(`{seed}/.trackers/pickman/issues/f0020/f0020` .. "-bare.md", "plain text with no frontmatter\n")
		write(
			`{seed}/.trackers/pickman/issues/f0030/f0030.md`,
			"---\nid: f0030\ntype: feature\ntitle: New\nslug: kept\n---\n\nbody\n"
		)
		write(
			`{seed}/.trackers/pickman/issues/f0030/f0030` .. "-old.md",
			"---\nid: f0030\ntype: feature\ntitle: Old\n---\n\nbody\n"
		)
		write(
			`{seed}/.trackers/pickman/issues/f0040/f0040` .. "-ignored.md",
			"---\nid: f0040\ntype: feature\ntitle: Keep\nslug: keepme\ncreated: 2026-01-01\n---\n\nbody\n"
		)
		finishSeedAndClone(seed, origin, main)

		-- Refuses in main checkout when origin exists.
		local rMain = runZn(main, { "migrate" })
		t.expect(rMain.ok).toBe(false)
		t.expect(has(rMain.stderr, "worktree")).toBe(true)

		-- Run from subdirectory `<wt>/pickman` to verify repo-root anchoring (F4).
		local wt = `{base}/migrate/wt`
		makeWorktree(main, wt, "mig-branch")
		local r = runZnSubdir(wt, "pickman", { "migrate" })
		t.expect(r.ok).toBe(false)
		t.expect(r.code).toBe(1)
		t.expect(has(r.stderr, "no frontmatter")).toBe(true)
		t.expect(has(r.stderr, "ambiguous documents")).toBe(true)
		t.expect(has(r.stdout, "f0010.md")).toBe(true)
		t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/f0010/f0010.md`)).toBe(true)
		t.expect(has(fs.readFile(`{wt}/.trackers/pickman/issues/f0010/f0010.md`), "slug: valid\n")).toBe(true)
		t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/f0040/f0040.md`)).toBe(true)
		t.expect(has(fs.readFile(`{wt}/.trackers/pickman/issues/f0040/f0040.md`), "slug: keepme\n"))
			.toBe(true)
		t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/f0020/f0020` .. "-bare.md")).toBe(true)
		t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/f0020/f0020.md`)).toBe(false)
	end)

	it(
		"./zn renumber handles explicit, auto, by-dir duplicate, KeepRecords, and subdirectory modes",
		function()
			local seed, origin, main = freshRepoWithOrigin(base, "renumber")
			local doc10 = issueDoc("c0010", "chore", "alpha", "raft: R0020\n", "See c0010 and R0020.")
			local chk10 = checkSh("c0010")
			local h10, p10 = contractHash(doc10, chk10, nil)
			local g10 = recordHash("c0010", doc10, chk10)
			local oldCodePatch = "patch " .. string.rep("c", 40)
			write(`{seed}/.trackers/pickman/issues/c0010/c0010.md`, doc10)
			write(`{seed}/.trackers/pickman/issues/c0010/check.sh`, chk10)
			write(`{seed}/.trackers/pickman/issues/c0010/approval.md`, approvalMd(h10, p10))
			write(
				`{seed}/.trackers/pickman/issues/c0010/rework.md`,
				table.concat({
					"# rework",
					"",
					"## W1 (design, 2026-01-01T00:00:00Z)",
					"- guess: none",
					`- rejected: {h10}`,
					"- owner: revise design",
					"",
					"## W2 (code, 2026-01-01T01:00:00Z)",
					"- guess: none",
					`- rejected: {oldCodePatch}`,
					"- owner: revise code",
					"",
				}, "\n")
			)
			write(
				`{seed}/.trackers/pickman/rafts/R0020/R0020.md`,
				raftDoc("R0020", "chore", "raft-a", "c0010", `grouped: [c0010@{g10}]\n`)
			)
			write(
				`{seed}/.trackers/pickman/rafts/R0020/design-review-001.md`,
				`# Review 001\nGrouped: c0010@{g10}\nVerdict: approve\n`
			)
			write(`{seed}/.trackers/pickman/rafts/R0020/stream-review-c0010-001.md`, "# stream c0010\n")
			write(
				`{seed}/.trackers/z-nile/issues/c0050/c0050.md`,
				issueDoc(
					"c0050",
					"chore",
					"ref-alpha",
					"depends_on: [c0010]\n",
					"Depends on c0010 (not c00100)."
				)
			)
			finishSeedAndClone(seed, origin, main)

			-- Refuses in main checkout.
			local rMain = runZn(main, { "renumber", "c0010", "c0011" })
			t.expect(rMain.ok).toBe(false)
			t.expect(has(rMain.stderr, "worktree")).toBe(true)

			local wt = `{base}/renumber/wt`
			makeWorktree(main, wt, "renum-branch")

			-- Prefix mismatch and malformed 4-digit <new> ID refusals (F4).
			local rPrefix = runZn(wt, { "renumber", "c0010", "f0011" })
			t.expect(rPrefix.ok).toBe(false)
			t.expect(has(rPrefix.stderr, "same type prefix")).toBe(true)

			for _, badId in { "c99", "c00100" } do
				local rBad = runZn(wt, { "renumber", "c0010", badId }, { PICKMAN_PUBLISH = "0" })
				t.expect(rBad.ok).toBe(false)
				t.expect(has(rBad.stderr, "not a tracker id:")).toBe(true)
			end

			-- Explicit renumber moves folder, doc, stream review, cross-root refs, and reseals KeepRecords (F6).
			local rExp = runZn(wt, { "renumber", "c0010", "c0012" }, { PICKMAN_PUBLISH = "0" })
			t.assert(rExp.ok, `renumber c0010 c0012 failed: {rExp.stderr}{rExp.stdout}`)
			t.expect(trim(rExp.stdout)).toBe("c0010 -> c0012")
			t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/c0012/c0012.md`)).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/pickman/rafts/R0020/stream-review-c0012-001.md`)).toBe(true)
			local cross = fs.readFile(`{wt}/.trackers/z-nile/issues/c0050/c0050.md`)
			t.expect(has(cross, "depends_on: [c0012]")).toBe(true)
			t.expect(has(cross, "c00100")).toBe(true)

			-- Verify KeepRecords resealed approval.md, design rework.md (not code), raft grouped:, and review Grouped:.
			local newDoc12 = fs.readFile(`{wt}/.trackers/pickman/issues/c0012/c0012.md`)
			local newChk12 = fs.readFile(`{wt}/.trackers/pickman/issues/c0012/check.sh`)
			local h12 = contractHash(newDoc12, newChk12, nil)
			local g12 = recordHash("c0012", newDoc12, newChk12)
			t.expect(h12 ~= h10).toBe(true)
			t.expect(has(fs.readFile(`{wt}/.trackers/pickman/issues/c0012/approval.md`), h12)).toBe(true)
			local rw12 = fs.readFile(`{wt}/.trackers/pickman/issues/c0012/rework.md`)
			local w1Part, w2Part = string.match(rw12, "^(.-)(## W2 %(code,.*)$")
			t.assert(w1Part ~= nil and w2Part ~= nil, "missing W1/W2 split in rework.md")
			t.expect(has(w1Part :: string, h12)).toBe(true)
			t.expect(has(w2Part :: string, oldCodePatch)).toBe(true)
			t.expect(has(w2Part :: string, h12)).toBe(false)
			t.expect(has(fs.readFile(`{wt}/.trackers/pickman/rafts/R0020/R0020.md`), `c0012@{g12}`))
				.toBe(true)
			t.expect(
				has(fs.readFile(`{wt}/.trackers/pickman/rafts/R0020/design-review-001.md`), `c0012@{g12}`)
			)
				.toBe(true)

			-- Auto-renumber uses counter (501) when offline.
			local rAuto = runZn(wt, { "renumber", "c0012" }, { PICKMAN_PUBLISH = "0" })
			t.expect(rAuto.ok).toBe(true)
			t.expect(trim(rAuto.stdout)).toBe("c0012 -> c0501")
			t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/c0501/c0501.md`)).toBe(true)

			-- Duplicate ID in done/ and backlog: bare id refuses; done/ dir refuses; by-dir from subdirectory succeeds (F4).
			write(
				`{wt}/.trackers/pickman/issues/done/c0501/c0501.md`,
				issueDoc("c0501", "chore", "done-copy", "", "Done copy c0501.")
			)
			local rDup = runZn(wt, { "renumber", "c0501", "c0502" }, { PICKMAN_PUBLISH = "0" })
			t.expect(rDup.ok).toBe(false)
			t.expect(has(rDup.stderr, "duplicate id")).toBe(true)

			local rDone = runZn(
				wt,
				{ "renumber", ".trackers/pickman/issues/done/c0501", "c0502" },
				{ PICKMAN_PUBLISH = "0" }
			)
			t.expect(rDone.ok).toBe(false)
			t.expect(has(rDone.stderr, "is done")).toBe(true)

			local rDir = runZnSubdir(
				wt,
				"pickman",
				{ "renumber", ".trackers/pickman/issues/c0501", "c0502" },
				{ PICKMAN_PUBLISH = "0" }
			)
			t.expect(rDir.ok).toBe(true)
			t.expect(trim(rDir.stdout)).toBe("c0501 -> c0502")
			t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/c0502/c0502.md`)).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/done/c0501/c0501.md`)).toBe(true)
		end
	)

	it("./zn compact renumbers collisions, reseals records, and guards busy branches", function()
		local seed, origin, main = freshRepoWithOrigin(base, "compact")
		write(`{seed}/z-nile/templates/issue/example.md`, "Template keeps c0010 and f0001.\n")
		-- Unmigrated legacy z-nile/next (no .trackers/next yet) so compact migrates it and writes tombstone.
		fs.removeFile(`{seed}/.trackers/next`)
		write(`{seed}/z-nile/next`, "issue 501 a-b-c\nraft 281 a-b-c\n")

		-- c0001: standing "holds" approval.
		local doc1 = issueDoc("c0001", "chore", "c1", "", "Ref c0010.")
		local chk1 = checkSh("c0001")
		local h1, p1 = contractHash(doc1, chk1, nil)
		write(`{seed}/.trackers/pickman/issues/c0001/c0001.md`, doc1)
		write(`{seed}/.trackers/pickman/issues/c0001/check.sh`, chk1)
		write(`{seed}/.trackers/pickman/issues/c0001/approval.md`, approvalMd(h1, p1))

		-- f0001: standing "guesses" approval (approved without guesses, then guesses.md added -> only guesses changed).
		local docF1 = issueDoc("f0001", "feature", "f1", "", "Ref f0002.")
		local chkF1 = checkSh("f0001")
		local hF1NoG, pF1NoG = contractHash(docF1, chkF1, nil)
		write(`{seed}/.trackers/pickman/issues/f0001/f0001.md`, docF1)
		write(`{seed}/.trackers/pickman/issues/f0001/check.sh`, chkF1)
		write(`{seed}/.trackers/pickman/issues/f0001/approval.md`, approvalMd(hF1NoG, pF1NoG))
		write(
			`{seed}/.trackers/pickman/issues/f0001/guesses.md`,
			"# guesses\n- G1 (design, 2026-01-01): open Chose: x Why: y\n"
		)

		-- f0002: "stale" approval (bogus hash must stay stale after compaction).
		local docF2 = issueDoc("f0002", "feature", "f2", "", "Body f0002.")
		local chkF2 = checkSh("f0002")
		local staleHash = string.rep("0", 64)
		write(`{seed}/.trackers/pickman/issues/f0002/f0002.md`, docF2)
		write(`{seed}/.trackers/pickman/issues/f0002/check.sh`, chkF2)
		write(
			`{seed}/.trackers/pickman/issues/f0002/approval.md`,
			approvalMd(staleHash, `design={staleHash};check.sh={staleHash}`)
		)

		-- done c0010 + R0020 with promoted spec.
		write(
			`{seed}/.trackers/pickman/issues/done/c0010/c0010.md`,
			issueDoc("c0010", "chore", "c10", "raft: R0020\n", "See c0010 and R0020.")
		)
		write(`{seed}/.trackers/pickman/issues/done/c0010/check.sh`, checkSh("c0010"))
		write(`{seed}/pickman/{TA}c0010/sample.spec.luau`, "-- spec c0010\n")
		write(
			`{seed}/.trackers/pickman/rafts/done/R0020/R0020.md`,
			raftDoc("R0020", "chore", "r20", "c0010", "")
		)
		finishSeedAndClone(seed, origin, main)

		-- Push a busy branch that touches a project root.
		local busyWt = `{base}/compact/wt-busy`
		makeWorktree(main, busyWt, "busy-prep")
		write(
			`{busyWt}/.trackers/pickman/issues/c0099/c0099.md`,
			issueDoc("c0099", "chore", "c99", "", "busy")
		)
		fixture.git(busyWt, { "add", "-A" })
		fixture.git(busyWt, { "commit", "-qm", "busy" })
		fixture.git(busyWt, { "push", "-q", "-u", "origin", "busy-prep" })

		local wt = `{base}/compact/wt-compact`
		makeWorktree(main, wt, "compact-run")

		-- Without --force, busy branch blocks compaction.
		local rBlocked = runZn(wt, { "compact" })
		t.expect(rBlocked.ok).toBe(false)
		t.expect(has(rBlocked.stderr, "busy-prep")).toBe(true)

		-- With --force from subdirectory `<wt>/pickman`, compaction succeeds and reseals records (F4, F6).
		local rOk = runZnSubdir(wt, "pickman", { "compact", "--force" })
		t.assert(rOk.ok, `compact --force failed ({rOk.code}): {rOk.stderr}{rOk.stdout}`)
		t.expect(has(rOk.stdout, "compacted 4 issues and 1 rafts")).toBe(true)
		t.expect(has(rOk.stdout, "in flight:")).toBe(true)
		t.expect(fs.isFile(`{wt}/.trackers/compaction.txt`)).toBe(true)
		t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/done/c0004/c0004.md`)).toBe(true)
		t.expect(fs.isFile(`{wt}/pickman/{TA}c0004/sample.spec.luau`)).toBe(true)
		t.expect(fs.isFile(`{wt}/.trackers/pickman/rafts/done/R0001/R0001.md`)).toBe(true)
		t.expect(has(fs.readFile(`{wt}/z-nile/templates/issue/example.md`), "c0010 and f0001")).toBe(true)
		t.expect(has(fs.readFile(`{wt}/z-nile/next`), "moved to .trackers/next")).toBe(true)
		t.expect(has(fs.readFile(`{wt}/.trackers/next`), "issue 5 ")).toBe(true)
		t.expect(has(fs.readFile(`{wt}/.trackers/next`), "raft 2 ")).toBe(true)
		t.expect(fixture.git(wt, { "log", "-1", "--format=%s" })).toBe("tracker: compact ids")

		-- Check KeepRecords outcomes: c0001 ("holds") resealed; f0001->f0002 ("guesses") resealed without guesses; f0002->f0003 ("stale") untouched.
		local c1DocNow = fs.readFile(`{wt}/.trackers/pickman/issues/c0001/c0001.md`)
		local c1ChkNow = fs.readFile(`{wt}/.trackers/pickman/issues/c0001/check.sh`)
		local c1HashNow = contractHash(c1DocNow, c1ChkNow, nil)
		t.expect(has(fs.readFile(`{wt}/.trackers/pickman/issues/c0001/approval.md`), c1HashNow)).toBe(true)

		local f2DocNow = fs.readFile(`{wt}/.trackers/pickman/issues/f0002/f0002.md`)
		local f2ChkNow = fs.readFile(`{wt}/.trackers/pickman/issues/f0002/check.sh`)
		local _, f2PartsNoG = contractHash(f2DocNow, f2ChkNow, nil)
		local f2HashWithG =
			contractHash(f2DocNow, f2ChkNow, fs.readFile(`{wt}/.trackers/pickman/issues/f0002/guesses.md`))
		local f2App = fs.readFile(`{wt}/.trackers/pickman/issues/f0002/approval.md`)
		-- "guesses" standing preserves last.hash (hF1NoG) while updating design/check.sh part hashes and leaving guesses unapproved.
		t.expect(has(f2App, hF1NoG)).toBe(true)
		t.expect(has(f2App, f2PartsNoG)).toBe(true)
		t.expect(has(f2App, f2HashWithG)).toBe(false)

		local f3App = fs.readFile(`{wt}/.trackers/pickman/issues/f0003/approval.md`)
		t.expect(has(f3App, staleHash)).toBe(true)
	end)

	it(
		"./zn remap remaps in-flight branches, unites provenance, and rolls back cleanly on failures",
		function()
			local seed, origin, main = freshRepoWithOrigin(base, "remap")
			write(
				`{seed}/.trackers/pickman/issues/c0010/c0010.md`,
				issueDoc("c0010", "chore", "shared", "", "Shared body.")
			)
			write(
				`{seed}/.trackers/pickman/issues/c0010/provenance.md`,
				"# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | confirmed | human:seed | a=1 |\n"
			)
			finishSeedAndClone(seed, origin, main)

			local preCompactSha = fixture.git(main, { "rev-parse", "origin/main" })

			-- In-flight branch adds a new issue and appends a provenance row to c0010.
			local branchWt = `{base}/remap/wt-branch`
			makeWorktree(main, branchWt, "inflight-b")
			write(
				`{branchWt}/.trackers/pickman/issues/c0090/c0090.md`,
				issueDoc("c0090", "chore", "only-branch", "depends_on: [c0010]\n", "Refs c0010.")
			)
			write(
				`{branchWt}/.trackers/pickman/issues/c0010/provenance.md`,
				fs.readFile(`{branchWt}/.trackers/pickman/issues/c0010/provenance.md`)
					.. "| 2026-01-02 00:00 | ranked | human:branch | b=2 |\n"
			)
			fixture.git(branchWt, { "add", "-A" })
			fixture.git(branchWt, { "commit", "-qm", "branch work" })
			fixture.git(branchWt, { "push", "-q", "-u", "origin", "inflight-b" })

			-- Before compaction, remap refuses (no map on origin/main).
			local rNoMap = runZn(branchWt, { "remap" }, { PICKMAN_PUBLISH = "0" })
			t.expect(rNoMap.ok).toBe(false)
			t.expect(has(rNoMap.stderr, "nothing was compacted")).toBe(true)

			-- Compact on main and append another provenance row to compacted c0001.
			local compactWt = `{base}/remap/wt-compact`
			makeWorktree(main, compactWt, "compact-m")
			local rComp = runZn(compactWt, { "compact", "--force" })
			t.assert(
				rComp.ok,
				`compact --force in remap test failed ({rComp.code}): {rComp.stderr}{rComp.stdout}`
			)
			fixture.git(compactWt, { "push", "-q", "origin", "HEAD:main" })
			write(
				`{compactWt}/.trackers/pickman/issues/c0001/provenance.md`,
				fs.readFile(`{compactWt}/.trackers/pickman/issues/c0001/provenance.md`)
					.. "| 2026-01-03 00:00 | unblocked | human:main | m=3 |\n"
			)
			fixture.git(compactWt, { "add", "-A" })
			fixture.git(compactWt, { "commit", "-qm", "main provenance" })
			fixture.git(compactWt, { "push", "-q", "origin", "HEAD:main" })

			-- Plant symlink trap at the legacy remap-base path: remap must not touch it.
			local victim = `{base}/remap/victim`
			local trapName = "tracker-remap" .. "-base"
			fs.writeDir(victim)
			fs.writeDir(`{branchWt}/.cache`)
			t.expect(process.exec("ln", { "-s", victim, `{branchWt}/.cache/{trapName}` }).ok).toBe(true)

			local rRemap = runZn(branchWt, { "remap" }, { PICKMAN_PUBLISH = "0" })
			t.assert(rRemap.ok, `remap failed: {rRemap.stderr}{rRemap.stdout}`)
			t.expect(#fs.readDir(victim)).toBe(0)
			t.expect(has(rRemap.stdout, "c0010 -> c0001")).toBe(true)
			t.expect(has(rRemap.stdout, "c0090 -> c0002")).toBe(true)
			t.expect(fixture.git(branchWt, { "log", "-1", "--format=%s" }))
				.toBe("Merge origin/main after remap")
			local prov = fs.readFile(`{branchWt}/.trackers/pickman/issues/c0001/provenance.md`)
			t.expect(has(prov, "human:seed")).toBe(true)
			t.expect(has(prov, "human:main")).toBe(true)
			t.expect(has(prov, "human:branch")).toBe(true)

			-- Second remap refuses cleanly.
			local rAgain = runZn(branchWt, { "remap" }, { PICKMAN_PUBLISH = "0" })
			t.expect(rAgain.ok).toBe(false)
			t.expect(has(rAgain.stderr, "already")).toBe(true)

			-- Failure rollback 1: post-remap audit failure resets --hard HEAD with nothing committed (F6).
			local badAuditWt = `{base}/remap/wt-badaudit`
			fixture.git(main, { "worktree", "add", "-q", "-b", "badaudit-b", badAuditWt, preCompactSha })
			identity(badAuditWt)
			write(
				`{badAuditWt}/.trackers/pickman/issues/c0091/c0091.md`,
				issueDoc("c9999", "chore", "mismatch", "", "Mismatched id.")
			)
			fixture.git(badAuditWt, { "add", "-A" })
			fixture.git(badAuditWt, { "commit", "-qm", "broken doc" })
			local badHeadBefore = fixture.git(badAuditWt, { "rev-parse", "HEAD" })
			local rBadAudit = runZn(badAuditWt, { "remap" }, { PICKMAN_PUBLISH = "0" })
			t.expect(rBadAudit.ok).toBe(false)
			t.expect(has(rBadAudit.stderr, "fails the audit")).toBe(true)
			t.expect(fixture.git(badAuditWt, { "rev-parse", "HEAD" })).toBe(badHeadBefore)
			t.expect(fixture.git(badAuditWt, { "status", "--porcelain" })).toBe("")

			-- Failure rollback 2: non-provenance merge conflict removes scratch worktree and leaves index clean (F6).
			local conflictWt = `{base}/remap/wt-conflict`
			fixture.git(main, { "worktree", "add", "-q", "-b", "conflict-b", conflictWt, preCompactSha })
			identity(conflictWt)
			write(
				`{conflictWt}/.trackers/pickman/issues/c0010/c0010.md`,
				issueDoc("c0010", "chore", "shared", "", "Branch conflicting body.")
			)
			fixture.git(conflictWt, { "add", "-A" })
			fixture.git(conflictWt, { "commit", "-qm", "branch conflict" })
			write(
				`{compactWt}/.trackers/pickman/issues/c0001/c0001.md`,
				issueDoc("c0001", "chore", "shared", "", "Main conflicting body.")
			)
			fixture.git(compactWt, { "add", "-A" })
			fixture.git(compactWt, { "commit", "-qm", "main conflict" })
			fixture.git(compactWt, { "push", "-q", "origin", "HEAD:main" })

			local rConf = runZn(conflictWt, { "remap" }, { PICKMAN_PUBLISH = "0" })
			t.expect(rConf.ok).toBe(false)
			t.expect(fixture.git(conflictWt, { "status", "--porcelain" })).toBe("")
			t.expect(has(fixture.git(main, { "worktree", "list", "--porcelain" }), trapName)).toBe(false)
		end
	)

	it(
		"./zn board and ./zn sync write identical HTML, refresh live facts once in main checkout, and honor subdirectory --out rules",
		function()
			local seed, origin, main = freshRepoWithOrigin(base, "board")
			write(
				`{seed}/.trackers/pickman/issues/f0001/f0001.md`,
				issueDoc("f0001", "feature", "open-one", "tributary: core\n", "Open feature body.")
			)
			-- Seed BOTH spend.md AND spend.d/host.tsv to verify spend.md-only stats vs spend.d worker provenance (F6).
			write(
				`{seed}/.trackers/pickman/issues/f0001/spend.md`,
				table.concat({
					"# Spend: f0001",
					"",
					"| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens | model |",
					"|---|---|---|---|---|---|---|---|---|---|",
					"| 1 | 2026-01-10 10:00 | abcdef1 | 10 | 2 | 5 | explicit | build | 100 | claude-opus |",
					"",
				}, "\n")
			)
			write(
				`{seed}/.trackers/pickman/issues/f0001/spend.d/host-11111111.tsv`,
				table.concat({
					"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured",
					"2026-01-11 10:00\tabcdef2\t99\t0\tdeliver\t999\tgemini-pro\t1.0\t0.5\t0.5\t\t",
					"",
				}, "\n")
			)
			write(
				`{seed}/.trackers/pickman/issues/c0002/c0002.md`,
				issueDoc(
					"c0002",
					"chore",
					"closed-one",
					"status: closed-amber-otter-lynx\nwont_do: obsolete\n",
					"Closed chore body."
				)
			)
			write(
				`{seed}/.trackers/pickman/rafts/retired/R0001/R0001.md`,
				raftDoc("R0001", "chore", "ret-raft", "", "retired: R0002\n")
			)
			finishSeedAndClone(seed, origin, main, "2026-01-15T12:00:00Z")

			local outHtml = `{base}/board/out.html`
			-- Refusals: --open + -O, --out starting with -, positional arg.
			local rContra = runZn(main, { "board", "--open", "-O", "--out", outHtml })
			t.expect(rContra.ok).toBe(false)
			t.expect(has(rContra.stderr, "-O")).toBe(true)
			t.expect(fs.isFile(outHtml)).toBe(false)

			local rBadOut = runZn(main, { "board", "--out", "-nope", "-O" })
			t.expect(rBadOut.ok).toBe(false)
			t.expect(has(rBadOut.stderr, "usage: board")).toBe(true)

			local rPos = runZn(main, { "board", "extra", "-O", "--out", outHtml })
			t.expect(rPos.ok).toBe(false)

			-- Stub opener bin prepended to PATH so tests/run's open guard is never tripped.
			local stubBin = `{base}/board/bin`
			local openLog = `{base}/board/open.log`
			fs.writeDir(stubBin)
			for _, opener in { "open", "xdg-open" } do
				fs.writeFile(`{stubBin}/{opener}`, `#!/bin/sh\necho "$@" >> "{openLog}"\nexit 0\n`)
				process.exec("chmod", { "+x", `{stubBin}/{opener}` })
			end
			local pathWithStub = `{stubBin}:{process.env.PATH or ""}`

			-- -O writes page, prints exact path, does not invoke opener.
			local rNoOpen = runZn(main, { "board", "-O", "--out", outHtml }, { PATH = pathWithStub })
			t.assert(rNoOpen.ok, `board -O failed: {rNoOpen.stderr}{rNoOpen.stdout}`)
			t.expect(trim(rNoOpen.stdout)).toBe(outHtml)
			t.expect(fs.isFile(outHtml)).toBe(true)
			t.expect(fs.isFile(openLog)).toBe(false)

			local html = fs.readFile(outHtml)
			t.expect(has(html, "f0001")).toBe(true)
			t.expect(has(html, "c0002")).toBe(false)
			t.expect(has(html, "R0001")).toBe(false)
			t.expect(has(html, "sourceMappingURL")).toBe(false)
			local jsonStart = string.find(html, '{"asOf":', 1, true)
			t.assert(jsonStart ~= nil, "embedded board model JSON not found")
			local scriptEnd = string.find(html, "</script>", jsonStart :: number, true)
			t.assert(scriptEnd ~= nil, "embedded script end tag not found")
			local modelJson = trim(string.sub(html, jsonStart :: number, (scriptEnd :: number) - 1))
			t.expect(has(modelJson, ":null")).toBe(false)
			local decoded = serde.decode("json", modelJson)
			t.expect(decoded.initialView).toBe("flow")
			t.expect(#decoded.issues).toBe(1)
			t.expect(decoded.issues[1].id).toBe("f0001")
			-- spend.md-only rule (F6): issue.spend.tokens is 100 (from spend.md), never 1099 (+999 from spend.d).
			t.expect(decoded.issues[1].spend.tokens).toBe(100)

			-- Deterministic byte-for-byte HTML parity against Luau when ZN_GO_BIN is set and board.luau exists (F6).
			if (process.env.ZN_GO_BIN or "") ~= "" and fs.isFile(`{checkout()}/z-nile/engine/board.luau`) then
				local luauHtmlPath = `{base}/board/luau-ref.html`
				local rLuau = runZn(
					main,
					{ "board", "-O", "--out", luauHtmlPath },
					{ PATH = pathWithStub, ZN_GO_BIN = "" }
				)
				t.assert(rLuau.ok, `luau reference board -O failed: {rLuau.stderr}`)
				t.expect(html).toBe(fs.readFile(luauHtmlPath))
			end

			-- Subdirectory invocation from `<main>/pickman` (F4):
			-- (a) default board output writes under `<main>`, NOT `<main>/pickman`.
			local defaultBoardRel = "." .. "cache/board.html"
			local rSubDef = runZnSubdir(main, "pickman", { "board", "-O" }, { PATH = pathWithStub })
			t.assert(rSubDef.ok, `subdir board -O failed: {rSubDef.stderr}`)
			t.expect(trim(rSubDef.stdout)).toBe(`{main}/{defaultBoardRel}`)
			t.expect(fs.isFile(`{main}/{defaultBoardRel}`)).toBe(true)
			t.expect(fs.isFile(`{main}/pickman/{defaultBoardRel}`)).toBe(false)
			-- (b) `./-dash.html` writes to `<main>/-dash.html` and prints `<main>/./-dash.html`.
			local rSubDash = runZnSubdir(
				main,
				"pickman",
				{ "board", "-O", "--out", "./-dash.html" },
				{ PATH = pathWithStub }
			)
			t.assert(rSubDash.ok, `subdir board ./-dash.html failed: {rSubDash.stderr}`)
			t.expect(trim(rSubDash.stdout)).toBe(`{main}/./-dash.html`)
			t.expect(fs.isFile(`{main}/-dash.html`)).toBe(true)

			-- Main-checkout live-fact refresh for BOTH `board -O` and `sync` (F1, F6):
			local liveDir = `{base}/board/live`
			local pokeLog = `{base}/board/pokes.log`
			local liveStub = `{base}/board/znlive-stub`
			fs.writeFile(liveStub, `#!/bin/sh\necho "$@" >> "{pokeLog}"\nexit 3\n`)
			process.exec("chmod", { "+x", liveStub })
			local liveEnv =
				{ PATH = pathWithStub, ZN_LIVE = "", ZN_LIVE_DIR = liveDir, ZN_LIVE_BIN = liveStub }

			local rLive1 = runZn(main, { "board", "-O", "--out", outHtml }, liveEnv)
			t.assert(rLive1.ok, `board -O with ZN_LIVE_DIR failed: {rLive1.stderr}`)
			t.expect(fs.isFile(`{liveDir}/approvals.json`)).toBe(true)
			t.expect(fs.isFile(`{liveDir}/themes.json`)).toBe(true)
			t.expect(fs.isFile(`{liveDir}/units.json`)).toBe(true)
			local unitsBefore = serde.decode("json", fs.readFile(`{liveDir}/units.json`))
			local log1 = fs.readFile(pokeLog)
			t.expect(countOccurrences(log1, "--reason themes")).toBe(1)
			t.expect(countOccurrences(log1, "--reason units")).toBe(1)

			-- Second unchanged `board -O` must NOT rewrite or poke units.json.
			local rLive2 = runZn(main, { "board", "-O", "--out", outHtml }, liveEnv)
			t.assert(rLive2.ok, `second board -O with ZN_LIVE_DIR failed: {rLive2.stderr}`)
			local unitsAfter = serde.decode("json", fs.readFile(`{liveDir}/units.json`))
			t.expect(unitsAfter.at).toBe(unitsBefore.at)
			local log2 = fs.readFile(pokeLog)
			t.expect(countOccurrences(log2, "--reason units")).toBe(1)

			-- Linked worktree `board -O` must NOT write live facts.
			local wtBoard = `{base}/board/wt-board`
			makeWorktree(main, wtBoard, "wt-board-b")
			local wtLiveDir = `{base}/board/wt-live`
			local rWtBoard = runZn(
				wtBoard,
				{ "board", "-O", "--out", `{base}/board/wt-out.html` },
				{ PATH = pathWithStub, ZN_LIVE = "", ZN_LIVE_DIR = wtLiveDir, ZN_LIVE_BIN = liveStub }
			)
			t.assert(rWtBoard.ok, `worktree board -O failed: {rWtBoard.stderr}`)
			t.expect(fs.isFile(`{wtLiveDir}/themes.json`)).toBe(false)
			t.expect(fs.isFile(`{wtLiveDir}/units.json`)).toBe(false)

			-- Main-checkout `./zn sync` writes the default board HTML, `approvals.json`, `themes.json`, AND `units.json`
			-- once, and skips rewriting `units.json` on an unchanged second `sync` (F1).
			local syncLiveDir = `{base}/board/sync-live`
			local syncPokeLog = `{base}/board/sync-pokes.log`
			local syncLiveStub = `{base}/board/znlive-sync-stub`
			fs.writeFile(syncLiveStub, `#!/bin/sh\necho "$@" >> "{syncPokeLog}"\nexit 3\n`)
			process.exec("chmod", { "+x", syncLiveStub })
			local syncEnv = {
				PATH = pathWithStub,
				ZN_LIVE = "",
				ZN_LIVE_DIR = syncLiveDir,
				ZN_LIVE_BIN = syncLiveStub,
			}
			local rSync1 = runZn(main, { "sync" }, syncEnv)
			t.assert(rSync1.ok, `main sync failed: {rSync1.stderr}{rSync1.stdout}`)
			t.expect(fs.isFile(`{syncLiveDir}/approvals.json`)).toBe(true)
			t.expect(fs.isFile(`{syncLiveDir}/themes.json`)).toBe(true)
			t.expect(fs.isFile(`{syncLiveDir}/units.json`)).toBe(true)
			local sLog1 = fs.readFile(syncPokeLog)
			t.expect(countOccurrences(sLog1, "--reason themes")).toBe(1)
			t.expect(countOccurrences(sLog1, "--reason units")).toBe(1)

			local rSync2 = runZn(main, { "sync" }, syncEnv)
			t.assert(rSync2.ok, `second main sync failed: {rSync2.stderr}{rSync2.stdout}`)
			local sLog2 = fs.readFile(syncPokeLog)
			t.expect(countOccurrences(sLog2, "--reason units")).toBe(1)

			-- Default (no -O) invokes opener once with exact printed path.
			local rOpen = runZn(main, { "board", "--out", outHtml }, { PATH = pathWithStub })
			t.expect(rOpen.ok).toBe(true)
			t.expect(trim(rOpen.stdout)).toBe(outHtml)
			t.expect(trim(fs.readFile(openLog))).toBe(outHtml)

			-- Failing opener warns on stderr and still exits 0.
			for _, opener in { "open", "xdg-open" } do
				fs.writeFile(`{stubBin}/{opener}`, "#!/bin/sh\nexit 3\n")
				process.exec("chmod", { "+x", `{stubBin}/{opener}` })
			end
			local rWarn = runZn(main, { "board", "--out", outHtml }, { PATH = pathWithStub })
			t.expect(rWarn.ok).toBe(true)
			t.expect(has(rWarn.stderr, "warning:")).toBe(true)
		end
	)
end)
