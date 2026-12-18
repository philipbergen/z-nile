--!strict
-- c0552 AC5: Both-form parity spec for all 5 Wave B2 commands (`provenance`, `who`, `record`,
-- `spend`, `metrics`). Reaches zero engine Luau modules. `c0447`'s go-parity ran it under both forms; since the
-- c0524 cutover the fixture's `./zn` is the Go-only launcher, so it runs once, on Go, against the same outputs.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function copyTooling(top: string, dst: string)
	local cpZn = process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	if not cpZn.ok then
		error(`cp zn failed: {cpZn.stderr}`, 2)
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in { "lib", "templates" } do
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			local cp = process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` })
			if not cp.ok then
				error(`cp {sub} failed: {cp.stderr}`, 2)
			end
		end
	end
	if fs.isFile(`{top}/.luaurc`) then
		process.exec("cp", { `{top}/.luaurc`, `{dst}/.luaurc` })
	end
end

local function parityEnv(extra: { [string]: string }?): { [string]: string }
	-- Deliberately preserve ZN_GO_BIN and ZN_CACHE from the outer go-parity runner.
	local env: { [string]: string } = {
		ZN_LIVE = "off",
		ZN_CLI = "",
		ZN_DISPATCH = "",
		ZN_ACTOR = "",
		ZN_VIA = "",
		CLAUDE_EFFORT = "",
		CLAUDECODE = "",
		AI_AGENT = "",
		CURSOR_AGENT = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		KIMI_CODE_SESSION_ID = "",
		ANTIGRAVITY_AGENT = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
		ANTIGRAVITY_APP_DATA_DIR = "",
	}
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	return env
end

local function runZn(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result
	return fixture.exec(dir, "./zn", args, { env = parityEnv(extra) })
end

local function issueDoc(id: string, kind: string, raft: string, status: string, size: string): string
	return table.concat({
		"---",
		`id: {id}`,
		`type: {kind}`,
		`title: Item {id}`,
		`slug: item-{id}`,
		`raft: {raft}`,
		"depends_on: []",
		"tributary: core",
		"risk: normal",
		`size: {size}`,
		"emergent: false",
		"design: ready",
		"created: 2026-10-05",
		`status: {status}`,
		"---",
		"",
		`# {id}: Item {id}`,
		"",
		"## Problem",
		"Problem.",
		"",
		"## Solution",
		"Solution.",
	}, "\n") .. "\n"
end

