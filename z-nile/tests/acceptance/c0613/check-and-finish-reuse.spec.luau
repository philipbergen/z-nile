--!strict
-- c0613 AC2: ./zn check (issue and raft) and z-nile/lib/ac.sh reuse valid item-check receipts across
-- tracker-only commits while running checkpaths lint (invalidating on check.sh, acceptance, dirty tree,
-- or blast-radius edits); ./zn finish computes keys before watchcmd.capture/results.txt, reuses
-- gate-affected receipt in preflight while still running preflight guard specs, reuses finish receipt
-- restoring results.txt on tracker-only reruns, writes atomic finish, item-check, and single-layer
-- gate-affected receipts on clean pass (never forging gate-affected on multi-layer Layer 2+ stacks),
-- and bypasses on ZN_PROOF_CACHE=off.
-- c0524: the Luau proof cache (z-nile/lib/proofcache.luau, `lune run z-nile/proof-cache`) is gone; the fixture's
-- receipts are read and seeded through its own `./zn proof-cache` (the Go command the gate and ac.sh call).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local PREPARED = "prepared-quiet-copper-falcon"
local CAPTURED =
	"## Problem\nRedundant checks run.\n\n## Solution\nReuse proof receipts.\n\n## Acceptance criteria\n- AC1: ok\n"
local REQ = "req" .. "uire"
local ACC_SEG = "tests/" .. "acceptance/"
local GO_PROOF_CACHE = "z-nile/go/internal/cmd/proofcache/cmd.go"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function countLines(path: string, needle: string): number
	if not fs.isFile(path) then
		return 0
	end
	local n = 0
	for line in string.gmatch(fs.readFile(path), "[^\n]+") do
		if has(line, needle) then
			n += 1
		end
	end
	return n
end

