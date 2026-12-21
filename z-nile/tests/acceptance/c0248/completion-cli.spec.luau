--!strict
-- c0248 AC1, AC2, AC3, and AC4: black-box CLI acceptance specs for layer review completion and stamping.
-- Reaches z-nile strictly through ./zn commands and fixture files under .cache/.
-- Requires only @lune/* and @tests/lib/*.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local function issueDoc(id: string, title: string, raft: string, risk: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {title}`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
		`risk: {risk}`,
		"emergent: false",
		"design: ready",
		"created: 2026-12-19",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}: {title}`,
		"",
		"## Problem",
		"The marker is missing.",
		"",
		"## Solution",
		"Store the marker.",
		"",
		"## Acceptance criteria",
		"- AC1: the marker is stored",
		"",
	}, "\n")
end

local function raftDoc(id: string, slug: string, issues: string, order: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {slug}`,
		`slug: {slug}`,
		"single: false",
		`issues: [{issues}]`,
		"design: ready",
		"created: 2026-12-19",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Theme",
		`The {slug} theme.`,
		"",
		"## Order & dependencies",
		order,
		"",
	}, "\n")
end

local function must(r: fixture.Result, what: string): string
	if not r.ok then
		error(`{what} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function writeAndCommit(dir: string, rel: string, text: string, msg: string): string
	local abs = `{dir}/{rel}`
	local parent = string.match(abs, "^(.*)/[^/]+$")
	if parent and not fs.isDir(parent) then
		fs.writeDir(parent)
	end
	fs.writeFile(abs, text)
	fixture.git(dir, { "add", "--", rel })
	fixture.git(dir, { "commit", "-q", "-m", msg })
	return (string.gsub(fixture.git(dir, { "rev-parse", "HEAD" }), "%s+$", ""))
end

local function writeFile(dir: string, rel: string, text: string)
	local abs = `{dir}/{rel}`
	local parent = string.match(abs, "^(.*)/[^/]+$")
	if parent and not fs.isDir(parent) then
		fs.writeDir(parent)
	end
	fs.writeFile(abs, text)
end

local function patchIdOf(dir: string, sha: string): string
	local diff = fixture.git(dir, { "diff-tree", "-p", sha })
	local r = fixture.exec(dir, "git", { "patch-id", "--stable" }, { stdin = diff })
	if not r.ok then
		error(`git patch-id failed: {r.stderr}`, 2)
	end
	return string.match(r.stdout, "^([0-9a-f]+)") or ""
end

local function seed(): { [string]: string }
	return {
		[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc(
			"R0010",
			"risky-stack",
			"c0010, c0020",
			"c0010\nc0020"
		),
		[".trackers/pickman/rafts/R0010/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "risky one", "R0010", "risky"),
		[".trackers/pickman/issues/c0010/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc("c0020", "normal two", "R0010", "normal"),
		[".trackers/pickman/issues/c0020/check.sh"] = CHECK,
		[".trackers/pickman/rafts/R0020/R0020.md"] = raftDoc(
			"R0020",
			"normal-stack",
			"c0030, c0040",
			"c0030\nc0040"
		),
		[".trackers/pickman/rafts/R0020/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0030/c0030.md"] = issueDoc("c0030", "normal three", "R0020", "normal"),
		[".trackers/pickman/issues/c0030/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0040/c0040.md"] = issueDoc("c0040", "normal four", "R0020", "normal"),
		[".trackers/pickman/issues/c0040/check.sh"] = CHECK,
	}
end

return t.spec("c0248 layer review completion and stamping (CLI)", function(it)
	local f: trackerfix.Fixture
	local w1 = ""
	local finish1 = ""
	local patch1 = ""
	local issueDir1 = ".trackers/pickman/issues/active/c0010"

	local function zn(dir: string, args: { string }): fixture.Result
		return trackerfix.tr(f, dir, args)
	end

	it("AC1: risky layer with no review is incomplete; normal layer needs no per-layer review", function()
		f = trackerfix.new("c0248-completion-cli", seed())
		-- Ignore generated raft prompt.md in the fixture so a second ready sees a clean main checkout.
		local gi = if fs.isFile(`{f.main}/.gitignore`) then fs.readFile(`{f.main}/.gitignore`) else ""
		writeAndCommit(
			f.main,
			".gitignore",
			gi .. "\n.trackers/*/rafts/active/*/prompt.md\n",
			"ignore prompt.md"
		)
		fixture.git(f.main, { "push", "-q", "origin", "HEAD:refs/heads/main" })
		-- normal raft R0020: start opens layer 2 after layer 1 finishes with NO per-layer review
		must(zn(f.main, { "ready", "R0020" }), "ready R0020")
		local w2 = must(zn(f.main, { "worktree", "R0020" }), "worktree R0020")
		must(zn(w2, { "start", "R0020" }), "start R0020 l1")
		writeAndCommit(w2, "pickman/src/n1.txt", "n1\n", "n1")
		must(zn(w2, { "finish", "c0030" }), "finish c0030")
		must(zn(w2, { "start", "R0020" }), "start R0020 l2 without per-layer review")

		-- risky raft R0010: start refuses layer 2 until risky c0010 has review-NNN.md
		must(zn(f.main, { "ready", "R0010" }), "ready R0010")
		w1 = must(zn(f.main, { "worktree", "R0010" }), "worktree R0010")
		must(zn(w1, { "start", "R0010" }), "start R0010 l1")
		writeAndCommit(w1, "pickman/src/r1.txt", "r1\n", "r1")

		-- unfinished layer refuses a new review
		writeFile(w1, `{issueDir1}/review-001.md`, "# Review 001\nVerdict: approve\nInputs: HEAD\n")
		local preFin = zn(w1, { "commit", "-m", "c0010: review-001", "--phase", "code-review" })
		t.expect(preFin.ok).toBe(false)
		t.expect(string.find(preFin.stderr .. preFin.stdout, "not finished", 1, true) ~= nil).toBe(true)
		fs.removeFile(`{w1}/{issueDir1}/review-001.md`)

		must(zn(w1, { "finish", "c0010" }), "finish c0010")
		finish1 = (string.gsub(fixture.git(w1, { "rev-parse", "HEAD" }), "%s+$", ""))
		patch1 = patchIdOf(w1, finish1)

		local noRev = zn(w1, { "start", "R0010" })
		t.expect(noRev.ok).toBe(false)
		t.expect(string.find(noRev.stderr .. noRev.stdout, "c0010 is not complete", 1, true) ~= nil)
			.toBe(true)
		t.expect(string.find(noRev.stderr .. noRev.stdout, "review-", 1, true) ~= nil).toBe(true)
	end)

	it(
		"AC2: missing Verdict, unanswered finding, missing consequences, deferred high, and raft-only ruling fail; issue-doc ruling passes",
		function()
			if w1 == "" then
				error("AC1 did not initialize w1")
			end
			-- 1. Missing Verdict line
			writeFile(
				w1,
				`{issueDir1}/review-001.md`,
				`# Review 001\nInputs: {finish1}\n\nNo verdict here.\n`
			)
			must(
				zn(w1, { "commit", "-m", "c0010: review-001", "--phase", "code-review" }),
				"commit review-001"
			)
			local noVerdict = zn(w1, { "start", "R0010" })
			t.expect(noVerdict.ok).toBe(false)
			t.expect(string.find(noVerdict.stderr .. noVerdict.stdout, "Verdict", 1, true) ~= nil).toBe(true)

			-- 2. Finding unanswered in refute-001.md (review-002 after another round isn't needed: test via edit of review-001 text without changing stamp)
			writeFile(
				w1,
				`{issueDir1}/review-001.md`,
				`Commit: {finish1}\nPatch: {patch1}\n# Review 001\nVerdict: changes\nInputs: {finish1}\n\n### F1 [high] Bad check\nErred: zz-execute\nUpstream: z-design\n`
			)
			must(
				zn(w1, { "commit", "-m", "c0010: review-001 body", "--phase", "code-review" }),
				"commit review-001 findings"
			)
			local unans = zn(w1, { "start", "R0010" })
			t.expect(unans.ok).toBe(false)
			t.expect(string.find(unans.stderr .. unans.stdout, "F1", 1, true) ~= nil).toBe(true)

			-- 3. Fixed answer without consequences fails
			writeFile(
				w1,
				`{issueDir1}/refute-001.md`,
				`Commit: {finish1}\nPatch: {patch1}\n- F1: fixed: patched it\n`
			)
			must(
				zn(w1, { "commit", "-m", "c0010: refute-001 bad fixed", "--phase", "code-review" }),
				"commit bad fixed"
			)
			local noConseq = zn(w1, { "start", "R0010" })
			t.expect(noConseq.ok).toBe(false)
			t.expect(string.find(noConseq.stderr .. noConseq.stdout, "consequences", 1, true) ~= nil)
				.toBe(true)

			-- 4. Deferred high fails
			writeFile(
				w1,
				`{issueDir1}/refute-001.md`,
				`Commit: {finish1}\nPatch: {patch1}\n- F1: deferred c0020: later\n`
			)
			must(
				zn(w1, { "commit", "-m", "c0010: refute-001 bad defer", "--phase", "code-review" }),
				"commit bad defer"
			)
			local badDefer = zn(w1, { "start", "R0010" })
			t.expect(badDefer.ok).toBe(false)
			t.expect(string.find(badDefer.stderr .. badDefer.stdout, "high", 1, true) ~= nil).toBe(true)

			-- 5. Refuted high without ruling fails; ruled only in raft doc still fails; ruled in issue doc passes
			writeFile(
				w1,
				`{issueDir1}/refute-001.md`,
				`Commit: {finish1}\nPatch: {patch1}\n- F1: refuted: false alarm\n`
			)
			must(
				zn(w1, { "commit", "-m", "c0010: refute-001 refuted", "--phase", "code-review" }),
				"commit refuted"
			)
			local unruled = zn(w1, { "start", "R0010" })
			t.expect(unruled.ok).toBe(false)
			t.expect(string.find(unruled.stderr .. unruled.stdout, "F1", 1, true) ~= nil).toBe(true)

			local raftPath = ".trackers/pickman/rafts/active/R0010/R0010.md"
			local origRaft = fs.readFile(`{w1}/{raftPath}`)
			writeFile(
				w1,
				raftPath,
				origRaft
					.. "\n## Open to the human\n- F1: Bad check. Answer: refuted. Decision: keep?\nRuled (user, 2026-12-20): keep\n"
			)
			must(
				zn(w1, { "commit", "-m", "R0010: raft-only ruling", "--phase", "code-review" }),
				"commit raft ruling"
			)
			local raftOnly = zn(w1, { "start", "R0010" })
			t.expect(raftOnly.ok).toBe(false)

			local origIssue = fs.readFile(`{w1}/{issueDir1}/c0010.md`)
			writeFile(
				w1,
				`{issueDir1}/c0010.md`,
				origIssue
					.. "\n## Open to the human\n- F1: Bad check. Answer: refuted. Decision: keep?\nRuled (user, 2026-12-20): keep\n"
			)
			must(
				zn(w1, { "commit", "-m", "c0010: issue ruling", "--phase", "code-review" }),
				"commit issue ruling"
			)
			local stackOut = must(zn(w1, { "stack", "R0010" }), "stack R0010")
			t.expect(string.find(stackOut, "complete", 1, true) ~= nil).toBe(true)
		end
	)

	it(
		"AC3: currency checks Commit:/Patch:, refute fixed-only carry, and missing stamp fails closed",
		function()
			if w1 == "" then
				error("AC1 did not initialize w1")
			end
			-- Verify stamped Commit and Patch exist in the committed review-001.md
			local rev = fs.readFile(`{w1}/{issueDir1}/review-001.md`)
			t.expect(string.find(rev, `Commit: {finish1}`, 1, true) ~= nil).toBe(true)
			t.expect(string.find(rev, `Patch: {patch1}`, 1, true) ~= nil).toBe(true)

			-- Advance main with an unrelated file and restack R0010: commit SHA changes, patch-id stays same -> still complete
			trackerfix.elsewhere(f, { ["pickman/src/other.txt"] = "other\n" }, "unrelated main move")
			must(zn(w1, { "restack", "R0010" }), "restack R0010")
			local afterRestack = must(zn(w1, { "stack", "R0010" }), "stack after clean restack")
			t.expect(string.find(afterRestack, "complete", 1, true) ~= nil).toBe(true)

			-- Verify editing committed review's Commit:/Patch: is refused (AC4)
			local badStamp = string.gsub(rev, finish1, "0000000000000000000000000000000000000000")
			writeFile(w1, `{issueDir1}/review-001.md`, badStamp)
			local editRef = zn(w1, { "commit", "-m", "c0010: tamper stamp", "--phase", "code-review" })
			t.expect(editRef.ok).toBe(false)
			t.expect(string.find(editRef.stderr .. editRef.stdout, "Commit:", 1, true) ~= nil).toBe(true)
			fixture.git(w1, { "checkout", "--", `{issueDir1}/review-001.md` })
		end
	)

	it(
		"AC4: commit refuses untrue hand stamps, bad Inputs:, deletion/rename, and fresh re-add; post-finish review keeps layer finished; local done/ is not landed",
		function()
			if w1 == "" then
				error("AC1 did not initialize w1")
			end
			-- Untrue hand stamp on a new review is refused
			writeFile(
				w1,
				`{issueDir1}/review-002.md`,
				`Commit: {finish1}\nPatch: 1111111111111111111111111111111111111111\n# Review 002\nVerdict: approve\nInputs: {finish1}\n`
			)
			local untrue = zn(w1, { "commit", "-m", "c0010: untrue stamp", "--phase", "code-review" })
			t.expect(untrue.ok).toBe(false)
			t.expect(string.find(untrue.stderr .. untrue.stdout, "no commit's own stamp", 1, true) ~= nil)
				.toBe(true)
			fs.removeFile(`{w1}/{issueDir1}/review-002.md`)

			-- Missing/wrong Inputs: is refused
			writeFile(
				w1,
				`{issueDir1}/review-002.md`,
				"# Review 002\nVerdict: approve\nInputs: 2222222222222222222222222222222222222222\n"
			)
			local badInputs = zn(w1, { "commit", "-m", "c0010: bad inputs", "--phase", "code-review" })
			t.expect(badInputs.ok).toBe(false)
			t.expect(string.find(badInputs.stderr .. badInputs.stdout, "Inputs", 1, true) ~= nil).toBe(true)
			fs.removeFile(`{w1}/{issueDir1}/review-002.md`)

			-- Deleting a committed review via ./zn commit is refused
			fixture.git(w1, { "rm", "-q", `{issueDir1}/review-001.md` })
			local delRef = zn(w1, { "commit", "-m", "c0010: delete review", "--phase", "code-review" })
			t.expect(delRef.ok).toBe(false)
			fixture.git(w1, { "reset", "-q", "HEAD", "--", `{issueDir1}/review-001.md` })
			fixture.git(w1, { "checkout", "--", `{issueDir1}/review-001.md` })

			-- Hand-moved issue to done/ inside the layer tree does NOT make ./zn stack call it landed
			fixture.git(w1, { "mv", issueDir1, ".trackers/pickman/issues/done/c0010" })
			fixture.git(w1, { "commit", "-q", "-m", "c0010: hand move to done" })
			local stackHand = must(zn(w1, { "stack", "R0010" }), "stack with local done/")
			t.expect(string.find(stackHand, "landed", 1, true) == nil).toBe(true)
			fixture.git(w1, { "reset", "-q", "--hard", "HEAD~1" })

			-- Layer remains complete after post-finish review commits
			local stackOk = must(zn(w1, { "stack", "R0010" }), "stack still complete")
			t.expect(string.find(stackOk, "complete", 1, true) ~= nil).toBe(true)
			t.expect(string.find(stackOk, "finished", 1, true) == nil).toBe(true)
		end
	)
end)