return t.spec("c0552 AC5: Wave B2 both-form CLI parity", function(it)
	it(
		"./zn provenance, who, record, spend, and metrics match identically across Luau and Go via c0447 go-parity",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0552-parity`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)

			local origin = `{base}/origin.git`
			local mainDir = `{base}/main`
			local wtDir = `{base}/wt`
			local fakeKimi = `{base}/kimi-sessions`
			fs.writeDir(fakeKimi)

			process.exec("git", { "init", "--bare", "-q", "-b", "main", origin })
			process.exec("git", { "init", "-q", "-b", "main", mainDir })
			fixture.git(mainDir, { "config", "user.name", "Parity Tester" })
			fixture.git(mainDir, { "config", "user.email", "parity@example.invalid" })
			fixture.git(mainDir, { "remote", "add", "origin", origin })
			copyTooling(top, mainDir)
			fs.writeFile(`{mainDir}/.gitignore`, ".cache/\n.worktree/\n")
			fs.writeFile(
				`{mainDir}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues/c0010`)
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/c0010/c0010.md`,
				issueDoc("c0010", "chore", "", "prepared-a-b-c", "20")
			)
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues/done/f0020/spend.d`)
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/done/f0020/f0020.md`,
				issueDoc("f0020", "feature", "", "done-a-b-c", "40")
			)
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/done/f0020/spend.d/host-00000001.tsv`,
				table.concat({
					"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured",
					"2026-10-05 10:00\tbuild\t30\t10\tbuild\t400\tclaude-opus-4-6\t1.500\t0.500\t2.000\t\t",
				}, "\n") .. "\n"
			)
			fixture.exec(mainDir, "git", { "add", "-A" }, {
				env = parityEnv({
					GIT_AUTHOR_DATE = "2026-10-05T10:00:00Z",
					GIT_COMMITTER_DATE = "2026-10-05T10:00:00Z",
				}),
			})
			fixture.exec(mainDir, "git", { "commit", "-qm", "tracker: new c0010 f0020 seed" }, {
				env = parityEnv({
					GIT_AUTHOR_DATE = "2026-10-05T10:00:00Z",
					GIT_COMMITTER_DATE = "2026-10-05T10:00:00Z",
				}),
			})
			fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "prep-c0010", wtDir, "origin/main" })

			-- 1. provenance record (refusals + publish + merge)
			local badProv = runZn(
				wtDir,
				{ "provenance", "record", "c0010", "approved" },
				{ PICKMAN_KIMI_SESSIONS = fakeKimi }
			)
			t.expect(badProv.code).toBe(1)
			t.expect(has(badProv.stderr, "record publishes unblocked, confirmed, ranked only")).toBe(true)

			local okProv = runZn(wtDir, {
				"provenance",
				"record",
				"c0010",
				"confirmed",
				"--actor",
				"human:Parity Tester",
				"--detail",
				"k=v",
			}, { PICKMAN_KIMI_SESSIONS = fakeKimi })
			t.expect(okProv.code).toBe(0)
			local provText = fs.readFile(`{wtDir}/.trackers/z-nile/issues/c0010/provenance.md`)
			t.expect(has(provText, "| confirmed | human:Parity Tester | k=v |")).toBe(true)

			-- 2. who (usage refusal + git & record merge)
			local badWho = runZn(wtDir, { "who" }, { PICKMAN_KIMI_SESSIONS = fakeKimi })
			t.expect(badWho.code).toBe(1)
			t.expect(has(badWho.stderr, "usage: who <id>")).toBe(true)

			local okWho = runZn(wtDir, { "who", "c0010" }, { PICKMAN_KIMI_SESSIONS = fakeKimi })
			t.expect(okWho.code).toBe(0)
			t.expect(has(okWho.stdout, "idea  human:Parity Tester (from git)  (git)")).toBe(true)
			t.expect(has(okWho.stdout, "confirmed  human:Parity Tester  k=v  (record)")).toBe(true)

			-- 3. record (report parsing + 14-column buffer append)
			local rpt = `{base}/rpt.txt`
			fs.writeFile(rpt, "wall=2.000 cpu=0.500\n")
			local okRec = runZn(
				wtDir,
				{ "record", "--id", "c0010", "--phase", "test", "--subject", "parity-run", "--report", rpt },
				{ PICKMAN_KIMI_SESSIONS = fakeKimi }
			)
			t.expect(okRec.code).toBe(0)
			local bufFile = trim(okRec.stdout)
			t.expect(fs.isFile(bufFile)).toBe(true)
			t.expect(has(fs.readFile(bufFile), "\ttest\ttest\tparity-run\t2.000\t0.500\t\t2.000\t"))
				.toBe(true)

			-- 4. spend (refusals + --begin + prep fold + isolated commit without origin push)
			local badSpend = runZn(
				wtDir,
				{ "spend", "c0010", "--phase", "build" },
				{ PICKMAN_KIMI_SESSIONS = fakeKimi }
			)
			t.expect(badSpend.code).toBe(1)
			t.expect(has(badSpend.stderr, "recorded with ./zn commit --phase")).toBe(true)

			local originTip = trim(fixture.git(origin, { "rev-parse", "main" }))
			local beginSpend = runZn(
				wtDir,
				{ "spend", "c0010", "--phase", "prep", "--begin" },
				{ PICKMAN_KIMI_SESSIONS = fakeKimi }
			)
			t.expect(beginSpend.code).toBe(0)
			t.expect(has(beginSpend.stdout, "c0010 prep +0/-0 began")).toBe(true)

			local okSpend = runZn(
				wtDir,
				{ "spend", "c0010", "--phase", "prep", "--model", "claude-opus-4-6" },
				{ PICKMAN_KIMI_SESSIONS = fakeKimi }
			)
			t.expect(okSpend.code).toBe(0)
			t.expect(has(okSpend.stdout, "c0010 prep +0/-0 measured")).toBe(true)
			t.expect(trim(fixture.git(origin, { "rev-parse", "main" }))).toBe(originTip)
			-- c0637 override: the prep row is read from spend.d/ or from refs/zn/state/spend (f0617)
			local spendDir = `{wtDir}/.trackers/z-nile/issues/c0010/spend.d`
			local spendTsv: string
			if fs.isDir(spendDir) then
				local spendFiles = fs.readDir(spendDir)
				t.expect(#spendFiles).toBe(1)
				spendTsv = fs.readFile(`{spendDir}/{spendFiles[1]}`)
			else
				t.expect(fixture.git(origin, { "for-each-ref", "refs/zn/state/spend" })).toBe("")
				local names =
					fixture.git(wtDir, { "ls-tree", "--name-only", "refs/zn/state/spend", "items/c0010/" })
				t.expect(names ~= "").toBe(true)
				local busFiles = string.split(names, "\n")
				t.expect(#busFiles).toBe(1)
				spendTsv = fixture.git(wtDir, { "show", `refs/zn/state/spend:{busFiles[1]}` })
			end
			t.expect(has(spendTsv, "\tparity-run\t0\t0\ttest\t")).toBe(true)
			t.expect(
				has(
					spendTsv,
					"\tprep claude unmeasured; grok unmeasured; agent unmeasured; kimi unmeasured\t0\t0\tprep\t\tclaude-opus-4-6\t"
				)
			).toBe(true)

			-- 5. metrics (done table, item stages, approvals, rework summary)
			local okMet = runZn(wtDir, { "metrics", "f0020" }, { PICKMAN_KIMI_SESSIONS = fakeKimi })
			t.expect(okMet.code).toBe(0)
			t.expect(
				has(
					okMet.stdout,
					"| f0020 | feature |  | 30 | 10 | 0.0 | 1.500 | 0.500 | 400 | 2.000 | 0.000 | 1 |"
				)
			).toBe(true)
			t.expect(has(okMet.stdout, "Stages for f0020.")).toBe(true)
			t.expect(has(okMet.stdout, "Approvals for f0020: 0 (re-approvals 0).")).toBe(true)
			t.expect(has(okMet.stdout, "| f0020 | 40 | 40 | 1.00 |")).toBe(true)
			t.expect(has(okMet.stdout, "Rework = shipped defects / (shipped defects + features).")).toBe(true)
		end
	)
end)