local function writeFile(path: string, text: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir and not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	fs.writeFile(path, text)
end

local function copyFromTop(dest: string, rel: string)
	local parent = string.match(`{dest}/{rel}`, "^(.*)/[^/]+$")
	if parent and not fs.isDir(parent) then
		fs.writeDir(parent)
	end
	local r = process.exec("cp", { "-R", `{TOP}/{rel}`, `{dest}/{rel}` })
	t.assert(r.ok, `cp {rel} failed: {r.stderr}`)
end

local function issueDoc(id: string, raft: string, dep: string?): string
	local deps = if dep then `[{dep}]` else "[]"
	return `---\nid: {id}\ntype: chore\ntitle: sample {id}\nslug: sample-{id}\nraft: {raft}\ndepends_on: {deps}\nemergent: false\ndesign: ready\ncreated: 2026-12-15\nstatus: {PREPARED}\n---\n\n# {id}\n\n{CAPTURED}`
end

local function raftDoc(id: string, issues: { string }): string
	local singleLine = if #issues == 1 then "single: true\n" else ""
	return `---\nid: {id}\ntype: chore\ntitle: raft {id}\nslug: raft-{id}\n{singleLine}issues: [{table.concat(
		issues,
		", "
	)}]\ndesign: ready\ncreated: 2026-12-15\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Order & dependencies\n{table.concat(
		issues,
		"\n"
	)}\n`
end

local function stubSpec(name: string, caseName: string, logTag: string?): string
	if logTag then
		return table.concat({
			"--!strict",
			`local fs = {REQ}("@lune/fs")`,
			`local process = {REQ}("@lune/process")`,
			`local t = {REQ}("@tests/lib/t")`,
			`return t.spec("{name}", function(it)`,
			`\tit("{caseName}", function()`,
			`\t\tlocal logPath = process.env.FINISH_LOG`,
			`\t\tif logPath and logPath ~= "" then`,
			`\t\t\tlocal prev = if fs.isFile(logPath) then fs.readFile(logPath) else ""`,
			`\t\t\tfs.writeFile(logPath, prev .. "{logTag}\\n")`,
			`\t\tend`,
			`\t\tt.expect(true).toBe(true)`,
			`\tend)`,
			"end)",
			"",
		}, "\n")
	end
	return `--!strict\nlocal t = {REQ}("@tests/lib/t")\nreturn t.spec("{name}", function(it)\n\tit("{caseName}", function()\n\t\tt.expect(true).toBe(true)\n\tend)\nend)\n`
end

return t.spec("c0613 AC2: zn check and zn finish proof receipt reuse", function(it)
	it(
		"zn check (issue and raft) and ac.sh reuse valid item-check receipts across tracker-only commits while running checkpaths lint and invalidating on check.sh, acceptance, dirty tree, or blast-radius edits",
		function()
			t.assert(fs.isFile(`{TOP}/{GO_PROOF_CACHE}`), `missing {GO_PROOF_CACHE}`)
			local issueCheckSh = table.concat({
				"#!/usr/bin/env bash",
				'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
				'echo "CHECK_RAN" >> "$CHECK_LOG"',
				'check "AC1: ok" true',
				"finish",
				"",
			}, "\n")
			local raftCheckSh = table.concat({
				"#!/usr/bin/env bash",
				'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
				'echo "RAFT_CHECK_RAN" >> "$CHECK_LOG"',
				'check "RC1: ok" true',
				"finish",
				"",
			}, "\n")
			local f = trackerfix.new("c0613-zn-check", {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				["rokit.toml"] = "[tools]\n",
				["pickman/src/a.luau"] = "--!strict\nreturn 1\n",
				[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc("R0010", { "c0010" }),
				[".trackers/pickman/rafts/R0010/check.sh"] = raftCheckSh,
				[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "R0010"),
				[".trackers/pickman/issues/c0010/check.sh"] = issueCheckSh,
				[".trackers/pickman/issues/c0010/acceptance/a.spec.luau"] = "--!strict\nreturn true\n",
			})
			writeFile(f.main .. "/." .. "cache/globalTypes.d.luau", "-- stub defs v1\n")
			trackerfix.trOk(f, f.main, { "ready", "R0010" })
			local wt = trackerfix.trOk(f, f.main, { "worktree", "R0010" })
			trackerfix.trOk(f, wt, { "start", "R0010" })
			local proofDir = `{f.base}/proofs`
			local checkLog = `{f.base}/check.log`
			fs.writeDir(proofDir)
			local env = {
				ZN_PROOF_CACHE_DIR = proofDir,
				CHECK_LOG = checkLog,
			}

			-- 1. Cold zn check c0010 executes check.sh and writes receipt
			fs.writeFile(checkLog, "")
			local cold = trackerfix.tr(f, wt, { "check", "c0010" }, env)
			t.assert(cold.ok, `cold check failed: {cold.stdout}{cold.stderr}`)
			t.expect(countLines(checkLog, "CHECK_RAN")).toBe(1)

			-- 2. Tracker-only commit (review note) -> warm zn check c0010 AND direct bash check.sh (ac.sh) both hit
			writeFile(
				`{wt}/.trackers/pickman/rafts/active/R0010/final-review-001.md`,
				"# Review 001\nVerdict: approve\n"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "tracker-only review" })
			fs.writeFile(checkLog, "")
			local warm = trackerfix.tr(f, wt, { "check", "c0010" }, env)
			t.assert(warm.ok, `warm check failed: {warm.stdout}{warm.stderr}`)
			t.expect(has(warm.stdout, "proof-cache: hit item-check c0010")).toBe(true)
			t.expect(countLines(checkLog, "CHECK_RAN")).toBe(0)

			fs.writeFile(checkLog, "")
			local directWarm = fixture.exec(
				wt,
				"bash",
				{ ".trackers/pickman/issues/active/c0010/check.sh" },
				{ env = env }
			)
			t.assert(directWarm.ok, `direct ac.sh hit failed: {directWarm.stdout}{directWarm.stderr}`)
			t.expect(has(directWarm.stdout, "proof-cache: hit item-check")).toBe(true)
			t.expect(countLines(checkLog, "CHECK_RAN")).toBe(0)

			-- 3. Raft-level zn check R0010 cold -> warm hit across tracker-only commit -> invalidated on blast edit
			fs.writeFile(checkLog, "")
			local raftCold = trackerfix.tr(f, wt, { "check", "R0010" }, env)
			t.assert(raftCold.ok, `raft cold check failed: {raftCold.stdout}{raftCold.stderr}`)
			t.expect(countLines(checkLog, "RAFT_CHECK_RAN")).toBe(1)

			writeFile(`{wt}/.trackers/pickman/rafts/active/R0010/notes.md`, "raft tracker note\n")
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "raft tracker-only commit" })
			fs.writeFile(checkLog, "")
			local raftWarm = trackerfix.tr(f, wt, { "check", "R0010" }, env)
			t.assert(raftWarm.ok, `raft warm check failed: {raftWarm.stdout}{raftWarm.stderr}`)
			t.expect(has(raftWarm.stdout, "proof-cache: hit item-check R0010")).toBe(true)
			t.expect(countLines(checkLog, "RAFT_CHECK_RAN")).toBe(0)

			-- 4. Dirty working tree bypasses warm receipt
			writeFile(`{wt}/pickman/src/dirty.luau`, "--!strict\nreturn 2\n")
			fs.writeFile(checkLog, "")
			local dirty = trackerfix.tr(f, wt, { "check", "c0010" }, env)
			t.assert(dirty.ok, `dirty check failed: {dirty.stdout}{dirty.stderr}`)
			t.expect(countLines(checkLog, "CHECK_RAN")).toBe(1)
			fs.removeFile(`{wt}/pickman/src/dirty.luau`)

			-- 5. Blast-radius edit invalidates both issue and raft receipts
			writeFile(`{wt}/pickman/src/a.luau`, "--!strict\nreturn 2\n")
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "edit src" })
			fs.writeFile(checkLog, "")
			local srcEdit = trackerfix.tr(f, wt, { "check", "c0010" }, env)
			t.assert(srcEdit.ok, `srcEdit check failed: {srcEdit.stdout}{srcEdit.stderr}`)
			t.expect(countLines(checkLog, "CHECK_RAN")).toBe(1)
			local raftInv = trackerfix.tr(f, wt, { "check", "R0010" }, env)
			t.assert(raftInv.ok, `raft invalidated check failed: {raftInv.stdout}{raftInv.stderr}`)
			t.expect(countLines(checkLog, "RAFT_CHECK_RAN")).toBe(1)

			-- 6. Acceptance spec edit invalidates receipt
			writeFile(
				`{wt}/.trackers/pickman/issues/active/c0010/acceptance/a.spec.luau`,
				"--!strict\nreturn false\n"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "edit acceptance" })
			fs.writeFile(checkLog, "")
			local accEdit = trackerfix.tr(f, wt, { "check", "c0010" }, env)
			t.assert(accEdit.ok, `accEdit check failed: {accEdit.stdout}{accEdit.stderr}`)
			t.expect(countLines(checkLog, "CHECK_RAN")).toBe(1)

			-- 7. Broken literal path in check.sh is still caught by checkpaths lint even when warm
			writeFile(
				`{wt}/.trackers/pickman/issues/active/c0010/check.sh`,
				issueCheckSh .. 'cat "src/does-not-exist-anywhere.luau"\n'
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "bad check.sh path" })
			local badLint = trackerfix.tr(f, wt, { "check", "c0010" }, env)
			t.expect(badLint.ok).toBe(false)
			t.expect(has(badLint.stderr, "check.sh lint:")).toBe(true)
		end
	)

	it(
		"zn finish reuses gate-affected receipt in preflight while still running preflight guard specs, reuses finish receipt restoring results.txt on tracker-only reruns, writes atomic finish, item-check, and single-layer gate-affected receipts on clean pass (never forging gate-affected on multi-layer Layer 2+ stacks), and bypasses on ZN_PROOF_CACHE=off",
		function()
			t.assert(fs.isFile(`{TOP}/{GO_PROOF_CACHE}`), `missing {GO_PROOF_CACHE}`)
			local checkSh = table.concat({
				"#!/usr/bin/env bash",
				'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
				'echo "ISSUE_CHECK_RAN" >> "$FINISH_LOG"',
				'check "AC1: ok" true',
				"finish",
				"",
			}, "\n")
			-- c0720 override: satisfy CheckRepoFence's pickman_fence_all check on stub z-nile/check.sh
			local stubGate = table.concat({
				"#!/usr/bin/env bash",
				": pickman_fence_all",
				'echo "GATE_RAN $*" >> "$FINISH_LOG"',
				"exit 0",
				"",
			}, "\n")
			local f = trackerfix.new("c0613-zn-finish", {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				["rokit.toml"] = "[tools]\n",
				["z-nile/check.sh"] = stubGate,
				["pickman/src/a.luau"] = "--!strict\nreturn 1\n",
				["pickman/src/b.luau"] = "--!strict\nreturn 1\n",
				["pickman/tests/unit/a.spec.luau"] = table.concat({
					"--!strict",
					`local fs = {REQ}("@lune/fs")`,
					`local t = {REQ}("@tests/lib/t")`,
					'return t.spec("a", function(it)',
					'\tit("a expects b==1", function()',
					'\t\tlocal bText = fs.readFile("src/b.luau")',
					'\t\tt.expect(string.find(bText, "return 1", 1, true) ~= nil).toBe(true)',
					"\tend)",
					"end)",
					"",
				}, "\n"),
				["pickman/tests/unit/a.watch.txt"] = "pickman/src/a.luau\n",
				["pickman/tests/unit/b.spec.luau"] = stubSpec("b", "b ok"),
				["pickman/tests/unit/b.watch.txt"] = "pickman/src/b.luau\n",
				["z-nile/tests/meta/scanning-loops.spec.luau"] = stubSpec("loops", "loops ok", "GUARD_LOOPS"),
				["z-nile/tests/meta/scanning-loops.watch.txt"] = "z-nile/check.sh\n",
				[`z-nile/{ACC_SEG}c0193/tree.spec.luau`] = stubSpec("tree", "tree ok", "GUARD_TREE"),
				[`z-nile/{ACC_SEG}c0193/watch.txt`] = "z-nile/check.sh\n",
				[`z-nile/{ACC_SEG}c0077/cache-paths.spec.luau`] = stubSpec(
					"cachepaths",
					"cache ok",
					"GUARD_CACHEPATHS"
				),
				[`z-nile/{ACC_SEG}c0077/watch.txt`] = "z-nile/check.sh\n",
				["z-nile/tests/tooling/repo-fence.spec.luau"] = stubSpec("fence", "fence ok", "GUARD_FENCE"),
				["z-nile/tests/tooling/repo-fence.watch.txt"] = "z-nile/check.sh\n",
				[".trackers/pickman/rafts/R0020/R0020.md"] = raftDoc("R0020", { "c0020" }),
				[".trackers/pickman/rafts/R0020/check.sh"] = checkSh,
				[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc("c0020", "R0020"),
				[".trackers/pickman/issues/c0020/check.sh"] = checkSh,
				[".trackers/pickman/issues/c0020/acceptance/a.spec.luau"] = stubSpec("c0020", "case1"),
				-- Multi-layer raft R0025 (Layer 1 c0025, Layer 2 c0026)
				[".trackers/pickman/rafts/R0025/R0025.md"] = raftDoc("R0025", { "c0025", "c0026" }),
				[".trackers/pickman/rafts/R0025/check.sh"] = checkSh,
				[".trackers/pickman/issues/c0025/c0025.md"] = issueDoc("c0025", "R0025"),
				[".trackers/pickman/issues/c0025/check.sh"] = checkSh,
				[".trackers/pickman/issues/c0026/c0026.md"] = issueDoc("c0026", "R0025", "c0025"),
				[".trackers/pickman/issues/c0026/check.sh"] = checkSh,
			})
			for _, rel in
				{
					".luaurc",
					"pickman/.luaurc",
					"pickman/scripts",
					"pickman/tests/run.luau",
					"pickman/tests/lib",
					"z-nile/tests/run.luau",
					"z-nile/tests/lib",
				}
			do
				copyFromTop(f.main, rel)
			end
			-- c0720 override: drop stub z-nile/check.sh entries from copied cachepaths.luau and filter
			-- fencerules.ALLOWED to files present in f.main so in-process Go preflight guards match the fixture
			local cpPath = `{f.main}/z-nile/tests/lib/cachepaths.luau`
			local cpStripped = string.gsub(fs.readFile(cpPath), '\n\t%["z%-nile/check%.sh"%] = %b{},', "")
			writeFile(cpPath, cpStripped)
			local frPath = `{f.main}/z-nile/tests/lib/fencerules.luau`
			local frText = fs.readFile(frPath)
			frText = string.gsub(
				frText,
				"return fencerules\n$",
				"for k in table.clone(ALLOWED) do\n"
					.. "\tif k ~= 'z-nile/check.sh' and k ~= 'z-nile/lib/ac.sh'\n"
					.. "\t\tand k ~= 'z-nile/tests/lib/fixture.luau'\n"
					.. "\t\tand k ~= 'z-nile/tests/lib/fakecli.luau'\n"
					.. "\t\tand k ~= 'z-nile/tests/lib/cachepaths.luau'\n"
					.. "\t\tand k ~= 'scripts/hooks/post-steps.sh' then\n"
					.. "\t\tALLOWED[k] = nil\n"
					.. "\tend\n"
					.. "end\n"
					.. "return fencerules\n"
			)
			writeFile(frPath, frText)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-q", "-m", "seed runners" })
			fixture.git(f.main, { "push", "-q", "origin", "main" })
			writeFile(f.main .. "/." .. "cache/globalTypes.d.luau", "-- stub defs v1\n")

			trackerfix.trOk(f, f.main, { "ready", "R0020" })
			local wt = trackerfix.trOk(f, f.main, { "worktree", "R0020" })
			trackerfix.trOk(f, wt, { "start", "R0020" })

			-- Commit code change on Layer 1 rooted directly at merge-base(HEAD, main)
			writeFile(`{wt}/pickman/src/a.luau`, "--!strict\nreturn 2\n")
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "c0020 work" })

			local proofDir = `{f.base}/proofs`
			local finishLog = `{f.base}/finish.log`
			fs.writeDir(proofDir)
			local env = {
				ZN_PROOF_CACHE_DIR = proofDir,
				FINISH_LOG = finishLog,
				PICKMAN_PREFLIGHT = "1",
				PICKMAN_DONE_GATE = "1",
			}

			-- 1. Seed a matching pre-finish gate-affected receipt and verify zn finish preflight reuses it
			-- to skip `check.sh --static` and `watch-check` while STILL running all 4 preflight guard specs
			local chk = trackerfix.tr(f, wt, { "proof-cache", "check-gate", "--projects", "pickman" }, env)
			t.assert(chk.ok, `proof-cache check-gate failed: {chk.stdout}{chk.stderr}`)
			local kindTag, gateKey, gateHead, gateBlast =
				string.match(trim(chk.stdout), "^(%S+)%s+(%x+)%s+(%x+)%s+(%x+)$")
			t.expect(kindTag).toBe("MISS")
			t.assert(
				gateKey ~= nil and gateHead ~= nil and gateBlast ~= nil,
				`bad check-gate output: {chk.stdout}`
			)
			local rec = trackerfix.tr(f, wt, {
				"proof-cache",
				"record-gate",
				"--key",
				gateKey :: string,
				"--head",
				gateHead :: string,
				"--blast-sha",
				gateBlast :: string,
			}, env)
			t.assert(rec.ok, `proof-cache record-gate failed: {rec.stdout}{rec.stderr}`)

			fs.writeFile(finishLog, "")
			local firstFinish = trackerfix.tr(f, wt, { "finish", "c0020" }, env)
			t.assert(firstFinish.ok, `first finish failed: {firstFinish.stdout}{firstFinish.stderr}`)
			t.expect(has(firstFinish.stdout, "proof-cache: hit gate-affected")).toBe(true)
			t.expect(countLines(finishLog, "GATE_RAN --static")).toBe(0)
			-- c0720 override: c0193/tree runs on Lune; scanning-loops, cache-paths, and repo-fence run in-process in Go
			t.expect(countLines(finishLog, "GUARD_LOOPS")).toBe(0)
			t.expect(countLines(finishLog, "GUARD_TREE")).toBe(1)
			t.expect(countLines(finishLog, "GUARD_CACHEPATHS")).toBe(0)
			t.expect(countLines(finishLog, "GUARD_FENCE")).toBe(0)
			local resPath = `{wt}/.trackers/pickman/issues/active/c0020/results.txt`
			t.assert(fs.isFile(resPath), "first finish did not write results.txt")
			t.expect(has(fs.readFile(resPath), "case1")).toBe(true)

			-- 2. Without any manual post-commit seeding, verify zn finish itself wrote both post-commit
			-- gate-affected and item-check receipts at the finished HEAD
			local postGate =
				trackerfix.tr(f, wt, { "proof-cache", "check-gate", "--projects", "pickman" }, env)
			t.assert(postGate.ok, `post-finish check-gate failed: {postGate.stdout}{postGate.stderr}`)
			t.expect(string.sub(trim(postGate.stdout), 1, 4)).toBe("HIT ")

			fs.writeFile(finishLog, "")
			local postItemChk = trackerfix.tr(f, wt, { "check", "c0020" }, env)
			t.assert(postItemChk.ok, `post-finish check failed: {postItemChk.stdout}{postItemChk.stderr}`)
			t.expect(has(postItemChk.stdout, "proof-cache: hit item-check c0020")).toBe(true)
			t.expect(countLines(finishLog, "ISSUE_CHECK_RAN")).toBe(0)

			-- 3. Subsequent tracker-only commit + re-finish hits finish receipt, skips preflight & check.sh, restores results.txt
			writeFile(`{wt}/.trackers/pickman/issues/active/c0020/notes.md`, "tracker note\n")
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "tracker-only note" })
			fs.writeFile(finishLog, "")
			local warmFinish = trackerfix.tr(f, wt, { "finish", "c0020" }, env)
			t.assert(warmFinish.ok, `warm finish failed: {warmFinish.stdout}{warmFinish.stderr}`)
			t.expect(has(warmFinish.stdout, "proof-cache: hit finish c0020")).toBe(true)
			t.expect(countLines(finishLog, "GATE_RAN --static")).toBe(0)
			t.expect(countLines(finishLog, "ISSUE_CHECK_RAN")).toBe(0)
			t.expect(has(fs.readFile(resPath), "case1")).toBe(true)

			-- 4. ZN_PROOF_CACHE=off bypasses both gate-affected and finish receipts
			local offEnv = table.clone(env)
			offEnv.ZN_PROOF_CACHE = "off"
			fs.writeFile(finishLog, "")
			local offFinish = trackerfix.tr(f, wt, { "finish", "c0020" }, offEnv)
			t.assert(offFinish.ok, `ZN_PROOF_CACHE=off finish failed: {offFinish.stdout}{offFinish.stderr}`)
			t.expect(countLines(finishLog, "GATE_RAN --static")).toBe(1)
			t.expect(countLines(finishLog, "ISSUE_CHECK_RAN")).toBe(1)
			-- c0720 override: planted non-advancing loop fails in-process Go scanning-loops preflight in zn finish
			local spinPath = `{wt}/z-nile/tests/lib/c0720-spin.luau`
			writeFile(spinPath, "--!strict\nlocal i = 1\nwhile i < 5 do\n\tprint(i)\nend\n")
			fixture.git(wt, { "add", "z-nile/tests/lib/c0720-spin.luau" })
			fixture.git(wt, { "commit", "-qm", "plant c0720-spin.luau" })
			local badFinish = trackerfix.tr(f, wt, { "finish", "c0020" }, env)
			fixture.git(wt, { "reset", "--hard", "HEAD~1" })
			t.expect(badFinish.ok).toBe(false)
			t.expect(has(badFinish.stderr, "preflight scanning-loops: failed")).toBe(true)

			-- 5. Multi-layer stack (R0025): Layer 1 edits A.luau with NO pre-seeded gate-affected receipt ->
			-- zn finish c0025 MUST itself write a fresh gate-affected receipt (non-vacuous proof of post-commit
			-- emission); then Layer 2 edits B.luau in a way that breaks A.spec.luau without touching A.luau ->
			-- zn finish c0026 MUST NOT emit a gate-affected receipt
			trackerfix.trOk(f, f.main, { "ready", "R0025" })
			local wt2 = trackerfix.trOk(f, f.main, { "worktree", "R0025" })
			trackerfix.trOk(f, wt2, { "start", "R0025" })
			writeFile(`{wt2}/pickman/src/a.luau`, "--!strict\nreturn 10\n")
			fixture.git(wt2, { "add", "-A" })
			fixture.git(wt2, { "commit", "-q", "-m", "L1 edit a.luau" })
			local f1 = trackerfix.tr(f, wt2, { "finish", "c0025" }, env)
			t.assert(f1.ok, `L1 finish failed: {f1.stdout}{f1.stderr}`)
			local l1Gate =
				trackerfix.tr(f, wt2, { "proof-cache", "check-gate", "--projects", "pickman" }, env)
			t.assert(l1Gate.ok, `L1 post-finish check-gate failed: {l1Gate.stdout}{l1Gate.stderr}`)
			-- Non-vacuous: no pre-seeded receipt existed for a.luau == "return 10", so HIT proves zn finish wrote it
			t.expect(string.sub(trim(l1Gate.stdout), 1, 4)).toBe("HIT ")

			-- Layer 2 breaks a.spec.luau by changing b.luau from "return 1" to "return 999"
			trackerfix.trOk(f, wt2, { "start", "R0025" })
			writeFile(`{wt2}/pickman/src/b.luau`, "--!strict\nreturn 999\n")
			fixture.git(wt2, { "add", "-A" })
			fixture.git(wt2, { "commit", "-q", "-m", "L2 edit b.luau breaking a.spec" })
			local f2 = trackerfix.tr(f, wt2, { "finish", "c0026" }, env)
			t.assert(f2.ok, `L2 finish failed: {f2.stdout}{f2.stderr}`)
			local l2Gate =
				trackerfix.tr(f, wt2, { "proof-cache", "check-gate", "--projects", "pickman" }, env)
			t.assert(l2Gate.ok, `L2 check-gate failed: {l2Gate.stdout}{l2Gate.stderr}`)
			-- Must be MISS (never forged HIT) because Layer 2 diffed only against Layer 1, not origin/main
			t.expect(string.sub(trim(l2Gate.stdout), 1, 5)).toBe("MISS ")
		end
	)
end)
